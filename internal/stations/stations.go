// Package stations holds the live radio channels Mangoamp can tune in to.
//
// The built-in channels and stream URLs mirror the cliamp radio channels,
// minus the Omarchy channel. Users can add their own channels, including
// Omarchy's, in a stations.json file next to the config.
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

// builtin mirrors https://radio.cliamp.stream/stations as of December 2026,
// with the Omarchy channel removed.
var builtin = []Station{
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
