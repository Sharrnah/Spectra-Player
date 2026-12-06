package player

import (
	"math"
	"testing"
)

func TestVisualBeatClockDoesNotRewindBetweenDetectedBeats(t *testing.T) {
	a := newAnalyzer()
	const blocks = 150
	var samples [blockSize][2]float64
	var last float64
	reachedEndBeforeNextBeat := false

	for block := range blocks {
		// One loud bass pulse per second is slower than the initial
		// tempo estimate. Leave a loud pulse out to simulate a break.
		for i := range samples {
			pulse := block == 5 || block == 48 || block == 135
			x := 0.0
			if pulse {
				x = 0.85 * math.Sin(2*math.Pi*70*float64(i)/float64(Rate))
			}
			samples[i] = [2]float64{x, x}
		}
		a.push(samples[:])
		f := a.levels
		if f.Phase < 0 || f.Phase > 1 {
			t.Fatalf("block %d: phase %g out of range", block, f.Phase)
		}
		clock := float64(f.Count) + f.Phase
		if clock < last {
			t.Fatalf("block %d: visual clock rewound from %.3f to %.3f without a seek", block, last, clock)
		}
		reachedEndBeforeNextBeat = reachedEndBeforeNextBeat || f.Count == 1 && f.Phase == 1
		last = clock
	}
	if a.levels.Count != 3 || !reachedEndBeforeNextBeat {
		t.Fatalf("fixture didn't exercise late / missed beats: count=%d, held=%t", a.levels.Count, reachedEndBeforeNextBeat)
	}
}
