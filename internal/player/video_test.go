package player

import (
	"math"
	"os"
	"testing"
	"time"
)

// Optional real-file check through the same Engine and audio-analysis path as
// the desktop queue. Intended for release QA with a moving clip and soundtrack.
func TestVideoMediaTransport(t *testing.T) {
	t.Run("with soundtrack", func(t *testing.T) {
		checkVideoTransport(t, "SPECTRA_TEST_VIDEO", true)
	})
	t.Run("silent", func(t *testing.T) {
		checkVideoTransport(t, "SPECTRA_TEST_SILENT_VIDEO", false)
	})
}

func checkVideoTransport(t *testing.T, fixtureEnv string, wantSound bool) {
	t.Helper()
	path := os.Getenv(fixtureEnv)
	if path == "" {
		t.Skipf("set %s to exercise a real video fixture", fixtureEnv)
	}
	e := New()
	t.Cleanup(e.Close)
	if err := e.Load(path); err != nil {
		t.Fatal(err)
	}
	s := e.Snapshot()
	if s.Video == nil || !s.Playing || s.Duration <= 2 {
		t.Fatalf("not playing video: %+v", s)
	}
	buf := make([][2]float64, 1024)
	sounded := false
	deadline := time.Now().Add(4 * time.Second)
	for e.MediaPosition() < .25 && time.Now().Before(deadline) {
		e.Stream(buf)
		for _, v := range buf {
			if v[0] > .001 || v[0] < -.001 || v[1] > .001 || v[1] < -.001 {
				sounded = true
				break
			}
		}
		time.Sleep(time.Millisecond)
	}
	if sounded != wantSound || e.MediaPosition() < .25 {
		t.Fatalf("audio detected: %v (want %v), position: %.3f", sounded, wantSound, e.MediaPosition())
	}
	e.Toggle()
	position := e.MediaPosition()
	e.Stream(buf)
	if e.MediaPosition() != position {
		t.Fatal("pause advanced media clock")
	}
	if err := e.Seek(1.5); err != nil {
		t.Fatal(err)
	}
	if e.MediaPosition() != 1.5 {
		t.Fatal("seek did not relocate timeline")
	}
	e.Toggle()
	deadline = time.Now().Add(4 * time.Second)
	for !e.Snapshot().Finished && time.Now().Before(deadline) {
		e.Stream(buf)
		time.Sleep(time.Millisecond)
	}
	if s = e.Snapshot(); s.Error != "" || !s.Finished || s.Position < s.Duration-.01 {
		t.Fatalf("bad end: %+v", s)
	}
}

// Optional app-local integration: both AAC tracks contain distinct generated
// tones so this verifies the decoder's actual mapping, not just engine state.
func TestVideoAudioTrackSwitch(t *testing.T) {
	path := os.Getenv("SPECTRA_TEST_MULTITRACK_VIDEO")
	if path == "" {
		t.Skip("set SPECTRA_TEST_MULTITRACK_VIDEO to exercise real soundtrack switching")
	}
	e := New()
	t.Cleanup(e.Close)
	if err := e.Load(path); err != nil {
		t.Fatal(err)
	}
	s := e.Snapshot()
	if s.Video == nil {
		t.Fatal("expected a video")
	}
	tracks := s.Video.AudioTracks()
	if len(tracks) != 2 || tracks[0].Index != 1 || tracks[0].Language != "eng" || tracks[0].Title != "English" ||
		tracks[1].Index != 2 || tracks[1].Language != "jpn" || tracks[1].Title != "Japanese" ||
		tracks[1].Codec != "aac" || !tracks[1].Default || s.AudioTrack != 2 {
		t.Fatalf("unexpected stream metadata and initial selection: %+v, %d", tracks, s.AudioTrack)
	}
	tracks[0].Title = "changed"
	if s.Video.AudioTracks()[0].Title != "English" {
		t.Fatal("audio metadata changed outside its source")
	}
	assertTone(t, e, 880)
	if err := e.Toggle(); err != nil {
		t.Fatal(err)
	}
	before := e.Snapshot()
	if err := e.SetVideoAudioTrack(before.Video, 0); err == nil {
		t.Fatal("video stream should not be selectable as audio")
	}
	if err := e.SetVideoAudioTrack(before.Video, 1); err != nil {
		t.Fatal(err)
	}
	after := e.Snapshot()
	if after.Video != before.Video || after.ClockRevision != before.ClockRevision || after.Position != before.Position ||
		after.VisualTime != before.VisualTime || after.Playing || after.AnalysisRevision == before.AnalysisRevision || after.AudioTrack != 1 {
		t.Fatalf("switch changed transport or failed to reset audio analysis: %+v → %+v", before, after)
	}
	e.Stream(make([][2]float64, 32))
	if got := e.MediaPosition(); got != before.Position {
		t.Fatalf("paused audio advanced from %f to %f", before.Position, got)
	}
	if err := e.Toggle(); err != nil {
		t.Fatal(err)
	}
	assertTone(t, e, 330)
	before = e.Snapshot()
	if err := e.SetVideoAudioTrack(before.Video, 2); err != nil {
		t.Fatal(err)
	}
	if after = e.Snapshot(); after.Position != before.Position || !after.Playing || after.ClockRevision != before.ClockRevision {
		t.Fatal("switch restarted active playback")
	}
	assertTone(t, e, 880)
	if err := e.Load(path); err != nil {
		t.Fatal(err)
	}
	if err := e.SetVideoAudioTrack(before.Video, 1); err == nil {
		t.Fatal("a stale source must not affect a newly loaded clip")
	}
	if got := e.Snapshot().AudioTrack; got != 2 {
		t.Fatalf("reopened media should use the default track, got %d", got)
	}
}

func assertTone(t *testing.T, e *Engine, frequency float64) {
	t.Helper()
	const count = int(Rate) / 5
	var prior float64
	buf := make([][2]float64, 1024)
	got, crossings := 0, 0
	deadline := time.Now().Add(5 * time.Second)
	for got < count && time.Now().Before(deadline) {
		before := e.MediaPosition()
		e.Stream(buf[:min(len(buf), count-got)])
		n := int(math.Round((e.MediaPosition() - before) * float64(Rate)))
		if n == 0 {
			time.Sleep(time.Millisecond)
			continue
		}
		for _, sample := range buf[:n] {
			if prior <= 0 && sample[0] > 0 {
				crossings++
			}
			prior = sample[0]
		}
		got += n
	}
	hz := float64(crossings) * float64(Rate) / float64(count)
	if got != count || math.Abs(hz-frequency) > 25 {
		t.Fatalf("expected %.0f Hz active soundtrack, got %.0f Hz across %d samples", frequency, hz, got)
	}
}
