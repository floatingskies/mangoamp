// Package stations holds the live radio channels Mangoamp can tune in to.
//
// The built-in channels come from two sources: the cliamp radio channels,
// minus the Omarchy channel, and a wide selection of SomaFM channels.
// Users can add their own channels, including Omarchy's, in a stations.json
// file next to the config.
package stations

import (
	"fmt"
	"strconv"
	"strings"
)

// Station is one always-on radio channel.
type Station struct {
	Slug        string
	Name        string
	Genre       string
	Tag         string // short label for the station list
	Description string
	Stream      string
	Accent      string // terminal-friendly hex colour
}

// All returns every built-in station, in the same order as cliamp's line-up.
// The returned slice is a copy; callers may sort or filter it freely.
func All() []Station {
	out := make([]Station, len(builtin))
	copy(out, builtin)
	return out
}

// Count reports how many stations ship with Mangoamp.
func Count() int { return len(builtin) }

// BySlug looks a station up by its stable slug.
func BySlug(slug string) (Station, bool) {
	return BySlugIn(builtin, slug)
}

// BySlugIn looks a station up by slug in the given line-up.
func BySlugIn(list []Station, slug string) (Station, bool) {
	for _, s := range list {
		if strings.EqualFold(s.Slug, slug) {
			return s, true
		}
	}
	return Station{}, false
}

// Resolve accepts a slug, a station name, or a 1-based station number and
// returns the matching built-in station.
func Resolve(arg string) (Station, bool) {
	return ResolveIn(builtin, arg)
}

// ResolveIn is Resolve against an arbitrary line-up, so custom stations can
// be picked from the command line too.
func ResolveIn(list []Station, arg string) (Station, bool) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return Station{}, false
	}
	if s, ok := BySlugIn(list, arg); ok {
		return s, true
	}
	if n, err := strconv.Atoi(arg); err == nil && n >= 1 && n <= len(list) {
		return list[n-1], true
	}
	for _, s := range list {
		if strings.EqualFold(s.Name, arg) {
			return s, true
		}
	}
	needle := strings.ToLower(arg)
	for _, s := range list {
		if strings.Contains(strings.ToLower(s.Name), needle) {
			return s, true
		}
	}
	return Station{}, false
}

// Index returns the position of a station in All, or -1.
func Index(slug string) int {
	for i, s := range builtin {
		if s.Slug == slug {
			return i
		}
	}
	return -1
}

func (s Station) String() string {
	return fmt.Sprintf("%s (%s)", s.Name, s.Genre)
}

// builtin is the full line-up: cliamp first, then SomaFM.
var builtin = buildLineUp()

func buildLineUp() []Station {
	out := make([]Station, 0, len(cliampLineUp)+len(somaLineUp))
	out = append(out, cliampLineUp...)
	out = append(out, somaLineUp...)
	return out
}

