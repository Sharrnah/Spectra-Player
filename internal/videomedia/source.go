// Package videomedia decodes local media through the app-local FFmpeg tools.
// The normal music path has no dependency on either executable.
package videomedia

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const Rate = 48000
const FPS = 24

var Extensions = []string{".mp4", ".m4v", ".mov", ".mkv", ".webm"}

func Supports(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, e := range Extensions {
		if e == ext {
			return true
		}
	}
	return false
}

// AudioTrack and SubtitleTrack use ffprobe's global stream indexes, which
// match FFmpeg's explicit stream mapping.
type AudioTrack struct {
	Index                  int
	Language, Title, Codec string
	Default                bool
	channels               int
}

type SubtitleTrack struct {
	Index                  int
	Language, Title, Codec string
	Default, Forced        bool
}

type Source struct {
	path, ffmpeg           string
	Seconds                float64
	Width, Height          int
	audioIndex             int
	videoIndex             int
	videoCodec, videoPixel string
	videoRotated           bool
	audioTracks            []AudioTrack
	subtitleTracks         []SubtitleTrack
}

func (s *Source) AudioTracks() []AudioTrack { return slices.Clone(s.audioTracks) }

func (s *Source) SubtitleTracks() []SubtitleTrack { return slices.Clone(s.subtitleTracks) }

// DefaultAudioTrack returns -1 for a video without an audio stream.
func (s *Source) DefaultAudioTrack() int { return s.audioIndex }

// openInput accepts regular local media only, not playlists, protocols or URLs.
func openInput(path string) []string {
	return []string{"-protocol_whitelist", "file,pipe", "-format_whitelist", "mov,matroska,webm", "-i", path}
}

func Open(path string) (*Source, error) { return openWith(path, installedTools) }

func openWith(path string, findTools func() (toolPaths, error)) (*Source, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	f, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !f.Mode().IsRegular() {
		return nil, errors.New("not a regular video file")
	}
	tools, err := findTools()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	args := []string{"-v", "error", "-show_entries", "format=duration:stream=index,codec_type,codec_name,pix_fmt,channels,width,height,display_aspect_ratio:stream_tags=language,title:stream_disposition=attached_pic,default,forced:stream_side_data=rotation", "-of", "json"}
	cmd := exec.CommandContext(ctx, tools.ffprobe, append(args, openInput(abs)...)...)
	cmd.Dir = filepath.Dir(cmd.Path)
	configureProcess(cmd)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	const limit = 1 << 20
	raw, readErr := io.ReadAll(io.LimitReader(pipe, limit+1))
	if len(raw) > limit || readErr != nil {
		cancel()
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("video metadata: %w", ctx.Err())
	}
	if err != nil || readErr != nil {
		return nil, errors.New("could not read local video metadata")
	}
	var meta struct {
		Format  struct{ Duration string }
		Streams []struct {
			Index         int
			Kind          string `json:"codec_type"`
			Codec         string `json:"codec_name"`
			Pixel         string `json:"pix_fmt"`
			Channels      int
			Width, Height int
			Aspect        string `json:"display_aspect_ratio"`
			Disposition   struct {
				Cover   int `json:"attached_pic"`
				Default int `json:"default"`
				Forced  int `json:"forced"`
			}
			Tags struct {
				Language string `json:"language"`
				Title    string `json:"title"`
			}
			Side []struct{ Rotation int } `json:"side_data_list"`
		}
	}
	if err = json.Unmarshal(raw, &meta); err != nil {
		return nil, err
	}
	sec, err := strconv.ParseFloat(meta.Format.Duration, 64)
	if err != nil || !(sec > 0) || math.IsInf(sec, 0) || sec >= float64(math.MaxInt)/Rate {
		return nil, errors.New("video has no valid finite duration")
	}
	s := &Source{path: abs, ffmpeg: tools.ffmpeg, Seconds: sec, audioIndex: -1, videoIndex: -1}
	defaultFound := false
	for _, st := range meta.Streams {
		if st.Kind == "audio" {
			isDefault := st.Disposition.Default != 0
			s.audioTracks = append(s.audioTracks, AudioTrack{
				Index: st.Index, Language: st.Tags.Language, Title: st.Tags.Title, Codec: st.Codec,
				Default: isDefault, channels: st.Channels,
			})
			if s.audioIndex < 0 || !defaultFound && isDefault {
				s.audioIndex, defaultFound = st.Index, isDefault
			}
		}
		if st.Kind == "subtitle" {
			s.subtitleTracks = append(s.subtitleTracks, SubtitleTrack{
				Index: st.Index, Language: st.Tags.Language, Title: st.Tags.Title, Codec: st.Codec,
				Default: st.Disposition.Default != 0, Forced: st.Disposition.Forced != 0,
			})
		}
		if st.Kind != "video" || s.videoIndex >= 0 || st.Disposition.Cover != 0 || st.Width < 1 || st.Height < 1 {
			continue
		}
		aspect := float64(st.Width) / float64(st.Height)
		var x, y float64
		if _, e := fmt.Sscanf(st.Aspect, "%f:%f", &x, &y); e == nil && x > 0 && y > 0 {
			aspect = x / y
		}
		height := float64(st.Height)
		for _, sd := range st.Side {
			if sd.Rotation%360 != 0 {
				s.videoRotated = true
			}
			if sd.Rotation%180 != 0 {
				aspect = 1 / aspect
				height = float64(st.Width)
				break
			}
		}
		height = math.Min(height, math.Min(720, 1280/aspect))
		s.Width = max(1, min(1280, int(math.Round(height*aspect))))
		s.Height = max(1, min(720, int(math.Round(height))))
		s.videoIndex = st.Index
		s.videoCodec, s.videoPixel = st.Codec, st.Pixel
	}
	if s.videoIndex < 0 {
		return nil, errors.New("file contains no video track")
	}
	return s, nil
}

type process struct {
	cmd    *exec.Cmd
	out    io.ReadCloser
	waited bool
	err    error
}

func (s *Source) start(ctx context.Context, offset float64, opts ...string) (*process, error) {
	return s.startTool(ctx, s.ffmpeg, offset, nil, opts...)
}

func (s *Source) startTool(ctx context.Context, tool string, offset float64, input []string, opts ...string) (*process, error) {
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-threads", "2", "-filter_threads", "1"}
	if offset > 0 {
		args = append(args, "-ss", strconv.FormatFloat(offset, 'f', 6, 64))
	}
	args = append(args, input...)
	args = append(args, openInput(s.path)...)
	args = append(args, opts...)
	args = append(args, "pipe:1")
	cmd := exec.CommandContext(ctx, tool, args...)
	cmd.Dir = filepath.Dir(cmd.Path)
	configureProcess(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	return &process{cmd: cmd, out: out}, nil
}
func (p *process) wait() error {
	if !p.waited {
		p.err = p.cmd.Wait()
		p.waited = true
	}
	return p.err
}
func (p *process) close() {
	if p == nil || p.waited {
		return
	}
	_ = p.cmd.Process.Kill()
	_ = p.out.Close()
	_ = p.wait()
}
