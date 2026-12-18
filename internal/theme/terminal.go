package theme

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/lucasb-eyer/go-colorful"
)

// ErrNoTerminalPalette means no terminal emulator or GTK theme palette could
// be read. The caller then keeps the terminal's own ANSI colours.
var ErrNoTerminalPalette = errors.New("no terminal or GTK theme palette found")

// TerminalScheme is a palette read from a terminal emulator or the GTK theme.
type TerminalScheme struct {
	Name    string
	Source  string // konsole, gnome-terminal, ptyxis, velocitty, or gtk
	Detail  string // file, profile, or theme the colours came from
	Palette Palette
}

// TerminalDetector reads terminal and desktop settings. Its fields are the
// outside world, so tests can swap them.
type TerminalDetector struct {
	Home     string
	GOOS     string
	Getenv   func(string) string
	Run      func(ctx context.Context, name string, args ...string) (string, error)
	LookPath func(string) (string, error)
}

// SystemTerminalDetector looks at the real machine.
func SystemTerminalDetector() TerminalDetector {
	home, _ := os.UserHomeDir()
	return TerminalDetector{
		Home:     home,
		GOOS:     runtime.GOOS,
		Getenv:   os.Getenv,
		Run:      runCommand,
		LookPath: exec.LookPath,
	}
}

// terminalSources is the order tried when no terminal hint is available.
var terminalSources = []string{"konsole", "gnome-terminal", "ptyxis", "velocitty", "gtk"}

// LoadTerminalScheme reads the palette of one source. source may be "auto"
// (or "terminal") to follow the terminal in use, trying the others in turn,
// or a source name: konsole, gnome-terminal, ptyxis, velocitty, or gtk.
func LoadTerminalScheme(ctx context.Context, d TerminalDetector, source string) (TerminalScheme, error) {
	source = strings.ToLower(strings.TrimSpace(source))
	if source == "" || source == "auto" || source == "terminal" {
		if forced := strings.ToLower(strings.TrimSpace(d.getenv("MANGOAMP_TERMINAL_SCHEME"))); forced != "" {
			source = forced
		} else {
			var firstErr error
			for _, s := range d.sourceOrder() {
				if ctx.Err() != nil {
					return TerminalScheme{}, ctx.Err()
				}
				scheme, err := d.loadSource(ctx, s)
				if err == nil {
					return scheme, nil
				}
				if firstErr == nil {
					firstErr = err
				}
			}
			if firstErr != nil {
				return TerminalScheme{}, fmt.Errorf("%w: %v", ErrNoTerminalPalette, firstErr)
			}
			return TerminalScheme{}, ErrNoTerminalPalette
		}
	}
	switch source {
	case "konsole", "gnome-terminal", "ptyxis", "velocitty":
		if !d.sourceAvailable(source) {
			return TerminalScheme{}, fmt.Errorf("%s: not installed", source)
		}
	}
	return d.loadSource(ctx, source)
}

// sourceAvailable reports whether the terminal or desktop palette source is
// present on this machine. The generic "terminal" theme always exists because
// it has an ANSI colour fallback; named terminal themes only show when their
// terminal is installed.
func (d TerminalDetector) sourceAvailable(source string) bool {
	switch source {
	case "", "auto", "terminal":
		return true
	case "gtk":
		if d.LookPath == nil {
			return true
		}
		_, err := d.LookPath("gsettings")
		return err == nil
	case "konsole", "gnome-terminal", "ptyxis", "velocitty":
		if d.LookPath == nil {
			return true
		}
		_, err := d.LookPath(source)
		return err == nil
	}
	return false
}

func (d TerminalDetector) getenv(key string) string {
	if d.Getenv == nil {
		return ""
	}
	return d.Getenv(key)
}

func (d TerminalDetector) loadSource(ctx context.Context, source string) (TerminalScheme, error) {
	switch source {
	case "konsole":
		return d.konsole()
	case "gnome-terminal":
		return d.gnomeTerminal(ctx)
	case "ptyxis":
		return d.ptyxis(ctx)
	case "velocitty":
		return d.velocitty(ctx)
	case "gtk":
		return d.gtk(ctx)
	default:
		return TerminalScheme{}, fmt.Errorf("unknown terminal palette source %q", source)
	}
}

