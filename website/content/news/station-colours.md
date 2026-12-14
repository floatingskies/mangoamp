---
title: "Every station wears its own colour"
date: "2026-12-14"
tags: [themes, interface]
summary: "The playing station now uses its accent colour in the list, on ON AIR, and in the TRACK panel. Light terminals get a deeper shade."
---

Every channel already carried an accent colour, but only one dot used it. Now
the colour follows the station through the interface:

- the name in the station list,
- the dot and the name on *ON AIR*,
- the `STATION` value in the *TRACK* panel.

Mangoamp keeps the hue and lowers its lightness on a light terminal, so a pale
metal grey or a soft moss green still reads on a paper background. Station
colours work with every theme.

Two more small things:

- `mangoamp --themes` prints a colour swatch next to each theme, so you can see
  a palette before you pick it.
- `mangoamp --doctor` reports the `accent` and `secondary` colours of the active
  theme.
