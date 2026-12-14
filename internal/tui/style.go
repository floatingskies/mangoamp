package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"

	"mangoamp/internal/theme"
)

// The interface paints with one palette at a time. Every style below is
// rebuilt by applyPalette, so a new theme, or a new wallpaper, takes effect
// on the next frame. All colours are adaptive: lipgloss picks the light or
// the dark half to match the terminal background.
var (
	colMango, colDeep, colLeaf, colLeaf2 lipgloss.AdaptiveColor
	colMuted, colFaint, colText, colLive lipgloss.AdaptiveColor
	colSelectedBg, colSelectedFg         lipgloss.AdaptiveColor
	colTitleBg, colTitleFg               lipgloss.AdaptiveColor
)

var (
	styleVersion   lipgloss.Style
	styleSubtitle  lipgloss.Style
	styleKey       lipgloss.Style
	styleKeyDesc   lipgloss.Style
	styleLabel     lipgloss.Style
	styleMuted     lipgloss.Style
	styleFaint     lipgloss.Style
	styleNow       lipgloss.Style
	styleName      lipgloss.Style
	styleLive      lipgloss.Style
	styleLiveDim   lipgloss.Style
	stylePaused    lipgloss.Style
	styleStandby   lipgloss.Style
	styleError     lipgloss.Style
	styleStar      lipgloss.Style
	stylePlay      lipgloss.Style
	styleSelected  lipgloss.Style
	styleLeafEdge  lipgloss.Style
	styleMangoEdge lipgloss.Style
	styleVolEmpty  lipgloss.Style
	// Window chrome, Winamp style.
	styleBarEdge     lipgloss.Style
	styleBarTitle    lipgloss.Style
	styleTitleActive lipgloss.Style
	styleTitleIdle   lipgloss.Style
	styleTrack       lipgloss.Style
	styleTime        lipgloss.Style
	styleTransport   lipgloss.Style
)

// Rendered once per palette: per-rune gradients would be wasteful in the
// draw loop.
var (
	wordmarkText string
	ruleText     string
	volFillRunes []string
	vizRowStyles []lipgloss.Style
)

func init() { applyPalette(theme.Mango()) }

func adaptive(p theme.Pair) lipgloss.AdaptiveColor {
	return lipgloss.AdaptiveColor{Light: p.Light, Dark: p.Dark}
}

// applyPalette rebuilds every colour and style from p.
func applyPalette(p theme.Palette) {
	colMango = adaptive(p.Accent)
	colDeep = adaptive(p.Deep)
	colLeaf = adaptive(p.Second)
	colLeaf2 = adaptive(p.Border)
	colMuted = adaptive(p.Muted)
	colFaint = adaptive(p.Faint)
	colText = adaptive(p.Text)
	colLive = adaptive(p.Live)
	colSelectedBg = adaptive(p.SelectedBg)
	colSelectedFg = adaptive(p.SelectedFg)
	colTitleBg = adaptive(p.TitleBg)
	colTitleFg = adaptive(p.TitleFg)

	styleVersion = lipgloss.NewStyle().Foreground(colFaint)
	styleSubtitle = lipgloss.NewStyle().Foreground(colMuted)
	styleKey = lipgloss.NewStyle().Bold(true).Foreground(colMango)
	styleKeyDesc = lipgloss.NewStyle().Foreground(colMuted)
	styleLabel = lipgloss.NewStyle().Bold(true).Foreground(colLeaf)
	styleMuted = lipgloss.NewStyle().Foreground(colMuted)
	styleFaint = lipgloss.NewStyle().Foreground(colFaint)
	styleNow = lipgloss.NewStyle().Foreground(colText)
	styleName = lipgloss.NewStyle().Bold(true).Foreground(colMango)
	styleLive = lipgloss.NewStyle().Bold(true).Foreground(colLive)
	styleLiveDim = lipgloss.NewStyle().Bold(true).Foreground(colDeep)
	stylePaused = lipgloss.NewStyle().Bold(true).Foreground(colDeep)
	styleStandby = lipgloss.NewStyle().Foreground(colMuted)
	styleError = lipgloss.NewStyle().Foreground(colLive)
	styleStar = lipgloss.NewStyle().Foreground(colMango)
	stylePlay = lipgloss.NewStyle().Bold(true).Foreground(colMango)
	// A soft highlight reads better than a solid accent block.
	styleSelected = lipgloss.NewStyle().Bold(true).Foreground(colSelectedFg).Background(colSelectedBg)
	styleLeafEdge = lipgloss.NewStyle().Foreground(colLeaf2)
	styleMangoEdge = lipgloss.NewStyle().Foreground(colDeep)
	styleVolEmpty = lipgloss.NewStyle().Foreground(colFaint)
	styleBarEdge = lipgloss.NewStyle().Foreground(colLeaf2)
	// Title strips: a filled bar marks the pane that takes the keys.
	styleBarTitle = lipgloss.NewStyle().Bold(true).Foreground(colTitleFg).Background(colTitleBg)
	styleTitleActive = lipgloss.NewStyle().Bold(true).Foreground(colTitleFg).Background(colTitleBg)
	styleTitleIdle = lipgloss.NewStyle().Bold(true).Foreground(colMuted).Background(colSelectedBg)
	styleTrack = lipgloss.NewStyle().Foreground(colText)
	styleTime = lipgloss.NewStyle().Foreground(colFaint)
	styleTransport = lipgloss.NewStyle().Foreground(colLeaf)

	// The wordmark runs from the accent into the secondary colour, the rule
	// from the deep accent, and the volume bar fills from secondary to
	// accent.
	wordmarkText = gradientText("MANGOAMP", p.Accent, p.Second)
	ruleText = gradientText(strings.Repeat("─", 32), p.Deep, p.Second)
	volFillRunes = buildFillRunes(volumeBarMax, p.Second, p.Accent)
	vizRowStyles = buildVizStyles(p.Viz)
}

