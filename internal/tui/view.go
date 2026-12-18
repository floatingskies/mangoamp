package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"mangoamp/internal/stations"
)

const (
	minWideWidth    = 94
	minWideHeight   = 24
	minStackWidth   = 48
	compactAirRows  = 7
	helpMaxWidth    = 68
	helpMaxHeight   = 22
	keyColumnWidth  = 14
	volumeBarMax    = 12
	volumeBarMin    = 4
	descriptionMin  = 21
	visualizerMax   = 7
	playlistMinRows = 4
	playlistMaxRows = 8
)

// levelBlocks maps an eighth-step height to a block rune.
var levelBlocks = []rune(" ▁▂▃▄▅▆▇█")

// View renders the whole application.
func (m *Model) View() string {
	w := max(m.width, 20)
	h := max(m.height, 6)
	header := m.headerView(w)
	footer := m.footerView(w)
	bodyH := max(h-lineCount(header)-lineCount(footer), 3)
	body := m.bodyView(w, bodyH)
	return header + "\n" + body + "\n" + footer
}

func lineCount(s string) int { return strings.Count(s, "\n") + 1 }

func (m *Model) headerHeight() int {
	if m.width >= 58 && m.height >= 20 {
		return 2
	}
	return 1
}

func (m *Model) footerHeight() int {
	if m.height >= 16 {
		return 2
	}
	return 1
}

func (m *Model) bodyHeight() int {
	return max(m.height-m.headerHeight()-m.footerHeight(), 3)
}

func (m *Model) wide() bool {
	return m.width >= minWideWidth && m.height >= minWideHeight && m.bodyHeight() >= 16
}

func (m *Model) stacked() bool {
	return !m.wide() && m.width >= minStackWidth && m.bodyHeight() >= 12
}

func clamp(v, lo, hi int) int { return min(max(v, lo), max(hi, lo)) }

// headerView draws the Winamp-style strip: a title bar with the stream state,
// then the wordmark and the song that is playing.
func (m *Model) headerView(w int) string {
	if m.headerHeight() == 1 {
		left := wordmarkText
		if st, ok := m.featuredStation(); ok {
			left += "  " + styleSubtitle.Render(st.Name)
		}
		return between(left, m.headerState(), w)
	}

	left := "  " + wordmarkText + "  " + styleVersion.Render(versionLabel(m.version)) +
		styleSubtitle.Render(fmt.Sprintf("  ·  ripe radio · %d stations", len(m.all)))
	avail := w - lipgloss.Width(left) - 3
	right := ""
	if avail >= 14 {
		if m.playing >= 0 {
			title := m.nowPlaying
			if title == "" {
				title = "tuning in"
			}
			right = stylePlay.Render("♪ ") + styleNow.Render(marquee(title, min(avail-2, 60), m.visualFrame()))
		} else if st, ok := m.selectedStation(); ok {
			right = styleFaint.Render("next · ") + styleMuted.Render(st.Name)
		}
	}
	return titleBar(m.headerState(), w) + "\n" + between(left, right, w)
}

// titleBar is the heavy top line of the main window.
func titleBar(right string, w int) string {
	const label = "[ MANGOAMP ]"
	labelW := lipgloss.Width(label)
	if w < labelW+6 {
		return styleBarEdge.Render(strings.Repeat("━", max(w, 0)))
	}
	seg := ""
	if right != "" {
		seg = " " + right + " "
	}
	pad := w - 4 - labelW - lipgloss.Width(seg)
	if pad < 3 {
		seg = ""
		pad = w - 4 - labelW
	}
	pad = max(pad, 0)
	return styleBarEdge.Render("┏━") + styleBarTitle.Render(label) +
		styleBarEdge.Render(strings.Repeat("━", pad)) + seg +
		styleBarEdge.Render("━┓")
}

// headerState names the stream state in the title bar.
func (m *Model) headerState() string {
	switch {
	case m.playing < 0:
		if m.backendErr != nil {
			return styleError.Render("! no audio")
		}
		return styleStandby.Render("○ standby")
	case m.paused:
		return stylePaused.Render("❚❚ paused")
	}
	badge := "● LIVE"
	if m.metaBitrate > 0 {
		badge += fmt.Sprintf(" %dkbps", m.metaBitrate)
	}
	if m.visualFrame()/5%2 == 0 {
		return styleLive.Render(badge)
	}
	return styleLiveDim.Render(badge)
}

func (m *Model) footerView(w int) string {
	lines := make([]string, 0, 2)
	if m.filtering {
		prompt := styleKey.Render("FIND") + "  " + styleNow.Render(m.filter) + styleKey.Render("█")
		count := fmt.Sprintf("%d/%d matches", len(m.visible), len(m.all))
		lines = append(lines, between(prompt, styleMuted.Render(count), w))
	} else {
		lines = append(lines, between(m.statusLine(w), m.footerRight(), w))
	}
	if m.footerHeight() == 2 {
		if m.filtering {
			lines = append(lines, m.filterKeys(w))
		} else {
			lines = append(lines, m.keysLine(w))
		}
	}
	return strings.Join(lines, "\n")
}

