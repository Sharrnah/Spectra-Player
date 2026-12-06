package main

import (
	"errors"
	"fmt"
	"testing"

	"example.local/spectra-player/internal/i18n"
	"example.local/spectra-player/internal/player"
	"example.local/spectra-player/internal/playlist"
	"fyne.io/fyne/v2/test"
)

type advanceTasks []func()

func (tasks *advanceTasks) post(fn func()) { *tasks = append(*tasks, fn) }

func (tasks *advanceTasks) drain(t *testing.T) {
	t.Helper()
	for count := 0; len(*tasks) > 0; count++ {
		if count >= 20 {
			t.Fatal("queue scan did not terminate")
		}
		fn := (*tasks)[0]
		*tasks = (*tasks)[1:]
		fn()
	}
}

func advanceFixture(t *testing.T, available bool) (*queueUI, *[]string, chan struct{}) {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(a.Quit)
	win := a.NewWindow("queue")
	closed := make(chan struct{})
	var attempts []string
	q := newTestQueue(win, a.Preferences(), player.New(), func(path string) error {
		attempts = append(attempts, path)
		if available && path == "available.flac" {
			return nil
		}
		return errors.New("unavailable")
	}, closed, i18n.New(i18n.English))
	for i := 0; i < 33; i++ {
		q.data.Tracks = append(q.data.Tracks, fmt.Sprintf("missing-%02d.flac", i))
	}
	q.data.Tracks = append(q.data.Tracks, "available.flac")
	win.SetContent(q.panel())
	return q, &attempts, closed
}

func TestQueueAdvancePastLongGap(t *testing.T) {
	for _, mode := range []queueScanMode{queueNext, queueAutomatic} {
		t.Run(fmt.Sprint(mode), func(t *testing.T) {
			q, attempts, _ := advanceFixture(t, true)
			var tasks advanceTasks
			q.beginAdvance(mode, tasks.post)
			if len(*attempts) != 8 || len(tasks) != 1 || q.data.Current != -1 {
				t.Fatalf("first batch: attempts=%d tasks=%d current=%d", len(*attempts), len(tasks), q.data.Current)
			}
			tasks.drain(t)
			if len(*attempts) != 34 || q.data.Current != 33 || q.advanceRun != nil ||
				q.status.Text != "33 unavailable tracks skipped" || q.window.Canvas().Overlays().Top() != nil {
				t.Fatalf("attempts=%d current=%d status=%q", len(*attempts), q.data.Current, q.status.Text)
			}
		})
	}
}

func TestQueueAdvanceAllUnavailableInShuffleRepeat(t *testing.T) {
	q, attempts, _ := advanceFixture(t, false)
	q.data.SetShuffle(true)
	q.data.Repeat = playlist.All
	q.data.Activate(3, false)
	var tasks advanceTasks
	q.beginAdvance(queueAutomatic, tasks.post)
	tasks.drain(t)
	unique := make(map[string]bool)
	for _, track := range *attempts {
		if unique[track] {
			t.Fatalf("tried %q twice", track)
		}
		unique[track] = true
	}
	if len(unique) != 34 || q.data.Current != 3 || q.advanceRun != nil ||
		q.status.Text != "No playable next track found." || q.window.Canvas().Overlays().Top() != nil {
		t.Fatalf("attempts=%d current=%d status=%q", len(*attempts), q.data.Current, q.status.Text)
	}
}

func TestQueueAdvanceRejectsStaleContinuation(t *testing.T) {
	for _, kind := range []string{"stop", "edit", "repeat", "shuffle", "play", "replacement", "close"} {
		t.Run(kind, func(t *testing.T) {
			q, attempts, closed := advanceFixture(t, true)
			var tasks advanceTasks
			q.ended = true
			q.beginAdvance(queueAutomatic, tasks.post)
			switch kind {
			case "stop":
				q.cancelAdvance()
			case "edit":
				if !q.data.Move(0, 33) {
					t.Fatal("move setup failed")
				}
				q.sync()
			case "repeat":
				q.repeat.SetSelectedIndex(1)
			case "shuffle":
				q.shuffle.SetChecked(true)
			case "play":
				if !q.play(33) {
					t.Fatal("explicit play failed")
				}
			case "replacement":
				q.data.Current = 32
				q.beginAdvance(queueNext, tasks.post)
			case "close":
				close(closed)
			}
			count := len(*attempts)
			tasks.drain(t)
			if len(*attempts) != count || q.advanceRun != nil {
				t.Fatalf("stale continuation attempted playback: %v", *attempts)
			}
			if (kind == "edit" || kind == "repeat" || kind == "shuffle") && q.ended {
				t.Fatal("automatic scan should be rearmed after queue changes")
			}
		})
	}
}

