package player

import (
	"example.local/spectra-player/internal/audiolink"
	"math"
)

const blockSize = 1024

type Features struct {
	Bass  float64 `json:"bass"`
	Mid   float64 `json:"mid"`
	High  float64 `json:"high"`
	Beat  float64 `json:"beat"`
	Phase float64 `json:"phase"`
	Count int     `json:"count"`
}

type analyzer struct {
	audioLink                  audiolink.Analyzer
	low, upper                 [2]float64
	bass, mid, treble          float64
	recent, lastBeat, interval float64
	total, count               int
	levels                     Features
}

func (a *analyzer) push(samples [][2]float64) {
	a.audioLink.Push(samples)
	for _, s := range samples {
		for channel, x := range s {
			a.low[channel] += 0.023 * (x - a.low[channel])
			a.upper[channel] += 0.265 * (x - a.upper[channel])
			a.bass += a.low[channel] * a.low[channel] * 0.5
			mid, high := a.upper[channel]-a.low[channel], x-a.upper[channel]
			a.mid += mid * mid * 0.5
			a.treble += high * high * 0.5
		}
		a.total++
		a.count++
		if a.count == blockSize {
			a.finish()
		}
	}
}

func (a *analyzer) finish() {
	bass := math.Sqrt(a.bass / blockSize)
	mid := math.Sqrt(a.mid / blockSize)
	high := math.Sqrt(a.treble / blockSize)
	t := float64(a.total) / float64(Rate)
	a.recent += 0.075 * (bass - a.recent)
	if bass > 0.020 && bass > a.recent*1.65 && t-a.lastBeat > 0.22 {
		gap := t - a.lastBeat
		if a.levels.Count > 0 && gap < 0.95 {
			a.interval += 0.24 * (gap - a.interval)
		}
		a.lastBeat = t
		a.levels.Count++
	}
	smooth := func(old, new float64) float64 {
		if new > old {
			return math.Min(1.0, new*0.68+old*0.32)
		}
		return old*0.80 + new*0.20
	}
	a.levels.Bass = smooth(a.levels.Bass, bass*4.5)
	a.levels.Mid = smooth(a.levels.Mid, mid*5)
	a.levels.High = smooth(a.levels.High, high*7)
	if a.levels.Count > 0 {
		elapsed := t - a.lastBeat
		a.levels.Beat = math.Exp(-elapsed * 10)
		// Count advances only on a detected beat. Hold at its end if
		// the next beat arrives late instead of rewinding the visual clock.
		a.levels.Phase = min(elapsed/a.interval, 1)
	}
	a.bass, a.mid, a.treble, a.count = 0, 0, 0, 0
}

func newAnalyzer() analyzer { return analyzer{interval: 0.5, lastBeat: -1} }
