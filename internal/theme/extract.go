package theme

import (
	"image"
	"math"
	"sort"

	"github.com/lucasb-eyer/go-colorful"
)

const (
	// targetSamples is how many pixels are read from a wallpaper. A few
	// thousand are plenty to find its dominant colours.
	targetSamples = 6000
	clusterCount  = 8
	kmeansRounds  = 12
	// greyChroma is the chroma under which a wallpaper counts as greyscale.
	greyChroma = 0.06
)

// Swatch is one dominant colour of an image and the share of it it covers.
type Swatch struct {
	Color  colorful.Color
	Weight float64 // 0..1
}

// Swatches finds the dominant colours of img with k-means in CIE Lab space.
// The result is sorted by weight, largest first. It is deterministic: the
// same image always yields the same swatches.
func Swatches(img image.Image) []Swatch {
	samples := samplePixels(img)
	if len(samples) == 0 {
		return nil
	}
	k := min(clusterCount, len(samples))
	centers := seedCenters(samples, k)
	assign := make([]int, len(samples))

	for range kmeansRounds {
		moved := false
		for i, s := range samples {
			best, bestD := 0, math.Inf(1)
			for c, ctr := range centers {
				if d := labDist(s, ctr); d < bestD {
					best, bestD = c, d
				}
			}
			if assign[i] != best {
				assign[i] = best
				moved = true
			}
		}
		sums := make([]lab, k)
		counts := make([]int, k)
		for i, s := range samples {
			c := assign[i]
			sums[c].l += s.l
			sums[c].a += s.a
			sums[c].b += s.b
			counts[c]++
		}
		for c := range centers {
			if counts[c] == 0 {
				continue
			}
			n := float64(counts[c])
			centers[c] = lab{sums[c].l / n, sums[c].a / n, sums[c].b / n}
		}
		if !moved {
			break
		}
	}

	counts := make([]int, k)
	for _, c := range assign {
		counts[c]++
	}
	out := make([]Swatch, 0, k)
	for c, ctr := range centers {
		if counts[c] == 0 {
			continue
		}
		out = append(out, Swatch{
			Color:  colorful.Lab(ctr.l, ctr.a, ctr.b).Clamped(),
			Weight: float64(counts[c]) / float64(len(samples)),
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Weight > out[j].Weight })
	return out
}

type lab struct{ l, a, b float64 }

func labDist(x, y lab) float64 {
	dl, da, db := x.l-y.l, x.a-y.a, x.b-y.b
	return dl*dl + da*da + db*db
}

// samplePixels reads an even grid of pixels, skipping transparent ones.
func samplePixels(img image.Image) []lab {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	step := max(int(math.Sqrt(float64(w)*float64(h)/targetSamples)), 1)
	out := make([]lab, 0, (w/step+1)*(h/step+1))
	for y := b.Min.Y + step/2; y < b.Max.Y; y += step {
		for x := b.Min.X + step/2; x < b.Max.X; x += step {
			r, g, bl, a := img.At(x, y).RGBA()
			if a < 0x8000 {
				continue
			}
			// Undo premultiplied alpha for half-transparent pixels.
			c := colorful.Color{
				R: float64(r) / float64(a),
				G: float64(g) / float64(a),
				B: float64(bl) / float64(a),
			}
			l, aa, bb := c.Lab()
			out = append(out, lab{l, aa, bb})
		}
	}
	return out
}

// seedCenters picks k well-spread starting points: the sample closest to the
// mean, then repeatedly the sample farthest from every chosen center.
func seedCenters(samples []lab, k int) []lab {
	var mean lab
	for _, s := range samples {
		mean.l += s.l
		mean.a += s.a
		mean.b += s.b
	}
	n := float64(len(samples))
	mean = lab{mean.l / n, mean.a / n, mean.b / n}

	first, bestD := 0, math.Inf(1)
	for i, s := range samples {
		if d := labDist(s, mean); d < bestD {
			first, bestD = i, d
		}
	}
	centers := []lab{samples[first]}
	nearest := make([]float64, len(samples))
	for i, s := range samples {
		nearest[i] = labDist(s, centers[0])
	}
	for len(centers) < k {
		far, farD := -1, 0.0
		for i, d := range nearest {
			if d > farD {
				far, farD = i, d
			}
		}
		if far < 0 { // every sample is identical
			break
		}
		c := samples[far]
		centers = append(centers, c)
		for i, s := range samples {
			nearest[i] = min(nearest[i], labDist(s, c))
		}
	}
	return centers
}

// hcl is a colour in polar Lab: hue in degrees, chroma, lightness 0..1.
type hcl struct{ h, c, l float64 }

func toHCL(c colorful.Color) hcl {
	h, cc, l := c.Hcl()
	return hcl{h, cc, l}
}

// hex renders an HCL colour, lowering the chroma until it fits in sRGB so
// the hue survives instead of being clipped into another one.
func (x hcl) hex() string {
	c := x.c
	for range 40 {
		col := colorful.Hcl(normHue(x.h), c, x.l)
		if col.IsValid() {
			return upperHex(col)
		}
		c *= 0.92
	}
	return upperHex(colorful.Hcl(normHue(x.h), 0, x.l).Clamped())
}

func upperHex(c colorful.Color) string {
	s := []byte(c.Hex())
	for i := range s {
		if s[i] >= 'a' && s[i] <= 'f' {
			s[i] -= 'a' - 'A'
		}
	}
	return string(s)
}

func normHue(h float64) float64 {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	return h
}

func hueDist(a, b float64) float64 {
	d := math.Abs(normHue(a) - normHue(b))
	return min(d, 360-d)
}

func clamp(v, lo, hi float64) float64 { return min(max(v, lo), hi) }

// pickSeeds chooses the accent and secondary hues from the swatches. Vivid,
// mid-light colours that cover a fair share of the picture win; very dark
// and very light clusters say little about the picture's hue.
func pickSeeds(sw []Swatch) (accent, second hcl, grey bool) {
	type cand struct {
		hcl
		score float64
	}
	cands := make([]cand, 0, len(sw))
	maxChroma := 0.0
	for _, s := range sw {
		x := toHCL(s.Color)
		maxChroma = max(maxChroma, x.c)
		light := 1 - math.Min(math.Abs(x.l-0.6)*1.4, 0.85)
		score := x.c * math.Sqrt(s.Weight+0.02) * light
		cands = append(cands, cand{x, score})
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].score > cands[j].score })

	if len(cands) == 0 {
		return hcl{h: 60, c: 0.5, l: 0.7}, hcl{h: 110, c: 0.4, l: 0.7}, false
	}
	if maxChroma < greyChroma {
		// A black-and-white picture gets a quiet, nearly neutral theme.
		a := cands[0].hcl
		return hcl{a.h, 0.08, a.l}, hcl{a.h, 0.04, a.l}, true
	}

	accent = cands[0].hcl
	for _, c := range cands[1:] {
		if c.c >= greyChroma && hueDist(c.h, accent.h) >= 35 && c.score >= cands[0].score*0.15 {
			return accent, c.hcl, false
		}
	}
	// A single-hue picture: a close neighbour keeps it harmonious.
	return accent, hcl{accent.h + 55, accent.c * 0.85, accent.l}, false
}