func (m *Model) footerRight() string {
	backend := m.player.Backend()
	if backend == "" {
		backend = "no player"
	}
	vol := fmt.Sprintf("%d%%", m.volume)
	if m.muted {
		vol = "mute"
	}
	return styleMuted.Render(backend + " · " + vol)
}

func (m *Model) statusLine(width int) string {
	if m.notice != "" {
		if m.noticeErr {
			return styleError.Render("! " + m.notice)
		}
		return styleKey.Render(m.notice)
	}
	if m.backendErr != nil {
		return styleError.Render("! " + shortErr(m.backendErr))
	}
	if m.pane == paneBrowser && m.browserShown {
		if idx := m.browserIndex(); idx >= 0 {
			st := m.all[idx]
			head := styleLabel.Render("MUSIC")
			tail := " · " + st.Genre + " · enter to tune"
			if idx == m.playing {
				head = stylePlay.Render("♪ ")
				tail = " · " + st.Genre + " · on air"
				if m.paused {
					tail = " · " + st.Genre + " · paused"
				}
			}
			return head + " " + styleNow.Render(st.Name) + styleMuted.Render(tail)
		}
		return styleMuted.Render("no music in the browser")
	}
	if m.pane == paneTracks {
		if e, ok := m.selectedTrack(); ok {
			head := stylePlay.Render("♪ ")
			if m.paused {
				head = stylePaused.Render("❚❚ ")
			}
			tail := " · heard " + e.At.Format("15:04")
			if m.cfg.IsTrackFavorite(trackKey(e.Title)) {
				tail += " · ★ picked"
			}
			return head + styleNow.Render(e.Title) + styleMuted.Render(tail)
		}
		return styleMuted.Render("the playlist fills as the radio announces songs")
	}
	if len(m.visible) == 0 {
		return styleMuted.Render("no matches · esc clears the filter")
	}
	if m.playing >= 0 {
		if m.paused {
			return stylePaused.Render("❚❚ paused") + styleMuted.Render(" · space to resume")
		}
		if m.bodyHeight() < 12 && m.nowPlaying != "" {
			// In very short terminals the now-playing line lives here.
			avail := max(10, width-24)
			return stylePlay.Render("♪ ") + styleNow.Render(marquee(m.nowPlaying, avail, m.visualFrame()))
		}
		st := m.all[m.playing]
		return styleLabel.Render("● ON AIR") + styleMuted.Render(" · "+st.Name)
	}
	if s, ok := m.selectedStation(); ok {
		return styleMuted.Render("ready · ") + styleNow.Render(s.Name)
	}
	return styleMuted.Render("ready")
}

func (m *Model) keysLine(w int) string {
	full := renderKeys([][2]string{
		{"space", "tune/pause"},
		{"tab", "pane"},
		{"j/k", "move"},
		{"b", "music"},
		{"x", "playlist"},
		{"/", "find"},
		{"f", "pick"},
		{"-/+", "vol"},
		{"t", "theme"},
		{"?", "keys"},
		{"q", "quit"},
	})
	if lipgloss.Width(full) <= w {
		return full
	}
	medium := renderKeys([][2]string{
		{"space", "tune"},
		{"tab", "pane"},
		{"b", "music"},
		{"j/k", "move"},
		{"/", "find"},
		{"f", "pick"},
		{"?", "help"},
		{"q", "quit"},
	})
	if lipgloss.Width(medium) <= w {
		return medium
	}
	minimal := renderKeys([][2]string{
		{"space", "tune"},
		{"tab", "pane"},
		{"/", "find"},
		{"q", "quit"},
	})
	return ansi.Truncate(minimal, w, "…")
}

func (m *Model) filterKeys(w int) string {
	full := renderKeys([][2]string{
		{"enter", "keep filter"},
		{"esc", "clear"},
		{"ctrl+u", "reset"},
		{"j/k", "move"},
	})
	if lipgloss.Width(full) <= w {
		return full
	}
	short := renderKeys([][2]string{
		{"enter", "keep"},
		{"esc", "clear"},
		{"j/k", "move"},
	})
	if lipgloss.Width(short) <= w {
		return short
	}
	return ansi.Truncate(renderKeys([][2]string{{"enter", "keep"}, {"esc", "clear"}}), w, "…")
}

func renderKeys(pairs [][2]string) string {
	var b strings.Builder
	for i, p := range pairs {
		if i > 0 {
			b.WriteString("  ")
		}
		b.WriteString(styleKey.Render(p[0]))
		b.WriteString(" ")
		b.WriteString(styleKeyDesc.Render(p[1]))
	}
	return b.String()
}

