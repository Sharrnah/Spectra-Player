package videomedia

import (
	"image"
	"testing"
)

func TestFrameBuffersDoNotReuseImageUntilReleased(t *testing.T) {
	b := &frameBuffers{free: make(chan *image.RGBA, 3), size: image.Rect(0, 0, 1280, 720)}
	imageShown := b.get()
	shown := &Frame{Image: imageShown, reuse: b}
	imageQueued := b.get()
	queued := &Frame{Image: imageQueued, reuse: b}
	if imageShown == imageQueued {
		t.Fatal("a frame still on screen cannot be reused")
	}
	shown.Release()
	shown.Release()
	if extra := b.get(); extra != imageShown {
		t.Fatal("released 720p frame was not reused")
	}
	if next := b.get(); next == imageShown || next == imageQueued {
		t.Fatal("buffer was recycled while still in use")
	}
	queued.Release()
}

func BenchmarkPictureBuffer720p(b *testing.B) {
	rect := image.Rect(0, 0, 1280, 720)
	b.Run("new", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			img := image.NewRGBA(rect)
			img.Pix[0] = 123
		}
	})
	b.Run("reused", func(b *testing.B) {
		buf := &frameBuffers{free: make(chan *image.RGBA, 3), size: rect}
		buf.put(image.NewRGBA(rect))
		b.ReportAllocs()
		for b.Loop() {
			img := buf.get()
			img.Pix[0] = 123
			buf.put(img)
		}
	})
}
