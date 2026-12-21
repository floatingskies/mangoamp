package main

import (
	"math"

	"github.com/DemiCloud/DemiGlass/ui"
)

// drawVisualizer draws the animated spectrum: symmetric around the middle,
// green at the bottom to mango at the top, easing between frames.
func (g *gui) drawVisualizer(c *ui.Canvas, r ui.Rect) {
	th := c.Theme()
	w, h := r.W, r.H
	if w <= 0 || h <= 0 {
		return
	}
	playing := g.playingIdx >= 0
	paused := g.playingIdx >= 0 && g.paused
	stationIdx := g.featured()
	if stationIdx < 0 {
		stationIdx = 0
	}
	seed := (float64(stationIdx) + 1) * 0.83
	frame := g.frame
	if paused {
		frame = g.pauseFrame
	}

	padX := float64(c.Px(6))
	padY := float64(c.Px(8))
	barW := float64(c.Px(5))
	gap := float64(c.Px(2.5))
	fw, fh := float64(w), float64(h)
	n := int(math.Floor((fw - 2*padX + gap) / (barW + gap)))
	n = max(8, min(n, 140))

	targets := make([]float64, n)
	if !playing {
		for i := range targets {
			targets[i] = 0.03 + 0.04*(1+math.Sin(float64(i)*0.7+seed))/2
		}
	} else {
		t := float64(frame) * 0.08
		half := (float64(n) - 1) / 2
		fade := 1.0
		if paused {
			fade = 0.2
		}
		for i := range targets {
			d := 0.0
			if half > 0 {
				d = math.Abs(float64(i)-half) / half
			}
			env := math.Pow(math.Cos(d*math.Pi/2), 0.9)
			v := 0.44 +
				0.24*math.Sin(t*1.9+float64(i)*0.42+seed) +
				0.16*math.Sin(t*3.4-float64(i)*0.23+seed*2.2) +
				0.09*math.Sin(t*5.7+float64(i)*0.11)
			beat := math.Exp(-math.Mod(t, 1.6)*3.4) * 0.14
			v = (v + beat) * (0.35 + 0.65*env) * fade
			targets[i] = math.Max(0, math.Min(v, 1))
		}
	}
	if len(g.levels) != n {
		g.levels = make([]float64, n)
	}
	for i := 0; i < n; i++ {
		cur, dst := g.levels[i], targets[i]
		rate := 0.38
		if dst < cur {
			rate = 0.14
		}
		next := cur + (dst-cur)*rate
		if next < 0.01 {
			next = 0
		}
		g.levels[i] = math.Max(0, math.Min(next, 1))
	}

	viz := g.vizLight
	if g.dark {
		viz = g.vizDark
	}
	if len(viz) < 2 {
		pal := g.currentPal()
		viz = []ui.RGBA{rgba(pal.second), rgba(pal.accent)}
	}
	bg := th.Background
	totalW := float64(n)*barW + float64(n-1)*gap
	startX := float64(r.X) + math.Max((fw-totalW)/2, padX)
	baseY := float64(r.Y) + fh - padY
	maxH := math.Max(fh-2*padY, 4)

	// Faint baseline.
	c.Fill(ui.Rect{X: r.X + int32(padX), Y: int32(baseY), W: max(w-2*int32(padX), 0), H: 1}, withAlpha(th.Line, 90))

	for i := 0; i < n; i++ {
		lvl := g.levels[i]
		bh := math.Max(lvl*maxH, 2.5)
		x := startX + float64(i)*(barW+gap)
		y := baseY - bh

		pos := (1 - math.Max(0, math.Min(lvl, 1))) * float64(len(viz)-1)
		idx := int(math.Floor(pos))
		frac := pos - float64(idx)
		c0 := viz[min(idx, len(viz)-1)]
		c1 := viz[min(idx+1, len(viz)-1)]
		col := ui.RGBA{
			R: uint8(math.Round(float64(c0.R) + (float64(c1.R)-float64(c0.R))*frac)),
			G: uint8(math.Round(float64(c0.G) + (float64(c1.G)-float64(c0.G))*frac)),
			B: uint8(math.Round(float64(c0.B) + (float64(c1.B)-float64(c0.B))*frac)),
			A: 255,
		}
		if !playing {
			col = mixRGBA(col, bg, 0.55)
		}
		rad := int32(math.Max(1, barW/2))
		c.Round(ui.Rect{X: int32(math.Round(x)), Y: int32(math.Round(y)), W: int32(math.Round(barW)), H: int32(math.Round(bh))}, rad, col)
	}
}
