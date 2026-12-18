package tui

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"mangoamp/internal/config"
	"mangoamp/internal/icy"
	"mangoamp/internal/player"
	"mangoamp/internal/stations"
	"mangoamp/internal/theme"
)

const (
	tickEvery      = 80 * time.Millisecond  // animation frame while audio plays
	idleTick       = 480 * time.Millisecond // slow clock when nothing moves
	noticeLifetime = 4 * time.Second
	volumeDebounce = 450 * time.Millisecond
)

// Options configures a fresh Mangoamp model.
type Options struct {
	Version    string
	PlayerPref string
	StartSlug  string
	AutoPlay   bool
	Volume     int // used only when VolumeSet is true
	VolumeSet  bool
	Config     config.Config
	Notice     string
	NoticeErr  bool
	// Stations overrides the built-in line-up. Empty means stations.All().
	Stations []stations.Station
	// Themes is the catalog the theme key cycles. Empty means the
	// built-in presets.
	Themes theme.Catalog
	// Theme picks the starting theme for this run only. Empty means the
	// theme remembered in Config.
	Theme string
}

// Model is the Bubble Tea application state.
type Model struct {
	version       string
	all           []stations.Station
	visible       []int
	cursor        int
	offset        int
	filter        string
	filtering     bool
	pane          pane
	playlistBig   bool
	browserShown  bool
	browserRandom bool
	browserOrder  []int
	browseCur     int
	browseOff     int
	showHelp      bool
	width         int
	height        int
	frame         int
	pauseFrame    int
	levels        []float64 // smoothed visualizer columns

	cfg      config.Config
	cfgDirty bool

	player          *player.Player
	backendErr      error
	playing         int // index into all, -1 when off the air
	paused          bool
	volume          int
	muted           bool
	runningVol      int
	startedAt       time.Time
	pausedAt        time.Time
	pausedTotal     time.Duration
	nowPlaying      string
	metaBitrate     int
	metaUnavailable bool
	hist            *config.History
	trackCur        int
	trackOff        int

	notice     string
	noticeErr  bool
	noticeAt   time.Time
	program    *tea.Program
	quitting   bool
	autoPlay   bool
	volGen     int
	playGen    int
	metaGen    int
	metaCancel context.CancelFunc

	themes       theme.Catalog
	themeIdx     int
	wallPal      *theme.Palette // palette of the current wallpaper, if read
	wallPath     string
	wallKey      string // identifies the picture behind wallPal
	wallGen      int    // bumps when the theme changes
	wallErr      string // last wallpaper error shown, to avoid repeats
	wallAnnounce bool   // say which picture was read once it arrives

	termPal      *theme.Palette // palette read from the terminal or GTK theme
	termSource   string
	termName     string
	termGen      int    // bumps when the theme changes
	termErr      string // last terminal palette error shown, to avoid repeats
	termAnnounce bool   // say which terminal palette was read once it arrives
}

type (
	tickMsg         time.Time
	playSelectedMsg struct{}
	playerExitMsg   struct {
		gen int
		err error
	}
	metadataMsg struct {
		gen int
		u   icy.Update
		err error
	}
	volumeCommitMsg struct{ gen int }
	terminalMsg     struct {
		gen    int
		scheme theme.TerminalScheme
		err    error
	}
	terminalTickMsg struct{ gen int }
	quitMsg         struct{}
)

