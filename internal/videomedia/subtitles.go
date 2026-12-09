package videomedia

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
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
)

const (
	// Negative values do not collide with FFmpeg's embedded stream indices.
	SidecarSubtitleIndex = -1
	maxSubtitleSize      = 8 << 20
	maxSubtitleCues      = 25_000
	maxCaptionRunes      = 1_000
)

var (
	errInvalidSubtitles = errors.New("invalid or oversized subtitles")
	errSubtitleTrack    = errors.New("unsupported or missing subtitle track")
	srtTimestamp        = regexp.MustCompile(`^(\d{1,5}):([0-5]\d):([0-5]\d)[,.](\d{3})$`)
	srtStyle            = regexp.MustCompile(`(?i)</?(?:b|i|u|s|font)(?:\s+[^>\n]*)?>|\{\\an[1-9]\}`)
	srtLineBreak        = regexp.MustCompile(`(?i)<br\s*/?>`)
)

type SubtitleOption struct {
	Index                  int
	Title, Language, Codec string
	Supported              bool
}

// SubtitleOptions includes embedded streams plus one same-name .srt beside
// the movie. Bitmap tracks are reported but not selectable as plain text.
func (s *Source) SubtitleOptions() []SubtitleOption {
	var out []SubtitleOption
	for _, track := range s.SubtitleTracks() {
		out = append(out, SubtitleOption{
			Index: track.Index, Title: track.Title, Language: track.Language,
			Codec: track.Codec, Supported: supportedSubtitle(track.Codec),
		})
	}
	if path := s.subtitleSidecar(); path != "" {
		out = append(out, SubtitleOption{
			Index: SidecarSubtitleIndex, Title: filepath.Base(path), Codec: "subrip", Supported: true,
		})
	}
	return out
}

func supportedSubtitle(codec string) bool {
	switch codec {
	case "subrip", "ass", "ssa", "mov_text", "webvtt", "text":
		return true
	default:
		return false
	}
}

func (s *Source) subtitleSidecar() string {
	base := strings.TrimSuffix(s.path, filepath.Ext(s.path))
	for _, extension := range [...]string{".srt", ".SRT"} {
		path := base + extension
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

// LoadSubtitles resolves only the chosen local stream. FFmpeg converts its
// timestamps and rich text to SubRip. The caller cancels an obsolete load.
func (s *Source) LoadSubtitles(ctx context.Context, index int) (Subtitles, error) {
	if err := ctx.Err(); err != nil {
		return Subtitles{}, err
	}
	if index == SidecarSubtitleIndex {
		path := s.subtitleSidecar()
		if path == "" {
			return Subtitles{}, errSubtitleTrack
		}
		file, err := os.Open(path)
		if err != nil {
			return Subtitles{}, err
		}
		defer file.Close()
		if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() || info.Size() > maxSubtitleSize {
			return Subtitles{}, errInvalidSubtitles
		}
		return readSubtitles(file)
	}
	for _, track := range s.SubtitleTracks() {
		if track.Index != index || !supportedSubtitle(track.Codec) {
			continue
		}
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		p, err := s.start(ctx, 0, "-map", "0:"+strconv.Itoa(index), "-vn", "-an", "-dn", "-c:s", "srt", "-f", "srt")
		if err != nil {
			return Subtitles{}, err
		}
		defer p.close()
		subs, err := readSubtitles(p.out)
		if ctx.Err() != nil {
			return Subtitles{}, ctx.Err()
		}
		if err != nil {
			return Subtitles{}, err
		}
		if err := p.wait(); err != nil {
			return Subtitles{}, fmt.Errorf("decode subtitle track: %w", err)
		}
		return subs, nil
	}
	return Subtitles{}, errSubtitleTrack
}

type subtitleCue struct {
	start, end, latestEnd time.Duration
	text                  string
}

// Subtitles uses sorted start times and a maximum end time for each prefix,
// so a seek needs neither a decoder restart nor a scan from the beginning.
type Subtitles struct {
	cues []subtitleCue
}

func (s Subtitles) At(seconds float64) string {
	if seconds < 0 || math.IsNaN(seconds) || seconds >= float64(math.MaxInt64)/float64(time.Second) {
		return ""
	}
	now := time.Duration(math.Round(seconds * float64(time.Second)))
	i := sort.Search(len(s.cues), func(i int) bool { return s.cues[i].start > now })
	var text [4]string
	n := len(text)
	for i > 0 && n > 0 {
		i--
		cue := s.cues[i]
		if cue.latestEnd <= now {
			break
		}
		if cue.end > now {
			n--
			text[n] = cue.text
		}
	}
	if n == len(text)-1 {
		return text[n]
	}
	return strings.Join(text[n:], "\n")
}

func readSubtitles(r io.Reader) (Subtitles, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxSubtitleSize+1))
	if err != nil {
		return Subtitles{}, err
	}
	if len(data) > maxSubtitleSize {
		return Subtitles{}, errInvalidSubtitles
	}
	if len(data) >= 2 && (bytes.HasPrefix(data, []byte{0xff, 0xfe}) || bytes.HasPrefix(data, []byte{0xfe, 0xff})) {
		if len(data)%2 != 0 {
			return Subtitles{}, errInvalidSubtitles
		}
		var order binary.ByteOrder = binary.LittleEndian
		if data[0] == 0xfe {
			order = binary.BigEndian
		}
		words := make([]uint16, (len(data)-2)/2)
		for i := range words {
			words[i] = order.Uint16(data[2+i*2:])
		}
		data = []byte(string(utf16.Decode(words)))
	}
	if !utf8.Valid(data) {
		return Subtitles{}, errInvalidSubtitles
	}
	return parseSubRip(string(data))
}

