package config

import (
	"os"
	"path/filepath"
	"testing"
)

func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

func TestLoadMissingUsesDefaults(t *testing.T) {
	isolate(t)
	cfg, dirty, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !dirty {
		t.Error("a missing file should ask the caller to write defaults")
	}
	if cfg.Volume != DefaultVolume {
		t.Errorf("Volume = %d, want %d", cfg.Volume, DefaultVolume)
	}
}

func TestSaveAndLoad(t *testing.T) {
	isolate(t)
	cfg := Config{
		Favorites:   []string{"ncs-dnb", "lofi", "lofi"},
		LastStation: "lofi",
		Volume:      42,
		Muted:       true,
	}
	if err := Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config file missing: %v", err)
	}

	got, dirty, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if dirty {
		t.Error("an existing config should not be dirty")
	}
	if got.LastStation != "lofi" || got.Volume != 42 || !got.Muted {
		t.Errorf("round trip lost data: %+v", got)
	}
	if len(got.Favorites) != 2 || got.Favorites[0] != "lofi" || got.Favorites[1] != "ncs-dnb" {
		t.Errorf("favorites not sorted and compacted: %v", got.Favorites)
	}
}

func TestVolumeIsClamped(t *testing.T) {
	isolate(t)
	for _, tc := range []struct{ in, want int }{{-20, 0}, {0, 0}, {55, 55}, {200, 100}} {
		cfg := Config{Volume: tc.in}
		if err := Save(cfg); err != nil {
			t.Fatal(err)
		}
		got, _, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if got.Volume != tc.want {
			t.Errorf("volume %d saved as %d, want %d", tc.in, got.Volume, tc.want)
		}
	}
}

func TestFavorites(t *testing.T) {
	cfg := Default()
	if cfg.IsFavorite("lofi") {
		t.Fatal("fresh config should have no favorites")
	}
	if !cfg.ToggleFavorite("lofi") {
		t.Fatal("first toggle should pick the station")
	}
	if !cfg.IsFavorite("lofi") {
		t.Fatal("station should be picked")
	}
	if cfg.ToggleFavorite("lofi") {
		t.Fatal("second toggle should unpick the station")
	}
	if cfg.IsFavorite("lofi") {
		t.Fatal("station should be unpicked")
	}
}

func TestMalformedConfigFallsBack(t *testing.T) {
	isolate(t)
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, dirty, err := Load()
	if err == nil {
		t.Fatal("expected a parse error")
	}
	if !dirty {
		t.Error("malformed config should be treated as dirty")
	}
	if cfg.Volume != DefaultVolume {
		t.Errorf("fallback volume = %d, want %d", cfg.Volume, DefaultVolume)
	}
}
