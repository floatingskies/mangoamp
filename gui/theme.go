package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/DemiCloud/DemiGlass/ui"

	"mangoamp/internal/theme"
)

// palette is the complete set of colours the window paints with, resolved
// from a Mangoamp theme for one mode (light or dark).
type palette struct {
	name      string
	dark      bool
	bg        string
	panel     string
	surface   string
	hover     string
	selected  string
	selectedF string
	titleF    string
	text      string
	muted     string
	faint     string
	border    string
	accent    string
	accHover  string
	second    string
	live      string
	desc      string
	scrollbar string
	viz       []string
}

var ansi16 = [16]string{
	"#000000", "#AA0000", "#00AA00", "#AA5500", "#0000AA", "#AA00AA", "#00AAAA", "#AAAAAA",
	"#555555", "#FF5555", "#55FF55", "#FFFF55", "#5555FF", "#FF55FF", "#55FFFF", "#FFFFFF",
}

// ansiHex maps an ANSI colour index (0-255) to a hex colour, so terminal
// themes can still paint a window.
func ansiHex(n int) string {
	if n < 16 {
		return ansi16[n]
	}
	if n < 232 {
		levels := [6]int{0, 95, 135, 175, 215, 255}
		i := n - 16
		r, g, b := levels[i/36], levels[(i/6)%6], levels[i%6]
		return fmt.Sprintf("#%02X%02X%02X", r, g, b)
	}
	v := 8 + (n-232)*10
	return fmt.Sprintf("#%02X%02X%02X", v, v, v)
}

// hexOf picks the colour of a pair for the mode, falling back to the base
// theme when the role is an empty or unreadable value.
func hexOf(p theme.Pair, dark bool, fallback string) string {
	c := p.Light
	if dark {
		c = p.Dark
	}
	c = strings.TrimSpace(c)
	if theme.IsHex(c) {
		return strings.ToUpper(c)
	}
	if c == "" {
		return fallback
	}
	if n, err := strconv.Atoi(c); err == nil && n >= 0 && n <= 255 {
		return ansiHex(n)
	}
	return fallback
}

func parseHexParts(s string) (float64, float64, float64) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(h) != 6 {
		return 0.5, 0.5, 0.5
	}
	r, _ := strconv.ParseUint(h[0:2], 16, 8)
	g, _ := strconv.ParseUint(h[2:4], 16, 8)
	b, _ := strconv.ParseUint(h[4:6], 16, 8)
	return float64(r) / 255, float64(g) / 255, float64(b) / 255
}

// mix blends two hex colours: t is 0 for a and 1 for b.
func mix(a, b string, t float64) string {
	ar, ag, ab := parseHexParts(a)
	br, bg, bb := parseHexParts(b)
	t = math.Max(0, math.Min(t, 1))
	f := func(x, y float64) uint8 {
		return uint8(math.Round((x + (y-x)*t) * 255))
	}
	return fmt.Sprintf("#%02X%02X%02X", f(ar, br), f(ag, bg), f(ab, bb))
}

// rgba turns a "#RRGGBB" colour into a ui.RGBA.
func rgba(s string) ui.RGBA {
	r, g, b := parseHexParts(s)
	return ui.RGBA{R: uint8(math.Round(r * 255)), G: uint8(math.Round(g * 255)), B: uint8(math.Round(b * 255)), A: 255}
}

func withAlpha(c ui.RGBA, a uint8) ui.RGBA {
	c.A = a
	return c
}

// mixRGBA blends two ui colours, t from 0 (a) to 1 (b).
func mixRGBA(a, b ui.RGBA, t float64) ui.RGBA {
	f := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t))
	}
	return ui.RGBA{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B), A: 255}
}

