package player

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"example.local/spectra-player/internal/audiolink"
	"example.local/spectra-player/internal/playbackvolume"
	"example.local/spectra-player/internal/videomedia"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/flac"
	"github.com/gopxl/beep/v2/mp3"
	"github.com/gopxl/beep/v2/vorbis"
	"github.com/gopxl/beep/v2/wav"
)

const Rate = beep.SampleRate(48000)

type Snapshot struct {
	Video            *videomedia.Source `json:"-"`
	AudioTrack       int                `json:"-"`
	AudioLink        audiolink.Frame    `json:"-"`
	Path             string
	ClockRevision    uint64  `json:"-"`
	AnalysisRevision uint64  `json:"-"`
	VisualTime       float64 `json:"-"`
	Title            string  `json:"title"`
	Position         float64 `json:"position"`
	Duration         float64 `json:"duration"`
	Playing          bool    `json:"playing"`
	Finished         bool    `json:"finished"`
	Error            string  `json:"error,omitempty"`
	Features
}

type Engine struct {
	video                           *videomedia.Source
	audioTrack                      int
	mu                              sync.Mutex
	doc                             beep.StreamSeekCloser
	stream                          beep.Streamer
	sourceRate                      beep.SampleRate
	path                            string
	frames, visualFrames            int64
	clockRevision, analysisRevision uint64
	volume, videoVolume             float64
	playing, finished               bool
	err                             string
	analysis                        analyzer
}

func New() *Engine {
	return &Engine{volume: playbackvolume.Default, videoVolume: playbackvolume.Default, analysis: newAnalyzer()}
}

func decode(file io.ReadSeekCloser, extension string) (beep.StreamSeekCloser, beep.Format, error) {
	var doc beep.StreamSeekCloser
	var format beep.Format
	var err error
	switch strings.ToLower(extension) {
	case ".mp3":
		doc, format, err = mp3.Decode(file)
	case ".wav":
		doc, format, err = wav.Decode(file)
	case ".flac":
		doc, format, err = flac.Decode(file)
	case ".ogg", ".oga":
		doc, format, err = vorbis.Decode(file)
	default:
		err = fmt.Errorf("Nicht unterstütztes Format: %s", extension)
	}
	if err != nil {
		_ = file.Close()
		return nil, beep.Format{}, err
	}
	if format.SampleRate <= 0 {
		_ = doc.Close()
		return nil, beep.Format{}, fmt.Errorf("Ungültige Abtastrate")
	}
	return doc, format, nil
}

func (e *Engine) Load(path string) error { return e.LoadFrom(path, 0) }

// LoadFrom sets a valid starting offset before the audio output can read the track.
// If the file changed or its decoder cannot seek, play it from the start.
func (e *Engine) LoadFrom(path string, seconds float64) error {
	var doc beep.StreamSeekCloser
	var format beep.Format
	var video *videomedia.Source
	audioTrack := -1
	var err error
	if videomedia.Supports(path) {
		video, err = videomedia.Open(path)
		if err != nil {
			return err
		}
		audioTrack = video.DefaultAudioTrack()
		doc, format = video.Audio(), beep.Format{SampleRate: videomedia.Rate, NumChannels: 2, Precision: 2}
	} else {
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		doc, format, err = decode(file, filepath.Ext(path))
		if err != nil {
			return err
		}
	}
	var startedAt int
	if duration := float64(doc.Len()) / float64(format.SampleRate); seconds > 0 && seconds < duration-2 {
		sample := int(seconds * float64(format.SampleRate))
		if err := doc.Seek(sample); err == nil {
			startedAt = sample
		} else {
			_ = doc.Close()
			return e.Load(path)
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.doc != nil {
		_ = e.doc.Close()
	}
	e.doc, e.sourceRate, e.path, e.video, e.audioTrack = doc, format.SampleRate, path, video, audioTrack
	// Track position is local to this file. The visual sample clock and
	// analyzer belong to the continuous output, including across track changes.
	e.frames, e.playing, e.finished, e.err = int64(startedAt)*int64(Rate)/int64(format.SampleRate), true, false, ""
	e.clockRevision++
	e.resetStream()
	return nil
}

func (e *Engine) resetStream() {
	e.stream = e.doc
	if e.sourceRate != Rate {
		e.stream = beep.Resample(4, e.sourceRate, Rate, e.doc)
	}
}

func (e *Engine) Toggle() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.doc == nil {
		return nil
	}
	if e.finished {
		if err := e.seekLocked(0, false); err != nil {
			return err
		}
	}
	e.playing = !e.playing
	return nil
}

func (e *Engine) Stop() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.doc == nil {
		return nil
	}
	e.playing = false
	return e.seekLocked(0, true)
}