func (m *Model) bodyView(w, h int) string {
	if m.showHelp {
		return m.helpView(w, h)
	}
	switch {
	case m.wide():
		plH := m.playlistHeight()
		mainH := h - plH
		leftW := min(56, max(38, w*42/100))
		rightW := w - leftW - 1
		if plH <= 0 {
			if m.browserShown {
				splitH := max(h/2, 6)
				right := lipgloss.JoinVertical(lipgloss.Left,
					m.airPanel(rightW, h-splitH), m.browserPanel(rightW, splitH))
				return lipgloss.JoinHorizontal(lipgloss.Top,
					m.listPanel(leftW, h), " ", right)
			}
			return lipgloss.JoinHorizontal(lipgloss.Top,
				m.listPanel(leftW, mainH), " ", m.airPanel(rightW, mainH))
		}
		top := lipgloss.JoinHorizontal(lipgloss.Top,
			m.listPanel(leftW, mainH), " ", m.airPanel(rightW, mainH))
		return lipgloss.JoinVertical(lipgloss.Left, top, m.playlistRow(w, plH))

	case m.stacked():
		airH := min(compactAirRows, h)
		rest := h - airH
		plH := m.playlistHeight()
		if rest < 4 {
			if m.pane == paneTracks {
				return m.playlistPanel(w, h)
			}
			if m.pane == paneBrowser && m.browserShown {
				return m.browserPanel(w, h)
			}
			return m.listPanel(w, h)
		}
		if plH <= 0 || plH >= rest-2 {
			if m.pane == paneTracks {
				return lipgloss.JoinVertical(lipgloss.Left, m.airPanel(w, airH), m.playlistRow(w, rest))
			}
			if m.pane == paneBrowser && m.browserShown {
				return lipgloss.JoinVertical(lipgloss.Left, m.airPanel(w, airH), m.browserPanel(w, rest))
			}
			return lipgloss.JoinVertical(lipgloss.Left, m.airPanel(w, airH), m.listPanel(w, rest))
		}
		return lipgloss.JoinVertical(lipgloss.Left,
			m.airPanel(w, airH), m.listPanel(w, rest-plH), m.playlistRow(w, plH))
	}

	if m.pane == paneTracks || (m.pane == paneBrowser && m.browserShown) {
		return m.playlistRow(w, h)
	}
	return m.listPanel(w, h)
}

// playlistRow places the playlist and the track details side by side. On a
// narrow terminal the details give way and the status line takes over.
func (m *Model) playlistRow(w, h int) string {
	plW, detW := playlistSplit(w)
	if detW < 22 {
		if m.browserShown && m.pane == paneBrowser {
			return m.browserPanel(w, h)
		}
		return m.playlistPanel(w, h)
	}
	right := m.trackDetailsPanel(detW, h)
	if m.browserShown {
		right = m.browserPanel(detW, h)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top,
		m.playlistPanel(plW, h), " ", right)
}

func playlistSplit(w int) (plW, detW int) {
	if w < 27 {
		return w, 0
	}
	plW = max(w*62/100, 40)
	plW = min(plW, w-23)
	return plW, w - plW - 1
}

// playlistHeight returns the height of the playlist window, or 0 when the
// terminal is too short to show one.
func (m *Model) playlistHeight() int {
	bodyH := m.bodyHeight()
	if bodyH < 18 {
		return 0
	}
	switch {
	case m.wide():
		h := bodyH / 3
		maxH := min(playlistMaxRows, bodyH-9)
		if m.playlistBig {
			h = bodyH * 55 / 100
			maxH = bodyH - 9
		}
		return clamp(h, playlistMinRows, maxH)
	case m.stacked():
		rest := bodyH - compactAirRows
		if rest < 10 {
			return 0
		}
		h := rest / 3
		if m.playlistBig {
			h = bodyH * 40 / 100
		}
		return clamp(h, playlistMinRows, min(playlistMaxRows+2, rest-4))
	}
	return 0
}

func (m *Model) listPanel(w, h int) string {
	innerW := max(w-2, 1)
	innerH := max(h-2, 1)
	m.ensureVisible(innerH)

	title := fmt.Sprintf("CHANNELS · %d", len(m.all))
	if m.filter != "" {
		title = fmt.Sprintf("CHANNELS · %d/%d", len(m.visible), len(m.all))
	}
	if m.offset > 0 && m.offset+innerH < len(m.visible) {
		title += " ↑↓"
	} else if m.offset > 0 {
		title += " ↑"
	} else if m.offset+innerH < len(m.visible) {
		title += " ↓"
	}

	content := make([]string, 0, innerH)
	for row := 0; row < innerH; row++ {
		pos := m.offset + row
		if pos < len(m.visible) {
			idx := m.visible[pos]
			content = append(content, m.stationRow(m.all[idx], idx, innerW, pos == m.cursor))
		} else {
			content = append(content, "")
		}
	}
	if len(m.visible) == 0 && innerH > 0 {
		content[0] = fit(styleMuted.Render("  no fruit on this branch"), innerW)
		if innerH > 1 {
			content[1] = fit(styleFaint.Render("  esc clears the filter"), innerW)
		}
	}
	edge, titleStyle := styleLeafEdge, styleTitleIdle
	if m.pane == paneStations {
		titleStyle = styleTitleActive
	}
	return drawWindow(title, w, h, edge, titleStyle, content)
}

