package main

import (
	"log"
	"runtime"
	"slices"
	"time"

	"example.local/spectra-player/internal/mediacontrol"
	"example.local/spectra-player/internal/medialib"
	"example.local/spectra-player/internal/player"
	"example.local/spectra-player/internal/playlist"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
)

type mediaUI struct {
	controller       *mediacontrol.Controller
	publishError     string
	timelineGate     mediacontrol.TimelineGate
	timelineDisabled bool
	playedTrack      bool
	stop             func()
	seek             func(float64)
	volume           *widget.Slider
}

func (m *mediaUI) open(win fyne.Window) {
	var err error
	m.controller, err = mediacontrol.Open(win)
	if err != nil {
		log.Printf("%v", err)
	}
}

func (m *mediaUI) close() { m.controller.Close(); m.controller = nil }

func (m *mediaUI) drain(q *queueUI) {
	if m.controller == nil {
		return
	}
	for range 16 {
		request, ok := m.controller.TakeRequest()
		if !ok {
			return
		}
		switch request.Command {
		case mediacontrol.Play:
			if state := q.engine.Snapshot(); !state.Playing && (state.Path != "" || len(q.data.Tracks) > 0) {
				q.toggle()
			}
		case mediacontrol.Pause:
			if q.engine.Snapshot().Playing {
				q.toggle()
			}
		case mediacontrol.Next:
			q.next()
		case mediacontrol.Previous:
			q.previous()
		case mediacontrol.PlayPause:
			if q.engine.Snapshot().Path != "" || len(q.data.Tracks) > 0 {
				q.toggle()
			}
		case mediacontrol.Stop:
			m.stop()
		case mediacontrol.SeekRelative, mediacontrol.SeekAbsolute:
			m.remoteSeek(q, request)
		case mediacontrol.SetVolume:
			m.volume.SetValue(request.Volume)
			m.volume.OnChangeEnded(m.volume.Value)
		case mediacontrol.SetShuffle:
			q.shuffle.SetChecked(request.Shuffle)
		case mediacontrol.SetLoop:
			index := max(0, slices.Index(mprisLoops, request.Loop))
			q.repeat.SetSelectedIndex(index)
		case mediacontrol.Raise:
			q.window.RequestFocus()
		}
	}
}

var mprisLoops = []string{"None", "Playlist", "Track"}

func (m *mediaUI) remoteSeek(q *queueUI, request mediacontrol.Request) {
	state := q.engine.Snapshot()
	if state.Path == "" || state.Duration <= 0 {
		return
	}
	target := float64(request.Micros) / 1e6
	if request.Command == mediacontrol.SeekRelative {
		target += state.Position
		if target > state.Duration && q.data.CanAdvance() {
			q.next()
			return
		}
		target = min(max(target, 0), state.Duration)
	} else if request.TrackID != mediacontrol.TrackID(state.Path) || target < 0 || target > state.Duration {
		return
	}
	m.seek(target)
}

func (m *mediaUI) publish(q *queueUI, current player.Snapshot, tags medialib.Track) {
	if m.controller == nil {
		return
	}
	state := mediacontrol.State{Status: mediacontrol.Closed}
	if runtime.GOOS == "linux" {
		state.CanPlay = len(q.data.Tracks) > 0
		state.TrackID = mediacontrol.TrackID(current.Path)
		state.CanSeek = current.Path != "" && current.Duration > 0
		state.Volume = m.volume.Value
		state.Shuffle = q.data.Shuffle
		switch q.data.Repeat {
		case playlist.All:
			state.Loop = "Playlist"
		case playlist.One:
			state.Loop = "Track"
		default:
			state.Loop = "None"
		}
	}
	if current.Path != "" {
		state.Title, state.Artist, state.Album = tags.Title, tags.Artist, tags.Album
		if state.Title == "" {
			state.Title = current.Title
		}
		switch {
		case current.Playing:
			state.Status = mediacontrol.Playing
		case current.Finished || current.Position == 0:
			state.Status = mediacontrol.Stopped
		default:
			state.Status = mediacontrol.Paused
		}
		state.CanPlay, state.CanPause = true, true
		state.CanNext = q.data.CanAdvance()
		state.CanPrevious = current.Position > 3 || q.data.Previous() >= 0
	}
	err := m.controller.Update(state)
	if err == nil {
		m.publishError = ""
		m.publishTimeline(current)
		return
	}
	if m.publishError != err.Error() {
		m.publishError = err.Error()
		log.Printf("%v", err)
	}
}

func (m *mediaUI) publishTimeline(state player.Snapshot) {
	if m.timelineDisabled || state.Path == "" && !m.playedTrack {
		return
	}
	value := mediacontrol.Timeline{
		Track:    state.Path,
		Revision: state.ClockRevision,
		Position: time.Duration(state.Position * float64(time.Second)),
		Duration: time.Duration(state.Duration * float64(time.Second)),
		Playing:  state.Playing,
	}
	now := time.Now()
	if runtime.GOOS != "linux" && !m.timelineGate.Due(now, value) {
		return
	}
	if err := m.controller.UpdateTimeline(value); err != nil {
		m.timelineDisabled = true // Isolate timeline-only failures from buttons and metadata.
		log.Printf("%v", err)
		return
	}
	m.playedTrack = state.Path != ""
	m.timelineGate.Sent(now, value)
}
