package main

import (
	"slices"
	"time"
)

type effectRotation struct {
	delay, elapsed time.Duration
	last           time.Time
}

func (r *effectRotation) reset() {
	r.elapsed, r.last = 0, time.Time{}
}

func (r *effectRotation) due(now time.Time, playing bool) bool {
	if r.delay <= 0 || !playing {
		r.last = time.Time{}
		return false
	}
	if !r.last.IsZero() {
		r.elapsed += max(0, now.Sub(r.last))
	}
	r.last = now
	if r.elapsed < r.delay {
		return false
	}
	r.elapsed = 0
	return true
}

func nextEffect(names []string, selected string, rejected map[string]bool) string {
	if len(names) == 0 {
		return ""
	}
	current := slices.Index(names, selected)
	for i := 1; i <= len(names); i++ {
		name := names[(current+i)%len(names)]
		if name != selected && !rejected[name] {
			return name
		}
	}
	return ""
}
