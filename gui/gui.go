package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/DemiCloud/DemiGlass/ui"

	"mangoamp/internal/config"
	"mangoamp/internal/icy"
	"mangoamp/internal/player"
	"mangoamp/internal/stations"
	"mangoamp/internal/theme"
)

const (
	focusStations = iota
	focusTracks

	tickFast       = 80 * time.Millisecond
	tickIdle       = 480 * time.Millisecond
	noticeLifetime = 4 * time.Second
	volumeDebounce = 450 * time.Millisecond
	metaHistoryMax = 80
	wallpaperCheck = 30 * time.Second
)

var taglines = []string{
	"Ripe radio, always on.",
	"Fresh frequencies, picked daily.",
	"Squeeze the day.",
	"Warm waves for slow hours.",
	"The orchard is on the air.",
	"Mangoes taste better with a soundtrack.",
}

const (
	iconPlay = iota
	iconPause
	iconStop
	iconPrev
	iconNext
)

// gui is the window's state and its DemiGlass View. Its fields are touched
// only on the UI goroutine (Draw, Event, Post callbacks, Every callbacks).
type gui struct {
	app         *ui.App
	version     string
	windowTitle string

	stations []stations.Station
	shown    []int
	selected int
	query    string

	cfg      config.Config
	themes   theme.Catalog
	themeIdx int

	wallpaper         *theme.Wallpaper
	wallpaperKey      string
	wallpaperLoading  bool
	wallpaperWarned   bool
	wallpaperChecked  time.Time
	wallpaperAnnounce bool

	palDark, palLight palette
	osDark            bool
	dark              bool
	vizDark, vizLight []ui.RGBA

	browserRandom bool
	browserOrder  []int
	sidebarShown  bool
	focus         int

	history     *config.History
	playingIdx  int
	paused      bool
	nowTitle    string
	startedAt   time.Time
	pausedAt    time.Time
	pausedTotal time.Duration
	pauseFrame  int
	frame       int
	levels      []float64
	bitrate     int

	status      string
	statusErr   bool
	statusUntil time.Time

	player     *player.Player
	backend    string
	backendErr error
	playGen    int
	runningVol int
	metaCancel context.CancelFunc
	metaGen    int

	searchActive  bool
	searchCaret   int
	searchRect    ui.Rect
	revealStation bool
	slider        ui.Slider
	split         ui.Splitter
	statusBar     ui.StatusBar

	stRect     ui.Rect
	stTop      int
	stRowH     int32
	stPageRows int
	trRect     ui.Rect
	trTop      int
	trRowH     int32
	trPageRows int
	trackSel   int
	tracksSlug string
	tracks     []config.HistoryEntry

	volGen   uint64
	tickRate time.Duration
	tickStop func()
}

// --- DemiGlass View ---------------------------------------------------------

func (g *gui) Draw(c *ui.Canvas, r ui.Rect) {
	c.Fill(r, c.Theme().Background)
	g.dark = g.app.Dark()

	sh := g.statusBar.Height(c)
	headerH := c.Px(48)
	header := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: headerH}
	body := ui.Rect{X: r.X, Y: r.Y + headerH, W: r.W, H: max(r.H-headerH-sh, 0)}
	statusR := ui.Rect{X: r.X, Y: r.Y + r.H - sh, W: r.W, H: sh}

	g.drawHeader(c, header)
	if g.sidebarShown {
		pa, pb := g.split.Draw(c, body)
		g.drawSidebar(c, pa)
		g.drawMain(c, pb)
	} else {
		g.stRect = ui.Rect{}
		g.drawMain(c, body)
	}

	p := g.currentPal()
	mode := "Light mode"
	if p.dark {
		mode = "Dark mode"
	}
	g.statusBar.Sections = []ui.StatusSection{
		{Text: g.statusText()},
		{Text: p.name, Width: 150, Align: ui.AlignCenter, OnClick: func() { g.cycleTheme(1) }, Tip: "Cycle colour theme (t / T)"},
		{Text: mode, Width: 96, Align: ui.AlignCenter, Tip: "Colour mode follows the desktop"},
	}
	g.statusBar.Draw(c, statusR)
}

func (g *gui) Event(e ui.Event) bool {
	switch e.Kind {
	case ui.EventText:
		if g.searchActive {
			g.searchInsert(e.Text)
			return true
		}
		return false
	case ui.EventKeyUp:
		return false
	case ui.EventWheel:
		if g.pointIn(e.X, e.Y, g.stRect) && len(g.shown) > 0 {
			g.stTop -= int(e.Wheel) * 3
			return true
		}
		if g.pointIn(e.X, e.Y, g.trRect) && len(g.tracks) > 0 {
			g.trTop -= int(e.Wheel) * 3
			return true
		}
		return false
	case ui.EventMouseDown:
		if g.searchActive && !g.pointIn(e.X, e.Y, g.searchRect) {
			g.searchActive = false
		}
		if g.slider.Event(e) {
			return true
		}
		if g.sidebarShown && g.split.Event(e) {
			return true
		}
		return false
	case ui.EventMouseMove, ui.EventMouseUp:
		if g.slider.Event(e) {
			return true
		}
		if g.sidebarShown && g.split.Event(e) {
			return true
		}
		return false
	}
	if e.Kind != ui.EventKey {
		return false
	}

	// Control+Tab switches panes. DemiGlass consumes plain Tab for its own
	// focus traversal before the view sees it, so the app uses Control+Tab.
	if e.Key == ui.KeyTab && e.Ctrl && !e.Alt {
		g.searchActive = false
		d := 1
		if e.Shift {
			d = -1
		}
		g.cycleFocus(d)
		return true
	}

	if g.searchActive {
		return g.searchKey(e)
	}
	// Fallback in case a frame has no focus stops and Tab reaches the view.
	if e.Key == ui.KeyTab {
		g.cycleFocus(1)
		return true
	}
	if e.Ctrl || e.Alt {
		return false
	}

	shift := e.Shift
	switch e.Key {
	case ui.KeySpace:
		g.togglePlayPause()
	case ui.KeyReturn, ui.KeyKPEnter:
		if g.focus == focusStations {
			if g.selected >= 0 {
				g.activateStation(g.selected)
			}
		} else {
			g.toggleTrackFavoriteSelected()
		}
	case ui.KeyS:
		g.stopPlayback()
	case ui.KeySlash:
		if shift {
			g.showHelp()
		} else {
			g.activateSearch()
		}
	case ui.KeyF:
		if g.focus == focusTracks {
			g.toggleTrackFavoriteSelected()
		} else {
			g.toggleFavorite()
		}
	case ui.KeyMinus:
		g.setVolume(g.cfg.Volume-5, false)
	case ui.KeyEqual:
		g.setVolume(g.cfg.Volume+5, false)
	case ui.KeyM:
		g.toggleMute()
	case ui.KeyR:
		g.randomStation()
	case ui.KeyRightBracket, ui.KeyN:
		g.stepStation(1)
	case ui.KeyLeftBracket, ui.KeyP:
		g.stepStation(-1)
	case ui.KeyT:
		if shift {
			g.cycleTheme(-1)
		} else {
			g.cycleTheme(1)
		}
	case ui.KeyB:
		g.toggleSidebar()
	case ui.KeyO:
		g.toggleBrowserOrder()
	case ui.KeyJ, ui.KeyDown:
		g.moveSelection(1)
	case ui.KeyK, ui.KeyUp:
		g.moveSelection(-1)
	case ui.KeyG:
		if shift {
			g.focusEdge(true)
		} else {
			g.focusEdge(false)
		}
	case ui.KeyHome:
		g.focusEdge(false)
	case ui.KeyEnd:
		g.focusEdge(true)
	case ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9:
		g.quickTune(int(e.Key-ui.Key1) + 1)
	default:
		return false
	}
	return true
}

