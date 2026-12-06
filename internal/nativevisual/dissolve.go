package nativevisual

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"time"
)

const dissolveDuration = 750 * time.Millisecond

type Transition uint32

const (
	Dissolve Transition = iota
	DipToBlack
	SoftWipe
	Cut
	Random
)

// resolve chooses uniformly from the soft styles other than the one just
// shown. Fixed choices remain fixed, including the explicit hard cut.
func (t Transition) resolve(previous Transition, intn func(int) int) Transition {
	if t != Random {
		return t
	}
	var candidates [3]Transition
	n := 0
	for _, style := range [...]Transition{Dissolve, DipToBlack, SoftWipe} {
		if style != previous {
			candidates[n] = style
			n++
		}
	}
	return candidates[intn(n)]
}

// The outgoing image is immutable. No second GPU scene is needed for a
// transition, even if the previous shader is expensive.
type dissolve struct {
	from    *image.RGBA
	started time.Time
	style   Transition
}

func (d *dissolve) blend(frame *image.RGBA, now time.Time) {
	if d.from == nil {
		return
	}
	t := float64(now.Sub(d.started)) / float64(dissolveDuration)
	if t >= 1 || d.style == Cut {
		d.from = nil
		return
	}
	t = max(0, t)
	switch d.style {
	case DipToBlack:
		if t < .5 {
			draw.Draw(frame, frame.Bounds(), d.from, d.from.Bounds().Min, draw.Src)
		}
		shade := byteAlpha(1 - ease(math.Abs(t*2-1)))
		draw.Draw(frame, frame.Bounds(), image.NewUniform(color.RGBA{A: shade}), image.Point{}, draw.Over)
	case SoftWipe:
		wipe(frame, d.from, ease(t))
	default:
		mask := image.NewUniform(color.Alpha{A: byteAlpha(1 - ease(t))})
		draw.DrawMask(frame, frame.Bounds(), d.from, d.from.Bounds().Min, mask, image.Point{}, draw.Over)
	}
}

func ease(t float64) float64 { return t * t * (3 - 2*t) }

func byteAlpha(f float64) uint8 { return uint8(math.Round(255 * f)) }

// The new image moves in from the left with a soft edge. Outside the
// feathered region a single copy keeps the CPU work small.
func wipe(frame, old *image.RGBA, progress float64) {
	bounds := frame.Bounds()
	width := bounds.Dx()
	feather := max(1, width/9)
	f := float64(feather)
	head := progress*float64(width+feather) - f
	left := max(0, int(math.Floor(head)))
	right := min(width, int(math.Ceil(head+f)))
	for x := left; x < right; x++ {
		a := byteAlpha(ease(min(1, max(0, (float64(x)+.5-head)/f))))
		column := image.Rect(bounds.Min.X+x, bounds.Min.Y, bounds.Min.X+x+1, bounds.Max.Y)
		mask := image.NewUniform(color.Alpha{A: a})
		draw.DrawMask(frame, column, old, old.Bounds().Min.Add(image.Pt(x, 0)), mask, image.Point{}, draw.Over)
	}
	remainder := image.Rect(bounds.Min.X+right, bounds.Min.Y, bounds.Max.X, bounds.Max.Y)
	draw.Draw(frame, remainder, old, old.Bounds().Min.Add(image.Pt(right, 0)), draw.Src)
}
