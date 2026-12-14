package theme

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif" // register decoders for image.Decode
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// WallpaperEnv names the variable that points Mangoamp at an image, for
// desktops it cannot detect.
const WallpaperEnv = "MANGOAMP_WALLPAPER"

var (
	// ErrNoWallpaper means no desktop wallpaper could be found.
	ErrNoWallpaper = errors.New("no wallpaper found; set " + WallpaperEnv + " or pin one in a theme file")
	// ErrUnchanged means the wallpaper is the one already in use.
	ErrUnchanged = errors.New("wallpaper unchanged")
)

// commandTimeout bounds each desktop query, so a hung tool cannot stall.
const commandTimeout = 2 * time.Second

// maxDecodePixels is the size above which an external tool, when present,
// shrinks the picture before Go decodes it.
const maxDecodePixels = 40_000_000

// Detector finds the current desktop wallpaper. Its fields are the outside
// world, so tests can swap them.
type Detector struct {
	Home   string
	GOOS   string
	Getenv func(string) string
	// Run executes a command and returns its standard output.
	Run func(ctx context.Context, name string, args ...string) (string, error)
}

// SystemDetector looks at the real machine.
func SystemDetector() Detector {
	home, _ := os.UserHomeDir()
	return Detector{
		Home:   home,
		GOOS:   runtime.GOOS,
		Getenv: os.Getenv,
		Run:    runCommand,
	}
}

func runCommand(ctx context.Context, name string, args ...string) (string, error) {
	if _, err := exec.LookPath(name); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	return string(out), err
}

// Detect returns the wallpaper path and a short name of where it came from.
// Sources are tried from the most explicit to the most general.
func (d Detector) Detect(ctx context.Context) (path, source string, err error) {
	type probe struct {
		name string
		find func(context.Context) []string
	}
	probes := []probe{
		{"env", func(context.Context) []string { return []string{d.Getenv(WallpaperEnv)} }},
	}
	switch d.GOOS {
	case "darwin":
		probes = append(probes, probe{"macos", d.macOS})
	case "windows":
		probes = append(probes, probe{"windows", d.windows})
	default:
		unix := []probe{
			{"omarchy", d.omarchy},
			{"swww", d.swww},
			{"hyprpaper", d.hyprpaper},
			{"pywal", d.pywal},
			{"gnome", d.gnome},
			{"kde", d.kde},
			{"xfce", d.xfce},
			{"feh", d.feh},
			{"nitrogen", d.nitrogen},
		}
		// The running desktop knows best: a stale ~/.fehbg or pywal cache
		// must not win over the wallpaper GNOME or Plasma is showing.
		if first := desktopProbe(d.Getenv("XDG_CURRENT_DESKTOP")); first != "" {
			sort.SliceStable(unix, func(i, j int) bool {
				return unix[i].name == first && unix[j].name != first
			})
		}
		probes = append(probes, unix...)
	}
	for _, p := range probes {
		if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
		for _, cand := range p.find(ctx) {
			if img := resolveImage(d.expand(cand)); img != "" {
				return img, p.name, nil
			}
		}
	}
	return "", "", ErrNoWallpaper
}

// desktopProbe maps XDG_CURRENT_DESKTOP to the probe that reads it.
func desktopProbe(desktop string) string {
	desktop = strings.ToLower(desktop)
	switch {
	case strings.Contains(desktop, "kde"):
		return "kde"
	case strings.Contains(desktop, "xfce"):
		return "xfce"
	case strings.Contains(desktop, "gnome"), strings.Contains(desktop, "unity"),
		strings.Contains(desktop, "budgie"), strings.Contains(desktop, "cinnamon"):
		return "gnome"
	}
	return ""
}

func (d Detector) expand(p string) string {
	p = strings.TrimSpace(p)
	if strings.HasPrefix(p, "file://") {
		if u, err := url.Parse(p); err == nil {
			p = u.Path
		}
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		p = filepath.Join(d.Home, strings.TrimPrefix(p, "~"))
	}
	return p
}

func (d Detector) file(rel ...string) string {
	return filepath.Join(append([]string{d.Home}, rel...)...)
}

// omarchy keeps the current background as a symlink in its theme folder.
func (d Detector) omarchy(context.Context) []string {
	return []string{d.file(".config", "omarchy", "current", "background")}
}

// swww prints "<output>: ..., currently displaying: image: /path".
func (d Detector) swww(ctx context.Context) []string {
	if d.Getenv("WAYLAND_DISPLAY") == "" {
		return nil
	}
	out, err := d.Run(ctx, "swww", "query")
	if err != nil {
		return nil
	}
	return parseSwww(out)
}

func parseSwww(out string) []string {
	var paths []string
	for line := range strings.Lines(out) {
		if _, after, ok := strings.Cut(line, "image: "); ok {
			paths = append(paths, strings.TrimSpace(after))
		}
	}
	return paths
}

