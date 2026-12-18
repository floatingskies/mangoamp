package tui

import (
	"math/rand/v2"
	"sort"
	"strings"
	"time"
)

// maxTrackHistory caps how many song titles Mangoamp keeps per station.
const maxTrackHistory = 80

// pane is the part of the window that receives the movement keys.
type pane int

const (
	paneStations pane = iota
	paneTracks
	paneBrowser
)

// cyclePane moves the focus through the visible panes. Tab still switches
// between channels and playlist when the music browser is hidden; when the
// browser is shown it joins the cycle.
func (m *Model) cyclePane(dir int) {
	order := []pane{paneStations, paneTracks}
	if m.browserShown {
		order = append(order, paneBrowser)
	}
	cur := 0
	for i, p := range order {
		if p == m.pane {
			cur = i
			break
		}
	}
	m.pane = order[(cur+dir+len(order))%len(order)]
}

// toggleBrowser shows or hides the music browser panel.
func (m *Model) toggleBrowser() {
	if m.browserShown {
		m.browserShown = false
		if m.pane == paneBrowser {
			m.pane = paneStations
		}
		return
	}
	m.browserShown = true
	m.pane = paneBrowser
}

// browserEntries lists the stations for the music browser: an organized list
// grouped by genre and name, or a shuffled order when random mode is on.
func (m *Model) browserEntries() []int {
	if len(m.all) == 0 {
		return nil
	}
	if m.browserRandom {
		valid := len(m.browserOrder) == len(m.all)
		if valid {
			seen := make(map[int]bool, len(m.all))
			for _, idx := range m.browserOrder {
				if idx < 0 || idx >= len(m.all) || seen[idx] {
					valid = false
					break
				}
				seen[idx] = true
			}
		}
		if !valid {
			order := make([]int, len(m.all))
			for i := range order {
				order[i] = i
			}
			rand.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
			m.browserOrder = order
		}
		return append([]int(nil), m.browserOrder...)
	}
	entries := make([]int, len(m.all))
	for i := range entries {
		entries[i] = i
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := m.all[entries[i]], m.all[entries[j]]
		ga, gb := strings.ToLower(a.Genre), strings.ToLower(b.Genre)
		if ga != gb {
			return ga < gb
		}
		na, nb := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if na != nb {
			return na < nb
		}
		return a.Slug < b.Slug
	})
	return entries
}

// browserIndex returns the station index under the music browser cursor.
func (m *Model) browserIndex() int {
	entries := m.browserEntries()
	if len(entries) == 0 {
		return -1
	}
	m.browseCur = min(max(m.browseCur, 0), len(entries)-1)
	return entries[m.browseCur]
}

func (m *Model) moveBrowserCursor(delta int) {
	total := len(m.browserEntries())
	if total == 0 {
		m.browseCur = 0
		return
	}
	m.browseCur = min(max(m.browseCur+delta, 0), total-1)
}

// toggleBrowserOrder switches between the organized list and a shuffled one,
// keeping the station under the cursor selected.
func (m *Model) toggleBrowserOrder() {
	slug := ""
	if idx := m.browserIndex(); idx >= 0 {
		slug = m.all[idx].Slug
	}
	m.browserRandom = !m.browserRandom
	m.browserOrder = nil
	m.browseCur, m.browseOff = 0, 0
	if slug != "" {
		for pos, idx := range m.browserEntries() {
			if m.all[idx].Slug == slug {
				m.browseCur = pos
				break
			}
		}
	}
	if m.browserRandom {
		m.setNotice("music browser · random order", false)
	} else {
		m.setNotice("music browser · organized list", false)
	}
}

func (m *Model) browserEnter() {
	idx := m.browserIndex()
	if idx < 0 {
		return
	}
	if idx == m.playing {
		m.togglePause()
		return
	}
	m.selectStation(idx)
	m.tune(idx, true)
	m.trackCur, m.trackOff = 0, 0
}

// trackEntry is one song the radio announced, with the time it started and
// the station that played it.
type trackEntry struct {
	Title   string
	Station string // station slug
	At      time.Time
}

// addTrack records a song title at the top of a station's playlist and writes
// the playlist file. Repeats of the same title are ignored, because ICY
// metadata repeats until the next song.
func (m *Model) addTrack(slug, title string) {
	title = sanitize(title)
	if slug == "" || title == "" {
		return
	}
	added, err := m.hist.Add(slug, title, time.Now(), maxTrackHistory)
	if err != nil {
		m.setError("could not save playlist: " + shortErr(err))
	}
	if added && m.playing >= 0 && slug == m.all[m.playing].Slug {
		m.trackCur, m.trackOff = 0, 0
	}
}

// playlistEntries returns the songs heard on the featured station, newest
// first. The featured station is the one on air, or the selected one.
func (m *Model) playlistEntries() []trackEntry {
	st, ok := m.featuredStation()
	if !ok {
		return nil
	}
	hist := m.hist.Tracks(st.Slug, maxTrackHistory)
	list := make([]trackEntry, 0, len(hist))
	for _, e := range hist {
		list = append(list, trackEntry{Title: e.Title, Station: st.Slug, At: e.At})
	}
	return list
}

func (m *Model) selectedTrack() (trackEntry, bool) {
	list := m.playlistEntries()
	if len(list) == 0 {
		return trackEntry{}, false
	}
	cur := min(max(m.trackCur, 0), len(list)-1)
	return list[cur], true
}

func (m *Model) moveTrackCursor(delta int) {
	list := m.playlistEntries()
	if len(list) == 0 {
		m.trackCur = 0
		return
	}
	m.trackCur = min(max(m.trackCur+delta, 0), len(list)-1)
}

func (m *Model) toggleTrackFavorite() {
	e, ok := m.selectedTrack()
	if !ok {
		return
	}
	if m.cfg.ToggleTrackFavorite(trackKey(e.Title)) {
		m.setNotice("picked "+e.Title, false)
	} else {
		m.setNotice("unpicked "+e.Title, false)
	}
	m.cfgDirty = true
	m.persist()
}

// trackSeparators split an announced title into artist and song. Radio
// metadata usually uses a dash, and the dash varies.
var trackSeparators = []string{" — ", " – ", " - ", " · "}

// splitTrack separates "Artist - Song" into its two halves. A title without
// a dash comes back whole, with an empty artist.
func splitTrack(s string) (artist, title string) {
	for _, sep := range trackSeparators {
		i := strings.Index(s, sep)
		if i <= 0 {
			continue
		}
		a := strings.TrimSpace(s[:i])
		t := strings.TrimSpace(s[i+len(sep):])
		if a != "" && t != "" {
			return a, t
		}
	}
	return "", strings.TrimSpace(s)
}

// trackKey normalizes a song title so favorites survive casing and spacing
// differences between stations.
func trackKey(title string) string {
	return strings.ToLower(strings.Join(strings.Fields(title), " "))
}

func (m *Model) ensureTrackVisible(rows int) {
	rows = max(rows, 1)
	total := len(m.playlistEntries())
	m.trackCur = min(max(m.trackCur, 0), max(total-1, 0))
	if m.trackCur < m.trackOff {
		m.trackOff = m.trackCur
	}
	if m.trackCur >= m.trackOff+rows {
		m.trackOff = m.trackCur - rows + 1
	}
	m.trackOff = min(max(m.trackOff, 0), max(total-rows, 0))
}

// quickTune jumps to the nth visible station, counting from one.
func (m *Model) quickTune(n int) {
	if n < 1 || n > len(m.visible) {
		return
	}
	m.cursor = n - 1
	m.tune(m.visible[n-1], true)
	m.trackCur, m.trackOff = 0, 0
}
