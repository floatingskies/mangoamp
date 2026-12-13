package player

import (
	"strings"
	"testing"
)

func TestDetectRejectsUnknown(t *testing.T) {
	if _, err := Detect("vlc"); err == nil {
		t.Fatal("expected an error for an unsupported backend")
	}
	if _, err := Detect("mpv"); err == nil {
		// mpv may be installed on a developer machine; either outcome is valid,
		// but if LookPath fails the message must mention mpv.
		if err != nil && !strings.Contains(err.Error(), "mpv") {
			t.Errorf("error should name mpv: %v", err)
		}
	}
}

func TestArgs(t *testing.T) {
	p := &Player{backend: "mpv"}
	args := strings.Join(p.args("https://example.test/stream", 42, "/tmp/mangoamp.sock"), " ")
	for _, want := range []string{
		"--no-video", "--volume=42", "--input-ipc-server=/tmp/mangoamp.sock",
		"https://example.test/stream",
	} {
		if !strings.Contains(args, want) {
			t.Errorf("mpv args missing %q: %s", want, args)
		}
	}

	args = strings.Join(p.args("https://example.test/stream", 42, ""), " ")
	if strings.Contains(args, "input-ipc-server") {
		t.Errorf("mpv args should only use IPC when a socket is given: %s", args)
	}

	p = &Player{backend: "ffplay"}
	args = strings.Join(p.args("https://example.test/stream", 7, ""), " ")
	for _, want := range []string{"-nodisp", "-volume 7", "https://example.test/stream"} {
		if !strings.Contains(args, want) {
			t.Errorf("ffplay args missing %q: %s", want, args)
		}
	}

	p = &Player{backend: "mplayer"}
	args = strings.Join(p.args("https://example.test/stream", 33, ""), " ")
	for _, want := range []string{"-vo null", "-volume 33", "https://example.test/stream"} {
		if !strings.Contains(args, want) {
			t.Errorf("mplayer args missing %q: %s", want, args)
		}
	}
}

func TestBackendsIncludeFallbacks(t *testing.T) {
	got := strings.Join(Backends(), " ")
	for _, want := range []string{"mpv", "ffplay", "mplayer"} {
		if !strings.Contains(got, want) {
			t.Errorf("Backends missing %q: %s", want, got)
		}
	}
	// The returned slice is a copy.
	b := Backends()
	b[0] = "mutated"
	if Backends()[0] == "mutated" {
		t.Error("Backends must return a copy")
	}
}

func TestSetVolumeNeedsLiveSocket(t *testing.T) {
	p := &Player{backend: "mpv", volume: 70}
	if p.SetVolume(20) {
		t.Error("SetVolume should fail without a running mpv socket")
	}
	if p.Volume() != 70 {
		t.Errorf("volume changed without a live socket: %d", p.Volume())
	}
}

func TestTailBuffer(t *testing.T) {
	b := &tailBuffer{limit: 8}
	_, _ = b.Write([]byte("012345"))
	_, _ = b.Write([]byte("6789"))
	if got := b.String(); got != "23456789" {
		t.Errorf("tail = %q, want 23456789", got)
	}
	_, _ = b.Write([]byte("abcdefghijklmnop"))
	if got := b.String(); got != "ijklmnop" {
		t.Errorf("tail after large write = %q, want ijklmnop", got)
	}
}

func TestNilPlayerIsSafe(t *testing.T) {
	var p *Player
	p.Stop()
	if p.Running() || p.Paused() || p.Backend() != "" || p.Volume() != 0 {
		t.Error("nil player should report an empty, stopped state")
	}
	if err := p.Start("https://example.test", 5, nil); err != ErrNoBackend {
		t.Errorf("Start err = %v, want ErrNoBackend", err)
	}
}
