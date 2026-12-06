// Package lyrics reads local text and line-synchronized lyrics.
package lyrics

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"example.local/spectra-player/internal/medialib"
)

var (
	ErrMissing = errors.New("no local lyrics")
	ErrInvalid = errors.New("invalid or oversized lyric file")
	timestamp  = regexp.MustCompile(`^\[(\d{1,4}):(\d{2})(?:\.(\d{1,3}))?\]`)
	offsetTag  = regexp.MustCompile(`(?i)^\[offset:([+-]?\d{1,8})\]$`)
	tag        = regexp.MustCompile(`^\[[a-zA-Z]+:[^\]]*\]$`)
	wordTime   = regexp.MustCompile(`<\d{1,4}:\d{2}(?:\.\d{1,3})?>`)
)

const maxSize = 256 << 10

type Line struct {
	At   time.Duration
	Text string
}
type Lyrics struct {
	Lines []Line
	Plain string
}

func (l Lyrics) IndexAt(position time.Duration) int {
	return sort.Search(len(l.Lines), func(i int) bool { return l.Lines[i].At > position }) - 1
}

func Load(audioPath string) (Lyrics, error) {
	base := strings.TrimSuffix(audioPath, filepath.Ext(audioPath))
	var failure error
	for _, suffix := range []string{".lrc", ".LRC", ".txt", ".TXT"} {
		value, err := read(base + suffix)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err == nil {
			if strings.EqualFold(suffix, ".lrc") {
				out := ParseLRC(value)
				if len(out.Lines) != 0 || out.Plain != "" {
					return out, nil
				}
			} else if value = strings.TrimSpace(value); value != "" {
				return Lyrics{Plain: value}, nil
			}
			err = ErrInvalid
		}
		failure = err
	}
	if value := medialib.EmbeddedLyrics(audioPath); value != "" {
		out := ParseLRC(value)
		if len(out.Lines) != 0 || out.Plain != "" {
			return out, nil
		}
	}
	if failure != nil {
		return Lyrics{}, failure
	}
	return Lyrics{}, ErrMissing
}

func read(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > maxSize {
		return "", ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxSize {
		return "", ErrInvalid
	}
	if bytes.HasPrefix(data, []byte{0xff, 0xfe}) || bytes.HasPrefix(data, []byte{0xfe, 0xff}) {
		var order binary.ByteOrder = binary.LittleEndian
		if data[0] == 0xfe {
			order = binary.BigEndian
		}
		data = data[2:]
		if len(data)%2 != 0 {
			return "", ErrInvalid
		}
		words := make([]uint16, len(data)/2)
		for i := range words {
			words[i] = order.Uint16(data[i*2:])
		}
		return normalize(string(utf16.Decode(words))), nil
	}
	if !utf8.Valid(data) {
		return "", ErrInvalid
	}
	return normalize(string(data)), nil
}

func normalize(value string) string {
	value = strings.TrimPrefix(value, "\ufeff")
	return strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n")
}

func ParseLRC(content string) Lyrics {
	var out Lyrics
	var adjustment time.Duration
	var plain []string
	for row := range strings.SplitSeq(normalize(content), "\n") {
		row = strings.TrimSpace(row)
		if m := offsetTag.FindStringSubmatch(row); m != nil {
			millis, _ := strconv.ParseInt(m[1], 10, 64)
			adjustment = time.Duration(millis) * time.Millisecond
			continue
		}
		if tag.MatchString(row) {
			continue
		}
		var times []time.Duration
		for {
			m := timestamp.FindStringSubmatch(row)
			if m == nil {
				break
			}
			row = strings.TrimSpace(row[len(m[0]):])
			minutes, _ := strconv.Atoi(m[1])
			seconds, _ := strconv.Atoi(m[2])
			if seconds >= 60 {
				continue
			}
			millis, _ := strconv.Atoi((m[3] + "000")[:3])
			times = append(times, time.Duration(minutes)*time.Minute+time.Duration(seconds)*time.Second+time.Duration(millis)*time.Millisecond)
		}
		if len(times) == 0 {
			plain = append(plain, row)
			continue
		}
		row = strings.TrimSpace(wordTime.ReplaceAllString(row, ""))
		for _, t := range times {
			out.Lines = append(out.Lines, Line{At: t, Text: row})
		}
	}
	if len(out.Lines) == 0 {
		out.Plain = strings.TrimSpace(strings.Join(plain, "\n"))
		return out
	}
	// A positive LRC offset makes the text appear earlier.
	for i := range out.Lines {
		out.Lines[i].At = max(0, out.Lines[i].At-adjustment)
	}
	slices.SortStableFunc(out.Lines, func(a, b Line) int { return cmp.Compare(a.At, b.At) })
	unique := out.Lines[:0]
	for _, line := range out.Lines {
		if tail := len(unique) - 1; tail >= 0 && line.At == unique[tail].At {
			if line.Text != "" && line.Text != unique[tail].Text {
				if unique[tail].Text != "" {
					unique[tail].Text += "\n"
				}
				unique[tail].Text += line.Text
			}
			continue
		}
		unique = append(unique, line)
	}
	out.Lines = unique
	return out
}
