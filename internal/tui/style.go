package tui

import "github.com/charmbracelet/lipgloss"

// The Mangoamp palette: ripe mango, leaf green, and a warm paper tone. All
// accents are adaptive so the interface also behaves with light terminals.
var (
	colMango = lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FFB347"}
	colDeep  = lipgloss.AdaptiveColor{Light: "#9A3412", Dark: "#FB923C"}
	colLeaf  = lipgloss.AdaptiveColor{Light: "#3F6212", Dark: "#A3C56A"}
	colLeaf2 = lipgloss.AdaptiveColor{Light: "#4D7C0F", Dark: "#7A9A52"}
	colPaint = lipgloss.AdaptiveColor{Light: "#5F4632", Dark: "#CBB49A"}
	colMuted = lipgloss.AdaptiveColor{Light: "#7A6858", Dark: "#9C8A78"}
	colFaint = lipgloss.AdaptiveColor{Light: "#9C8B7B", Dark: "#6F6358"}
	colText  = lipgloss.AdaptiveColor{Light: "#2C2118", Dark: "#F6ECDD"}
	colLive  = lipgloss.AdaptiveColor{Light: "#B91C1C", Dark: "#FF6B6B"}

	colSelectedBg = lipgloss.Color("#F2A63B")
	colSelectedFg = lipgloss.Color("#241708")
)

var (
	styleWordmark  = lipgloss.NewStyle().Bold(true).Foreground(colMango)
	styleVersion   = lipgloss.NewStyle().Foreground(colFaint)
	styleSubtitle  = lipgloss.NewStyle().Foreground(colMuted)
	styleRule      = lipgloss.NewStyle().Foreground(colLeaf2)
	styleKey       = lipgloss.NewStyle().Bold(true).Foreground(colMango)
	styleKeyDesc   = lipgloss.NewStyle().Foreground(colMuted)
	styleLabel     = lipgloss.NewStyle().Bold(true).Foreground(colLeaf)
	styleMuted     = lipgloss.NewStyle().Foreground(colMuted)
	styleFaint     = lipgloss.NewStyle().Foreground(colFaint)
	styleNow       = lipgloss.NewStyle().Foreground(colText)
	styleName      = lipgloss.NewStyle().Bold(true).Foreground(colMango)
	styleLive      = lipgloss.NewStyle().Bold(true).Foreground(colLive)
	stylePaused    = lipgloss.NewStyle().Bold(true).Foreground(colDeep)
	styleStandby   = lipgloss.NewStyle().Foreground(colMuted)
	styleError     = lipgloss.NewStyle().Foreground(colLive)
	styleStar      = lipgloss.NewStyle().Foreground(colMango)
	stylePlay      = lipgloss.NewStyle().Bold(true).Foreground(colMango)
	styleSelected  = lipgloss.NewStyle().Bold(true).Foreground(colSelectedFg).Background(colSelectedBg)
	styleBorder    = lipgloss.NewStyle().Foreground(colPaint)
	styleLeafEdge  = lipgloss.NewStyle().Foreground(colLeaf2)
	styleMangoEdge = lipgloss.NewStyle().Foreground(colDeep)
	styleVolFill   = lipgloss.NewStyle().Foreground(colMango)
	styleVolEmpty  = lipgloss.NewStyle().Foreground(colFaint)
	styleArtTop    = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFC24B"))
	styleArtMid    = lipgloss.NewStyle().Foreground(lipgloss.Color("#F59E0B"))
	styleArtLow    = lipgloss.NewStyle().Foreground(lipgloss.Color("#D97706"))
)

// The bar gradient runs from leaf green at the bottom to mango at the top.
var vizColors = []string{
	"#E76F51",
	"#F4A261",
	"#F2C14E",
	"#A7C957",
	"#6A994E",
}

func styleDot(hex string) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(hex))
}
