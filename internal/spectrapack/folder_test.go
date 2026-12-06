package spectrapack

import (
	"archive/zip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const folderManifest = `{"name":"Sample","effects":[{"name":"Compatible","shader":"Spectra/Simple"},{"name":"Missing","shader":"Outside"}]}`
const folderShader = `Shader "Spectra/Simple" {
#include "Packages/demo/SpectraVJCommon.cginc"
float3 render(float2 p){return float3(1.0);}
float4 frag(v2f_img data) : SV_Target { return float4(render(SVJ_Setup(data.uv)),1); }
}`

func writePackFixture(t *testing.T, folder, name, content string) {
	t.Helper()
	p := filepath.Join(folder, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestOpenUnpackedPackAndWrapperHaveZIPParity(t *testing.T) {
	wrapper := t.TempDir()
	writePackFixture(t, wrapper, "Nested/index.json", folderManifest)
	writePackFixture(t, wrapper, "Nested/Effects/Compatible.SHADER", folderShader)
	writePackFixture(t, wrapper, "Sibling.shader", strings.Replace(folderShader, "Spectra/Simple", "Outside", 1))
	archive := filepath.Join(t.TempDir(), "sample.zip")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	if err := z.AddFS(os.DirFS(wrapper)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	zipped, err := Open(archive)
	if err != nil || zipped.Name != "Sample" || len(zipped.Effects) != 1 || zipped.Skipped != 1 {
		t.Fatalf("ZIP baseline: %v, %v", zipped, err)
	}
	for _, folder := range []string{wrapper, filepath.Join(wrapper, "Nested")} {
		got, err := Open(folder)
		if err != nil || !reflect.DeepEqual(got, zipped) {
			t.Fatalf("folder %q differs: %v", folder, err)
		}
	}
}

func TestOpenFolderDoesNotFollowSymlinks(t *testing.T) {
	external := t.TempDir()
	writePackFixture(t, external, "Compatible.shader", folderShader)
	writePackFixture(t, external, "index.json", folderManifest)
	folder := t.TempDir()
	writePackFixture(t, folder, "index.json", folderManifest)
	if err := os.Symlink(filepath.Join(external, "Compatible.shader"), filepath.Join(folder, "link.shader")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(external, filepath.Join(folder, "linked-dir")); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(folder); err == nil || !strings.Contains(err.Error(), "no compatible") {
		t.Fatalf("linked shader or folder imported: %v", err)
	}
}

func TestOpenFolderRejectsMultipleManifests(t *testing.T) {
	folder := t.TempDir()
	writePackFixture(t, folder, "First/index.json", folderManifest)
	writePackFixture(t, folder, "Second/index.json", folderManifest)
	if _, err := Open(folder); err == nil || !strings.Contains(err.Error(), "Only one Spectra pack") {
		t.Fatalf("multiple manifests were not rejected: %v", err)
	}
}
