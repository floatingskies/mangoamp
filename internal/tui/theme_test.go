package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"mangoamp/internal/config"
	"mangoamp/internal/theme"
)

// themeModel builds a model whose wallpaper look-ups are faked.
func themeModel(t *testing.T, cfg config.Config, fake func(pinned, known string) (theme.Wallpaper, error)) *Model {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	prev := loadWallpaper
	loadWallpaper = func(_ context.Context, pinned, known string) (theme.Wallpaper, error) {
		if fake == nil {
			return theme.Wallpaper{}, theme.ErrNoWallpaper
		}
		return fake(pinned, known)
	}
	t.Cleanup(func() {
		loadWallpaper = prev
		applyPalette(theme.Mango())
	})
	cfg.Volume = 70
	// Use the full catalog so the test does not depend on which terminal
	// emulators are installed on the test machine.
	m := New(Options{Version: "test", Config: cfg, Themes: theme.Builtins()})
	m.width, m.height = 100, 30
	return m
}

// TestStationColour checks that a station accent keeps its hue on a dark
// terminal and gets a deeper shade on a light one.
func TestStationColour(t *testing.T) {
	col := stationColour("#c7ccd1")
	if col.Dark != "#C7CCD1" {
		t.Errorf("dark half = %q, want #C7CCD1", col.Dark)
	}
	if col.Light == col.Dark || col.Light == "" {
		t.Errorf("light half = %q, want a deeper shade", col.Light)
	}
	if bad := stationColour("mango"); bad.Dark != colMango.Dark {
		t.Errorf("bad accent = %q, want the theme accent %q", bad.Dark, colMango.Dark)
	}
}

func TestThemeCycleRemembers(t *testing.T) {
	m := themeModel(t, config.Config{}, nil)
	if m.themeSlug() != theme.DefaultSlug {
		t.Fatalf("starting theme = %q", m.themeSlug())
	}
	if colMango.Dark != theme.Mango().Accent.Dark {
		t.Fatal("Mango palette not painted")
	}

	// Mango → Wallpaper → Terminal.
	m.Update(keyRunes("t"))
	m.Update(keyRunes("t"))
	if m.themeSlug() != theme.TerminalSlug {
		t.Fatalf("after t t theme = %q", m.themeSlug())
	}
	if colMango.Dark != "3" {
		t.Errorf("terminal accent = %q, want ANSI 3", colMango.Dark)
	}
	saved, _, err := config.Load()
	if err != nil || saved.Theme != theme.TerminalSlug {
		t.Errorf("saved theme = %q (%v)", saved.Theme, err)
	}

	m.Update(keyRunes("T"))
	m.Update(keyRunes("T"))
	if m.themeSlug() != theme.DefaultSlug {
		t.Errorf("after T T theme = %q", m.themeSlug())
	}
	if saved, _, _ := config.Load(); saved.Theme != "" {
		t.Errorf("default theme should not be written, got %q", saved.Theme)
	}
}

func TestThemeFromConfigAndOption(t *testing.T) {
	m := themeModel(t, config.Config{Theme: "nord"}, nil)
	if m.themeSlug() != "nord" {
		t.Errorf("config theme = %q, want nord", m.themeSlug())
	}
	m2 := New(Options{Version: "test", Config: config.Config{Theme: "nord"}, Theme: "Gruvbox"})
	if m2.themeSlug() != "gruvbox" {
		t.Errorf("option should win over config, got %q", m2.themeSlug())
	}
	m3 := New(Options{Version: "test", Config: config.Config{Theme: "missing"}})
	if m3.themeSlug() != theme.DefaultSlug || !m3.noticeErr {
		t.Error("an unknown theme should fall back to Mango with a notice")
	}
}

func wallPalette(accent string) theme.Palette {
	p := theme.Mango()
	p.Accent = theme.Same(accent)
	return p
}