// New builds the initial model.
func New(opts Options) *Model {
	cfg := opts.Config
	all := opts.Stations
	if len(all) == 0 {
		all = stations.All()
	}
	m := &Model{
		version:  opts.Version,
		all:      all,
		cfg:      cfg,
		playing:  -1,
		volume:   cfg.Volume,
		muted:    cfg.Muted,
		width:    100,
		height:   30,
		autoPlay: opts.AutoPlay,
	}
	if opts.VolumeSet {
		m.volume = min(max(opts.Volume, 0), 100)
	}
	hist, histErr := config.LoadHistory(maxTrackHistory)
	m.hist = hist
	if histErr != nil {
		m.setError("could not read playlist: " + shortErr(histErr))
	}

	p, err := player.New(opts.PlayerPref)
	m.player = p
	m.backendErr = err

	start := 0
	if opts.StartSlug != "" {
		if i := lineUpIndex(all, opts.StartSlug); i >= 0 {
			start = i
		}
	} else if cfg.LastStation != "" {
		if i := lineUpIndex(all, cfg.LastStation); i >= 0 {
			start = i
		}
	}
	m.visible = make([]int, len(all))
	for i := range all {
		m.visible[i] = i
	}
	m.cursor = start
	m.offset = 0
	m.setupTheme(opts.Themes, opts.Theme)
	if opts.Notice != "" {
		m.notice = opts.Notice
		m.noticeErr = opts.NoticeErr
		m.noticeAt = time.Now()
	}
	return m
}

// Shutdown releases audio and metadata resources. It is safe to call after
// the Bubble Tea program has already quit.
func (m *Model) Shutdown() { m.quit() }

// Attach gives the model a handle for messages sent from audio and metadata
// goroutines. Call it before running the program.
func (m *Model) Attach(p *tea.Program) { m.program = p }

