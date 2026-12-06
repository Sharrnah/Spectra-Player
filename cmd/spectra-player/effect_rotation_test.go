package main

import (
	"testing"
	"time"
)

func TestEffectRotationCountsOnlyPlayback(t *testing.T) {
	r := effectRotation{delay: 15 * time.Second}
	start := time.Unix(1, 0)
	tick := func(seconds int, playing bool) bool {
		return r.due(start.Add(time.Duration(seconds)*time.Second), playing)
	}
	for _, event := range []struct {
		at           int
		playing, due bool
	}{
		{0, true, false}, {8, true, false}, {9, false, false},
		{90, false, false}, {100, true, false}, {106, true, false},
		{107, true, true}, {108, true, false},
	} {
		if got := tick(event.at, event.playing); got != event.due {
			t.Fatalf("tick at %ds, playing=%v: got %v want %v", event.at, event.playing, got, event.due)
		}
	}
	r.reset()
	if tick(200, true) {
		t.Fatal("manual selection did not restart the dwell")
	}
	r.delay = 0
	if tick(1000, true) {
		t.Fatal("rotation not disabled")
	}
}

func TestNextEffectStaysInPackAndSkipsBroken(t *testing.T) {
	names := []string{"Aurora", "Abendflug", "Scarab"}
	rejected := map[string]bool{"Abendflug": true}
	for current, want := range map[string]string{
		"Built in":  "Aurora",
		"Aurora":    "Scarab",
		"Abendflug": "Scarab",
		"Scarab":    "Aurora",
	} {
		if got := nextEffect(names, current, rejected); got != want {
			t.Fatalf("after %q got %q want %q", current, got, want)
		}
	}
	if next := nextEffect(names[:2], "Aurora", rejected); next != "" {
		t.Fatalf("unexpected rotation with one working effect: %q", next)
	}
}
