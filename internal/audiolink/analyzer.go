// Package audiolink implements the Unity AudioLink waveform-to-DFT-to-4-band
// path used by Spectra VJ packs. See COMPATIBILITY.md for the pinned reference
// and deliberate desktop host choices. Feed continuous 48 kHz stereo PCM.
package audiolink

import "math"

const (
	SampleRate  = 48000
	historyRate = 90
	Width       = 128
	Bins        = 2 * Width
	dftSamples  = 1534 // integer quotient of AUDIOLINK_SAMPHIST / 2
	waveSize    = 2048 // one Unity GetOutputData(4096) block at half rate
)

// Frame is a coherent, value-copyable snapshot. Shader gain is applied after
// analysis and never feeds back into the raw texture values.
type Frame struct {
	DFT      [Bins][4]float32
	history  [Width][4]float32
	head     int
	Ready    bool
	Fraction float32
}

func (f *Frame) Band(delay int) [4]float32 {
	if delay < 0 || delay >= Width {
		return [4]float32{}
	}
	return f.history[(f.head-delay+Width)%Width]
}

func (f *Frame) History() (v [Width][4]float32) {
	for i := range v {
		v[i] = f.Band(i)
	}
	return v
}

// Inputs is the mapping in SpectraVJCommon.cginc SVJ_Setup, before reactivity.
func (f *Frame) Inputs() (beat, bass, mid, high float64) {
	b := f.Band(0)
	return float64(b[0]), float64((b[0] + f.Band(1)[0] + f.Band(2)[0] + f.Band(3)[0]) * .25),
		float64((b[1] + b[2]) * .5), float64(b[3])
}

type Analyzer struct {
	Frame    Frame
	wave     [waveSize][2]float32 // stereo means over successive pairs of samples
	tail     int
	first    [2]float32
	odd      bool
	phase    int
	envelope float64
}

// Push never allocates and uses a sample clock, independent of render FPS and
// caller chunk size. The audio path runs before user-selected output volume.
func (a *Analyzer) Push(samples [][2]float64) {
	for _, pair := range samples {
		if !a.odd {
			a.first = [2]float32{float32(pair[0]), float32(pair[1])}
		} else {
			a.wave[a.tail] = [2]float32{(a.first[0] + float32(pair[0])) * .5, (a.first[1] + float32(pair[1])) * .5}
			a.tail = (a.tail + 1) % waveSize
		}
		a.odd = !a.odd
		a.phase += historyRate
		if a.phase >= SampleRate {
			a.phase -= SampleRate
			a.step()
		}
	}
	a.Frame.Fraction = float32(a.phase) / SampleRate
}

func clamp(x, low, high float64) float64 { return min(high, max(low, x)) }

// The source DFT has a different triangular window for every log-spaced bin.
// The kernels are immutable: pay for sin/cos and normalization once, not on
// the real-time audio thread. Trim zero-weight tails from low-Q windows.
type kernel struct {
	start int
	taps  [][2]float32
}

var bank = makeBank()

func makeBank() (bank [Bins]kernel) {
	for note := range bank {
		hz := 13.75 * math.Exp2(float64(note)/24)
		cycles := hz / (SampleRate / 2)
		half := 4 / cycles
		middle := float64(dftSamples) - half
		start := max(0, int(math.Floor(middle-half))+1)
		taps := make([][2]float32, dftSamples-start)
		var sum float64
		for i := range taps {
			sum += max(0, half-math.Abs(float64(i+start)-middle))
		}
		scale := 2.5 * (1 + 5*trebleCorrection[min(note, len(trebleCorrection)-1)]) / sum
		for i := range taps {
			idx := float64(i + start)
			w := max(0, half-math.Abs(idx-middle)) * scale
			s, c := math.Sincos(2 * math.Pi * cycles * (idx - 3069.0/2))
			taps[i] = [2]float32{float32(w * s), float32(w * c)}
		}
		bank[note] = kernel{start, taps}
	}
	return
}

func (a *Analyzer) step() {
	var mono [dftSamples]float32
	div := a.envelope + .1
	var peak float64
	for i := range mono {
		p := a.wave[(a.tail+i)%waveSize]
		m := clamp(float64(p[0]+p[1])*.5/div, -2, 2)
		mono[i] = float32(m)
		if i < 1024 {
			// Unity's scalar autogain takes the x (left) VU result. Its
			// mono and stereo-difference waveform fields clamp separately.
			diff := clamp(float64(p[0]-p[1])*.5/div, -2, 2)
			peak = max(peak, math.Abs(m+diff)*div)
		}
	}
	keep := .995
	if peak > a.envelope {
		keep = .5
	}
	a.envelope = peak + (a.envelope-peak)*keep

	var sums [4]float64
	// Default prefab splits mapped over [floor(.123*240),240).
	edges := [...]int{29, 82, 134, 187, 240}
	band := 0
	for n, k := range bank {
		var ss, cc float32
		data := mono[k.start:]
		for i, t := range k.taps {
			x := data[i]
			ss += x * t[0]
			cc += x * t[1]
		}
		raw := float32(math.Sqrt(float64(ss*ss + cc*cc)))
		filt := raw*.55 + a.Frame.DFT[n][2]*.45
		// The prefab's bass and treble EQ gains both default to 1.
		a.Frame.DFT[n] = [4]float32{raw, filt, filt, float32(math.Atan2(float64(cc), float64(ss)))}
		if n >= edges[0] && n < edges[4] {
			if n >= edges[band+1] {
				band++
			}
			sums[band] += float64(filt)
		}
	}
	prev := a.Frame.Band(0)
	a.Frame.head = (a.Frame.head + 1) % Width
	for b, sum := range sums {
		a.Frame.history[a.Frame.head][b] = float32(response(sum/float64(edges[b+1]-edges[b]), float64(prev[b])))
	}
	a.Frame.Ready = true
}

var contrastSlope = math.Tan(1.57 * .63)

func response(m, last float64) float64 {
	// HLSL saturate(NaN) is zero. Keep the upstream transfer curve even
	// at high amplitude; don't introduce an extra clipping plateau.
	const logAmount = .68 * .68 * .68 * .68
	arg := 1.1 + logAmount*(1-m)
	if arg <= 0 {
		m = 0
	} else {
		m = clamp(m*math.Log(1.1)/math.Log(arg), 0, 1)
	}
	m = clamp((m/(.45*.45))*(1+contrastSlope)+(.62-1)*contrastSlope, 0, 1)
	last -= .75 * .75 * .75
	d := last - 1
	last = clamp(last*(.25+.75*d*d*d*d), 0, 1)
	return max(m, last)
}
