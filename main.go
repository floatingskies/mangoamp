// Command mangoamp is a small, always-on radio for the terminal.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"

	"mangoamp/internal/config"
	"mangoamp/internal/player"
	"mangoamp/internal/stations"
	"mangoamp/internal/tui"
)

var version = "0.2.0"

func main() {
	var (
		list       = flag.Bool("list", false, "list the stations and exit")
		doctor     = flag.Bool("doctor", false, "check audio, config, and stations, then exit")
		showVer    = flag.Bool("version", false, "print the version and exit")
		stationArg = flag.String("station", "", "station to select (slug, name, or number)")
		play       = flag.Bool("play", false, "start playing as soon as Mangoamp opens")
		volume     = flag.Int("volume", -1, "initial volume, 0-100 (default: remembered)")
		playerPref = flag.String("player", "", "audio backend: mpv, ffplay, or mplayer (default: auto)")
	)
	flag.Usage = usage
	flag.Parse()

	if *showVer {
		fmt.Printf("mangoamp %s\n", version)
		return
	}

	lineup, stationNotice := loadLineUp()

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
		printDoctor(pref, lineup)
		return
	}

	cfg, _, cfgErr := config.Load()
	notice, noticeErr := "", false
	if cfgErr != nil {
		notice = "config: " + cfgErr.Error()
		noticeErr = true
	}
	if stationNotice != "" {
		if notice != "" {
			notice += " · "
		}
		notice += stationNotice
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

func unknownStation(arg string) {
	fmt.Fprintf(os.Stderr, "mangoamp: unknown station %q\n", arg)
	fmt.Fprintln(os.Stderr, "run `mangoamp --list` to see the line-up")
	os.Exit(2)
}

func printStations(lineup []stations.Station) {
	fmt.Printf("MANGOAMP %s · %d live stations\n\n", version, len(lineup))
	fmt.Printf("  #  %-16s %-24s %s\n", "STATION", "GENRE", "STREAM")
	fmt.Printf("  ─  %-16s %-24s %s\n",
		strings.Repeat("─", 16), strings.Repeat("─", 24), strings.Repeat("─", 6))
	for i, s := range lineup {
		fmt.Printf(" %2d  %-16s %-24s %s\n", i+1, s.Name, s.Genre, s.Stream)
	}
	if extra := len(lineup) - stations.Count(); extra > 0 {
		fmt.Printf("\nIncludes %d custom station(s) from %s.\n", extra, customStationsPath())
	}
	fmt.Printf("\nStations from radio.cliamp.stream. Add your own in stations.json.\n")
	fmt.Printf("Tune in directly: mangoamp lofi\n")
}

// printDoctor explains what Mangoamp found on this machine. It is the quickest
// way to check a fresh distro or desktop session.
func printDoctor(pref string, lineup []stations.Station) {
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
Audio needs mpv, ffplay, or mplayer. Run `+"`mangoamp --doctor`"+` to check this system.
Config lives in %s.
`, customStationsPath(), configLocation())
}

func configLocation() string {
	path, err := config.Path()
	if err != nil {
		return "~/.config/mangoamp/config.json"
	}
	return path
}
