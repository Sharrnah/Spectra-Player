package main

import (
	"os"
	"path/filepath"
	"strings"

	"example.local/spectra-player/internal/spectrapack"
	"fyne.io/fyne/v2"
)

// A drop can contain visuals packs and audio at the same time.
func classifyDrop(files []fyne.URI) (packs, media []string) {
	for _, uri := range files {
		local, err := localFile(uri)
		if err != nil {
			continue
		}
		info, err := os.Stat(local)
		isPack := strings.EqualFold(filepath.Ext(local), ".zip")
		if err == nil && info.IsDir() {
			isPack = spectrapack.HasFolderManifest(local)
		}
		if isPack {
			packs = append(packs, local)
		} else {
			media = append(media, local)
		}
	}
	return packs, media
}
