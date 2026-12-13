# 🥭 Mangoamp

**Ripe radio for the terminal.**

Mangoamp is a small, always-on radio player for the terminal. It streams a
curated line-up of live channels and paints an orchard of mango-coloured
panels around them: a station list, an *ON AIR* display, a dancing spectrum,
and a marquee for the current track.

It is written in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea)
and [Lip Gloss](https://github.com/charmbracelet/lipgloss). Audio is handed to
`mpv` or `ffplay`; track titles are read over a second connection so the
now-playing line keeps moving even while audio is paused.

```
   ▄█████▄    MANGOAMP  v0.1.0
  █████████   ripe radio · 14 live stations
   ▀█████▀    ────────────────────────────────
╭─ THE ORCHARD · 14 ─────────────────────╮ ╭─ ON AIR ──────────────────────────────╮
│● 01 Lofi                        chill  │ │● LIVE                          128 kbps│
│  02 Meditative                ambient  │ │                                       │
│  03 Synthwave                   retro  │ │● LOFI                                 │
│  04 EDM                         dance  │ │  Lo-fi · Chillhop                     │
│  05 Chiptunes                   8-bit  │ │Lofi 24/7 with StreamBeats             │
│  06 Amiga                     tracker  │ │                                       │
│  07 NCS                           ncs  │ │NOW PLAYING                            │
│  08 NCS House                   house  │ │Ketsa - Lofi Hip Hop Mix 4             │
│  09 NCS Dubstep               dubstep ✦│ │                                       │
│  10 NCS Drum & Bass               dnb  │ │▁▂▄▆█▇▅▃▂▁▂▄▆████▆▄▂▁▂▃▅▇█▇▅▃▂▁▂▄▆▇█▇▅▃  │
│  11 NCS Trap                     trap  │ │                                       │
│  12 NCS Phonk                   phonk  │ │VOL  ▰▰▰▰▰▰▰▱▱▱▱▱  70%                 │
│  13 NCS Pop                       pop  │ │TUNED  04:12                           │
│  14 NCS Chill                   chill  │ │                                       │
╰────────────────────────────────────────╯ ╰───────────────────────────────────────╯
 ● ON AIR · Lofi                              ffplay · 70%
 space tune/pause  s stop  j/k move  / find  f pick  -/+ vol  m mute  ? keys  q quit
```

The layout adapts: side by side on wide terminals, an on-air strip above the
list on medium ones, and a compact list-only view when space is tight.

## Install

One line:

```sh
curl -fsSL https://raw.githubusercontent.com/floatingskies/mangoamp/main/install.sh | sh
```

The installer detects your OS and architecture, downloads the latest release
from GitHub, verifies its checksum, and drops the `mangoamp` binary in
`~/.local/bin`. Pin a version or choose a directory with:

```sh
MANGOAMP_VERSION=v0.1.0 \
MANGOAMP_INSTALL_DIR="$HOME/bin" \
  sh -c "$(curl -fsSL https://raw.githubusercontent.com/floatingskies/mangoamp/main/install.sh)"
```

### Audio

Mangoamp does not decode audio itself. It drives one of:

- [`mpv`](https://mpv.io/) — preferred when present
- [`ffplay`](https://ffmpeg.org/) — used as a fallback

```sh
# Debian / Ubuntu
sudo apt install mpv
# Fedora
sudo dnf install mpv
# macOS
brew install mpv
```

If neither is installed the interface still runs; it will tell you what is
missing and let you browse the line-up.

### From source

```sh
go install github.com/floatingskies/mangoamp@latest
```

or clone and build:

```sh
git clone https://github.com/floatingskies/mangoamp
cd mangoamp
make run
```

Requires Go 1.24 or newer.

## Use

```sh
mangoamp            # open the orchard
mangoamp lofi       # tune in to Lofi immediately
mangoamp --play ncs-chill
mangoamp --list     # print the line-up and exit
mangoamp --version
```

A station can be given by slug (`lofi`), name (`NCS Chill`), or number (`14`).

### Keys

| Key | Action |
| --- | --- |
| `space` / `enter` | tune in, pause, resume |
| `s` | stop the stream |
| `j` `k` / arrows | move through the orchard |
| `[` `]` | previous / next station |
| `r` | surprise me |
| `/` | find by name, genre, or word |
| `enter` (while finding) | keep the filter |
| `esc` | clear the filter / close help |
| `ctrl+u` | reset the filter input |
| `f` | pick / unpick a favourite (✦) |
| `-` `+` | volume down / up |
| `m` | mute |
| `?` | show keys |
| `q` | quit |

### Flags

| Flag | Meaning |
| --- | --- |
| `--list` | print the stations and exit |
| `--station <name>` | station to select on launch |
| `--play` | start playing as soon as Mangoamp opens |
| `--volume <0-100>` | initial volume (otherwise remembered) |
| `--player <mpv\|ffplay>` | force an audio backend |
| `--version` | print the version and exit |

## Stations

Fourteen live channels, all from
[radio.cliamp.stream](https://radio.cliamp.stream/stations):

| # | Station | Genre |
| --- | --- | --- |
| 1 | Lofi | Lo-fi · Chillhop |
| 2 | Meditative | Meditative Ambient |
| 3 | Synthwave | Retrowave |
| 4 | EDM | Electronic |
| 5 | Chiptunes | 8-bit |
| 6 | Amiga | MOD · Tracker |
| 7 | NCS | NoCopyrightSounds |
| 8 | NCS House | House |
| 9 | NCS Dubstep | Dubstep |
| 10 | NCS Drum & Bass | Drum & Bass |
| 11 | NCS Trap | Trap |
| 12 | NCS Phonk | Phonk |
| 13 | NCS Pop | Pop |
| 14 | NCS Chill | Chill |

The Omarchy channel is intentionally not included.

## Configuration

Favourites, the last station, volume, and mute are stored as JSON at:

```
$XDG_CONFIG_HOME/mangoamp/config.json   # usually ~/.config/mangoamp/config.json
```

The file is written atomically and is safe to edit while Mangoamp is closed.

## Build

```sh
make build     # ./mangoamp
make test      # go test ./...
make vet       # go vet ./...
make fmt       # gofmt -w .
make install   # into $GOBIN or ~/.local/bin
make release   # cross-compiled archives in dist/
```

Releases are built by GitHub Actions for Linux, macOS, and Windows on `amd64`
and `arm64` whenever a `v*` tag is pushed.

## Credits

Station streams and metadata are provided by
[radio.cliamp.stream](https://radio.cliamp.stream). Mangoamp is an independent
project inspired by the terminal-radio genre; it is **not affiliated with
cliamp or Omarchy**.

Audio playback is delegated to `mpv` or `ffplay`.

## License

[MIT](LICENSE) © 2026 floatingskies
