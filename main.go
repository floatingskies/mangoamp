// Command mangoamp is a small, always-on radio for the terminal.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"mangoamp/internal/config"
	"mangoamp/internal/player"
	"mangoamp/internal/stations"
	"mangoamp/internal/theme"
	"mangoamp/internal/tui"
)

var version = "0.6.0"

func main() {
	var (
		list       = flag.Bool("list", false, "list the stations and exit")
		doctor     = flag.Bool("doctor", false, "check audio, config, and stations, then exit")
		showVer    = flag.Bool("version", false, "print the version and exit")
		stationArg = flag.String("station", "", "station to select (slug, name, or number)")
		play       = flag.Bool("play", false, "start playing as soon as Mangoamp opens")
		volume     = flag.Int("volume", -1, "initial volume, 0-100 (default: remembered)")
		playerPref = flag.String("player", "", "audio backend: mpv, ffplay, or mplayer (default: auto)")
		themeArg   = flag.String("theme", "", "colour theme for this run: a preset, wallpaper, terminal, konsole, ptyxis, gnome-terminal, velocitty, gtk, or a file theme")
		listThemes = flag.Bool("themes", false, "list the colour themes and exit")
	)
	flag.Usage = usage
	flag.Parse()

	if *showVer {
		fmt.Printf("mangoamp %s\n", version)
		return
	}

	lineup, stationNotice := loadLineUp()
	catalog, themeNotice := loadThemes()

	if *listThemes {
		printThemes(catalog)
		if themeNotice != "" {
			fmt.Fprintf(os.Stderr, "\nskipped %s\n", themeNotice)
		}
		return
	}

	// --theme wins over MANGOAMP_THEME; both apply to this run only, the
	// t key changes the remembered theme.
	themePick := os.Getenv("MANGOAMP_THEME")
	if *themeArg != "" {
		if catalog.Index(*themeArg) < 0 {
			fmt.Fprintf(os.Stderr, "mangoamp: unknown theme %q\n", *themeArg)
			fmt.Fprintln(os.Stderr, "run `mangoamp --themes` to see them")
			os.Exit(2)
		}
		themePick = *themeArg
	}

	if *list {
		printStations(lineup)
		return
	}

	startSlug := ""
	autoPlay := *play
	if *stationArg != "" {
		st, ok := stations.ResolveIn(lineup, *stationArg)
		if !ok {
			unknownStation(*stationArg)
		}
		startSlug = st.Slug
	}
	if flag.NArg() > 0 {
		if *stationArg != "" {
			fmt.Fprintln(os.Stderr, "mangoamp: use either --station or a positional station, not both")
			os.Exit(2)
		}
		st, ok := stations.ResolveIn(lineup, flag.Arg(0))
		if !ok {
			unknownStation(flag.Arg(0))
		}
		startSlug = st.Slug
		autoPlay = true
	}
	if *volume > 100 || *volume < -1 {
		fmt.Fprintln(os.Stderr, "mangoamp: --volume must be between 0 and 100")
		os.Exit(2)
	}
	if flag.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "mangoamp: only one station may be given")
		os.Exit(2)
	}

	pref := os.Getenv("MANGOAMP_PLAYER")
	if *playerPref != "" {
		pref = *playerPref
	}

	if *doctor {
		printDoctor(pref, lineup, catalog, themePick)
		return
	}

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

	m := tui.New(tui.Options{
		Version:    version,
		PlayerPref: pref,
		StartSlug:  startSlug,
		AutoPlay:   autoPlay,
		Volume:     *volume,
		VolumeSet:  *volume >= 0,
		Config:     cfg,
		Notice:     notice,
		NoticeErr:  noticeErr,
		Stations:   lineup,
		Themes:     catalog,
		Theme:      themePick,
	})

	p := tea.NewProgram(m, tea.WithAltScreen())
	m.Attach(p)

	// Make an external SIGTERM/SIGHUP exit as cleanly as pressing q.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sigs)
	go func() {
		<-sigs
		p.Quit()
	}()

	defer m.Shutdown()
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "mangoamp: %v\n", err)
		os.Exit(1)
	}
}

// loadLineUp merges the built-in stations with the optional stations.json in
// the config directory. A broken file is reported, not fatal.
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

// loadThemes adds the files of the themes folder to the built-in presets.
// Broken files are reported and skipped.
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

