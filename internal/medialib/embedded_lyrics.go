package medialib

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
)

// EmbeddedLyrics finds MP3 USLT/ULT or a FLAC lyric comment. Unlike Track
// metadata, it is returned only on demand and is never part of the music index.
func EmbeddedLyrics(path string) (text string) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".mp3" && ext != ".flac" {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if ext == ".mp3" {
		visitID3v2(f, func(name string, body []byte) bool {
			if name == "USLT" || name == "ULT" {
				text = id3Lyrics(body)
			}
			return text != ""
		})
		return text
	}
	var plain string
	visitFLAC(f, func(key, value string) bool {
		const maxLyricsBytes = 256 << 10
		if len(value) > maxLyricsBytes {
			return false
		}
		switch key {
		case "SYNCEDLYRICS", "SYNCED LYRICS":
			text = cleanText(value)
		case "LYRICS", "UNSYNCEDLYRICS", "UNSYNCED LYRICS":
			if plain == "" {
				plain = cleanText(value)
			}
		}
		return text != ""
	})
	if text == "" {
		text = plain
	}
	return text
}

func id3Lyrics(body []byte) string {
	if len(body) < 5 || len(body) > 256<<10 {
		return ""
	}
	encoding := body[0]
	payload := body[4:] // encoding and ISO language
	if encoding == 0 || encoding == 3 {
		_, text, ok := bytes.Cut(payload, []byte{0})
		if !ok {
			return ""
		}
		return id3Text(append([]byte{encoding}, text...))
	}
	if encoding != 1 && encoding != 2 {
		return ""
	}
	for i := 0; i+1 < len(payload); i += 2 {
		if payload[i] == 0 && payload[i+1] == 0 {
			text := payload[i+2:]
			prefix := []byte{encoding}
			// Some taggers omit a second UTF-16 BOM; inherit the descriptor's.
			if encoding == 1 && bytes.HasPrefix(payload, []byte{0xff, 0xfe}) &&
				!bytes.HasPrefix(text, []byte{0xff, 0xfe}) && !bytes.HasPrefix(text, []byte{0xfe, 0xff}) {
				prefix = append(prefix, 0xff, 0xfe)
			}
			return id3Text(append(prefix, text...))
		}
	}
	return ""
}
