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
	return s.FramesWithOptions(ctx, start, clock, draw, FrameOptions{})
}

type runFrameDecoder func(context.Context, float64, func() float64, func(*Frame), time.Time, *frameBuffers, frameDecoder, func()) (float64, error)

func (s *Source) runFrames(ctx context.Context, start float64, clock func() float64, draw func(*Frame), decoder frameDecoder, changed func(DecodeMode), decode runFrameDecoder) error {
	buffers := &frameBuffers{free: make(chan *image.RGBA, 3), size: image.Rect(0, 0, s.Width, s.Height)}
	decodeStart := start
	recoverAt := time.Now().Add(recoveryInterval)
	var reported DecodeMode
	for {
		next, err := decode(ctx, decodeStart, clock, draw, recoverAt, buffers, decoder, func() {
			if changed != nil && reported != decoder.mode {
				reported = decoder.mode
				changed(decoder.mode)
			}
		})
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil && decoder.hardware() {
			// Retry once, on CPU, from the current audio position. Do not retry
			// the failed device on a later catch-up within this playback run.
			decoder = frameDecoder{mode: DecodeModeSoftware, tool: s.ffmpeg}
			decodeStart = max(decodeStart, min(clock(), s.Seconds-1.0/FPS))
			recoverAt = time.Now().Add(recoveryInterval)
			continue
		}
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

func (s *Source) framesAt(ctx context.Context, start float64, clock func() float64, draw func(*Frame), recoverAt time.Time, buffers *frameBuffers, decoder frameDecoder, decoded func()) (float64, error) {
	filter := fmt.Sprintf("fps=fps=%d:start_time=0,scale=%d:%d,setsar=1", FPS, s.Width, s.Height)
	var input []string
	var cancel context.CancelFunc
	if decoder.hardware() {
		// Requiring a hardware surface prevents FFmpeg from silently decoding
		// in software and makes the reported decode mode trustworthy.
		input = []string{"-hwaccel", string(decoder.mode), "-hwaccel_output_format", decoder.surface, "-xerror"}
		filter = "hwdownload,format=" + decoder.transfer + "," + filter
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
	}
	p, err := s.startTool(ctx, decoder.tool, start, input, "-map", "0:"+strconv.Itoa(s.videoIndex), "-an", "-vf", filter, "-threads:v", "1", "-pix_fmt", "rgba", "-f", "rawvideo")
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
		err = p.readFrame(dst, cancel, 5*time.Second)
		if err != nil {
			if img != nil {
				buffers.put(img)
			}
			if err == io.EOF {
				if i == 0 {
					return 0, errNoVideoFrame
				}
				return 0, nil
			}
			return 0, err
		}
		decoded()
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

func (p *process) readFrame(dst []byte, cancel context.CancelFunc, timeout time.Duration) error {
	var timer *time.Timer
	if cancel != nil {
		// Arm the hardware watchdog only while FFmpeg is expected to produce
		// a frame, not while it is backpressured by a paused audio clock.
		timer = time.AfterFunc(timeout, cancel)
	}
	_, err := io.ReadFull(p.out, dst)
	if err == io.EOF {
		// A decoder that closed its output can still hang before exiting.
		if processErr := p.wait(); processErr != nil {
			err = processErr
		}
	}
	if timer != nil && !timer.Stop() {
		return context.DeadlineExceeded
	}
	return err
}
