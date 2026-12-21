// Command mangoamp-gui is the desktop window edition of Mangoamp, built with
// the DemiGlass GUI toolkit for Go (github.com/DemiCloud/DemiGlass).
package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DemiCloud/DemiGlass/ui"

	"mangoamp/internal/config"
	"mangoamp/internal/player"
	"mangoamp/internal/stations"
	"mangoamp/internal/theme"
)

var version = "0.6.0"

//go:embed assets/hicolor/128x128/apps/mangoamp.png
var iconPNG []byte

func iconImage() image.Image {
	img, err := png.Decode(bytes.NewReader(iconPNG))
	if err != nil {
		return nil
	}
	return img
}

type args struct {
	version bool
	help    bool
	station string
	play    bool
	player  string
}

func parseArgs(argv []string) args {
	var a args
	for i := 0; i < len(argv); i++ {
		v := argv[i]
		switch {
		case v == "--version" || v == "-V":
			a.version = true
		case v == "--help" || v == "-h":
			a.help = true
		case v == "--play":
			a.play = true
		case v == "--station":
			if i+1 < len(argv) {
				i++
				a.station = argv[i]
			}
		case v == "--player":
			if i+1 < len(argv) {
				i++
				a.player = argv[i]
			}
		case strings.HasPrefix(v, "--station="):
			a.station = strings.TrimPrefix(v, "--station=")
		case strings.HasPrefix(v, "--player="):
			a.player = strings.TrimPrefix(v, "--player=")
		case strings.HasPrefix(v, "-"):
			// Ignore unknown flags, as the GTK build did.
		default:
			a.station = v
			a.play = true
		}
	}
	return a
}

func usage() string {
	return "mangoamp-gui — Mangoamp desktop radio (Go + DemiGlass)\n\n" +
		"Usage:\n" +
		"  mangoamp-gui [station]          open and tune in to a station\n" +
		"  mangoamp-gui --station <name>   select a station (slug, name, or number)\n" +
		"  mangoamp-gui --play             start playing as soon as the window opens\n" +
		"  mangoamp-gui --player <name>    audio backend: mpv, ffplay, or mplayer\n" +
		"  mangoamp-gui --version          print the version and exit\n" +
		"  mangoamp-gui --help             show this help\n\n" +
		"Environment:\n" +
		"  MANGOAMP_PLAYER                 audio backend\n" +
		"  MANGOAMP_WALLPAPER              image for the wallpaper theme\n\n" +
		"The window follows the desktop's light or dark colour scheme. Keys match the\n" +
		"TUI: space, s, f, m, r, [ ], 1-9, /, b, o, t/T, ctrl+tab, j/k, g/G, ?.\n"
}

func loadLineUp() ([]stations.Station, string) {
	dir, err := config.Dir()
	if err != nil {
		return stations.All(), ""
	}
	custom, err := stations.LoadFile(filepath.Join(dir, stations.FileName))
	if err != nil {
		return stations.All(), "stations.json: " + err.Error()
	}
	if len(custom) == 0 {
		return stations.All(), ""
	}
	return stations.Merge(custom), ""
}

func loadThemes() (theme.Catalog, string) {
	base := theme.BuiltinsFor(theme.SystemTerminalDetector())
	dir, err := config.Dir()
	if err != nil {
		return base, ""
	}
	custom, errs := theme.LoadDir(filepath.Join(dir, theme.DirName))
	notice := ""
	if len(errs) > 0 {
		notice = "themes/" + errs[0].Error()
		if len(errs) > 1 {
			notice += fmt.Sprintf(" (+%d more)", len(errs)-1)
		}
	}
	return theme.Merge(base, custom), notice
}

