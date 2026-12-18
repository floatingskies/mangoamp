package theme

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeTerminalDetector(home string, env map[string]string, cmds map[string]string) TerminalDetector {
	return TerminalDetector{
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

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParseColor(t *testing.T) {
	cases := map[string]string{
		"#abc":             "#AABBCC",
		"#ffb347":          "#FFB347",
		"#11223344":        "#112233",
		"rgb(46,52,54)":    "#2E3436",
		"rgba(255,0,0,.5)": "#FF0000",
		"46,52,54":         "#2E3436",
		"white":            "#FFFFFF",
	}
	for in, want := range cases {
		got, ok := parseColor(in)
		if !ok || got != want {
			t.Errorf("parseColor(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "not-a-colour", "rgb(1,2)"} {
		if _, ok := parseColor(bad); ok {
			t.Errorf("parseColor(%q) accepted a bad colour", bad)
		}
	}
}

func TestKonsoleSource(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".config", "konsolerc"),
		"[Desktop Entry]\nDefaultProfile=My.profile\n")
	writeFile(t, filepath.Join(home, ".local", "share", "konsole", "My.profile"),
		"[Appearance]\nColorScheme=Nord\n")
	writeFile(t, filepath.Join(home, ".local", "share", "konsole", "Nord.colorscheme"), `
[General]
Description=Nord

[Background]
Color=46,52,64

[Foreground]
Color=216,222,233

[Color0]
Color=59,66,82
[Color1]
Color=191,97,106
[Color2]
Color=163,190,140
[Color3]
Color=235,203,139
[Color4]
Color=129,161,193
[Color5]
Color=180,142,173
[Color6]
Color=136,192,208
[Color7]
Color=229,233,240
[Color0Intense]
Color=76,86,106
[Color1Intense]
Color=191,97,106
[Color2Intense]
Color=163,190,140
[Color3Intense]
Color=235,203,139
[Color4Intense]
Color=129,161,193
[Color5Intense]
Color=180,142,173
[Color6Intense]
Color=143,188,187
[Color7Intense]
Color=236,239,244
`)
	d := fakeTerminalDetector(home, map[string]string{"KONSOLE_VERSION": "240800"}, nil)
	scheme, err := LoadTerminalScheme(context.Background(), d, "konsole")
	if err != nil {
		t.Fatal(err)
	}
	if scheme.Source != "konsole" || scheme.Name != "Nord" {
		t.Errorf("scheme = %+v", scheme)
	}
	if !IsHex(scheme.Palette.Accent.Dark) || !IsHex(scheme.Palette.Text.Dark) {
		t.Errorf("palette not built: %+v", scheme.Palette)
	}
	if len(scheme.Palette.Viz) < 2 {
		t.Errorf("viz has %d colours", len(scheme.Palette.Viz))
	}
}

func TestGNOMETerminalSource(t *testing.T) {
	uuid := "b1dcc9dd-5262-4d8d-a863-c897e6d979b9"
	profile := "org.gnome.Terminal.Legacy.Profile:/org/gnome/terminal/legacy/profiles:/:" + uuid + "/"
	cmds := map[string]string{
		"gsettings get org.gnome.Terminal.ProfilesList default": "'" + uuid + "'\n",
		"gsettings get " + profile + " palette":                 "'['rgb(46,52,54)', 'rgb(204,0,0)', 'rgb(78,154,6)', 'rgb(196,160,0)', 'rgb(52,101,164)', 'rgb(117,80,123)', 'rgb(6,152,154)', 'rgb(211,215,207)', 'rgb(85,87,83)', 'rgb(239,41,41)', 'rgb(138,226,52)', 'rgb(252,233,79)', 'rgb(114,159,207)', 'rgb(173,127,168)', 'rgb(52,226,226)', 'rgb(238,238,236)']'",
		"gsettings get " + profile + " foreground-color":        "'#D3D7CF'",
		"gsettings get " + profile + " background-color":        "'#2E3436'",
		"gsettings get " + profile + " visible-name":            "'Default'",
		"gsettings get " + profile + " use-theme-colors":        "false",
	}
	d := fakeTerminalDetector(t.TempDir(), map[string]string{"GNOME_TERMINAL_SCREEN": "/org/gnome/Terminal/screen/1"}, cmds)
	scheme, err := LoadTerminalScheme(context.Background(), d, "gnome-terminal")
	if err != nil {
		t.Fatal(err)
	}
	if scheme.Source != "gnome-terminal" || scheme.Name != "Default" {
		t.Errorf("scheme = %+v", scheme)
	}
	if scheme.Palette.Accent.Dark == "" || scheme.Palette.Text.Dark == "" {
		t.Errorf("palette not built: %+v", scheme.Palette)
	}
}

func TestPtyxisSource(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".local", "share", "org.gnome.Ptyxis", "palettes", "tokyo-night.palette"), `
[Palette]
Name=Tokyo Night

[Dark]
Foreground=#c0caf5
Background=#1a1b26
Color0=#15161e
Color1=#f7768e
Color2=#9ece6a
Color3=#e0af68
Color4=#7aa2f7
Color5=#bb9af7
Color6=#7dcfff
Color7=#a9b1d6
Color8=#414868
Color9=#f7768e
Color10=#9ece6a
Color11=#e0af68
Color12=#7aa2f7
Color13=#bb9af7
Color14=#7dcfff
Color15=#c0caf5

[Light]
Foreground=#3760bf
Background=#e1e2e7
Color0=#b4b5b9
Color1=#f52a65
Color2=#587539
Color3=#8c6c3e
Color4=#2e7de9
Color5=#9854f1
Color6=#007197
Color7=#6172b0
Color8=#a8aecb
Color9=#f52a65
Color10=#587539
Color11=#8c6c3e
Color12=#2e7de9
Color13=#9854f1
Color14=#007197
Color15=#3760bf
`)
	cmds := map[string]string{
		"gsettings get org.gnome.Ptyxis default-profile-uuid":                               "'abc123'",
		"gsettings get org.gnome.Ptyxis.Profile:/org/gnome/Ptyxis/Profiles/abc123/ palette": "'tokyo-night'",
	}
	d := fakeTerminalDetector(home, map[string]string{"TERM_PROGRAM": "ptyxis"}, cmds)
	scheme, err := LoadTerminalScheme(context.Background(), d, "ptyxis")
	if err != nil {
		t.Fatal(err)
	}
	if scheme.Source != "ptyxis" || scheme.Name != "Tokyo Night" {
		t.Errorf("scheme = %+v", scheme)
	}
	if scheme.Palette.Accent.Light == scheme.Palette.Accent.Dark {
		t.Errorf("light and dark halves should differ: %+v", scheme.Palette.Accent)
	}
}

