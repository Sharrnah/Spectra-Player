package medialib

import (
	"cmp"
	"slices"
	"strings"
)

type Order string

const (
	OrderPath   Order = "path"
	OrderTitle  Order = "title"
	OrderArtist Order = "artist"
	OrderAlbum  Order = "album"
)

func ParseOrder(value string) Order {
	switch Order(value) {
	case OrderTitle, OrderArtist, OrderAlbum:
		return Order(value)
	default:
		return OrderPath
	}
}

// Ordered prepares a view without reordering or copying track metadata.
func (idx SearchIndex) Ordered(order Order) SearchIndex {
	idx.order = nil
	if order == OrderPath {
		return idx
	}
	type key struct {
		index              int
		primary, secondary string
	}
	keys := make([]key, len(idx.tracks))
	for i, track := range idx.tracks {
		field := track.Title
		switch order {
		case OrderArtist:
			field = track.Artist
		case OrderAlbum:
			field = track.Album
		}
		keys[i] = key{i, strings.ToLower(field), strings.ToLower(track.Title)}
	}
	slices.SortStableFunc(keys, func(a, b key) int {
		if a.primary == "" && b.primary != "" {
			return 1
		}
		if a.primary != "" && b.primary == "" {
			return -1
		}
		if c := cmp.Compare(a.primary, b.primary); c != 0 {
			return c
		}
		return cmp.Compare(a.secondary, b.secondary)
	})
	idx.order = make([]int, len(keys))
	for i, k := range keys {
		idx.order[i] = k.index
	}
	return idx
}