// resolvePalette builds the window palette of a theme for light or dark mode.
func resolvePalette(catalog theme.Catalog, slug string, dark bool, wall *theme.Palette) palette {
	src := theme.Sources{Wallpaper: wall}
	pal, err := catalog.ResolveSources(slug, src)
	if err != nil {
		pal = theme.Mango()
	}
	name := "Mango"
	if t, ok := catalog.Find(slug); ok && t.Name != "" {
		name = t.Name
	}

	mango := theme.Mango()
	role := func(get func(theme.Palette) theme.Pair, base theme.Pair) string {
		return hexOf(get(pal), dark, hexOf(base, dark, "#808080"))
	}
	accent := role(func(p theme.Palette) theme.Pair { return p.Accent }, mango.Accent)
	second := role(func(p theme.Palette) theme.Pair { return p.Second }, mango.Second)
	border := role(func(p theme.Palette) theme.Pair { return p.Border }, mango.Border)
	muted := role(func(p theme.Palette) theme.Pair { return p.Muted }, mango.Muted)
	faint := role(func(p theme.Palette) theme.Pair { return p.Faint }, mango.Faint)
	text := role(func(p theme.Palette) theme.Pair { return p.Text }, mango.Text)
	live := role(func(p theme.Palette) theme.Pair { return p.Live }, mango.Live)
	selectedBg := role(func(p theme.Palette) theme.Pair { return p.SelectedBg }, mango.SelectedBg)
	selectedFg := role(func(p theme.Palette) theme.Pair { return p.SelectedFg }, mango.SelectedFg)
	titleFg := role(func(p theme.Palette) theme.Pair { return p.TitleFg }, mango.TitleFg)

	// Spectrum colours, top to bottom; fall back to Mango when a theme has
	// none.
	vizPairs := pal.Viz
	if len(vizPairs) < 2 {
		vizPairs = mango.Viz
	}
	viz := make([]string, 0, len(vizPairs))
	for i, vp := range vizPairs {
		base := mango.Viz[min(i, len(mango.Viz)-1)]
		viz = append(viz, hexOf(vp, dark, hexOf(base, dark, accent)))
	}

	p := palette{name: name, dark: dark, viz: viz}
	p.bg = titleFg
	p.surface = selectedBg
	if dark {
		p.panel = mix(p.bg, p.surface, 0.42)
		p.hover = mix(p.surface, text, 0.10)
		p.selected = mix(selectedBg, accent, 0.20)
		p.accHover = mix(accent, text, 0.18)
	} else {
		p.panel = mix(p.bg, p.surface, 0.38)
		p.hover = mix(p.surface, text, 0.09)
		p.selected = mix(selectedBg, accent, 0.16)
		p.accHover = mix(accent, text, 0.14)
	}
	p.selectedF = selectedFg
	p.titleF = titleFg
	p.text = text
	p.muted = muted
	p.faint = faint
	p.border = border
	p.accent = accent
	p.second = second
	p.live = live
	p.desc = mix(text, muted, 0.35)
	p.scrollbar = mix(muted, p.bg, 0.45)
	return p
}

// uiTheme maps a Mangoamp palette onto the DemiGlass widget theme, so the
// toolkit's own widgets (fields, buttons, sliders, dialogs) match.
func uiTheme(p palette) ui.Theme {
	t := ui.DarkTheme()
	if !p.dark {
		t = ui.LightTheme()
	}
	t.Background = rgba(p.bg)
	t.Bar = rgba(p.panel)
	t.MenuBar = rgba(p.panel)
	t.Popup = rgba(p.surface)
	t.Surface = rgba(p.surface)
	t.SurfaceHover = rgba(p.hover)
	t.Stripe = rgba(p.surface)
	t.Highlight = rgba(p.hover)
	t.Field = rgba(p.panel)
	t.Button = rgba(p.surface)
	t.ButtonOn = rgba(p.selected)
	t.ButtonAccent = rgba(p.accent)
	t.ButtonDanger = rgba(p.live)
	t.Accent = rgba(p.accent)
	t.Selection = rgba(p.selected)
	t.Text = rgba(p.text)
	t.Muted = rgba(p.muted)
	t.Faint = rgba(p.faint)
	t.Line = rgba(p.border)
	t.Error = rgba(p.live)
	t.Disabled = rgba(p.faint)
	t.ScrollTrack = withAlpha(rgba(p.border), 60)
	t.ScrollThumb = rgba(p.scrollbar)
	t.Shadow = ui.RGBA{R: 0, G: 0, B: 0, A: 24}
	t.Backdrop = ui.RGBA{R: 0, G: 0, B: 0, A: 140}
	return t
}

// vizRGBA converts a palette's spectrum hex colours into ui colours.
func vizRGBA(p palette) []ui.RGBA {
	out := make([]ui.RGBA, 0, len(p.viz))
	for _, s := range p.viz {
		out = append(out, rgba(s))
	}
	if len(out) < 2 {
		out = []ui.RGBA{rgba(p.second), rgba(p.accent)}
	}
	return out
}