func parseSubRip(input string) (Subtitles, error) {
	input = strings.TrimPrefix(input, "\ufeff")
	input = strings.ReplaceAll(strings.ReplaceAll(input, "\r\n", "\n"), "\r", "\n")
	var cues []subtitleCue
	var pending subtitleCue
	var lines []string
	flush := func() {
		if pending.end <= pending.start || len(lines) == 0 {
			return
		}
		text := strings.TrimSpace(html.UnescapeString(srtStyle.ReplaceAllString(srtLineBreak.ReplaceAllString(strings.Join(lines, "\n"), "\n"), "")))
		if text == "" {
			return
		}
		if utf8.RuneCountInString(text) > maxCaptionRunes {
			cut := 0
			for i := range text {
				if cut == maxCaptionRunes {
					text = text[:i]
					break
				}
				cut++
			}
		}
		pending.text = text
		cues = append(cues, pending)
	}
	for line := range strings.SplitSeq(input, "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			pending, lines = subtitleCue{}, nil
			if len(cues) > maxSubtitleCues {
				return Subtitles{}, errInvalidSubtitles
			}
			continue
		}
		if pending.end > pending.start {
			lines = append(lines, line)
			continue
		}
		start, end, ok := strings.Cut(line, "-->")
		if !ok {
			continue // cue number, or malformed line
		}
		endFields := strings.Fields(end)
		if len(endFields) != 0 {
			pending.start = subtitleTimestamp(strings.TrimSpace(start))
			pending.end = subtitleTimestamp(endFields[0])
			if pending.start < 0 || pending.end <= pending.start {
				pending = subtitleCue{}
			}
		}
	}
	flush()
	if len(cues) == 0 || len(cues) > maxSubtitleCues {
		return Subtitles{}, errInvalidSubtitles
	}
	slices.SortStableFunc(cues, func(a, b subtitleCue) int { return cmp.Compare(a.start, b.start) })
	var latestEnd time.Duration
	for i := range cues {
		latestEnd = max(latestEnd, cues[i].end)
		cues[i].latestEnd = latestEnd
	}
	return Subtitles{cues: cues}, nil
}

func subtitleTimestamp(value string) time.Duration {
	match := srtTimestamp.FindStringSubmatch(value)
	if match == nil {
		return -1
	}
	var out time.Duration
	for i, unit := range [...]time.Duration{time.Hour, time.Minute, time.Second, time.Millisecond} {
		n, _ := strconv.Atoi(match[i+1])
		out += time.Duration(n) * unit
	}
	return out
}