func printThemes(catalog theme.Catalog) {
	current := ""
	if cfg, _, err := config.Load(); err == nil {
		current = cfg.Theme
	}
	if current == "" {
		current = theme.DefaultSlug
	}
	// Read the terminal palette once so the terminal themes show their real
	// colours in the list.
	var termPal *theme.Palette
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if scheme, err := theme.LoadTerminalScheme(ctx, theme.SystemTerminalDetector(), "auto"); err == nil {
		termPal = &scheme.Palette
	}
	cancel()

	fmt.Printf("MANGOAMP %s · %d themes\n\n", version, len(catalog))
	fmt.Printf("    %-16s %-18s %-22s %s\n", "THEME", "NAME", "COLOURS", "FROM")
	for _, t := range catalog {
		mark := " "
		if t.Slug == current {
			mark = "●"
		}
		from := t.Source
		if from != "built-in" {
			from = "file: " + from
		}
		switch {
		case catalog.IsWallpaper(t.Slug):
			if pinned := catalog.WallpaperFor(t.Slug); pinned != "" {
				from += " · image " + pinned
			} else {
				from += " · desktop wallpaper"
			}
		case catalog.IsTerminal(t.Slug):
			src := catalog.TerminalSource(t.Slug)
			if src == "auto" {
				from += " · terminal palette (auto)"
			} else {
				from += " · " + src + " palette"
			}
		}
		fmt.Printf("  %s %-16s %-18s %-22s %s\n", mark, t.Slug, t.Name, swatches(t.Slug, catalog, termPal), from)
	}
	fmt.Printf("\nColours show the dark-terminal half: accent, deep, secondary, live, text.\n")
	fmt.Printf("Pick one with `mangoamp --theme nord` or press t in the player.\n")
	fmt.Printf("Terminal themes read installed terminals (Konsole, GNOME Terminal, Ptyxis, Velocitty) or GTK.\n")
	fmt.Printf("Add your own as JSON files in %s.\n", themesPath())
}

// swatches draws five colour blocks of a theme, so the list shows the palette
// before a run starts. Numeric ANSI colours keep their index.
func swatches(slug string, catalog theme.Catalog, termPal *theme.Palette) string {
	pal, err := catalog.ResolveSources(slug, theme.Sources{Terminal: termPal})
	if err != nil {
		return ""
	}
	var b strings.Builder
	for _, pair := range []theme.Pair{pal.Accent, pal.Deep, pal.Second, pal.Live, pal.Text} {
		b.WriteString(swatch(pair))
	}
	return b.String()
}

