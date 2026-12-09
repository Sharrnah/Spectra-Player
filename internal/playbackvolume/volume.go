// Package playbackvolume holds the gain range shared by playback and its controls.
package playbackvolume

import "math"

const (
	Default  = 0.75
	Max      = 1.5
	MaxVideo = 4.0
)

func Clamp(gain float64) float64 { return clamp(gain, Max) }

func ClampVideo(gain float64) float64 { return clamp(gain, MaxVideo) }

func clamp(gain, maximum float64) float64 {
	if math.IsNaN(gain) || math.IsInf(gain, 0) {
		return Default
	}
	return min(max(gain, 0), maximum)
}