func (e *Engine) Seek(seconds float64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.doc == nil || !e.usableDuration() {
		return nil
	}
	return e.seekLocked(seconds, true)
}

func (e *Engine) usableDuration() bool { return e.doc.Len() > 0 }

func (e *Engine) seekLocked(seconds float64, resetAnalysis bool) error {
	last := max(0, e.doc.Len()-1)
	p := int(math.Round(seconds * float64(e.sourceRate)))
	p = min(max(p, 0), last)
	if err := e.doc.Seek(p); err != nil {
		return err
	}
	e.frames = int64(float64(p) * float64(Rate) / float64(e.sourceRate))
	e.finished, e.err = false, ""
	if resetAnalysis {
		e.analysis = newAnalyzer()
		e.analysisRevision++
	}
	e.clockRevision++
	e.resetStream()
	return nil
}

// SetVideoAudioTrack replaces only the soundtrack. The audio and video
// timelines share the number of frames actually consumed; opening a new
// audio decoder at that position must not invalidate the video timeline.
func (e *Engine) SetVideoAudioTrack(src *videomedia.Source, index int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if src == nil || src != e.video {
		return fmt.Errorf("video is no longer active")
	}
	if index == e.audioTrack {
		return nil
	}
	doc, err := src.AudioForTrack(index)
	if err != nil {
		return err
	}
	if err = doc.Seek(int(e.frames)); err != nil {
		_ = doc.Close()
		return err
	}
	_ = e.doc.Close() // Cancels the old pipe and discards any prefetched samples.
	e.doc, e.audioTrack = doc, index
	if e.err != "" {
		e.finished, e.err = false, ""
	}
	e.analysis = newAnalyzer()
	e.analysisRevision++
	e.resetStream()
	return nil
}

func (e *Engine) SetVolume(v float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.volume = playbackvolume.Clamp(v)
}

func (e *Engine) SetVideoVolume(v float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.videoVolume = playbackvolume.ClampVideo(v)
}

func (e *Engine) Snapshot() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.doc == nil {
		return Snapshot{}
	}
	length := e.doc.Len()
	duration := 0.0
	if length > 0 {
		duration = float64(length) / float64(e.sourceRate)
	}
	position := float64(e.frames) / float64(Rate)
	if duration > 0 {
		position = min(position, duration)
	}
	return Snapshot{
		Video: e.video, AudioTrack: e.audioTrack, Path: e.path, Title: filepath.Base(e.path), Position: position, Duration: duration,
		Playing: e.playing, Finished: e.finished, Error: e.err,
		ClockRevision: e.clockRevision, AnalysisRevision: e.analysisRevision,
		VisualTime: float64(e.visualFrames) / float64(Rate), Features: e.analysis.levels, AudioLink: e.analysis.audioLink.Frame,
	}
}

func (e *Engine) Stream(samples [][2]float64) (int, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.playing || e.stream == nil {
		clear(samples)
		return len(samples), true
	}

	n, ok := e.stream.Stream(samples)
	e.analysis.push(samples[:n])
	e.frames += int64(n)
	e.visualFrames += int64(n)
	// Keep the playback gain downstream of AudioLink.
	gain := e.volume
	if e.video != nil {
		gain = e.videoVolume
	}
	if e.video != nil && gain > 1 {
		boostVideoSamples(samples[:n], gain)
	} else {
		for i := 0; i < n; i++ {
			samples[i][0] = min(max(samples[i][0]*gain, -1), 1)
			samples[i][1] = min(max(samples[i][1]*gain, -1), 1)
		}
	}
	clear(samples[n:])
	if !ok || (n == 0 && e.video == nil) {
		e.playing, e.finished = false, true
		if err := e.stream.Err(); err != nil {
			e.err = err.Error()
		}
	}
	return len(samples), true
}

func (e *Engine) Err() error { return nil }

func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.doc != nil {
		_ = e.doc.Close()
	}
	e.doc, e.stream, e.video, e.playing = nil, nil, nil, false
}

// MediaPosition is the shared audio/video presentation clock, in seconds.
func (e *Engine) MediaPosition() float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return float64(e.frames) / float64(Rate)
}