// --- Search field -----------------------------------------------------------

func (g *gui) activateSearch() {
	if !g.searchActive {
		g.searchActive = true
		g.searchCaret = len(g.query)
	}
	g.setStatus("Find a station · type to filter, Esc to clear", false)
}

// searchKey handles keys while the search field has the keyboard. Other keys
// are swallowed so app shortcuts do not fire while the user types.
func (g *gui) searchKey(e ui.Event) bool {
	switch e.Key {
	case ui.KeyEscape:
		g.query = ""
		g.searchCaret = 0
		g.rebuildShown()
		g.searchActive = false
		g.focus = focusStations
	case ui.KeyReturn, ui.KeyKPEnter:
		g.searchActive = false
		g.focus = focusStations
	case ui.KeyBackspace:
		g.searchBackspace(e.Ctrl)
	case ui.KeyDelete:
		g.searchDelete()
	case ui.KeyLeft:
		if g.searchCaret > 0 {
			_, n := utf8.DecodeLastRuneInString(g.query[:g.searchCaret])
			g.searchCaret -= n
		}
	case ui.KeyRight:
		if g.searchCaret < len(g.query) {
			_, n := utf8.DecodeRuneInString(g.query[g.searchCaret:])
			g.searchCaret += n
		}
	case ui.KeyHome:
		g.searchCaret = 0
	case ui.KeyEnd:
		g.searchCaret = len(g.query)
	case ui.KeyU:
		if e.Ctrl {
			g.query = ""
			g.searchCaret = 0
			g.rebuildShown()
		}
	case ui.KeyV:
		if e.Ctrl {
			g.searchInsert(g.app.Clipboard())
		}
	}
	return true
}

func (g *gui) searchInsert(text string) {
	var b strings.Builder
	for _, r := range text {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteByte(' ')
		case unicode.IsPrint(r):
			b.WriteRune(r)
		}
	}
	ins := b.String()
	if ins == "" {
		return
	}
	g.searchCaret = max(0, min(g.searchCaret, len(g.query)))
	g.query = g.query[:g.searchCaret] + ins + g.query[g.searchCaret:]
	g.searchCaret += len(ins)
	g.rebuildShown()
}

func (g *gui) searchBackspace(word bool) {
	g.searchCaret = max(0, min(g.searchCaret, len(g.query)))
	if g.searchCaret == 0 {
		return
	}
	cut := g.searchCaret
	if word {
		for cut > 0 && g.query[cut-1] == ' ' {
			cut--
		}
		for cut > 0 && g.query[cut-1] != ' ' {
			_, n := utf8.DecodeLastRuneInString(g.query[:cut])
			cut -= n
		}
	} else {
		_, n := utf8.DecodeLastRuneInString(g.query[:cut])
		cut -= n
	}
	g.query = g.query[:cut] + g.query[g.searchCaret:]
	g.searchCaret = cut
	g.rebuildShown()
}

func (g *gui) searchDelete() {
	g.searchCaret = max(0, min(g.searchCaret, len(g.query)))
	if g.searchCaret == len(g.query) {
		return
	}
	_, n := utf8.DecodeRuneInString(g.query[g.searchCaret:])
	g.query = g.query[:g.searchCaret] + g.query[g.searchCaret+n:]
	g.rebuildShown()
}

// drawSearch draws the search box and handles clicks on it. The view owns its
// text and caret, so DemiGlass focus traversal cannot take the keyboard away.
func (g *gui) drawSearch(c *ui.Canvas, inner ui.Rect) {
	th := c.Theme()
	r := ui.Rect{X: inner.X, Y: inner.Y, W: inner.W, H: c.RowHeight()}
	g.searchRect = r
	border := th.Line
	if g.searchActive {
		border = th.Accent
	}
	c.Outline(r, c.Px(6), 1, border, th.Field)

	pad := c.Px(10)
	innerW := max(r.W-2*pad, 0)
	lh := c.LineHeight(13, false)
	ty := r.Y + (r.H-lh)/2
	c.PushClip(ui.Rect{X: r.X + pad, Y: r.Y, W: innerW, H: r.H})
	if g.query == "" {
		c.Text(c.Ellipsize("Search stations…  (/ to focus)", innerW, 13, false), r.X+pad, ty, 13, false, th.Faint)
		if g.searchActive {
			c.Fill(ui.Rect{X: r.X + pad, Y: ty, W: max(1, c.Px(1)), H: lh}, th.Accent)
		}
	} else {
		g.searchCaret = max(0, min(g.searchCaret, len(g.query)))
		before := c.TextWidth(g.query[:g.searchCaret], 13, false)
		shift := int32(0)
		if g.searchActive {
			shift = max(0, before-innerW)
		}
		tx := r.X + pad - shift
		c.Text(g.query, tx, ty, 13, false, th.Text)
		if g.searchActive {
			c.Fill(ui.Rect{X: tx + before, Y: ty, W: max(1, c.Px(1)), H: lh}, th.Accent)
		}
	}
	c.PopClip()
	c.OnClick(r, func(bool) { g.activateSearch() })
	c.Tooltip(r, "Find a station (/ to focus, Esc to clear)")
}

// --- Drawing ----------------------------------------------------------------

func (g *gui) buttonWidth(c *ui.Canvas, label string) int32 {
	w := c.TextWidth(label, 13, false) + c.Px(24)
	return max(w, c.Px(72))
}

func drawFrame(c *ui.Canvas, r ui.Rect, border, fill ui.RGBA) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	c.Fill(r, fill)
	c.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, border)
	c.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, border)
	c.Fill(ui.Rect{X: r.X, Y: r.Y, W: 1, H: r.H}, border)
	c.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y, W: 1, H: r.H}, border)
}

func stationAccent(st stations.Station, fallback ui.RGBA) ui.RGBA {
	if theme.IsHex(st.Accent) {
		return rgba(st.Accent)
	}
	return fallback
}

func (g *gui) drawHeader(c *ui.Canvas, r ui.Rect) {
	th := c.Theme()
	c.Fill(r, th.Bar)
	c.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, th.Line)

	pad := c.Px(18)
	x := r.X + pad
	lh := c.LineHeight(18, true)
	x += c.Text("Mangoamp", x, r.Y+(r.H-lh)/2, 18, true, th.Accent) + c.Px(8)
	vh := c.LineHeight(12, false)
	c.Text("v"+g.version, x, r.Y+(r.H-vh)/2, 12, false, th.Muted)

	type headerButton struct {
		label, tip string
		style      int
		fn         func()
	}
	btns := []headerButton{
		{"Browser", "Show or hide the music browser (b)", ui.ButtonNormal, g.toggleSidebar},
		{"Theme", "Cycle colour theme (t / T)", ui.ButtonNormal, func() { g.cycleTheme(1) }},
		{"Keys", "Keys (?)", ui.ButtonNormal, g.showHelp},
	}
	if g.sidebarShown {
		btns[0].style = ui.ButtonOn
	}
	h := c.RowHeight()
	by := r.Y + (r.H-h)/2
	gap := c.Px(8)
	bx := r.X + r.W - pad
	for i := len(btns) - 1; i >= 0; i-- {
		w := g.buttonWidth(c, btns[i].label)
		bx -= w
		if bx < x {
			break
		}
		rect := ui.Rect{X: bx, Y: by, W: w, H: h}
		c.Button(btns[i].label, bx, by, btns[i].style, btns[i].fn)
		c.Tooltip(rect, btns[i].tip)
		bx -= gap
	}
}

