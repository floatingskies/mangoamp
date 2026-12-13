//go:build !unix

package player

import (
	"errors"
	"os/exec"
)

func configureProcess(*exec.Cmd) {}

func terminateProcess(cmd *exec.Cmd) {
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func killProcess(cmd *exec.Cmd) { terminateProcess(cmd) }

// Pause and resume are not portable outside Unix; they report failure and the
// TUI falls back to stopping the stream.
func pauseProcess(*exec.Cmd) error  { return errors.New("pause is not supported on this platform") }
func resumeProcess(*exec.Cmd) error { return errors.New("resume is not supported on this platform") }
