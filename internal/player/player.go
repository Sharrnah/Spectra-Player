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

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/flac"
	"github.com/gopxl/beep/v2/mp3"
	"github.com/gopxl/beep/v2/vorbis"
	"github.com/gopxl/beep/v2/wav"
)

const Rate = beep.SampleRate(48000)

type Snapshot struct {
	AudioLink        audiolink.Frame `json:"-"`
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
	mu                              sync.Mutex
	doc                             beep.StreamSeekCloser
	stream                          beep.Streamer
	sourceRate                      beep.SampleRate
	path                            string
	frames, visualFrames            int64
	clockRevision, analysisRevision uint64
	volume                          float64
	playing, finished               bool
	err                             string
	analysis                        analyzer
}

func New() *Engine { return &Engine{volume: 0.75, analysis: newAnalyzer()} }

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
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	doc, format, err := decode(file, filepath.Ext(path))
	if err != nil {
		return err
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
	e.doc, e.sourceRate, e.path = doc, format.SampleRate, path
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

func (e *Engine) SetVolume(v float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.volume = min(max(v, 0), 1)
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
		Path: e.path, Title: filepath.Base(e.path), Position: position, Duration: duration,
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
	for i := 0; i < n; i++ {
		samples[i][0] *= e.volume
		samples[i][1] *= e.volume
	}
	clear(samples[n:])
	if !ok || n == 0 {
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
	e.doc, e.stream, e.playing = nil, nil, false
}