func TestVelocittySource(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".local", "share", "velocitty", "palettes", "Mint.palette"), `
[Palette]
Name=Mint

[Light]
Foreground=#2e3436
Background=#f8f8f9
Titlebar=#ebebed
Color1=#020202
Color2=#cd3232
Color3=#00bc00
Color4=#a5a900
Color5=#0752a8
Color6=#bc05bc
Color7=#0598bc
Color8=#343434
Color9=#5e5e5e
Color10=#cd3333
Color11=#23a321
Color12=#adbb5b
Color13=#0752a8
Color14=#c451ce
Color15=#52a8c7
Color16=#a6a3a6

[Dark]
Foreground=#f6f5f4
Background=#29292e
Titlebar=#222226
Color1=#2e3436
Color2=#cc0000
Color3=#4e9a06
Color4=#c4a000
Color5=#3465a4
Color6=#75507b
Color7=#06989a
Color8=#d3d7cf
Color9=#555753
Color10=#ef2929
Color11=#8ae234
Color12=#fce94f
Color13=#729fcf
Color14=#ad7fa8
Color15=#34e2e2
Color16=#eeeeec
`)
	cmds := map[string]string{
		"gsettings get org.x.velocitty palette": "'Mint'",
	}
	d := fakeTerminalDetector(home, map[string]string{"XDG_CURRENT_DESKTOP": "X-Cinnamon"}, cmds)
	scheme, err := LoadTerminalScheme(context.Background(), d, "velocitty")
	if err != nil {
		t.Fatal(err)
	}
	if scheme.Source != "velocitty" || scheme.Name != "Mint" {
		t.Errorf("scheme = %+v", scheme)
	}
	if scheme.Palette.Accent.Light == "" || scheme.Palette.Accent.Dark == "" {
		t.Errorf("palette not built: %+v", scheme.Palette)
	}
}

func TestVelocittyAliasAndFallback(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".local", "share", "velocitty", "palettes", "espresso.palette"), `
[Palette]
Name=Espresso

[Dark]
Foreground=#f6f5f4
Background=#29292e
Color1=#2e3436
Color2=#cc0000
Color3=#4e9a06
`)
	t.Run("alias", func(t *testing.T) {
		cmds := map[string]string{"gsettings get org.x.velocitty palette": "'Expresso'"}
		d := fakeTerminalDetector(home, nil, cmds)
		scheme, err := LoadTerminalScheme(context.Background(), d, "velocitty")
		if err != nil {
			t.Fatal(err)
		}
		if scheme.Name != "Espresso" {
			t.Errorf("palette = %q, want Espresso", scheme.Name)
		}
	})
	t.Run("fallback", func(t *testing.T) {
		cmds := map[string]string{"gsettings get org.x.velocitty palette": "'Missing'"}
		d := fakeTerminalDetector(home, nil, cmds)
		scheme, err := LoadTerminalScheme(context.Background(), d, "velocitty")
		if err != nil {
			t.Fatal(err)
		}
		if scheme.Name != "Espresso" {
			t.Errorf("palette = %q, want the available Espresso", scheme.Name)
		}
	})
}

