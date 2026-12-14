package theme

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lucasb-eyer/go-colorful"
)

func TestNormalizeColor(t *testing.T) {
	cases := map[string]string{
		"#abc":    "#AABBCC",
		"#ffb347": "#FFB347",
		" 12 ":    "12",
		"":        "",
	}
	for in, want := range cases {
		got, err := NormalizeColor(in)
		if err != nil || got != want {
			t.Errorf("NormalizeColor(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"#12", "#GGGGGG", "256", "red", "-1"} {
		if _, err := NormalizeColor(bad); err == nil {
			t.Errorf("NormalizeColor(%q) accepted a bad colour", bad)
		}
	}
}

func TestPairJSON(t *testing.T) {
	var p struct {
		A Pair `json:"a"`
		B Pair `json:"b"`
		C Pair `json:"c"`
	}
	err := json.Unmarshal([]byte(`{"a":"#fff","b":{"light":"#000000","dark":"7"},"c":{"dark":"#123456"}}`), &p)
	if err != nil {
		t.Fatal(err)
	}
	if p.A != Same("#FFFFFF") {
		t.Errorf("string pair = %+v", p.A)
	}
	if p.B != (Pair{Light: "#000000", Dark: "7"}) {
		t.Errorf("object pair = %+v", p.B)
	}
	if p.C != Same("#123456") {
		t.Errorf("half pair = %+v", p.C)
	}
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"Tokyo Night":   "tokyo-night",
		"  NORD ":       "nord",
		"my_theme.json": "my-theme-json",
	} {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBuiltinsResolve(t *testing.T) {
	c := Builtins()
	for _, th := range c {
		p, err := c.Resolve(th.Slug, nil)
		if err != nil {
			t.Errorf("%s: %v", th.Slug, err)
		}
		if len(p.Viz) < 2 {
			t.Errorf("%s: viz has %d colours", th.Slug, len(p.Viz))
		}
	}
	if !c.IsDynamic(WallpaperSlug) || c.IsDynamic(DefaultSlug) {
		t.Error("only the wallpaper theme should be dynamic")
	}
	if p, _ := c.Resolve(WallpaperSlug, nil); p.Accent != Mango().Accent {
		t.Error("wallpaper without a picture should fall back to Mango")
	}
	if _, err := c.Resolve("nope", nil); err == nil {
		t.Error("unknown theme resolved")
	}
}

func writeTheme(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadDirAndOverrides(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "Night Orchard.json", `{
		"name": "Night Orchard",
		"extends": "nord",
		"colors": {"accent": "#7AA2F7", "text": {"light": "#111111", "dark": "#EEEEEE"}},
		"viz": ["#FF0000", "#00FF00", "#0000FF"]
	}`)
	writeTheme(t, dir, "mango.json", `{"colors": {"live": "#00FF00"}}`)
	writeTheme(t, dir, "pinned.json", `{"wallpaper": "/tmp/x.png", "colors": {"text": "#FFFFFF"}}`)
	writeTheme(t, dir, "broken.json", `{"colors": {"acent": "#FFFFFF"}}`)
	writeTheme(t, dir, "notes.txt", `ignored`)

	custom, errs := LoadDir(dir)
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "acent") {
		t.Fatalf("errors = %v, want one about the typo", errs)
	}
	if len(custom) != 3 {
		t.Fatalf("loaded %d themes, want 3", len(custom))
	}
	c := Merge(Builtins(), custom)
	if len(c) != len(Builtins())+2 {
		t.Fatalf("catalog has %d themes", len(c))
	}

	p, err := c.Resolve("night-orchard", nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Accent != Same("#7AA2F7") || p.Text.Dark != "#EEEEEE" {
		t.Errorf("overrides not applied: %+v %+v", p.Accent, p.Text)
	}
	if p.Second != nord().Second {
		t.Error("untouched roles should come from the base theme")
	}
	if len(p.Viz) != 3 {
		t.Errorf("viz = %d colours, want 3", len(p.Viz))
	}

	m, err := c.Resolve("mango", nil)
	if err != nil {
		t.Fatal(err)
	}
	if m.Live != Same("#00FF00") || m.Accent != Mango().Accent {
		t.Error("mango.json should adjust the built-in Mango theme")
	}
	if th, _ := c.Find("mango"); th.Name != "Mango" {
		t.Errorf("override kept name %q, want Mango", th.Name)
	}

	if !c.IsDynamic("pinned") || c.WallpaperFor("pinned") != "/tmp/x.png" {
		t.Error("a theme naming a wallpaper should extend the wallpaper theme")
	}
	wall := Mango()
	wall.Accent = Same("#123456")
	pp, _ := c.Resolve("pinned", &wall)
	if pp.Accent != Same("#123456") || pp.Text != Same("#FFFFFF") {
		t.Error("wallpaper palette plus overrides not combined")
	}
}

func TestExtendsLoop(t *testing.T) {
	c := Merge(Builtins(), []Theme{
		{Slug: "a", Extends: "b"},
		{Slug: "b", Extends: "a"},
	})
	if _, err := c.Resolve("a", nil); err == nil {
		t.Error("an extends loop must fail")
	}
}

// split makes an image with two colours in the given proportion.
func split(w, h int, a, b color.Color, share float64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	cut := int(float64(w) * share)
	for y := range h {
		for x := range w {
			if x < cut {
				img.Set(x, y, a)
			} else {
				img.Set(x, y, b)
			}
		}
	}
	return img
}

func hue(hex string) float64 {
	c, _ := colorful.Hex(hex)
	h, _, _ := c.Hcl()
	return h
}

func TestFromImageFollowsWallpaperHues(t *testing.T) {
	teal := color.RGBA{0x10, 0x90, 0xA0, 0xFF}
	magenta := color.RGBA{0xC0, 0x30, 0x90, 0xFF}
	pal := FromImage(split(400, 200, teal, magenta, 0.7))

	tealHue := hue("#1090A0")
	magentaHue := hue("#C03090")
	accent := hue(pal.Accent.Dark)
	second := hue(pal.Second.Dark)
	near := func(a, b float64) bool { return hueDist(a, b) < 20 }
	if !(near(accent, tealHue) && near(second, magentaHue)) &&
		!(near(accent, magentaHue) && near(second, tealHue)) {
		t.Errorf("accent hue %.0f / secondary %.0f do not match the picture (%.0f, %.0f)",
			accent, second, tealHue, magentaHue)
	}
}

func TestFromImageKeepsContrast(t *testing.T) {
	// A very dark and a very pale picture must both give readable colours.
	for name, img := range map[string]image.Image{
		"dark":  split(64, 64, color.RGBA{5, 5, 20, 255}, color.RGBA{20, 10, 40, 255}, 0.5),
		"pale":  split(64, 64, color.RGBA{250, 245, 240, 255}, color.RGBA{235, 240, 250, 255}, 0.5),
		"grey":  split(64, 64, color.RGBA{128, 128, 128, 255}, color.RGBA{30, 30, 30, 255}, 0.5),
		"vivid": split(64, 64, color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}, 0.5),
	} {
		pal := FromImage(img)
		for _, role := range []Pair{pal.Accent, pal.Text, pal.Second} {
			dark, _ := colorful.Hex(role.Dark)
			light, _ := colorful.Hex(role.Light)
			_, _, ld := dark.Hcl()
			_, _, ll := light.Hcl()
			if ld < 0.6 || ll > 0.55 {
				t.Errorf("%s: %+v not readable (L dark %.2f, light %.2f)", name, role, ld, ll)
			}
		}
		for _, r := range Roles {
			pair := *r.get(&pal)
			if !IsHex(pair.Light) || !IsHex(pair.Dark) {
				t.Errorf("%s: role %s = %+v", name, r.Name, pair)
			}
		}
	}
}

func TestSwatchesDeterministic(t *testing.T) {
	img := split(300, 100, color.RGBA{200, 120, 20, 255}, color.RGBA{20, 80, 30, 255}, 0.4)
	a, b := Swatches(img), Swatches(img)
	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("swatches: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatal("swatches differ between runs")
		}
	}
	if a[0].Weight < 0.55 {
		t.Errorf("largest swatch weight %.2f, want about 0.6", a[0].Weight)
	}
}

func fakeDetector(home string, env map[string]string, cmds map[string]string) Detector {
	return Detector{
		Home:   home,
		GOOS:   "linux",
		Getenv: func(k string) string { return env[k] },
		Run: func(_ context.Context, name string, args ...string) (string, error) {
			out, ok := cmds[name+" "+strings.Join(args, " ")]
			if !ok {
				return "", errors.New("not found")
			}
			return out, nil
		},
	}
}

func writePNG(t *testing.T, path string, c color.Color) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, split(32, 32, c, c, 1)); err != nil {
		t.Fatal(err)
	}
}

