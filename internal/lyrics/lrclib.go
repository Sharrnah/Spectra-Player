package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	ErrNoOnlineLyrics   = errors.New("no online lyrics for this recording")
	ErrMissingTrackTags = errors.New("online lyrics require a tagged title, artist and known track duration")
	ErrInstrumental     = errors.New("recording marked instrumental")
	ErrOnlineCooldown   = errors.New("lyrics lookup temporarily paused")
)

type TrackSignature struct {
	Title, Artist, Album string
	Seconds              int
}

const cooldownFile = "retry-after.json"

// LRCLIB retrieves only on demand; audio bytes, local paths and the library
// are deliberately not part of the API contract. One slot serializes misses,
// so callers waiting for the same recording reuse the first caller's result.
type LRCLIB struct {
	client         *http.Client
	gate           chan struct{}
	cache          map[string]onlineCacheEntry
	disk           onlineDiskCache
	now            func() time.Time
	minSpacing     time.Duration
	debounce       time.Duration
	retryAfter     time.Time
	nextRequest    time.Time
	cooldownLoaded bool
}

func NewLRCLIB() *LRCLIB { return NewLRCLIBWithCache("") }

func NewLRCLIBWithCache(directory string) *LRCLIB {
	return &LRCLIB{
		client:     &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		gate:       make(chan struct{}, 1),
		cache:      make(map[string]onlineCacheEntry),
		disk:       onlineDiskCache(directory),
		now:        time.Now,
		minSpacing: time.Second,
		debounce:   500 * time.Millisecond,
	}
}

func (l *LRCLIB) Lookup(ctx context.Context, tags TrackSignature) (Lyrics, error) {
	tags.Title, tags.Artist, tags.Album = cleanTag(tags.Title), cleanTag(tags.Artist), cleanTag(tags.Album)
	if tags.Title == "" || tags.Artist == "" || tags.Seconds <= 0 || tags.Seconds > 24*60*60 {
		return Lyrics{}, ErrMissingTrackTags
	}
	select {
	case l.gate <- struct{}{}:
		defer func() { <-l.gate }()
	case <-ctx.Done():
		return Lyrics{}, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return Lyrics{}, err
	}
	key := signatureKey(tags)
	entry, ok := l.cache[key]
	if ok && l.now().Before(entry.Expires) {
		return entry.result()
	}
	if l.disk.read(key+".json", &entry) && l.now().Before(entry.Expires) &&
		(entry.Status == foundLyrics || entry.Status == missingLyrics || entry.Status == instrumentalLyrics) {
		l.remember(key, entry)
		return entry.result()
	}
	if !l.cooldownLoaded {
		l.disk.read(cooldownFile, &l.retryAfter)
		l.cooldownLoaded = true
	}

	query := url.Values{"track_name": {tags.Title}, "artist_name": {tags.Artist}, "duration": {strconv.Itoa(tags.Seconds)}}
	if tags.Album != "" {
		query.Set("album_name", tags.Album)
	}
	doc, sent, err := l.request(ctx, query, tags, l.debounce)
	if errors.Is(err, ErrNoOnlineLyrics) && tags.Album != "" && ctx.Err() == nil {
		query.Del("album_name")
		var fallbackSent bool
		doc, fallbackSent, err = l.request(ctx, query, tags, 0)
		sent = sent || fallbackSent
	}
	switch {
	case err == nil:
		entry = onlineCacheEntry{Doc: doc, Status: foundLyrics, Expires: l.now().Add(positiveTTL)}
	case errors.Is(err, ErrNoOnlineLyrics):
		entry = onlineCacheEntry{Status: missingLyrics, Expires: l.now().Add(negativeTTL)}
	case errors.Is(err, ErrInstrumental):
		entry = onlineCacheEntry{Status: instrumentalLyrics, Expires: l.now().Add(positiveTTL)}
	case sent && !errors.Is(err, ErrOnlineCooldown):
		// If a request was started and failed or was cancelled, don't
		// immediately repeat it when the same title is selected again.
		entry = onlineCacheEntry{Status: unavailableLyrics, Expires: l.now().Add(transientTTL)}
	default:
		return doc, err
	}
	l.remember(key, entry)
	if entry.Status != unavailableLyrics && l.disk.write(key+".json", entry) {
		l.disk.trim()
	}
	return doc, err
}

