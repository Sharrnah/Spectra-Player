package player

import (
	"math"
	"testing"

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
