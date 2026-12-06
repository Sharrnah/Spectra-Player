package nativevisual

import (
	"image"
	"image/color"
	"testing"
	"time"
)

func TestDissolveIsSmoothAndDoesNotMutateOutgoingFrame(t *testing.T) {
	old := image.NewRGBA(image.Rect(0, 0, 1, 1))
	old.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	first := time.Unix(1, 0)
	d := dissolve{from: old, started: first}
	for _, test := range []struct {
		elapsed time.Duration
		red     uint8
	}{
		{0, 255},
		{dissolveDuration / 2, 128},
		{dissolveDuration, 0},
	} {
		fresh := image.NewRGBA(old.Bounds())
		fresh.SetRGBA(0, 0, color.RGBA{B: 255, A: 255})
		d.blend(fresh, first.Add(test.elapsed))
		got := fresh.RGBAAt(0, 0)
		if got.R != test.red || got.B != 255-test.red || got.A != 255 {
			t.Fatalf("at %v got %+v", test.elapsed, got)
		}
	}
	if d.from != nil || old.RGBAAt(0, 0).R != 255 {
		t.Fatal("effect did not release outgoing frame or did mutate it")
	}
}

func TestAlternateVisualTransitions(t *testing.T) {
	old := image.NewRGBA(image.Rect(0, 0, 100, 1))
	for x := 0; x < 100; x++ {
		old.SetRGBA(x, 0, color.RGBA{R: 255, A: 255})
	}
	start := time.Unix(1, 0)
	for _, style := range []Transition{DipToBlack, SoftWipe, Cut} {
		fresh := image.NewRGBA(old.Bounds())
		for x := 0; x < 100; x++ {
			fresh.SetRGBA(x, 0, color.RGBA{B: 255, A: 255})
		}
		d := dissolve{from: old, started: start, style: style}
		d.blend(fresh, start.Add(dissolveDuration/2))
		l, m, r := fresh.RGBAAt(0, 0), fresh.RGBAAt(50, 0), fresh.RGBAAt(99, 0)
		switch style {
		case DipToBlack:
			if l != (color.RGBA{A: 255}) || r != l {
				t.Fatalf("dip midpoint not black: %v %v", l, r)
			}
		case SoftWipe:
			if l.B != 255 || r.R != 255 || m.R == 0 || m.B == 0 {
				t.Fatalf("no soft spatial blend: %v %v %v", l, m, r)
			}
		case Cut:
			if m.B != 255 || d.from != nil {
				t.Fatal("cut still retained the previous image")
			}
		}
	}
}

func TestRandomTransitionOnlyChoosesSoftStylesWithoutRepeating(t *testing.T) {
	for _, previous := range []Transition{Dissolve, DipToBlack, SoftWipe, Cut} {
		wantCount := 2
		if previous == Cut {
			wantCount = 3
		}
		chosen := make(map[Transition]bool)
		for index := range wantCount {
			next := Random.resolve(previous, func(count int) int {
				if count != wantCount {
					t.Fatalf("previous %v: got %d choices, want %d", previous, count, wantCount)
				}
				return index
			})
			if next == previous || next == Cut || next == Random || chosen[next] {
				t.Fatalf("previous %v: invalid or repeated choice %v", previous, next)
			}
			chosen[next] = true
		}
	}
	for _, fixed := range []Transition{Dissolve, DipToBlack, SoftWipe, Cut} {
		if fixed.resolve(fixed, func(int) int { t.Fatal("fixed style used random selection"); return 0 }) != fixed {
			t.Fatalf("fixed selection changed: %v", fixed)
		}
	}
}
