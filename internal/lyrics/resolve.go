package lyrics

import (
	"context"
	"errors"
	"math"

	"example.local/spectra-player/internal/medialib"
)

type Finder interface {
	Lookup(context.Context, TrackSignature) (Lyrics, error)
}

// Resolve keeps local sources first. The external service is never consulted
// for a locally present text, a damaged sidecar, or an untagged recording.
func Resolve(ctx context.Context, path string, duration float64, provider Finder, startOnline func()) (Lyrics, bool, error) {
	if err := ctx.Err(); err != nil {
		return Lyrics{}, false, err
	}
	doc, err := Load(path)
	if provider == nil || !errors.Is(err, ErrMissing) {
		return doc, false, err
	}
	if math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 || duration > 24*60*60 {
		return Lyrics{}, true, ErrMissingTrackTags
	}
	tags := medialib.Metadata(path)
	if tags.Title == "" || tags.Artist == "" {
		return Lyrics{}, true, ErrMissingTrackTags
	}
	if startOnline != nil {
		startOnline()
	}
	doc, err = provider.Lookup(ctx, TrackSignature{Title: tags.Title, Artist: tags.Artist, Album: tags.Album, Seconds: int(math.Round(duration))})
	return doc, true, err
}