// sourceOrder puts the terminal Mangoamp is running inside first, so the
// "terminal" theme follows the window the user is looking at.
func (d TerminalDetector) sourceOrder() []string {
	var order []string
	seen := map[string]bool{}
	add := func(s string) {
		if !seen[s] && d.sourceAvailable(s) {
			seen[s] = true
			order = append(order, s)
		}
	}
	env := func(k string) string { return strings.ToLower(d.getenv(k)) }
	if env("KONSOLE_VERSION") != "" || env("KONSOLE_DBUS_SESSION") != "" {
		add("konsole")
	}
	if env("GNOME_TERMINAL_SCREEN") != "" || env("GNOME_TERMINAL_SERVICE") != "" {
		add("gnome-terminal")
	}
	tp := env("TERM_PROGRAM")
	if strings.Contains(tp, "ptyxis") || env("PTYXIS_VERSION") != "" || env("PTYXIS_PROFILE") != "" {
		add("ptyxis")
	}
	if strings.Contains(tp, "velocitty") || env("VELOCITTY_VERSION") != "" || env("VELOCITTY") != "" {
		add("velocitty")
	}
	desktop := env("XDG_CURRENT_DESKTOP")
	switch {
	case strings.Contains(desktop, "kde"):
		add("konsole")
	case strings.Contains(desktop, "cinnamon"), strings.Contains(desktop, "mate"), strings.Contains(desktop, "xfce"):
		add("velocitty")
		add("gnome-terminal")
	case strings.Contains(desktop, "gnome"), strings.Contains(desktop, "ubuntu"),
		strings.Contains(desktop, "unity"), strings.Contains(desktop, "budgie"):
		add("ptyxis")
		add("gnome-terminal")
	}
	for _, s := range terminalSources {
		add(s)
	}
	return order
}

// --- paths and small helpers -------------------------------------------------

func (d TerminalDetector) configFile(parts ...string) string {
	return filepath.Join(append([]string{d.Home, ".config"}, parts...)...)
}

func (d TerminalDetector) dataDirs() []string {
	var dirs []string
	if xdg := d.getenv("XDG_DATA_HOME"); xdg != "" {
		dirs = append(dirs, xdg)
	}
	dirs = append(dirs, filepath.Join(d.Home, ".local", "share"))
	if xdg := d.getenv("XDG_DATA_DIRS"); xdg != "" {
		dirs = append(dirs, filepath.SplitList(xdg)...)
	} else {
		dirs = append(dirs, "/usr/local/share", "/usr/share")
	}
	return dedupeStrings(dirs)
}

func dedupeStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// --- INI parsing -------------------------------------------------------------

type iniFile map[string]map[string]string