func (g *gui) drawSidebar(c *ui.Canvas, r ui.Rect) {
	th := c.Theme()
	c.Fill(r, th.Bar)
	pad := c.Px(10)
	inner := ui.Rect{X: r.X + pad, Y: r.Y + c.Px(10), W: r.W - 2*pad, H: r.H - c.Px(20)}
	if inner.W < c.Px(100) || inner.H < c.Px(80) {
		g.stRect = ui.Rect{}
		return
	}

	g.drawSearch(c, inner)
	fh := c.RowHeight()
	y := inner.Y + fh + c.Px(10)
	order := "organized"
	if g.browserRandom {
		order = "random"
	}
	info := fmt.Sprintf("MUSIC · %s · %d", order, len(g.shown))
	c.Text(info, inner.X+c.Px(2), y, 11, true, th.Muted)
	y += c.LineHeight(11, true) + c.Px(8)

	listR := ui.Rect{X: inner.X, Y: y, W: inner.W, H: inner.Y + inner.H - y}
	if listR.H < 0 {
		listR.H = 0
	}
	g.stRect = listR
	if listR.W < 4 || listR.H < 4 {
		return
	}
	border := th.Line
	if g.focus == focusStations {
		border = th.Accent
	}
	drawFrame(c, listR, border, th.Surface)
	inside := ui.Rect{X: listR.X + 1, Y: listR.Y + 1, W: listR.W - 2, H: listR.H - 2}
	rowH := c.Px(52)
	g.stRowH = rowH
	g.stPageRows = max(1, int(inside.H/rowH))
	maxTop := max(0, len(g.shown)-g.stPageRows)
	if g.revealStation {
		// The page height is known only after the first layout, so reveal
		// the starting station here rather than before the window opens.
		g.revealStation = false
		if pos := g.shownPos(g.selected); pos >= 0 {
			if pos < g.stTop {
				g.stTop = pos
			}
			if pos >= g.stTop+g.stPageRows {
				g.stTop = pos - g.stPageRows + 1
			}
		}
	}
	g.stTop = max(0, min(g.stTop, maxTop))

	c.PushClip(inside)
	if len(g.shown) == 0 {
		c.Text(c.Ellipsize("No stations match your search.", inside.W-c.Px(16), 13, false),
			inside.X+c.Px(8), inside.Y+c.Px(18), 13, false, th.Muted)
	} else {
		for j := 0; j < g.stPageRows; j++ {
			pos := g.stTop + j
			if pos >= len(g.shown) {
				break
			}
			idx := g.shown[pos]
			st := g.stations[idx]
			row := ui.Rect{X: inside.X, Y: inside.Y + int32(j)*rowH, W: inside.W, H: rowH}
			selected := idx == g.selected
			switch {
			case selected:
				c.Fill(row, th.Selection)
			case c.Hovered(row):
				c.Fill(row, th.SurfaceHover)
			}
			id := idx
			c.OnClick(row, func(double bool) { g.clickStation(id) })
			c.Tooltip(row, st.Description)

			cy := row.Y + rowH/2
			dr := c.Px(4)
			c.Round(ui.Rect{X: row.X + c.Px(12), Y: cy - dr, W: 2 * dr, H: 2 * dr}, dr, stationAccent(st, th.Accent))

			right := row.X + row.W - c.Px(12)
			if g.cfg.IsFavorite(st.Slug) {
				drawDiamond(c, right-c.Px(5), cy, c.Px(5), th.Accent)
				right -= c.Px(18)
			}
			if g.playingIdx == idx {
				col := rgba(g.currentPal().live)
				if g.paused {
					col = th.Faint
				}
				drawEqualizer(c, right-c.Px(10), cy, c.Px(10), col, g.paused)
				right -= c.Px(26)
			}

			tx := row.X + c.Px(28)
			nameW := max(right-tx, c.Px(40))
			ny := row.Y + (rowH-c.LineHeight(13, true))/2 - c.Px(8)
			c.Text(c.Ellipsize(st.Name, nameW, 13, true), tx, ny, 13, true, th.Text)
			gy := ny + c.LineHeight(13, true) + c.Px(2)
			c.Text(c.Ellipsize(st.Genre, nameW, 11, false), tx, gy, 11, false, th.Muted)
		}
	}
	c.PopClip()
}

func (g *gui) drawMain(c *ui.Canvas, r ui.Rect) {
	th := c.Theme()
	p := g.currentPal()
	c.Fill(r, th.Background)
	padX := c.Px(24)
	padY := c.Px(16)
	inner := ui.Rect{X: r.X + padX, Y: r.Y + padY, W: r.W - 2*padX, H: r.H - 2*padY}
	if inner.W < c.Px(120) || inner.H < c.Px(120) {
		return
	}

	feat := g.featured()
	has := feat >= 0
	name, genre, desc := "Pick a station", "", "Choose a channel on the left to start listening."
	if has {
		st := g.stations[feat]
		name, genre, desc = st.Name, st.Genre, st.Description
	}

	title := "Mangoamp"
	if has {
		title = name + " · Mangoamp"
	}
	if title != g.windowTitle {
		g.windowTitle = title
		g.app.SetTitle(title)
	}

	x := inner.X
	y := inner.Y

	// Air badge on the right.
	airText, airCol := "STANDBY", th.Faint
	if g.playingIdx >= 0 {
		if g.paused {
			airText, airCol = "PAUSED", th.Faint
		} else {
			airText, airCol = "ON AIR", rgba(p.live)
		}
	}
	airW := c.TextWidth(airText, 13, true)
	airX := inner.X + inner.W - airW
	c.Text(airText, airX, y+c.Px(6), 13, true, airCol)
	if g.playingIdx >= 0 && g.bitrate > 0 {
		c.Text(fmt.Sprintf("%d kbps", g.bitrate), airX, y+c.Px(6)+c.LineHeight(13, true)+c.Px(2), 11, false, th.Muted)
	}
	textW := max(inner.W-airW-c.Px(24), c.Px(80))

	c.Text(c.Ellipsize(name, textW, 26, true), x, y, 26, true, rgba(p.accent))
	y += c.LineHeight(26, true) + c.Px(2)
	if genre != "" {
		c.Text(c.Ellipsize(genre, textW, 13, true), x, y, 13, true, rgba(p.second))
		y += c.LineHeight(13, true) + c.Px(3)
	}
	if desc != "" {
		lines := c.Wrap(desc, textW, 12)
		if len(lines) > 2 {
			lines = lines[:2]
		}
		for _, ln := range lines {
			c.Text(ln, x, y, 12, false, rgba(p.desc))
			y += c.LineHeight(12, false)
		}
	}
	y += c.Px(8)

	// Now playing line.
	nowH := c.LineHeight(15, true)
	if g.playingIdx >= 0 {
		nowLine := "Now playing · Live radio · waiting for the song title…"
		if g.paused {
			nowLine = "Paused · waiting for the song title…"
		}
		if t := strings.TrimSpace(g.nowTitle); t != "" {
			if g.paused {
				nowLine = "Paused · " + t
			} else {
				nowLine = "Now playing · " + t
			}
		}
		c.Text(c.Ellipsize(nowLine, inner.W, 15, true), x, y, 15, true, rgba(p.selectedF))
	}
	y += nowH + c.Px(8)

	// Visualizer.
	vizH := c.Px(96)
	if y+vizH+c.Px(20) > inner.Y+inner.H {
		vizH = max(c.Px(24), inner.Y+inner.H-y-c.Px(20))
	}
	g.drawVisualizer(c, ui.Rect{X: x, Y: y, W: inner.W, H: vizH})
	y += vizH + c.Px(10)

	// Transport and volume controls.
	y = g.drawControls(c, inner, x, y)
	y += c.Px(10)
	if y < inner.Y+inner.H {
		c.Fill(ui.Rect{X: inner.X, Y: y, W: inner.W, H: 1}, th.Line)
		y += c.Px(10)
	}

	g.drawTracks(c, inner, x, y)
}