// FromImage builds a full palette from the dominant colours of img.
func FromImage(img image.Image) Palette {
	return FromSwatches(Swatches(img))
}

// FromSwatches turns dominant colours into a palette with readable contrast
// on both light and dark terminals. The hues come from the picture; the
// lightness of each role is fixed, so text never vanishes into the
// background whatever the wallpaper looks like.
func FromSwatches(sw []Swatch) Palette {
	acc, sec, grey := pickSeeds(sw)

	// Chroma bounds keep pale pastels visible and neon colours bearable.
	cLo, cHi := 0.30, 0.72
	if grey {
		cLo, cHi = 0, 0.10
	}
	ac := clamp(acc.c, cLo, cHi)
	sc := clamp(sec.c, cLo*0.85, cHi*0.9)
	ah, sh := acc.h, sec.h
	tint := min(ac*0.08, 0.05) // a whisper of the accent in neutral text

	dual := func(h, c, lightL, darkL float64) Pair {
		return Pair{
			Light: hcl{h, c, lightL}.hex(),
			Dark:  hcl{h, c, darkL}.hex(),
		}
	}

	pal := Palette{
		Accent:     dual(ah, ac, 0.48, 0.78),
		Deep:       dual(ah-12, min(ac+0.08, cHi), 0.40, 0.68),
		Second:     dual(sh, sc, 0.44, 0.76),
		Border:     dual(sh, sc*0.6, 0.52, 0.56),
		Muted:      dual(ah, tint*1.4, 0.46, 0.64),
		Faint:      dual(ah, tint, 0.64, 0.44),
		Text:       dual(ah, tint*0.8, 0.16, 0.93),
		Live:       dual(25, 0.75, 0.45, 0.66),
		SelectedBg: dual(ah, min(ac*0.25, 0.12), 0.90, 0.22),
		SelectedFg: dual(ah, min(ac*0.6, 0.40), 0.32, 0.88),
		TitleFg:    dual(ah, tint, 0.98, 0.12),
	}
	pal.TitleBg = pal.Accent

	// Spectrum: a hot top, the accent, then the secondary at the bottom.
	hot := hcl{ah - 25, min(ac+0.12, 0.8), 0}
	stops := []struct {
		h, c float64
	}{
		{hot.h, hot.c},
		{ah - 12, ac},
		{ah, ac},
		{mixHue(ah, sh, 0.5), (ac + sc) / 2},
		{sh, sc},
	}
	pal.Viz = make([]Pair, len(stops))
	for i, s := range stops {
		pal.Viz[i] = dual(s.h, s.c, 0.50-float64(i)*0.02, 0.74-float64(i)*0.04)
	}
	return pal
}

// mixHue blends two hues along the shorter arc.
func mixHue(a, b, t float64) float64 {
	d := normHue(b) - normHue(a)
	if d > 180 {
		d -= 360
	}
	if d < -180 {
		d += 360
	}
	return normHue(a + d*t)
}
