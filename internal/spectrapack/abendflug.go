package spectrapack

import (
	"bytes"
	"errors"
	"image/png"
	"path"
)

const (
	abendflugShader       = "Wunderkammer/FX 09 Abendflug"
	legacyAbendflugShader = "Esska/Spectra VJ/" + abendflugShader
	abendflugTexture      = "Textures/AbendflugData.png"
	maxSimulationPNG      = 20 << 20
)

func needsAbendflugTexture(shader string) bool {
	return shader == abendflugShader || shader == legacyAbendflugShader
}

// readAbendflugTexture locates the standalone packed data file exported with
// Wunderkammer. Accept only the known layout; an arbitrary Unity material is
// not supported. The caller only invokes this for the known shader.
func readAbendflugTexture(files []packEntry, root string) ([]byte, error) {
	name := path.Join(root, abendflugTexture)
	for _, f := range files {
		if f.name != name {
			continue
		}
		data, err := f.read(maxSimulationPNG)
		if err != nil {
			return nil, err
		}
		info, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || info.Width != 2048 || info.Height != 3896 {
			return nil, errors.New("unrecognized Abendflug simulation layout")
		}
		return data, nil
	}
	return nil, errors.New("Abendflug simulation texture not found")
}