func (m *Model) stationRow(st stations.Station, idx, innerW int, selected bool) string {
	playing := idx == m.playing
	marker := " "
	if playing {
		marker = "●"
	} else if selected && m.pane == paneStations {
		marker = "▸"
	}
	num := fmt.Sprintf("%02d", idx+1)
	star := " "
	if m.cfg.IsFavorite(st.Slug) {
		star = "✦"
	}

	tagW := 0
	if innerW >= 32 {
		tagW = min(8, innerW/4)
	}
	nameW := innerW - 9 - tagW
	if nameW < 6 {
		tagW = 0
		nameW = innerW - 7
	}
	nameW = max(nameW, 1)
	name := fit(st.Name, nameW)

	genre := ""
	if tagW > 0 {
		genre = "  " + rightAlign(st.Tag, tagW)
	}

	plain := marker + " " + num + " " + name + genre + " " + star
	if selected && m.pane == paneStations {
		return styleSelected.Render(plain)
	}

	markerStyle := styleFaint
	nameStyle := styleNow
	if playing {
		markerStyle = stationStyle(st.Accent)
		nameStyle = stationStyle(st.Accent)
	}
	starStyle := styleFaint
	if star != " " {
		starStyle = styleStar
	}
	return markerStyle.Render(marker) + " " +
		styleFaint.Render(num) + " " +
		nameStyle.Render(name) +
		styleFaint.Render(genre) + " " +
		starStyle.Render(star)
}

// playlistPanel is the Winamp playlist window: the songs this station played.
func (m *Model) playlistPanel(w, h int) string {
	innerW := max(w-2, 1)
	innerH := max(h-2, 1)

	title := "PLAYLIST"
	if st, ok := m.featuredStation(); ok {
		title += " · " + strings.ToUpper(st.Name)
	}
	entries := m.playlistEntries()
	if len(entries) > 0 {
		title += fmt.Sprintf(" · %d", len(entries))
	}
	m.ensureTrackVisible(innerH)
	if len(entries) > innerH {
		if m.trackOff > 0 && m.trackOff+innerH < len(entries) {
			title += " ↑↓"
		} else if m.trackOff > 0 {
			title += " ↑"
		} else {
			title += " ↓"
		}
	}

	content := make([]string, 0, innerH)
	if len(entries) == 0 {
		content = append(content, fit(styleMuted.Render("  no songs yet"), innerW))
		if innerH > 1 {
			content = append(content, fit(styleFaint.Render("  titles land here as the radio names them"), innerW))
		}
	}
	for row := 0; len(content) < innerH; row++ {
		pos := m.trackOff + row
		if pos >= len(entries) {
			content = append(content, "")
			continue
		}
		selected := m.pane == paneTracks && pos == m.trackCur
		content = append(content, m.trackRow(entries[pos], innerW, selected))
	}

	edge, titleStyle := styleLeafEdge, styleTitleIdle
	if m.pane == paneTracks {
		edge, titleStyle = styleMangoEdge, styleTitleActive
	}
	return drawWindow(title, w, h, edge, titleStyle, content)
}

// browserPanel is the radio's music browser: choose a station from an
// organized list sorted by genre, or from a shuffled list. Tab reaches it and
// b hides or shows it again.
func (m *Model) browserPanel(w, h int) string {
	innerW := max(w-2, 1)
	innerH := max(h-2, 1)
	entries := m.browserEntries()
	total := len(entries)
	if total == 0 {
		m.browseCur, m.browseOff = 0, 0
	} else {
		m.browseCur = min(max(m.browseCur, 0), total-1)
	}
	if m.browseCur < m.browseOff {
		m.browseOff = m.browseCur
	}
	if m.browseCur >= m.browseOff+innerH {
		m.browseOff = m.browseCur - innerH + 1
	}
	m.browseOff = min(max(m.browseOff, 0), max(total-innerH, 0))

	mode := "ORGANIZED"
	if m.browserRandom {
		mode = "RANDOM"
	}
	title := fmt.Sprintf("MUSIC · %s · %d", mode, total)
	if total > innerH {
		if m.browseOff > 0 && m.browseOff+innerH < total {
			title += " ↑↓"
		} else if m.browseOff > 0 {
			title += " ↑"
		} else {
			title += " ↓"
		}
	}

	content := make([]string, 0, innerH)
	if total == 0 {
		content = append(content, fit(styleMuted.Render("  no music to browse"), innerW))
	}
	for row := 0; len(content) < innerH; row++ {
		pos := m.browseOff + row
		if pos >= total {
			content = append(content, "")
			continue
		}
		content = append(content, m.browserRow(entries[pos], pos, innerW))
	}
	edge, titleStyle := styleLeafEdge, styleTitleIdle
	if m.pane == paneBrowser {
		edge, titleStyle = styleMangoEdge, styleTitleActive
	}
	return drawWindow(title, w, h, edge, titleStyle, content)
}

