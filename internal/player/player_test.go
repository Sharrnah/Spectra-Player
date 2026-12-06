package player

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestMP3PlaybackState(t *testing.T) {
	e := New()
	t.Cleanup(e.Close)
	if err := e.Load(filepath.Join("testdata", "Orbit-Test.mp3")); err != nil {
		t.Fatal(err)
	}
	start := e.Snapshot()
	if !start.Playing || start.Duration < 7 || start.Position != 0 {
		t.Fatalf("bad initial state: %+v", start)
	}
	chunk := make([][2]float64, 1024)
	heardBeat := false
	for i := 0; i < 36; i++ {
		e.Stream(chunk)
		heardBeat = heardBeat || e.Snapshot().Beat > 0.6
	}
	s := e.Snapshot()
	if s.Position < 0.7 || s.Bass < 0.01 || !heardBeat {
		t.Fatalf("missing playback or audio features: %+v, beat=%v", s, heardBeat)
	}
	if err := e.Toggle(); err != nil {
		t.Fatal(err)
	}
	e.Stream(chunk)
	paused := e.Snapshot()
	if paused.Playing || paused.Position != s.Position || chunk[0] != ([2]float64{}) {
		t.Fatalf("pause failed: %+v", paused)
	}
	if err := e.Seek(3); err != nil {
		t.Fatal(err)
	}
	if state := e.Snapshot(); state.Playing || math.Abs(state.Position-3) > 0.001 || state.Beat != 0 {
		t.Fatalf("seek failed: %+v", state)
	}
	if err := e.Toggle(); err != nil {
		t.Fatal(err)
	}
	e.Stream(chunk)
	if s := e.Snapshot(); !s.Playing || s.Position <= 3 {
		t.Fatalf("resume failed: %+v", s)
	}
	var finished Snapshot
	for range 600 {
		e.Stream(chunk)
		finished = e.Snapshot()
		if !finished.Playing {
			break
		}
	}
	if finished.Playing || finished.Error != "" {
		t.Fatalf("expected clean end: %+v", finished)
	}
	if err := e.Toggle(); err != nil {
		t.Fatal(err)
	}
	if s := e.Snapshot(); !s.Playing || s.Position != 0 {
		t.Fatalf("restart failed: %+v", s)
	}
}

func TestAdditionalFormats(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not available to generate format fixtures")
	}
	source := filepath.Join("testdata", "Orbit-Test.mp3")
	for extension, codec := range map[string]string{".wav": "pcm_s16le", ".flac": "flac", ".ogg": "libvorbis"} {
		t.Run(extension, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "sample"+extension)
			if out, err := exec.Command(ffmpeg, "-v", "error", "-i", source, "-t", "1.5", "-c:a", codec, path).CombinedOutput(); err != nil {
				t.Fatalf("format fixture: %v: %s", err, out)
			}
			e := New()
			t.Cleanup(e.Close)
			if err := e.Load(path); err != nil {
				t.Fatal(err)
			}
			e.Stream(make([][2]float64, 8192))
			if s := e.Snapshot(); s.Position < 0.1 || s.Bass == 0 || !s.Playing {
				t.Fatalf("expected decoded audio: %+v", s)
			}
		})
	}
}

func TestVisualTimelineContinuesAcrossSongChanges(t *testing.T) {
	e := New()
	t.Cleanup(e.Close)
	first := filepath.Join("testdata", "Orbit-Test.mp3")
	second := filepath.Join(t.TempDir(), "Second Track.mp3")
	data, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := e.Load(first); err != nil {
		t.Fatal(err)
	}
	chunk := make([][2]float64, 1024)
	nextTrack := func(path string) {
		t.Helper()
		old := e.Snapshot()
		if old.VisualTime <= 0 || old.Count == 0 {
			t.Fatalf("fixture has not played long enough: %+v", old)
		}
		if err := e.Load(path); err != nil {
			t.Fatal(err)
		}
		fresh := e.Snapshot()
		if fresh.Path != path || fresh.Position != 0 || fresh.ClockRevision == old.ClockRevision {
			t.Fatalf("transport did not switch files: %+v", fresh)
		}
		if fresh.AudioLink != old.AudioLink || fresh.VisualTime != old.VisualTime || fresh.Features != old.Features || fresh.AnalysisRevision != old.AnalysisRevision {
			t.Fatalf("visual state reset at song boundary: before %+v; after %+v", old, fresh)
		}
		e.Stream(chunk)
		resumed := e.Snapshot()
		if math.Abs(resumed.VisualTime-fresh.VisualTime-float64(len(chunk))/float64(Rate)) > 1e-9 ||
			float64(resumed.Count)+resumed.Phase < float64(fresh.Count)+fresh.Phase {
			t.Fatalf("first samples of new file disrupted the visual clock: %+v", resumed)
		}
	}
	for i := 0; i < 80; i++ {
		e.Stream(chunk)
	}
	nextTrack(second) // Next/Previous, including a manual change mid-song.
	for e.Snapshot().Playing {
		e.Stream(chunk)
	}
	frozen := e.Snapshot()
	e.Stream(chunk)
	if e.Snapshot().AudioLink != frozen.AudioLink || e.Snapshot().VisualTime != frozen.VisualTime {
		t.Fatal("gap at EOF advanced the visual clock")
	}
	nextTrack(first) // Natural advance after EOF.
	nextTrack(first) // Queued repeat is another load of the same path.
	if err := e.Toggle(); err != nil {
		t.Fatal(err)
	}
	frozen = e.Snapshot()
	e.Stream(chunk)
	if e.Snapshot().AudioLink != frozen.AudioLink || e.Snapshot().VisualTime != frozen.VisualTime {
		t.Fatal("pause advanced the visual clock")
	}
	if err := e.Seek(3); err != nil {
		t.Fatal(err)
	}
	seeked := e.Snapshot()
	if seeked.AudioLink.Ready || seeked.VisualTime != frozen.VisualTime || seeked.AnalysisRevision == frozen.AnalysisRevision || math.Abs(seeked.Position-3) > 0.001 {
		t.Fatalf("seek should change the transport and reset analysis, not visual time: %+v", seeked)
	}
}
