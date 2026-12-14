package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHistorySaveAndLoad(t *testing.T) {
	isolate(t)
	h, err := LoadHistory(80)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	if len(h.Stations) != 0 {
		t.Fatalf("a fresh history should be empty, got %d stations", len(h.Stations))
	}

	now := time.Now().Truncate(time.Second)
	added, err := h.Add("lofi", " Philanthrope — Bloom ", now, 80)
	if err != nil || !added {
		t.Fatalf("Add = %v, %v", added, err)
	}
	if added, _ := h.Add("lofi", "philanthrope — bloom", now.Add(time.Minute), 80); added {
		t.Error("a repeated title should not be added")
	}
	if _, err := h.Add("ncs-dnb", "Juno - Ripe", now, 80); err != nil {
		t.Fatalf("Add: %v", err)
	}

	path, err := HistoryPath()
	if err != nil {
		t.Fatalf("HistoryPath: %v", err)
	}
	if filepath.Dir(path) != mustDir(t) {
		t.Errorf("playlist file %s is not next to config.json", path)
	}

	got, err := LoadHistory(80)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	tracks := got.Tracks("lofi", 80)
	if len(tracks) != 1 || tracks[0].Title != "Philanthrope — Bloom" {
		t.Fatalf("lofi playlist = %+v", tracks)
	}
	if !tracks[0].At.Equal(now) {
		t.Errorf("At = %v, want %v", tracks[0].At, now)
	}
	if len(got.Tracks("ncs-dnb", 80)) != 1 {
		t.Error("the second station did not survive the restart")
	}
}

func TestHistoryLimitPerStation(t *testing.T) {
	isolate(t)
	h := NewHistory()
	for i := 0; i < 10; i++ {
		title := "song " + string(rune('a'+i))
		if _, err := h.Add("lofi", title, time.Now(), 4); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}
	if got := len(h.Tracks("lofi", 4)); got != 4 {
		t.Fatalf("kept %d songs, want 4", got)
	}
	if h.Tracks("lofi", 1)[0].Title != "song j" {
		t.Errorf("newest song = %q", h.Tracks("lofi", 1)[0].Title)
	}

	got, err := LoadHistory(2)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	if n := len(got.Tracks("lofi", 2)); n != 2 {
		t.Errorf("after a restart with a smaller limit, kept %d songs", n)
	}
}

func TestHistoryBadFile(t *testing.T) {
	isolate(t)
	path, err := HistoryPath()
	if err != nil {
		t.Fatalf("HistoryPath: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadHistory(80); err == nil {
		t.Error("a broken playlist file should return an error")
	}
}

func mustDir(t *testing.T) string {
	t.Helper()
	dir, err := Dir()
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	return dir
}
