package theme

// p is shorthand for a light/dark pair in the preset tables.
func p(light, dark string) Pair { return Pair{Light: light, Dark: dark} }

// Mango is the original Mangoamp palette: ripe mango, leaf green, and a
// warm paper tone. It is also the fallback whenever a theme cannot load.
func Mango() Palette {
	return Palette{
		Accent:     p("#B45309", "#FFB347"),
		Deep:       p("#9A3412", "#FB923C"),
		Second:     p("#3F6212", "#A3C56A"),
		Border:     p("#4D7C0F", "#7A9A52"),
		Muted:      p("#7A6858", "#9C8A78"),
		Faint:      p("#9C8B7B", "#6F6358"),
		Text:       p("#2C2118", "#F6ECDD"),
		Live:       p("#B91C1C", "#FF6B6B"),
		SelectedBg: p("#FBE3C2", "#392B1C"),
		SelectedFg: p("#7A3E00", "#FFD9A8"),
		TitleBg:    p("#B45309", "#FFB347"),
		TitleFg:    p("#FFF7E6", "#241A12"),
		// The spectrum runs from mango at the top to leaf green at the bottom.
		Viz: []Pair{
			Same("#E76F51"),
			Same("#F4A261"),
			Same("#F2C14E"),
			Same("#A7C957"),
			Same("#6A994E"),
		},
	}
}

// terminalPalette uses the 16 ANSI colours, so Mangoamp follows whatever
// scheme the terminal (or Omarchy, pywal, wallust...) has loaded.
func terminalPalette() Palette {
	return Palette{
		Accent:     Same("3"),
		Deep:       Same("5"),
		Second:     Same("2"),
		Border:     Same("6"),
		Muted:      Same("8"),
		Faint:      Same("8"),
		Text:       Same(""),
		Live:       Same("1"),
		SelectedBg: Same("8"),
		SelectedFg: Same("15"),
		TitleBg:    Same("3"),
		TitleFg:    Same("0"),
		Viz:        []Pair{Same("1"), Same("5"), Same("3"), Same("2"), Same("6")},
	}
}

func catppuccin() Palette {
	// Latte for light terminals, Mocha for dark ones.
	return Palette{
		Accent:     p("#FE640B", "#FAB387"),
		Deep:       p("#8839EF", "#CBA6F7"),
		Second:     p("#40A02B", "#A6E3A1"),
		Border:     p("#179299", "#94E2D5"),
		Muted:      p("#6C6F85", "#A6ADC8"),
		Faint:      p("#9CA0B0", "#6C7086"),
		Text:       p("#4C4F69", "#CDD6F4"),
		Live:       p("#D20F39", "#F38BA8"),
		SelectedBg: p("#CCD0DA", "#313244"),
		SelectedFg: p("#1E66F5", "#89B4FA"),
		TitleBg:    p("#FE640B", "#FAB387"),
		TitleFg:    p("#EFF1F5", "#1E1E2E"),
		Viz: []Pair{
			p("#D20F39", "#F38BA8"),
			p("#FE640B", "#FAB387"),
			p("#DF8E1D", "#F9E2AF"),
			p("#40A02B", "#A6E3A1"),
			p("#179299", "#94E2D5"),
		},
	}
}

func gruvbox() Palette {
	return Palette{
		Accent:     p("#AF3A03", "#FE8019"),
		Deep:       p("#9D0006", "#FB4934"),
		Second:     p("#79740E", "#B8BB26"),
		Border:     p("#427B58", "#8EC07C"),
		Muted:      p("#7C6F64", "#A89984"),
		Faint:      p("#A89984", "#665C54"),
		Text:       p("#3C3836", "#EBDBB2"),
		Live:       p("#9D0006", "#FB4934"),
		SelectedBg: p("#EBDBB2", "#3C3836"),
		SelectedFg: p("#B57614", "#FABD2F"),
		TitleBg:    p("#AF3A03", "#FE8019"),
		TitleFg:    p("#FBF1C7", "#282828"),
		Viz: []Pair{
			p("#9D0006", "#FB4934"),
			p("#AF3A03", "#FE8019"),
			p("#B57614", "#FABD2F"),
			p("#79740E", "#B8BB26"),
			p("#427B58", "#8EC07C"),
		},
	}
}