// hyprpaper prints "<monitor> = /path" for each active wallpaper.
func (d Detector) hyprpaper(ctx context.Context) []string {
	if d.Getenv("HYPRLAND_INSTANCE_SIGNATURE") == "" {
		return nil
	}
	out, err := d.Run(ctx, "hyprctl", "hyprpaper", "listactive")
	if err != nil {
		return nil
	}
	var paths []string
	for line := range strings.Lines(out) {
		if _, after, ok := strings.Cut(line, " = "); ok {
			paths = append(paths, strings.TrimSpace(after))
		}
	}
	return paths
}

// pywal (and wallust in wal mode) remembers the last image it ran on.
func (d Detector) pywal(context.Context) []string {
	data, err := os.ReadFile(d.file(".cache", "wal", "wal"))
	if err != nil {
		return nil
	}
	return []string{strings.TrimSpace(string(data))}
}

// gnome covers GNOME, Budgie, Unity, and Cinnamon through gsettings.
func (d Detector) gnome(ctx context.Context) []string {
	get := func(schema, key string) string {
		out, err := d.Run(ctx, "gsettings", "get", schema, key)
		if err != nil {
			return ""
		}
		return strings.Trim(strings.TrimSpace(out), "'\"")
	}
	var paths []string
	if strings.Contains(get("org.gnome.desktop.interface", "color-scheme"), "dark") {
		paths = append(paths, get("org.gnome.desktop.background", "picture-uri-dark"))
	}
	paths = append(paths, get("org.gnome.desktop.background", "picture-uri"))
	if strings.Contains(strings.ToLower(d.Getenv("XDG_CURRENT_DESKTOP")), "cinnamon") {
		paths = append([]string{get("org.cinnamon.desktop.background", "picture-uri")}, paths...)
	}
	return paths
}

// kde stores the image in the desktop containment config.
func (d Detector) kde(context.Context) []string {
	f, err := os.Open(d.file(".config", "plasma-org.kde.plasma.desktop-appletsrc"))
	if err != nil {
		return nil
	}
	defer f.Close()
	return parseKDE(f)
}

func parseKDE(r io.Reader) []string {
	var (
		paths   []string
		section string
	)
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			section = line
			continue
		}
		if !strings.Contains(section, "[Wallpaper][org.kde.image]") {
			continue
		}
		if v, ok := strings.CutPrefix(line, "Image="); ok {
			paths = append(paths, v)
		}
	}
	return paths
}

// xfce lists one last-image property per monitor and workspace.
func (d Detector) xfce(ctx context.Context) []string {
	out, err := d.Run(ctx, "xfconf-query", "-c", "xfce4-desktop", "-lv")
	if err != nil {
		return nil
	}
	var paths []string
	for line := range strings.Lines(out) {
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.HasSuffix(fields[0], "/last-image") {
			paths = append(paths, strings.TrimSpace(strings.TrimPrefix(line, fields[0])))
		}
	}
	return paths
}

// feh writes the command it ran to ~/.fehbg; the image is the last quoted
// argument.
func (d Detector) feh(context.Context) []string {
	data, err := os.ReadFile(d.file(".fehbg"))
	if err != nil {
		return nil
	}
	return parseFehbg(string(data))
}

func parseFehbg(s string) []string {
	var paths []string
	for line := range strings.Lines(s) {
		if !strings.Contains(line, "feh") {
			continue
		}
		parts := strings.Split(line, "'")
		// 'a' 'b' splits into ["...", "a", " ", "b", "..."]: odd indexes
		// are the quoted arguments.
		for i := 1; i < len(parts); i += 2 {
			paths = append(paths, parts[i])
		}
	}
	// The image comes last on the command line.
	for i, j := 0, len(paths)-1; i < j; i, j = i+1, j-1 {
		paths[i], paths[j] = paths[j], paths[i]
	}
	return paths
}

func (d Detector) nitrogen(context.Context) []string {
	data, err := os.ReadFile(d.file(".config", "nitrogen", "bg-saved.cfg"))
	if err != nil {
		return nil
	}
	var paths []string
	for line := range strings.Lines(string(data)) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "file="); ok {
			paths = append(paths, v)
		}
	}
	return paths
}

func (d Detector) macOS(ctx context.Context) []string {
	out, err := d.Run(ctx, "osascript", "-e",
		`tell application "System Events" to get picture of current desktop`)
	if err != nil {
		return nil
	}
	return []string{strings.TrimSpace(out)}
}

func (d Detector) windows(ctx context.Context) []string {
	var paths []string
	if out, err := d.Run(ctx, "reg", "query", `HKCU\Control Panel\Desktop`, "/v", "WallPaper"); err == nil {
		for line := range strings.Lines(out) {
			if _, after, ok := strings.Cut(line, "REG_SZ"); ok {
				paths = append(paths, strings.TrimSpace(after))
			}
		}
	}
	// Windows keeps a copy of the current picture here, even for slideshows.
	if appdata := d.Getenv("APPDATA"); appdata != "" {
		paths = append(paths, filepath.Join(appdata, "Microsoft", "Windows", "Themes", "TranscodedWallpaper"))
	}
	return paths
}

