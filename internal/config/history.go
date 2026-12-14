package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// HistoryFileName is the playlist file that sits next to config.json.
const HistoryFileName = "playlist.json"

const historyVersion = 1

// HistoryEntry is one song a station announced, with the time it started.
type HistoryEntry struct {
	Title string    `json:"title"`
	At    time.Time `json:"at"`
}

// History holds the recent songs of every station, newest first. It lives in
// its own file so a long playlist never touches the small config file.
type History struct {
	Version  int                       `json:"version"`
	Stations map[string][]HistoryEntry `json:"stations"`
}

// HistoryPath returns the playlist file path, in the same directory as
// config.json.
func HistoryPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, HistoryFileName), nil
}

// NewHistory returns an empty history.
func NewHistory() *History {
	return &History{Version: historyVersion, Stations: make(map[string][]HistoryEntry)}
}

// LoadHistory reads the playlist file. A missing file is not an error: an
// empty history comes back. Every list is trimmed to max entries, and titles
// that are empty or repeated back to back are dropped.
func LoadHistory(max int) (*History, error) {
	path, err := HistoryPath()
	if err != nil {
		return NewHistory(), err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return NewHistory(), nil
	}
	if err != nil {
		return NewHistory(), err
	}

	h := NewHistory()
	if err := json.Unmarshal(data, h); err != nil {
		return NewHistory(), fmt.Errorf("%s: %w", path, err)
	}
	h.Version = historyVersion
	h.clean(max)
	return h, nil
}

// Tracks returns the songs of a station, newest first.
func (h *History) Tracks(slug string, max int) []HistoryEntry {
	return h.Stations[slug][:min(len(h.Stations[slug]), max)]
}

// Add puts a title at the top of a station's playlist and writes the file.
// It reports false when the title repeats the newest one, because ICY
// metadata repeats until the next song. The caller still gets an error when
// the file could not be written.
func (h *History) Add(slug, title string, at time.Time, max int) (bool, error) {
	title = strings.TrimSpace(title)
	if slug == "" || title == "" {
		return false, nil
	}
	if h.Stations == nil {
		h.Stations = make(map[string][]HistoryEntry)
	}
	list := h.Stations[slug]
	if len(list) > 0 && strings.EqualFold(list[0].Title, title) {
		return false, nil
	}
	list = append([]HistoryEntry{{Title: title, At: at}}, list...)
	if max > 0 && len(list) > max {
		list = list[:max]
	}
	h.Stations[slug] = list
	return true, h.Save()
}

// Save writes the playlist file atomically, creating the directory when
// needed.
func (h *History) Save() error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if h.Version == 0 {
		h.Version = historyVersion
	}
	data, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".playlist-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, filepath.Join(dir, HistoryFileName))
}

// clean trims every station list and removes the stations left with nothing.
func (h *History) clean(max int) {
	if h.Stations == nil {
		h.Stations = make(map[string][]HistoryEntry)
		return
	}
	for slug, list := range h.Stations {
		out := make([]HistoryEntry, 0, len(list))
		for _, e := range list {
			title := strings.TrimSpace(e.Title)
			if title == "" || e.At.IsZero() {
				continue
			}
			if len(out) > 0 && strings.EqualFold(out[len(out)-1].Title, title) {
				continue
			}
			out = append(out, HistoryEntry{Title: title, At: e.At})
		}
		if max > 0 && len(out) > max {
			out = out[:max]
		}
		if len(out) == 0 {
			delete(h.Stations, slug)
			continue
		}
		h.Stations[slug] = out
	}
}
