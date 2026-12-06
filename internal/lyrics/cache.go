package lyrics

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	positiveTTL       = 30 * 24 * time.Hour
	negativeTTL       = 24 * time.Hour
	transientTTL      = 30 * time.Second
	maxCacheEntry     = 512 << 10
	maxDiskCacheBytes = 32 << 20
	maxDiskCacheFiles = 512
)

const (
	foundLyrics        = "found"
	missingLyrics      = "missing"
	instrumentalLyrics = "instrumental"
	unavailableLyrics  = "unavailable"
)

type onlineCacheEntry struct {
	Doc     Lyrics    `json:"lyrics,omitempty"`
	Status  string    `json:"status"`
	Expires time.Time `json:"expires"`
}

func (e onlineCacheEntry) result() (Lyrics, error) {
	switch e.Status {
	case foundLyrics:
		return e.Doc, nil
	case missingLyrics:
		return Lyrics{}, ErrNoOnlineLyrics
	case instrumentalLyrics:
		return Lyrics{}, ErrInstrumental
	default:
		return Lyrics{}, ErrOnlineCooldown
	}
}

func signatureKey(tags TrackSignature) string {
	tags.Title = strings.ToLower(tags.Title)
	tags.Artist = strings.ToLower(tags.Artist)
	tags.Album = strings.ToLower(tags.Album)
	raw, _ := json.Marshal(tags)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

type onlineDiskCache string

func (c onlineDiskCache) read(name string, into any) bool {
	if c == "" {
		return false
	}
	path := filepath.Join(string(c), name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxCacheEntry {
		return false
	}
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxCacheEntry {
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxCacheEntry+1))
	return err == nil && len(raw) <= maxCacheEntry && json.Unmarshal(raw, into) == nil
}

func (c onlineDiskCache) write(name string, data any) bool {
	if c == "" {
		return false
	}
	raw, err := json.Marshal(data)
	if err != nil || len(raw) > maxCacheEntry || os.MkdirAll(string(c), 0700) != nil {
		return false
	}
	tmp, err := os.CreateTemp(string(c), "lyrics-*.tmp")
	if err != nil {
		return false
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(raw)
	closeErr := tmp.Close()
	return errors.Join(writeErr, closeErr) == nil && os.Rename(tmp.Name(), filepath.Join(string(c), name)) == nil
}

func (c onlineDiskCache) trim() {
	dir := string(c)
	files, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var entries []os.FileInfo
	var total int64
	for _, file := range files {
		base, ok := strings.CutSuffix(file.Name(), ".json")
		if _, err := hex.DecodeString(base); !ok || len(base) != 64 || err != nil {
			continue // Never delete files outside this cache's hashed key space.
		}
		if info, err := file.Info(); err == nil && info.Mode().IsRegular() {
			entries = append(entries, info)
			total += info.Size()
		}
	}
	if len(entries) <= maxDiskCacheFiles && total <= maxDiskCacheBytes {
		return
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].ModTime().Before(entries[j].ModTime()) })
	for i, info := range entries {
		if len(entries)-i <= maxDiskCacheFiles && total <= maxDiskCacheBytes {
			break
		}
		if os.Remove(filepath.Join(dir, info.Name())) == nil {
			total -= info.Size()
		}
	}
}
