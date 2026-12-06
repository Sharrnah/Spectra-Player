package nativevisual

import "image"

// Quality is the render resolution, independent of the window's logical size.
// Values are persisted as the number of vertical pixels; unknown values fall
// back to the original inexpensive render target.
type Quality int

const (
	Standard Quality = 450
	HD       Quality = 720
	FullHD   Quality = 1080
	QHD      Quality = 1440
)

func (q Quality) Validated() Quality {
	switch q {
	case HD, FullHD, QHD:
		return q
	default:
		return Standard
	}
}

func (q Quality) size() image.Point {
	h := int(q.Validated())
	return image.Pt(h*16/9, h)
}
