// Command mangoamp is a small, always-on radio for the terminal.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"

	"mangoamp/internal/config"
	"mangoamp/internal/stations"
	"mangoamp/internal/tui"
)

var version = "0.1.0"

func main() {
	var (
		list       = flag.Bool("list", false, "list the built-in stations and exit")
		showVer    = flag.Bool("version", false, "print the version and exit")
		stationArg = flag.String("station", "", "station to select (slug, name, or number)")
		play       = flag.Bool("play", false, "start playing as soon as Mangoamp opens")
		volume     = flag.Int("volume", -1, "initial volume, 0-100 (default: remembered)")
		playerPref = flag.String("player", "", "audio backend: mpv or ffplay (default: auto)")
	)
	flag.Usage = usage
	flag.Parse()

	if *showVer {
		fmt.Printf("mangoamp %s\n", version)
		return
	}
	if *list {
		printStations()
		return
	}

	startSlug := ""
	autoPlay := *play
	if *stationArg != "" {
		st, ok := stations.Resolve(*stationArg)
		if !ok {
			fmt.Fprintf(os.Stderr, "mangoamp: unknown station %q\n", *stationArg)
			fmt.Fprintln(os.Stderr, "run `mangoamp --list` to see the line-up")
			os.Exit(2)
		}
		startSlug = st.Slug
	}
	if flag.NArg() > 0 {
		if *stationArg != "" {
			fmt.Fprintln(os.Stderr, "mangoamp: use either --station or a positional station, not both")
			os.Exit(2)
		}
		st, ok := stations.Resolve(flag.Arg(0))
		if !ok {
			fmt.Fprintf(os.Stderr, "mangoamp: unknown station %q\n", flag.Arg(0))
			fmt.Fprintln(os.Stderr, "run `mangoamp --list` to see the line-up")
			os.Exit(2)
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

	cfg, _, cfgErr := config.Load()
	notice, noticeErr := "", false
	if cfgErr != nil {
		notice = "config: " + cfgErr.Error()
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

func printStations() {
	fmt.Printf("MANGOAMP %s · %d live stations\n\n", version, stations.Count())
	fmt.Printf("  #  %-16s %-24s %s\n", "STATION", "GENRE", "STREAM")
	fmt.Printf("  ─  %-16s %-24s %s\n",
		strings.Repeat("─", 16), strings.Repeat("─", 24), strings.Repeat("─", 6))
	for i, s := range stations.All() {
		fmt.Printf(" %2d  %-16s %-24s %s\n", i+1, s.Name, s.Genre, s.Stream)
	}
	fmt.Printf("\nStations from radio.cliamp.stream. The Omarchy channel is not included.\n")
	fmt.Printf("Tune in directly: mangoamp lofi\n")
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
Requires mpv or ffplay for audio. Config lives in %s.
`, configLocation())
}

func configLocation() string {
	path, err := config.Path()
	if err != nil {
		return "~/.config/mangoamp/config.json"
	}
	return path
}