func (l *LRCLIB) remember(key string, entry onlineCacheEntry) {
	if _, ok := l.cache[key]; !ok && len(l.cache) >= 48 {
		var oldest string
		var expiry time.Time
		for k, value := range l.cache {
			if expiry.IsZero() || value.Expires.Before(expiry) {
				oldest, expiry = k, value.Expires
			}
		}
		delete(l.cache, oldest)
	}
	l.cache[key] = entry
}

func (l *LRCLIB) waitForSlot(ctx context.Context, debounce time.Duration) error {
	now := l.now()
	if now.Before(l.retryAfter) {
		return ErrOnlineCooldown
	}
	if delay := max(l.nextRequest.Sub(now), debounce); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return ctx.Err()
}

func retryDeadline(now time.Time, value string, fallback time.Duration) time.Time {
	value = strings.TrimSpace(value)
	if seconds, err := strconv.ParseUint(value, 10, 64); err == nil {
		const maxSeconds = uint64(math.MaxInt64 / int64(time.Second))
		return now.Add(time.Duration(min(seconds, maxSeconds)) * time.Second)
	}
	if deadline, err := http.ParseTime(value); err == nil {
		return maxTime(now, deadline)
	}
	return now.Add(fallback)
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func cleanTag(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	if len(value) > 512 {
		return ""
	}
	return value
}

func (l *LRCLIB) request(ctx context.Context, query url.Values, tags TrackSignature, debounce time.Duration) (Lyrics, bool, error) {
	if err := l.waitForSlot(ctx, debounce); err != nil {
		return Lyrics{}, false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://lrclib.net/api/get?"+query.Encode(), nil)
	if err != nil {
		return Lyrics{}, false, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "SpectraPlayer/0.26")
	// Set the next start time only after the current response is done.
	defer func() { l.nextRequest = l.now().Add(l.minSpacing) }()
	resp, err := l.client.Do(req)
	if err != nil {
		return Lyrics{}, true, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return Lyrics{}, true, ErrNoOnlineLyrics
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		l.retryAfter = retryDeadline(l.now(), resp.Header.Get("Retry-After"), time.Minute)
		l.disk.write(cooldownFile, l.retryAfter)
		return Lyrics{}, true, ErrOnlineCooldown
	}
	if resp.StatusCode >= 500 {
		l.retryAfter = retryDeadline(l.now(), resp.Header.Get("Retry-After"), transientTTL)
		return Lyrics{}, true, ErrOnlineCooldown
	}
	if resp.StatusCode != http.StatusOK {
		return Lyrics{}, true, fmt.Errorf("lyrics provider HTTP %d", resp.StatusCode)
	}
	doc, err := decodeOnlineLyrics(resp.Body, tags)
	return doc, true, err
}

func decodeOnlineLyrics(body io.Reader, tags TrackSignature) (Lyrics, error) {
	const maxResponse = 512 << 10
	raw, err := io.ReadAll(io.LimitReader(body, maxResponse+1))
	if err != nil {
		return Lyrics{}, err
	}
	if len(raw) > maxResponse {
		return Lyrics{}, errors.New("lyrics response too large")
	}
	var result struct {
		TrackName, ArtistName     string
		Duration                  float64
		Instrumental              bool
		SyncedLyrics, PlainLyrics string
	}
	if err = json.Unmarshal(raw, &result); err != nil {
		return Lyrics{}, err
	}
	if !strings.EqualFold(cleanTag(result.TrackName), tags.Title) ||
		!strings.EqualFold(cleanTag(result.ArtistName), tags.Artist) ||
		result.Duration <= 0 || math.Abs(result.Duration-float64(tags.Seconds)) > 2 {
		return Lyrics{}, ErrNoOnlineLyrics
	}
	if result.Instrumental {
		return Lyrics{}, ErrInstrumental
	}
	if result.SyncedLyrics != "" {
		out := ParseLRC(result.SyncedLyrics)
		if len(out.Lines) > 0 || (out.Plain != "" && strings.TrimSpace(result.PlainLyrics) == "") {
			return out, nil
		}
	}
	if plain := strings.TrimSpace(normalize(result.PlainLyrics)); plain != "" {
		return Lyrics{Plain: plain}, nil
	}
	return Lyrics{}, ErrNoOnlineLyrics
}
