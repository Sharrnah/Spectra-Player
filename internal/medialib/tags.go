package medialib

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
	"unicode/utf16"
)

// Limit optional metadata work, particularly for very large embedded artwork.
const maxTagSize = 8 << 20

func readTags(r io.ReadSeeker, ext string) Track {
	switch ext {
	case ".mp3":
		t := readID3v2(r)
		fillMissing(&t, readID3v1(r))
		return t
	case ".flac":
		return readFLAC(r)
	default:
		return Track{}
	}
}

func fillMissing(t *Track, fallback Track) {
	if t.Title == "" {
		t.Title = fallback.Title
	}
	if t.Artist == "" {
		t.Artist = fallback.Artist
	}
	if t.Album == "" {
		t.Album = fallback.Album
	}
}

func readID3v1(r io.ReadSeeker) Track {
	var tag [128]byte
	if _, err := r.Seek(-int64(len(tag)), io.SeekEnd); err != nil {
		return Track{}
	}
	if _, err := io.ReadFull(r, tag[:]); err != nil || string(tag[:3]) != "TAG" {
		return Track{}
	}
	return Track{Title: cleanText(latin1(tag[3:33])), Artist: cleanText(latin1(tag[33:63])), Album: cleanText(latin1(tag[63:93]))}
}

func readID3v2(r io.Reader) (t Track) {
	visitID3v2(r, func(name string, body []byte) bool {
		var dest *string
		switch name {
		case "TIT2", "TT2":
			dest = &t.Title
		case "TPE1", "TP1":
			dest = &t.Artist
		case "TALB", "TAL":
			dest = &t.Album
		}
		if dest != nil && *dest == "" {
			*dest = id3Text(body)
		}
		return t.Title != "" && t.Artist != "" && t.Album != ""
	})
	return t
}

func visitID3v2(r io.Reader, visit func(string, []byte) bool) {
	var h [10]byte
	if _, err := io.ReadFull(r, h[:]); err != nil || string(h[:3]) != "ID3" {
		return
	}
	v := h[3]
	if v < 2 || v > 4 || v == 2 && h[5]&0x40 != 0 {
		return
	}
	n := syncsafe(h[6:])
	if n <= 0 || n > maxTagSize {
		return
	}
	frames := make([]byte, n)
	if _, err := io.ReadFull(r, frames); err != nil {
		return
	}
	if v < 4 && h[5]&0x80 != 0 {
		frames = deunsync(frames)
	}
	if v >= 3 && h[5]&0x40 != 0 {
		if len(frames) < 4 {
			return
		}
		var skip int
		if v == 3 {
			if size := binary.BigEndian.Uint32(frames[:4]); size <= uint32(len(frames)-4) {
				skip = 4 + int(size)
			}
		} else {
			skip = syncsafe(frames[:4])
		}
		if skip < 4 || skip > len(frames) {
			return
		}
		frames = frames[skip:]
	}
	for len(frames) >= 6 {
		if frames[0] == 0 {
			break
		}
		head, name, size := 6, string(frames[:3]), int(frames[3])<<16|int(frames[4])<<8|int(frames[5])
		var flags byte
		if v >= 3 {
			head = 10
			if len(frames) < head {
				break
			}
			name = string(frames[:4])
			flags = frames[9]
			if v == 4 {
				size = syncsafe(frames[4:8])
			} else {
				if size32 := binary.BigEndian.Uint32(frames[4:8]); size32 <= uint32(len(frames)-head) {
					size = int(size32)
				} else {
					break
				}
			}
		}
		if size < 0 || size > len(frames)-head {
			break
		}
		body := frames[head : head+size]
		frames = frames[head+size:]
		if v == 3 && flags&0xe0 != 0 || v == 4 && flags&0x0c != 0 {
			continue
		}
		if v == 4 {
			if flags&0x40 != 0 && len(body) > 0 {
				body = body[1:]
			}
			if flags&0x01 != 0 {
				if len(body) < 4 {
					continue
				}
				body = body[4:]
			}
			if flags&0x02 != 0 || h[5]&0x80 != 0 {
				body = deunsync(body)
			}
		}
		if visit(name, body) {
			return
		}
	}
}

func syncsafe(b []byte) int {
	n := 0
	for _, c := range b {
		if c&0x80 != 0 {
			return -1
		}
		n = n<<7 | int(c)
	}
	return n
}

func deunsync(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		out = append(out, b[i])
		if b[i] == 0xff && i+1 < len(b) && b[i+1] == 0 {
			i++
		}
	}
	return out
}

func id3Text(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	encoding := b[0]
	b = b[1:]
	switch encoding {
	case 0:
		return cleanText(latin1(b))
	case 3:
		return cleanText(string(b))
	case 1, 2:
		var order binary.ByteOrder = binary.BigEndian
		if encoding == 1 {
			if bytes.HasPrefix(b, []byte{0xff, 0xfe}) {
				order = binary.LittleEndian
				b = b[2:]
			} else if bytes.HasPrefix(b, []byte{0xfe, 0xff}) {
				b = b[2:]
			}
		}
		words := make([]uint16, 0, len(b)/2)
		for len(b) >= 2 {
			w := order.Uint16(b)
			if w == 0 {
				break
			}
			words = append(words, w)
			b = b[2:]
		}
		return cleanText(string(utf16.Decode(words)))
	default:
		return ""
	}
}

func latin1(b []byte) string {
	var s strings.Builder
	s.Grow(len(b))
	for _, c := range b {
		s.WriteRune(rune(c))
	}
	return s.String()
}

func cleanText(s string) string {
	s, _, _ = strings.Cut(s, "\x00")
	return strings.TrimSpace(strings.ToValidUTF8(strings.TrimPrefix(s, "\uFEFF"), "�"))
}
