# 🥭 Mangoamp

**Ripe radio for the terminal.**

Mangoamp is a small, always-on radio player for the terminal. It streams a
curated line-up of live channels and paints an orchard of mango-coloured
panels around them: a station list, an *ON AIR* display, a dancing spectrum,
and a marquee for the current track.

It is written in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea)
and [Lip Gloss](https://github.com/charmbracelet/lipgloss). Audio is handed to
`mpv`, `ffplay`, or `mplayer`; track titles are read over a second connection
so the now-playing line keeps moving even while audio is paused. With `mpv`,
volume and pause go to the running stream over a control socket, so the music
never restarts for a volume change.

```
┏━[ MANGOAMP ]━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━ ● LIVE 128kbps ━┓
  MANGOAMP  v0.6.0  ·  ripe radio · 44 stations          ♪ StreamBeats — Mango Sunset (Extended Mix)
┏━ CHANNELS · 14 ━━━━━━━━━━━━━━━━━━━━━━━━┓ ┏━ ON AIR ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┓
┃● 01 Lofi                        chill  ┃ ┃● LIVE                                         128 kbps┃
┃  02 Meditative                ambient  ┃ ┃                                                       ┃
┃  03 Synthwave                   retro  ┃ ┃● LOFI                                                 ┃
┃  04 EDM                         dance  ┃ ┃  Lo-fi · Chillhop                                     ┃
┃  05 Chiptunes                   8-bit  ┃ ┃                                                       ┃
┃  06 Amiga                     tracker  ┃ ┃NOW PLAYING                                            ┃
┃  07 NCS                           ncs  ┃ ┃StreamBeats — Mango Sunset (Extended Mix)              ┃
┃  08 NCS House                   house  ┃ ┃                                                       ┃
┃  09 NCS Dubstep               dubstep  ┃ ┃                                                       ┃
┃  10 NCS Drum & Bass               dnb  ┃ ┃                                                       ┃
┃  11 NCS Trap                     trap  ┃ ┃                                                       ┃
┃  12 NCS Phonk                   phonk  ┃ ┃                                                       ┃
┃  13 NCS Pop                       pop  ┃ ┃                                                       ┃
┃  14 NCS Chill                   chill  ┃ ┃                                                       ┃
┃                                        ┃ ┃             ▁▃▆▇███▆▅▃▂▂▂▃▄▅▆▇▆▅▃▁         ▁▂▃▃▂▁     ┃
┃                                        ┃ ┃▆▇██▇▆▅▄▃▃▄▅▇██████████████████████▆▄▂▁▁▂▃▅▇██████▇▆▅▄▃┃
┃                                        ┃ ┃                                                       ┃
┃                                        ┃ ┃VOL  ▰▰▰▰▰▰▰▰▱▱▱▱  70%                                 ┃
┃                                        ┃ ┃  ◀◀  ❚❚  ■  ▶▶                                   03:20┃
┗━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┛ ┗━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┛
┏━ PLAYLIST · LOFI · 8 ↓ ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┓ ┏━ TRACK ━━━━━━━━━━━━━━━━━━━━━━━━━━━┓
┃  19:21  Philanthrope — Bloom                                 ┃ ┃ARTIST   Philanthrope              ┃
┃  19:25  Aso — Seasons                                        ┃ ┃TITLE    Bloom                     ┃
┃  19:29  L'Indécis — Soulful                                  ┃ ┃STATION  Lofi                      ┃
┃  19:33  Sátyr — Orchard Walk                                 ┃ ┃HEARD    19:21                     ┃
┃  19:37  Blue Wednesday — Perks                               ┃ ┃                                   ┃
┃  19:41  Kudasaibeats — Green Tea                             ┃ ┃                                   ┃
┗━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┛ ┗━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━┛
● ON AIR · Lofi                                                                            mpv · 70%
space tune/pause  tab pane  j/k move  x playlist  / find  f pick  -/+ vol  ? keys  q quit
```

The layout adapts: side by side with a playlist window on wide terminals, an
on-air strip above the list on medium ones, and a compact list-only view when
space is tight. `tab` moves the keys between the channel list and the playlist,
and `x` grows the playlist. The spectrum eases between frames, and the clock
slows right down when nothing is playing so an idle Mangoamp uses almost no CPU.

A live stream cannot skip to the next song. What Mangoamp can do is remember
the titles the station announces: the playlist fills as you listen, you browse
it with `tab` and `j` `k`, and `f` picks a song you want to find again.

Press `b` to show the *MUSIC* browser and choose a station from the radio's
line-up. `o` switches between an organized list (grouped by genre and name)
and a random order; `enter` tunes the station under the cursor, `j` `k` move,
`f` picks it, and `b` hides the browser again. While it is shown, `tab` cycles
through channels, playlist, and music browser.

The *TRACK* window explains the song under the cursor: artist and title, split
apart at the dash, the station that played it, and the hour it started. On a
narrow terminal it leaves room for the playlist and the status line keeps the
details.

## Install

One line:

```sh
curl -fsSL https://raw.githubusercontent.com/floatingskies/mangoamp/main/install.sh | sh
```

The installer detects your OS and architecture, asks which edition you want,
downloads the latest release from GitHub, verifies its checksum, and installs
the binary in `~/.local/bin`.

- **TUI** (default) — the original terminal radio, binary `mangoamp`
- **GUI** — the desktop window edition (Go + [DemiGlass](https://github.com/DemiCloud/DemiGlass),
  Linux only), binary `mangoamp-gui`

The GUI edition also installs a local desktop entry at
`~/.local/share/applications/io.github.floatingskies.Mangoamp.desktop` and a
freedesktop icon theme entry (`mangoamp`) rendered from the mango emoji into
PNG sizes from 16×16 to 512×512, so panels, docks and the GNOME dash show the
same mango icon on X11 and Wayland.

When no terminal is attached (for example `curl ... | sh`) the installer
chooses TUI. Set `MANGOAMP_EDITION=tui` or `MANGOAMP_EDITION=gui` (`gtk` is
still accepted) to skip the question, pin a version, or choose a directory
with:

```sh
MANGOAMP_EDITION=gui \
MANGOAMP_VERSION=v0.6.0 \
MANGOAMP_INSTALL_DIR="$HOME/bin" \
  sh -c "$(curl -fsSL https://raw.githubusercontent.com/floatingskies/mangoamp/main/install.sh)"
```

### Audio

Mangoamp does not decode audio itself. It drives one of:

- [`mpv`](https://mpv.io/) — preferred; also enables live volume and pause
- [`ffplay`](https://ffmpeg.org/) — from the ffmpeg package
- [`mplayer`](https://mplayerhq.hu/) — a small fallback

```sh
# Arch, Omarchy, Manjaro
sudo pacman -S mpv
# Debian / Ubuntu
sudo apt install mpv
# Fedora
sudo dnf install mpv
# openSUSE
sudo zypper install mpv
# Alpine
sudo apk add mpv
# Void
sudo xbps-install -S mpv
# macOS
brew install mpv
```

If none is installed the interface still runs; it will tell you what is
missing and let you browse the line-up. Run `mangoamp --doctor` to see what
Mangoamp finds on this machine.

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

Requires Go 1.26 or newer.

The desktop GUI lives in `gui/` and is written in Go with
[DemiGlass](https://github.com/DemiCloud/DemiGlass), a cross-platform desktop
GUI toolkit for Go with no cgo. It needs no Rust or GTK packages:

```sh
make build-gui      # go build -o mangoamp-gui ./gui
make test-gui       # go test ./gui/...
make gui            # open the window
make install-gui    # binary + .desktop entry + freedesktop mango icon
```

`mangoamp-gui` follows the desktop's light or dark colour scheme with a full
palette for each mode, so widgets never mix the two. It shares `config.json`,
`stations.json`, `playlist.json`, favorites, picked songs, last station,
volume, mute, and theme with the TUI. The window has the same animated
spectrum visualizer as the TUI, the Winamp-style transport (previous, 
play/pause, stop, next) with elapsed time, a recent-tracks list with song
favorites, and the music browser in organized or random order.

GUI keys match the TUI: `space` play/pause, `enter` tune in or favorite the
selected song, `s` stop, `f` favorite, `m` mute, `-`/`+` volume, `r` surprise
station, `[`/`]` previous/next, `1`-`9` quick tune, `/` find, `b` show/hide
the music browser, `o` organized/random order, `t`/`T` cycle themes (Mango,
Wallpaper, Catppuccin, Gruvbox, Nord, Tokyo Night), `ctrl+tab` switch panes
(plain `tab` moves the toolkit focus between controls), `j`/`k` or arrows
move, `g`/`G` first/last, and `?` opens the key sheet. The tooltip of each
button also shows its key.

The Wallpaper theme in the window uses the same detection and palette
extraction as the TUI (see [Colours from the wallpaper](#colours-from-the-wallpaper)):
it reads the desktop background, checks for changes every 30 seconds, and
falls back to Mango with a notice when no wallpaper can be found. Set
`MANGOAMP_WALLPAPER=/path/to/image` to pick the image yourself.

`mangoamp-gui` accepts `--station <slug|name|number>`, `--play`, `--player
<mpv|ffplay|mplayer>`, `--version`, and `--help`. Live song titles are read
over an ICY side connection with every backend; pause and live volume use
mpv's control socket when it is available, and ffplay and mplayer still play
and fall back gracefully.

## Use

```sh
mangoamp            # open the orchard
mangoamp lofi       # tune in to Lofi immediately
mangoamp --play ncs-chill
mangoamp --list     # print the line-up and exit
mangoamp --version

mangoamp-gui        # open the desktop window (Go + DemiGlass)
mangoamp-gui lofi   # open and tune in to Lofi
mangoamp-gui --station lofi --play
```

A station can be given by slug (`lofi`), name (`NCS Chill`), or number (`14`).
Custom stations are resolved the same way.

### Omarchy and other distributions

The installer is a plain POSIX shell script and the binary is static, so the
same release runs on Arch and [Omarchy](https://omarchy.org), Debian, Fedora,
openSUSE, Alpine, Void, and macOS. Mangoamp only needs a terminal and one audio
player. On Omarchy, `mpv` is already installed, so the installer is enough:

```sh
curl -fsSL https://raw.githubusercontent.com/floatingskies/mangoamp/main/install.sh | sh
mangoamp --doctor
```

Mangoamp reads the XDG directories, follows `MANGOAMP_PLAYER`, and sends
`SIGTERM`/`SIGHUP` to a clean exit, so it also works from a window manager
key binding.

### Keys

| Key | Action |
| --- | --- |
| `space` / `enter` | tune in, pause, resume |
| `s` | stop the stream |
| `tab` | move the keys between channels, playlist, and music browser |
| `j` `k` / arrows | move in the focused window (`j` back, `k` forward) |
| `b` | show or hide the music browser |
| `o` | organized list or random order in the music browser |
| `x` | grow or shrink the playlist |
| `1`-`9` | tune the nth channel at once |
| `[` `]` | previous / next station |
| `r` | surprise me |
| `/` | find by name, genre, or word |
| `enter` (while finding) | keep the filter |
| `esc` | clear the filter / close help |
| `ctrl+u` | reset the filter input |
| `f` | pick a channel (✦) or a song (★) |
| `-` `+` | volume down / up |
| `m` | mute |
| `t` / `T` | next / previous colour theme |
| `?` | show keys |
| `q` | quit |

### Flags

| Flag | Meaning |
| --- | --- |
| `--list` | print the stations and exit |
| `--station <name>` | station to select on launch |
| `--play` | start playing as soon as Mangoamp opens |
| `--volume <0-100>` | initial volume (otherwise remembered) |
| `--player <mpv\|ffplay\|mplayer>` | force an audio backend |
| `--theme <name>` | colour theme for this run (`wallpaper`, `terminal`, `konsole`, `ptyxis`, `gnome-terminal`, `velocitty`, `gtk`, `nord`, a file theme...) |
| `--themes` | list the colour themes and exit |
| `--doctor` | check audio, config, and stations, then exit |
| `--version` | print the version and exit |

## Stations

Forty-four live channels. The first fourteen come from
[radio.cliamp.stream](https://radio.cliamp.stream/stations). The rest come
from [SomaFM](https://somafm.com), and they add rock, folk, metal, and a wide
spread of other styles:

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
| 15 | Indie Pop | Indie Pop · Rock |
| 16 | Digitalis | Alt Rock |
| 17 | Left Coast 70s | 70s Album Rock |
| 18 | PopTron | Electropop |
| 19 | Underground 80s | Synthpop · New Wave |
| 20 | Black Rock FM | Desert Rock |
| 21 | Metal Detector | Metal |
| 22 | Doomed | Doom · Industrial |
| 23 | Folk Forward | Indie Folk · Alt-folk |
| 24 | Boot Liquor | Americana Roots |
| 25 | ThistleRadio | Celtic · Folk |
| 26 | Heavyweight Reggae | Reggae · Ska |
| 27 | Seven Inch Soul | Vintage Soul |
| 28 | Sonic Universe | Avant-garde Jazz |
| 29 | n5MD Radio | Post-rock · Ambient |
| 30 | Groove Salad | Ambient Downtempo |
| 31 | Drone Zone | Ambient |
| 32 | Deep Space One | Space Ambient |
| 33 | Space Station Soma | Electronic |
| 34 | cliqhop idm | IDM |
| 35 | Beat Blender | Deep House |
| 36 | Fluid | Instrumental Hiphop |
| 37 | The Trip | Progressive House |
| 38 | Dub Step Beyond | Dubstep · Bass |
| 39 | DEF CON Radio | Hacker Electronic |
| 40 | Vaporwaves | Vaporwave |
| 41 | Bossa Beyond | Bossa Nova |
| 42 | Suburbs of Goa | World · Asian Beats |
| 43 | Tiki Time | Tiki · Exotica |
| 44 | Secret Agent | Spy Lounge |

`mangoamp --list` prints the same table with the stream URL of each channel.
The Omarchy channel is not in the built-in list. Add it, or any other stream,
with a `stations.json` file (see below).

## Configuration

Favourites, the last station, volume, mute, and the theme are stored as JSON at:

```
$XDG_CONFIG_HOME/mangoamp/config.json   # usually ~/.config/mangoamp/config.json
```

The file is written atomically and is safe to edit while Mangoamp is closed.

The song history of every station is kept in a second file next to it:

```
$XDG_CONFIG_HOME/mangoamp/playlist.json  # last 80 songs per station
```

Each new title is written at once, so a restart keeps the list. Lists are
capped per station, newest first, and the file can be deleted at any time.

### Custom stations

Add your own streams in `$XDG_CONFIG_HOME/mangoamp/stations.json`. A station
with a built-in slug replaces that station; the others are appended. Mangoamp
shows a notice when the file has a mistake, and keeps playing with the
built-in list.

```json
{
  "stations": [
    {
      "slug": "omarchy",
      "name": "Omarchy",
      "genre": "Omarchy Radio",
      "tag": "omarchy",
      "description": "The Omarchy channel",
      "stream": "https://radio.cliamp.stream/omarchy/stream",
      "accent": "#7AA2F7"
    }
  ]
}
```

Only `name` and an http(s) `stream` are required. Missing fields get sensible
defaults. Custom stations work with `--list`, `--station`, the positional
argument, the number keys, and `/` find.

## Themes

Press `t` to cycle the colour themes (`T` goes back). The choice is saved in
`config.json`. `--theme <name>` or `MANGOAMP_THEME` picks one for a single
run; `mangoamp --themes` lists them.

| Theme | Colours |
| --- | --- |
| `mango` | the original ripe-mango palette (default) |
| `wallpaper` | taken from your desktop background |
| `terminal` | the palette of the terminal in use, or its 16 ANSI colours as a fallback |
| `konsole` | the active Konsole profile colour scheme |
| `gnome-terminal` | the default GNOME Terminal profile palette |
| `ptyxis` | the active Ptyxis palette |
| `velocitty` | the active Velocitty palette (Linux Mint 27) |
| `gtk` | colours from the active GTK theme (`@define-color`) |
| `catppuccin` | Latte on light terminals, Mocha on dark ones |
| `gruvbox` | Gruvbox light / dark |
| `nord` | Nord |
| `tokyo-night` | Tokyo Night Day / Night |

Every theme has a light and a dark half; Mangoamp picks the half that
matches the terminal background. `mangoamp --themes` shows a colour swatch
next to each name, so you can see a palette before you pick it. Named terminal
themes (`konsole`, `gnome-terminal`, `ptyxis`, `velocitty`) only appear when
that terminal is installed; `terminal` and `gtk` stay available.

### Colours from your terminal and GTK theme

The `terminal` theme follows the terminal you are running in. It reads the
active palette from installed terminals (Konsole, GNOME Terminal, Ptyxis, or
Velocitty), then the GTK theme colours, and falls back to the terminal's own
16 ANSI colours when none can be read. Velocitty's `Espresso`/`Expresso`
spelling and other installed palette files are tried before that fallback.
Pick a source directly with `--theme konsole`,
`--theme gnome-terminal`, `--theme ptyxis`, `--theme velocitty`, or
`--theme gtk`. Set `MANGOAMP_TERMINAL_SCHEME=konsole` (or another source) to
force one for the `terminal` theme. The palette is checked every 30 seconds,
so changing your terminal scheme repaints Mangoamp too. `mangoamp --doctor`
shows which palette was found.

Each station also keeps its own accent colour. The playing station wears it
in the line-up, on its dot, on the *ON AIR* name, and on the `STATION` line of
the *TRACK* panel. Mangoamp deepens that hue on light terminals, so the
station colours stay readable under every theme.

### Colours from the wallpaper

The `wallpaper` theme finds the dominant colours of your background
(k-means in CIE Lab) and builds a full palette from them. The hues come from
the picture; the lightness of every role is fixed, so text stays readable
whether the wallpaper is a night sky or a white beach.

Mangoamp looks for the wallpaper in this order:

1. `MANGOAMP_WALLPAPER=/path/to/image`
2. Omarchy (`~/.config/omarchy/current/background`)
3. `swww`, `hyprpaper`, pywal/wallust (`~/.cache/wal/wal`)
4. GNOME, Cinnamon, Budgie (`gsettings`), KDE Plasma, XFCE
5. `feh` (`~/.fehbg`) and `nitrogen`
6. macOS (`osascript`) and Windows (registry)

The running desktop (`XDG_CURRENT_DESKTOP`) is asked first, so a stale
`~/.fehbg` cannot win over the picture GNOME or Plasma is showing.

PNG, JPEG, and GIF are read directly. WebP, AVIF, HEIC, JPEG XL, and other
formats work when `ffmpeg` or ImageMagick is installed. The palette is cached
in `$XDG_CACHE_HOME/mangoamp/wallpaper.json`, so the next launch is instant,
and the wallpaper is checked every 30 seconds: change it (or switch Omarchy
theme) and Mangoamp repaints itself. `mangoamp --doctor` shows which picture
was found and the colours taken from it.

### Your own themes

Drop JSON files in `$XDG_CONFIG_HOME/mangoamp/themes/`. The file name is the
theme name, and the theme joins the `t` cycle. A theme extends another one
and changes only the colours it names:

```json
{
  "name": "Night Orchard",
  "extends": "nord",
  "colors": {
    "accent": "#7AA2F7",
    "text": { "light": "#1A1B26", "dark": "#C0CAF5" },
    "selected_bg": "8"
  },
  "viz": ["#F7768E", "#FF9E64", "#E0AF68", "#9ECE6A", "#73DACA"]
}
```

A colour is `"#RRGGBB"`, `"#RGB"`, an ANSI number `"0"`-`"255"`, `""` for
the terminal default, or a `{"light", "dark"}` pair. The roles are:

| Role | Paints |
| --- | --- |
| `accent` | station names, keys, play controls |
| `accent_deep` | paused state, warm edges |
| `secondary` | labels, transport |
| `border` | window frames |
| `muted` | secondary text |
| `faint` | hints, empty bars |
| `text` | song titles |
| `live` | the LIVE badge and errors |
| `selected_bg` / `selected_fg` | the cursor row |
| `title_bg` / `title_fg` | the title strip of the focused window |

`viz` is the spectrum, top to bottom, with 2 to 12 colours.

Wallpaper colours mix with your own: extend `wallpaper` to keep some roles
fixed, or pin a picture instead of the desktop one:

```json
{
  "name": "Orchard Photo",
  "wallpaper": "~/Pictures/orchard.jpg",
  "colors": { "text": "#FFFFFF" }
}
```

A file named after a built-in theme (`mango.json`, `wallpaper.json`...)
adjusts that theme instead of adding a new one. A file with a mistake is
reported and skipped; the other themes still load.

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

Audio playback is delegated to `mpv`, `ffplay`, or `mplayer`. The desktop GUI
uses [DemiGlass](https://github.com/DemiCloud/DemiGlass). Thank you to
DemiCloud (Gorian, the Intel Linux engineer) for DemiGlass.

## License

[MIT](LICENSE) © 2026 floatingskies