func TestMissingTerminalThemesHidden(t *testing.T) {
	d := fakeTerminalDetector(t.TempDir(), nil, nil)
	d.LookPath = func(name string) (string, error) {
		if name == "konsole" || name == "gsettings" {
			return "/usr/bin/" + name, nil
		}
		return "", errors.New("not found")
	}
	c := BuiltinsFor(d)
	if c.Index(KonsoleSlug) < 0 {
		t.Error("Konsole should show when konsole is installed")
	}
	for _, slug := range []string{GNOMETerminalSlug, PtyxisSlug, VelocittySlug} {
		if c.Index(slug) >= 0 {
			t.Errorf("%s should be hidden when its terminal is not installed", slug)
		}
	}
	for _, slug := range []string{DefaultSlug, TerminalSlug, GTKSlug} {
		if c.Index(slug) < 0 {
			t.Errorf("%s should always be available", slug)
		}
	}
	for _, s := range d.sourceOrder() {
		if s == "velocitty" || s == "ptyxis" || s == "gnome-terminal" {
			t.Errorf("auto order tried uninstalled source %q", s)
		}
	}
}

func TestGTKSource(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".themes", "TestTheme", "gtk-3.0", "gtk.css"), `
@define-color theme_bg_color #f6f5f4;
@define-color theme_fg_color #2e3436;
@define-color theme_selected_bg_color #1e55a3;
@define-color theme_selected_fg_color #ffffff;
@define-color insensitive_fg_color #8a8a8a;
@define-color borders #c0c0c0;
@define-color error_color #c01c28;
@define-color success_color #26a269;
@define-color warning_color #e5a50a;
@define-color headerbar_bg_color @theme_bg_color;
@define-color headerbar_fg_color @theme_fg_color;
`)
	cmds := map[string]string{
		"gsettings get org.gnome.desktop.interface gtk-theme":    "'TestTheme'",
		"gsettings get org.gnome.desktop.interface color-scheme": "'default'",
	}
	d := fakeTerminalDetector(home, nil, cmds)
	scheme, err := LoadTerminalScheme(context.Background(), d, "gtk")
	if err != nil {
		t.Fatal(err)
	}
	if scheme.Source != "gtk" || scheme.Name != "TestTheme" {
		t.Errorf("scheme = %+v", scheme)
	}
	if !IsHex(scheme.Palette.Accent.Dark) || !IsHex(scheme.Palette.Text.Dark) {
		t.Errorf("palette not built: %+v", scheme.Palette)
	}
}

func TestTerminalAutoFallsBack(t *testing.T) {
	d := fakeTerminalDetector(t.TempDir(), nil, nil)
	if _, err := LoadTerminalScheme(context.Background(), d, "auto"); !errors.Is(err, ErrNoTerminalPalette) {
		t.Errorf("err = %v, want ErrNoTerminalPalette", err)
	}
}

func TestTerminalThemeResolve(t *testing.T) {
	c := Builtins()
	if !c.IsTerminal(KonsoleSlug) || !c.IsTerminal(TerminalSlug) || c.IsTerminal(DefaultSlug) {
		t.Error("terminal themes should be dynamic terminal themes")
	}
	if c.TerminalSource(KonsoleSlug) != "konsole" || c.TerminalSource(TerminalSlug) != "auto" {
		t.Errorf("sources = %q / %q", c.TerminalSource(KonsoleSlug), c.TerminalSource(TerminalSlug))
	}
	custom := Mango().Clone()
	custom.Accent = Same("#123456")
	pal, err := c.ResolveSources(KonsoleSlug, Sources{Terminal: &custom})
	if err != nil {
		t.Fatal(err)
	}
	if pal.Accent != Same("#123456") {
		t.Errorf("terminal palette not applied: %+v", pal.Accent)
	}
	fallback, err := c.ResolveSources(KonsoleSlug, Sources{})
	if err != nil {
		t.Fatal(err)
	}
	if fallback.Accent != terminalPalette().Accent {
		t.Errorf("fallback accent = %+v, want ANSI", fallback.Accent)
	}
}
