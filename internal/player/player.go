// Package player owns the external audio process used to decode and play a
// radio stream. mpv is preferred; ffplay and mplayer are fine fallbacks.
//
// With mpv, Mangoamp also opens mpv's JSON IPC socket so volume and pause
// changes apply to the running process instead of restarting the stream.
package player

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// ErrNoBackend is returned when no supported audio player is installed.
var ErrNoBackend = errors.New("no audio player found; install mpv, ffplay, or mplayer")

// backends lists the audio players Mangoamp can drive, best first.
var backends = []string{"mpv", "ffplay", "mplayer"}

// Backends returns the supported audio backend names, best first.
func Backends() []string {
	out := make([]string, len(backends))
	copy(out, backends)
	return out
}

// Player controls a single external audio process at a time.
type Player struct {
	backend string
	pref    string

	mu      sync.Mutex
	cmd     *exec.Cmd
	done    chan struct{}
	ctl     *control
	paused  bool
	volume  int
	stderr  *tailBuffer
	stopped bool
}

// Detect picks an audio backend. pref may be "", or one of Backends.
func Detect(pref string) (string, error) {
	pref = strings.ToLower(strings.TrimSpace(pref))
	if pref != "" {
		if !isBackend(pref) {
			return "", fmt.Errorf("unknown player %q (use %s)", pref, strings.Join(backends, ", "))
		}
		if _, err := exec.LookPath(pref); err != nil {
			return "", fmt.Errorf("%s was not found in PATH", pref)
		}
		return pref, nil
	}
	for _, name := range backends {
		if _, err := exec.LookPath(name); err == nil {
			return name, nil
		}
	}
	return "", ErrNoBackend
}

func isBackend(name string) bool {
	for _, b := range backends {
		if b == name {
			return true
		}
	}
	return false
}

// New creates a player using the requested backend, or auto-detects one.
// A nil Player is never returned.
func New(pref string) (*Player, error) {
	backend, err := Detect(pref)
	p := &Player{backend: backend, pref: pref}
	if err != nil {
		return p, err
	}
	return p, nil
}

// Backend returns the selected executable name, or "" when none is available.
func (p *Player) Backend() string {
	if p == nil {
		return ""
	}
	return p.backend
}

// Start launches the stream, replacing any process already running.
// onExit is called exactly once when the process ends, including after Stop.
func (p *Player) Start(streamURL string, volume int, onExit func(error)) error {
	if p == nil || p.backend == "" {
		return ErrNoBackend
	}
	p.Stop()
	volume = min(max(volume, 0), 100)

	// mpv gets a control socket so later changes stay live.
	socket := ""
	if p.backend == "mpv" {
		socket = socketPath()
	}

	args := p.args(streamURL, volume, socket)
	cmd := exec.Command(p.backend, args...)
	cmd.Stdin = nil // never steal keys from the TUI
	stderr := &tailBuffer{limit: 4096}
	cmd.Stderr = stderr
	configureProcess(cmd)

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", p.backend, err)
	}

	ctl := newControl(socket)
	done := make(chan struct{})
	p.mu.Lock()
	p.cmd = cmd
	p.done = done
	p.ctl = ctl
	p.paused = false
	p.volume = volume
	p.stderr = stderr
	p.stopped = false
	p.mu.Unlock()

	if socket != "" {
		go ctl.connect()
	}

	go func() {
		waitErr := cmd.Wait()
		close(done)

		p.mu.Lock()
		current := p.cmd == cmd
		ctl := p.ctl
		if current {
			p.cmd = nil
			p.done = nil
			p.paused = false
			p.ctl = nil
		}
		expected := p.stopped
		p.mu.Unlock()
		if current {
			ctl.close() // remove the socket even after an unexpected exit
		}

		if onExit == nil {
			return
		}
		if waitErr == nil && !expected {
			waitErr = errors.New("the audio player exited")
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" && waitErr != nil {
			waitErr = fmt.Errorf("%s: %s", p.backend, lastLine(msg))
		}
		onExit(waitErr)
	}()

	return nil
}