func TestDetectSources(t *testing.T) {
	home := t.TempDir()
	img := filepath.Join(home, "Pictures", "orchard.png")
	writePNG(t, img, color.RGBA{255, 160, 60, 255})

	t.Run("none", func(t *testing.T) {
		_, _, err := fakeDetector(t.TempDir(), nil, nil).Detect(context.Background())
		if !errors.Is(err, ErrNoWallpaper) {
			t.Errorf("err = %v, want ErrNoWallpaper", err)
		}
	})
	t.Run("env", func(t *testing.T) {
		d := fakeDetector(home, map[string]string{WallpaperEnv: "~/Pictures/orchard.png"}, nil)
		if p, src, _ := d.Detect(context.Background()); p != img || src != "env" {
			t.Errorf("got %q from %q", p, src)
		}
	})
	t.Run("omarchy symlink", func(t *testing.T) {
		h := t.TempDir()
		link := filepath.Join(h, ".config", "omarchy", "current", "background")
		os.MkdirAll(filepath.Dir(link), 0o755)
		if err := os.Symlink(img, link); err != nil {
			t.Skip("symlinks unavailable")
		}
		if p, src, _ := fakeDetector(h, nil, nil).Detect(context.Background()); p != img || src != "omarchy" {
			t.Errorf("got %q from %q", p, src)
		}
	})
	t.Run("gnome uri", func(t *testing.T) {
		d := fakeDetector(t.TempDir(), map[string]string{"XDG_CURRENT_DESKTOP": "ubuntu:GNOME"}, map[string]string{
			"gsettings get org.gnome.desktop.interface color-scheme":      "'prefer-dark'\n",
			"gsettings get org.gnome.desktop.background picture-uri-dark": "'file://" + img + "'\n",
		})
		if p, src, _ := d.Detect(context.Background()); p != img || src != "gnome" {
			t.Errorf("got %q from %q", p, src)
		}
	})
	t.Run("swww", func(t *testing.T) {
		d := fakeDetector(t.TempDir(), map[string]string{"WAYLAND_DISPLAY": "wayland-1"}, map[string]string{
			"swww query": "eDP-1: 1920x1080, scale: 1, currently displaying: image: " + img + "\n",
		})
		if p, src, _ := d.Detect(context.Background()); p != img || src != "swww" {
			t.Errorf("got %q from %q", p, src)
		}
	})
	t.Run("feh", func(t *testing.T) {
		h := t.TempDir()
		os.WriteFile(filepath.Join(h, ".fehbg"), []byte("#!/bin/sh\nfeh --no-fehbg --bg-fill '"+img+"'\n"), 0o644)
		if p, src, _ := fakeDetector(h, nil, nil).Detect(context.Background()); p != img || src != "feh" {
			t.Errorf("got %q from %q", p, src)
		}
	})
	t.Run("kde package dir", func(t *testing.T) {
		h := t.TempDir()
		pkg := filepath.Join(h, "wallpapers", "Next")
		big := filepath.Join(pkg, "contents", "images", "3840x2160.png")
		writePNG(t, filepath.Join(pkg, "contents", "images", "640x480.png"), color.Black)
		writePNG(t, big, color.RGBA{1, 2, 3, 255})
		// Make the 4K file clearly the largest.
		f, _ := os.OpenFile(big, os.O_APPEND|os.O_WRONLY, 0o644)
		f.Write(make([]byte, 4096))
		f.Close()
		cfg := "[Containments][1][Wallpaper][org.kde.image][General]\nImage=file://" + pkg + "/\n"
		os.MkdirAll(filepath.Join(h, ".config"), 0o755)
		os.WriteFile(filepath.Join(h, ".config", "plasma-org.kde.plasma.desktop-appletsrc"), []byte(cfg), 0o644)
		d := fakeDetector(h, map[string]string{"XDG_CURRENT_DESKTOP": "KDE"}, nil)
		if p, src, _ := d.Detect(context.Background()); p != big || src != "kde" {
			t.Errorf("got %q from %q", p, src)
		}
	})
}

