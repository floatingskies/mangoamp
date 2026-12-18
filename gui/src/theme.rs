//! Colour themes shared with the TUI, each with a complete light and dark
//! palette. The GUI follows the desktop's colour-scheme preference and picks
//! the matching half of the palette, so widgets never mix the two modes.
//!
//! The `wallpaper` entry is a placeholder: the actual palette comes from the
//! desktop background (see `wallpaper.rs`). Before it is extracted, or when
//! no wallpaper can be found, it falls back to the Mango colours.

use serde::{Deserialize, Serialize};

pub const WALLPAPER_SLUG: &str = "wallpaper";

#[derive(Clone, Copy)]
#[allow(dead_code)]
struct RawPalette {
    accent: &'static str,
    deep: &'static str,
    second: &'static str,
    border: &'static str,
    muted: &'static str,
    faint: &'static str,
    text: &'static str,
    live: &'static str,
    selected_bg: &'static str,
    selected_fg: &'static str,
    title_bg: &'static str,
    title_fg: &'static str,
    viz: [&'static str; 5],
}

pub struct ThemeDef {
    pub slug: &'static str,
    pub name: &'static str,
    light: RawPalette,
    dark: RawPalette,
}

/// Resolved colours for one theme in light or dark mode.
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Palette {
    pub name: String,
    #[allow(dead_code)]
    pub dark: bool,
    pub accent: String,
    pub accent_hover: String,
    pub second: String,
    pub border: String,
    pub muted: String,
    pub faint: String,
    pub text: String,
    pub live: String,
    pub selected_bg: String,
    pub selected_fg: String,
    pub title_fg: String,
    pub bg: String,
    pub panel: String,
    pub surface: String,
    pub hover: String,
    pub description: String,
    pub scrollbar: String,
    pub viz: Vec<String>,
}

/// Static themes in the same order and colours as the TUI presets.
pub fn themes() -> Vec<ThemeDef> {
    let mango = ThemeDef {
        slug: "mango",
        name: "Mango",
        light: RawPalette {
            accent: "#B45309",
            deep: "#9A3412",
            second: "#3F6212",
            border: "#4D7C0F",
            muted: "#7A6858",
            faint: "#9C8B7B",
            text: "#2C2118",
            live: "#B91C1C",
            selected_bg: "#FBE3C2",
            selected_fg: "#7A3E00",
            title_bg: "#B45309",
            title_fg: "#FFF7E6",
            viz: ["#E76F51", "#F4A261", "#F2C14E", "#A7C957", "#6A994E"],
        },
        dark: RawPalette {
            accent: "#FFB347",
            deep: "#FB923C",
            second: "#A3C56A",
            border: "#7A9A52",
            muted: "#9C8A78",
            faint: "#6F6358",
            text: "#F6ECDD",
            live: "#FF6B6B",
            selected_bg: "#392B1C",
            selected_fg: "#FFD9A8",
            title_bg: "#FFB347",
            title_fg: "#241A12",
            viz: ["#E76F51", "#F4A261", "#F2C14E", "#A7C957", "#6A994E"],
        },
    };
    let catppuccin = ThemeDef {
        slug: "catppuccin",
        name: "Catppuccin",
        light: RawPalette {
            accent: "#FE640B",
            deep: "#8839EF",
            second: "#40A02B",
            border: "#179299",
            muted: "#6C6F85",
            faint: "#9CA0B0",
            text: "#4C4F69",
            live: "#D20F39",
            selected_bg: "#CCD0DA",
            selected_fg: "#1E66F5",
            title_bg: "#FE640B",
            title_fg: "#EFF1F5",
            viz: ["#D20F39", "#FE640B", "#DF8E1D", "#40A02B", "#179299"],
        },
        dark: RawPalette {
            accent: "#FAB387",
            deep: "#CBA6F7",
            second: "#A6E3A1",
            border: "#94E2D5",
            muted: "#A6ADC8",
            faint: "#6C7086",
            text: "#CDD6F4",
            live: "#F38BA8",
            selected_bg: "#313244",
            selected_fg: "#89B4FA",
            title_bg: "#FAB387",
            title_fg: "#1E1E2E",
            viz: ["#F38BA8", "#FAB387", "#F9E2AF", "#A6E3A1", "#94E2D5"],
        },
    };
    let gruvbox = ThemeDef {
        slug: "gruvbox",
        name: "Gruvbox",
        light: RawPalette {
            accent: "#AF3A03",
            deep: "#9D0006",
            second: "#79740E",
            border: "#427B58",
            muted: "#7C6F64",
            faint: "#A89984",
            text: "#3C3836",
            live: "#9D0006",
            selected_bg: "#EBDBB2",
            selected_fg: "#B57614",
            title_bg: "#AF3A03",
            title_fg: "#FBF1C7",
            viz: ["#9D0006", "#AF3A03", "#B57614", "#79740E", "#427B58"],
        },
        dark: RawPalette {
            accent: "#FE8019",
            deep: "#FB4934",
            second: "#B8BB26",
            border: "#8EC07C",
            muted: "#A89984",
            faint: "#665C54",
            text: "#EBDBB2",
            live: "#FB4934",
            selected_bg: "#3C3836",
            selected_fg: "#FABD2F",
            title_bg: "#FE8019",
            title_fg: "#282828",
            viz: ["#FB4934", "#FE8019", "#FABD2F", "#B8BB26", "#8EC07C"],
        },
    };
    let nord = ThemeDef {
        slug: "nord",
        name: "Nord",
        light: RawPalette {
            accent: "#5E81AC",
            deep: "#B48EAD",
            second: "#4C7A5A",
            border: "#81A1C1",
            muted: "#4C566A",
            faint: "#7B8394",
            text: "#2E3440",
            live: "#BF616A",
            selected_bg: "#E5E9F0",
            selected_fg: "#2E3440",
            title_bg: "#5E81AC",
            title_fg: "#ECEFF4",
            viz: ["#BF616A", "#D08770", "#C99A2E", "#4C7A5A", "#5E81AC"],
        },
        dark: RawPalette {
            accent: "#88C0D0",
            deep: "#B48EAD",
            second: "#A3BE8C",
            border: "#5E81AC",
            muted: "#D8DEE9",
            faint: "#4C566A",
            text: "#ECEFF4",
            live: "#BF616A",
            selected_bg: "#3B4252",
            selected_fg: "#8FBCBB",
            title_bg: "#88C0D0",
            title_fg: "#2E3440",
            viz: ["#BF616A", "#D08770", "#EBCB8B", "#A3BE8C", "#88C0D0"],
        },
    };
    let tokyo = ThemeDef {
        slug: "tokyo-night",
        name: "Tokyo Night",
        light: RawPalette {
            accent: "#2E7DE9",
            deep: "#9854F1",
            second: "#587539",
            border: "#007197",
            muted: "#6172B0",
            faint: "#848CB5",
            text: "#3760BF",
            live: "#F52A65",
            selected_bg: "#C4C8DA",
            selected_fg: "#2E7DE9",
            title_bg: "#2E7DE9",
            title_fg: "#E1E2E7",
            viz: ["#F52A65", "#B15C00", "#8C6C3E", "#587539", "#007197"],
        },
        dark: RawPalette {
            accent: "#7AA2F7",
            deep: "#BB9AF7",
            second: "#9ECE6A",
            border: "#7DCFFF",
            muted: "#A9B1D6",
            faint: "#565F89",
            text: "#C0CAF5",
            live: "#F7768E",
            selected_bg: "#292E42",
            selected_fg: "#7DCFFF",
            title_bg: "#7AA2F7",
            title_fg: "#1A1B26",
            viz: ["#F7768E", "#FF9E64", "#E0AF68", "#9ECE6A", "#7DCFFF"],
        },
    };
    let wallpaper = ThemeDef {
        slug: WALLPAPER_SLUG,
        name: "Wallpaper",
        light: mango.light,
        dark: mango.dark,
    };
    vec![mango, wallpaper, catppuccin, gruvbox, nord, tokyo]
}

/// Finds a theme by slug; TUI-only dynamic themes fall back to Mango.
pub fn theme_index(slug: &str) -> Option<usize> {
    themes()
        .iter()
        .position(|t| t.slug.eq_ignore_ascii_case(slug.trim()))
}

fn rgb(hex: &str) -> (u8, u8, u8) {
    let h = hex.trim_start_matches('#');
    if h.len() != 6 {
        return (128, 128, 128);
    }
    let r = u8::from_str_radix(&h[0..2], 16).unwrap_or(128);
    let g = u8::from_str_radix(&h[2..4], 16).unwrap_or(128);
    let b = u8::from_str_radix(&h[4..6], 16).unwrap_or(128);
    (r, g, b)
}

fn hex(r: u8, g: u8, b: u8) -> String {
    format!("#{r:02X}{g:02X}{b:02X}")
}

/// Mixes two hex colours. t is 0 for a and 1 for b.
pub fn mix(a: &str, b: &str, t: f64) -> String {
    let (ar, ag, ab) = rgb(a);
    let (br, bg, bb) = rgb(b);
    let t = t.clamp(0.0, 1.0);
    let f = |x: u8, y: u8| -> u8 { (x as f64 + (y as f64 - x as f64) * t).round() as u8 };
    hex(f(ar, br), f(ag, bg), f(ab, bb))
}

/// Raw role colours for one mode, as used to resolve a complete palette.
#[derive(Clone, Debug)]
pub struct RawColors {
    pub accent: String,
    pub second: String,
    pub border: String,
    pub muted: String,
    pub faint: String,
    pub text: String,
    pub live: String,
    pub selected_bg: String,
    pub selected_fg: String,
    pub title_fg: String,
    pub viz: Vec<String>,
}

/// Turns raw role colours into a complete palette with derived surfaces.
pub fn resolve_palette(name: &str, dark: bool, raw: &RawColors) -> Palette {
    // Window and panel surfaces follow the same scheme as the palette:
    // light uses the paper title colour, dark uses the deep title colour.
    let bg = raw.title_fg.clone();
    let surface = raw.selected_bg.clone();
    let panel = mix(&bg, &surface, if dark { 0.42 } else { 0.38 });
    let hover = mix(&surface, &raw.text, if dark { 0.10 } else { 0.09 });
    let selected_bg = mix(&raw.selected_bg, &raw.accent, if dark { 0.20 } else { 0.16 });
    let description = mix(&raw.text, &raw.muted, 0.35);
    let scrollbar = mix(&raw.muted, &bg, 0.45);
    let accent_hover = mix(&raw.accent, &raw.text, if dark { 0.18 } else { 0.14 });
    Palette {
        name: name.to_string(),
        dark,
        accent: raw.accent.clone(),
        accent_hover,
        second: raw.second.clone(),
        border: raw.border.clone(),
        muted: raw.muted.clone(),
        faint: raw.faint.clone(),
        text: raw.text.clone(),
        live: raw.live.clone(),
        selected_bg,
        selected_fg: raw.selected_fg.clone(),
        title_fg: raw.title_fg.clone(),
        bg,
        panel,
        surface,
        hover,
        description,
        scrollbar,
        viz: raw.viz.clone(),
    }
}

/// Resolves a theme in light or dark mode into a complete palette.
pub fn palette(slug: &str, dark: bool) -> Palette {
    let list = themes();
    let def = list
        .iter()
        .find(|t| t.slug.eq_ignore_ascii_case(slug))
        .unwrap_or(&list[0]);
    let raw = if dark { def.dark } else { def.light };
    let colors = RawColors {
        accent: raw.accent.to_string(),
        second: raw.second.to_string(),
        border: raw.border.to_string(),
        muted: raw.muted.to_string(),
        faint: raw.faint.to_string(),
        text: raw.text.to_string(),
        live: raw.live.to_string(),
        selected_bg: raw.selected_bg.to_string(),
        selected_fg: raw.selected_fg.to_string(),
        title_fg: raw.title_fg.to_string(),
        viz: raw.viz.iter().map(|s| s.to_string()).collect(),
    };
    resolve_palette(def.name, dark, &colors)
}

/// Full stylesheet for one palette. Every widget the app shows is styled,
/// so GTK's default light/dark theme never leaks in and mixes the modes.
pub fn css(p: &Palette) -> String {
    format!(
        r#"
window, .background {{
  background-color: {bg};
  color: {text};
}}
headerbar {{
  background: {panel};
  border-bottom: 1px solid {border};
  box-shadow: none;
  min-height: 46px;
  padding: 0 10px;
  color: {text};
}}
headerbar label {{
  color: {text};
  font-weight: 700;
}}
headerbar button {{
  background: transparent;
  border: 1px solid transparent;
  box-shadow: none;
  color: {text};
  border-radius: 8px;
  padding: 4px 10px;
}}
headerbar button:hover {{
  background: {surface};
  border-color: {border};
}}
.pane-left {{
  background-color: {panel};
  border-right: 1px solid {border};
}}
.pane-right {{
  background-color: {bg};
}}
.mango-emoji {{
  font-size: 64px;
}}
.station-title {{
  font-size: 30px;
  font-weight: 800;
  color: {accent};
}}
.genre {{
  color: {second};
  font-weight: 600;
}}
.muted {{
  color: {muted};
}}
.faint {{
  color: {faint};
}}
.description {{
  font-size: 14px;
  color: {description};
}}
.now {{
  font-size: 16px;
  color: {selected_fg};
  font-weight: 600;
}}
.live {{
  color: {live};
  font-weight: 800;
}}
.standby {{
  color: {faint};
  font-weight: 700;
}}
.row-name {{
  font-weight: 700;
  color: {text};
}}
.row-genre {{
  font-size: 12px;
  color: {muted};
}}
.star {{
  color: {accent};
  font-size: 14px;
}}
.star-dim {{
  color: {faint};
  font-size: 14px;
}}
.accent-dot {{
  font-size: 14px;
}}
.section-title {{
  font-size: 11px;
  font-weight: 800;
  color: {muted};
  letter-spacing: 1px;
}}
.status {{
  padding: 7px 16px;
  background-color: {surface};
  border-top: 1px solid {border};
  color: {muted};
  font-size: 12px;
}}
entry {{
  background: {surface};
  color: {text};
  border: 1px solid {border};
  border-radius: 9px;
  padding: 7px 10px;
  box-shadow: none;
  caret-color: {accent};
}}
entry:focus-within {{
  border-color: {accent};
}}
entry placeholder, entry text placeholder {{
  color: {muted};
}}
selection {{
  background: {accent};
  color: {title_fg};
}}
button {{
  background: {surface};
  color: {text};
  border: 1px solid {border};
  border-radius: 9px;
  box-shadow: none;
  padding: 6px 12px;
}}
button:hover {{
  background: {hover};
}}
button:active {{
  background: {selected_bg};
}}
button:disabled {{
  color: {faint};
  border-color: {faint};
  background: transparent;
}}
button.play {{
  background: {accent};
  color: {title_fg};
  border: none;
  font-weight: 700;
  border-radius: 999px;
  padding: 8px 22px;
}}
button.play:hover {{
  background: {accent_hover};
}}
button.transport {{
  padding: 6px 12px;
  min-width: 22px;
  font-weight: 700;
}}
button.transport.active {{
  background: {accent};
  color: {title_fg};
  border-color: {accent};
}}
button.fav {{
  border-radius: 999px;
  padding: 8px 16px;
}}
button.mute {{
  border-radius: 999px;
  padding: 6px 12px;
}}
scale {{
  padding: 0;
}}
scale trough {{
  background: {surface};
  border: 1px solid {border};
  min-height: 6px;
  border-radius: 999px;
}}
scale highlight {{
  background: {accent};
  border-radius: 999px;
}}
scale slider {{
  background: {accent};
  border: 2px solid {title_fg};
  min-width: 12px;
  min-height: 12px;
  border-radius: 999px;
  margin: -5px;
}}
scrollbar {{
  background: transparent;
  border: none;
}}
scrollbar trough {{
  background: transparent;
}}
scrollbar slider {{
  background: {scrollbar};
  border-radius: 999px;
  min-width: 6px;
  min-height: 6px;
}}
scrollbar slider:hover {{
  background: {accent};
}}
separator {{
  background: {border};
  min-height: 1px;
}}
list, listbox {{
  background: transparent;
  color: {text};
}}
listbox row {{
  padding: 6px 8px;
  border-radius: 8px;
  background: transparent;
}}
listbox row:hover {{
  background: {surface};
}}
listbox row:selected {{
  background: {selected_bg};
}}
listbox row:selected .row-name {{
  color: {selected_fg};
}}
listbox row:selected .row-genre {{
  color: {selected_fg};
}}
.track-row {{
  padding: 4px 2px;
}}
.track-title {{
  font-size: 13px;
  color: {text};
}}
.track-time {{
  font-size: 11px;
  color: {muted};
}}
.track-star {{
  background: transparent;
  border: none;
  box-shadow: none;
  padding: 2px 6px;
}}
.track-star:hover {{
  background: {surface};
}}
visualizer {{
  background: transparent;
}}
.popover > contents {{
  background: {surface};
  color: {text};
  border: 1px solid {border};
}}
tooltip {{
  background: {surface};
  color: {text};
  border: 1px solid {border};
}}
"#,
        bg = p.bg,
        panel = p.panel,
        surface = p.surface,
        hover = p.hover,
        text = p.text,
        muted = p.muted,
        faint = p.faint,
        border = p.border,
        accent = p.accent,
        accent_hover = p.accent_hover,
        second = p.second,
        live = p.live,
        selected_bg = p.selected_bg,
        selected_fg = p.selected_fg,
        title_fg = p.title_fg,
        description = p.description,
        scrollbar = p.scrollbar,
    )
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn themes_have_complete_light_and_dark_palettes() {
        for def in themes() {
            for dark in [false, true] {
                let p = palette(def.slug, dark);
                for value in [
                    &p.bg,
                    &p.panel,
                    &p.surface,
                    &p.hover,
                    &p.text,
                    &p.muted,
                    &p.faint,
                    &p.accent,
                    &p.selected_bg,
                    &p.selected_fg,
                    &p.border,
                    &p.title_fg,
                ] {
                    assert_eq!(value.len(), 7, "{} colour {value}", def.slug);
                    assert!(value.starts_with('#'));
                }
                assert_eq!(p.viz.len(), 5);
                let css = css(&p);
                assert!(css.contains(&p.bg));
                assert!(!css.contains("{bg}"));
            }
        }
    }

    #[test]
    fn light_and_dark_differ() {
        let light = palette("mango", false);
        let dark = palette("mango", true);
        assert_ne!(light.bg, dark.bg);
        assert_ne!(light.text, dark.text);
        assert_eq!(light.dark, false);
        assert_eq!(dark.dark, true);
    }

    #[test]
    fn unknown_theme_falls_back_to_mango() {
        assert_eq!(palette("nope", true).name, "Mango");
        assert_eq!(theme_index("wallpaper"), Some(1));
        assert_eq!(palette("wallpaper", true).name, "Wallpaper");
        assert_eq!(theme_index("nord"), Some(4));
        assert_eq!(theme_index("nope"), None);
    }
}
