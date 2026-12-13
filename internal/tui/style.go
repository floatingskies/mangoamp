package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"
)

// The Mangoamp palette: ripe mango, leaf green, and a warm paper tone. All
// accents are adaptive so the interface also behaves with light terminals.
var (
	colMango = lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FFB347"}
	colDeep  = lipgloss.AdaptiveColor{Light: "#9A3412", Dark: "#FB923C"}
	colLeaf  = lipgloss.AdaptiveColor{Light: "#3F6212", Dark: "#A3C56A"}
	colLeaf2 = lipgloss.AdaptiveColor{Light: "#4D7C0F", Dark: "#7A9A52"}
	colMuted = lipgloss.AdaptiveColor{Light: "#7A6858", Dark: "#9C8A78"}
	colFaint = lipgloss.AdaptiveColor{Light: "#9C8B7B", Dark: "#6F6358"}
	colText  = lipgloss.AdaptiveColor{Light: "#2C2118", Dark: "#F6ECDD"}
	colLive  = lipgloss.AdaptiveColor{Light: "#B91C1C", Dark: "#FF6B6B"}

	// A soft paper highlight reads better than a solid orange block.
	colSelectedBg = lipgloss.AdaptiveColor{Light: "#FBE3C2", Dark: "#392B1C"}
	colSelectedFg = lipgloss.AdaptiveColor{Light: "#7A3E00", Dark: "#FFD9A8"}

	// Title strips: a filled bar marks the pane that takes the keys.
	colTitleBg = lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FFB347"}
	colTitleFg = lipgloss.AdaptiveColor{Light: "#FFF7E6", Dark: "#241A12"}
)

var (
	styleVersion   = lipgloss.NewStyle().Foreground(colFaint)
	styleSubtitle  = lipgloss.NewStyle().Foreground(colMuted)
	styleKey       = lipgloss.NewStyle().Bold(true).Foreground(colMango)
	styleKeyDesc   = lipgloss.NewStyle().Foreground(colMuted)
	styleLabel     = lipgloss.NewStyle().Bold(true).Foreground(colLeaf)
	styleMuted     = lipgloss.NewStyle().Foreground(colMuted)
	styleFaint     = lipgloss.NewStyle().Foreground(colFaint)
	styleNow       = lipgloss.NewStyle().Foreground(colText)
	styleName      = lipgloss.NewStyle().Bold(true).Foreground(colMango)
	styleLive      = lipgloss.NewStyle().Bold(true).Foreground(colLive)
	styleLiveDim   = lipgloss.NewStyle().Bold(true).Foreground(colDeep)
	stylePaused    = lipgloss.NewStyle().Bold(true).Foreground(colDeep)
	styleStandby   = lipgloss.NewStyle().Foreground(colMuted)
	styleError     = lipgloss.NewStyle().Foreground(colLive)
	styleStar      = lipgloss.NewStyle().Foreground(colMango)
	stylePlay      = lipgloss.NewStyle().Bold(true).Foreground(colMango)
	styleSelected  = lipgloss.NewStyle().Bold(true).Foreground(colSelectedFg).Background(colSelectedBg)
	styleLeafEdge  = lipgloss.NewStyle().Foreground(colLeaf2)
	styleMangoEdge = lipgloss.NewStyle().Foreground(colDeep)
	styleVolEmpty  = lipgloss.NewStyle().Foreground(colFaint)
	// Window chrome, Winamp style.
	styleBarEdge     = lipgloss.NewStyle().Foreground(colLeaf2)
	styleBarTitle    = lipgloss.NewStyle().Bold(true).Foreground(colTitleFg).Background(colTitleBg)
	styleTitleActive = lipgloss.NewStyle().Bold(true).Foreground(colTitleFg).Background(colTitleBg)
	styleTitleIdle   = lipgloss.NewStyle().Bold(true).Foreground(colMuted).Background(colSelectedBg)
	styleTrack       = lipgloss.NewStyle().Foreground(colText)
	styleTime        = lipgloss.NewStyle().Foreground(colFaint)
	styleTransport   = lipgloss.NewStyle().Foreground(colLeaf)
)

// The bar gradient runs from leaf green at the bottom to mango at the top.
var vizColors = []string{
	"#E76F51",
	"#F4A261",
	"#F2C14E",
	"#A7C957",
	"#6A994E",
}

// Rendered once: per-rune gradients would be wasteful in the draw loop.
var (
	wordmarkText = gradientText("MANGOAMP",
		[2]string{"#B45309", "#3F6212"},
		[2]string{"#FFC24B", "#A3C56A"})
	ruleText = gradientText(strings.Repeat("─", 32),
		[2]string{"#9A3412", "#3F6212"},
		[2]string{"#FB923C", "#A3C56A"})
	volFillRunes = buildFillRunes(volumeBarMax)
	vizRowStyles = buildVizStyles()
)

// gradientColors returns n adaptive colours between two light-mode and two
// dark-mode hex colours. lipgloss then picks the pair that matches the
// terminal background.
func gradientColors(n int, light, dark [2]string) []lipgloss.AdaptiveColor {
	out := make([]lipgloss.AdaptiveColor, n)
	for i := range out {
		t := 0.0
		if n > 1 {
			t = float64(i) / float64(n-1)
		}
		out[i] = lipgloss.AdaptiveColor{
			Light: hexLerp(light[0], light[1], t),
			Dark:  hexLerp(dark[0], dark[1], t),
		}
	}
	return out
}

func buildFillRunes(n int) []string {
	colors := gradientColors(n,
		[2]string{"#3F6212", "#B45309"},
		[2]string{"#A3C56A", "#FFB347"})
	out := make([]string, n)
	for i, col := range colors {
		out[i] = lipgloss.NewStyle().Foreground(col).Render("▰")
	}
	return out
}

func buildVizStyles() []lipgloss.Style {
	out := make([]lipgloss.Style, len(vizColors))
	for i, hex := range vizColors {
		out[i] = lipgloss.NewStyle().Foreground(lipgloss.Color(hex))
	}
	return out
}

// gradientText colours each rune along the gradient with a bold face.
func gradientText(s string, light, dark [2]string) string {
	runes := []rune(s)
	var b strings.Builder
	for i, col := range gradientColors(len(runes), light, dark) {
		b.WriteString(lipgloss.NewStyle().Bold(true).Foreground(col).Render(string(runes[i])))
	}
	return b.String()
}

func hexLerp(from, to string, t float64) string {
	a, err := colorful.Hex(from)
	if err != nil {
		return from
	}
	b, err := colorful.Hex(to)
	if err != nil {
		return to
	}
	return a.BlendLab(b, min(max(t, 0), 1)).Hex()
}

// spinnerFrames rotate while Mangoamp waits for track info.
var spinnerFrames = []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")

func spinnerFrame(frame int) string {
	return string(spinnerFrames[frame%len(spinnerFrames)])
}
