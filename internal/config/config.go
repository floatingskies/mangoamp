// Package config persists the small amount of state Mangoamp remembers:
// picked stations and songs, the last tuned station, volume, mute, and the
// colour theme.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

const (
	// DefaultVolume is the volume used on a fresh install.
	DefaultVolume = 70
	maxVolume     = 100
)

// Config is the on-disk configuration. Unknown fields are ignored so older
// binaries can read files written by newer ones.
type Config struct {
	Favorites      []string `json:"favorites,omitempty"`
	TrackFavorites []string `json:"track_favorites,omitempty"`
	LastStation    string   `json:"last_station,omitempty"`
	Volume         int      `json:"volume"`
	Muted          bool     `json:"muted,omitempty"`
	// Theme is the slug of the colour theme: a built-in preset such as
	// "mango", "nord", or "wallpaper", or a file in the themes folder.
	// Empty means the default.
	Theme string `json:"theme,omitempty"`
}

// Default returns the config used on first launch.
func Default() Config {
	return Config{Volume: DefaultVolume}
}

// Dir returns the Mangoamp config directory, honouring XDG_CONFIG_HOME.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "mangoamp"), nil
}

// Path returns the config file path.
func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// Load reads the config. A missing file is not an error: Default is returned
// and dirty is false. An existing but unreadable or malformed file returns
// Default plus the error, so the caller can warn without refusing to start.
func Load() (cfg Config, dirty bool, err error) {
	path, pathErr := Path()
	if pathErr != nil {
		return Default(), true, pathErr
	}
	data, readErr := os.ReadFile(path)
	if errors.Is(readErr, fs.ErrNotExist) {
		return Default(), true, nil
	}
	if readErr != nil {
		return Default(), true, readErr
	}

	cfg = Default()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Default(), true, fmt.Errorf("%s: %w", path, err)
	}
	cfg.normalize()
	return cfg, false, nil
}

// Save writes the config atomically, creating the directory when needed.
func Save(cfg Config) error {
	cfg.normalize()
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".config-*.json")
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
	return os.Rename(tmpName, filepath.Join(dir, "config.json"))
}

// ToggleFavorite adds or removes a station slug from the favorites.
func (c *Config) ToggleFavorite(slug string) bool {
	if slices.Contains(c.Favorites, slug) {
		c.Favorites = slices.DeleteFunc(c.Favorites, func(s string) bool { return s == slug })
		return false
	}
	c.Favorites = append(c.Favorites, slug)
	return true
}

// IsFavorite reports whether a station is picked.
func (c Config) IsFavorite(slug string) bool {
	return slices.Contains(c.Favorites, slug)
}

// ToggleTrackFavorite adds or removes a song title from the picked songs.
// The key is the normalized title, so casing and spacing do not matter.
func (c *Config) ToggleTrackFavorite(key string) bool {
	if key == "" {
		return false
	}
	if slices.Contains(c.TrackFavorites, key) {
		c.TrackFavorites = slices.DeleteFunc(c.TrackFavorites, func(s string) bool { return s == key })
		return false
	}
	c.TrackFavorites = append(c.TrackFavorites, key)
	return true
}

// IsTrackFavorite reports whether a song title is picked.
func (c Config) IsTrackFavorite(key string) bool {
	return key != "" && slices.Contains(c.TrackFavorites, key)
}

func (c *Config) normalize() {
	c.Volume = min(max(c.Volume, 0), maxVolume)
	// Keep stable ordering for friendlier diffs and dedupe accidental repeats.
	slices.Sort(c.Favorites)
	c.Favorites = slices.Compact(c.Favorites)
	slices.Sort(c.TrackFavorites)
	c.TrackFavorites = slices.Compact(c.TrackFavorites)
}
