// Package theme describes the colours Mangoamp paints with. A theme is a
// palette of named roles (accent, text, borders, ...) with one colour for
// light terminals and one for dark ones. Themes come from three places: the
// built-in presets, JSON files in the config directory, and the desktop
// wallpaper, from which a palette is extracted on the fly.
package theme

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Slugs of the themes that are always available.
const (
	DefaultSlug       = "mango"
	WallpaperSlug     = "wallpaper"
	TerminalSlug      = "terminal"
	KonsoleSlug       = "konsole"
	GNOMETerminalSlug = "gnome-terminal"
	PtyxisSlug        = "ptyxis"
	VelocittySlug     = "velocitty"
	GTKSlug           = "gtk"
)

// DynamicKind says where a theme takes its palette from.
type DynamicKind int

const (
	// DynamicNone is a theme with its own fixed palette.
	DynamicNone DynamicKind = iota
	// DynamicWallpaper builds the palette from the desktop background.
	DynamicWallpaper
	// DynamicTerminal reads the palette of a terminal emulator or GTK theme.
	DynamicTerminal
)

// maxExtends bounds the "extends" chain so a loop in user files cannot hang.
const maxExtends = 8

// Pair is one colour role: the colour used on light terminals and the one
// used on dark terminals. Each value is "#RRGGBB", an ANSI index "0"-"255",
// or "" for the terminal's own default colour.
//
// In JSON a Pair is either a single string, used for both backgrounds, or an
// object {"light": "...", "dark": "..."}.
type Pair struct {
	Light string `json:"light"`
	Dark  string `json:"dark"`
}

// Same returns a Pair that uses one colour on every background.
func Same(c string) Pair { return Pair{Light: c, Dark: c} }