func (g *gui) drawControls(c *ui.Canvas, inner ui.Rect, x, y int32) int32 {
	th := c.Theme()
	h := c.RowHeight()
	playing := g.playingIdx >= 0
	paused := g.paused

	playLabel, playIcon := "Play", iconPlay
	if playing {
		if paused {
			playLabel, playIcon = "Resume", iconPlay
		} else {
			playLabel, playIcon = "Pause", iconPause
		}
	}

	cx := x
	cx += g.drawIconButton(c, cx, y, h, iconPrev, "", false, true, "Previous station ([)", func() { g.stepStation(-1) }) + c.Px(6)
	playW := h + c.Px(56)
	cx += g.drawIconButton(c, cx, y, playW, playIcon, playLabel, true, true, "Play or pause (space)", g.togglePlayPause) + c.Px(6)
	cx += g.drawIconButton(c, cx, y, h, iconStop, "", false, playing, "Stop the stream (s)", g.stopPlayback) + c.Px(6)
	cx += g.drawIconButton(c, cx, y, h, iconNext, "", false, true, "Next station (])", func() { g.stepStation(1) }) + c.Px(10)
	elapsed := "--:--"
	if playing {
		elapsed = formatElapsed(g.elapsed())
	}
	c.Text(elapsed, cx, y+(h-c.LineHeight(12, false))/2, 12, false, th.Muted)
	cx += c.TextWidth(elapsed, 12, false)

	favLabel, favStyle := "Pick", ui.ButtonNormal
	var favFn func()
	if g.selected >= 0 && g.selected < len(g.stations) {
		if g.cfg.IsFavorite(g.stations[g.selected].Slug) {
			favLabel, favStyle = "Picked", ui.ButtonOn
		}
		favFn = g.toggleFavorite
	}
	muteLabel, muteStyle := "Mute", ui.ButtonNormal
	if g.cfg.Muted {
		muteLabel, muteStyle = "Muted", ui.ButtonOn
	}
	volText := fmt.Sprintf("%d%%", g.cfg.Volume)
	if g.cfg.Muted {
		volText = "MUTE"
	}

	favW := g.buttonWidth(c, favLabel)
	muteW := g.buttonWidth(c, muteLabel)
	sliderW := c.Px(150)
	volW := c.TextWidth(volText, 12, false)
	gap := c.Px(8)
	groupW := favW + gap + muteW + gap + sliderW + gap + volW

	drawRight := func(gx, gy int32) {
		bx := gx
		c.Button(favLabel, bx, gy, favStyle, favFn)
		c.Tooltip(ui.Rect{X: bx, Y: gy, W: favW, H: h}, "Favorite the selected station (f)")
		bx += favW + gap
		c.Button(muteLabel, bx, gy, muteStyle, g.toggleMute)
		c.Tooltip(ui.Rect{X: bx, Y: gy, W: muteW, H: h}, "Mute or unmute (m)")
		bx += muteW + gap
		g.slider.Value = float64(g.cfg.Volume)
		g.slider.Draw(c, bx, gy, sliderW)
		c.Tooltip(ui.Rect{X: bx, Y: gy, W: sliderW, H: h}, "Volume (0-100) · - and + keys")
		bx += sliderW + gap
		c.Text(volText, bx, gy+(h-c.LineHeight(12, false))/2, 12, false, th.Muted)
	}

	if inner.W >= c.Px(680) && cx+gap+groupW <= inner.X+inner.W {
		drawRight(inner.X+inner.W-groupW, y)
		return y + h
	}
	drawRight(x, y+h+gap)
	return y + 2*h + gap
}

func (g *gui) drawIconButton(c *ui.Canvas, x, y, w int32, kind int, label string, accent, enabled bool, tip string, fn func()) int32 {
	th := c.Theme()
	p := g.currentPal()
	h := c.RowHeight()
	if w <= 0 {
		w = h
	}
	rect := ui.Rect{X: x, Y: y, W: w, H: h}
	var bg, tc ui.RGBA
	if accent {
		bg, tc = rgba(p.accent), th.Background
		if !enabled {
			bg, tc = th.Button, th.Faint
		} else if c.Hovered(rect) {
			bg = rgba(p.accHover)
		}
	} else {
		bg, tc = th.Button, th.Text
		if !enabled {
			bg, tc = th.Surface, th.Faint
		} else if c.Hovered(rect) {
			bg = th.Highlight
		}
	}
	c.Round(rect, c.Px(6), bg)
	iw, ih := c.Px(12), c.Px(12)
	if label == "" {
		drawIcon(c, kind, x+(w-iw)/2, y+(h-ih)/2, iw, ih, tc)
	} else {
		ix := x + c.Px(14)
		drawIcon(c, kind, ix, y+(h-ih)/2, iw, ih, tc)
		lh := c.LineHeight(13, true)
		c.Text(label, ix+iw+c.Px(8), y+(h-lh)/2, 13, true, tc)
	}
	c.Tooltip(rect, tip)
	if enabled && fn != nil {
		c.OnClick(rect, func(bool) { fn() })
	}
	return w
}