// gradientColors returns n adaptive colours from one pair to another. Each
// half (light and dark) is blended on its own; lipgloss then picks the half
// that matches the terminal background.
func gradientColors(n int, from, to theme.Pair) []lipgloss.AdaptiveColor {
	out := make([]lipgloss.AdaptiveColor, n)
	for i := range out {
		t := 0.0
		if n > 1 {
			t = float64(i) / float64(n-1)
		}
		out[i] = lipgloss.AdaptiveColor{
			Light: hexLerp(from.Light, to.Light, t),
			Dark:  hexLerp(from.Dark, to.Dark, t),
		}
	}
	return out
}

func buildFillRunes(n int, from, to theme.Pair) []string {
	out := make([]string, n)
	for i, col := range gradientColors(n, from, to) {
		out[i] = lipgloss.NewStyle().Foreground(col).Render("▰")
	}
	return out
}

func buildVizStyles(viz []theme.Pair) []lipgloss.Style {
	if len(viz) == 0 {
		viz = theme.Mango().Viz
	}
	out := make([]lipgloss.Style, len(viz))
	for i, pair := range viz {
		out[i] = lipgloss.NewStyle().Foreground(adaptive(pair))
	}
	return out
}

// gradientText colours each rune along the gradient with a bold face.
func gradientText(s string, from, to theme.Pair) string {
	runes := []rune(s)
	var b strings.Builder
	for i, col := range gradientColors(len(runes), from, to) {
		b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(col).Render(string(runes[i])))
	}
	return b.String()
}

// hexLerp blends two "#RRGGBB" colours in Lab. ANSI indexes and the
// terminal default cannot be blended, so they switch over at the midpoint.
func hexLerp(from, to string, t float64) string {
	a, errA := colorful.Hex(from)
	b, errB := colorful.Hex(to)
	if errA != nil || errB != nil || !theme.IsHex(from) || !theme.IsHex(to) {
		if t < 0.5 {
			return from
		}
		return to
	}
	return a.BlendLab(b, min(max(t, 0), 1)).Hex()
}

// stationColours caches the adaptive colour built from a station accent, so
// the draw loop never parses the same hex twice.
var stationColours = map[string]lipgloss.AdaptiveColor{}

// stationColour turns a station's own accent into a colour that fits the
// current theme: the plain hue on a dark terminal, and a deeper shade on a
// light one so it stays readable on the paper palette. A station without a
// valid hex accent falls back to the theme accent.
func stationColour(hex string) lipgloss.AdaptiveColor {
	if c, ok := stationColours[hex]; ok {
		return c
	}
	h, err := colorful.Hex(strings.ToUpper(hex))
	if err != nil {
		return colMango // not cached: the fallback follows the theme
	}
	col := lipgloss.AdaptiveColor{
		Light: h.BlendLab(colorful.Color{}, 0.35).Hex(),
		Dark:  strings.ToUpper(hex),
	}
	stationColours[hex] = col
	return col
}

// stationStyle is the text style of a station's own colour.
func stationStyle(hex string) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(stationColour(hex))
}

// spinnerFrames rotate while Mangoamp waits for track info.
var spinnerFrames = []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")

func spinnerFrame(frame int) string {
	return string(spinnerFrames[frame%len(spinnerFrames)])
}