func nord() Palette {
	return Palette{
		Accent:     p("#5E81AC", "#88C0D0"),
		Deep:       p("#B48EAD", "#B48EAD"),
		Second:     p("#4C7A5A", "#A3BE8C"),
		Border:     p("#81A1C1", "#5E81AC"),
		Muted:      p("#4C566A", "#D8DEE9"),
		Faint:      p("#7B8394", "#4C566A"),
		Text:       p("#2E3440", "#ECEFF4"),
		Live:       p("#BF616A", "#BF616A"),
		SelectedBg: p("#E5E9F0", "#3B4252"),
		SelectedFg: p("#2E3440", "#8FBCBB"),
		TitleBg:    p("#5E81AC", "#88C0D0"),
		TitleFg:    p("#ECEFF4", "#2E3440"),
		Viz: []Pair{
			p("#BF616A", "#BF616A"),
			p("#D08770", "#D08770"),
			p("#C99A2E", "#EBCB8B"),
			p("#4C7A5A", "#A3BE8C"),
			p("#5E81AC", "#88C0D0"),
		},
	}
}

func tokyoNight() Palette {
	// Day for light terminals, Night for dark ones.
	return Palette{
		Accent:     p("#2E7DE9", "#7AA2F7"),
		Deep:       p("#9854F1", "#BB9AF7"),
		Second:     p("#587539", "#9ECE6A"),
		Border:     p("#007197", "#7DCFFF"),
		Muted:      p("#6172B0", "#A9B1D6"),
		Faint:      p("#848CB5", "#565F89"),
		Text:       p("#3760BF", "#C0CAF5"),
		Live:       p("#F52A65", "#F7768E"),
		SelectedBg: p("#C4C8DA", "#292E42"),
		SelectedFg: p("#2E7DE9", "#7DCFFF"),
		TitleBg:    p("#2E7DE9", "#7AA2F7"),
		TitleFg:    p("#E1E2E7", "#1A1B26"),
		Viz: []Pair{
			p("#F52A65", "#F7768E"),
			p("#B15C00", "#FF9E64"),
			p("#8C6C3E", "#E0AF68"),
			p("#587539", "#9ECE6A"),
			p("#007197", "#7DCFFF"),
		},
	}
}

func builtin(slug, name string, pal Palette) Theme {
	return Theme{Slug: slug, Name: name, Source: "built-in", palette: &pal}
}

func terminalBuiltin(slug, name, source string) Theme {
	return Theme{Slug: slug, Name: name, Source: "built-in", kind: DynamicTerminal, terminalSource: source}
}

// Builtins returns the presets in the order the theme key cycles them.
// "wallpaper" builds its palette from the desktop background. The terminal
// themes read the active palette of Konsole, GNOME Terminal, Ptyxis,
// Velocitty, or the GTK theme; "terminal" picks the one in use and falls back
// to the terminal's own ANSI colours.
func Builtins() Catalog {
	return Catalog{
		builtin(DefaultSlug, "Mango", Mango()),
		{Slug: WallpaperSlug, Name: "Wallpaper", Source: "built-in", kind: DynamicWallpaper},
		terminalBuiltin(TerminalSlug, "Terminal", "auto"),
		terminalBuiltin(KonsoleSlug, "Konsole", "konsole"),
		terminalBuiltin(GNOMETerminalSlug, "GNOME Terminal", "gnome-terminal"),
		terminalBuiltin(PtyxisSlug, "Ptyxis", "ptyxis"),
		terminalBuiltin(VelocittySlug, "Velocitty", "velocitty"),
		terminalBuiltin(GTKSlug, "GTK", "gtk"),
		builtin("catppuccin", "Catppuccin", catppuccin()),
		builtin("gruvbox", "Gruvbox", gruvbox()),
		builtin("nord", "Nord", nord()),
		builtin("tokyo-night", "Tokyo Night", tokyoNight()),
	}
}

// BuiltinsFor returns the presets available on this machine. Named terminal
// themes (Konsole, GNOME Terminal, Ptyxis, Velocitty) are left out when that
// terminal is not installed, so the theme key only cycles real choices. The
// generic "terminal" theme stays because it falls back to ANSI colours.
func BuiltinsFor(d TerminalDetector) Catalog {
	var out Catalog
	for _, t := range Builtins() {
		if t.kind == DynamicTerminal && t.terminalSource != "auto" && t.terminalSource != "terminal" && !d.sourceAvailable(t.terminalSource) {
			continue
		}
		out = append(out, t)
	}
	return out
}