func parseINI(data string) iniFile {
	out := iniFile{}
	section := ""
	for _, raw := range strings.Split(data, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(line[1 : len(line)-1])
			if out[section] == nil {
				out[section] = map[string]string{}
			}
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if out[section] == nil {
			out[section] = map[string]string{}
		}
		out[section][strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return out
}

func (f iniFile) get(section, key string) string {
	if sec := f[section]; sec != nil {
		return sec[key]
	}
	return ""
}

// --- colour parsing ----------------------------------------------------------

var colorTokenRe = regexp.MustCompile(`(?i)(?:rgba?\([^)]*\)|#[0-9a-f]{3,8}\b)`)

var cssNamedColors = map[string]string{
	"white":   "#FFFFFF",
	"black":   "#000000",
	"red":     "#FF0000",
	"green":   "#008000",
	"blue":    "#0000FF",
	"yellow":  "#FFFF00",
	"cyan":    "#00FFFF",
	"aqua":    "#00FFFF",
	"magenta": "#FF00FF",
	"fuchsia": "#FF00FF",
	"gray":    "#808080",
	"grey":    "#808080",
	"orange":  "#FFA500",
	"purple":  "#800080",
	"lime":    "#00FF00",
	"navy":    "#000080",
	"teal":    "#008080",
	"maroon":  "#800000",
	"olive":   "#808000",
	"silver":  "#C0C0C0",
}

// parseColor turns the colour spellings used by terminals and GTK into
// "#RRGGBB". It accepts #RGB, #RRGGBB, #RRGGBBAA, rgb(r,g,b), rgba(...),
// Konsole's "r,g,b", and a few CSS colour names.
func parseColor(s string) (string, bool) {
	s = strings.TrimSpace(strings.Trim(s, `'"`))
	if s == "" {
		return "", false
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "rgb(") || strings.HasPrefix(lower, "rgba(") {
		inner := lower[strings.IndexByte(lower, '(')+1:]
		inner = strings.TrimSuffix(inner, ")")
		parts := strings.FieldsFunc(inner, func(r rune) bool {
			return r == ',' || r == ' ' || r == '/' || r == '\t'
		})
		if len(parts) < 3 {
			return "", false
		}
		var rgb [3]int
		for i := 0; i < 3; i++ {
			p := strings.TrimSpace(parts[i])
			if strings.HasSuffix(p, "%") {
				n, err := strconv.ParseFloat(strings.TrimSuffix(p, "%"), 64)
				if err != nil {
					return "", false
				}
				rgb[i] = int(math.Round(n * 255 / 100))
			} else {
				n, err := strconv.ParseFloat(p, 64)
				if err != nil {
					return "", false
				}
				rgb[i] = int(math.Round(n))
			}
			rgb[i] = min(max(rgb[i], 0), 255)
		}
		return fmt.Sprintf("#%02X%02X%02X", rgb[0], rgb[1], rgb[2]), true
	}
	if strings.HasPrefix(s, "#") {
		hex := s[1:]
		switch len(hex) {
		case 8:
			hex = hex[:6]
		case 4:
			hex = hex[:3]
		}
		c, err := NormalizeColor("#" + hex)
		if err != nil {
			return "", false
		}
		return c, true
	}
	if strings.Count(s, ",") == 2 {
		parts := strings.Split(s, ",")
		var rgb [3]int
		ok := true
		for i := 0; i < 3; i++ {
			n, err := strconv.Atoi(strings.TrimSpace(parts[i]))
			if err != nil {
				ok = false
				break
			}
			rgb[i] = min(max(n, 0), 255)
		}
		if ok {
			return fmt.Sprintf("#%02X%02X%02X", rgb[0], rgb[1], rgb[2]), true
		}
	}
	if c, ok := cssNamedColors[lower]; ok {
		return c, true
	}
	return "", false
}

func extractColors(s string) []string {
	var out []string
	for _, tok := range colorTokenRe.FindAllString(s, -1) {
		if c, ok := parseColor(tok); ok {
			out = append(out, c)
		}
	}
	return out
}

func parseHexColor(c string) (colorful.Color, bool) {
	if !IsHex(c) {
		return colorful.Color{}, false
	}
	col, err := colorful.Hex(c)
	return col, err == nil
}

func isDarkColor(c string) bool {
	col, ok := parseHexColor(c)
	if !ok {
		return true
	}
	_, _, l := col.Hcl()
	return l < 0.5
}

func blendHex(a, b string, t float64) string {
	ca, okA := parseHexColor(a)
	cb, okB := parseHexColor(b)
	if !okA || !okB {
		return a
	}
	return upperHex(ca.BlendLab(cb, clamp(t, 0, 1)))
}

func contrastText(bg string) string {
	if isDarkColor(bg) {
		return "#F6F6F6"
	}
	return "#1A1A1A"
}

func shiftHue(c string, delta float64) string {
	col, ok := parseHexColor(c)
	if !ok {
		return c
	}
	h, ch, l := col.Hcl()
	return hcl{h: h + delta, c: ch, l: l}.hex()
}

// defaultANSI is used to fill gaps in a scheme that names only some colours.
var defaultANSI = [16]string{
	"#2E3436", "#CC0000", "#4E9A06", "#C4A000", "#3465A4", "#75507B", "#06989A", "#D3D7CF",
	"#555753", "#EF2929", "#8AE234", "#FCE94F", "#729FCF", "#AD7FA8", "#34E2E2", "#EEEEEC",
}

type ansiScheme struct {
	Name       string
	Background string
	Foreground string
	Colors     [16]string
}

func completeANSI(s *ansiScheme) {
	for i := range s.Colors {
		if s.Colors[i] == "" {
			s.Colors[i] = defaultANSI[i]
		}
	}
	if s.Background == "" {
		if s.Foreground != "" && !isDarkColor(s.Foreground) {
			s.Background = "#1E1E1E"
		} else {
			s.Background = "#F8F8F8"
		}
	}
	if s.Foreground == "" {
		s.Foreground = contrastText(s.Background)
	}
}

func allEmpty(colors []string) bool {
	for _, c := range colors {
		if c != "" {
			return false
		}
	}
	return true
}

// adaptPair turns one colour into a light/dark pair with a fixed lightness
// range, so every role stays readable on both terminal backgrounds. The hue
// comes from the scheme.
func adaptPair(c string, bgRole bool) Pair {
	if !IsHex(c) {
		return Same(c)
	}
	col, err := colorful.Hex(c)
	if err != nil {
		return Same(c)
	}
	h, ch, l := col.Hcl()
	makeLight := func(l float64) string {
		if bgRole {
			l = max(l, 0.88)
		} else {
			l = clamp(l, 0.24, 0.48)
		}
		return hcl{h: h, c: ch, l: l}.hex()
	}
	makeDark := func(l float64) string {
		if bgRole {
			l = min(l, 0.24)
		} else {
			l = clamp(l, 0.62, 0.92)
		}
		return hcl{h: h, c: ch, l: l}.hex()
	}
	return Pair{Light: makeLight(l), Dark: makeDark(l)}
}

func titleTextPair(bg string) Pair {
	col, ok := parseHexColor(bg)
	if !ok {
		return Pair{Light: "#1A1A1A", Dark: "#F6F6F6"}
	}
	h, ch, _ := col.Hcl()
	ch = min(ch*0.3, 0.08)
	return Pair{
		Light: hcl{h: h, c: ch, l: 0.14}.hex(),
		Dark:  hcl{h: h, c: ch, l: 0.94}.hex(),
	}
}

// pickANSIAccent picks the accent and secondary hues from the 16 ANSI
// colours, preferring vivid colours that stand out from the background.
func pickANSIAccent(colors [16]string, bg string) (accent, second string) {
	type cand struct {
		c     string
		h     float64
		score float64
	}
	bgL := 0.5
	if col, ok := parseHexColor(bg); ok {
		_, _, bgL = col.Hcl()
	}
	var cands []cand
	for _, idx := range []int{4, 6, 2, 3, 5, 1} {
		col, ok := parseHexColor(colors[idx])
		if !ok {
			continue
		}
		h, ch, l := col.Hcl()
		contrast := math.Abs(l - bgL)
		score := ch * (0.4 + contrast) * (1 - math.Min(math.Abs(l-0.62)*1.2, 0.7))
		cands = append(cands, cand{c: colors[idx], h: h, score: score})
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].score > cands[j].score })
	if len(cands) == 0 {
		return "#FFB347", "#A3C56A"
	}
	accent = cands[0].c
	for _, c := range cands[1:] {
		if hueDist(c.h, cands[0].h) >= 30 && c.score >= cands[0].score*0.2 {
			return accent, c.c
		}
	}
	if colors[2] != "" && colors[2] != accent {
		return accent, colors[2]
	}
	return accent, shiftHue(accent, 55)
}

