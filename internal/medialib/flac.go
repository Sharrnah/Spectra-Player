package medialib

import (
	"encoding/binary"
	"io"
	"strings"
)

func readFLAC(r io.ReadSeeker) (t Track) {
	visitFLAC(r, func(key, value string) bool {
		switch key {
		case "TITLE":
			if t.Title == "" {
				t.Title = cleanText(value)
			}
		case "ARTIST":
			if t.Artist == "" {
				t.Artist = cleanText(value)
			}
		case "ALBUM":
			if t.Album == "" {
				t.Album = cleanText(value)
			}
		}
		return t.Title != "" && t.Artist != "" && t.Album != ""
	})
	return t
}

func visitFLAC(r io.ReadSeeker, visit func(string, string) bool) {
	var h [4]byte
	if _, err := io.ReadFull(r, h[:]); err != nil || string(h[:]) != "fLaC" {
		return
	}
	// Skip unrelated metadata without loading artwork and bound the work
	// required for a malformed chain of empty metadata blocks.
	for i := 0; i < 128; i++ {
		if _, err := io.ReadFull(r, h[:]); err != nil {
			break
		}
		size := int(h[1])<<16 | int(h[2])<<8 | int(h[3])
		if h[0]&0x7f == 4 && size <= maxTagSize {
			block := make([]byte, size)
			if _, err := io.ReadFull(r, block); err == nil {
				visitComments(block, visit)
				return
			}
			break
		}
		if h[0]&0x80 != 0 {
			break
		}
		if _, err := r.Seek(int64(size), io.SeekCurrent); err != nil {
			break
		}
	}
	return
}

func visitComments(block []byte, visit func(string, string) bool) {
	pull := func() ([]byte, bool) {
		if len(block) < 4 {
			return nil, false
		}
		n := binary.LittleEndian.Uint32(block[:4])
		block = block[4:]
		if n > uint32(len(block)) {
			return nil, false
		}
		value := block[:int(n)]
		block = block[int(n):]
		return value, true
	}
	if _, ok := pull(); !ok || len(block) < 4 {
		return
	}
	count := binary.LittleEndian.Uint32(block[:4])
	block = block[4:]
	for i := uint32(0); i < count; i++ {
		comment, ok := pull()
		if !ok {
			break
		}
		key, value, ok := strings.Cut(string(comment), "=")
		if !ok {
			continue
		}
		if visit(strings.ToUpper(key), value) {
			return
		}
	}
}
