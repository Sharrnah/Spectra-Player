//go:build !windows

package videomedia

import "os/exec"

func configureProcess(cmd *exec.Cmd) {}