// paletteFromANSI builds a full Palette from a terminal scheme. The ANSI
// colours supply the hues; every role is adapted so it reads on both light
// and dark terminals.
func paletteFromANSI(s ansiScheme) Palette {
	completeANSI(&s)
	accent, second := pickANSIAccent(s.Colors, s.Background)
	live := s.Colors[1]
	if live == "" || live == s.Background {
		live = "#FF6B6B"
	}
	deep := s.Colors[5]
	if deep == "" || deep == accent || deep == s.Background {
		deep = shiftHue(accent, -18)
	}
	border := s.Colors[6]
	if border == "" || border == s.Background {
		border = second
	}
	muted := s.Colors[8]
	if muted == "" || muted == s.Background {
		muted = blendHex(s.Foreground, s.Background, 0.45)
	}
	faint := blendHex(muted, s.Background, 0.35)
	selectedBg := blendHex(s.Background, s.Foreground, 0.16)
	vizColors := []string{s.Colors[1], s.Colors[3], s.Colors[2], s.Colors[4], s.Colors[6]}
	var viz []Pair
	for _, c := range vizColors {
		if c != "" {
			viz = append(viz, adaptPair(c, false))
		}
	}
	if len(viz) < 2 {
		viz = append(viz, adaptPair(accent, false), adaptPair(second, false))
	}
	return Palette{
		Accent:     adaptPair(accent, false),
		Deep:       adaptPair(deep, false),
		Second:     adaptPair(second, false),
		Border:     adaptPair(border, false),
		Muted:      adaptPair(muted, false),
		Faint:      adaptPair(faint, false),
		Text:       adaptPair(s.Foreground, false),
		Live:       adaptPair(live, false),
		SelectedBg: adaptPair(selectedBg, true),
		SelectedFg: adaptPair(accent, false),
		TitleBg:    adaptPair(accent, true),
		TitleFg:    titleTextPair(accent),
		Viz:        viz,
	}
}

// mergePaletteHalves takes the light half from the light variant and the
// dark half from the dark variant of a palette.
func mergePaletteHalves(light, dark Palette) Palette {
	out := light
	for _, r := range Roles {
		lp := *r.get(&light)
		dp := *r.get(&dark)
		*r.get(&out) = Pair{Light: lp.Light, Dark: dp.Dark}
	}
	n := max(len(light.Viz), len(dark.Viz))
	out.Viz = make([]Pair, 0, n)
	for i := 0; i < n; i++ {
		var p Pair
		if i < len(light.Viz) {
			p.Light = light.Viz[i].Light
		}
		if i < len(dark.Viz) {
			p.Dark = dark.Viz[i].Dark
		}
		if p.Light == "" {
			p.Light = p.Dark
		}
		if p.Dark == "" {
			p.Dark = p.Light
		}
		out.Viz = append(out.Viz, p)
	}
	return out
}

func paletteFromSections(light, dark, single *ansiScheme) Palette {
	switch {
	case light != nil && dark != nil:
		return mergePaletteHalves(paletteFromANSI(*light), paletteFromANSI(*dark))
	case light != nil:
		return paletteFromANSI(*light)
	case dark != nil:
		return paletteFromANSI(*dark)
	default:
		return paletteFromANSI(*single)
	}
}

// --- Konsole -----------------------------------------------------------------

func (d TerminalDetector) konsoleDirs() []string {
	var dirs []string
	dirs = append(dirs, filepath.Join(d.Home, ".local", "share", "konsole"))
	for _, base := range d.dataDirs() {
		dirs = append(dirs, filepath.Join(base, "konsole"))
	}
	return dedupeStrings(dirs)
}

func parseKonsole(data string) ansiScheme {
	ini := parseINI(data)
	col := func(section string) string {
		c, _ := parseColor(ini.get(section, "Color"))
		return c
	}
	s := ansiScheme{
		Name:       ini.get("General", "Description"),
		Background: col("Background"),
		Foreground: col("Foreground"),
	}
	for i := 0; i < 8; i++ {
		s.Colors[i] = col("Color" + strconv.Itoa(i))
		bright := col("Color" + strconv.Itoa(i) + "Intense")
		if bright == "" {
			bright = s.Colors[i]
		}
		s.Colors[i+8] = bright
	}
	return s
}

