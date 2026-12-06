package nativevisual

import (
	"bytes"
	"errors"
	"image"
	"image/png"

	"github.com/go-gl/gl/v3.3-core/gl"
)

const simulationWidth, simulationHeight = 2048, 3896

// The PNG stores numeric simulation values, including in its alpha bytes.
// Using formatted RGBA conversion would premultiply the other three channels.
func decodeSimulation(data []byte) (*image.NRGBA, error) {
	if len(data) > 20<<20 {
		return nil, errors.New("simulation texture exceeds size limit")
	}
	reader := bytes.NewReader(data)
	info, err := png.DecodeConfig(reader)
	if err != nil {
		return nil, err
	}
	if info.Width != simulationWidth || info.Height != simulationHeight {
		return nil, errors.New("unsupported simulation texture dimensions")
	}
	_, _ = reader.Seek(0, 0)
	img, err := png.Decode(reader)
	if err != nil {
		return nil, err
	}
	nrgba, ok := img.(*image.NRGBA)
	if !ok || nrgba.Stride != 4*simulationWidth {
		return nil, errors.New("unsupported simulation texture layout")
	}
	return nrgba, nil
}

func uploadSimulation(data []byte) (uint32, error) {
	var maxSize int32
	gl.GetIntegerv(gl.MAX_TEXTURE_SIZE, &maxSize)
	if maxSize < max(simulationWidth, simulationHeight) {
		return 0, errors.New("graphics driver texture limit is too small for Abendflug")
	}
	frame, err := decodeSimulation(data)
	if err != nil {
		return 0, err
	}
	var texture uint32
	gl.GenTextures(1, &texture)
	gl.ActiveTexture(gl.TEXTURE0)
	gl.BindTexture(gl.TEXTURE_2D, texture)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE)
	gl.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)
	gl.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, simulationWidth, simulationHeight, 0, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(frame.Pix))
	gl.BindTexture(gl.TEXTURE_2D, 0)
	if gl.GetError() != gl.NO_ERROR {
		gl.DeleteTextures(1, &texture)
		return 0, errors.New("graphics driver could not load Abendflug simulation")
	}
	return texture, nil
}