func TestWallpaperThemeAppliesAndWatches(t *testing.T) {
	calls := 0
	m := themeModel(t, config.Config{Theme: theme.WallpaperSlug}, func(_, known string) (theme.Wallpaper, error) {
		calls++
		w := theme.Wallpaper{Path: "/pics/sunset.jpg", Key: "k1", Palette: wallPalette("#123456")}
		if known == w.Key {
			return w, theme.ErrUnchanged
		}
		return w, nil
	})
	cmd := m.wallpaperCmd()
	if cmd == nil {
		t.Fatal("a wallpaper theme should look up the wallpaper")
	}
	_, next := m.Update(cmd())
	if colMango.Dark != "#123456" {
		t.Errorf("accent = %q, want the wallpaper's", colMango.Dark)
	}
	if !strings.Contains(m.notice, "sunset.jpg") {
		t.Errorf("notice = %q", m.notice)
	}
	if next == nil {
		t.Fatal("the next check should be scheduled")
	}

	// A periodic check with the same picture changes nothing.
	m.notice = ""
	m.Update(m.wallpaperCmd()())
	if m.notice != "" || calls != 2 {
		t.Errorf("unchanged wallpaper: notice %q, calls %d", m.notice, calls)
	}

	// A result for an older theme selection is ignored.
	m.Update(keyRunes("t")) // leave the wallpaper theme
	m.Update(wallpaperMsg{gen: m.wallGen - 1, w: theme.Wallpaper{Key: "x", Palette: wallPalette("#FFFFFF")}})
	if colMango.Dark == "#FFFFFF" {
		t.Error("a stale wallpaper result was applied")
	}
}

func TestWallpaperErrorShownOnce(t *testing.T) {
	m := themeModel(t, config.Config{Theme: theme.WallpaperSlug}, func(string, string) (theme.Wallpaper, error) {
		return theme.Wallpaper{}, errors.New("boom")
	})
	m.Update(m.wallpaperCmd()())
	if !m.noticeErr || !strings.Contains(m.notice, "boom") {
		t.Fatalf("notice = %q", m.notice)
	}
	m.notice = ""
	m.Update(m.wallpaperCmd()())
	if m.notice != "" {
		t.Errorf("the same error was shown again: %q", m.notice)
	}
	if colMango.Dark != theme.Mango().Accent.Dark {
		t.Error("without a picture the wallpaper theme should paint Mango")
	}
}

func TestTerminalThemeApplies(t *testing.T) {
	prev := loadTerminalPalette
	loadTerminalPalette = func(_ context.Context, source string) (theme.TerminalScheme, error) {
		if source != "konsole" {
			t.Errorf("source = %q, want konsole", source)
		}
		pal := theme.Mango()
		pal.Accent = theme.Same("#123456")
		return theme.TerminalScheme{Name: "Nord", Source: "konsole", Palette: pal}, nil
	}
	t.Cleanup(func() { loadTerminalPalette = prev })

	m := themeModel(t, config.Config{Theme: theme.KonsoleSlug}, nil)
	cmd := m.terminalCmd()
	if cmd == nil {
		t.Fatal("a terminal theme should read the terminal palette")
	}
	_, next := m.Update(cmd())
	if colMango.Dark != "#123456" {
		t.Errorf("accent = %q, want the terminal palette's", colMango.Dark)
	}
	if m.termSource != "konsole" || m.termName != "Nord" {
		t.Errorf("terminal palette = %q / %q", m.termSource, m.termName)
	}
	if next == nil {
		t.Fatal("the next terminal palette check should be scheduled")
	}
}

func TestEveryThemeRenders(t *testing.T) {
	m := themeModel(t, config.Config{}, nil)
	for range m.themes {
		m.Update(keyRunes("t"))
		if out := m.View(); !strings.Contains(out, "CHANNELS") {
			t.Fatalf("theme %s: view lost its windows", m.themeSlug())
		}
	}
}