func (p *Player) args(streamURL string, volume int, socket string) []string {
	switch p.backend {
	case "mpv":
		args := []string{
			"--no-video",
			"--no-terminal",
			"--really-quiet",
			"--audio-display=no",
			"--cache=yes",
			"--network-timeout=12",
			fmt.Sprintf("--volume=%d", volume),
		}
		if socket != "" {
			args = append(args, "--input-ipc-server="+socket)
		}
		return append(args, streamURL)
	case "mplayer":
		return []string{
			"-really-quiet",
			"-nolirc",
			"-vo", "null",
			"-softvol",
			"-softvol-max", "100",
			"-volume", fmt.Sprintf("%d", volume),
			streamURL,
		}
	default: // ffplay
		return []string{
			"-nodisp",
			"-autoexit",
			"-hide_banner",
			"-loglevel", "error",
			"-volume", fmt.Sprintf("%d", volume),
			"-window_title", "Mangoamp",
			streamURL,
		}
	}
}

// Stop ends the current process. It is safe to call repeatedly.
func (p *Player) Stop() {
	if p == nil {
		return
	}
	p.mu.Lock()
	cmd, done, ctl := p.cmd, p.done, p.ctl
	p.cmd = nil
	p.done = nil
	p.ctl = nil
	p.paused = false
	p.stopped = true
	p.mu.Unlock()

	ctl.close()
	if cmd == nil || cmd.Process == nil {
		return
	}

	resumeProcess(cmd)
	terminateProcess(cmd)
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(900 * time.Millisecond):
		killProcess(cmd)
		select {
		case <-done:
		case <-time.After(300 * time.Millisecond):
		}
	}
}

func (p *Player) control() *control {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ctl
}

// SetVolume changes the volume of the running stream in place. It reports
// false when the backend cannot do that, and the caller restarts instead.
func (p *Player) SetVolume(volume int) bool {
	if p == nil {
		return false
	}
	volume = min(max(volume, 0), 100)
	if !p.control().do("set_property", "volume", volume) {
		return false
	}
	p.mu.Lock()
	p.volume = volume
	p.mu.Unlock()
	return true
}

// Pause suspends the audio process. mpv is paused over IPC (the stream keeps
// buffering); other backends are stopped with a signal.
func (p *Player) Pause() bool {
	if p == nil {
		return false
	}
	if p.control().do("set_property", "pause", true) {
		p.mu.Lock()
		p.paused = true
		p.mu.Unlock()
		return true
	}
	p.mu.Lock()
	cmd := p.cmd
	p.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return false
	}
	if err := pauseProcess(cmd); err != nil {
		return false
	}
	p.mu.Lock()
	p.paused = true
	p.mu.Unlock()
	return true
}

// Resume continues a paused process.
func (p *Player) Resume() bool {
	if p == nil {
		return false
	}
	if p.control().do("set_property", "pause", false) {
		p.mu.Lock()
		p.paused = false
		p.mu.Unlock()
		return true
	}
	p.mu.Lock()
	cmd := p.cmd
	p.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return false
	}
	if err := resumeProcess(cmd); err != nil {
		return false
	}
	p.mu.Lock()
	p.paused = false
	p.mu.Unlock()
	return true
}

// Paused reports whether the process is suspended.
func (p *Player) Paused() bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.paused
}

// Running reports whether a process is alive.
func (p *Player) Running() bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cmd != nil
}

// Volume returns the volume the running process was started with.
func (p *Player) Volume() int {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.volume
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// tailBuffer keeps the last limit bytes written to it, so a player failure
// can surface a useful one-line error instead of the whole ffmpeg log.
type tailBuffer struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	limit int
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	if n >= b.limit {
		b.buf.Reset()
		b.buf.Write(p[n-b.limit:])
		return n, nil
	}
	if b.buf.Len()+n > b.limit {
		old := b.buf.Bytes()
		keep := b.limit - n
		next := append([]byte(nil), old[len(old)-keep:]...)
		b.buf.Reset()
		b.buf.Write(next)
	}
	b.buf.Write(p)
	return n, nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
