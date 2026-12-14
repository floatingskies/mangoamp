package theme

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// extractVersion is bumped whenever FromSwatches changes, so palettes from
// an older binary are not reused.
const extractVersion = 1

// cacheFile remembers the palette of the last wallpaper. Reading a 4K JPEG
// takes a moment; a cached palette makes the next launch instant.
const cacheFile = "wallpaper.json"

type cacheEntry struct {
	Version int     `json:"version"`
	Key     string  `json:"key"`
	Path    string  `json:"path"`
	Source  string  `json:"source"`
	Palette Palette `json:"palette"`
}

func cachePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "mangoamp", cacheFile), nil
}

func loadCache() (cacheEntry, bool) {
	path, err := cachePath()
	if err != nil {
		return cacheEntry{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cacheEntry{}, false
	}
	var e cacheEntry
	if json.Unmarshal(data, &e) != nil || e.Version != extractVersion || len(e.Palette.Viz) == 0 {
		return cacheEntry{}, false
	}
	return e, true
}

func readCache(key string) (Palette, bool) {
	e, ok := loadCache()
	if !ok || e.Key != key {
		return Palette{}, false
	}
	return e.Palette, true
}

func writeCache(w Wallpaper) {
	path, err := cachePath()
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	data, err := json.MarshalIndent(cacheEntry{
		Version: extractVersion,
		Key:     w.Key,
		Path:    w.Path,
		Source:  w.Source,
		Palette: w.Palette,
	}, "", "  ")
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".wallpaper-*.json")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return
	}
	if tmp.Close() != nil {
		return
	}
	_ = os.Rename(tmp.Name(), path)
}

// LastWallpaper returns the palette of the wallpaper seen last time, without
// looking at the desktop. Mangoamp paints with it at once and checks the
// real wallpaper in the background. With a pinned image, only a palette of
// that image is returned.
func LastWallpaper(pinned string) (Wallpaper, bool) {
	e, ok := loadCache()
	if !ok {
		return Wallpaper{}, false
	}
	if pinned != "" && resolveImage(SystemDetector().expand(pinned)) != e.Path {
		return Wallpaper{}, false
	}
	return Wallpaper{Path: e.Path, Source: e.Source, Key: e.Key, Palette: e.Palette, Cached: true}, true
}
