package audiolink

import (
	"encoding/csv"
	"math"
	"os"
	"strconv"
	"testing"
)

func sample(i int) [2]float64 {
	tri := func(p int) int {
		v := 2*(i%p) - p
		if v < 0 {
			v = -v
		}
		return 2*v*16384/p - 16384
	}
	x := 0
	if i%24000 < 18800 {
		switch i / 24000 % 5 {
		case 0:
			x = tri(600)
		case 1:
			x = tri(160)
		case 2:
			x = tri(40)
		case 3:
			x = tri(10)
		case 4:
			x = (tri(400) + tri(24)) >> 1
		}
	}
	l := float64(x) / 32768
	r := l
	if i/24000%5 == 4 {
		r = -l
	}
	return [2]float64{l, r}
}

func TestSamePCMShaderReference(t *testing.T) {
	f, err := os.Open("testdata/golden.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var a Analyzer
	var pos int
	var maxBand, maxDFT float64
	for _, row := range rows[1:] {
		tick, err := strconv.Atoi(row[0])
		if err != nil {
			t.Fatal(err)
		}
		end := (tick*SampleRate + 89) / 90
		for pos < end {
			var block [257][2]float64
			n := min(257, end-pos)
			for i := range n {
				block[i] = sample(pos + i)
			}
			a.Push(block[:n])
			pos += n
		}
		b := a.Frame.Band(0)
		values := append([]float32{}, b[:]...)
		for _, i := range []int{31, 83, 135, 188, 226, 240} {
			values = append(values, a.Frame.DFT[i][0])
		}
		for i, v := range values {
			want, err := strconv.ParseFloat(row[i+1], 64)
			if err != nil {
				t.Fatal(err)
			}
			e := math.Abs(float64(v) - want)
			if i < 4 {
				maxBand = max(maxBand, e)
			} else {
				maxDFT = max(maxDFT, e)
			}
			if math.IsNaN(e) || e > .00002 {
				t.Fatalf("tick %d channel %d: got %.9f want %.9f", tick, i, v, want)
			}
		}
	}
	t.Logf("%d checkpoints; maximum absolute errors vs direct shader equations: bands %.3g, DFT taps %.3g", len(rows)-1, maxBand, maxDFT)
}

func TestBandClockInputsAndChunking(t *testing.T) {
	pcm := make([][2]float64, 8*SampleRate/3+93)
	for i := range pcm {
		pcm[i] = sample(i)
	}
	var batch, one Analyzer
	batch.Push(pcm)
	var recent [Width][4]float32
	ticks := 0
	for i := range pcm {
		one.Push(pcm[i : i+1])
		if (i+1)*90/SampleRate != ticks {
			ticks++
			recent[ticks%Width] = one.Frame.Band(0)
		}
	}
	if batch.Frame != one.Frame {
		t.Fatal("depends on decoder chunk size")
	}
	h := batch.Frame.History()
	for i, v := range h {
		if v != recent[(ticks+Width-i)%Width] {
			t.Fatalf("wrong history age %d", i)
		}
	}
	beat, bass, mid, high := batch.Frame.Inputs()
	want := [4]float64{float64(h[0][0]), float64((h[0][0] + h[1][0] + h[2][0] + h[3][0]) * .25), float64((h[0][1] + h[0][2]) * .5), float64(h[0][3])}
	if [4]float64{beat, bass, mid, high} != want {
		t.Fatalf("wrong pack mapping")
	}
	phase := float32(len(pcm)*90%SampleRate) / SampleRate
	if !batch.Frame.Ready || batch.Frame.Fraction != phase {
		t.Fatalf("history clock: %v, want %v", batch.Frame.Fraction, phase)
	}
}

func BenchmarkAnalyzerOneSecond(b *testing.B) {
	var a Analyzer
	pcm := make([][2]float64, SampleRate)
	for i := range pcm {
		pcm[i] = sample(i)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		a.Push(pcm)
	}
}