func (m *Model) browserRow(idx, pos, innerW int) string {
	st := m.all[idx]
	playing := idx == m.playing
	selected := m.pane == paneBrowser && pos == m.browseCur
	marker := " "
	if playing {
		marker = "●"
	} else if selected {
		marker = "▸"
	}
	star := " "
	if m.cfg.IsFavorite(st.Slug) {
		star = "✦"
	}

	tagW := 0
	if innerW >= 30 {
		tagW = min(8, innerW/4)
	}
	nameW := innerW - 6 - tagW
	if nameW < 6 {
		tagW = 0
		nameW = innerW - 6
	}
	nameW = max(nameW, 1)
	name := fit(st.Name, nameW)
	genre := ""
	if tagW > 0 {
		genre = "  " + rightAlign(st.Tag, tagW)
	}
	plain := marker + " " + name + genre + " " + star
	if selected {
		return styleSelected.Render(plain)
	}
	markerStyle := styleFaint
	nameStyle := styleNow
	if playing {
		markerStyle = stationStyle(st.Accent)
		nameStyle = stationStyle(st.Accent)
	}
	starStyle := styleFaint
	if star != " " {
		starStyle = styleStar
	}
	return markerStyle.Render(marker) + " " +
		nameStyle.Render(name) +
		styleFaint.Render(genre) + " " +
		starStyle.Render(star)
}

func (m *Model) trackRow(e trackEntry, innerW int, selected bool) string {
	playing := m.playing >= 0 && strings.EqualFold(e.Title, m.nowPlaying)
	marker := " "
	markerStyle := styleFaint
	nameStyle := styleTrack
	if playing {
		marker, markerStyle, nameStyle = "♪", stylePlay, stylePlay
	} else if selected {
		marker, markerStyle = "▸", styleKey
	}
	star := " "
	starStyle := styleFaint
	if m.cfg.IsTrackFavorite(trackKey(e.Title)) {
		star, starStyle = "★", styleStar
	}
	nameW := max(innerW-11, 1)
	name := fit(e.Title, nameW)
	stamp := e.At.Format("15:04")

	plain := marker + " " + stamp + "  " + name + " " + star
	if selected {
		return styleSelected.Render(plain)
	}
	return markerStyle.Render(marker) + " " +
		styleTime.Render(stamp) + "  " +
		nameStyle.Render(name) + " " +
		starStyle.Render(star)
}

// detailLabelWidth keeps the values of the track panel in one column.
const detailLabelWidth = 9

// trackDetailsPanel explains the song under the cursor: who made it, what it
// is called, and which station played it.
func (m *Model) trackDetailsPanel(w, h int) string {
	innerW := max(w-2, 1)
	innerH := max(h-2, 1)
	content := make([]string, 0, innerH)

	if e, ok := m.selectedTrack(); ok {
		artist, title := splitTrack(e.Title)
		if artist == "" {
			artist = "—"
		}
		artistRow := detailRow{"ARTIST", artist, styleNow}
		titleRow := detailRow{"TITLE", title, styleNow}
		// The station keeps its own colour, the same one as in the line-up.
		stationRow := detailRow{"STATION", m.stationName(e.Station), m.stationStyle(e.Station)}
		// In a short window the title is already in the playlist row, so the
		// station keeps its place and the title steps aside.
		rows := []detailRow{artistRow, titleRow, stationRow}
		if innerH < 3 {
			rows = []detailRow{artistRow, stationRow}
		}
		rows = append(rows, detailRow{"HEARD", e.At.Format("15:04"), styleNow})
		if m.cfg.IsTrackFavorite(trackKey(e.Title)) {
			rows = append(rows, detailRow{"PICKED", "★", styleStar})
		}
		for _, row := range rows {
			if len(content) >= innerH {
				break
			}
			if innerH < 3 && row.label == "HEARD" {
				continue
			}
			content = append(content, detailLine(row, innerW))
		}
	}
	if len(content) == 0 {
		content = append(content, fit(styleMuted.Render("no song picked yet"), innerW))
	}
	for len(content) < innerH {
		content = append(content, "")
	}

	edge, titleStyle := styleLeafEdge, styleTitleIdle
	if m.pane == paneTracks {
		edge, titleStyle = styleMangoEdge, styleTitleActive
	}
	return drawWindow("TRACK", w, h, edge, titleStyle, content)
}

// detailRow is one line of the TRACK panel: a label and its value in a colour
// that suits the value.
type detailRow struct {
	label string
	value string
	style lipgloss.Style
}

