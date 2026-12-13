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
	minWideWidth   = 94
	minWideHeight  = 24
	minStackWidth  = 48
	compactAirRows = 7
	helpMaxWidth   = 68
	helpMaxHeight  = 20
	keyColumnWidth = 14
	volumeBarMax   = 12
	volumeBarMin   = 4
	descriptionMin = 21
	visualizerMax  = 7
)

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
		return 3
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

func (m *Model) headerView(w int) string {
	if m.headerHeight() == 1 {
		left := styleWordmark.Render("MANGOAMP") + styleSubtitle.Render("  ·  ripe radio")
		right := styleMuted.Render(fmt.Sprintf("%d stations", len(m.all)))
		return between(left, right, w)
	}

	art := strings.Join([]string{
		styleArtTop.Render("   ▄█████▄"),
		styleArtMid.Render("  █████████"),
		styleArtLow.Render("   ▀█████▀"),
	}, "\n")
	info := strings.Join([]string{
		styleWordmark.Render("MANGOAMP") + "  " + styleVersion.Render("v"+m.version),
		styleSubtitle.Render(fmt.Sprintf("ripe radio · %d live stations", len(m.all))),
		styleRule.Render(strings.Repeat("─", 32)),
	}, "\n")
	return lipgloss.JoinHorizontal(lipgloss.Top, art, "   ", info)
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
	backend := "no player"
	if m.player != nil && m.player.Backend() != "" {
		backend = m.player.Backend()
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
			return stylePlay.Render("♪ ") + styleNow.Render(marquee(m.nowPlaying, avail, m.frame))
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
		{"s", "stop"},
		{"j/k", "move"},
		{"/", "find"},
		{"f", "pick"},
		{"-/+", "vol"},
		{"m", "mute"},
		{"r", "random"},
		{"?", "keys"},
		{"q", "quit"},
	})
	if lipgloss.Width(full) <= w {
		return full
	}
	medium := renderKeys([][2]string{
		{"space", "tune"},
		{"s", "stop"},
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
		{"s", "stop"},
		{"/", "find"},
		{"?", "help"},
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
	if m.wide() {
		leftW := min(56, max(38, w*42/100))
		rightW := w - leftW - 1
		return lipgloss.JoinHorizontal(lipgloss.Top,
			m.listPanel(leftW, h), " ", m.airPanel(rightW, h))
	}
	if m.stacked() {
		airH := min(compactAirRows, h)
		listH := h - airH
		if listH >= 3 {
			return lipgloss.JoinVertical(lipgloss.Left,
				m.airPanel(w, airH), m.listPanel(w, listH))
		}
	}
	return m.listPanel(w, h)
}

func (m *Model) listPanel(w, h int) string {
	innerW := max(w-2, 1)
	innerH := max(h-2, 1)
	m.ensureVisible(innerH)

	title := fmt.Sprintf("THE ORCHARD · %d", len(m.all))
	if m.filter != "" {
		title = fmt.Sprintf("THE ORCHARD · %d/%d", len(m.visible), len(m.all))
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
	return drawPanel(title, w, h, styleLeafEdge, content)
}

func (m *Model) stationRow(st stations.Station, idx, innerW int, selected bool) string {
	playing := idx == m.playing
	marker := " "
	if playing {
		marker = "●"
	} else if selected {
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
	name := fitPlain(st.Name, nameW)

	genre := ""
	if tagW > 0 {
		genre = "  " + rightAlign(st.Tag, tagW)
	}

	plain := marker + " " + num + " " + name + genre + " " + star
	if selected {
		return styleSelected.Render(plain)
	}

	markerStyle := styleFaint
	nameStyle := styleNow
	if playing {
		markerStyle = stylePlay
		nameStyle = stylePlay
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

func (m *Model) airPanel(w, h int) string {
	innerW := max(w-2, 1)
	innerH := max(h-2, 1)
	compact := h <= compactAirRows
	return drawPanel("ON AIR", w, h, styleMangoEdge, m.airContent(innerW, innerH, compact))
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
		title := ""
		if m.playing >= 0 {
			label := styleLabel.Render("NOW")
			title = label + "  " + m.nowTitle(max(innerW-lipgloss.Width(label)-2, 1))
		} else {
			title = styleMuted.Render("press enter or space to tune in")
		}
		vol := m.volumeLine(innerW)
		last := ""
		if m.playing >= 0 {
			last = between(styleFaint.Render(st.Description), styleMuted.Render(fmtDuration(m.elapsed())), innerW)
		} else {
			last = styleMuted.Render("ready · press enter or space")
		}
		return []string{status, line2, title, vol, last}
	}

	label := "NOW PLAYING"
	if m.playing < 0 {
		label = "READY TO TUNE"
	}
	title := m.nowTitle(innerW)

	top := []string{status, "", name, genre}
	desc := []string{}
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

	bottom := []string{"", m.volumeLine(innerW), m.tunedLine()}
	avail := innerH - len(top) - len(bottom)

	if avail < 4 && len(desc) > 0 {
		top = []string{status, "", name, genre, "", styleLabel.Render(label), title}
		avail = innerH - len(top) - len(bottom)
	}

	vizH := min(max(avail, 0), visualizerMax)
	spare := max(avail-vizH, 0)
	lines := make([]string, 0, innerH)
	lines = append(lines, top...)
	for i := 0; i < spare; i++ {
		lines = append(lines, "")
	}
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
		badge = styleLive.Render("● LIVE")
	}
	right := ""
	if m.playing >= 0 {
		if m.metaBitrate > 0 {
			right = fmt.Sprintf("%d kbps", m.metaBitrate)
		} else if m.player != nil {
			right = m.player.Backend()
		}
	}
	return between(badge, styleMuted.Render(right), innerW)
}

func (m *Model) airName(st stations.Station, idx, innerW int) string {
	dot := styleFaint
	if idx == m.playing {
		dot = styleDot(st.Accent)
	}
	line := dot.Render("●") + " " + styleName.Render(strings.ToUpper(st.Name))
	return ansi.Truncate(line, innerW, "…")
}

func (m *Model) nowTitle(width int) string {
	if m.playing < 0 {
		return styleMuted.Render("press enter or space to tune in")
	}
	text := m.nowPlaying
	if text == "" {
		switch {
		case m.paused:
			text = "paused"
		case m.metaUnavailable:
			text = "live stream"
		default:
			text = "tuning in · waiting for track info"
		}
	}
	text = marquee(text, width, m.visualFrame())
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

	var bar string
	if filled > 0 {
		bar += styleVolFill.Render(strings.Repeat("▰", filled))
	}
	if barW-filled > 0 {
		bar += styleVolEmpty.Render(strings.Repeat("▱", barW-filled))
	}
	value := fmt.Sprintf("%d%%", m.volume)
	if m.muted {
		value = "muted"
	}
	return styleLabel.Render("VOL") + "  " + bar + "  " + styleMuted.Render(value)
}

func (m *Model) tunedLine() string {
	if m.playing < 0 {
		return styleLabel.Render("TUNED") + "  " + styleMuted.Render("—")
	}
	return styleLabel.Render("TUNED") + "  " + styleNow.Render(fmtDuration(m.elapsed()))
}

func (m *Model) visualize(w, h, stationIdx int) []string {
	if w <= 0 || h <= 0 {
		return nil
	}
	frame := m.visualFrame()
	t := float64(frame) * 0.115
	seed := float64(stationIdx+1) * 0.83

	eighths := make([]int, w)
	for i := 0; i < w; i++ {
		x := float64(i) / float64(max(w-1, 1))
		env := math.Pow(math.Sin(math.Pi*x), 0.65)
		v := 0.48 +
			0.22*math.Sin(t*1.7+float64(i)*0.55+seed) +
			0.16*math.Sin(t*3.1+float64(i)*0.29+seed*2.2) +
			0.10*math.Sin(t*5.3+float64(i)*0.13)
		beat := math.Exp(-math.Mod(t, 1.45)*3.2) * 0.12
		v = (v + beat) * (0.42 + 0.58*env)

		switch {
		case m.playing < 0:
			v = 0
		case m.paused:
			v *= 0.32
		}
		e := int(math.Round(v * float64(h) * 8))
		eighths[i] = min(max(e, 1), h*8)
	}

	blocks := []rune(" ▁▂▃▄▅▆▇█")
	rows := make([]string, h)
	for row := 0; row < h; row++ {
		fromBottom := h - 1 - row
		var b strings.Builder
		for i := 0; i < w; i++ {
			level := eighths[i] - fromBottom*8
			level = min(max(level, 0), 8)
			b.WriteRune(blocks[level])
		}
		ci := 0
		if h > 1 {
			ci = row * (len(vizColors) - 1) / (h - 1)
		}
		style := lipgloss.NewStyle().Foreground(lipgloss.Color(vizColors[ci]))
		if m.playing < 0 {
			style = styleFaint
		}
		rows[row] = style.Render(b.String())
	}
	return rows
}

func (m *Model) visualFrame() int {
	f := m.frame
	if m.paused && !m.pausedAt.IsZero() {
		f -= int(time.Since(m.pausedAt) / tickEvery)
	}
	return max(f, 0)
}

func (m *Model) helpView(w, h int) string {
	pw := min(helpMaxWidth, w)
	ph := min(helpMaxHeight, h)
	innerW := max(pw-2, 1)
	innerH := max(ph-2, 1)

	all := []string{
		styleLabel.Render("MANGOAMP") + styleMuted.Render("  v"+m.version+" · ripe radio"),
		styleMuted.Render("A tiny radio for the terminal."),
		"",
		keyHelp("space / enter", "tune, pause, resume"),
		keyHelp("s", "stop the stream"),
		keyHelp("j k / arrows", "move through the orchard"),
		keyHelp("[ ]", "previous / next station"),
		keyHelp("r", "surprise me"),
		keyHelp("/", "find by name, genre, word"),
		keyHelp("f", "pick / unpick a favourite"),
		keyHelp("- +", "volume down / up"),
		keyHelp("m", "mute"),
		keyHelp("?", "close these keys"),
		keyHelp("q", "quit"),
		"",
		styleMuted.Render("Stations: radio.cliamp.stream"),
		styleFaint.Render("Not affiliated with cliamp or Omarchy."),
	}
	content := make([]string, 0, innerH)
	for i := 0; i < len(all) && len(content) < innerH; i++ {
		content = append(content, fit(all[i], innerW))
	}
	box := drawPanel("KEYS", pw, ph, styleLeafEdge, content)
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

func drawPanel(title string, totalW, totalH int, edge lipgloss.Style, content []string) string {
	if totalW < 4 || totalH < 3 {
		return ""
	}
	innerW := totalW - 2
	innerH := totalH - 2

	label := " " + ansi.Truncate(title, max(innerW-3, 1), "…") + " "
	dashes := max(innerW-1-lipgloss.Width(label), 0)

	var b strings.Builder
	b.WriteString(edge.Render("╭─"))
	b.WriteString(styleLabel.Render(label))
	b.WriteString(edge.Render(strings.Repeat("─", dashes) + "╮"))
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
		b.WriteString(edge.Render("│"))
		b.WriteString(line)
		b.WriteString(edge.Render("│"))
		if i < innerH-1 {
			b.WriteByte('\n')
		}
	}
	b.WriteByte('\n')
	b.WriteString(edge.Render("╰" + strings.Repeat("─", innerW) + "╯"))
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

func fitPlain(s string, width int) string {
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
	off := (frame / 3) % len(loop)
	out := make([]rune, width)
	for i := 0; i < width; i++ {
		out[i] = loop[(off+i)%len(loop)]
	}
	return string(out)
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