func (d TerminalDetector) konsole() (TerminalScheme, error) {
	dirs := d.konsoleDirs()
	profile, schemeName := "", ""
	if data, err := os.ReadFile(d.configFile("konsolerc")); err == nil {
		ini := parseINI(string(data))
		profile = ini.get("Desktop Entry", "DefaultProfile")
	}
	if profile != "" {
		for _, dir := range dirs {
			p := filepath.Join(dir, profile)
			if filepath.Ext(p) == "" {
				p += ".profile"
			}
			data, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			ini := parseINI(string(data))
			schemeName = ini.get("Appearance", "ColorScheme")
			break
		}
	}

	var candidates []string
	addScheme := func(name string) {
		if name == "" {
			return
		}
		for _, dir := range dirs {
			p := filepath.Join(dir, name+".colorscheme")
			if fileExists(p) {
				candidates = append(candidates, p)
				return
			}
		}
	}
	addScheme(schemeName)
	if profile != "" {
		addScheme(strings.TrimSuffix(profile, ".profile"))
	}
	// Fall back to any scheme in the Konsole folders.
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var names []string
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".colorscheme") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, n := range names {
			candidates = append(candidates, filepath.Join(dir, n))
		}
	}
	seen := map[string]bool{}
	for _, p := range candidates {
		if seen[p] {
			continue
		}
		seen[p] = true
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		s := parseKonsole(string(data))
		if s.Background == "" && s.Foreground == "" && allEmpty(s.Colors[:]) {
			continue
		}
		if s.Name == "" {
			s.Name = strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		}
		return TerminalScheme{Name: s.Name, Source: "konsole", Detail: p, Palette: paletteFromANSI(s)}, nil
	}
	return TerminalScheme{}, errors.New("konsole: no colour scheme found")
}

// --- gsettings ---------------------------------------------------------------

func (d TerminalDetector) gsettings(ctx context.Context, schema, key string) string {
	if d.Run == nil {
		return ""
	}
	out, err := d.Run(ctx, "gsettings", "get", schema, key)
	if err != nil {
		return ""
	}
	return unquoteGVariant(out)
}

func unquoteGVariant(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '\'' || s[0] == '"') && s[len(s)-1] == s[0] {
		s = s[1 : len(s)-1]
	}
	return s
}

// --- GNOME Terminal ----------------------------------------------------------

func (d TerminalDetector) gnomeTerminal(ctx context.Context) (TerminalScheme, error) {
	uuid := d.gsettings(ctx, "org.gnome.Terminal.ProfilesList", "default")
	if uuid == "" {
		uuid = d.gsettings(ctx, "org.gnome.Terminal.Legacy.ProfilesList", "default")
	}
	if uuid == "" {
		return TerminalScheme{}, errors.New("gnome-terminal: no default profile")
	}
	schema := "org.gnome.Terminal.Legacy.Profile:/org/gnome/terminal/legacy/profiles:/:" + uuid + "/"
	rawPalette := d.gsettings(ctx, schema, "palette")
	bg, _ := parseColor(d.gsettings(ctx, schema, "background-color"))
	fg, _ := parseColor(d.gsettings(ctx, schema, "foreground-color"))
	name := d.gsettings(ctx, schema, "visible-name")
	useTheme := strings.EqualFold(d.gsettings(ctx, schema, "use-theme-colors"), "true")
	if useTheme {
		// The profile follows the GTK theme, so read that instead.
		if scheme, err := d.gtk(ctx); err == nil {
			scheme.Source = "gnome-terminal"
			scheme.Detail = "system GTK theme · " + scheme.Detail
			return scheme, nil
		}
		return TerminalScheme{}, errors.New("gnome-terminal: profile uses the system theme colours")
	}
	colors := extractColors(rawPalette)
	if len(colors) == 0 && bg == "" && fg == "" {
		return TerminalScheme{}, errors.New("gnome-terminal: profile has no colours")
	}
	s := ansiScheme{Name: name, Background: bg, Foreground: fg}
	for i := 0; i < 16 && i < len(colors); i++ {
		s.Colors[i] = colors[i]
	}
	if s.Background == "" && s.Foreground == "" && allEmpty(s.Colors[:]) {
		return TerminalScheme{}, errors.New("gnome-terminal: profile has no colours")
	}
	if s.Name == "" {
		s.Name = "GNOME Terminal"
	}
	return TerminalScheme{
		Name:    s.Name,
		Source:  "gnome-terminal",
		Detail:  "profile " + uuid,
		Palette: paletteFromANSI(s),
	}, nil
}

// --- palette files shared by Ptyxis and Velocitty ---------------------------

func findPaletteFile(dirs []string, name string, displayName func(string) string) string {
	want := strings.ToLower(strings.TrimSpace(name))
	slug := Slugify(name)
	var byName string
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var names []string
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".palette") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, fn := range names {
			p := filepath.Join(dir, fn)
			base := strings.TrimSuffix(fn, filepath.Ext(fn))
			if strings.EqualFold(base, name) || (slug != "" && Slugify(base) == slug) {
				return p
			}
			if byName == "" {
				if data, err := os.ReadFile(p); err == nil {
					if strings.EqualFold(strings.TrimSpace(displayName(string(data))), want) {
						byName = p
					}
				}
			}
		}
	}
	return byName
}