func detailLine(row detailRow, width int) string {
	avail := max(width-detailLabelWidth, 1)
	pad := strings.Repeat(" ", max(detailLabelWidth-len(row.label), 0))
	return fit(styleLabel.Render(row.label)+pad+row.style.Render(ansi.Truncate(row.value, avail, "…")), width)
}

// stationStyle picks the colour of a station by its slug, so the TRACK panel
// matches the line-up. Unknown slugs keep the normal text colour.
func (m *Model) stationStyle(slug string) lipgloss.Style {
	if st, ok := stations.BySlugIn(m.all, slug); ok {
		return stationStyle(st.Accent)
	}
	return styleNow
}

// stationName turns a stored slug back into the name shown in the line-up.
func (m *Model) stationName(slug string) string {
	if st, ok := stations.BySlugIn(m.all, slug); ok {
		return st.Name
	}
	if slug == "" {
		return "—"
	}
	return slug
}

func (m *Model) airPanel(w, h int) string {
	innerW := max(w-2, 1)
	innerH := max(h-2, 1)
	compact := h <= compactAirRows
	return drawWindow("ON AIR", w, h, styleMangoEdge, styleTitleIdle, m.airContent(innerW, innerH, compact))
}

func (m *Model) airContent(innerW, innerH int, compact bool) []string {
	st, idx, ok := m.featured()
	if !ok {
		return []string{fit(styleMuted.Render("no station selected"), innerW)}
	}

	status := m.airStatus(innerW)
	name := m.airName(st, idx, innerW)
	genre := "  " + styleMuted.Render(st.Genre)

	if compact {
		line2 := between(name, styleFaint.Render(st.Genre), innerW)
		var title string
		if m.playing >= 0 {
			label := styleLabel.Render("NOW")
			title = label + "  " + m.nowTitle(max(innerW-lipgloss.Width(label)-2, 1))
		} else {
			title = styleMuted.Render("press enter or space to tune in")
		}
		return []string{status, line2, title, m.volumeLine(innerW), m.transportLine(innerW)}
	}

	label := "NOW PLAYING"
	if m.playing < 0 {
		label = "READY TO TUNE"
	}
	title := m.nowTitle(innerW)

	top := []string{status, "", name, genre}
	var desc []string
	if innerH >= descriptionMin {
		for _, line := range wrapText(st.Description, innerW) {
			desc = append(desc, styleFaint.Render(line))
			if len(desc) == 2 {
				break
			}
		}
	}
	top = append(top, desc...)
	top = append(top, "", styleLabel.Render(label), title)

	bottom := []string{"", m.volumeLine(innerW), m.transportLine(innerW)}
	avail := innerH - len(top) - len(bottom)

	if avail < 4 && len(desc) > 0 {
		top = []string{status, "", name, genre, "", styleLabel.Render(label), title}
		avail = innerH - len(top) - len(bottom)
	}

	vizH := min(max(avail, 0), visualizerMax)
	spare := max(avail-vizH, 0)
	lines := make([]string, 0, innerH)
	lines = append(lines, top...)
	lines = append(lines, make([]string, spare)...)
	lines = append(lines, m.visualize(innerW, vizH, idx)...)
	lines = append(lines, bottom...)
	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	for len(lines) < innerH {
		lines = append(lines, "")
	}
	return lines
}

func (m *Model) featuredStation() (stations.Station, bool) {
	st, _, ok := m.featured()
	return st, ok
}

func (m *Model) featured() (stations.Station, int, bool) {
	if m.playing >= 0 && m.playing < len(m.all) {
		return m.all[m.playing], m.playing, true
	}
	idx := m.selected()
	if idx >= 0 {
		return m.all[idx], idx, true
	}
	return stations.Station{}, -1, false
}

func (m *Model) airStatus(innerW int) string {
	var badge string
	switch {
	case m.playing < 0:
		badge = styleStandby.Render("○ STANDBY")
	case m.paused:
		badge = stylePaused.Render("❚❚ PAUSED")
	default:
		// A slow breath keeps the badge alive without distracting.
		if m.visualFrame()/5%2 == 0 {
			badge = styleLive.Render("● LIVE")
		} else {
			badge = styleLiveDim.Render("● LIVE")
		}
	}
	right := ""
	if m.playing >= 0 {
		if m.metaBitrate > 0 {
			right = fmt.Sprintf("%d kbps", m.metaBitrate)
		} else {
			right = m.player.Backend()
		}
	}
	return between(badge, styleMuted.Render(right), innerW)
}

func (m *Model) airName(st stations.Station, idx, innerW int) string {
	dot, name := styleFaint, styleName
	if idx == m.playing {
		// Each station wears its own colour, deepened for light terminals.
		dot, name = stationStyle(st.Accent), stationStyle(st.Accent).Bold(true)
	}
	line := dot.Render("●") + " " + name.Render(strings.ToUpper(st.Name))
	return ansi.Truncate(line, innerW, "…")
}

