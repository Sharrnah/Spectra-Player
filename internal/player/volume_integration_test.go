//go:build spectra_dev_ffmpeg

package player

import (
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestVideoAndAudioFilesUseSameGainForTheSamePCM(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg not available to generate PCM fixtures")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not available")
	}
	for _, channels := range []int{1, 2} {
		t.Run(fmt.Sprint(channels), func(t *testing.T) {
			dir := t.TempDir()
			wav, video := filepath.Join(dir, "source.wav"), filepath.Join(dir, "muxed.mkv")
			fixture := func(args ...string) {
				t.Helper()
				if out, err := exec.Command(ffmpeg, append([]string{"-v", "error", "-nostdin"}, args...)...).CombinedOutput(); err != nil {
					t.Fatalf("fixture: %v: %s", err, out)
				}
			}
			fixture("-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=1", "-ac", fmt.Sprint(channels), "-c:a", "pcm_s16le", wav)
			fixture("-f", "lavfi", "-i", "color=black:size=64x64:rate=24:duration=1", "-i", wav,
				"-c:v", "mpeg4", "-threads:v", "1", "-c:a", "copy", "-shortest", video)
			rms := func(path string) float64 {
				t.Helper()
				e := New()
				defer e.Close()
				e.SetVolume(1)
				e.SetVideoVolume(1)
				if err := e.Load(path); err != nil {
					t.Fatal(err)
				}
				deadline := time.Now().Add(5 * time.Second)
				var sum float64
				block := make([][2]float64, 1024)
				for e.frames < 8192 {
					before := e.frames
					e.Stream(block)
					got := e.frames - before
					if got == 0 {
						if e.err != "" || !e.playing || time.Now().After(deadline) {
							t.Fatalf("audio stalled for %q: %q", path, e.err)
						}
						time.Sleep(time.Millisecond)
						continue
					}
					for _, s := range block[:got] {
						sum += s[0]*s[0] + s[1]*s[1]
					}
				}
				return math.Sqrt(sum / (2 * float64(e.frames)))
			}
			audioLevel, videoLevel := rms(wav), rms(video)
			deltaDB := 20 * math.Log10(videoLevel/audioLevel)
			t.Logf("%d channel(s) WAV %.5f, MKV %.5f, difference %.3f dB", channels, audioLevel, videoLevel, deltaDB)
			if math.Abs(deltaDB) > .05 {
				t.Fatalf("expected same gain for identical %d-channel PCM; difference %.3f dB", channels, deltaDB)
			}
		})
	}
}