func main() {
	a := parseArgs(os.Args[1:])
	if a.version {
		fmt.Printf("mangoamp-gui %s\n", version)
		return
	}
	if a.help {
		fmt.Print(usage())
		return
	}

	lineup, stationNotice := loadLineUp()
	catalog, themeNotice := loadThemes()
	cfg, _, cfgErr := config.Load()

	notice, noticeErr := "", false
	if cfgErr != nil {
		notice = "config: " + cfgErr.Error()
		noticeErr = true
	}
	for _, extra := range []string{stationNotice, themeNotice} {
		if extra == "" {
			continue
		}
		if notice != "" {
			notice += " · "
		}
		notice += extra
		noticeErr = true
	}

	pref := os.Getenv("MANGOAMP_PLAYER")
	if a.player != "" {
		pref = a.player
	}

	history, _ := config.LoadHistory(metaHistoryMax)
	p, pErr := player.New(pref)

	g := &gui{
		version:       version,
		stations:      lineup,
		selected:      -1,
		playingIdx:    -1,
		trackSel:      -1,
		cfg:           cfg,
		themes:        catalog,
		history:       history,
		player:        p,
		backendErr:    pErr,
		sidebarShown:  true,
		focus:         focusStations,
		osDark:        true,
		revealStation: true,
		levels:        nil,
	}
	if pErr == nil && p != nil {
		g.backend = p.Backend()
	}
	g.themeIdx = catalog.Index(cfg.Theme)
	if g.themeIdx < 0 {
		g.themeIdx = 0
	}

	// Pick the starting station: --station or positional wins, then the last
	// tuned station, then the first in the line-up.
	startSlug := ""
	if a.station != "" {
		st, ok := stations.ResolveIn(lineup, a.station)
		if !ok {
			fmt.Fprintf(os.Stderr, "mangoamp-gui: unknown station %q\n", a.station)
			fmt.Fprintln(os.Stderr, "run `mangoamp --list` to see the line-up")
			os.Exit(2)
		}
		startSlug = st.Slug
	} else if cfg.LastStation != "" {
		startSlug = cfg.LastStation
	}
	idx := -1
	if startSlug != "" {
		for i, st := range lineup {
			if strings.EqualFold(st.Slug, startSlug) {
				idx = i
				break
			}
		}
	}
	if idx < 0 && len(lineup) > 0 {
		idx = 0
	}
	g.selected = idx

	g.slider = ui.Slider{Min: 0, Max: 100, Step: 1, Value: float64(cfg.Volume)}
	g.slider.OnChange = func(v float64) { g.setVolume(int(math.Round(v)), true) }
	g.split = ui.Splitter{Vertical: true, Pos: 0.30, MinA: 240, MinB: 360}

	// Start with the cached wallpaper palette when it is the active theme.
	if catalog.IsWallpaper(g.currentSlug()) {
		pinned := catalog.WallpaperFor(g.currentSlug())
		if w, ok := theme.LastWallpaper(pinned); ok {
			g.wallpaper = &w
			g.wallpaperKey = w.Key
		}
	}

	title := "Mangoamp"
	if idx >= 0 {
		title = lineup[idx].Name + " · Mangoamp"
	}
	appCfg := ui.Config{
		Title:   title,
		Size:    ui.Size{W: 1060, H: 740},
		MinSize: ui.Size{W: 640, H: 460},
		Root:    g,
		Icon:    iconImage(),
		OnClose: func() { g.shutdown() },
	}
	g.app = ui.New(appCfg)
	g.windowTitle = title

	dark, stopTheme := watchOSTheme(func(dark bool) {
		g.app.Post(func() { g.setOSDark(dark) })
	})
	defer stopTheme()
	g.osDark = dark
	g.applyTheme()
	g.rebuildShown()
	g.ensureStationVisible()

	if notice != "" {
		g.setStatus(notice, noticeErr)
	}
	if g.wallpaperActive() {
		g.wallpaperChecked = time.Now()
		g.refreshWallpaper(false)
	}
	g.setTickRate(tickIdle)
	if (a.play || a.station != "") && idx >= 0 {
		g.app.Post(func() { g.playStation(idx) })
	}

	if err := g.app.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "mangoamp-gui: %v\n", err)
		os.Exit(1)
	}
}
