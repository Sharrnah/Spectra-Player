package videomedia

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"strconv"
	"time"
)

const (
	// A frame this far behind is more distracting than briefly holding the
	// previous picture. Allow normal pipe/GPU scheduling jitter.
	MaxFrameLateness = 3.0 / FPS
	recoveryFrames   = FPS / 2
	recoveryInterval = time.Second
)

var errNoVideoFrame = errors.New("video decoder produced no frame")

// Frame owns its image until Release. The presenter must detach the image
// from every canvas before releasing it. Only the owner may release a frame.
type Frame struct {
	Image    *image.RGBA
	Position float64
	reuse    *frameBuffers
}

func (f *Frame) Release() {
	if f != nil && f.reuse != nil {
		f.reuse.put(f.Image)
		f.reuse, f.Image = nil, nil
	}
}

// A decoder normally has one displayed, one queued and one in-flight frame.
// Keep the reuse cache small and local to the decoder's dimensions.
type frameBuffers struct {
	free chan *image.RGBA
	size image.Rectangle
}

func (b *frameBuffers) get() *image.RGBA {
	select {
	case img := <-b.free:
		return img
	default:
		return image.NewRGBA(b.size)
	}
}

func (b *frameBuffers) put(img *image.RGBA) {
	select {
	case b.free <- img:
	default:
	}
}

// Frames converts variable-rate presentation timestamps to a fixed grid.
// The player's samples actually consumed, not a second wall clock, control
// which frame is visible. A paused player holds the current frame. The pipe
// backpressures FFmpeg when idle, and on seek the caller replaces this reader.
func (s *Source) Frames(ctx context.Context, start float64, clock func() float64, draw func(*Frame)) error {
	buffers := &frameBuffers{free: make(chan *image.RGBA, 3), size: image.Rect(0, 0, s.Width, s.Height)}
	decodeStart := start
	recoverAt := time.Now().Add(recoveryInterval)
	for {
		next, err := s.framesAt(ctx, decodeStart, clock, draw, recoverAt, buffers)
		if err != nil || next <= decodeStart {
			if err == errNoVideoFrame {
				if decodeStart > start {
					// Some containers end their video track before the audio. A
					// recovery seek past that point should leave the last picture up.
					return nil
				}
				return io.ErrUnexpectedEOF
			}
			return err
		}
		// If we are badly behind, skip the backlog in the decoder itself rather
		// than converting and piping every obsolete frame. Rate-limit restarts
		// on files whose keyframe seeks are expensive.
		decodeStart = next
		recoverAt = time.Now().Add(recoveryInterval)
	}
}

func dueFrame(start, position float64) int {
	return int(math.Floor(math.Max(0, position-start)*FPS + 0.00001))
}

func (s *Source) framesAt(ctx context.Context, start float64, clock func() float64, draw func(*Frame), recoverAt time.Time, buffers *frameBuffers) (float64, error) {
	filter := fmt.Sprintf("fps=fps=%d:start_time=0,scale=%d:%d,setsar=1", FPS, s.Width, s.Height)
	p, err := s.start(ctx, start, "-map", "0:"+strconv.Itoa(s.videoIndex), "-an", "-vf", filter, "-threads:v", "1", "-pix_fmt", "rgba", "-f", "rawvideo")
	if err != nil {
		return 0, err
	}
	defer p.close()
	tick := time.NewTicker(time.Second / (FPS * 3))
	defer tick.Stop()
	size := s.Width * s.Height * 4
	var discard []byte
	for i := 0; ; i++ {
		due := dueFrame(start, clock())
		for due < i {
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-tick.C:
				due = dueFrame(start, clock())
			}
		}
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		if due-i >= recoveryFrames && !time.Now().Before(recoverAt) {
			next := min(start+float64(due)/FPS, s.Seconds-1.0/FPS)
			if next > start && next > start+float64(i)/FPS {
				return next, nil
			}
		}
		var dst []byte
		var img *image.RGBA
		if due > i+1 {
			if discard == nil {
				discard = make([]byte, size)
			}
			dst = discard
		} else {
			img = buffers.get()
			dst = img.Pix
		}
		_, err = io.ReadFull(p.out, dst)
		if err != nil {
			if img != nil {
				buffers.put(img)
			}
			if err == io.EOF {
				if processErr := p.wait(); processErr != nil {
					return 0, processErr
				}
				if i == 0 {
					return 0, errNoVideoFrame
				}
				return 0, nil
			}
			return 0, err
		}
		position := start + float64(i)/FPS
		// The audio clock can move significantly while FFmpeg is in a read.
		if img != nil {
			if ctx.Err() == nil && clock()-position <= MaxFrameLateness {
				draw(&Frame{Image: img, Position: position, reuse: buffers})
			} else {
				buffers.put(img)
			}
		}
	}
}