func (m *Model) nowTitle(width int) string {
	if m.playing < 0 {
		return styleMuted.Render("press enter or space to tune in")
	}
	frame := m.visualFrame()
	text := m.nowPlaying
	if text == "" {
		switch {
		case m.paused:
			text = "paused"
		case m.metaUnavailable:
			text = "live stream"
		default:
			text = spinnerFrame(frame) + " tuning in"
		}
	}
	text = marquee(text, width, frame)
	if m.paused {
		return styleMuted.Render(text)
	}
	return styleNow.Render(text)
}

func (m *Model) volumeLine(innerW int) string {
	barW := min(volumeBarMax, max(volumeBarMin, innerW-14))
	effective := m.effectiveVolume()
	filled := int(math.Round(float64(effective) / 100 * float64(barW)))
	filled = min(max(filled, 0), barW)

	var bar strings.Builder
	for i := 0; i < filled; i++ {
		bar.WriteString(volFillRunes[i])
	}
	if barW-filled > 0 {
		bar.WriteString(styleVolEmpty.Render(strings.Repeat("▱", barW-filled)))
	}
	value := fmt.Sprintf("%d%%", m.volume)
	if m.muted {
		value = "muted"
	}
	return styleLabel.Render("VOL") + "  " + bar.String() + "  " + styleMuted.Render(value)
}

// transportLine looks like a Winamp transport: the keys that drive it are in
// the footer and in the key sheet.
func (m *Model) transportLine(innerW int) string {
	play := "▶"
	if m.playing >= 0 && !m.paused {
		play = "❚❚"
	}
	buttons := styleTransport.Render("◀◀") + "  " +
		styleKey.Render(play) + "  " +
		styleTransport.Render("■") + "  " +
		styleTransport.Render("▶▶")
	right := "--:--"
	if m.playing >= 0 {
		right = fmtDuration(m.elapsed())
	}
	return between("  "+buttons, styleFaint.Render(right), innerW)
}

// visualize draws a mirrored spectrum. Each column eases toward its target,
// so bars rise and fall smoothly instead of jumping between frames.
func (m *Model) visualize(w, h, stationIdx int) []string {
	if w <= 0 || h <= 0 {
		return nil
	}
	if len(m.levels) != w {
		m.levels = make([]float64, w)
	}
	targets := m.spectrum(w, stationIdx)
	for i := range m.levels {
		cur, dst := m.levels[i], targets[i]
		rate := 0.38 // rise quickly
		if dst < cur {
			rate = 0.14 // fall gently
		}
		m.levels[i] = cur + (dst-cur)*rate
		if m.levels[i] < 0.01 {
			m.levels[i] = 0
		}
	}

	rows := make([]string, h)
	for row := 0; row < h; row++ {
		fromBottom := h - 1 - row
		var b strings.Builder
		for i := 0; i < w; i++ {
			level := int(math.Round(m.levels[i]*float64(h)*8)) - fromBottom*8
			level = min(max(level, 0), 8)
			b.WriteRune(levelBlocks[level])
		}
		ci := 0
		if h > 1 {
			ci = row * (len(vizRowStyles) - 1) / (h - 1)
		}
		style := vizRowStyles[ci]
		if m.playing < 0 {
			style = styleFaint
		}
		rows[row] = style.Render(b.String())
	}
	return rows
}

// spectrum returns the target height of every column, 0 to 1. The shape is
// symmetric around the middle, which looks calmer than pure noise.
func (m *Model) spectrum(w, stationIdx int) []float64 {
	out := make([]float64, w)
	seed := float64(stationIdx+1) * 0.83
	if m.playing < 0 {
		// A still, faint wave keeps the standby panel from looking empty.
		for i := range out {
			out[i] = 0.03 + 0.04*(1+math.Sin(float64(i)*0.7+seed))/2
		}
		return out
	}
	t := float64(m.visualFrame()) * 0.08
	half := float64(w-1) / 2
	fade := 1.0
	if m.paused {
		fade = 0.2
	}
	for i := 0; i < w; i++ {
		d := 0.0
		if half > 0 {
			d = math.Abs(float64(i)-half) / half
		}
		env := math.Pow(math.Cos(d*math.Pi/2), 0.9)
		v := 0.44 +
			0.24*math.Sin(t*1.9+float64(i)*0.42+seed) +
			0.16*math.Sin(t*3.4-float64(i)*0.23+seed*2.2) +
			0.09*math.Sin(t*5.7+float64(i)*0.11)
		beat := math.Exp(-math.Mod(t, 1.6)*3.4) * 0.14
		v = (v + beat) * (0.35 + 0.65*env) * fade
		out[i] = min(max(v, 0), 1)
	}
	return out
}

func (m *Model) visualFrame() int {
	if m.paused {
		return m.pauseFrame
	}
	return m.frame
}

