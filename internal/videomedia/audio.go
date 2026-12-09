package videomedia

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"strconv"
	"time"
)

// Audio feeds the existing volume, speaker and AudioLink. FFmpeg never runs
// in the speaker callback. On temporary starvation Stream returns (0,true):
// Engine outputs silence for that block without advancing the media clock.
type Audio struct {
	src         *Source
	track       int
	pos, length int
	err         error
	reader      *audioPipe
	current     []byte
	currentBuf  []byte
}
type audioBlock struct {
	data []byte
	err  error
	end  bool
}
type audioPipe struct {
	cancel context.CancelFunc
	ready  chan audioBlock
	free   chan []byte
}

func (s *Source) Audio() *Audio { return s.audioForStream(s.audioIndex) }

// AudioForTrack opens an independent audio decoder without changing the Source.
func (s *Source) AudioForTrack(index int) (*Audio, error) {
	for _, track := range s.audioTracks {
		if track.Index == index {
			return s.audioForStream(index), nil
		}
	}
	return nil, fmt.Errorf("unknown video audio track: %d", index)
}

func (s *Source) audioForStream(index int) *Audio {
	return &Audio{src: s, track: index, length: max(1, int(math.Round(s.Seconds*Rate)))}
}
func (a *Audio) Len() int      { return a.length }
func (a *Audio) Position() int { return a.pos }
func (a *Audio) Err() error    { return a.err }
func (a *Audio) Close() error {
	if a.reader != nil {
		a.reader.cancel()
		a.reader = nil
	}
	a.current = nil
	a.currentBuf = nil
	return nil
}
func (a *Audio) Seek(n int) error {
	if n < 0 || n > a.length {
		return fmt.Errorf("invalid video seek")
	}
	a.Close()
	a.pos = n
	a.err = nil
	return nil
}

func (s *Source) decodeAudio(start, track int) *audioPipe {
	ctx, cancel := context.WithCancel(context.Background())
	r := &audioPipe{cancel: cancel, ready: make(chan audioBlock, 3), free: make(chan []byte, 3)}
	for range cap(r.free) {
		r.free <- make([]byte, 4096*4)
	}
	send := func(b audioBlock) bool {
		select {
		case <-ctx.Done():
			return false
		case r.ready <- b:
			return true
		}
	}
	resample := "aresample=48000:async=1:first_pts=0"
	for _, stream := range s.audioTracks {
		if stream.Index == track && stream.channels == 1 {
			// FFmpeg's default center-to-stereo matrix is -3 dB per
			// channel. Match the music decoder's unity mono duplication.
			// Leave true multichannel audio on FFmpeg's normal downmix.
			resample += ":out_chlayout=stereo:rematrix_volume=1.4142135623730951"
			break
		}
	}
	go func() {
		defer close(r.ready)
		p, err := s.start(ctx, float64(start)/Rate, "-map", "0:"+strconv.Itoa(track), "-vn", "-af", resample+",apad", "-ac", "2", "-ar", "48000", "-f", "s16le")
		if err != nil {
			send(audioBlock{end: true, err: err})
			return
		}
		defer p.close()
		for {
			var buf []byte
			select {
			case <-ctx.Done():
				return
			case buf = <-r.free:
			}
			// Guard only an active read; a paused player may backpressure forever.
			timeout := time.AfterFunc(5*time.Second, func() { _ = p.cmd.Process.Kill() })
			n, err := io.ReadFull(p.out, buf)
			timeout.Stop()
			if n > 0 && !send(audioBlock{data: buf[:n-n%4]}) {
				return
			}
			if err != nil {
				if status := p.wait(); status != nil {
					err = status
				}
				send(audioBlock{end: true, err: err})
				return
			}
		}
	}()
	return r
}
func (a *Audio) Stream(dst [][2]float64) (int, bool) {
	needed := min(len(dst), a.length-a.pos)
	if needed <= 0 || a.err != nil {
		return 0, false
	}
	if a.track < 0 {
		clear(dst[:needed])
		a.pos += needed
		return needed, true
	}
	if a.reader == nil {
		a.reader = a.src.decodeAudio(a.pos, a.track)
	}
	n := 0
	for n < needed {
		if len(a.current) == 0 {
			select {
			case block, ok := <-a.reader.ready:
				if !ok || block.end {
					a.err = block.err
					if a.err == nil {
						a.err = io.ErrUnexpectedEOF
					}
					a.Close()
					return n, n > 0
				}
				a.current = block.data
				a.currentBuf = block.data[:cap(block.data)]
			default:
				return n, true
			}
		}
		count := min(needed-n, len(a.current)/4)
		for i := range count {
			dst[n+i][0] = float64(int16(binary.LittleEndian.Uint16(a.current[4*i:]))) / 32768
			dst[n+i][1] = float64(int16(binary.LittleEndian.Uint16(a.current[4*i+2:]))) / 32768
		}
		n += count
		a.pos += count
		a.current = a.current[count*4:]
		if len(a.current) == 0 {
			a.reader.free <- a.currentBuf
			a.currentBuf = nil
		}
	}
	if a.pos == a.length {
		a.Close()
	}
	return n, true
}
