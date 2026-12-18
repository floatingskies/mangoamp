package tui

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"mangoamp/internal/theme"
)

const (
	// wallpaperPoll is how often a wallpaper theme looks for a new picture.
	// A check only stats the file and asks the desktop for its path; the
	// picture is read again only when it changed.
	wallpaperPoll = 30 * time.Second
	// wallpaperTimeout bounds one look-up, decode included.
	wallpaperTimeout = 20 * time.Second
	// terminalPoll is how often a terminal theme checks whether the
	// terminal or GTK palette changed.
	terminalPoll = 30 * time.Second
	// terminalTimeout bounds one terminal/GTK palette read.
	terminalTimeout = 8 * time.Second
)

type (
	// wallpaperMsg carries the result of a wallpaper look-up.
	wallpaperMsg struct {
		gen int
		w   theme.Wallpaper
		err error
	}
	// wallpaperTickMsg asks for the next wallpaper check.
	wallpaperTickMsg struct{ gen int }
)

// loadWallpaper finds and reads the wallpaper away from the UI goroutine.
var loadWallpaper = func(ctx context.Context, pinned, known string) (theme.Wallpaper, error) {
	return theme.LoadWallpaper(ctx, theme.SystemDetector(), pinned, known)
}

// loadTerminalPalette reads the terminal or GTK palette away from the UI
// goroutine.
var loadTerminalPalette = func(ctx context.Context, source string) (theme.TerminalScheme, error) {
	return theme.LoadTerminalScheme(ctx, theme.SystemTerminalDetector(), source)
}

// setupTheme picks the starting theme and paints with it. A wallpaper theme
// starts with the palette cached by the last run, if any, and is refreshed
// once the program runs. A terminal theme starts with the ANSI fallback and
// reads the terminal palette in the background.
func (m *Model) setupTheme(catalog theme.Catalog, requested string) {
	if len(catalog) == 0 {
		catalog = theme.BuiltinsFor(theme.SystemTerminalDetector())
	}
	m.themes = catalog
	m.themeIdx = catalog.Index(theme.DefaultSlug)
	name := requested
	if name == "" {
		name = m.cfg.Theme
	}
	if name != "" {
		if i := catalog.Index(name); i >= 0 {
			m.themeIdx = i
		} else {
			m.setError("unknown theme " + name + " · using Mango")
		}
	}
	if m.themeIdx < 0 {
		m.themeIdx = 0
	}
	if m.themeWallpaper() {
		if w, ok := theme.LastWallpaper(m.themes.WallpaperFor(m.themeSlug())); ok {
			m.wallPal = &w.Palette
			m.wallPath = w.Path
		}
	}
	m.paintTheme()
}

func (m *Model) themeSlug() string {
	if m.themeIdx < 0 || m.themeIdx >= len(m.themes) {
		return theme.DefaultSlug
	}
	return m.themes[m.themeIdx].Slug
}

func (m *Model) themeName() string {
	if m.themeIdx < 0 || m.themeIdx >= len(m.themes) {
		return "Mango"
	}
	return m.themes[m.themeIdx].Name
}

func (m *Model) themeWallpaper() bool { return m.themes.IsWallpaper(m.themeSlug()) }

func (m *Model) themeTerminal() bool { return m.themes.IsTerminal(m.themeSlug()) }

// paintTheme resolves the current theme and rebuilds every style.
func (m *Model) paintTheme() {
	pal, err := m.themes.ResolveSources(m.themeSlug(), theme.Sources{
		Wallpaper: m.wallPal,
		Terminal:  m.termPal,
	})
	if err != nil {
		m.setError("theme: " + err.Error())
	}
	applyPalette(pal)
}

// cycleTheme moves to the next (or previous) theme and remembers it.
func (m *Model) cycleTheme(dir int) tea.Cmd {
	if len(m.themes) == 0 {
		return nil
	}
	m.themeIdx = (m.themeIdx + dir + len(m.themes)) % len(m.themes)
	m.wallGen++ // drop look-ups started for the previous theme
	m.wallKey = ""
	m.wallPal = nil
	m.wallPath = ""
	m.wallAnnounce = false
	m.termGen++
	m.termPal = nil
	m.termSource = ""
	m.termName = ""
	m.termErr = ""
	m.termAnnounce = false

	slug := m.themeSlug()
	if slug == theme.DefaultSlug {
		slug = "" // keep the config file clean for the default
	}
	if m.cfg.Theme != slug {
		m.cfg.Theme = slug
		m.cfgDirty = true
		m.persist()
	}

	if m.themeWallpaper() {
		// Paint at once with what we remember, then read the picture.
		if w, ok := theme.LastWallpaper(m.themes.WallpaperFor(m.themeSlug())); ok {
			m.wallPal = &w.Palette
			m.wallPath = w.Path
		}
		m.paintTheme()
		m.wallAnnounce = true
		m.setNotice("theme · "+m.themeName()+" · reading wallpaper…", false)
		return m.wallpaperCmd()
	}
	if m.themeTerminal() {
		// Paint with the ANSI fallback, then read the terminal palette.
		m.paintTheme()
		m.termAnnounce = true
		m.setNotice("theme · "+m.themeName()+" · reading terminal palette…", false)
		return m.terminalCmd()
	}
	m.paintTheme()
	m.setNotice("theme · "+m.themeName(), false)
	return nil
}