func (m *Model) helpView(w, h int) string {
	pw := min(helpMaxWidth, w)
	ph := min(helpMaxHeight, h)
	innerW := max(pw-2, 1)
	innerH := max(ph-2, 1)

	all := []string{
		styleLabel.Render("MANGOAMP") + styleMuted.Render("  "+versionLabel(m.version)+" · ripe radio"),
		styleMuted.Render("A tiny radio for the terminal."),
		"",
		keyHelp("space / enter", "tune, pause, resume"),
		keyHelp("s / r", "stop · surprise me"),
		keyHelp("tab / x", "switch pane · size playlist"),
		keyHelp("b / o", "music browser · organized/random"),
		keyHelp("j k / arrows", "move in the focused pane"),
		keyHelp("1-9 / [ ]", "quick tune · prev/next"),
		keyHelp("/", "find by name, genre, word"),
		keyHelp("f", "pick a channel or a song"),
		keyHelp("- + / m", "volume down / up · mute"),
		keyHelp("t / T", "next / previous theme"),
		keyHelp("? / q", "close these keys · quit"),
		"",
		styleMuted.Render("Theme: ") + styleNow.Render(m.themeName()) + m.themeDetail(),
		styleMuted.Render("Songs: the playlist keeps what the station announces."),
		styleMuted.Render("Stations: radio.cliamp.stream"),
		styleFaint.Render("Not affiliated with cliamp or Omarchy."),
	}
	content := make([]string, 0, innerH)
	for i := 0; i < len(all) && len(content) < innerH; i++ {
		content = append(content, fit(all[i], innerW))
	}
	box := drawWindow("KEYS", pw, ph, styleLeafEdge, styleTitleActive, content)
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box)
}

func keyHelp(k, desc string) string {
	pad := max(keyColumnWidth-len(k), 0)
	return styleKey.Render(k) + strings.Repeat(" ", pad) + styleKeyDesc.Render(desc)
}

func (m *Model) ensureVisible(rows int) {
	if rows < 1 {
		rows = 1
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}
	maxOffset := max(0, len(m.visible)-rows)
	m.offset = min(max(m.offset, 0), maxOffset)
}

// drawWindow draws a panel with a heavy frame and a title strip, the way a
// Winamp window is built.
func drawWindow(title string, totalW, totalH int, edge, titleStyle lipgloss.Style, content []string) string {
	if totalW < 4 || totalH < 3 {
		return ""
	}
	innerW := totalW - 2
	innerH := totalH - 2

	label := " " + ansi.Truncate(title, max(innerW-4, 1), "…") + " "
	dashes := max(totalW-3-lipgloss.Width(label), 0)

	var b strings.Builder
	b.WriteString(edge.Render("┏━"))
	b.WriteString(titleStyle.Render(label))
	b.WriteString(edge.Render(strings.Repeat("━", dashes) + "┓"))
	b.WriteByte('\n')

	for i := 0; i < innerH; i++ {
		line := ""
		if i < len(content) {
			line = content[i]
		}
		line = ansi.Truncate(line, innerW, "…")
		if pad := innerW - lipgloss.Width(line); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		b.WriteString(edge.Render("┃"))
		b.WriteString(line)
		b.WriteString(edge.Render("┃"))
		if i < innerH-1 {
			b.WriteByte('\n')
		}
	}
	b.WriteByte('\n')
	b.WriteString(edge.Render("┗" + strings.Repeat("━", innerW) + "┛"))
	return b.String()
}

func between(left, right string, width int) string {
	if width <= 0 {
		return ""
	}
	rw := lipgloss.Width(right)
	if rw > width {
		right = ansi.Truncate(right, width, "…")
		rw = lipgloss.Width(right)
	}
	lw := lipgloss.Width(left)
	if lw+rw >= width {
		return ansi.Truncate(left, width, "…")
	}
	return left + strings.Repeat(" ", width-lw-rw) + right
}

func fit(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = ansi.Truncate(s, width, "…")
	if w := lipgloss.Width(s); w < width {
		s += strings.Repeat(" ", width-w)
	}
	return s
}

func rightAlign(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = ansi.Truncate(s, width, "…")
	return strings.Repeat(" ", max(width-lipgloss.Width(s), 0)) + s
}

func wrapText(s string, width int) []string {
	if width <= 0 || s == "" {
		return nil
	}
	out := ansi.Wordwrap(s, width, "")
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

func marquee(s string, width, frame int) string {
	if width <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	gap := []rune("   ·   ")
	loop := make([]rune, 0, len(r)+len(gap))
	loop = append(loop, r...)
	loop = append(loop, gap...)
	off := (frame / 4) % len(loop)
	out := make([]rune, width)
	for i := 0; i < width; i++ {
		out[i] = loop[(off+i)%len(loop)]
	}
	return string(out)
}

// versionLabel shows a short, tidy version. A git describe string such as
// v0.1.0-1-g05ff347-dirty keeps only its release part.
func versionLabel(v string) string {
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexByte(v, '-'); i > 0 {
		v = v[:i]
	}
	if v == "" {
		return "v0"
	}
	return "v" + v
}

func fmtDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d.Seconds())
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}