func (g *gui) drawTracks(c *ui.Canvas, inner ui.Rect, x, y int32) {
	th := c.Theme()
	p := g.currentPal()
	feat := g.featured()
	var entries []config.HistoryEntry
	slug, name := "", ""
	if feat >= 0 {
		st := g.stations[feat]
		slug, name = st.Slug, st.Name
		entries = g.history.Tracks(slug, metaHistoryMax)
	}
	if slug != g.tracksSlug {
		g.tracksSlug = slug
		g.trackSel = -1
		g.trTop = 0
	}
	g.tracks = entries
	if g.trackSel >= len(entries) {
		g.trackSel = len(entries) - 1
	}

	heading := "RECENT TRACKS"
	if feat >= 0 {
		heading = fmt.Sprintf("RECENT TRACKS · %s (%d)", strings.ToUpper(name), len(entries))
	}
	c.Text(c.Ellipsize(heading, inner.W, 11, true), x, y, 11, true, th.Muted)
	y += c.LineHeight(11, true) + c.Px(6)

	listR := ui.Rect{X: inner.X, Y: y, W: inner.W, H: inner.Y + inner.H - y}
	if listR.H < c.Px(40) {
		listR.H = 0
	}
	g.trRect = listR
	if listR.W < 4 || listR.H < 4 {
		return
	}
	border := th.Line
	if g.focus == focusTracks {
		border = th.Accent
	}
	drawFrame(c, listR, border, th.Surface)
	inside := ui.Rect{X: listR.X + 1, Y: listR.Y + 1, W: listR.W - 2, H: listR.H - 2}
	rowH := c.Px(30)
	g.trRowH = rowH
	g.trPageRows = max(1, int(inside.H/rowH))
	maxTop := max(0, len(entries)-g.trPageRows)
	g.trTop = max(0, min(g.trTop, maxTop))

	c.PushClip(inside)
	if feat < 0 || len(entries) == 0 {
		msg := "Choose a station to see its recent songs."
		if feat >= 0 {
			msg = "No songs heard yet — tune in and the titles will land here."
		}
		ly := inside.Y + c.Px(10)
		for _, ln := range c.Wrap(msg, inside.W-c.Px(20), 13) {
			c.Text(ln, inside.X+c.Px(10), ly, 13, false, th.Muted)
			ly += c.LineHeight(13, false)
		}
	} else {
		for j := 0; j < g.trPageRows; j++ {
			pos := g.trTop + j
			if pos >= len(entries) {
				break
			}
			e := entries[pos]
			row := ui.Rect{X: inside.X, Y: inside.Y + int32(j)*rowH, W: inside.W, H: rowH}
			switch {
			case pos == g.trackSel:
				c.Fill(row, th.Selection)
			case c.Hovered(row):
				c.Fill(row, th.SurfaceHover)
			}
			posCopy := pos
			c.OnClick(row, func(double bool) {
				g.trackSel = posCopy
				g.focus = focusTracks
				g.setStatus("Live radio · this list is what already played", false)
			})
			c.Tooltip(row, e.Title)

			starR := c.Px(24)
			starRect := ui.Rect{X: row.X + row.W - starR - c.Px(4), Y: row.Y + (rowH-starR)/2, W: starR, H: starR}
			timeW := c.TextWidth("00:00", 11, false)
			titleW := max(starRect.X-(row.X+c.Px(10))-timeW-c.Px(10), c.Px(30))
			c.Text(c.Ellipsize(e.Title, titleW, 13, false), row.X+c.Px(10), row.Y+(rowH-c.LineHeight(13, false))/2, 13, false, th.Text)
			ts := "--:--"
			if !e.At.IsZero() {
				ts = e.At.Local().Format("15:04")
			}
			c.Text(ts, starRect.X-timeW-c.Px(6), row.Y+(rowH-c.LineHeight(11, false))/2, 11, false, th.Muted)

			if c.Hovered(starRect) {
				c.Fill(starRect, th.Highlight)
			}
			if g.cfg.IsTrackFavorite(trackKey(e.Title)) {
				drawDiamond(c, starRect.X+starR/2, starRect.Y+starR/2, starR/3, rgba(p.accent))
			} else {
				drawDiamondOutline(c, starRect.X+starR/2, starRect.Y+starR/2, starR/3, th.Faint)
			}
			titleCopy := e.Title
			c.OnClick(starRect, func(double bool) { g.toggleTrackFavorite(titleCopy) })
			c.Tooltip(starRect, "Pick or unpick this song (f)")
		}
	}
	c.PopClip()
}

func drawIcon(c *ui.Canvas, kind int, x, y, w, h int32, col ui.RGBA) {
	switch kind {
	case iconPlay:
		triRight(c, x+w/8, y, int32(float64(w)*0.78), h, col)
	case iconPause:
		bw := max(int32(1), w/4)
		c.Fill(ui.Rect{X: x + w/6, Y: y, W: bw, H: h}, col)
		c.Fill(ui.Rect{X: x + w - w/6 - bw, Y: y, W: bw, H: h}, col)
	case iconStop:
		s := min(w, h) - w/6
		c.Fill(ui.Rect{X: x + (w-s)/2, Y: y + (h-s)/2, W: s, H: s}, col)
	case iconPrev:
		tw := int32(float64(w) * 0.42)
		triLeft(c, x, y, tw, h, col)
		triLeft(c, x+tw+w/10, y, tw, h, col)
	case iconNext:
		tw := int32(float64(w) * 0.42)
		triRight(c, x+w/10, y, tw, h, col)
		triRight(c, x+w/10+tw+w/10, y, tw, h, col)
	}
}

func triRight(c *ui.Canvas, x, y, w, h int32, col ui.RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	for i := int32(0); i < w; i++ {
		hh := max(int32(float64(h)*float64(i+1)/float64(w)), 1)
		c.Fill(ui.Rect{X: x + i, Y: y + (h-hh)/2, W: 1, H: hh}, col)
	}
}

func triLeft(c *ui.Canvas, x, y, w, h int32, col ui.RGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	for i := int32(0); i < w; i++ {
		hh := max(int32(float64(h)*float64(w-i)/float64(w)), 1)
		c.Fill(ui.Rect{X: x + i, Y: y + (h-hh)/2, W: 1, H: hh}, col)
	}
}

func drawDiamond(c *ui.Canvas, cx, cy, r int32, col ui.RGBA) {
	for dy := -r; dy <= r; dy++ {
		half := r - abs32(dy)
		c.Fill(ui.Rect{X: cx - half, Y: cy + dy, W: 2*half + 1, H: 1}, col)
	}
}

func drawDiamondOutline(c *ui.Canvas, cx, cy, r int32, col ui.RGBA) {
	for dy := -r; dy <= r; dy++ {
		half := r - abs32(dy)
		c.Fill(ui.Rect{X: cx - half, Y: cy + dy, W: 1, H: 1}, col)
		c.Fill(ui.Rect{X: cx + half, Y: cy + dy, W: 1, H: 1}, col)
	}
}