// --- Ptyxis ------------------------------------------------------------------

func (d TerminalDetector) ptyxisPaletteDirs() []string {
	var dirs []string
	dirs = append(dirs, filepath.Join(d.Home, ".local", "share", "org.gnome.Ptyxis", "palettes"))
	for _, base := range d.dataDirs() {
		dirs = append(dirs, filepath.Join(base, "org.gnome.Ptyxis", "palettes"))
	}
	// Flatpak builds keep palettes in their sandbox data folder.
	dirs = append(dirs,
		filepath.Join(d.Home, ".var", "app", "app.devsuite.Ptyxis", "data", "app.devsuite.Ptyxis", "palettes"),
		filepath.Join(d.Home, ".var", "app", "org.gnome.Ptyxis.Devel", "data", "org.gnome.Ptyxis.Devel", "palettes"),
	)
	return dedupeStrings(dirs)
}

func parsePtyxis(data string) (TerminalScheme, error) {
	ini := parseINI(data)
	name := ini.get("Palette", "Name")
	read := func(section string) *ansiScheme {
		sec := ini[section]
		if sec == nil {
			return nil
		}
		if sec["Background"] == "" && sec["Foreground"] == "" && sec["Color0"] == "" {
			return nil
		}
		s := &ansiScheme{
			Name:       name,
			Background: parseColorMust(sec["Background"]),
			Foreground: parseColorMust(sec["Foreground"]),
		}
		for i := 0; i < 16; i++ {
			s.Colors[i] = parseColorMust(sec["Color"+strconv.Itoa(i)])
		}
		return s
	}
	light, dark, single := read("Light"), read("Dark"), read("Palette")
	if light == nil && dark == nil && single == nil {
		return TerminalScheme{}, errors.New("ptyxis: palette has no colours")
	}
	return TerminalScheme{Name: name, Source: "ptyxis", Palette: paletteFromSections(light, dark, single)}, nil
}

func parseColorMust(s string) string {
	c, _ := parseColor(s)
	return c
}

func (d TerminalDetector) ptyxis(ctx context.Context) (TerminalScheme, error) {
	uuid := d.gsettings(ctx, "org.gnome.Ptyxis", "default-profile-uuid")
	paletteID := ""
	if uuid != "" {
		schema := "org.gnome.Ptyxis.Profile:/org/gnome/Ptyxis/Profiles/" + uuid + "/"
		paletteID = d.gsettings(ctx, schema, "palette")
	}
	if paletteID == "" {
		paletteID = "gnome"
	}
	path := findPaletteFile(d.ptyxisPaletteDirs(), paletteID, func(data string) string {
		return parseINI(data).get("Palette", "Name")
	})
	if path == "" {
		return TerminalScheme{}, fmt.Errorf("ptyxis: palette %q not found", paletteID)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return TerminalScheme{}, err
	}
	scheme, err := parsePtyxis(string(data))
	if err != nil {
		return TerminalScheme{}, err
	}
	if scheme.Name == "" {
		scheme.Name = paletteID
	}
	scheme.Detail = path
	return scheme, nil
}

// --- Velocitty (Linux Mint 27) ----------------------------------------------

func (d TerminalDetector) velocittyPaletteDirs() []string {
	var dirs []string
	dirs = append(dirs, filepath.Join(d.Home, ".local", "share", "velocitty", "palettes"))
	for _, base := range d.dataDirs() {
		dirs = append(dirs, filepath.Join(base, "velocitty", "palettes"))
	}
	dirs = append(dirs, "/usr/share/velocitty/palettes")
	return dedupeStrings(dirs)
}

// velocittyNames lists the palette names to try. Velocitty and its users spell
// the default palette both "Espresso" and "Expresso".
func velocittyNames(name string) []string {
	names := []string{name}
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "espresso", "expresso":
		names = append(names, "Espresso", "Expresso")
	}
	return dedupeStrings(names)
}

// firstPaletteFile returns the first .palette file in the palette folders,
// used as a last resort when the configured palette name is missing.
func firstPaletteFile(dirs []string) string {
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var names []string
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".palette") {
				names = append(names, e.Name())
			}
		}
		if len(names) > 0 {
			sort.Strings(names)
			return filepath.Join(dir, names[0])
		}
	}
	return ""
}

func parseVelocitty(data string) (TerminalScheme, error) {
	ini := parseINI(data)
	name := ini.get("Palette", "Name")
	read := func(section string) *ansiScheme {
		sec := ini[section]
		if sec == nil {
			return nil
		}
		if sec["Background"] == "" && sec["Foreground"] == "" && sec["Color1"] == "" {
			return nil
		}
		s := &ansiScheme{
			Name:       name,
			Background: parseColorMust(sec["Background"]),
			Foreground: parseColorMust(sec["Foreground"]),
		}
		// Velocitty numbers the 16 ANSI colours Color1..Color16.
		for i := 0; i < 16; i++ {
			s.Colors[i] = parseColorMust(sec["Color"+strconv.Itoa(i+1)])
		}
		return s
	}
	light, dark, single := read("Light"), read("Dark"), read("Palette")
	if light == nil && dark == nil && single == nil {
		return TerminalScheme{}, errors.New("velocitty: palette has no colours")
	}
	return TerminalScheme{Name: name, Source: "velocitty", Palette: paletteFromSections(light, dark, single)}, nil
}