// cliampLineUp mirrors https://radio.cliamp.stream/stations as of December
// 2026, with the Omarchy channel removed.
var cliampLineUp = []Station{
	{
		Slug:        "lofi",
		Name:        "Lofi",
		Genre:       "Lo-fi · Chillhop",
		Tag:         "chill",
		Description: "Lofi 24/7 with StreamBeats",
		Stream:      "https://radio.cliamp.stream/lofi/stream",
		Accent:      "#BDA6FF",
	},
	{
		Slug:        "meditative",
		Name:        "Meditative",
		Genre:       "Meditative Ambient",
		Tag:         "ambient",
		Description: "Calm ambient instrumentals for focus and rest",
		Stream:      "https://radio.cliamp.stream/meditative/stream",
		Accent:      "#F7B9BD",
	},
	{
		Slug:        "synthwave",
		Name:        "Synthwave",
		Genre:       "Retrowave",
		Tag:         "retro",
		Description: "Synthwave 24/7 with StreamBeats",
		Stream:      "https://radio.cliamp.stream/synthwave/stream",
		Accent:      "#F4A3E5",
	},
	{
		Slug:        "edm",
		Name:        "EDM",
		Genre:       "Electronic",
		Tag:         "dance",
		Description: "EDM 24/7 with StreamBeats",
		Stream:      "https://radio.cliamp.stream/edm/stream",
		Accent:      "#75DCFF",
	},
	{
		Slug:        "chiptune",
		Name:        "Chiptunes",
		Genre:       "8-bit",
		Tag:         "8-bit",
		Description: "8-bit and tracker music, all Creative Commons",
		Stream:      "https://radio.cliamp.stream/chiptune/stream",
		Accent:      "#B1E777",
	},
	{
		Slug:        "amiga",
		Name:        "Amiga",
		Genre:       "MOD · Tracker",
		Tag:         "tracker",
		Description: "Amiga tracker modules from the demoscene",
		Stream:      "https://radio.cliamp.stream/amiga/stream",
		Accent:      "#FFB97A",
	},
	{
		Slug:        "ncs",
		Name:        "NCS",
		Genre:       "NoCopyrightSounds",
		Tag:         "ncs",
		Description: "NoCopyrightSounds · top tracks 24/7",
		Stream:      "https://radio.cliamp.stream/ncs/stream",
		Accent:      "#FD90A8",
	},
	{
		Slug:        "ncs-house",
		Name:        "NCS House",
		Genre:       "House",
		Tag:         "house",
		Description: "NoCopyrightSounds · house 24/7",
		Stream:      "https://radio.cliamp.stream/ncs-house/stream",
		Accent:      "#7FE4CC",
	},
	{
		Slug:        "ncs-dubstep",
		Name:        "NCS Dubstep",
		Genre:       "Dubstep",
		Tag:         "dubstep",
		Description: "NoCopyrightSounds · dubstep 24/7",
		Stream:      "https://radio.cliamp.stream/ncs-dubstep/stream",
		Accent:      "#AD9AFF",
	},
	{
		Slug:        "ncs-dnb",
		Name:        "NCS Drum & Bass",
		Genre:       "Drum & Bass",
		Tag:         "dnb",
		Description: "NoCopyrightSounds · drum & bass 24/7",
		Stream:      "https://radio.cliamp.stream/ncs-dnb/stream",
		Accent:      "#A0E797",
	},
	{
		Slug:        "ncs-trap",
		Name:        "NCS Trap",
		Genre:       "Trap",
		Tag:         "trap",
		Description: "NoCopyrightSounds · trap 24/7",
		Stream:      "https://radio.cliamp.stream/ncs-trap/stream",
		Accent:      "#F7C674",
	},
	{
		Slug:        "ncs-phonk",
		Name:        "NCS Phonk",
		Genre:       "Phonk",
		Tag:         "phonk",
		Description: "NoCopyrightSounds · phonk 24/7",
		Stream:      "https://radio.cliamp.stream/ncs-phonk/stream",
		Accent:      "#FF8FBF",
	},
	{
		Slug:        "ncs-pop",
		Name:        "NCS Pop",
		Genre:       "Pop",
		Tag:         "pop",
		Description: "NoCopyrightSounds · pop 24/7",
		Stream:      "https://radio.cliamp.stream/ncs-pop/stream",
		Accent:      "#82DBFF",
	},
	{
		Slug:        "ncs-chill",
		Name:        "NCS Chill",
		Genre:       "Chill",
		Tag:         "chill",
		Description: "NoCopyrightSounds · chill 24/7",
		Stream:      "https://radio.cliamp.stream/ncs-chill/stream",
		Accent:      "#C2E680",
	},
}

// soma builds a SomaFM channel. Every channel is a 128 kbit/s MP3 stream on
// the ice1 host, and every stream carries ICY metadata, so the now-playing
// title arrives the same way as on the cliamp channels.
func soma(id, slug, name, genre, tag, description, accent string) Station {
	return Station{
		Slug:        slug,
		Name:        name,
		Genre:       genre,
		Tag:         tag,
		Description: description,
		Stream:      "https://ice1.somafm.com/" + id + "-128-mp3",
		Accent:      accent,
	}
}

