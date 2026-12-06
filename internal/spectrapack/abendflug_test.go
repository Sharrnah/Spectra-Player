package spectrapack

import (
	"archive/zip"
	"bytes"
	"os"
	"testing"
)

func TestAbendflugTextureRejectsUnrelatedFiles(t *testing.T) {
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	entry, err := z.Create("Wunderkammer/Textures/AbendflugData.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = entry.Write([]byte("not png")); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = readAbendflugTexture(zipEntries(zr.File), "Phasefield"); err == nil {
		t.Fatal("unrelated path accepted")
	}
	if _, err = readAbendflugTexture(zipEntries(zr.File), "Wunderkammer"); err == nil {
		t.Fatal("non-image accepted")
	}
}

func TestAbendflugUploadedTexture(t *testing.T) {
	p := os.Getenv("SPECTRA_TEST_WUNDERKAMMER")
	if p == "" {
		t.Skip("set exact user-supplied Wunderkammer.zip")
	}
	z, err := zip.OpenReader(p)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	png, err := readAbendflugTexture(zipEntries(z.File), "Wunderkammer")
	if err != nil || len(png) != 15314166 {
		t.Fatalf("unexpected texture: %d bytes; %v", len(png), err)
	}
}
