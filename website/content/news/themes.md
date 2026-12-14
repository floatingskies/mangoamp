---
title: "Colour themes, and palettes from your wallpaper"
date: "2026-12-14"
tags: [themes, wallpaper]
summary: "Seven presets, your own JSON themes, and a theme that paints itself with the colours of your desktop background."
---

Mangoamp can change its colours. Press `t` to cycle, or `T` to go back. The
choice is saved in `config.json`.

| Theme | Colours |
| --- | --- |
| `mango` | the original ripe-mango palette (default) |
| `wallpaper` | taken from your desktop background |
| `terminal` | the terminal's own 16 ANSI colours, so it follows Omarchy, pywal, wallust |
| `catppuccin` | Latte on light terminals, Mocha on dark ones |
| `gruvbox` | Gruvbox light / dark |
| `nord` | Nord |
| `tokyo-night` | Tokyo Night Day / Night |

Every theme has a light and a dark half, and Mangoamp picks the half that
matches the terminal background.

## Your own themes

Drop JSON files in `~/.config/mangoamp/themes/`. A theme extends another one and
overrides only the roles it names:

```json
{
  "name": "Night Orchard",
  "extends": "nord",
  "colors": {
    "accent": "#7AA2F7",
    "text": { "light": "#1A1B26", "dark": "#C0CAF5" }
  },
  "viz": ["#F7768E", "#FF9E64", "#E0AF68", "#9ECE6A"]
}
```

Colours can be `#RRGGBB`, `#RGB`, an ANSI number `0`–`255`, `""` for the
terminal default, or a `{light, dark}` pair. A file named after a preset
(`mango.json`) adjusts that preset. Unknown roles and bad colours are rejected
with a clear message, and the other themes still load.

## The wallpaper theme

`wallpaper` reads the dominant colours of your background with k-means in CIE
Lab and builds a full palette from them. Hues come from the picture; the
lightness of every role is fixed, so text stays readable whether the wallpaper
is a night sky or a white beach. It repaints when the picture changes.

Mangoamp looks for the picture in this order: `MANGOAMP_WALLPAPER`, Omarchy,
swww, hyprpaper, pywal or wallust, GNOME, Cinnamon, Budgie, KDE Plasma, XFCE,
feh, nitrogen, then macOS and Windows.
