package videomedia

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
)

// DecodeMode identifies the decoder that successfully produced frames. Window
// compositing and shader rendering are independent of this setting.
type DecodeMode string

const (
	DecodeModeSoftware DecodeMode = "software"
	DecodeModeD3D11VA  DecodeMode = "d3d11va"
	DecodeModeVAAPI    DecodeMode = "vaapi"
)

type FrameOptions struct {
	// HardwareDecode tries the platform's default video decode device first.
	// Unsupported videos, devices, and builds use software decoding instead.
	HardwareDecode bool
	// DecodeModeChanged runs on the decoder goroutine, after a complete frame
	// arrives from the new decoder. The callback must not perform blocking UI work.
	DecodeModeChanged func(DecodeMode)
}

type frameDecoder struct {
	mode     DecodeMode
	tool     string
	surface  string
	transfer string
}

func (d frameDecoder) hardware() bool { return d.surface != "" }

func (s *Source) frameDecoder(osName string, enable bool) frameDecoder {
	decoder := frameDecoder{mode: DecodeModeSoftware, tool: s.ffmpeg}
	// The existing FFmpeg path applies rotation before the user filter graph.
	// Keep it intact for rotated videos instead of passing GPU surfaces to it.
	if !enable || s.videoRotated || (osName != "windows" && osName != "linux") {
		return decoder
	}
	switch s.videoCodec {
	case "h264", "hevc", "vp9":
	default:
		return decoder
	}
	switch s.videoPixel {
	case "yuv420p", "yuvj420p":
		decoder.transfer = "nv12"
	case "yuv420p10le":
		decoder.transfer = "p010le"
	default:
		return decoder
	}
	switch osName {
	case "windows":
		decoder.mode, decoder.surface = DecodeModeD3D11VA, "d3d11"
	case "linux":
		decoder.mode, decoder.surface = DecodeModeVAAPI, "vaapi"
		// Prefer a separately built helper when supplied. If a Linux host lacks
		// its VA-API dependencies, the normal bundled CPU binary still runs.
		helper := filepath.Join(filepath.Dir(s.ffmpeg), "ffmpeg-hw")
		if f, err := os.Stat(helper); err == nil && f.Mode().IsRegular() {
			decoder.tool = helper
		}
	}
	return decoder
}

func (s *Source) FramesWithOptions(ctx context.Context, start float64, clock func() float64, draw func(*Frame), options FrameOptions) error {
	return s.runFrames(ctx, start, clock, draw, s.frameDecoder(runtime.GOOS, options.HardwareDecode), options.DecodeModeChanged, s.framesAt)
}