func TestQueueStartPrefersCurrentAndFallsBack(t *testing.T) {
	for _, restore := range []bool{false, true} {
		t.Run(fmt.Sprint(restore), func(t *testing.T) {
			q, attempts, _ := advanceFixture(t, true)
			q.data.Tracks = []string{"missing.flac", "available.flac"}
			q.data.Repeat = playlist.All
			if restore {
				q.data.SetShuffle(true)
				q.data.Activate(0, false)
			}
			q.toggle()
			if len(*attempts) != 2 || (*attempts)[0] != "missing.flac" || (*attempts)[1] != "available.flac" ||
				q.data.Current != 1 || q.status.Text != "1 unavailable track skipped" || q.window.Canvas().Overlays().Top() != nil {
				t.Fatalf("start: attempts=%v current=%d status=%q", *attempts, q.data.Current, q.status.Text)
			}
		})
	}
}

func TestQueueStartResumesAvailableCurrent(t *testing.T) {
	q, attempts, _ := advanceFixture(t, true)
	q.data.Tracks = []string{"missing.flac", "available.flac", "also-missing.flac"}
	q.data.SetShuffle(true)
	q.data.Activate(1, false)
	q.toggle()
	if len(*attempts) != 1 || (*attempts)[0] != "available.flac" || q.data.Current != 1 {
		t.Fatalf("available current should resume directly: %v, index=%d", *attempts, q.data.Current)
	}
}

func TestQueueStartKeepsExplicitSelectionExact(t *testing.T) {
	q, attempts, _ := advanceFixture(t, true)
	q.data.Tracks = []string{"missing.flac", "available.flac"}
	q.list.Select(0)
	q.toggle()
	if len(*attempts) != 1 || (*attempts)[0] != "missing.flac" || q.data.Current != -1 || q.errors.active == nil {
		t.Fatalf("explicit start unexpectedly fell back: %v, index=%d", *attempts, q.data.Current)
	}
}

func TestQueueStartReportsAllUnavailableOnce(t *testing.T) {
	q, attempts, _ := advanceFixture(t, false)
	var tasks advanceTasks
	q.beginAdvance(queueStart, tasks.post)
	tasks.drain(t)
	if len(*attempts) != 34 || q.data.Current != -1 || q.advanceRun != nil ||
		q.status.Text != "No playable tracks in the queue." || q.errors.active == nil || q.window.Canvas().Overlays().Top() != q.errors.active.overlay {
		t.Fatalf("all unavailable: %d attempts, current=%d, status=%q", len(*attempts), q.data.Current, q.status.Text)
	}
}

func TestQueueStartDoesNotSkipOutputErrors(t *testing.T) {
	q, _, _ := advanceFixture(t, true)
	attempts := 0
	q.load = func(string) error {
		attempts++
		return audioOutputError{errors.New("output device disconnected")}
	}
	var tasks advanceTasks
	q.beginAdvance(queueStart, tasks.post)
	tasks.drain(t)
	if attempts != 1 || q.data.Current != -1 || q.advanceRun != nil ||
		q.status.Text != "Could not start audio output" || q.errors.active == nil {
		t.Fatalf("output error: %d attempts, current=%d, status=%q", attempts, q.data.Current, q.status.Text)
	}
}

func TestQueueStartEmptyIsNoOp(t *testing.T) {
	q, attempts, _ := advanceFixture(t, true)
	q.data.Tracks = nil
	q.toggle()
	if len(*attempts) != 0 || q.errors.active != nil || q.advanceRun != nil || q.status.Text != "" {
		t.Fatalf("empty queue: %d attempts, status=%q", len(*attempts), q.status.Text)
	}
}

func TestQueuePreviousBatchesPastUnavailableWithoutDialog(t *testing.T) {
	q, attempts, _ := advanceFixture(t, true)
	q.data.Tracks[0], q.data.Tracks[33] = q.data.Tracks[33], q.data.Tracks[0]
	q.data.Current = 33
	var tasks advanceTasks
	q.beginAdvance(queuePrevious, tasks.post)
	if len(*attempts) != 8 || q.data.Current != 33 || len(tasks) != 1 {
		t.Fatalf("previous batch: attempts=%d current=%d tasks=%d", len(*attempts), q.data.Current, len(tasks))
	}
	tasks.drain(t)
	if len(*attempts) != 33 || q.data.Current != 0 || q.status.Text != "32 unavailable tracks skipped" ||
		q.window.Canvas().Overlays().Top() != nil {
		t.Fatalf("previous: attempts=%d current=%d status=%q", len(*attempts), q.data.Current, q.status.Text)
	}
}

func TestQueuePreviousAllMissingPreservesHistory(t *testing.T) {
	q, attempts, _ := advanceFixture(t, false)
	q.data.SetShuffle(true)
	for i := 0; i < len(q.data.Tracks); i++ {
		q.data.Activate(i, false)
	}
	var tasks advanceTasks
	q.beginAdvance(queuePrevious, tasks.post)
	tasks.drain(t)
	if len(*attempts) != 33 || len(q.data.PreviousCandidates()) != 33 || q.data.Current != 33 ||
		q.status.Text != "No playable previous track found." || q.window.Canvas().Overlays().Top() != nil {
		t.Fatalf("previous all missing: attempts=%d current=%d status=%q history=%v", len(*attempts), q.data.Current, q.status.Text, q.data.PreviousCandidates())
	}
}