// Init starts the animation clock and, when requested, the first station.
func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{tickCmd(tickEvery)}
	if cmd := m.wallpaperCmd(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	if cmd := m.terminalCmd(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	if m.autoPlay {
		cmds = append(cmds, func() tea.Msg { return playSelectedMsg{} })
	}
	return tea.Batch(cmds...)
}

func tickCmd(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// tickRate slows the clock when there is no animation to show. This keeps an
// idle Mangoamp almost free on battery-powered machines.
func (m *Model) tickRate() time.Duration {
	if m.playing >= 0 && !m.paused {
		return tickEvery
	}
	return idleTick
}

// Update handles keys, ticks, and messages from background workers.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = max(msg.Width, 20)
		m.height = max(msg.Height, 6)
		return m, nil

	case tickMsg:
		m.frame++
		if m.notice != "" && time.Since(m.noticeAt) > noticeLifetime {
			m.notice = ""
			m.noticeErr = false
		}
		return m, tickCmd(m.tickRate())

	case playSelectedMsg:
		m.tune(m.selected(), true)
		return m, nil

	case playerExitMsg:
		if msg.gen != m.playGen {
			return m, nil
		}
		m.playing = -1
		m.paused = false
		m.nowPlaying = ""
		m.cancelMetadata()
		if msg.err != nil {
			m.setError(shortErr(msg.err))
		} else {
			m.setNotice("the stream ended", true)
		}
		return m, nil

	case metadataMsg:
		if msg.gen != m.metaGen {
			return m, nil
		}
		if msg.err != nil {
			switch {
			case errors.Is(msg.err, icy.ErrNoMetadata):
				m.metaUnavailable = true
			case msg.err != context.Canceled:
				// Metadata is a nicety; playback can continue without it.
				m.nowPlaying = ""
			}
			return m, nil
		}
		if msg.u.Bitrate > 0 {
			m.metaBitrate = msg.u.Bitrate
		}
		if msg.u.Title != "" {
			m.nowPlaying = msg.u.Title
			m.metaUnavailable = false
			if m.playing >= 0 {
				m.addTrack(m.all[m.playing].Slug, msg.u.Title)
			}
		}
		return m, nil

	case volumeCommitMsg:
		if msg.gen != m.volGen {
			return m, nil
		}
		if m.playing >= 0 && !m.paused && m.runningVol != m.effectiveVolume() {
			m.restartAudio()
		}
		return m, nil

	case wallpaperMsg:
		return m, m.handleWallpaper(msg)

	case wallpaperTickMsg:
		return m, m.handleWallpaperTick(msg)

	case terminalMsg:
		return m, m.handleTerminal(msg)

	case terminalTickMsg:
		return m, m.handleTerminalTick(msg)

	case quitMsg:
		m.quit()
		return m, tea.Quit

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if key == "ctrl+c" {
		m.quit()
		return m, tea.Quit
	}

	if m.showHelp {
		switch key {
		case "?", "esc", "q", "h":
			m.showHelp = false
		}
		return m, nil
	}

	if m.filtering {
		switch key {
		case "esc":
			m.filtering = false
			m.filter = ""
			m.refilter("")
		case "enter":
			m.filtering = false
		case "backspace", "ctrl+h":
			if m.filter != "" {
				r := []rune(m.filter)
				m.filter = string(r[:len(r)-1])
				m.refilter(m.selectedSlug())
			}
		case "ctrl+u":
			m.filter = ""
			m.refilter("")
		case "up", "ctrl+p":
			m.moveCursor(-1)
		case "down", "ctrl+n":
			m.moveCursor(1)
		default:
			if len(msg.Runes) > 0 && allPrintable(msg.Runes) {
				m.filter += string(msg.Runes)
				m.refilter(m.selectedSlug())
			}
		}
		return m, nil
	}

	switch key {
	case "q":
		m.quit()
		return m, tea.Quit
	case "?":
		m.showHelp = true
	case "esc":
		if m.filter != "" {
			m.filter = ""
			m.refilter("")
		}
	// J goes back and K goes forward, because J comes before K in the
	// alphabet. The arrow keys keep their usual up/down direction.
	case "j", "up", "ctrl+p":
		m.moveFocused(-1)
	case "k", "down", "ctrl+n":
		m.moveFocused(1)
	case "g", "home":
		switch m.pane {
		case paneTracks:
			m.trackCur, m.trackOff = 0, 0
		case paneBrowser:
			m.browseCur, m.browseOff = 0, 0
		default:
			m.cursor = 0
			m.offset = 0
		}
	case "G", "end":
		switch m.pane {
		case paneTracks:
			m.trackCur = max(len(m.playlistEntries())-1, 0)
		case paneBrowser:
			m.browseCur = max(len(m.browserEntries())-1, 0)
		default:
			if len(m.visible) > 0 {
				m.cursor = len(m.visible) - 1
			}
		}
	case "pgdown":
		m.pageFocused(1)
	case "pgup":
		m.pageFocused(-1)
	case "tab":
		m.cyclePane(1)
	case "shift+tab":
		m.cyclePane(-1)
	case "b":
		m.toggleBrowser()
	case "o":
		m.toggleBrowserOrder()
	case "x":
		m.playlistBig = !m.playlistBig
		m.trackOff = 0
	case "enter":
		if m.pane == paneTracks {
			m.playlistEnter()
			return m, nil
		}
		if m.pane == paneBrowser {
			m.browserEnter()
			return m, nil
		}
		idx := m.selected()
		if idx < 0 {
			return m, nil
		}
		if idx == m.playing {
			m.togglePause()
		} else {
			m.tune(idx, true)
			m.trackCur, m.trackOff = 0, 0
		}
	case " ", "space":
		m.togglePause()
	case "s":
		m.stop()
	case "/":
		m.filtering = true
		m.filter = ""
		m.pane = paneStations
		m.refilter("")
	case "f":
		if m.pane == paneTracks {
			m.toggleTrackFavorite()
		} else {
			m.toggleFavorite()
		}
	case "-", "_":
		m.changeVolume(-5)
	case "+", "=":
		m.changeVolume(5)
	case "m":
		m.toggleMute()
	case "r":
		m.randomStation()
	case "]", "n", ">":
		m.stepStation(1)
	case "[", "p", "<":
		m.stepStation(-1)
	case "t":
		return m, m.cycleTheme(1)
	case "T":
		return m, m.cycleTheme(-1)
	default:
		if len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
			m.quickTune(int(key[0] - '0'))
		}
	}
	return m, nil
}

func (m *Model) moveFocused(delta int) {
	switch m.pane {
	case paneTracks:
		m.moveTrackCursor(delta)
	case paneBrowser:
		m.moveBrowserCursor(delta)
	default:
		m.moveCursor(delta)
	}
}

