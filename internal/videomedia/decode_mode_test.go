package videomedia

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHardwareFrameDecoderProfiles(t *testing.T) {
	dir := t.TempDir()
	s := &Source{ffmpeg: filepath.Join(dir, "ffmpeg"), videoCodec: "h264", videoPixel: "yuv420p"}
	helper := filepath.Join(dir, "ffmpeg-hw")
	if err := os.WriteFile(helper, []byte{}, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		osName string
		want   frameDecoder
	}{
		{"windows", frameDecoder{mode: DecodeModeD3D11VA, tool: s.ffmpeg, surface: "d3d11", transfer: "nv12"}},
		{"linux", frameDecoder{mode: DecodeModeVAAPI, tool: helper, surface: "vaapi", transfer: "nv12"}},
		{"darwin", frameDecoder{mode: DecodeModeSoftware, tool: s.ffmpeg}},
	} {
		if got := s.frameDecoder(tc.osName, true); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.osName, got, tc.want)
		}
	}
	s.videoPixel = "yuv420p10le"
	if got := s.frameDecoder("windows", true); got.transfer != "p010le" || !got.hardware() {
		t.Errorf("expected 10-bit hardware transfer, got %+v", got)
	}
	if got := s.frameDecoder("windows", false); got.hardware() {
		t.Errorf("hardware decoding is opt-in: %+v", got)
	}
	s.videoRotated = true
	if got := s.frameDecoder("windows", true); got.hardware() {
		t.Errorf("rotated video should use software: %+v", got)
	}
	s.videoRotated = false
	s.videoCodec = "prores"
	if got := s.frameDecoder("linux", true); got.hardware() {
		t.Errorf("unsupported codec should use software: %+v", got)
	}
}

func TestHardwareFrameFallbackUsesCurrentClock(t *testing.T) {
	s := &Source{Width: 128, Height: 72, Seconds: 2, ffmpeg: "normal"}
	var gotModes []DecodeMode
	var routes []frameDecoder
	var starts []float64
	clock := 0.125
	attempt := frameDecoder{mode: DecodeModeVAAPI, tool: "optional", surface: "vaapi", transfer: "nv12"}
	err := s.runFrames(context.Background(), clock, func() float64 { return clock }, nil, attempt, func(mode DecodeMode) {
		gotModes = append(gotModes, mode)
	}, func(_ context.Context, start float64, _ func() float64, _ func(*Frame), _ time.Time, _ *frameBuffers, d frameDecoder, decoded func()) (float64, error) {
		routes = append(routes, d)
		starts = append(starts, start)
		decoded()
		decoded()
		switch len(starts) {
		case 1:
			clock = 0.75
			return 0, errors.New("GPU stopped midstream")
		case 2:
			return 1.25, nil // ordinary catch-up does not retry hardware
		default:
			return 0, nil
		}
	})
	sw := frameDecoder{mode: DecodeModeSoftware, tool: s.ffmpeg}
	if err != nil || !slices.Equal(starts, []float64{0.125, 0.75, 1.25}) || !slices.Equal(routes, []frameDecoder{attempt, sw, sw}) ||
		!slices.Equal(gotModes, []DecodeMode{DecodeModeVAAPI, DecodeModeSoftware}) {
		t.Fatalf("modes %v, routes %v, starts %v, error %v", gotModes, routes, starts, err)
	}
}

func TestHardwareFrameCancelDoesNotRestart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &Source{}
	calls := 0
	err := s.runFrames(ctx, 0, func() float64 { return 0 }, nil, frameDecoder{surface: "d3d11"}, nil,
		func(context.Context, float64, func() float64, func(*Frame), time.Time, *frameBuffers, frameDecoder, func()) (float64, error) {
			calls++
			cancel()
			return 0, errors.New("process killed")
		})
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("cancel returned %v after %d attempts", err, calls)
	}
}

func TestHardwareFrameSubprocessFallback(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("requires FFmpeg and ffprobe")
		}
	}
	s, err := openFixture(filepath.Join("testdata", "playback.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	decoder := frameDecoder{mode: "not-an-ffmpeg-accelerator", tool: s.ffmpeg, surface: "vaapi", transfer: "nv12"}
	testFrameRoute(t, s, decoder, DecodeModeSoftware)
}

func TestD3D11VAFrameOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" || os.Getenv("SPECTRA_TEST_D3D11VA") != "1" {
		t.Skip("requires the Windows D3D11VA test opt-in, a compatible decoder and GPU")
	}
	s, err := openFixture(filepath.Join("testdata", "playback.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	testFrameRoute(t, s, s.frameDecoder("windows", true), DecodeModeD3D11VA)
}

func testFrameRoute(t *testing.T, s *Source, decoder frameDecoder, want DecodeMode) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	const seek = 0.625
	var frames int
	var modes []DecodeMode
	err := s.runFrames(ctx, seek, func() float64 { return seek }, func(frame *Frame) {
		defer frame.Release()
		frames++
		if frame.Position != seek || frame.Image.Bounds().Dx() != s.Width {
			t.Errorf("unexpected frame at %v with dimensions %v", frame.Position, frame.Image.Bounds())
		}
		cancel()
	}, decoder, func(mode DecodeMode) { modes = append(modes, mode) }, s.framesAt)
	if !errors.Is(err, context.Canceled) || frames != 1 || !slices.Equal(modes, []DecodeMode{want}) {
		t.Fatalf("wanted one %s frame, got %d from modes %v, error %v", want, frames, modes, err)
	}
}

func TestHardwareFrameWatchdogBoundsReadAndProcessExit(t *testing.T) {
	if os.Getenv("SPECTRA_STALLED_TEST_PROCESS") == "1" {
		time.Sleep(time.Minute)
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"silent child", "EOF from live child"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			deadline, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			ctx, cancel := context.WithCancel(deadline)
			defer cancel()
			cmd := exec.CommandContext(ctx, exe, "-test.run=^TestHardwareFrameWatchdogBoundsReadAndProcessExit$")
			cmd.Env = append(os.Environ(), "SPECTRA_STALLED_TEST_PROCESS=1")
			configureProcess(cmd)
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err = cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer out.Close()
			if name == "EOF from live child" {
				// Inject EOF without relying on child stdout handle inheritance
				// semantics. Keep the actual process alive for the Wait call.
				out = io.NopCloser(strings.NewReader(""))
			}
			p := &process{cmd: cmd, out: out}
			defer p.close()
			err = p.readFrame(make([]byte, 4), cancel, 150*time.Millisecond)
			if !errors.Is(err, context.DeadlineExceeded) || deadline.Err() != nil {
				t.Fatalf("watchdog returned %v (emergency deadline %v)", err, deadline.Err())
			}
		})
	}
}
