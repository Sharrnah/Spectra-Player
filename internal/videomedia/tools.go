package videomedia

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

const toolDirectory = "video-tools"

// ErrTools indicates an incomplete application archive. Ordinary builds never
// run a different decoder from PATH or look up executables in the working directory.
var ErrTools = errors.New("video tools missing: extract the entire Spectra Player release ZIP, including the video-tools folder")

type toolPaths struct{ ffmpeg, ffprobe string }

func installedTools() (toolPaths, error) {
	exe, err := os.Executable()
	if err == nil {
		if tools, e := colocatedTools(exe); e == nil {
			return tools, nil
		}
	}
	if developerDecoderSearch {
		ff, err1 := exec.LookPath("ffmpeg")
		fp, err2 := exec.LookPath("ffprobe")
		// LookPath rejects implicit relative searches on current Go. Absolute
		// paths additionally keep this opt-in fallback stable after lookup.
		if err1 == nil && err2 == nil && filepath.IsAbs(ff) && filepath.IsAbs(fp) {
			return toolPaths{ff, fp}, nil
		}
	}
	return toolPaths{}, ErrTools
}

func colocatedTools(exe string) (toolPaths, error) {
	if !filepath.IsAbs(exe) {
		return toolPaths{}, ErrTools
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return toolPaths{}, ErrTools
	}
	dir := filepath.Join(filepath.Dir(resolved), toolDirectory)
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	t := toolPaths{filepath.Join(dir, "ffmpeg"+ext), filepath.Join(dir, "ffprobe"+ext)}
	for _, path := range []string{t.ffmpeg, t.ffprobe} {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || runtime.GOOS != "windows" && info.Mode().Perm()&0111 == 0 {
			return toolPaths{}, ErrTools
		}
	}
	return t, nil
}
