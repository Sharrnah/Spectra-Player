package playlist

import (
	"bufio"
	"context"
	"errors"
	"example.local/spectra-player/internal/videomedia"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Keep the shared formats in sync with the decoder.
var MediaExtensions = append([]string{".mp3", ".flac", ".wav", ".ogg", ".oga"}, videomedia.Extensions...)

func MediaPath(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, valid := range MediaExtensions {
		if ext == valid {
			return true
		}
	}
	return false
}

func IsPlaylist(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".m3u", ".m3u8":
		return true
	default:
		return false
	}
}

// Folder reads only files, and never descends into directory symlinks.
func Folder(root string, recursive bool) ([]string, int, error) {
	return FolderContext(context.Background(), root, recursive)
}

// FolderContext stops between entries and returns the cancellation error.
func FolderContext(ctx context.Context, root string, recursive bool) (paths []string, skipped int, err error) {
	if err = ctx.Err(); err != nil {
		return
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return
	}
	// The folder explicitly chosen by the user may itself be a symlink.
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return
	}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			if path == root {
				return walkErr
			}
			skipped++
			if d == nil || d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if path != root && !recursive {
				return filepath.SkipDir
			}
			return nil
		}
		if MediaPath(path) && d.Type().IsRegular() {
			paths = append(paths, path)
		}
		return nil
	})
	if ctx.Err() != nil {
		return nil, skipped, ctx.Err()
	}
	sort.SliceStable(paths, func(i, j int) bool { return strings.ToLower(paths[i]) < strings.ToLower(paths[j]) })
	return
}

// ReadM3U resolves local paths relative to the playlist; remote entries are ignored.
func ReadM3U(reader io.Reader, directory string) (paths []string, skipped int, err error) {
	scan := bufio.NewScanner(reader)
	scan.Buffer(make([]byte, 4096), 1<<20)
	first := true
	for scan.Scan() {
		line := scan.Text()
		if first {
			line = strings.TrimPrefix(line, "\uFEFF")
			first = false
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !filepath.IsAbs(line) {
			u, e := url.Parse(line)
			if e == nil && u.IsAbs() {
				if u.Scheme != "file" || (u.Host != "" && u.Host != "localhost") {
					skipped++
					continue
				}
				line = u.Path
				if runtime.GOOS == "windows" && len(line) >= 3 && line[0] == '/' && line[2] == ':' {
					line = line[1:]
				}
			}
		}
		if !filepath.IsAbs(line) {
			line = filepath.Join(directory, line)
		}
		p, e := filepath.Abs(line)
		if e != nil || !MediaPath(p) {
			skipped++
			continue
		}
		info, e := os.Stat(p)
		if e != nil || !info.Mode().IsRegular() {
			skipped++
			continue
		}
		paths = append(paths, p)
	}
	return paths, skipped, scan.Err()
}

func WriteM3U(writer io.Writer, directory string, tracks []string) error {
	if len(tracks) == 0 {
		return errors.New("Die Wiedergabeliste ist leer.")
	}
	w := bufio.NewWriter(writer)
	if _, err := fmt.Fprintln(w, "#EXTM3U"); err != nil {
		return err
	}
	for _, track := range tracks {
		if strings.ContainsAny(track, "\r\n") {
			return fmt.Errorf("Dateiname mit Zeilenumbruch: %s", filepath.Base(track))
		}
		out := track
		if rel, err := filepath.Rel(directory, track); err == nil {
			out = filepath.ToSlash(rel)
			if strings.HasPrefix(out, "#") || strings.Contains(out, ":") && !strings.HasPrefix(out, "../") {
				out = "./" + out
			}
		}
		if _, err := fmt.Fprintln(w, out); err != nil {
			return err
		}
	}
	return w.Flush()
}
