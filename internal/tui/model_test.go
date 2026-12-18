package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"mangoamp/internal/config"
)

func testModel(t *testing.T) *Model {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := New(Options{
		Version: "test",
		Config: config.Config{
			Volume:    70,
			Favorites: []string{"ncs-dnb"},
		},
	})
	m.width = 100
	m.height = 30
	return m
}

func keyRunes(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestNavigationAndSelection(t *testing.T) {
	m := testModel(t)
	if got := m.selected(); got != 0 {
		t.Fatalf("initial selection = %d, want 0", got)
	}
	// K goes forward and J goes back, because J comes before K.
	m.Update(keyRunes("k"))
	m.Update(keyRunes("k"))
	if got := m.selected(); got != 2 {
		t.Errorf("after k k selection = %d, want 2", got)
	}
	m.Update(keyRunes("j"))
	if got := m.selected(); got != 1 {
		t.Errorf("after j selection = %d, want 1", got)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyUp})
	if got := m.selected(); got != 0 {
		t.Errorf("after up selection = %d, want 0", got)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	if got := m.selected(); got != 1 {
		t.Errorf("after down selection = %d, want 1", got)
	}
	m.Update(keyRunes("G"))
	if last := len(m.all) - 1; m.selected() != last {
		t.Errorf("after G selection = %d, want %d", m.selected(), last)
	}
	m.Update(keyRunes("g"))
	if got := m.selected(); got != 0 {
		t.Errorf("after g selection = %d, want 0", got)
	}
}

func TestFiltering(t *testing.T) {
	m := testModel(t)
	m.Update(keyRunes("/"))
	if !m.filtering {
		t.Fatal("/ should enter filter mode")
	}
	for _, r := range "ncs" {
		m.Update(keyRunes(string(r)))
	}
	if m.filter != "ncs" {
		t.Errorf("filter = %q, want ncs", m.filter)
	}
	if len(m.visible) != 8 {
		t.Errorf("filter matched %d stations, want 8", len(m.visible))
	}
	if st, ok := m.selectedStation(); !ok || !strings.HasPrefix(st.Slug, "ncs") {
		t.Errorf("selected station %+v should be an NCS channel", st)
	}

	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.filtering {
		t.Error("enter should leave filter input while keeping the filter")
	}
	if len(m.visible) != 8 {
		t.Error("enter should keep the filter applied")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.filter != "" || len(m.visible) != len(m.all) {
		t.Error("esc should clear the filter")
	}

	// Backspace and ctrl+u.
	m.Update(keyRunes("/"))
	for _, r := range "chi" {
		m.Update(keyRunes(string(r)))
	}
	m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	if m.filter != "ch" {
		t.Errorf("after backspace filter = %q, want ch", m.filter)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	if m.filter != "" {
		t.Errorf("after ctrl+u filter = %q, want empty", m.filter)
	}
}

// TestFindSomaFM finds one of the newer channels by its style, in a line-up
// that is much longer than the station window.
func TestFindSomaFM(t *testing.T) {
	m := testModel(t)
	m.Update(keyRunes("/"))
	for _, r := range "folk" {
		m.Update(keyRunes(string(r)))
	}
	st, ok := m.selectedStation()
	if !ok || st.Slug != "folk-forward" {
		t.Fatalf("find folk selected %+v, %v", st, ok)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if view := ansi.Strip(m.View()); !strings.Contains(view, "Folk Forward") {
		t.Errorf("the view should show the station in the line-up:\n%s", view)
	}
}

func TestFilterWithNoMatches(t *testing.T) {
	m := testModel(t)
	m.Update(keyRunes("/"))
	for _, r := range "zzzz" {
		m.Update(keyRunes(string(r)))
	}
	if len(m.visible) != 0 {
		t.Fatalf("expected no matches, got %d", len(m.visible))
	}
	if m.selected() != -1 {
		t.Errorf("selected = %d, want -1", m.selected())
	}
	view := m.View()
	if !strings.Contains(ansi.Strip(view), "no fruit") {
		t.Errorf("view should explain the empty filter:\n%s", ansi.Strip(view))
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if len(m.visible) != len(m.all) {
		t.Error("esc should restore all stations")
	}
}

func TestFavoritePersists(t *testing.T) {
	m := testModel(t)
	m.Update(keyRunes("f"))
	if !m.cfg.IsFavorite("lofi") {
		t.Fatal("f should pick the selected station")
	}
	cfg, _, err := config.Load()
	if err != nil {
		t.Fatalf("load saved config: %v", err)
	}
	if !cfg.IsFavorite("lofi") {
		t.Error("favorite was not written to disk")
	}
	m.Update(keyRunes("f"))
	if m.cfg.IsFavorite("lofi") {
		t.Error("second f should unpick the station")
	}
}

func TestVolumeAndMute(t *testing.T) {
	m := testModel(t)
	m.Update(keyRunes("+"))
	if m.volume != 75 {
		t.Errorf("volume after + = %d, want 75", m.volume)
	}
	m.Update(keyRunes("-"))
	if m.volume != 70 {
		t.Errorf("volume after - = %d, want 70", m.volume)
	}
	m.Update(keyRunes("m"))
	if !m.muted {
		t.Error("m should mute")
	}
	m.Update(keyRunes("+"))
	if m.muted {
		t.Error("changing volume should unmute")
	}
}

func TestPlaylistFocusAndSongs(t *testing.T) {
	m := testModel(t)
	m.addTrack("lofi", "Aso — Seasons")
	m.addTrack("lofi", "Aso — Seasons") // the stream repeats a title
	m.addTrack("lofi", "Juno — Ripe")
	if got := len(m.playlistEntries()); got != 2 {
		t.Fatalf("playlist has %d songs, want 2", got)
	}
	m.playing = 0
	m.nowPlaying = "Juno — Ripe"

	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.pane != paneTracks {
		t.Fatal("tab should focus the playlist")
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "PLAYLIST") || !strings.Contains(view, "Juno — Ripe") {
		t.Errorf("playlist window missing from the view:\n%s", view)
	}

	m.Update(keyRunes("k"))
	if e, _ := m.selectedTrack(); e.Title != "Aso — Seasons" {
		t.Errorf("selected song = %q, want the older one", e.Title)
	}
	m.Update(keyRunes("f"))
	if !m.cfg.IsTrackFavorite(trackKey("Aso — Seasons")) {
		t.Error("f in the playlist should pick the song")
	}
	m.Update(keyRunes("j"))
	if e, _ := m.selectedTrack(); e.Title != "Juno — Ripe" {
		t.Errorf("selected song after j = %q, want the newer one", e.Title)
	}
	cfg, _, err := config.Load()
	if err != nil {
		t.Fatalf("load saved config: %v", err)
	}
	if !cfg.IsTrackFavorite(trackKey("aso — seasons")) {
		t.Error("picked song was not written to disk")
	}

	if m.playlistHeight() == 0 {
		t.Fatal("a 100x30 terminal should show the playlist")
	}
	before := m.playlistHeight()
	m.Update(keyRunes("x"))
	if m.playlistHeight() <= before {
		t.Error("x should grow the playlist")
	}
}

func TestMusicBrowser(t *testing.T) {
	m := testModel(t)
	if m.browserShown {
		t.Fatal("the music browser should start hidden")
	}
	m.Update(keyRunes("b"))
	if !m.browserShown || m.pane != paneBrowser {
		t.Fatal("b should show and focus the music browser")
	}
	organized := m.browserEntries()
	if len(organized) != len(m.all) {
		t.Fatalf("browser has %d entries, want %d", len(organized), len(m.all))
	}
	for i := 1; i < len(organized); i++ {
		a, b := m.all[organized[i-1]], m.all[organized[i]]
		ga, gb := strings.ToLower(a.Genre), strings.ToLower(b.Genre)
		if ga > gb || (ga == gb && strings.ToLower(a.Name) > strings.ToLower(b.Name)) {
			t.Fatalf("organized list out of order: %q then %q", a.Genre+" "+a.Name, b.Genre+" "+b.Name)
		}
	}

	first := m.browserIndex()
	m.Update(keyRunes("k"))
	second := m.browserIndex()
	if second < 0 || second == first || m.browseCur != 1 {
		t.Errorf("k should move the browser cursor: %d -> %d (cur %d)", first, second, m.browseCur)
	}
	m.Update(keyRunes("j"))
	if m.browseCur != 0 {
		t.Errorf("j should move back: cur %d", m.browseCur)
	}

	// Tab cycles through the visible panes, including the browser.
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.pane != paneStations {
		t.Errorf("tab from browser went to %v, want stations", m.pane)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.pane != paneTracks {
		t.Errorf("tab from stations went to %v, want playlist", m.pane)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.pane != paneBrowser {
		t.Errorf("tab from playlist went to %v, want browser", m.pane)
	}

	view := ansi.Strip(m.View())
	if !strings.Contains(view, "MUSIC · ORGANIZED") {
		t.Errorf("music browser panel missing from the view:\n%s", view)
	}

	// o switches to a random order and keeps the selected station.
	before := m.all[m.browserIndex()].Slug
	m.Update(keyRunes("o"))
	if !m.browserRandom {
		t.Fatal("o should switch the browser to random order")
	}
	if got := m.all[m.browserIndex()].Slug; got != before {
		t.Errorf("selected station after shuffle = %q, want %q", got, before)
	}
	seen := map[int]bool{}
	for _, idx := range m.browserEntries() {
		seen[idx] = true
	}
	if len(seen) != len(m.all) {
		t.Errorf("random list has %d unique stations, want %d", len(seen), len(m.all))
	}
	if !strings.Contains(ansi.Strip(m.View()), "MUSIC · RANDOM") {
		t.Error("random mode should be named in the panel title")
	}

	// Enter chooses the music under the cursor and tunes to its station.
	want := m.all[m.browserIndex()].Slug
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.cfg.LastStation != want {
		t.Errorf("enter in the browser chose %q, want %q", m.cfg.LastStation, want)
	}

	// b hides the browser and returns focus to the channels.
	m.Update(keyRunes("b"))
	if m.browserShown || m.pane != paneStations {
		t.Errorf("b should hide the browser: shown=%v pane=%v", m.browserShown, m.pane)
	}
	if strings.Contains(ansi.Strip(m.View()), "MUSIC ·") {
		t.Error("hidden browser should not be rendered in the view")
	}
}

func TestMusicBrowserFitsTerminal(t *testing.T) {
	for _, size := range []struct{ w, h int }{
		{120, 35}, {100, 30}, {80, 24}, {48, 16}, {30, 12}, {20, 6},
	} {
		m := testModel(t)
		m.width, m.height = size.w, size.h
		m.Update(keyRunes("b"))
		view := m.View()
		lines := strings.Split(view, "\n")
		if len(lines) != size.h {
			t.Errorf("%dx%d browser rendered %d lines", size.w, size.h, len(lines))
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > size.w {
				t.Errorf("%dx%d browser line too wide: %q", size.w, size.h, ansi.Strip(line))
			}
		}
	}
}

func TestPlaylistSurvivesRestart(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	first := New(Options{Version: "test", Config: config.Config{Volume: 70}})
	first.addTrack("lofi", "Aso — Seasons")
	first.addTrack("lofi", "Juno — Ripe")

	second := New(Options{Version: "test", Config: config.Config{Volume: 70}})
	second.playing = 0
	second.pane = paneTracks
	if got := len(second.playlistEntries()); got != 2 {
		t.Fatalf("after a restart the playlist has %d songs, want 2", got)
	}
	if e, ok := second.selectedTrack(); !ok || e.Title != "Juno — Ripe" {
		t.Errorf("newest song after restart = %q", e.Title)
	}
	view := ansi.Strip(second.View())
	if !strings.Contains(view, "PLAYLIST · LOFI · 2") {
		t.Errorf("the restored playlist is not in the view:\n%s", view)
	}
}

func TestTrackDetails(t *testing.T) {
	artist, title := splitTrack("Aso — Seasons")
	if artist != "Aso" || title != "Seasons" {
		t.Errorf("splitTrack = %q / %q", artist, title)
	}
	if a, tl := splitTrack("Winter Blues"); a != "" || tl != "Winter Blues" {
		t.Errorf("title without a dash = %q / %q", a, tl)
	}

	m := testModel(t)
	m.addTrack("ncs-dnb", "Juno - Ripe")
	m.playing = 9
	m.nowPlaying = "Juno - Ripe"
	m.pane = paneTracks
	view := ansi.Strip(m.View())
	for _, want := range []string{"TRACK", "ARTIST", "Juno", "TITLE", "Ripe", "STATION", "NCS Drum & Bass"} {
		if !strings.Contains(view, want) {
			t.Errorf("details panel missing %q:\n%s", want, view)
		}
	}
}

func TestHelpOverlay(t *testing.T) {
	m := testModel(t)
	m.Update(keyRunes("?"))
	if !m.showHelp {
		t.Fatal("? should show help")
	}
	view := ansi.Strip(m.View())
	for _, want := range []string{"space / enter", "tune, pause, resume", "radio.cliamp.stream", "Not affiliated"} {
		if !strings.Contains(view, want) {
			t.Errorf("help missing %q", want)
		}
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.showHelp {
		t.Error("esc should close help")
	}
}

func TestViewFitsTerminal(t *testing.T) {
	sizes := []struct {
		w, h int
	}{
		{120, 35}, {100, 30}, {94, 24}, {93, 24},
		{80, 24}, {60, 20}, {48, 16}, {47, 16},
		{30, 12}, {20, 6},
	}
	for _, live := range []bool{false, true} {
		for _, paused := range []bool{false, true} {
			for _, size := range sizes {
				m := testModel(t)
				m.width, m.height = size.w, size.h
				if live {
					m.playing = 0
					m.startedAt = time.Now().Add(-2 * time.Minute)
					m.nowPlaying = "The Very Long Mango Orchestra — A Song Too Long For Any Sensible Panel"
					m.metaBitrate = 128
					m.frame = 42
					m.paused = paused
					if paused {
						m.pausedAt = time.Now()
					}
				}
				view := m.View()
				lines := strings.Split(view, "\n")
				if len(lines) != size.h {
					t.Fatalf("%dx%d live=%v paused=%v: rendered %d lines", size.w, size.h, live, paused, len(lines))
				}
				for i, line := range lines {
					if got := ansi.StringWidth(line); got > size.w {
						t.Fatalf("%dx%d live=%v paused=%v: line %d is %d cells wide (max %d): %q",
							size.w, size.h, live, paused, i, got, size.w, ansi.Strip(line))
					}
				}
			}
		}
	}
}

func TestHelpFitsSmallTerminal(t *testing.T) {
	for _, size := range []struct{ w, h int }{{80, 24}, {40, 12}, {20, 6}} {
		m := testModel(t)
		m.width, m.height = size.w, size.h
		m.showHelp = true
		view := m.View()
		lines := strings.Split(view, "\n")
		if len(lines) != size.h {
			t.Errorf("%dx%d help rendered %d lines", size.w, size.h, len(lines))
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > size.w {
				t.Errorf("%dx%d help line too wide: %q", size.w, size.h, ansi.Strip(line))
			}
		}
	}
}

func TestMarqueeAndDuration(t *testing.T) {
	if got := marquee("short", 10, 0); got != "short" {
		t.Errorf("short marquee = %q", got)
	}
	a := marquee("a very long station title", 8, 0)
	b := marquee("a very long station title", 8, 12)
	if len([]rune(a)) != 8 || len([]rune(b)) != 8 || a == b {
		t.Errorf("marquee should be 8 cells and animate: %q / %q", a, b)
	}
	cases := map[time.Duration]string{
		0:                "00:00",
		42 * time.Second: "00:42",
		90 * time.Second: "01:30",
		2*time.Hour + 3*time.Minute + 4*time.Second: "2:03:04",
	}
	for d, want := range cases {
		if got := fmtDuration(d); got != want {
			t.Errorf("fmtDuration(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestQuitStopsCleanly(t *testing.T) {
	m := testModel(t)
	m.playing = 0 // no real process was started
	m.startedAt = time.Now()
	m.Update(keyRunes("q"))
	if !m.quitting {
		t.Error("q should mark the model as quitting")
	}
	if m.playing != -1 {
		t.Error("q should clear playback state")
	}
}