func (m *Model) pageFocused(dir int) {
	switch m.pane {
	case paneTracks:
		m.moveTrackCursor(dir * max(m.playlistHeight()-2, 1))
	case paneBrowser:
		m.moveBrowserCursor(dir * max(m.bodyHeight()-2, 1))
	default:
		m.moveCursor(dir * max(m.listRows()-1, 1))
	}
}

func (m *Model) playlistEnter() {
	if m.playing < 0 {
		if st, ok := m.featuredStation(); ok {
			m.tune(lineUpIndex(m.all, st.Slug), true)
		}
		return
	}
	if e, ok := m.selectedTrack(); ok && e.Title != "" {
		m.setNotice("live radio · this list is what already played", false)
	}
}

func (m *Model) selected() int {
	if len(m.visible) == 0 {
		return -1
	}
	m.clampCursor()
	return m.visible[m.cursor]
}

func (m *Model) selectedSlug() string {
	if idx := m.selected(); idx >= 0 {
		return m.all[idx].Slug
	}
	return ""
}

func (m *Model) selectedStation() (stations.Station, bool) {
	idx := m.selected()
	if idx < 0 {
		return stations.Station{}, false
	}
	return m.all[idx], true
}

func (m *Model) moveCursor(delta int) {
	if len(m.visible) == 0 {
		return
	}
	m.cursor += delta
	m.clampCursor()
}

func (m *Model) clampCursor() {
	if len(m.visible) == 0 {
		m.cursor = 0
		return
	}
	m.cursor = min(max(m.cursor, 0), len(m.visible)-1)
}

func (m *Model) refilter(keepSlug string) {
	needle := strings.ToLower(strings.TrimSpace(m.filter))
	m.visible = m.visible[:0]
	for i, st := range m.all {
		if needle == "" || stationMatches(st, needle) {
			m.visible = append(m.visible, i)
		}
	}
	m.cursor = 0
	if keepSlug != "" {
		for i, idx := range m.visible {
			if m.all[idx].Slug == keepSlug {
				m.cursor = i
				break
			}
		}
	}
	m.offset = 0
}

func stationMatches(st stations.Station, needle string) bool {
	haystack := strings.ToLower(strings.Join([]string{
		st.Slug, st.Name, st.Genre, st.Description,
	}, " "))
	for _, word := range strings.Fields(needle) {
		if !strings.Contains(haystack, word) {
			return false
		}
	}
	return true
}

func (m *Model) tune(idx int, announce bool) {
	if idx < 0 || idx >= len(m.all) {
		return
	}
	st := m.all[idx]
	m.stopAudioOnly()

	m.playing = idx
	m.paused = false
	m.trackCur, m.trackOff = 0, 0
	m.pausedTotal = 0
	m.pausedAt = time.Time{}
	m.pauseFrame = 0
	m.levels = nil
	m.startedAt = time.Now()
	m.nowPlaying = ""
	m.metaBitrate = 0
	m.metaUnavailable = false
	m.cfg.LastStation = st.Slug
	m.cfgDirty = true

	if m.backendErr != nil {
		m.playing = -1
		m.setError(shortErr(m.backendErr))
		return
	}

	m.playGen++
	gen := m.playGen
	vol := m.effectiveVolume()
	err := m.player.Start(st.Stream, vol, func(err error) {
		m.send(playerExitMsg{gen: gen, err: err})
	})
	if err != nil {
		m.playing = -1
		m.setError(shortErr(err))
		return
	}
	m.runningVol = vol
	m.startMetadata(st)
	if announce {
		m.setNotice("tuned in to "+st.Name, false)
	}
	m.persist()
}

