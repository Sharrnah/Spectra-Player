package videomedia

import (
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

// Standard FFmpeg encoders only. No downloaded test material.
func fixture(t *testing.T, sound bool) string {
	t.Helper()
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("requires FFmpeg and ffprobe")
		}
	}
	path := filepath.Join(t.TempDir(), "example clip.MP4")
	args := []string{"-v", "error", "-nostdin", "-threads", "1", "-filter_threads", "1", "-f", "lavfi", "-i", "testsrc2=size=128x72:rate=30:duration=2"}
	if sound {
		args = append(args, "-itsoffset", "0.5", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=1", "-c:a", "aac")
	}
	args = append(args, "-c:v", "mpeg4", "-threads:v", "1", path)
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v: %s", err, out)
	}
	return path
}
func collect(t *testing.T, a *Audio, count int) [][2]float64 {
	t.Helper()
	dst := make([][2]float64, count)
	deadline := time.Now().Add(5 * time.Second)
	for n := 0; n < len(dst); {
		got, ok := a.Stream(dst[n:])
		n += got
		if !ok {
			t.Fatalf("decoder ended at %d/%d: %v", n, len(dst), a.Err())
		}
		if got == 0 {
			if time.Now().After(deadline) {
				t.Fatal("decoder timed out")
			}
			time.Sleep(time.Millisecond)
		}
	}
	return dst
}
func peak(block [][2]float64) float64 {
	var p float64
	for _, s := range block {
		p = math.Max(p, math.Abs(s[0]))
	}
	return p
}

func TestOptionalTools(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.mp4")
	if err := os.WriteFile(p, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := openWith(p, func() (toolPaths, error) { return colocatedTools(filepath.Join(filepath.Dir(p), "not installed")) }); !errors.Is(err, ErrTools) {
		t.Fatal(err)
	}
}
func TestDecodeAudioTracksOnContainerTimeline(t *testing.T) {
	for _, sound := range []bool{false, true} {
		path := fixture(t, sound)
		s, err := openFixture(path)
		if err != nil {
			t.Fatal(err)
		}
		if s.Width != 128 || s.Height != 72 || math.Abs(s.Seconds-2) > .05 {
			t.Fatalf("%+v", s)
		}
		a := s.Audio()
		t.Cleanup(func() { a.Close() })
		data := collect(t, a, Rate*2)
		if peak(data[:Rate/4]) > 0.001 || peak(data[Rate*7/4:]) > 0.001 {
			t.Fatal("leading/trailing silence lost")
		}
		if (peak(data[Rate*3/4:Rate]) > .01) != sound {
			t.Fatal("expected audio in aligned middle of clip")
		}
		if err = a.Seek(Rate * 3 / 4); err != nil {
			t.Fatal(err)
		}
		if (peak(collect(t, a, Rate/10)) > .01) != sound {
			t.Fatal("seek did not preserve source timeline")
		}
		a.Close()
	}
}
func TestVideoUsesAudioClockAndCanCancelWhilePaused(t *testing.T) {
	s, err := openFixture(fixture(t, false))
	if err != nil {
		t.Fatal(err)
	}
	var ms atomic.Int64
	got := make(chan uint32, 24)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	ended := make(chan error, 1)
	go func() {
		ended <- s.Frames(ctx, 0, func() float64 { return float64(ms.Load()) / 1000 }, func(frame *Frame) {
			defer frame.Release()
			var sum uint32
			for _, v := range frame.Image.Pix {
				sum = sum*31 + uint32(v)
			}
			got <- sum
		})
	}()
	var first uint32
	select {
	case first = <-got:
	case err := <-ended:
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal("no frame")
	}
	select {
	case <-got:
		t.Fatal("picture advanced while paused")
	case <-time.After(100 * time.Millisecond):
	}
	ms.Store(500)
	select {
	case second := <-got:
		if second == first {
			t.Fatal("picture didn't advance on seek")
		}
	case <-ctx.Done():
		t.Fatal("no updated picture")
	}
	cancel()
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Fatal("decoder did not cancel")
	}
}

// The installed pair takes precedence. Tests of the decoder can otherwise use
// their host tooling regardless of whether a developer build tag is set.
func openFixture(path string) (*Source, error) {
	return openWith(path, func() (toolPaths, error) {
		if tools, err := installedTools(); err == nil {
			return tools, nil
		}
		ff, err := exec.LookPath("ffmpeg")
		if err != nil {
			return toolPaths{}, err
		}
		fp, err := exec.LookPath("ffprobe")
		if err != nil {
			return toolPaths{}, err
		}
		return toolPaths{ff, fp}, nil
	})
}

func TestColocatedDecoderPair(t *testing.T) {
	base := t.TempDir()
	player := filepath.Join(base, "Spectra Player")
	if err := os.WriteFile(player, nil, 0700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, toolDirectory)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	ff := filepath.Join(dir, "ffmpeg"+suffix)
	fp := filepath.Join(dir, "ffprobe"+suffix)
	if err := os.WriteFile(ff, nil, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := colocatedTools(player); !errors.Is(err, ErrTools) {
		t.Fatal("accepted incomplete pair", err)
	}
	if err := os.WriteFile(fp, nil, 0700); err != nil {
		t.Fatal(err)
	}
	got, err := colocatedTools(player)
	if err != nil || got != (toolPaths{ff, fp}) {
		t.Fatalf("%v: %v", got, err)
	}
	if _, err := colocatedTools("Spectra Player"); !errors.Is(err, ErrTools) {
		t.Fatal("accepted working directory lookup", err)
	}
}

func TestVideoDropsLateFramesAndRecoversAfterClockJump(t *testing.T) {
	s, err := openFixture(fixture(t, false))
	if err != nil {
		t.Fatal(err)
	}
	var ms atomic.Int64
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	t.Cleanup(cancel)
	got := make(chan float64, FPS)
	ended := make(chan error, 1)
	go func() {
		ended <- s.Frames(ctx, 0, func() float64 { return float64(ms.Load()) / 1000 }, func(frame *Frame) {
			defer frame.Release()
			got <- frame.Position
		})
	}()
	awaitFrame := func() float64 {
		t.Helper()
		select {
		case position := <-got:
			return position
		case err := <-ended:
			t.Fatalf("decoder ended before displaying a frame: %v", err)
		case <-ctx.Done():
			t.Fatal("decoder timed out")
		}
		return 0
	}
	if first := awaitFrame(); first != 0 {
		t.Fatalf("initial paused frame should be at zero, got %.3f", first)
	}
	time.Sleep(recoveryInterval)
	ms.Store(1400)
	if next := awaitFrame(); next < 1.4-MaxFrameLateness || next > 1.4 {
		t.Fatalf("picture outside the audio tolerance after a slow render: %.3f", next)
	}
	cancel()
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Fatal("decoder did not cancel")
	}
}