func swatch(c theme.Pair) string {
	col := c.Dark
	if col == "" {
		return "  "
	}
	if !theme.IsHex(col) {
		return "\x1b[38;5;" + col + "m██\x1b[0m"
	}
	var r, g, b int
	if _, err := fmt.Sscanf(col, "#%02x%02x%02x", &r, &g, &b); err != nil {
		return "  "
	}
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm██\x1b[0m", r, g, b)
}

func themesPath() string {
	dir, err := config.Dir()
	if err != nil {
		return "~/.config/mangoamp/themes"
	}
	return filepath.Join(dir, theme.DirName)
}

func unknownStation(arg string) {
	fmt.Fprintf(os.Stderr, "mangoamp: unknown station %q\n", arg)
	fmt.Fprintln(os.Stderr, "run `mangoamp --list` to see the line-up")
	os.Exit(2)
}

func printStations(lineup []stations.Station) {
	fmt.Printf("MANGOAMP %s · %d live stations\n\n", version, len(lineup))
	fmt.Printf("  #  %-19s %-24s %s\n", "STATION", "GENRE", "STREAM")
	fmt.Printf("  ─  %-19s %-24s %s\n",
		strings.Repeat("─", 19), strings.Repeat("─", 24), strings.Repeat("─", 6))
	for i, s := range lineup {
		fmt.Printf(" %2d  %-19s %-24s %s\n", i+1, s.Name, s.Genre, s.Stream)
	}
	if extra := len(lineup) - stations.Count(); extra > 0 {
		fmt.Printf("\nIncludes %d custom station(s) from %s.\n", extra, customStationsPath())
	}
	fmt.Printf("\nStations from radio.cliamp.stream and SomaFM (somafm.com).\n")
	fmt.Printf("Add your own in stations.json.\n")
	fmt.Printf("Tune in directly: mangoamp lofi\n")
}

// printDoctor explains what Mangoamp found on this machine. It is the quickest
// way to check a fresh distro or desktop session.
func printDoctor(pref string, lineup []stations.Station, catalog theme.Catalog, themePick string) {
	fmt.Printf("MANGOAMP %s · doctor\n\n", version)

	cfgPath, err := config.Path()
	if err != nil {
		fmt.Printf("  config    unavailable: %v\n", err)
	} else if _, statErr := os.Stat(cfgPath); statErr == nil {
		fmt.Printf("  config    %s\n", cfgPath)
	} else {
		fmt.Printf("  config    %s (not written yet)\n", cfgPath)
	}

	extra := len(lineup) - stations.Count()
	switch {
	case extra > 0:
		fmt.Printf("  stations  %d (%d built-in + %d custom)\n", len(lineup), stations.Count(), extra)
	default:
		fmt.Printf("  stations  %d built-in\n", len(lineup))
	}

	printThemeDoctor(catalog, themePick)

	fmt.Println()
	for _, name := range player.Backends() {
		path, err := exec.LookPath(name)
		if err != nil {
			fmt.Printf("  %-8s not found\n", name)
			continue
		}
		fmt.Printf("  %-8s %s\n", name, path)
	}

	fmt.Println()
	backend, err := player.Detect(pref)
	if err != nil {
		fmt.Printf("audio: %v\n", err)
		fmt.Println("install one of: mpv (recommended), ffmpeg for ffplay, mplayer")
		if hint := audioHint(); hint != "" {
			fmt.Printf("this system:  %s\n", hint)
		}
		return
	}
	fmt.Printf("audio: using %s\n", backend)
	if pref != "" {
		fmt.Printf("player preference: %s (MANGOAMP_PLAYER or --player)\n", pref)
	}
}

// printThemeDoctor shows the active theme and, for wallpaper themes, which
// picture Mangoamp finds and the colours it takes from it.
func printThemeDoctor(catalog theme.Catalog, pick string) {
	if pick == "" {
		if cfg, _, err := config.Load(); err == nil {
			pick = cfg.Theme
		}
	}
	if pick == "" || catalog.Index(pick) < 0 {
		pick = theme.DefaultSlug
	}
	t, _ := catalog.Find(pick)
	custom := len(catalog) - len(theme.BuiltinsFor(theme.SystemTerminalDetector()))
	fmt.Printf("  theme     %s (%d themes, %d from %s)\n", t.Name, len(catalog), max(custom, 0), themesPath())
	if pal, err := catalog.Resolve(t.Slug, nil); err == nil {
		fmt.Printf("  colours   accent %s · secondary %s (dark terminals)\n", pal.Accent.Dark, pal.Second.Dark)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if scheme, err := theme.LoadTerminalScheme(ctx, theme.SystemTerminalDetector(), "auto"); err == nil {
		fmt.Printf("  terminal  %s · %s (%s)\n", scheme.Source, scheme.Name, scheme.Detail)
	} else {
		fmt.Printf("  terminal  none found (%v)\n", err)
	}
	if catalog.IsTerminal(t.Slug) {
		source := catalog.TerminalSource(t.Slug)
		if scheme, err := theme.LoadTerminalScheme(ctx, theme.SystemTerminalDetector(), source); err == nil {
			fmt.Printf("  palette   %s · %s (%s)\n", scheme.Source, scheme.Name, scheme.Detail)
			fmt.Printf("            accent %s · secondary %s (dark terminals)\n",
				scheme.Palette.Accent.Dark, scheme.Palette.Second.Dark)
		} else {
			fmt.Printf("  palette   %v (using ANSI colours)\n", err)
		}
	}
	pinned := catalog.WallpaperFor(t.Slug)
	w, err := theme.LoadWallpaper(ctx, theme.SystemDetector(), pinned, "")
	switch {
	case errors.Is(err, theme.ErrNoWallpaper):
		fmt.Printf("  wallpaper not found (set %s=/path/to/image)\n", theme.WallpaperEnv)
	case err != nil:
		fmt.Printf("  wallpaper %v\n", err)
	default:
		cached := ""
		if w.Cached {
			cached = ", cached"
		}
		fmt.Printf("  wallpaper %s (%s%s)\n", w.Path, w.Source, cached)
		fmt.Printf("            accent %s · secondary %s (dark terminals)\n",
			w.Palette.Accent.Dark, w.Palette.Second.Dark)
	}
}

func audioHint() string {
	managers := []struct{ bin, cmd string }{
		{"pacman", "sudo pacman -S mpv"},
		{"dnf", "sudo dnf install mpv"},
		{"apt", "sudo apt install mpv"},
		{"zypper", "sudo zypper install mpv"},
		{"apk", "sudo apk add mpv"},
		{"xbps-install", "sudo xbps-install -S mpv"},
		{"brew", "brew install mpv"},
	}
	for _, m := range managers {
		if _, err := exec.LookPath(m.bin); err == nil {
			return m.cmd
		}
	}
	return ""
}

func customStationsPath() string {
	dir, err := config.Dir()
	if err != nil {
		return "~/.config/mangoamp/stations.json"
	}
	return filepath.Join(dir, stations.FileName)
}

func usage() {
	name := filepath.Base(os.Args[0])
	out := flag.CommandLine.Output()
	fmt.Fprintf(out, `MANGOAMP %s — ripe radio for the terminal

Usage:
  %s [station] [flags]

The positional station opens Mangoamp already tuned in. A station may be a
slug (lofi), a name (NCS Chill), or its number (14).

Flags:
`, version, name)
	flag.PrintDefaults()
	fmt.Fprintf(out, `
Stations:
`)
	for i, s := range stations.All() {
		fmt.Fprintf(out, "  %2d  %-16s %s\n", i+1, s.Name, s.Genre)
	}
	fmt.Fprintf(out, `
Add more stations (for example Omarchy radio) in %s.
Colour themes: press t in the player, or --theme wallpaper to paint with the
colours of your desktop background. Terminal themes (terminal, konsole,
ptyxis, gnome-terminal, velocitty, gtk) follow your terminal palette.
Add your own themes in %s.
Audio needs mpv, ffplay, or mplayer. Run `+"`mangoamp --doctor`"+` to check this system.
Config lives in %s.
`, customStationsPath(), themesPath(), configLocation())
}

func configLocation() string {
	path, err := config.Path()
	if err != nil {
		return "~/.config/mangoamp/config.json"
	}
	return path
}