func (m *Model) restartAudio() {
	if m.playing < 0 || m.backendErr != nil {
		return
	}
	st := m.all[m.playing]
	m.stopProcessOnly()
	gen := m.playGen
	vol := m.effectiveVolume()
	err := m.player.Start(st.Stream, vol, func(err error) {
		m.send(playerExitMsg{gen: gen, err: err})
	})
	if err != nil {
		m.playing = -1
		m.paused = false
		m.cancelMetadata()
		m.nowPlaying = ""
		m.metaBitrate = 0
		m.metaUnavailable = false
		m.setError(shortErr(err))
		return
	}
	m.runningVol = vol
}

// stopProcessOnly ends the audio process but keeps the metadata watcher and
// the now-playing title alive, which avoids a flash of empty text when the
// volume is changed.
func (m *Model) stopProcessOnly() {
	m.playGen++
	m.player.Stop()
}

// stopAudioOnly ends both playback and metadata.
func (m *Model) stopAudioOnly() {
	m.cancelMetadata()
	m.stopProcessOnly()
}

func (m *Model) stop() {
	was := m.playing
	m.stopAudioOnly()
	m.playing = -1
	m.paused = false
	m.nowPlaying = ""
	m.metaBitrate = 0
	m.metaUnavailable = false
	m.pausedTotal = 0
	if was >= 0 {
		m.setNotice("off the air", false)
	}
}

func (m *Model) togglePause() {
	if m.playing < 0 {
		m.tune(m.selected(), true)
		return
	}
	if m.paused {
		pauseFor := time.Since(m.pausedAt)
		if !m.pausedAt.IsZero() {
			m.pausedTotal += pauseFor
		}
		m.paused = false
		m.pausedAt = time.Time{}
		m.pauseFrame = 0
		if m.runningVol != m.effectiveVolume() || !m.player.Running() {
			m.restartAudio()
		} else if !m.player.Resume() {
			m.restartAudio()
		}
		m.setNotice("back on the air", false)
		return
	}

	if m.player.Pause() {
		m.paused = true
		m.pausedAt = time.Now()
		m.pauseFrame = m.frame
		m.setNotice("paused · space to resume", false)
		return
	}
	m.stop()
	m.setNotice("pause is unavailable with this audio player", true)
}

func (m *Model) toggleFavorite() {
	var (
		st stations.Station
		ok bool
	)
	if m.pane == paneBrowser {
		if idx := m.browserIndex(); idx >= 0 {
			st, ok = m.all[idx], true
		}
	} else {
		st, ok = m.selectedStation()
	}
	if !ok {
		return
	}
	if m.cfg.ToggleFavorite(st.Slug) {
		m.setNotice("picked "+st.Name, false)
	} else {
		m.setNotice("unpicked "+st.Name, false)
	}
	m.cfgDirty = true
	m.persist()
}

func (m *Model) randomStation() {
	pool := m.visible
	if len(pool) == 0 {
		pool = make([]int, len(m.all))
		for i := range m.all {
			pool[i] = i
		}
	}
	candidates := make([]int, 0, len(pool))
	for _, idx := range pool {
		if idx != m.playing {
			candidates = append(candidates, idx)
		}
	}
	if len(candidates) == 0 {
		candidates = pool
	}
	next := candidates[rand.IntN(len(candidates))]
	m.selectStation(next)
	m.tune(next, true)
}

func (m *Model) stepStation(delta int) {
	if len(m.visible) == 0 {
		return
	}
	m.moveCursor(delta)
	idx := m.selected()
	if idx >= 0 && m.playing >= 0 {
		m.tune(idx, true)
	}
}

func (m *Model) selectStation(idx int) {
	for i, v := range m.visible {
		if v == idx {
			m.cursor = i
			return
		}
	}
}

func (m *Model) changeVolume(delta int) {
	next := min(max(m.volume+delta, 0), 100)
	if next == m.volume && !m.muted {
		return
	}
	m.volume = next
	m.muted = false
	m.cfg.Volume = next
	m.cfg.Muted = false
	m.cfgDirty = true
	m.setNotice(fmt.Sprintf("volume %d%%", next), false)
	m.scheduleVolume()
	m.persist()
}

