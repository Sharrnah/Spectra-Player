package lyrics

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func stubResponse(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

var exampleTrack = TrackSignature{Title: "Evening Star", Artist: "Local Example", Album: "Unknown Pressing", Seconds: 181}

func TestLRCLIBUsesExactSignatureRetriesAlbumAndCaches(t *testing.T) {
	l := NewLRCLIB()
	l.minSpacing, l.debounce = 0, 0
	n := 0
	l.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		n++
		q := r.URL.Query()
		if r.URL.Host != "lrclib.net" || r.URL.Scheme != "https" || r.URL.Path != "/api/get" || r.Method != "GET" || q.Get("track_name") != exampleTrack.Title || q.Get("artist_name") != exampleTrack.Artist || q.Get("duration") != "181" || r.Header.Get("User-Agent") == "" {
			t.Fatalf("bad request: %v", r)
		}
		if n == 1 {
			if q.Get("album_name") != exampleTrack.Album {
				t.Fatal(q)
			}
			return stubResponse(404, ""), nil
		}
		if q.Has("album_name") {
			t.Fatal(q)
		}
		return stubResponse(200, `{"trackName":"Evening Star","artistName":"Local Example","duration":180.4,"syncedLyrics":"[00:03.5]A quiet star","plainLyrics":"Older text"}`), nil
	})
	for range 2 {
		got, err := l.Lookup(context.Background(), exampleTrack)
		if err != nil || len(got.Lines) != 1 || got.Lines[0].At != 3500*time.Millisecond {
			t.Fatalf("got %+v (%v)", got, err)
		}
	}
	if n != 2 {
		t.Fatalf("requests=%d", n)
	}
}

func TestLRCLIBRejectsWrongRecordingHandlesRateLimitAndUsesPlain(t *testing.T) {
	tags := exampleTrack
	tags.Album = ""
	l := NewLRCLIB()
	l.minSpacing, l.debounce = 0, 0
	n := 0
	l.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		n++
		switch n {
		case 1:
			return stubResponse(200, `{"trackName":"Evening Star","artistName":"Local Example","duration":241,"plainLyrics":"wrong recording"}`), nil
		case 2:
			r := stubResponse(429, "")
			r.Header.Set("Retry-After", "30")
			return r, nil
		default:
			return stubResponse(200, `{"trackName":"Evening Star","artistName":"Local Example","duration":181,"plainLyrics":"A quiet star"}`), nil
		}
	})
	current := time.Unix(1, 0)
	l.now = func() time.Time { return current }
	if _, err := l.Lookup(context.Background(), tags); !errors.Is(err, ErrNoOnlineLyrics) {
		t.Fatal(err)
	}
	current = current.Add(negativeTTL + time.Minute)
	if _, err := l.Lookup(context.Background(), tags); err == nil {
		t.Fatal("429 accepted")
	}
	if _, err := l.Lookup(context.Background(), tags); err == nil || n != 2 {
		t.Fatal("rate limit ignored")
	}
	current = current.Add(45 * time.Second)
	got, err := l.Lookup(context.Background(), tags)
	if err != nil || got.Plain != "A quiet star" {
		t.Fatalf("got %+v (%v)", got, err)
	}
}

type rejectNetwork struct{ t *testing.T }

func (r rejectNetwork) Lookup(context.Context, TrackSignature) (Lyrics, error) {
	r.t.Fatal("unexpected online lookup")
	return Lyrics{}, nil
}

func TestResolveLocalWinsAndMissingTagsNeverSendPath(t *testing.T) {
	with := filepath.Join(t.TempDir(), "song.mp3")
	path := strings.TrimSuffix(with, ".mp3") + ".lrc"
	if err := os.WriteFile(path, []byte("[00:05]Local"), 0600); err != nil {
		t.Fatal(err)
	}
	got, remote, err := Resolve(context.Background(), with, 100, rejectNetwork{t}, nil)
	if err != nil || remote || len(got.Lines) != 1 || got.Lines[0].Text != "Local" {
		t.Fatalf("%+v %v %v", got, remote, err)
	}
	untagged := filepath.Join(t.TempDir(), "confidential draft.mp3")
	if _, _, err := Resolve(context.Background(), untagged, 100, rejectNetwork{t}, nil); !errors.Is(err, ErrMissingTrackTags) {
		t.Fatal(err)
	}
	if _, remote, err := Resolve(context.Background(), untagged, 100, nil, nil); !errors.Is(err, ErrMissing) || remote {
		t.Fatalf("%v %v", remote, err)
	}
}

