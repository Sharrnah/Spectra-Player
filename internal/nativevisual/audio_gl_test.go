//go:build nativevisual_gl

package nativevisual

import (
	"archive/zip"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"example.local/spectra-player/internal/player"
	"example.local/spectra-player/internal/spectrapack"
	"github.com/go-gl/gl/v3.3-core/gl"
	"github.com/go-gl/glfw/v3.4/glfw"
)

// Exercises the actual host -> GL uploads -> pack helper -> rendered pixels,
// not only the CPU math used to prepare a snapshot.
func TestPackAudioGPUReadback(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := glfw.Init(); err != nil {
		t.Fatal(err)
	}
	defer glfw.Terminate()
	glfw.WindowHint(glfw.Visible, glfw.False)
	glfw.WindowHint(glfw.ContextVersionMajor, 3)
	glfw.WindowHint(glfw.ContextVersionMinor, 3)
	glfw.WindowHint(glfw.OpenGLProfile, glfw.OpenGLCoreProfile)
	win, err := glfw.CreateWindow(16, 16, "audio", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer win.Destroy()
	win.MakeContextCurrent()
	if err := gl.Init(); err != nil {
		t.Fatal(err)
	}

	const src = `Shader "QA/Audio"
#include "SpectraVJCommon.cginc"
float3 render(float2 p) {
    if(p.x < 100.)return float3(iBeat,iBass,iMid);
    if(p.x < 200.)return float3(iHigh,SVJ_Band(4,1),SVJ_Band(4,2));
    if(p.x < 300.)return AudioLinkData(uint2(1,2)).gba;
    if(p.x < 400.)return AudioLinkData(ALPASS_DFT+uint2(40,0)).rgb;
    if(p.x < 500.)return float3(spectrum(40.5/240.),spectrum(127.5/240.),spectrum(1.));
    return float3(AudioLinkData(ALPASS_GENERALVU+uint2(4,1)).r);
}
float4 frag(v2f_img data): SV_Target {return float4(render(SVJ_Setup(data.uv)),1);}
`
	path := filepath.Join(t.TempDir(), "probe.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for name, content := range map[string]string{"pack.json": `{"name":"QA","effects":[{"name":"Audio","shader":"QA/Audio"}]}`, "audio.shader": src} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	p, err := spectrapack.Open(path)
	if err != nil || len(p.Effects) != 1 {
		t.Fatalf("probe import: %v", err)
	}
	s, err := newScene(effect{pack: 1, name: "probe", shader: p.Effects[0].Source})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	e := player.New()
	defer e.Close()
	if err := e.Load(filepath.Join("..", "player", "testdata", "Orbit-Test.mp3")); err != nil {
		t.Fatal(err)
	}
	pcm := make([][2]float64, 1024)
	nonzero := false
	for k := 0; k < 8; k++ {
		for range 6 {
			e.Stream(pcm)
		}
		state := e.Snapshot()
		a := &state.AudioLink
		img := s.render(state, 1)
		b, lo, mid, hi := a.Inputs()
		spec := func(n int, frac float64) float64 {
			return min(1., 1.4*((1-frac)*float64(a.DFT[n][0])+frac*float64(a.DFT[n+1][0])))
		}
		vals := [][3]float64{{b, lo, mid}, {hi, float64(a.Band(4)[1]), float64(a.Band(4)[2])}, {float64(a.Band(1)[2]), float64(a.Band(1)[2]), 1}, {float64(a.DFT[40][0]), float64(a.DFT[40][1]), float64(a.DFT[40][2])}, {spec(40, .5), spec(127, .5), spec(240, 0)}, {float64(a.Fraction), float64(a.Fraction), float64(a.Fraction)}}
		for i, w := range vals {
			pix := img.At(i*100+10, 1).(color.RGBA)
			for j, ch := range []byte{pix.R, pix.G, pix.B} {
				want := 255 * min(1, max(0, w[j]))
				if math.Abs(float64(ch)-want) > 1.1 {
					t.Fatalf("PCM frame %d group %d byte %d: got %d want %.2f", k, i, j, ch, want)
				}
			}
		}
		nonzero = nonzero || lo > .1
	}
	if !nonzero {
		t.Fatal("ineffective fixture")
	}
}
