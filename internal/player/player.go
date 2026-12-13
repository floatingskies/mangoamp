// Package player owns the external audio process used to decode and play a
// radio stream. mpv is preferred; ffplay is a fine fallback.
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

// ErrNoBackend is returned when neither mpv nor ffplay is installed.
var ErrNoBackend = errors.New("no audio player found; install mpv or ffplay")

// Player controls a single external audio process at a time.
type Player struct {
	backend string
	pref    string

	mu      sync.Mutex
	cmd     *exec.Cmd
	done    chan struct{}
	paused  bool
	volume  int
	stderr  *tailBuffer
	stopped bool
}

// Detect picks an audio backend. pref may be "", "mpv", or "ffplay".
func Detect(pref string) (string, error) {
	pref = strings.ToLower(strings.TrimSpace(pref))
	if pref != "" {
		if pref != "mpv" && pref != "ffplay" {
			return "", fmt.Errorf("unknown player %q (use mpv or ffplay)", pref)
		}
		if _, err := exec.LookPath(pref); err != nil {
			return "", fmt.Errorf("%s was not found in PATH", pref)
		}
		return pref, nil
	}
	for _, name := range []string{"mpv", "ffplay"} {
		if _, err := exec.LookPath(name); err == nil {
			return name, nil
		}
	}
	return "", ErrNoBackend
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

	args := p.args(streamURL, volume)
	cmd := exec.Command(p.backend, args...)
	cmd.Stdin = nil // never steal keys from the TUI
	stderr := &tailBuffer{limit: 4096}
	cmd.Stderr = stderr
	configureProcess(cmd)

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", p.backend, err)
	}

	done := make(chan struct{})
	p.mu.Lock()
	p.cmd = cmd
	p.done = done
	p.paused = false
	p.volume = volume
	p.stderr = stderr
	p.stopped = false
	p.mu.Unlock()

	go func() {
		waitErr := cmd.Wait()
		close(done)

		p.mu.Lock()
		current := p.cmd == cmd
		if current {
			p.cmd = nil
			p.done = nil
			p.paused = false
		}
		expected := p.stopped
		p.mu.Unlock()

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

func (p *Player) args(streamURL string, volume int) []string {
	switch p.backend {
	case "mpv":
		return []string{
			"--no-video",
			"--no-terminal",
			"--really-quiet",
			"--audio-display=no",
			"--cache=yes",
			"--network-timeout=12",
			fmt.Sprintf("--volume=%d", volume),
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
	cmd, done := p.cmd, p.done
	p.cmd = nil
	p.done = nil
	p.paused = false
	p.stopped = true
	p.mu.Unlock()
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

// Pause suspends the audio process. Streams keep buffering at the server;
// resuming picks the live stream back up.
func (p *Player) Pause() bool {
	if p == nil {
		return false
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