func (m *Model) toggleMute() {
	m.muted = !m.muted
	m.cfg.Muted = m.muted
	m.cfgDirty = true
	if m.muted {
		m.setNotice("muted", false)
	} else {
		m.setNotice(fmt.Sprintf("volume %d%%", m.volume), false)
	}
	m.scheduleVolume()
	m.persist()
}

func (m *Model) scheduleVolume() {
	if m.playing < 0 {
		return
	}
	vol := m.effectiveVolume()
	// mpv takes volume changes on the live process, so the stream keeps
	// playing instead of reconnecting for every key press.
	if m.player.SetVolume(vol) {
		m.runningVol = vol
		return
	}
	if m.paused {
		return
	}
	m.volGen++
	gen := m.volGen
	time.AfterFunc(volumeDebounce, func() {
		m.send(volumeCommitMsg{gen: gen})
	})
}

// lineUpIndex finds a station slug in a line-up, built-in or custom.
func lineUpIndex(all []stations.Station, slug string) int {
	for i, st := range all {
		if st.Slug == slug {
			return i
		}
	}
	return -1
}

func (m *Model) effectiveVolume() int {
	if m.muted {
		return 0
	}
	return m.volume
}

func (m *Model) startMetadata(st stations.Station) {
	m.cancelMetadata()
	if m.program == nil {
		return
	}
	m.metaGen++
	gen := m.metaGen
	ctx, cancel := context.WithCancel(context.Background())
	m.metaCancel = cancel
	url := st.Stream
	go func() {
		err := icy.Watch(ctx, url, func(u icy.Update) {
			m.send(metadataMsg{gen: gen, u: u})
		})
		if err != nil && ctx.Err() == nil {
			m.send(metadataMsg{gen: gen, err: err})
		}
	}()
}

func (m *Model) cancelMetadata() {
	if m.metaCancel != nil {
		m.metaCancel()
		m.metaCancel = nil
	}
	m.metaGen++
}

func (m *Model) send(msg tea.Msg) {
	if m.program != nil {
		m.program.Send(msg)
	}
}

func (m *Model) setNotice(s string, isErr bool) {
	m.notice = sanitize(s)
	m.noticeErr = isErr
	m.noticeAt = time.Now()
}

func (m *Model) setError(s string) { m.setNotice(s, true) }

func (m *Model) persist() {
	if !m.cfgDirty {
		return
	}
	m.cfg.Volume = m.volume
	m.cfg.Muted = m.muted
	if err := config.Save(m.cfg); err != nil {
		m.setError("could not save config: " + shortErr(err))
		return
	}
	m.cfgDirty = false
}

func (m *Model) quit() {
	if m.quitting {
		return
	}
	m.quitting = true
	idx := m.playing
	if idx < 0 {
		idx = m.selected()
	}
	if idx >= 0 {
		slug := m.all[idx].Slug
		if slug != m.cfg.LastStation {
			m.cfg.LastStation = slug
			m.cfgDirty = true
		}
	}
	m.stopAudioOnly()
	m.playing = -1
	m.persist()
}

// elapsed is the time spent tuned to the current station, excluding pauses.
func (m *Model) elapsed() time.Duration {
	if m.playing < 0 || m.startedAt.IsZero() {
		return 0
	}
	d := time.Since(m.startedAt) - m.pausedTotal
	if m.paused && !m.pausedAt.IsZero() {
		d -= time.Since(m.pausedAt)
	}
	return max(d, 0)
}

func (m *Model) listRows() int {
	h := m.bodyHeight()
	if m.stacked() {
		h -= compactAirRows
	}
	return max(h-2, 1) // panel borders
}

func shortErr(err error) string {
	if err == nil {
		return ""
	}
	s := sanitize(strings.ReplaceAll(err.Error(), "\n", " "))
	if len([]rune(s)) > 110 {
		r := []rune(s)
		s = string(r[:107]) + "…"
	}
	return s
}

func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
}

func allPrintable(rs []rune) bool {
	for _, r := range rs {
		if !unicode.IsPrint(r) && !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}
