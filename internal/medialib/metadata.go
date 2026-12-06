package medialib

import (
	"os"
	"path/filepath"
	"strings"
)

// Metadata reads display tags without mutating the library or audio file.
func Metadata(path string) Track {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".mp3" && ext != ".flac" {
		return Track{}
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return Track{}
	}
	f, err := os.Open(path)
	if err != nil {
		return Track{}
	}
	defer f.Close()
	return readTags(f, ext)
}
