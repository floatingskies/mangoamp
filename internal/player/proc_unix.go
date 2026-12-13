//go:build unix

package player

import (
	"os/exec"
	"syscall"
)

func configureProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func signalGroup(cmd *exec.Cmd, sig syscall.Signal) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	// Negative PID targets the whole process group, catching any helper
	// processes the audio player spawns.
	return syscall.Kill(-cmd.Process.Pid, sig)
}

func terminateProcess(cmd *exec.Cmd) { _ = signalGroup(cmd, syscall.SIGTERM) }
func killProcess(cmd *exec.Cmd)      { _ = signalGroup(cmd, syscall.SIGKILL) }
func pauseProcess(cmd *exec.Cmd) error {
	return signalGroup(cmd, syscall.SIGSTOP)
}
func resumeProcess(cmd *exec.Cmd) error {
	return signalGroup(cmd, syscall.SIGCONT)
}