func drawEqualizer(c *ui.Canvas, x, cy, size int32, col ui.RGBA, paused bool) {
	bw := max(int32(1), size/4)
	if paused {
		c.Fill(ui.Rect{X: x, Y: cy - size/2, W: bw, H: size}, col)
		c.Fill(ui.Rect{X: x + size - bw, Y: cy - size/2, W: bw, H: size}, col)
		return
	}
	heights := [3]float64{0.45, 1.0, 0.65}
	gap := max(int32(1), size/10)
	for i := 0; i < 3; i++ {
		h := max(int32(float64(size)*heights[i]), 2)
		c.Fill(ui.Rect{X: x + int32(i)*(bw+gap), Y: cy - h/2, W: bw, H: h}, col)
	}
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// --- Actions ----------------------------------------------------------------

func (g *gui) pointIn(x, y int32, r ui.Rect) bool {
	return r.W > 0 && r.H > 0 && x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

func (g *gui) currentSlug() string {
	if g.themeIdx < 0 || g.themeIdx >= len(g.themes) {
		return theme.DefaultSlug
	}
	return g.themes[g.themeIdx].Slug
}

func (g *gui) wallpaperActive() bool {
	return g.themes.IsWallpaper(g.currentSlug())
}

func (g *gui) resolvePalette(dark bool) palette {
	var wall *theme.Palette
	if g.wallpaperActive() && g.wallpaper != nil {
		p := g.wallpaper.Palette
		wall = &p
	}
	return resolvePalette(g.themes, g.currentSlug(), dark, wall)
}

// currentPal is the palette for the mode currently shown.
func (g *gui) currentPal() palette {
	if g.dark {
		return g.palDark
	}
	return g.palLight
}

func (g *gui) applyTheme() {
	g.palDark = g.resolvePalette(true)
	g.palLight = g.resolvePalette(false)
	g.vizDark = vizRGBA(g.palDark)
	g.vizLight = vizRGBA(g.palLight)
	g.dark = g.osDark
	g.app.SetTheme(uiTheme(g.currentPal()))
}

// setOSDark applies a light or dark mode change from the desktop.
func (g *gui) setOSDark(dark bool) {
	if g.osDark == dark {
		return
	}
	g.osDark = dark
	g.applyTheme()
	mode := "light"
	if dark {
		mode = "dark"
	}
	g.setStatus("Mode · "+mode+" mode", false)
}

func (g *gui) cycleTheme(dir int) {
	n := len(g.themes)
	if n == 0 {
		return
	}
	g.themeIdx = ((g.themeIdx+dir)%n + n) % n
	slug := g.currentSlug()
	if slug == theme.DefaultSlug {
		g.cfg.Theme = ""
	} else {
		g.cfg.Theme = slug
	}
	g.saveConfig()
	g.applyTheme()
	if g.wallpaperActive() {
		g.wallpaperChecked = time.Now()
		g.refreshWallpaper(true)
	}
	p := g.currentPal()
	mode := "light"
	if p.dark {
		mode = "dark"
	}
	g.setStatus(fmt.Sprintf("Theme · %s · %s mode", p.name, mode), false)
}

// refreshWallpaper reads the desktop background off the UI thread and applies
// its palette when the wallpaper theme is active.
func (g *gui) refreshWallpaper(announce bool) {
	if announce {
		g.wallpaperAnnounce = true
	}
	if g.wallpaperLoading {
		return
	}
	g.wallpaperLoading = true
	pinned := g.themes.WallpaperFor(g.currentSlug())
	known := g.wallpaperKey
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		w, err := theme.LoadWallpaper(ctx, theme.SystemDetector(), pinned, known)
		g.app.Post(func() { g.wallpaperResult(w, err) })
	}()
}

func (g *gui) wallpaperResult(w theme.Wallpaper, err error) {
	g.wallpaperLoading = false
	announce := g.wallpaperAnnounce
	g.wallpaperAnnounce = false
	if err != nil {
		if errors.Is(err, theme.ErrUnchanged) {
			return
		}
		if announce || !g.wallpaperWarned {
			g.wallpaperWarned = true
			if errors.Is(err, theme.ErrNoWallpaper) {
				g.setStatus("Wallpaper not found · set MANGOAMP_WALLPAPER=/path/to/image", true)
			} else {
				g.setStatus("Wallpaper: "+shortErr(err), true)
			}
		}
		return
	}
	changed := g.wallpaperKey != w.Key
	active := g.wallpaperActive()
	g.wallpaper = &w
	g.wallpaperKey = w.Key
	if active && changed {
		g.applyTheme()
	}
	if announce || (active && changed && !w.Cached) {
		mode := "light"
		if g.dark {
			mode = "dark"
		}
		g.setStatus(fmt.Sprintf("Wallpaper · %s · %s mode", w.Source, mode), false)
	}
}

func (g *gui) setStatus(msg string, isErr bool) {
	g.status = msg
	g.statusErr = isErr
	g.statusUntil = time.Now().Add(noticeLifetime)
}

func (g *gui) idleLine() string {
	secs := time.Now().Unix()
	tag := taglines[int(secs/12)%len(taglines)]
	backend := g.backend
	if backend == "" {
		backend = "no audio player"
	}
	return fmt.Sprintf("%s · %s · ? keys", tag, backend)
}

func (g *gui) statusText() string {
	if g.status != "" && time.Now().Before(g.statusUntil) {
		return g.status
	}
	if g.backendErr != nil {
		return shortErr(g.backendErr)
	}
	return g.idleLine()
}

func (g *gui) saveConfig() {
	if err := config.Save(g.cfg); err != nil {
		g.setStatus("config: "+shortErr(err), true)
	}
}

func (g *gui) rebuildShown() {
	n := len(g.stations)
	var order []int
	if g.browserRandom {
		valid := len(g.browserOrder) == n
		if valid {
			seen := make([]bool, n)
			for _, i := range g.browserOrder {
				if i < 0 || i >= n || seen[i] {
					valid = false
					break
				}
				seen[i] = true
			}
		}
		if !valid {
			g.browserOrder = rand.Perm(n)
		}
		order = g.browserOrder
	} else {
		order = make([]int, n)
		for i := range order {
			order[i] = i
		}
		// Organized: genre, then name, then slug, all case-insensitive.
		sortIndices(order, func(a, b int) bool {
			sa, sb := g.stations[a], g.stations[b]
			ga, gb := strings.ToLower(sa.Genre), strings.ToLower(sb.Genre)
			if ga != gb {
				return ga < gb
			}
			na, nb := strings.ToLower(sa.Name), strings.ToLower(sb.Name)
			if na != nb {
				return na < nb
			}
			return sa.Slug < sb.Slug
		})
	}
	q := strings.ToLower(strings.TrimSpace(g.query))
	shown := make([]int, 0, n)
	for _, i := range order {
		s := g.stations[i]
		if q != "" {
			hay := strings.ToLower(s.Name + " " + s.Genre + " " + s.Tag + " " + s.Description + " " + s.Slug)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		shown = append(shown, i)
	}
	g.shown = shown
	if g.stTop > max(0, len(shown)-g.stPageRows) {
		g.stTop = max(0, len(shown)-g.stPageRows)
	}
	g.ensureStationVisible()
}

// sortIndices sorts the indices with a simple insertion sort, keeping the
// first order stable and avoiding an allocation per comparison.
func sortIndices(a []int, less func(x, y int) bool) {
	for i := 1; i < len(a); i++ {
		v := a[i]
		j := i - 1
		for ; j >= 0 && less(v, a[j]); j-- {
			a[j+1] = a[j]
		}
		a[j+1] = v
	}
}

func (g *gui) shownPos(idx int) int {
	for i, v := range g.shown {
		if v == idx {
			return i
		}
	}
	return -1
}

func (g *gui) ensureStationVisible() {
	pos := g.shownPos(g.selected)
	if pos < 0 || g.stPageRows <= 0 {
		return
	}
	if pos < g.stTop {
		g.stTop = pos
	}
	if pos >= g.stTop+g.stPageRows {
		g.stTop = pos - g.stPageRows + 1
	}
	g.stTop = max(0, g.stTop)
}

func (g *gui) ensureTrackVisible() {
	if g.trackSel < 0 || g.trPageRows <= 0 {
		return
	}
	if g.trackSel < g.trTop {
		g.trTop = g.trackSel
	}
	if g.trackSel >= g.trTop+g.trPageRows {
		g.trTop = g.trackSel - g.trPageRows + 1
	}
	g.trTop = max(0, g.trTop)
}

func (g *gui) featured() int {
	if g.playingIdx >= 0 && g.playingIdx < len(g.stations) {
		return g.playingIdx
	}
	if g.selected >= 0 && g.selected < len(g.stations) {
		return g.selected
	}
	return -1
}

func (g *gui) stationIndex(slug string) int {
	for i, s := range g.stations {
		if strings.EqualFold(s.Slug, slug) {
			return i
		}
	}
	return -1
}

func (g *gui) effVol() int {
	if g.cfg.Muted {
		return 0
	}
	return g.cfg.Volume
}

func (g *gui) elapsed() time.Duration {
	if g.playingIdx < 0 || g.startedAt.IsZero() {
		return 0
	}
	d := time.Since(g.startedAt) - g.pausedTotal
	if g.paused && !g.pausedAt.IsZero() {
		d -= time.Since(g.pausedAt)
	}
	return max(d, 0)
}

func formatElapsed(d time.Duration) string {
	secs := int(d.Seconds())
	return fmt.Sprintf("%02d:%02d", secs/60, secs%60)
}

func trackKey(title string) string {
	return strings.Join(strings.Fields(strings.ToLower(title)), " ")
}

func shortErr(err error) string {
	if err == nil {
		return ""
	}
	s := strings.ReplaceAll(err.Error(), "\n", " ")
	r := []rune(s)
	if len(r) > 110 {
		s = string(r[:107]) + "…"
	}
	return s
}

// --- Station actions --------------------------------------------------------

func (g *gui) clickStation(idx int) {
	if idx < 0 || idx >= len(g.stations) {
		return
	}
	if g.selected == idx && g.playingIdx == idx {
		g.activateStation(idx)
		return
	}
	g.selected = idx
	g.ensureStationVisible()
	g.activateStation(idx)
}

func (g *gui) activateStation(idx int) {
	if idx < 0 || idx >= len(g.stations) {
		return
	}
	if g.playingIdx == idx && g.player != nil && g.player.Running() {
		g.togglePlayPause()
		return
	}
	g.selected = idx
	g.playStation(idx)
}

func (g *gui) playStation(idx int) {
	if idx < 0 || idx >= len(g.stations) {
		return
	}
	st := g.stations[idx]
	g.stopAudioOnly()

	g.selected = idx
	g.playingIdx = idx
	g.paused = false
	g.startedAt = time.Now()
	g.pausedAt = time.Time{}
	g.pausedTotal = 0
	g.pauseFrame = 0
	g.nowTitle = ""
	g.bitrate = 0
	g.cfg.LastStation = st.Slug

	if g.backendErr != nil || g.player == nil || g.player.Backend() == "" {
		g.playingIdx = -1
		g.setStatus(shortErr(g.backendErr), true)
		g.setTickRate(g.currentTickRate())
		return
	}

	gen := g.playGen
	vol := g.effVol()
	err := g.player.Start(st.Stream, vol, func(err error) {
		g.app.Post(func() { g.playerExited(gen, err) })
	})
	if err != nil {
		g.playingIdx = -1
		g.paused = false
		g.cancelMetadata()
		g.setStatus(shortErr(err), true)
		g.setTickRate(g.currentTickRate())
		return
	}
	g.runningVol = vol
	g.startMetadata(st)
	g.saveConfig()
	g.setStatus(fmt.Sprintf("On air · %s · %d%% volume", st.Name, g.effVol()), false)
	g.ensureStationVisible()
	g.setTickRate(g.currentTickRate())
}

func (g *gui) restartAudio() {
	if g.playingIdx < 0 || g.backendErr != nil || g.player == nil {
		return
	}
	st := g.stations[g.playingIdx]
	g.stopProcessOnly()
	gen := g.playGen
	vol := g.effVol()
	err := g.player.Start(st.Stream, vol, func(err error) {
		g.app.Post(func() { g.playerExited(gen, err) })
	})
	if err != nil {
		g.playingIdx = -1
		g.paused = false
		g.cancelMetadata()
		g.nowTitle = ""
		g.bitrate = 0
		g.setStatus(shortErr(err), true)
		g.setTickRate(g.currentTickRate())
		return
	}
	g.runningVol = vol
}

func (g *gui) stopProcessOnly() {
	g.playGen++
	if g.player != nil {
		g.player.Stop()
	}
}

func (g *gui) stopAudioOnly() {
	g.cancelMetadata()
	g.stopProcessOnly()
}

func (g *gui) stopPlayback() {
	was := g.playingIdx >= 0
	g.stopAudioOnly()
	g.playingIdx = -1
	g.paused = false
	g.startedAt = time.Time{}
	g.pausedAt = time.Time{}
	g.pausedTotal = 0
	g.nowTitle = ""
	g.bitrate = 0
	if was {
		g.setStatus("Off the air · pick another ripe channel", false)
	}
	g.setTickRate(g.currentTickRate())
}

func (g *gui) playerExited(gen int, err error) {
	if gen != g.playGen || g.playingIdx < 0 {
		return
	}
	g.playingIdx = -1
	g.paused = false
	g.startedAt = time.Time{}
	g.nowTitle = ""
	g.bitrate = 0
	g.cancelMetadata()
	g.setStatus("The stream ended · pick another ripe channel", false)
	g.setTickRate(g.currentTickRate())
}

func (g *gui) togglePlayPause() {
	if g.playingIdx < 0 {
		idx := g.selected
		if idx < 0 && g.cfg.LastStation != "" {
			idx = g.stationIndex(g.cfg.LastStation)
		}
		if idx < 0 && len(g.stations) > 0 {
			idx = 0
		}
		if idx >= 0 {
			g.playStation(idx)
		}
		return
	}
	if g.paused {
		g.paused = false
		if !g.pausedAt.IsZero() {
			g.pausedTotal += time.Since(g.pausedAt)
			g.pausedAt = time.Time{}
		}
		g.pauseFrame = 0
		if g.runningVol != g.effVol() || g.player == nil || !g.player.Running() || !g.player.Resume() {
			g.restartAudio()
		}
		g.setStatus("Back on the air", false)
		g.setTickRate(g.currentTickRate())
		return
	}
	if g.player != nil && g.player.Pause() {
		g.paused = true
		g.pausedAt = time.Now()
		g.pauseFrame = g.frame
		g.setStatus("Paused · space to resume", false)
		g.setTickRate(g.currentTickRate())
		return
	}
	g.stopPlayback()
	g.setStatus("Pause is unavailable with this audio player", true)
}

func (g *gui) startMetadata(st stations.Station) {
	g.cancelMetadata()
	gen := g.metaGen
	ctx, cancel := context.WithCancel(context.Background())
	g.metaCancel = cancel
	url := st.Stream
	go func() {
		_ = icy.Watch(ctx, url, func(u icy.Update) {
			g.app.Post(func() { g.onMetadata(gen, u) })
		})
	}()
}

func (g *gui) cancelMetadata() {
	if g.metaCancel != nil {
		g.metaCancel()
		g.metaCancel = nil
	}
	g.metaGen++
}

func (g *gui) onMetadata(gen int, u icy.Update) {
	if gen != g.metaGen {
		return
	}
	if u.Bitrate > 0 {
		g.bitrate = u.Bitrate
	}
	if u.Title == "" || u.Title == g.nowTitle {
		return
	}
	g.nowTitle = u.Title
	if g.playingIdx >= 0 && g.playingIdx < len(g.stations) {
		slug := g.stations[g.playingIdx].Slug
		if _, err := g.history.Add(slug, u.Title, time.Now(), metaHistoryMax); err != nil {
			g.setStatus("playlist: "+shortErr(err), true)
		}
	}
}

func (g *gui) setVolume(value int, fromSlider bool) {
	v := min(max(value, 0), 100)
	wasMuted := g.cfg.Muted
	changed := g.cfg.Volume != v || (fromSlider && wasMuted)
	g.cfg.Volume = v
	if fromSlider {
		g.cfg.Muted = false
	}
	if g.slider.Value != float64(v) {
		g.slider.Value = float64(v)
	}
	if !changed {
		return
	}
	eff := g.effVol()
	if g.playingIdx >= 0 && g.player != nil {
		if g.player.SetVolume(eff) {
			g.runningVol = eff
		} else if !g.paused {
			g.restartAudio()
		}
	}
	if fromSlider && wasMuted {
		g.setStatus(fmt.Sprintf("Volume %d%% · unmuted", v), false)
	} else if g.playingIdx >= 0 {
		g.setStatus(fmt.Sprintf("Volume %d%%", v), false)
	}
	// Save after the slider rests for a moment.
	g.volGen++
	gen := g.volGen
	time.AfterFunc(volumeDebounce, func() {
		g.app.Post(func() {
			if g.volGen == gen {
				g.saveConfig()
			}
		})
	})
}

func (g *gui) toggleMute() {
	g.cfg.Muted = !g.cfg.Muted
	g.saveConfig()
	eff := g.effVol()
	if g.playingIdx >= 0 && g.player != nil {
		if g.player.SetVolume(eff) {
			g.runningVol = eff
		} else if !g.paused {
			g.restartAudio()
		}
	}
	if g.cfg.Muted {
		g.setStatus("Muted", false)
	} else {
		g.setStatus(fmt.Sprintf("Volume %d%%", g.cfg.Volume), false)
	}
}

func (g *gui) toggleFavorite() {
	if g.selected < 0 || g.selected >= len(g.stations) {
		return
	}
	st := g.stations[g.selected]
	nowFav := g.cfg.ToggleFavorite(st.Slug)
	g.saveConfig()
	g.focus = focusStations
	if nowFav {
		g.setStatus("Picked "+st.Name, false)
	} else {
		g.setStatus("Unpicked "+st.Name, false)
	}
}

func (g *gui) toggleTrackFavorite(title string) {
	key := trackKey(title)
	if key == "" {
		return
	}
	nowFav := g.cfg.ToggleTrackFavorite(key)
	g.saveConfig()
	if nowFav {
		g.setStatus("Picked "+title, false)
	} else {
		g.setStatus("Unpicked "+title, false)
	}
}

func (g *gui) toggleTrackFavoriteSelected() {
	if g.trackSel >= 0 && g.trackSel < len(g.tracks) {
		g.toggleTrackFavorite(g.tracks[g.trackSel].Title)
	}
}

func (g *gui) toggleSidebar() {
	g.sidebarShown = !g.sidebarShown
	if g.sidebarShown {
		g.setStatus("Music browser shown", false)
	} else {
		g.focus = focusTracks
		g.setStatus("Music browser hidden", false)
	}
}

func (g *gui) cycleFocus(dir int) {
	next := focusTracks
	if g.focus == focusTracks {
		next = focusStations
	}
	if next == focusStations && !g.sidebarShown {
		next = focusTracks
	}
	g.focus = next
	if next == focusStations {
		g.setStatus("Pane · music browser", false)
	} else {
		g.setStatus("Pane · recent tracks", false)
	}
}

func (g *gui) moveSelection(delta int) {
	if g.focus == focusStations {
		if len(g.shown) == 0 {
			return
		}
		pos := g.shownPos(g.selected)
		if pos < 0 {
			pos = 0
		}
		pos = min(max(pos+delta, 0), len(g.shown)-1)
		g.selected = g.shown[pos]
		g.ensureStationVisible()
		return
	}
	if len(g.tracks) == 0 {
		return
	}
	if g.trackSel < 0 {
		g.trackSel = 0
	} else {
		g.trackSel = min(max(g.trackSel+delta, 0), len(g.tracks)-1)
	}
	g.ensureTrackVisible()
}

func (g *gui) focusEdge(end bool) {
	if g.focus == focusStations {
		if len(g.shown) == 0 {
			return
		}
		pos := 0
		if end {
			pos = len(g.shown) - 1
		}
		g.selected = g.shown[pos]
		g.ensureStationVisible()
		return
	}
	if len(g.tracks) == 0 {
		return
	}
	if end {
		g.trackSel = len(g.tracks) - 1
	} else {
		g.trackSel = 0
	}
	g.ensureTrackVisible()
}

func (g *gui) stepStation(delta int) {
	n := len(g.shown)
	if n == 0 {
		return
	}
	pos := g.shownPos(g.selected)
	if pos < 0 {
		pos = 0
	}
	nextPos := ((pos+delta)%n + n) % n
	idx := g.shown[nextPos]
	g.selected = idx
	g.ensureStationVisible()
	if g.playingIdx >= 0 {
		g.playStation(idx)
	}
}

func (g *gui) quickTune(n int) {
	if n < 1 || n > len(g.shown) {
		return
	}
	g.playStation(g.shown[n-1])
}

func (g *gui) randomStation() {
	var pool []int
	if len(g.shown) == 0 {
		pool = make([]int, len(g.stations))
		for i := range pool {
			pool[i] = i
		}
	} else {
		pool = g.shown
	}
	candidates := make([]int, 0, len(pool))
	for _, i := range pool {
		if i != g.playingIdx {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		candidates = pool
	}
	if len(candidates) == 0 {
		return
	}
	next := candidates[rand.IntN(len(candidates))]
	name := g.stations[next].Name
	g.playStation(next)
	g.setStatus("Surprise · "+name, false)
}

func (g *gui) toggleBrowserOrder() {
	g.browserRandom = !g.browserRandom
	if g.browserRandom {
		g.browserOrder = rand.Perm(len(g.stations))
	} else {
		g.browserOrder = nil
	}
	g.rebuildShown()
	if g.browserRandom {
		g.setStatus("Music browser · random order", false)
	} else {
		g.setStatus("Music browser · organized list", false)
	}
}

// --- Lifecycle --------------------------------------------------------------

func (g *gui) currentTickRate() time.Duration {
	if g.playingIdx >= 0 && !g.paused {
		return tickFast
	}
	return tickIdle
}

func (g *gui) setTickRate(d time.Duration) {
	if g.app == nil {
		return
	}
	if g.tickStop != nil && g.tickRate == d {
		return
	}
	if g.tickStop != nil {
		g.tickStop()
		g.tickStop = nil
	}
	g.tickRate = d
	g.tickStop = g.app.Every(d, g.tick)
}

func (g *gui) tick() {
	g.frame++
	now := time.Now()
	if !g.statusUntil.IsZero() && !now.Before(g.statusUntil) {
		g.statusUntil = time.Time{}
	}
	if g.wallpaperActive() && !g.wallpaperLoading && now.Sub(g.wallpaperChecked) >= wallpaperCheck {
		g.wallpaperChecked = now
		g.refreshWallpaper(false)
	}
}

func (g *gui) shutdown() {
	g.cancelMetadata()
	if g.player != nil {
		g.player.Stop()
	}
	g.saveConfig()
}
