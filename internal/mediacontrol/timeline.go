package mediacontrol

import "time"

type Timeline struct {
	Track              string
	Revision           uint64
	Position, Duration time.Duration
	Playing            bool
}

type TimelineGate struct {
	last Timeline
	sent time.Time
}

// Due publishes transitions and seeks immediately, and corrects playback
// drift periodically without submitting a WinRT call every UI frame.
func (g *TimelineGate) Due(now time.Time, next Timeline) bool {
	last := g.last
	if g.sent.IsZero() || next.Track != last.Track || next.Revision != last.Revision || next.Duration != last.Duration || next.Playing != last.Playing {
		return true
	}
	if next.Track == "" {
		return false
	}
	if !next.Playing {
		return next.Position != last.Position
	}
	return now.Sub(g.sent) >= 2*time.Second
}

func (g *TimelineGate) Sent(now time.Time, value Timeline) { g.last, g.sent = value, now }