// wallpaperCmd looks up the wallpaper for the current theme.
func (m *Model) wallpaperCmd() tea.Cmd {
	if !m.themeWallpaper() {
		return nil
	}
	gen, pinned, known := m.wallGen, m.themes.WallpaperFor(m.themeSlug()), m.wallKey
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), wallpaperTimeout)
		defer cancel()
		w, err := loadWallpaper(ctx, pinned, known)
		return wallpaperMsg{gen: gen, w: w, err: err}
	}
}

func wallpaperTick(gen int) tea.Cmd {
	return tea.Tick(wallpaperPoll, func(time.Time) tea.Msg { return wallpaperTickMsg{gen: gen} })
}

// terminalCmd reads the terminal or GTK palette for the current theme.
func (m *Model) terminalCmd() tea.Cmd {
	if !m.themeTerminal() {
		return nil
	}
	gen, source := m.termGen, m.themes.TerminalSource(m.themeSlug())
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), terminalTimeout)
		defer cancel()
		scheme, err := loadTerminalPalette(ctx, source)
		return terminalMsg{gen: gen, scheme: scheme, err: err}
	}
}

func terminalTick(gen int) tea.Cmd {
	return tea.Tick(terminalPoll, func(time.Time) tea.Msg { return terminalTickMsg{gen: gen} })
}

// handleWallpaper applies a new wallpaper palette and schedules the next
// check. Errors are shown once per theme, not on every poll.
func (m *Model) handleWallpaper(msg wallpaperMsg) tea.Cmd {
	if msg.gen != m.wallGen || !m.themeWallpaper() {
		return nil
	}
	switch {
	case errors.Is(msg.err, theme.ErrUnchanged):
	case msg.err != nil:
		if text := msg.err.Error(); text != m.wallErr {
			m.wallErr = text
			fallback := "Mango colours"
			if m.wallPal != nil {
				fallback = "last colours"
			}
			m.setError("wallpaper: " + shortErr(msg.err) + " · using " + fallback)
		}
	default:
		first := m.wallKey == ""
		changed := msg.w.Path != m.wallPath
		m.wallErr = ""
		m.wallKey = msg.w.Key
		m.wallPath = msg.w.Path
		pal := msg.w.Palette
		m.wallPal = &pal
		m.paintTheme()
		// Only speak up when it is news: the theme was just picked, the
		// picture changed, or the palette from last time was stale.
		switch {
		case !first:
			m.setNotice("new wallpaper · "+filepath.Base(msg.w.Path), false)
		case changed || m.wallAnnounce:
			m.setNotice("theme · "+m.themeName()+" · "+filepath.Base(msg.w.Path), false)
		}
		m.wallAnnounce = false
	}
	return wallpaperTick(m.wallGen)
}

func (m *Model) handleWallpaperTick(msg wallpaperTickMsg) tea.Cmd {
	if msg.gen != m.wallGen {
		return nil
	}
	return m.wallpaperCmd()
}

// handleTerminal applies a terminal or GTK palette. When no palette can be
// read, the theme keeps the terminal's own ANSI colours and says so once.
func (m *Model) handleTerminal(msg terminalMsg) tea.Cmd {
	if msg.gen != m.termGen || !m.themeTerminal() {
		return nil
	}
	if msg.err != nil {
		if text := msg.err.Error(); text != m.termErr {
			m.termErr = text
			m.setError("terminal palette: " + shortErr(msg.err) + " · using ANSI colours")
		}
		return terminalTick(m.termGen)
	}
	m.termErr = ""
	pal := msg.scheme.Palette
	m.termPal = &pal
	m.termSource = msg.scheme.Source
	m.termName = msg.scheme.Name
	m.paintTheme()
	if m.termAnnounce {
		label := msg.scheme.Source
		if msg.scheme.Name != "" {
			label += " · " + msg.scheme.Name
		}
		m.setNotice("theme · "+m.themeName()+" · "+label, false)
		m.termAnnounce = false
	}
	return terminalTick(m.termGen)
}

func (m *Model) handleTerminalTick(msg terminalTickMsg) tea.Cmd {
	if msg.gen != m.termGen {
		return nil
	}
	return m.terminalCmd()
}

// themeDetail names the picture or terminal palette behind a dynamic theme,
// for the help box.
func (m *Model) themeDetail() string {
	if m.themeWallpaper() {
		if m.wallPath == "" {
			return styleFaint.Render(" · no picture yet")
		}
		return styleFaint.Render(" · " + filepath.Base(m.wallPath))
	}
	if m.themeTerminal() {
		if m.termSource == "" {
			return styleFaint.Render(" · reading terminal palette")
		}
		label := m.termSource
		if m.termName != "" {
			label += " · " + m.termName
		}
		return styleFaint.Render(" · " + label)
	}
	return ""
}
