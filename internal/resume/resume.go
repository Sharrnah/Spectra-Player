// Package resume stores the position of the most recently played local file.
package resume

import (
	"encoding/json"
	"math"
)

type Bookmark struct {
	Path    string  `json:"path"`
	Seconds float64 `json:"seconds"`
}

func Decode(value string) Bookmark {
	var b Bookmark
	if json.Unmarshal([]byte(value), &b) != nil || b.At(b.Path) == 0 {
		return Bookmark{}
	}
	return b
}

func (b Bookmark) At(path string) float64 {
	if path == "" || path != b.Path || b.Seconds < 2 || math.IsNaN(b.Seconds) || math.IsInf(b.Seconds, 0) {
		return 0
	}
	return b.Seconds
}

func Capture(path string, position, duration float64, finished bool) Bookmark {
	b := Bookmark{Path: path, Seconds: position}
	if finished || duration <= 0 || duration-position <= 2 || b.At(path) == 0 {
		return Bookmark{}
	}
	return b
}