func (d TerminalDetector) velocitty(ctx context.Context) (TerminalScheme, error) {
	name := d.gsettings(ctx, "org.x.velocitty", "palette")
	if name == "" {
		name = "Espresso"
	}
	dirs := d.velocittyPaletteDirs()
	displayName := func(data string) string { return parseINI(data).get("Palette", "Name") }
	path := ""
	for _, candidate := range velocittyNames(name) {
		if path = findPaletteFile(dirs, candidate, displayName); path != "" {
			break
		}
	}
	if path == "" {
		// A custom palette name may be stale after an upgrade. Use whatever
		// palette is installed instead of dropping back to plain ANSI colours.
		path = firstPaletteFile(dirs)
	}
	if path == "" {
		return TerminalScheme{}, errors.New("velocitty: no palette files found")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return TerminalScheme{}, err
	}
	scheme, err := parseVelocitty(string(data))
	if err != nil {
		return TerminalScheme{}, err
	}
	if scheme.Name == "" {
		scheme.Name = name
	}
	scheme.Detail = path
	return scheme, nil
}

// --- GTK theme ---------------------------------------------------------------

func (d TerminalDetector) gtkTheme(ctx context.Context) (name string, dark bool) {
	if env := strings.TrimSpace(d.getenv("GTK_THEME")); env != "" {
		if base, variant, ok := strings.Cut(env, ":"); ok {
			name = base
			dark = strings.EqualFold(variant, "dark")
		} else {
			name = env
		}
	}
	if name == "" {
		for _, schema := range []string{
			"org.gnome.desktop.interface",
			"org.cinnamon.desktop.interface",
			"org.mate.interface",
			"org.xfce.theme",
		} {
			if v := d.gsettings(ctx, schema, "gtk-theme"); v != "" {
				name = v
				break
			}
		}
	}
	if name == "" {
		name = "Adwaita"
	}
	if strings.HasSuffix(strings.ToLower(name), "-dark") || strings.HasSuffix(strings.ToLower(name), ":dark") {
		dark = true
	}
	if !dark {
		scheme := strings.ToLower(d.gsettings(ctx, "org.gnome.desktop.interface", "color-scheme"))
		if strings.Contains(scheme, "dark") {
			dark = true
		}
	}
	if !dark {
		for _, p := range []string{
			d.configFile("gtk-4.0", "settings.ini"),
			d.configFile("gtk-3.0", "settings.ini"),
		} {
			data, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			ini := parseINI(string(data))
			if strings.EqualFold(ini.get("Settings", "gtk-application-prefer-dark-theme"), "true") {
				dark = true
				break
			}
		}
	}
	return name, dark
}

func (d TerminalDetector) gtkCSSFiles(theme string, dark bool) []string {
	var files []string
	addDir := func(dir string) {
		if dark {
			files = append(files, filepath.Join(dir, "gtk-dark.css"), filepath.Join(dir, "gtk.css"))
		} else {
			files = append(files, filepath.Join(dir, "gtk.css"))
		}
	}
	for _, root := range append([]string{filepath.Join(d.Home, ".themes")}, d.themeRoots()...) {
		for _, ver := range []string{"gtk-4.0", "gtk-3.0"} {
			addDir(filepath.Join(root, theme, ver))
		}
	}
	// User overrides come last so their colours win.
	for _, ver := range []string{"gtk-4.0", "gtk-3.0"} {
		if dark {
			files = append(files, d.configFile(ver, "gtk-dark.css"), d.configFile(ver, "gtk.css"))
		} else {
			files = append(files, d.configFile(ver, "gtk.css"))
		}
	}
	return dedupeStrings(files)
}

func (d TerminalDetector) themeRoots() []string {
	var roots []string
	if xdg := d.getenv("XDG_DATA_HOME"); xdg != "" {
		roots = append(roots, filepath.Join(xdg, "themes"))
	}
	roots = append(roots, filepath.Join(d.Home, ".local", "share", "themes"))
	if xdg := d.getenv("XDG_DATA_DIRS"); xdg != "" {
		for _, base := range filepath.SplitList(xdg) {
			roots = append(roots, filepath.Join(base, "themes"))
		}
	} else {
		roots = append(roots, "/usr/local/share/themes", "/usr/share/themes")
	}
	return dedupeStrings(roots)
}

var defineColorRe = regexp.MustCompile(`@define-color\s+([A-Za-z0-9_-]+)\s+([^;]+);`)
var colorRefRe = regexp.MustCompile(`@([A-Za-z0-9_-]+)`)
var cssCommentRe = regexp.MustCompile(`(?s)/\*.*?\*/`)