func TestOnlineCacheSurvivesRestartForLyricsMissAndInstrumental(t *testing.T) {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	hit := exampleTrack
	hit.Album = ""
	miss, inst := hit, hit
	miss.Title, inst.Title = "No lyrics", "Instrumental"
	newClient := func(handler roundTripFunc) *LRCLIB {
		l := NewLRCLIBWithCache(dir)
		l.now = func() time.Time { return now }
		l.minSpacing, l.debounce = 0, 0
		l.client.Transport = handler
		return l
	}
	l := newClient(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Query().Get("track_name") {
		case hit.Title:
			return stubResponse(200, `{"trackName":"Evening Star","artistName":"Local Example","duration":181,"syncedLyrics":"[00:02]Stored line"}`), nil
		case inst.Title:
			return stubResponse(200, `{"trackName":"Instrumental","artistName":"Local Example","duration":181,"instrumental":true}`), nil
		case miss.Title:
			return stubResponse(404, ""), nil
		}
		t.Fatal(req.URL)
		return nil, nil
	})
	verify := func(l *LRCLIB) {
		t.Helper()
		doc, err := l.Lookup(context.Background(), hit)
		if err != nil || len(doc.Lines) != 1 || doc.Lines[0].Text != "Stored line" {
			t.Fatalf("cached lyric missing: %+v, %v", doc, err)
		}
		if _, err := l.Lookup(context.Background(), miss); !errors.Is(err, ErrNoOnlineLyrics) {
			t.Fatalf("cached miss: %v", err)
		}
		if _, err := l.Lookup(context.Background(), inst); !errors.Is(err, ErrInstrumental) {
			t.Fatalf("cached instrumental: %v", err)
		}
	}
	verify(l)
	now = now.Add(12 * time.Hour)
	hit.Title = strings.ToLower(hit.Title)
	verify(newClient(func(req *http.Request) (*http.Response, error) {
		t.Fatalf("sent request after restart: %s", req.URL)
		return nil, nil
	}))
	now = now.Add(13 * time.Hour)
	expired := newClient(func(req *http.Request) (*http.Response, error) {
		if req.URL.Query().Get("track_name") != miss.Title {
			t.Fatalf("refetched a positive entry early: %s", req.URL)
		}
		return stubResponse(404, ""), nil
	})
	verify(expired)
}

func TestConcurrentLyricsRequestsCoalesce(t *testing.T) {
	l := NewLRCLIBWithCache(t.TempDir())
	l.minSpacing, l.debounce = 0, 0
	gate := make(chan struct{})
	entered := make(chan struct{}, 20)
	l.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		entered <- struct{}{}
		<-gate
		return stubResponse(200, `{"trackName":"Evening Star","artistName":"Local Example","duration":181,"plainLyrics":"Stored line"}`), nil
	})
	results := make(chan error, 20)
	for range 20 {
		go func() {
			doc, err := l.Lookup(context.Background(), exampleTrack)
			if err == nil && doc.Plain != "Stored line" {
				err = errors.New("wrong lyrics")
			}
			results <- err
		}()
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("no request started")
	}
	close(gate)
	for range 20 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if len(entered) != 0 {
		t.Fatalf("sent %d additional requests", len(entered))
	}
}

func TestRetryAfterPersistsAndDoesNotHideCachedLyrics(t *testing.T) {
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	for _, format := range []string{"1800", now.Add(30 * time.Minute).Format(http.TimeFormat)} {
		t.Run(format, func(t *testing.T) {
			dir := t.TempDir()
			l := NewLRCLIBWithCache(dir)
			l.now = func() time.Time { return now }
			l.minSpacing, l.debounce = 0, 0
			hit, denied := exampleTrack, exampleTrack
			denied.Title = "Another recording"
			n := 0
			l.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
				n++
				if n == 1 {
					return stubResponse(200, `{"trackName":"Evening Star","artistName":"Local Example","duration":181,"plainLyrics":"Stored line"}`), nil
				}
				resp := stubResponse(429, "")
				resp.Header.Set("Retry-After", format)
				return resp, nil
			})
			if _, err := l.Lookup(context.Background(), hit); err != nil {
				t.Fatal(err)
			}
			if _, err := l.Lookup(context.Background(), denied); !errors.Is(err, ErrOnlineCooldown) {
				t.Fatal(err)
			}
			other := NewLRCLIBWithCache(dir)
			other.now = func() time.Time { return now.Add(20 * time.Minute) }
			other.minSpacing, other.debounce = 0, 0
			other.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
				t.Fatal("ignored Retry-After after restart")
				return nil, nil
			})
			if _, err := other.Lookup(context.Background(), denied); !errors.Is(err, ErrOnlineCooldown) {
				t.Fatal(err)
			}
			if doc, err := other.Lookup(context.Background(), hit); err != nil || doc.Plain != "Stored line" {
				t.Fatalf("cooldown hid cached lyrics: %+v %v", doc, err)
			}
		})
	}
}

func TestCancelledLookupCannotStartDuringDebounce(t *testing.T) {
	l := NewLRCLIB()
	l.debounce = time.Second
	l.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("cancelled lookup sent a request")
		return nil, nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := l.Lookup(ctx, exampleTrack); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestTransientFailureDoesNotRepeatOnReload(t *testing.T) {
	l := NewLRCLIB()
	l.minSpacing, l.debounce = 0, 0
	n := 0
	l.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		n++
		return nil, io.ErrUnexpectedEOF
	})
	for range 15 {
		if _, err := l.Lookup(context.Background(), exampleTrack); err == nil {
			t.Fatal("failed response treated as success")
		}
	}
	if n != 1 {
		t.Fatalf("%d network requests", n)
	}
}
