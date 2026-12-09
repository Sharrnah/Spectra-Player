package player

import "math"

// boostVideoSamples leaves quiet samples linear. A soft knee rounds only the
// loud peaks instead of hard clipping. Both channels receive the same peak
// reduction so the stereo balance is preserved.
func boostVideoSamples(samples [][2]float64, gain float64) {
	headroom := min(.2, .2*(gain-1))
	knee := 1 - headroom
	for i, frame := range samples {
		left, right := frame[0]*gain, frame[1]*gain
		peak := max(math.Abs(left), math.Abs(right))
		if peak > knee {
			over := peak - knee
			scale := (knee + headroom*over/(headroom+over)) / peak
			left, right = left*scale, right*scale
		}
		samples[i] = [2]float64{left, right}
	}
}