// UnmarshalJSON accepts a string or a {"light","dark"} object.
func (p *Pair) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		c, err := NormalizeColor(s)
		if err != nil {
			return err
		}
		*p = Same(c)
		return nil
	}
	var raw struct {
		Light *string `json:"light"`
		Dark  *string `json:"dark"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return fmt.Errorf("colour must be \"#RRGGBB\", an ANSI number, or {\"light\",\"dark\"}")
	}
	if raw.Light == nil && raw.Dark == nil {
		return fmt.Errorf("colour object needs \"light\" or \"dark\"")
	}
	// One side missing: reuse the other, it is better than no colour.
	if raw.Light == nil {
		raw.Light = raw.Dark
	}
	if raw.Dark == nil {
		raw.Dark = raw.Light
	}
	light, err := NormalizeColor(*raw.Light)
	if err != nil {
		return err
	}
	dark, err := NormalizeColor(*raw.Dark)
	if err != nil {
		return err
	}
	*p = Pair{Light: light, Dark: dark}
	return nil
}

// NormalizeColor validates a colour and returns it in canonical form:
// "#rgb" grows to "#RRGGBB", hex is upper-cased, ANSI indexes are kept.
func NormalizeColor(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if strings.HasPrefix(s, "#") {
		hex := s[1:]
		if len(hex) == 3 {
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		}
		if len(hex) != 6 {
			return "", fmt.Errorf("colour %q: want #RGB or #RRGGBB", s)
		}
		if _, err := strconv.ParseUint(hex, 16, 32); err != nil {
			return "", fmt.Errorf("colour %q: not hexadecimal", s)
		}
		return "#" + strings.ToUpper(hex), nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 255 {
		return "", fmt.Errorf("colour %q: want #RRGGBB or an ANSI number 0-255", s)
	}
	return strconv.Itoa(n), nil
}

// IsHex reports whether c is a "#RRGGBB" colour (and so can be blended).
func IsHex(c string) bool { return len(c) == 7 && c[0] == '#' }

// Palette is the full set of colour roles the interface uses.
type Palette struct {
	Accent     Pair   `json:"accent"`      // names, keys, play glyphs
	Deep       Pair   `json:"accent_deep"` // paused, warm edges
	Second     Pair   `json:"secondary"`   // labels, transport
	Border     Pair   `json:"border"`      // window frames
	Muted      Pair   `json:"muted"`       // secondary text
	Faint      Pair   `json:"faint"`       // tertiary text, empty bars
	Text       Pair   `json:"text"`        // song titles
	Live       Pair   `json:"live"`        // LIVE badge and errors
	SelectedBg Pair   `json:"selected_bg"` // cursor row background
	SelectedFg Pair   `json:"selected_fg"` // cursor row text
	TitleBg    Pair   `json:"title_bg"`    // focused window title strip
	TitleFg    Pair   `json:"title_fg"`    // text on the title strip
	Viz        []Pair `json:"viz"`         // spectrum rows, top to bottom
}

// Role names a Palette field for theme files.
type Role struct {
	Name string
	Help string
	get  func(*Palette) *Pair
}

// Roles lists every colour a theme file may set, in display order.
var Roles = []Role{
	{"accent", "names, keys, play controls", func(p *Palette) *Pair { return &p.Accent }},
	{"accent_deep", "paused state, warm edges", func(p *Palette) *Pair { return &p.Deep }},
	{"secondary", "labels, transport", func(p *Palette) *Pair { return &p.Second }},
	{"border", "window frames", func(p *Palette) *Pair { return &p.Border }},
	{"muted", "secondary text", func(p *Palette) *Pair { return &p.Muted }},
	{"faint", "hints, empty bars", func(p *Palette) *Pair { return &p.Faint }},
	{"text", "song titles", func(p *Palette) *Pair { return &p.Text }},
	{"live", "LIVE badge, errors", func(p *Palette) *Pair { return &p.Live }},
	{"selected_bg", "cursor row background", func(p *Palette) *Pair { return &p.SelectedBg }},
	{"selected_fg", "cursor row text", func(p *Palette) *Pair { return &p.SelectedFg }},
	{"title_bg", "focused title strip", func(p *Palette) *Pair { return &p.TitleBg }},
	{"title_fg", "text on the title strip", func(p *Palette) *Pair { return &p.TitleFg }},
}

func roleByName(name string) (Role, bool) {
	for _, r := range Roles {
		if r.Name == name {
			return r, true
		}
	}
	return Role{}, false
}

// Clone returns a deep copy, so overrides never touch a shared preset.
func (p Palette) Clone() Palette {
	p.Viz = append([]Pair(nil), p.Viz...)
	return p
}

// Theme is a named palette. A built-in theme carries its palette directly;
// a file theme extends another theme and overrides some roles.
type Theme struct {
	Slug    string
	Name    string
	Extends string
	// Colors overrides roles of the base theme, keyed by Role.Name.
	Colors map[string]Pair
	// Viz replaces the spectrum gradient when it is not empty.
	Viz []Pair
	// Wallpaper pins the image a wallpaper theme reads, instead of the one
	// found on the desktop.
	Wallpaper string
	// Source is "built-in" or the file the theme was read from.
	Source string

	palette        *Palette    // set for built-in themes
	kind           DynamicKind // dynamic source, if any
	terminalSource string      // konsole, ptyxis, gnome-terminal, velocitty, gtk, or auto
}

// Catalog is an ordered list of themes, as the theme key cycles them.
type Catalog []Theme

// Slugify turns a display name or file name into a theme slug.
func Slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	dash := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	return strings.TrimRight(b.String(), "-")
}

// Index returns the position of a theme by slug or name, or -1.
func (c Catalog) Index(name string) int {
	slug := Slugify(name)
	if slug == "" {
		return -1
	}
	for i, t := range c {
		if t.Slug == slug {
			return i
		}
	}
	return -1
}

// Find returns a theme by slug or name.
func (c Catalog) Find(name string) (Theme, bool) {
	if i := c.Index(name); i >= 0 {
		return c[i], true
	}
	return Theme{}, false
}

// Slugs lists the theme slugs in order.
func (c Catalog) Slugs() []string {
	out := make([]string, len(c))
	for i, t := range c {
		out[i] = t.Slug
	}
	return out
}

// chain follows "extends" from slug to a built-in theme. The first element
// is the requested theme, the last the built-in root.
func (c Catalog) chain(slug string) ([]Theme, error) {
	var out []Theme
	seen := map[string]bool{}
	cur := slug
	for range maxExtends {
		t, ok := c.Find(cur)
		if !ok {
			if len(out) == 0 {
				return nil, fmt.Errorf("unknown theme %q", slug)
			}
			return nil, fmt.Errorf("theme %q extends unknown theme %q", out[len(out)-1].Slug, cur)
		}
		if seen[t.Slug] {
			return nil, fmt.Errorf("theme %q extends itself", slug)
		}
		seen[t.Slug] = true
		out = append(out, t)
		if t.palette != nil || t.kind != DynamicNone {
			return out, nil
		}
		cur = t.Extends
		if cur == "" {
			cur = DefaultSlug
		}
	}
	return nil, fmt.Errorf("theme %q: extends chain is too long", slug)
}

// IsWallpaper reports whether the theme takes its colours from a wallpaper.
func (c Catalog) IsWallpaper(slug string) bool {
	ch, err := c.chain(slug)
	return err == nil && ch[len(ch)-1].kind == DynamicWallpaper
}

// IsTerminal reports whether the theme takes its colours from a terminal
// emulator or the GTK theme.
func (c Catalog) IsTerminal(slug string) bool {
	ch, err := c.chain(slug)
	return err == nil && ch[len(ch)-1].kind == DynamicTerminal
}

// IsDynamic reports whether the theme takes its colours from an external
// source (a wallpaper or a terminal palette).
func (c Catalog) IsDynamic(slug string) bool {
	return c.IsWallpaper(slug) || c.IsTerminal(slug)
}

// TerminalSource returns the terminal palette source of a terminal theme:
// "auto", "konsole", "gnome-terminal", "ptyxis", "velocitty", or "gtk".
func (c Catalog) TerminalSource(slug string) string {
	ch, err := c.chain(slug)
	if err != nil {
		return ""
	}
	root := ch[len(ch)-1]
	if root.kind != DynamicTerminal {
		return ""
	}
	if root.terminalSource == "" {
		return "auto"
	}
	return root.terminalSource
}

// WallpaperFor returns the pinned image of a wallpaper theme, or "" when
// the desktop wallpaper should be detected.
func (c Catalog) WallpaperFor(slug string) string {
	ch, err := c.chain(slug)
	if err != nil {
		return ""
	}
	for _, t := range ch {
		if t.Wallpaper != "" {
			return t.Wallpaper
		}
	}
	return ""
}

// Sources carries the palettes that dynamic themes take their colours from.
// A nil field makes that kind of theme fall back to its built-in colours.
type Sources struct {
	Wallpaper *Palette
	Terminal  *Palette
}

// Resolve builds the palette of a theme. wall is the palette extracted from
// the wallpaper; when it is nil a wallpaper theme falls back to Mango.
func (c Catalog) Resolve(slug string, wall *Palette) (Palette, error) {
	return c.ResolveSources(slug, Sources{Wallpaper: wall})
}

// ResolveSources builds the palette of a theme from the given dynamic
// sources. A wallpaper theme without a picture falls back to Mango; a
// terminal theme without a detected palette falls back to the terminal's own
// ANSI colours.
func (c Catalog) ResolveSources(slug string, src Sources) (Palette, error) {
	ch, err := c.chain(slug)
	if err != nil {
		return Mango(), err
	}
	root := ch[len(ch)-1]
	var p Palette
	switch root.kind {
	case DynamicWallpaper:
		if src.Wallpaper != nil {
			p = src.Wallpaper.Clone()
		} else {
			p = Mango()
		}
	case DynamicTerminal:
		if src.Terminal != nil {
			p = src.Terminal.Clone()
		} else {
			p = terminalPalette()
		}
	default:
		if root.palette != nil {
			p = root.palette.Clone()
		} else {
			p = Mango()
		}
	}
	// Apply overrides from the root outwards, so the requested theme wins.
	for i := len(ch) - 1; i >= 0; i-- {
		t := ch[i]
		for name, pair := range t.Colors {
			if r, ok := roleByName(name); ok {
				*r.get(&p) = pair
			}
		}
		if len(t.Viz) > 0 {
			p.Viz = append([]Pair(nil), t.Viz...)
		}
	}
	return p, nil
}

// Merge appends custom themes to the built-ins. A custom theme named after a
// built-in one (nord.json, mango.json, wallpaper.json, ...) adjusts that
// preset: its colours are laid over the built-in palette and its "extends"
// is ignored.
func Merge(base Catalog, custom []Theme) Catalog {
	out := append(Catalog(nil), base...)
	for _, t := range custom {
		if i := out.Index(t.Slug); i >= 0 {
			t.palette = out[i].palette
			t.kind = out[i].kind
			t.terminalSource = out[i].terminalSource
			t.Extends = ""
			if t.Name == t.Slug {
				t.Name = out[i].Name
			}
			out[i] = t
			continue
		}
		out = append(out, t)
	}
	return out
}

// DirName is the folder, inside the config directory, with custom themes.
const DirName = "themes"

// themeFile is the JSON layout of a theme file.
type themeFile struct {
	Name      string          `json:"name"`
	Extends   string          `json:"extends"`
	Wallpaper string          `json:"wallpaper"`
	Colors    map[string]Pair `json:"colors"`
	Viz       []Pair          `json:"viz"`
}

// LoadDir reads every *.json theme in dir. A missing directory is not an
// error. A broken file is reported and skipped, so one typo cannot hide the
// other themes.
func LoadDir(dir string) ([]Theme, []error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, []error{err}
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".json") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)

	var (
		out  []Theme
		errs []error
	)
	for _, name := range names {
		t, err := LoadFile(filepath.Join(dir, name))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		out = append(out, t)
	}
	return out, errs
}

// LoadFile reads one theme file. Its slug is the file name without ".json".
func LoadFile(path string) (Theme, error) {
	base := filepath.Base(path)
	data, err := os.ReadFile(path)
	if err != nil {
		return Theme{}, err
	}
	var f themeFile
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return Theme{}, fmt.Errorf("%s: %w", base, err)
	}
	slug := Slugify(strings.TrimSuffix(base, filepath.Ext(base)))
	if slug == "" {
		return Theme{}, fmt.Errorf("%s: file name gives no theme name", base)
	}
	for name := range f.Colors {
		if _, ok := roleByName(name); !ok {
			return Theme{}, fmt.Errorf("%s: unknown colour %q (known: %s)", base, name, roleNames())
		}
	}
	if n := len(f.Viz); n == 1 || n > 12 {
		return Theme{}, fmt.Errorf("%s: viz needs 2 to 12 colours, got %d", base, n)
	}
	t := Theme{
		Slug:      slug,
		Name:      strings.TrimSpace(f.Name),
		Extends:   Slugify(f.Extends),
		Colors:    f.Colors,
		Viz:       f.Viz,
		Wallpaper: ExpandHome(strings.TrimSpace(f.Wallpaper)),
		Source:    path,
	}
	if t.Name == "" {
		t.Name = slug
	}
	// Naming an image means "colours from this picture".
	if t.Extends == "" && t.Wallpaper != "" {
		t.Extends = WallpaperSlug
	}
	if t.Extends == "" {
		t.Extends = DefaultSlug
	}
	return t, nil
}

func roleNames() string {
	names := make([]string, len(Roles))
	for i, r := range Roles {
		names[i] = r.Name
	}
	return strings.Join(names, ", ")
}

// ExpandHome replaces a leading "~/" with the home directory.
func ExpandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}
