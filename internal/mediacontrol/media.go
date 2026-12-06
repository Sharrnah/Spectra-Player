// Package mediacontrol bridges a desktop player's state and system media controls.
package mediacontrol

import (
	"crypto/sha256"
	"fmt"
)

type Command uint8

const (
	Play Command = iota + 1
	Pause
	Next
	Previous
	PlayPause
	Stop
	SeekRelative
	SeekAbsolute
	SetVolume
	SetShuffle
	SetLoop
	Raise
)

type Request struct {
	Command Command
	Micros  int64
	TrackID string
	Volume  float64
	Shuffle bool
	Loop    string
}

const noTrackID = "/org/mpris/MediaPlayer2/TrackList/NoTrack"

// TrackID is opaque to media clients and never exposes the local filename.
func TrackID(path string) string {
	if path == "" {
		return noTrackID
	}
	return fmt.Sprintf("/org/mpris/MediaPlayer2/track/t%x", sha256.Sum256([]byte(path)))
}

type PlaybackStatus uint8

const (
	Closed PlaybackStatus = iota
	Stopped
	Playing
	Paused
)

type State struct {
	Title, Artist, Album string
	Status               PlaybackStatus
	CanPlay, CanPause    bool
	CanNext, CanPrevious bool
	CanSeek              bool
	TrackID              string
	Volume               float64
	Shuffle              bool
	Loop                 string
}
