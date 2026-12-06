package spectrapack

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNachtwerkOriginal(t *testing.T) {
	filename := os.Getenv("SPECTRA_TEST_PACK")
	if filename == "" {
		t.Skip("set SPECTRA_TEST_PACK to the original Nachtwerk.zip")
	}
	pack, err := Open(filename)
	if err != nil {
		t.Fatal(err)
	}
	if pack.Name != "NACHTWERK" || len(pack.Effects) != 25 || pack.Skipped != 0 {
		t.Fatalf("%s: %d / %d", pack.Name, len(pack.Effects), pack.Skipped)
	}
	for _, effect := range pack.Effects {
		t.Run(effect.Name, func(t *testing.T) { validateGLSL(t, effect.Source) })
	}
}

func TestArchiveFiltering(t *testing.T) {
	var b bytes.Buffer
	writer := zip.NewWriter(&b)
	for name, content := range map[string]string{
		"Example/index.json": `{"name":"Sample","effects":[{"name":"Compatible","shader":"Spectra/Simple"},{"name":"Invalid","shader":"Other/Surface"},{"name":"Missing","shader":"Missing"}]}`,
		"Example/Compatible.shader": `Shader "Spectra/Simple" {
#include "Packages/demo/SpectraVJCommon.cginc"
float3 render(float2 p){return saturate(float3(ddx(p.x),p.x,p.y));}
float4 frag(v2f_img data) : SV_Target { return float4(render(SVJ_Setup(data.uv)),1); }
}`,
		"Example/Unity.shader": `Shader "Other/Surface" { SubShader { CGPROGRAM } }`,
	} {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(entry, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	result, err := parse(z)
	if err != nil || result.Name != "Sample" || result.Skipped != 2 || len(result.Effects) != 1 {
		t.Fatalf("bad pack %+v %v", result, err)
	}
	if !strings.Contains(result.Effects[0].Source, "svjSaturate(float3(ddx") {
		t.Fatal("portable source missing")
	}
}

func TestUnityAudioSetup(t *testing.T) {
	const unitySetup = "\nvoid svjSelectPackInput()\n{" + packAudioSelector + "}\n"
	const render = "float3 render(float2 p){return float3(iBass,iMid,iHigh);}"
	const frag = "float4 frag(v2f_img data) : SV_Target { svjSelectPackInput(); return float4(render(SVJ_Setup(data.uv)),1); }"
	source := "#include \"Packages/demo/SpectraVJCommon.cginc\"\n" + unitySetup + render + "\n" + frag
	got, ok := convert(source)
	if !ok || strings.Contains(got, "svjSelectPackInput") || !strings.Contains(got, render) || !strings.Contains(got, "uniform float iTime, iBeat") {
		t.Fatalf("Unity audio setup was not replaced by the player's input")
	}
	validateGLSL(t, got)

	for name, body := range map[string]string{
		"called by render":          unitySetup + strings.Replace(render, "{", "{svjSelectPackInput(); ", 1),
		"only name matches":         strings.Replace(unitySetup, "AudioLinkIsAvailable", "otherAPI", 1) + render,
		"missing assignment":        strings.Replace(unitySetup, "iHigh =", "// High = ", 1) + render,
		"additional side effect":    strings.Replace(unitySetup, "svjAudioLink = true;", "svjAudioLink = true; brightness *= boost;", 1) + render,
		"shader-specific directive": strings.Replace(unitySetup, "iHigh =", "#define CUSTOM\niHigh =", 1) + render,
	} {
		t.Run(name, func(t *testing.T) {
			if got := withoutUnityAudioSetup(body, frag); got != body {
				t.Fatal("modified non-replaceable shader code")
			}
		})
	}
}

func TestAudioLinkAPICompilesWithLegacyAndNewNames(t *testing.T) {
	const shader = `#include "Packages/com.esska.worlds.fx.spectra/Shaders/SpectraVJCommon.cginc"
float3 render(float2 p) {
	if (!SVJ_AudioLinkIsAvailable() || !AudioLinkIsAvailable()) return float3(0.0);
	float a = SVJ_AudioLinkData(ALPASS_GENERALVU + uint2(4, 1)).r;
	float b = AudioLinkData(ALPASS_AUDIOLINK + uint2(1, 0)).r;
	float c = SVJ_AudioLinkDataMultiline(uint2(128, 0)).r;
	return float3(a, b, c + AudioLinkLerpMultiline(float2(2.5, 0.0)).r);
}
float4 frag(v2f_img data) : SV_Target { return float4(render(SVJ_Setup(data.uv)), 1.0); }
`
	got, ok := convert(shader)
	if !ok || strings.Contains(got, "SVJ_svjBandHistoryFraction") {
		t.Fatal("ported shader must keep both raw audio API spellings intact")
	}
	validateGLSL(t, got)
}

func TestReportedPacks(t *testing.T) {
	for _, test := range []struct {
		name, env, required string
		imported, skipped   int
	}{
		{"PHASEFIELD", "SPECTRA_TEST_PHASEFIELD", "Stellar Engine", 17, 0},
		{"WINTERLICHT", "SPECTRA_TEST_WINTERLICHT", "Glockenspiel", 12, 0},
		{"WUNDERKAMMER", "SPECTRA_TEST_WUNDERKAMMER", "Aurora Stag", 9, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			filename := os.Getenv(test.env)
			if filename == "" {
				t.Skipf("set %s to the corresponding regression ZIP", test.env)
			}
			pack, err := Open(filename)
			if err != nil {
				t.Fatal(err)
			}
			if pack.Name != test.name || len(pack.Effects) != test.imported || pack.Skipped != test.skipped {
				t.Fatalf("%s: %d imported, %d skipped", pack.Name, len(pack.Effects), pack.Skipped)
			}
			found := false
			for _, effect := range pack.Effects {
				found = found || effect.Name == test.required
				if (effect.Name == "Abendflug") != (len(effect.SimulationPNG) > 0) {
					t.Fatalf("%s: wrong texture binding", effect.Name)
				}
				if strings.Contains(effect.Source, "_UdonEsskaSpectra") {
					t.Fatalf("%s still depends on a Unity-specific resource", effect.Name)
				}
				t.Run(effect.Name, func(t *testing.T) { validateGLSL(t, effect.Source) })
			}
			if !found {
				t.Fatalf("%s missing from imported pack", test.required)
			}
		})
	}
}

func validateGLSL(t *testing.T, src string) {
	t.Helper()
	validator := os.Getenv("SPECTRA_GLSLANG")
	if validator == "" {
		return
	}
	file := filepath.Join(t.TempDir(), "effect.frag")
	src = strings.NewReplacer("#version 300 es", "#version 330 core", "precision highp float;", "", "precision highp int;", "").Replace(src)
	if err := os.WriteFile(file, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(validator, "-S", "frag", file).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
