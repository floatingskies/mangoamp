package tui

import (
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
)

func (p pane) other() pane {
	if p == paneStations {
		return paneTracks
	}
	return paneStations
}

// trackEntry is one song the radio announced, with the time it started and
// the station that played it.
type trackEntry struct {
	Title   string
	Station string // station slug
	At      time.Time
}

// addTrack records a song title at the top of a station's playlist. Repeats of
// the same title are ignored, because ICY metadata repeats until the next song.
func (m *Model) addTrack(slug, title string) {
	title = sanitize(title)
	if slug == "" || title == "" {
		return
	}
	if m.tracks == nil {
		m.tracks = make(map[string][]trackEntry)
	}
	list := m.tracks[slug]
	if len(list) > 0 && strings.EqualFold(list[0].Title, title) {
		return
	}
	entry := trackEntry{Title: title, Station: slug, At: time.Now()}
	m.tracks[slug] = append([]trackEntry{entry}, list...)
	if len(m.tracks[slug]) > maxTrackHistory {
		m.tracks[slug] = m.tracks[slug][:maxTrackHistory]
	}
}

// playlistEntries returns the songs heard on the featured station, newest
// first. The featured station is the one on air, or the selected one.
func (m *Model) playlistEntries() []trackEntry {
	st, ok := m.featuredStation()
	if !ok {
		return nil
	}
	return m.tracks[st.Slug]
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
