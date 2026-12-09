package player

import (
	"math"
	"testing"

	"example.local/spectra-player/internal/videomedia"
	"github.com/gopxl/beep/v2"
)

func TestPlaybackVolumeBoost(t *testing.T) {
	for _, tt := range []struct {
		name string
		gain float64
		want [][2]float64
	}{
		{"unity", 1, [][2]float64{{.25, -.25}, {.75, -.75}}},
		{"boost", 1.5, [][2]float64{{.375, -.375}, {1, -1}}},
		{"bounded gain", 3, [][2]float64{{.375, -.375}, {1, -1}}},
		{"mute", 0, [][2]float64{{0, 0}, {0, 0}}},
		{"invalid preference", math.NaN(), [][2]float64{{.1875, -.1875}, {.5625, -.5625}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := New()
			e.SetVolume(tt.gain)
			e.playing = true
			e.stream = beep.StreamerFunc(func(samples [][2]float64) (int, bool) {
				samples[0] = [2]float64{.25, -.25}
				samples[1] = [2]float64{.75, -.75}
				return 2, true
			})
			result := make([][2]float64, 2)
			e.Stream(result)
			for i := range result {
				if result[i] != tt.want[i] {
					t.Fatalf("sample %d = %v, want %v", i, result[i], tt.want[i])
				}
			}
		})
	}
}

func TestVideoGainIsSeparateAndLimitsPeaks(t *testing.T) {
	e := New()
	e.SetVolume(.5)
	e.SetVideoVolume(99)
	e.playing = true
	input := [][2]float64{{.1, -.1}, {.9, -.45}}
	e.stream = beep.StreamerFunc(func(samples [][2]float64) (int, bool) { return copy(samples, input), true })
	output := make([][2]float64, len(input))
	e.video = &videomedia.Source{}
	e.Stream(output)
	if output[0] != ([2]float64{.4, -.4}) {
		t.Fatalf("quiet video at maximum should receive linear gain: %v", output[0])
	}
	if output[1][0] <= .9 || output[1][0] >= 1 || output[1][1] != -.5*output[1][0] {
		t.Fatalf("loud peaks should be softly limited and preserve stereo balance: %v", output[1])
	}
	e.video = nil
	e.Stream(output)
	if output[0] != ([2]float64{.05, -.05}) || output[1] != ([2]float64{.45, -.225}) {
		t.Fatalf("music gain changed after returning from video: %v", output)
	}
	e.video = &videomedia.Source{}
	e.SetVideoVolume(0)
	e.Stream(output)
	if output[0] != ([2]float64{}) || output[1] != ([2]float64{}) {
		t.Fatalf("muted video leaked audio: %v", output)
	}
}