// somaLineUp is a cross-section of https://somafm.com/channels: rock, folk,
// metal, and a spread of other styles. The list follows the SomaFM channel
// order loosely, with the louder channels first and the slow ones last.
var somaLineUp = []Station{
	soma("indiepop", "indie-pop", "Indie Pop", "Indie Pop · Rock", "indie",
		"Indie pop, new and classic favourites", "#FF8FA3"),
	soma("digitalis", "digitalis", "Digitalis", "Alt Rock", "alt",
		"Digitally affected analog rock for the agitated heart", "#9BE564"),
	soma("seventies", "left-coast-70s", "Left Coast 70s", "70s Album Rock", "70s",
		"Mellow album rock from the Seventies", "#F4B942"),
	soma("poptron", "poptron", "PopTron", "Electropop", "electro",
		"Electropop and indie dance rock with sparkle", "#FF7AC6"),
	soma("u80s", "underground-80s", "Underground 80s", "Synthpop · New Wave", "80s",
		"Early 80s UK synthpop and a bit of new wave", "#7DD3FC"),
	soma("brfm", "black-rock", "Black Rock FM", "Desert Rock", "playa",
		"Eclectic sounds from the Black Rock Desert, year round", "#E07A5F"),
	soma("metal", "metal-detector", "Metal Detector", "Metal", "metal",
		"Black to doom, prog to sludge, thrash to post", "#C7CCD1"),
	soma("doomed", "doomed", "Doomed", "Doom · Industrial", "doom",
		"Dark industrial and ambient music for the abyss", "#B27BE0"),
	soma("folkfwd", "folk-forward", "Folk Forward", "Indie Folk · Alt-folk", "folk",
		"Indie folk, alt-folk and the occasional folk classics", "#C7A17A"),
	soma("bootliquor", "boot-liquor", "Boot Liquor", "Americana Roots", "roots",
		"Americana for cowhands, cowpokes, and cowtippers", "#D9A05B"),
	soma("thistle", "thistle-radio", "ThistleRadio", "Celtic · Folk", "celtic",
		"Music from Celtic roots and branches", "#8FBF6B"),
	soma("reggae", "heavyweight-reggae", "Heavyweight Reggae", "Reggae · Ska", "reggae",
		"Reggae, ska, and rocksteady, classic and deep", "#7FD98F"),
	soma("7soul", "seven-inch-soul", "Seven Inch Soul", "Vintage Soul", "soul",
		"Vintage soul tracks from the original 45 RPM vinyl", "#E8B45A"),
	soma("sonicuniverse", "sonic-universe", "Sonic Universe", "Avant-garde Jazz", "jazz",
		"Jazz with eclectic, avant-garde takes", "#F2A0B5"),
	soma("n5md", "n5md", "n5MD Radio", "Post-rock · Ambient", "postrock",
		"Emotional experiments in modern composition", "#A8C4D9"),
	soma("groovesalad", "groove-salad", "Groove Salad", "Ambient Downtempo", "groove",
		"A nicely chilled plate of ambient and downtempo beats", "#A8D8A0"),
	soma("dronezone", "drone-zone", "Drone Zone", "Ambient", "drone",
		"Atmospheric textures, served best chilled", "#9FB8D9"),
	soma("deepspaceone", "deep-space-one", "Deep Space One", "Space Ambient", "space",
		"Deep ambient, experimental, and space music", "#8AA9FF"),
	soma("spacestation", "space-station", "Space Station Soma", "Electronic", "cosmic",
		"Spaced-out ambient and mid-tempo electronics", "#7FD1E8"),
	soma("cliqhop", "cliqhop", "cliqhop idm", "IDM", "idm",
		"Blips and beeps backed mostly with beats", "#B0E0A8"),
	soma("beatblender", "beat-blender", "Beat Blender", "Deep House", "deep",
		"A late-night blend of deep house and downtempo chill", "#7FB6E8"),
	soma("fluid", "fluid", "Fluid", "Instrumental Hiphop", "hiphop",
		"Instrumental hiphop, future soul, and beats", "#C6A8FF"),
	soma("thetrip", "the-trip", "The Trip", "Progressive House", "trance",
		"Progressive house and trance, tip top tunes", "#6FCFC0"),
	soma("dubstep", "dub-step", "Dub Step Beyond", "Dubstep · Bass", "bass",
		"Dubstep, dub, and deep bass", "#A0B4FF"),
	soma("defcon", "defcon-radio", "DEF CON Radio", "Hacker Electronic", "hacker",
		"Music for hacking, the year-round DEF CON channel", "#7CF2C4"),
	soma("vaporwaves", "vaporwaves", "Vaporwaves", "Vaporwave", "vapor",
		"All vaporwave, all the time", "#FFB3E6"),
	soma("bossa", "bossa-beyond", "Bossa Beyond", "Bossa Nova", "bossa",
		"Silky, laid-back Brazilian rhythms", "#F4D06F"),
	soma("suburbsofgoa", "suburbs-of-goa", "Suburbs of Goa", "World · Asian Beats", "desi",
		"Desi-influenced Asian world beats and beyond", "#F0A868"),
	soma("tikitime", "tiki-time", "Tiki Time", "Tiki · Exotica", "tiki",
		"Classic tiki and vintage island rhythms", "#E8C07D"),
	soma("secretagent", "secret-agent", "Secret Agent", "Spy Lounge", "spy",
		"The soundtrack for your stylish, dangerous life", "#C9A7EB"),
}