func parseGTKColors(css string) map[string]string {
	css = cssCommentRe.ReplaceAllString(css, "")
	raw := map[string]string{}
	for _, m := range defineColorRe.FindAllStringSubmatch(css, -1) {
		raw[m[1]] = strings.TrimSpace(m[2])
	}
	out := map[string]string{}
	for name := range raw {
		if c, ok := resolveGTKColor(name, raw, map[string]bool{}); ok {
			out[name] = c
		}
	}
	return out
}

func resolveGTKColor(name string, raw map[string]string, seen map[string]bool) (string, bool) {
	if seen[name] {
		return "", false
	}
	seen[name] = true
	v := strings.TrimSpace(raw[name])
	if v == "" {
		return "", false
	}
	if strings.HasPrefix(v, "@") {
		return resolveGTKColor(strings.TrimPrefix(v, "@"), raw, seen)
	}
	if c, ok := parseColor(v); ok {
		return c, true
	}
	// Functions such as shade(@color, 0.9), alpha(@color, 0.5), or
	// mix(@a, @b, 0.5): take the first colour that can be resolved.
	if m := colorTokenRe.FindString(v); m != "" {
		if c, ok := parseColor(m); ok {
			return c, true
		}
	}
	if m := colorRefRe.FindStringSubmatch(v); len(m) == 2 {
		return resolveGTKColor(m[1], raw, seen)
	}
	return "", false
}

func paletteFromGTK(colors map[string]string) (Palette, error) {
	pick := func(names ...string) string {
		for _, n := range names {
			if c := colors[n]; c != "" {
				return c
			}
		}
		return ""
	}
	bg := pick("theme_bg_color", "window_bg_color", "theme_base_color", "view_bg_color")
	fg := pick("theme_fg_color", "window_fg_color", "theme_text_color", "view_fg_color")
	accent := pick("accent_bg_color", "theme_selected_bg_color", "accent_color", "theme_selected_fg_color")
	accentFg := pick("accent_fg_color", "theme_selected_fg_color")
	destructive := pick("destructive_bg_color", "destructive_color", "error_color")
	success := pick("success_color", "success_bg_color")
	warning := pick("warning_color", "warning_bg_color")
	headerBg := pick("headerbar_bg_color", "theme_bg_color", "window_bg_color")
	headerFg := pick("headerbar_fg_color", "theme_fg_color", "window_fg_color")
	muted := pick("insensitive_fg_color", "theme_unfocused_fg_color", "dim_label_color")
	border := pick("borders", "window_bg_color", "theme_bg_color")
	if bg == "" && fg == "" && accent == "" {
		return Palette{}, errors.New("gtk: theme has no usable colours")
	}
	if bg == "" {
		bg = "#1E1E1E"
	}
	if fg == "" {
		fg = contrastText(bg)
	}
	if accent == "" {
		accent = "#3584E4"
	}
	if accentFg == "" {
		accentFg = contrastText(accent)
	}
	if destructive == "" {
		destructive = "#E01B24"
	}
	if success == "" {
		success = "#2EC27E"
	}
	if warning == "" {
		warning = "#E5A50A"
	}
	if muted == "" {
		muted = blendHex(fg, bg, 0.45)
	}
	if border == "" {
		border = blendHex(fg, bg, 0.25)
	}
	if headerBg == "" {
		headerBg = accent
	}
	if headerFg == "" {
		headerFg = contrastText(headerBg)
	}
	vizStops := []string{destructive, warning, success, accent, border}
	viz := make([]Pair, 0, len(vizStops))
	for _, c := range vizStops {
		viz = append(viz, adaptPair(c, false))
	}
	return Palette{
		Accent:     adaptPair(accent, false),
		Deep:       adaptPair(warning, false),
		Second:     adaptPair(success, false),
		Border:     adaptPair(border, false),
		Muted:      adaptPair(muted, false),
		Faint:      adaptPair(blendHex(muted, bg, 0.35), false),
		Text:       adaptPair(fg, false),
		Live:       adaptPair(destructive, false),
		SelectedBg: adaptPair(accent, true),
		SelectedFg: adaptPair(accentFg, false),
		TitleBg:    adaptPair(headerBg, true),
		TitleFg:    adaptPair(headerFg, false),
		Viz:        viz,
	}, nil
}

func (d TerminalDetector) gtk(ctx context.Context) (TerminalScheme, error) {
	themeName, dark := d.gtkTheme(ctx)
	colors := map[string]string{}
	found := false
	for _, f := range d.gtkCSSFiles(themeName, dark) {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		defs := parseGTKColors(string(data))
		if len(defs) == 0 {
			continue
		}
		found = true
		for k, v := range defs {
			colors[k] = v
		}
	}
	if !found {
		return TerminalScheme{}, errors.New("gtk: no @define-color entries found")
	}
	pal, err := paletteFromGTK(colors)
	if err != nil {
		return TerminalScheme{}, err
	}
	label := themeName
	if dark {
		label += " (dark)"
	}
	return TerminalScheme{Name: label, Source: "gtk", Detail: themeName, Palette: pal}, nil
}
