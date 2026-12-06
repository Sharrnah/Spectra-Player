package mediacontrol

import (
	"testing"
	"time"
)

func TestTimelineGate(t *testing.T) {
	now := time.Unix(1, 0)
	base := Timeline{Track: "one", Position: 10 * time.Second, Duration: 60 * time.Second, Playing: true}
	var gate TimelineGate
	if !gate.Due(now, base) {
		t.Fatal("first track not sent")
	}
	gate.Sent(now, base)
	normal := base
	normal.Position += 100 * time.Millisecond
	if gate.Due(now.Add(100*time.Millisecond), normal) {
		t.Fatal("normal progress sent eagerly")
	}
	if !gate.Due(now.Add(2*time.Second), normal) {
		t.Fatal("periodic correction missing")
	}
	seek := base
	seek.Position = 25 * time.Second
	seek.Revision++
	if !gate.Due(now.Add(100*time.Millisecond), seek) {
		t.Fatal("seek not sent")
	}
	paused := seek
	paused.Playing = false
	if !gate.Due(now, paused) {
		t.Fatal("pause not sent")
	}
	gate.Sent(now, paused)
	if gate.Due(now.Add(time.Minute), paused) {
		t.Fatal("no need to send repeatedly while paused")
	}
	rewind := paused
	rewind.Position = 5 * time.Second
	if !gate.Due(now, rewind) {
		t.Fatal("seek while paused not sent")
	}
	replacement := paused
	replacement.Track = "two"
	if !gate.Due(now, replacement) {
		t.Fatal("new track not sent")
	}
	if !gate.Due(now, Timeline{}) {
		t.Fatal("empty session not sent")
	}
}