// resolveImage returns a readable image file for p, or "". Symlinks are
// followed, and a directory (a KDE wallpaper package, a slideshow folder)
// yields its largest picture.
func resolveImage(p string) string {
	if p == "" {
		return ""
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return ""
	}
	info, err := os.Stat(real)
	if err != nil {
		return ""
	}
	if info.Mode().IsRegular() && info.Size() > 0 {
		return real
	}
	if !info.IsDir() {
		return ""
	}
	for _, sub := range []string{filepath.Join("contents", "images"), ""} {
		if img := largestImage(filepath.Join(real, sub)); img != "" {
			return img
		}
	}
	return ""
}

var imageExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true,
	".webp": true, ".bmp": true, ".avif": true, ".heic": true, ".jxl": true, ".tif": true, ".tiff": true,
}

func largestImage(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	type file struct {
		path string
		size int64
	}
	var files []file
	for _, e := range entries {
		if e.IsDir() || !imageExts[strings.ToLower(filepath.Ext(e.Name()))] {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, file{filepath.Join(dir, e.Name()), info.Size()})
	}
	if len(files) == 0 {
		return ""
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].size != files[j].size {
			return files[i].size > files[j].size
		}
		return files[i].path < files[j].path
	})
	return files[0].path
}

// DecodeImage reads a picture. PNG, JPEG, and GIF are decoded in Go; other
// formats (WebP, AVIF, HEIC, JPEG XL...) and very large files go through
// ffmpeg or ImageMagick when one is installed, already shrunk.
func DecodeImage(ctx context.Context, path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	cfg, _, cfgErr := image.DecodeConfig(f)
	tooBig := cfgErr == nil && cfg.Width*cfg.Height > maxDecodePixels
	if cfgErr == nil && !tooBig {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		img, _, err := image.Decode(f)
		if err == nil {
			return img, nil
		}
	}
	img, extErr := decodeExternal(ctx, path)
	if extErr == nil {
		return img, nil
	}
	if cfgErr != nil {
		return nil, fmt.Errorf("%s: unsupported image (install ffmpeg or ImageMagick for more formats)", filepath.Base(path))
	}
	// Large but decodable: do it the slow way rather than fail.
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	img, _, err = image.Decode(f)
	return img, err
}

// decodeExternal asks a converter for a small PNG on standard output.
func decodeExternal(ctx context.Context, path string) (image.Image, error) {
	tools := [][]string{
		{"ffmpeg", "-v", "error", "-nostdin", "-i", path, "-frames:v", "1",
			"-vf", "scale=256:-2", "-f", "image2pipe", "-c:v", "png", "-"},
		{"magick", path + "[0]", "-resize", "256x256>", "png:-"},
		{"convert", path + "[0]", "-resize", "256x256>", "png:-"},
	}
	var lastErr error = errors.New("no image converter found")
	for _, t := range tools {
		if _, err := exec.LookPath(t[0]); err != nil {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		out, err := exec.CommandContext(cctx, t[0], t[1:]...).Output()
		cancel()
		if err != nil {
			lastErr = fmt.Errorf("%s: %w", t[0], err)
			continue
		}
		img, _, err := image.Decode(bytes.NewReader(out))
		if err != nil {
			lastErr = fmt.Errorf("%s: %w", t[0], err)
			continue
		}
		return img, nil
	}
	return nil, lastErr
}

// Wallpaper is a palette built from a picture.
type Wallpaper struct {
	Path    string
	Source  string // where the path came from: env, omarchy, gnome, theme...
	Key     string // changes when the picture changes
	Palette Palette
	Cached  bool
}

// LoadWallpaper finds the wallpaper (or uses pinned), and returns its
// palette, from the cache when the file has not changed. When the key equals
// known it returns ErrUnchanged without reading the picture, which keeps
// periodic checks cheap.
func LoadWallpaper(ctx context.Context, d Detector, pinned, known string) (Wallpaper, error) {
	var w Wallpaper
	if pinned != "" {
		w.Path = resolveImage(d.expand(pinned))
		w.Source = "theme"
		if w.Path == "" {
			return w, fmt.Errorf("wallpaper %s: not an image file", pinned)
		}
	} else {
		path, source, err := d.Detect(ctx)
		if err != nil {
			return w, err
		}
		w.Path, w.Source = path, source
	}
	info, err := os.Stat(w.Path)
	if err != nil {
		return w, err
	}
	w.Key = fmt.Sprintf("%s|%d|%d|%d", w.Path, info.Size(), info.ModTime().UnixNano(), extractVersion)
	if w.Key == known {
		return w, ErrUnchanged
	}
	if pal, ok := readCache(w.Key); ok {
		w.Palette, w.Cached = pal, true
		return w, nil
	}
	img, err := DecodeImage(ctx, w.Path)
	if err != nil {
		return w, err
	}
	w.Palette = FromImage(img)
	writeCache(w) // best effort: a read-only cache only costs a re-extract
	return w, nil
}