func TestLoadWallpaperCaches(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir()) // macOS cache dir lives under HOME
	img := filepath.Join(t.TempDir(), "w.png")
	writePNG(t, img, color.RGBA{40, 120, 200, 255})
	d := fakeDetector(t.TempDir(), map[string]string{WallpaperEnv: img}, nil)

	first, err := LoadWallpaper(context.Background(), d, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if first.Cached || first.Source != "env" {
		t.Errorf("first load: cached=%v source=%q", first.Cached, first.Source)
	}
	second, err := LoadWallpaper(context.Background(), d, "", "")
	if err != nil || !second.Cached || second.Palette.Accent != first.Palette.Accent {
		t.Errorf("second load should come from the cache: %+v %v", second.Cached, err)
	}
	if _, err := LoadWallpaper(context.Background(), d, "", first.Key); !errors.Is(err, ErrUnchanged) {
		t.Errorf("known key: err = %v, want ErrUnchanged", err)
	}
	last, ok := LastWallpaper("")
	if !ok || last.Path != img {
		t.Errorf("LastWallpaper = %q, %v", last.Path, ok)
	}
	if _, ok := LastWallpaper("/elsewhere.png"); ok {
		t.Error("a pinned image must not reuse another picture's palette")
	}
	if _, err := LoadWallpaper(context.Background(), d, "/does/not/exist.png", ""); err == nil {
		t.Error("a missing pinned image must fail")
	}
}
