package icy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseTitle(t *testing.T) {
	cases := []struct{ in, want string }{
		{"StreamTitle='Mango Man - Ripe';", "Mango Man - Ripe"},
		{"StreamTitle='Don't Stop';", "Don't Stop"},
		{"StreamTitle=Artist - Song;", "Artist - Song"},
		{"StreamTitle='  spaced   out  ';", "spaced out"},
		{"no title here", ""},
		{"StreamTitle='';", ""},
	}
	for _, tc := range cases {
		if got := parseTitle([]byte(tc.in)); got != tc.want {
			t.Errorf("parseTitle(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCleanRecoversLatin1(t *testing.T) {
	// 0xE9 is é in Latin-1 but invalid UTF-8 on its own.
	got := clean("Caf\xe9")
	if got != "Café" {
		t.Errorf("clean = %q, want Café", got)
	}
}

func TestCleanStripsTerminalEscapes(t *testing.T) {
	got := clean("\x1b[31mevil\x1b[0m \u202egnp")
	if strings.ContainsAny(got, "\x1b\u202e") {
		t.Errorf("clean left control characters: %q", got)
	}
	if !strings.Contains(got, "evil") || !strings.Contains(got, "gnp") {
		t.Errorf("clean dropped text: %q", got)
	}
}

func TestWatchOnceReadsHeadersAndTitle(t *testing.T) {
	meta := []byte("StreamTitle='Mango Man - Ripe';")
	for len(meta)%16 != 0 {
		meta = append(meta, 0)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Icy-MetaData"); got != "1" {
			t.Errorf("Icy-MetaData = %q, want 1", got)
		}
		w.Header().Set("Icy-Metaint", "8")
		w.Header().Set("Icy-Name", "Lofi")
		w.Header().Set("Icy-Genre", "Chill")
		w.Header().Set("Icy-Br", "128")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		_, _ = w.Write([]byte("12345678"))
		_, _ = w.Write([]byte{byte(len(meta) / 16)})
		_, _ = w.Write(meta)
		if flusher != nil {
			flusher.Flush()
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	updates := make(chan Update, 4)
	errCh := make(chan error, 1)
	go func() {
		_, err := watchOnce(ctx, srv.URL, func(u Update) { updates <- u })
		errCh <- err
	}()

	var initial, titled Update
	for i := 0; i < 2; i++ {
		select {
		case u := <-updates:
			if i == 0 {
				initial = u
			} else {
				titled = u
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for metadata updates")
		}
	}
	if initial.Channel != "Lofi" || initial.Genre != "Chill" || initial.Bitrate != 128 {
		t.Errorf("headers = %+v", initial)
	}
	if titled.Title != "Mango Man - Ripe" {
		t.Errorf("title = %q, want Mango Man - Ripe", titled.Title)
	}

	cancel()
	select {
	case <-errCh:
	case <-time.After(time.Second):
		t.Fatal("watchOnce did not return after cancellation")
	}
}

func TestWatchOnceNoMetadata(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Icy-Name", "Quiet")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("audio without metadata"))
	}))
	defer srv.Close()

	var initial Update
	_, err := watchOnce(context.Background(), srv.URL, func(u Update) { initial = u })
	if err != ErrNoMetadata {
		t.Fatalf("err = %v, want ErrNoMetadata", err)
	}
	if initial.Channel != "Quiet" {
		t.Errorf("initial update = %+v", initial)
	}
}

func TestWatchStopsWhenContextCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Icy-Metaint", "8")
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Watch(ctx, srv.URL, func(Update) {})
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil && !strings.Contains(err.Error(), "canceled") && err != context.Canceled {
			t.Errorf("Watch returned %v after cancellation", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Watch did not stop after cancellation")
	}
}
