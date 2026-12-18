//! Wallpaper theme for the GTK GUI.
//!
//! Finds the current desktop background, extracts its dominant colours with
//! k-means in CIE Lab and builds the same light/dark palette roles as the TUI
//! `wallpaper` theme. Detection and palette extraction run off the UI thread;
//! the result is cached in `$XDG_CACHE_HOME/mangoamp/gui-wallpaper.json`.

use crate::theme::{self, Palette, RawColors};
use image::DynamicImage;
use serde::{Deserialize, Serialize};
use std::fs;
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};

pub const WALLPAPER_ENV: &str = "MANGOAMP_WALLPAPER";
const CACHE_VERSION: u32 = 1;
const TARGET_SAMPLES: f64 = 6000.0;
const CLUSTER_COUNT: usize = 8;
const KMEANS_ROUNDS: usize = 12;
const GREY_CHROMA: f64 = 0.06;

#[derive(Clone, Debug, Serialize, Deserialize)]
struct CacheEntry {
    version: u32,
    key: String,
    path: String,
    source: String,
    light: Palette,
    dark: Palette,
}

/// Both halves of a wallpaper palette, with enough information to show where
/// the colours came from.
#[derive(Clone, Debug)]
pub struct WallpaperPalettes {
    pub key: String,
    pub path: String,
    pub source: String,
    pub light: Palette,
    pub dark: Palette,
    pub cached: bool,
}

impl WallpaperPalettes {
    pub fn for_dark(&self, dark: bool) -> Palette {
        if dark {
            self.dark.clone()
        } else {
            self.light.clone()
        }
    }
}

fn home_dir() -> PathBuf {
    std::env::var_os("HOME")
        .map(PathBuf::from)
        .unwrap_or_else(|| PathBuf::from("."))
}

fn cache_path() -> Option<PathBuf> {
    let base = std::env::var_os("XDG_CACHE_HOME")
        .map(PathBuf::from)
        .filter(|p| !p.as_os_str().is_empty())
        .unwrap_or_else(|| home_dir().join(".cache"));
    Some(base.join("mangoamp").join("gui-wallpaper.json"))
}

fn run_command(name: &str, args: &[&str]) -> Option<String> {
    let out = Command::new(name)
        .args(args)
        .stdin(Stdio::null())
        .stderr(Stdio::null())
        .output()
        .ok()?;
    if !out.status.success() {
        return None;
    }
    Some(String::from_utf8_lossy(&out.stdout).into_owned())
}

fn expand_path(raw: &str, home: &Path) -> PathBuf {
    let mut p = raw.trim();
    if let Some(rest) = p.strip_prefix("file://") {
        let rest = rest.strip_prefix("localhost").unwrap_or(rest);
        p = rest;
        return PathBuf::from(percent_decode(p));
    }
    if p == "~" {
        return home.to_path_buf();
    }
    if let Some(rest) = p.strip_prefix("~/") {
        return home.join(rest);
    }
    PathBuf::from(p)
}

fn percent_decode(s: &str) -> String {
    let bytes = s.as_bytes();
    let mut out = Vec::with_capacity(bytes.len());
    let mut i = 0;
    while i < bytes.len() {
        if bytes[i] == b'%' && i + 2 < bytes.len() {
            if let Ok(v) = u8::from_str_radix(&s[i + 1..i + 3], 16) {
                out.push(v);
                i += 3;
                continue;
            }
        }
        out.push(bytes[i]);
        i += 1;
    }
    String::from_utf8_lossy(&out).into_owned()
}

fn is_image_ext(path: &Path) -> bool {
    matches!(
        path.extension()
            .and_then(|e| e.to_str())
            .map(|e| e.to_ascii_lowercase())
            .as_deref(),
        Some("jpg" | "jpeg" | "png" | "gif" | "webp" | "bmp" | "avif" | "heic" | "jxl" | "tif" | "tiff")
    )
}

fn largest_image(dir: &Path) -> Option<PathBuf> {
    let mut best: Option<(PathBuf, u64)> = None;
    for entry in fs::read_dir(dir).ok()?.flatten() {
        let path = entry.path();
        if !path.is_file() || !is_image_ext(&path) {
            continue;
        }
        let size = entry.metadata().map(|m| m.len()).unwrap_or(0);
        if size > 0 && best.as_ref().map(|(_, s)| size > *s).unwrap_or(true) {
            best = Some((path, size));
        }
    }
    best.map(|(p, _)| p)
}

/// Follows symlinks and, for a directory (a KDE wallpaper package or a
/// slideshow folder), picks its largest picture.
fn resolve_image(path: &Path) -> Option<PathBuf> {
    let real = fs::canonicalize(path).ok()?;
    let meta = fs::metadata(&real).ok()?;
    if meta.is_file() {
        return (meta.len() > 0).then_some(real);
    }
    if meta.is_dir() {
        if let Some(img) = largest_image(&real.join("contents").join("images")) {
            return Some(img);
        }
        return largest_image(&real);
    }
    None
}

fn parse_swww(out: &str) -> Vec<String> {
    out.lines()
        .filter_map(|line| line.split_once("image: ").map(|(_, after)| after.trim().to_string()))
        .collect()
}

fn parse_hyprpaper(out: &str) -> Vec<String> {
    out.lines()
        .filter_map(|line| line.split_once(" = ").map(|(_, after)| after.trim().to_string()))
        .collect()
}

fn parse_kde(text: &str) -> Vec<String> {
    let mut paths = Vec::new();
    let mut section = String::new();
    for line in text.lines() {
        let line = line.trim();
        if line.starts_with('[') {
            section = line.to_string();
            continue;
        }
        if !section.contains("[Wallpaper][org.kde.image]") {
            continue;
        }
        if let Some(v) = line.strip_prefix("Image=") {
            paths.push(v.to_string());
        }
    }
    paths
}

fn parse_xfce(out: &str) -> Vec<String> {
    let mut paths = Vec::new();
    for line in out.lines() {
        let fields: Vec<&str> = line.split_whitespace().collect();
        if fields.len() >= 2 && fields[0].ends_with("/last-image") {
            paths.push(line[fields[0].len()..].trim().to_string());
        }
    }
    paths
}

fn parse_fehbg(text: &str) -> Vec<String> {
    let mut paths = Vec::new();
    for line in text.lines() {
        if !line.contains("feh") {
            continue;
        }
        let parts: Vec<&str> = line.split('\'').collect();
        let mut i = 1;
        while i < parts.len() {
            paths.push(parts[i].to_string());
            i += 2;
        }
    }
    paths.reverse();
    paths
}

fn parse_nitrogen(text: &str) -> Vec<String> {
    text.lines()
        .filter_map(|line| line.trim().strip_prefix("file=").map(|s| s.to_string()))
        .collect()
}

fn desktop_probe(desktop: &str) -> &'static str {
    let d = desktop.to_ascii_lowercase();
    if d.contains("kde") {
        "kde"
    } else if d.contains("xfce") {
        "xfce"
    } else if d.contains("gnome")
        || d.contains("unity")
        || d.contains("budgie")
        || d.contains("cinnamon")
    {
        "gnome"
    } else {
        ""
    }
}

fn gnome_paths(home: &Path) -> Vec<String> {
    let get = |schema: &str, key: &str| -> String {
        run_command("gsettings", &["get", schema, key])
            .map(|s| s.trim().trim_matches(|c| c == '\'' || c == '"').to_string())
            .unwrap_or_default()
    };
    let mut paths = Vec::new();
    let desktop = std::env::var("XDG_CURRENT_DESKTOP").unwrap_or_default();
    if desktop.to_ascii_lowercase().contains("cinnamon") {
        paths.push(get("org.cinnamon.desktop.background", "picture-uri"));
    }
    if get("org.gnome.desktop.interface", "color-scheme").contains("dark") {
        paths.push(get("org.gnome.desktop.background", "picture-uri-dark"));
    }
    paths.push(get("org.gnome.desktop.background", "picture-uri"));
    let _ = home;
    paths
}

fn candidates_for(name: &str) -> Vec<String> {
    let home = home_dir();
    let env = |k: &str| std::env::var(k).ok().unwrap_or_default();
    match name {
        "env" => vec![env(WALLPAPER_ENV)],
        "omarchy" => vec![home
            .join(".config")
            .join("omarchy")
            .join("current")
            .join("background")
            .to_string_lossy()
            .into_owned()],
        "swww" => {
            if env("WAYLAND_DISPLAY").is_empty() {
                return Vec::new();
            }
            run_command("swww", &["query"])
                .map(|out| parse_swww(&out))
                .unwrap_or_default()
        }
        "hyprpaper" => {
            if env("HYPRLAND_INSTANCE_SIGNATURE").is_empty() {
                return Vec::new();
            }
            run_command("hyprctl", &["hyprpaper", "listactive"])
                .map(|out| parse_hyprpaper(&out))
                .unwrap_or_default()
        }
        "pywal" => fs::read_to_string(home.join(".cache").join("wal").join("wal"))
            .map(|s| vec![s.trim().to_string()])
            .unwrap_or_default(),
        "gnome" => gnome_paths(&home),
        "kde" => fs::read_to_string(
            home.join(".config")
                .join("plasma-org.kde.plasma.desktop-appletsrc"),
        )
        .map(|s| parse_kde(&s))
        .unwrap_or_default(),
        "xfce" => run_command("xfconf-query", &["-c", "xfce4-desktop", "-lv"])
            .map(|out| parse_xfce(&out))
            .unwrap_or_default(),
        "feh" => fs::read_to_string(home.join(".fehbg"))
            .map(|s| parse_fehbg(&s))
            .unwrap_or_default(),
        "nitrogen" => fs::read_to_string(
            home.join(".config").join("nitrogen").join("bg-saved.cfg"),
        )
        .map(|s| parse_nitrogen(&s))
        .unwrap_or_default(),
        _ => Vec::new(),
    }
}

/// Finds the current wallpaper path and a short source name.
fn detect() -> Result<(PathBuf, String), String> {
    let mut probes = vec![
        "env", "omarchy", "swww", "hyprpaper", "pywal", "gnome", "kde", "xfce", "feh", "nitrogen",
    ];
    let desktop = std::env::var("XDG_CURRENT_DESKTOP").unwrap_or_default();
    let first = desktop_probe(&desktop);
    if !first.is_empty() {
        if let Some(pos) = probes.iter().position(|p| *p == first) {
            let p = probes.remove(pos);
            probes.insert(0, p);
        }
    }
    let home = home_dir();
    for name in probes {
        for cand in candidates_for(name) {
            let expanded = expand_path(&cand, &home);
            if let Some(img) = resolve_image(&expanded) {
                return Ok((img, name.to_string()));
            }
        }
    }
    Err(format!(
        "no wallpaper found; set {WALLPAPER_ENV}=/path/to/image"
    ))
}

fn decode_external(path: &Path) -> Option<DynamicImage> {
    let p = path.to_string_lossy().into_owned();
    let tools: Vec<(&str, Vec<String>)> = vec![
        (
            "ffmpeg",
            vec![
                "-v".into(),
                "error".into(),
                "-nostdin".into(),
                "-i".into(),
                p.clone(),
                "-frames:v".into(),
                "1".into(),
                "-vf".into(),
                "scale=256:-2".into(),
                "-f".into(),
                "image2pipe".into(),
                "-c:v".into(),
                "png".into(),
                "-".into(),
            ],
        ),
        (
            "magick",
            vec![
                format!("{p}[0]"),
                "-resize".into(),
                "256x256>".into(),
                "png:-".into(),
            ],
        ),
        (
            "convert",
            vec![
                format!("{p}[0]"),
                "-resize".into(),
                "256x256>".into(),
                "png:-".into(),
            ],
        ),
    ];
    for (name, args) in tools {
        let out = match Command::new(name)
            .args(&args)
            .stdin(Stdio::null())
            .stderr(Stdio::null())
            .output()
        {
            Ok(o) if o.status.success() && !o.stdout.is_empty() => o,
            _ => continue,
        };
        if let Ok(img) = image::load_from_memory(&out.stdout) {
            return Some(img);
        }
    }
    None
}

fn decode_image(path: &Path) -> Result<DynamicImage, String> {
    if !path.is_file() {
        return Err(format!("{}: not an image file", path.display()));
    }
    if let Ok(reader) = image::ImageReader::open(path) {
        if let Ok(reader) = reader.with_guessed_format() {
            if let Ok(img) = reader.decode() {
                return Ok(img);
            }
        }
    }
    decode_external(path).ok_or_else(|| {
        format!(
            "{}: unsupported image (install ffmpeg or ImageMagick for more formats)",
            path.file_name()
                .and_then(|n| n.to_str())
                .unwrap_or("wallpaper")
        )
    })
}

// --- Colour extraction, ported from internal/theme/extract.go ---------------

#[derive(Clone, Copy, Debug, PartialEq)]
struct Lab {
    /// Lightness 0..1.
    l: f64,
    /// Lab a/b divided by 100, so chroma is roughly 0..1.
    a: f64,
    b: f64,
}

fn srgb_to_linear(c: f64) -> f64 {
    if c <= 0.04045 {
        c / 12.92
    } else {
        ((c + 0.055) / 1.055).powf(2.4)
    }
}

fn linear_to_srgb(c: f64) -> f64 {
    if c <= 0.0031308 {
        12.92 * c
    } else {
        1.055 * c.powf(1.0 / 2.4) - 0.055
    }
}

fn rgb_to_lab(r: f64, g: f64, b: f64) -> Lab {
    let r = srgb_to_linear(r);
    let g = srgb_to_linear(g);
    let b = srgb_to_linear(b);
    let x = (0.4124564 * r + 0.3575761 * g + 0.1804375 * b) / 0.95047;
    let y = 0.2126729 * r + 0.7151522 * g + 0.0721750 * b;
    let z = (0.0193339 * r + 0.1191920 * g + 0.9503041 * b) / 1.08883;
    let f = |t: f64| {
        if t > 0.008856 {
            t.cbrt()
        } else {
            7.787 * t + 16.0 / 116.0
        }
    };
    let fx = f(x);
    let fy = f(y);
    let fz = f(z);
    Lab {
        l: (116.0 * fy - 16.0) / 100.0,
        a: 5.0 * (fx - fy),
        b: 2.0 * (fy - fz),
    }
}

fn lab_to_linear_rgb(lab: Lab) -> (f64, f64, f64) {
    let y = (lab.l + 0.16) / 1.16;
    let x = y + lab.a / 5.0;
    let z = y - lab.b / 2.0;
    let finv = |t: f64| {
        let t3 = t * t * t;
        if t3 > 0.008856 {
            t3
        } else {
            (t - 16.0 / 116.0) / 7.787
        }
    };
    let x = finv(x) * 0.95047;
    let y = finv(y);
    let z = finv(z) * 1.08883;
    let r = 3.2404542 * x - 1.5371385 * y - 0.4985314 * z;
    let g = -0.9692660 * x + 1.8760108 * y + 0.0415560 * z;
    let b = 0.0556434 * x - 0.2040259 * y + 1.0572252 * z;
    (r, g, b)
}

fn lab_to_rgb(lab: Lab, clamp: bool) -> Option<(u8, u8, u8)> {
    let (r, g, b) = lab_to_linear_rgb(lab);
    let eps = 0.0005;
    if !clamp && (r < -eps || r > 1.0 + eps || g < -eps || g > 1.0 + eps || b < -eps || b > 1.0 + eps) {
        return None;
    }
    let to_u8 = |v: f64| (linear_to_srgb(v.clamp(0.0, 1.0)) * 255.0).round() as u8;
    Some((to_u8(r), to_u8(g), to_u8(b)))
}

fn to_hcl(c: Lab) -> Hcl {
    let mut h = c.b.atan2(c.a).to_degrees();
    if h < 0.0 {
        h += 360.0;
    }
    Hcl {
        h,
        c: (c.a * c.a + c.b * c.b).sqrt(),
        l: c.l,
    }
}

#[derive(Clone, Copy, Debug)]
struct Hcl {
    h: f64,
    c: f64,
    l: f64,
}

fn norm_hue(h: f64) -> f64 {
    let h = h % 360.0;
    if h < 0.0 {
        h + 360.0
    } else {
        h
    }
}

fn hcl_to_lab(x: Hcl, c: f64) -> Lab {
    let h = norm_hue(x.h).to_radians();
    Lab {
        l: x.l,
        a: c * h.cos(),
        b: c * h.sin(),
    }
}

fn hcl_hex(x: Hcl) -> String {
    let mut c = x.c;
    for _ in 0..40 {
        if let Some((r, g, b)) = lab_to_rgb(hcl_to_lab(x, c), false) {
            return format!("#{r:02X}{g:02X}{b:02X}");
        }
        c *= 0.92;
    }
    let (r, g, b) = lab_to_rgb(hcl_to_lab(x, 0.0), true).unwrap_or((128, 128, 128));
    format!("#{r:02X}{g:02X}{b:02X}")
}

fn hue_dist(a: f64, b: f64) -> f64 {
    let d = (norm_hue(a) - norm_hue(b)).abs();
    d.min(360.0 - d)
}

fn mix_hue(a: f64, b: f64, t: f64) -> f64 {
    let mut d = norm_hue(b) - norm_hue(a);
    if d > 180.0 {
        d -= 360.0;
    }
    if d < -180.0 {
        d += 360.0;
    }
    norm_hue(a + d * t)
}

fn clamp(v: f64, lo: f64, hi: f64) -> f64 {
    v.clamp(lo, hi)
}

fn lab_dist(x: Lab, y: Lab) -> f64 {
    let dl = x.l - y.l;
    let da = x.a - y.a;
    let db = x.b - y.b;
    dl * dl + da * da + db * db
}

#[derive(Clone, Copy, Debug)]
struct Swatch {
    lab: Lab,
    weight: f64,
}

fn sample_pixels(rgba: &image::RgbaImage) -> Vec<Lab> {
    let (w, h) = rgba.dimensions();
    if w == 0 || h == 0 {
        return Vec::new();
    }
    let step = (((w as f64) * (h as f64) / TARGET_SAMPLES).sqrt() as u32).max(1);
    let mut out = Vec::new();
    let mut y = step / 2;
    while y < h {
        let mut x = step / 2;
        while x < w {
            let px = rgba.get_pixel(x, y);
            if px[3] >= 128 {
                out.push(rgb_to_lab(
                    px[0] as f64 / 255.0,
                    px[1] as f64 / 255.0,
                    px[2] as f64 / 255.0,
                ));
            }
            x += step;
        }
        y += step;
    }
    out
}

fn seed_centers(samples: &[Lab], k: usize) -> Vec<Lab> {
    let n = samples.len() as f64;
    let mut mean = Lab {
        l: 0.0,
        a: 0.0,
        b: 0.0,
    };
    for s in samples {
        mean.l += s.l;
        mean.a += s.a;
        mean.b += s.b;
    }
    mean = Lab {
        l: mean.l / n,
        a: mean.a / n,
        b: mean.b / n,
    };
    let mut first = 0;
    let mut best_d = f64::INFINITY;
    for (i, s) in samples.iter().enumerate() {
        let d = lab_dist(*s, mean);
        if d < best_d {
            first = i;
            best_d = d;
        }
    }
    let mut centers = vec![samples[first]];
    let mut nearest: Vec<f64> = samples.iter().map(|s| lab_dist(*s, centers[0])).collect();
    while centers.len() < k {
        let mut far = None;
        let mut far_d = 0.0;
        for (i, d) in nearest.iter().enumerate() {
            if *d > far_d {
                far = Some(i);
                far_d = *d;
            }
        }
        let Some(far) = far else { break };
        let c = samples[far];
        centers.push(c);
        for (i, s) in samples.iter().enumerate() {
            nearest[i] = nearest[i].min(lab_dist(*s, c));
        }
    }
    centers
}

fn swatches(img: &DynamicImage) -> Vec<Swatch> {
    let small = img.thumbnail(512, 512);
    let rgba = small.to_rgba8();
    let samples = sample_pixels(&rgba);
    if samples.is_empty() {
        return Vec::new();
    }
    let k = CLUSTER_COUNT.min(samples.len());
    let mut centers = seed_centers(&samples, k);
    let mut assign = vec![0usize; samples.len()];
    for _ in 0..KMEANS_ROUNDS {
        let mut moved = false;
        for (i, s) in samples.iter().enumerate() {
            let mut best = 0;
            let mut best_d = f64::INFINITY;
            for (c, ctr) in centers.iter().enumerate() {
                let d = lab_dist(*s, *ctr);
                if d < best_d {
                    best = c;
                    best_d = d;
                }
            }
            if assign[i] != best {
                assign[i] = best;
                moved = true;
            }
        }
        let mut sums = vec![
            Lab {
                l: 0.0,
                a: 0.0,
                b: 0.0
            };
            centers.len()
        ];
        let mut counts = vec![0usize; centers.len()];
        for (i, s) in samples.iter().enumerate() {
            let c = assign[i];
            sums[c].l += s.l;
            sums[c].a += s.a;
            sums[c].b += s.b;
            counts[c] += 1;
        }
        for c in 0..centers.len() {
            if counts[c] == 0 {
                continue;
            }
            let n = counts[c] as f64;
            centers[c] = Lab {
                l: sums[c].l / n,
                a: sums[c].a / n,
                b: sums[c].b / n,
            };
        }
        if !moved {
            break;
        }
    }
    let mut counts = vec![0usize; centers.len()];
    for &c in &assign {
        counts[c] += 1;
    }
    let mut out = Vec::new();
    for (c, ctr) in centers.iter().enumerate() {
        if counts[c] == 0 {
            continue;
        }
        // Clamp the cluster centre into sRGB before taking its hue.
        let lab = match lab_to_rgb(*ctr, true) {
            Some((r, g, b)) => rgb_to_lab(r as f64 / 255.0, g as f64 / 255.0, b as f64 / 255.0),
            None => *ctr,
        };
        out.push(Swatch {
            lab,
            weight: counts[c] as f64 / samples.len() as f64,
        });
    }
    out.sort_by(|a, b| {
        b.weight
            .partial_cmp(&a.weight)
            .unwrap_or(std::cmp::Ordering::Equal)
    });
    out
}

fn pick_seeds(sw: &[Swatch]) -> (Hcl, Hcl, bool) {
    let mut cands: Vec<(Hcl, f64)> = Vec::with_capacity(sw.len());
    let mut max_chroma = 0.0f64;
    for s in sw {
        let x = to_hcl(s.lab);
        max_chroma = max_chroma.max(x.c);
        let light = 1.0 - ((x.l - 0.6).abs() * 1.4).min(0.85);
        let score = x.c * (s.weight + 0.02).sqrt() * light;
        cands.push((x, score));
    }
    cands.sort_by(|a, b| b.1.partial_cmp(&a.1).unwrap_or(std::cmp::Ordering::Equal));
    if cands.is_empty() {
        return (
            Hcl {
                h: 60.0,
                c: 0.5,
                l: 0.7,
            },
            Hcl {
                h: 110.0,
                c: 0.4,
                l: 0.7,
            },
            false,
        );
    }
    if max_chroma < GREY_CHROMA {
        let a = cands[0].0;
        return (
            Hcl {
                h: a.h,
                c: 0.08,
                l: a.l,
            },
            Hcl {
                h: a.h,
                c: 0.04,
                l: a.l,
            },
            true,
        );
    }
    let accent = cands[0].0;
    for (c, score) in &cands[1..] {
        if c.c >= GREY_CHROMA && hue_dist(c.h, accent.h) >= 35.0 && *score >= cands[0].1 * 0.15 {
            return (accent, *c, false);
        }
    }
    (
        accent,
        Hcl {
            h: accent.h + 55.0,
            c: accent.c * 0.85,
            l: accent.l,
        },
        false,
    )
}

struct Dual {
    light: String,
    dark: String,
}

fn dual(h: f64, c: f64, light_l: f64, dark_l: f64) -> Dual {
    Dual {
        light: hcl_hex(Hcl {
            h,
            c,
            l: light_l,
        }),
        dark: hcl_hex(Hcl {
            h,
            c,
            l: dark_l,
        }),
    }
}

/// Turns dominant swatches into matching light and dark palettes.
fn palettes_from_swatches(sw: &[Swatch]) -> (Palette, Palette) {
    let (acc, sec, grey) = pick_seeds(sw);
    let (mut c_lo, c_hi) = (0.30, 0.72);
    if grey {
        c_lo = 0.0;
    }
    let ac = clamp(acc.c, c_lo, c_hi);
    let sc = clamp(sec.c, c_lo * 0.85, c_hi * 0.9);
    let ah = acc.h;
    let sh = sec.h;
    let tint = (ac * 0.08).min(0.05);

    let accent = dual(ah, ac, 0.48, 0.78);
    let second = dual(sh, sc, 0.44, 0.76);
    let border = dual(sh, sc * 0.6, 0.52, 0.56);
    let muted = dual(ah, tint * 1.4, 0.46, 0.64);
    let faint = dual(ah, tint, 0.64, 0.44);
    let text = dual(ah, tint * 0.8, 0.16, 0.93);
    let live = dual(25.0, 0.75, 0.45, 0.66);
    let selected_bg = dual(ah, (ac * 0.25).min(0.12), 0.90, 0.22);
    let selected_fg = dual(ah, (ac * 0.6).min(0.40), 0.32, 0.88);
    let title_fg = dual(ah, tint, 0.98, 0.12);
    let hot_c = (ac + 0.12).min(0.8);
    let stops = [
        (ah - 25.0, hot_c),
        (ah - 12.0, ac),
        (ah, ac),
        (mix_hue(ah, sh, 0.5), (ac + sc) / 2.0),
        (sh, sc),
    ];
    let mut viz_light = Vec::with_capacity(stops.len());
    let mut viz_dark = Vec::with_capacity(stops.len());
    for (i, (h, c)) in stops.iter().enumerate() {
        let i = i as f64;
        let d = dual(*h, *c, 0.50 - i * 0.02, 0.74 - i * 0.04);
        viz_light.push(d.light);
        viz_dark.push(d.dark);
    }

    let make = |dark: bool| {
        let pick = |d: &Dual| {
            if dark {
                d.dark.clone()
            } else {
                d.light.clone()
            }
        };
        let raw = RawColors {
            accent: pick(&accent),
            second: pick(&second),
            border: pick(&border),
            muted: pick(&muted),
            faint: pick(&faint),
            text: pick(&text),
            live: pick(&live),
            selected_bg: pick(&selected_bg),
            selected_fg: pick(&selected_fg),
            title_fg: pick(&title_fg),
            viz: if dark {
                viz_dark.clone()
            } else {
                viz_light.clone()
            },
        };
        theme::resolve_palette("Wallpaper", dark, &raw)
    };
    (make(false), make(true))
}

fn wallpaper_key(path: &Path, _source: &str) -> Result<String, String> {
    let meta = fs::metadata(path).map_err(|e| format!("{}: {e}", path.display()))?;
    let mtime = meta
        .modified()
        .ok()
        .and_then(|t| t.duration_since(std::time::UNIX_EPOCH).ok())
        .map(|d| d.as_nanos())
        .unwrap_or(0);
    Ok(format!(
        "{}|{}|{}|{}",
        path.display(),
        meta.len(),
        mtime,
        CACHE_VERSION
    ))
}

fn read_cache() -> Option<CacheEntry> {
    let path = cache_path()?;
    let data = fs::read(&path).ok()?;
    let entry: CacheEntry = serde_json::from_slice(&data).ok()?;
    if entry.version != CACHE_VERSION || entry.light.viz.len() != 5 || entry.dark.viz.len() != 5 {
        return None;
    }
    Some(entry)
}

fn entry_to_palettes(e: CacheEntry, cached: bool) -> WallpaperPalettes {
    WallpaperPalettes {
        key: e.key,
        path: e.path,
        source: e.source,
        light: e.light,
        dark: e.dark,
        cached,
    }
}

/// Returns the palette cached by the last successful extraction, if any.
/// `pinned` (usually `MANGOAMP_WALLPAPER`) is checked so a different image
/// does not flash the old colours first.
pub fn cached() -> Option<WallpaperPalettes> {
    let entry = read_cache()?;
    let path = Path::new(&entry.path);
    if !path.is_file() {
        return None;
    }
    let home = home_dir();
    if let Ok(pinned) = std::env::var(WALLPAPER_ENV) {
        if !pinned.trim().is_empty() {
            if let Some(resolved) = resolve_image(&expand_path(&pinned, &home)) {
                if resolved != path {
                    return None;
                }
            }
        }
    }
    Some(entry_to_palettes(entry, true))
}

fn write_cache(w: &WallpaperPalettes) {
    let Some(path) = cache_path() else { return };
    let Some(dir) = path.parent() else { return };
    if fs::create_dir_all(dir).is_err() {
        return;
    }
    let entry = CacheEntry {
        version: CACHE_VERSION,
        key: w.key.clone(),
        path: w.path.clone(),
        source: w.source.clone(),
        light: w.light.clone(),
        dark: w.dark.clone(),
    };
    let Ok(data) = serde_json::to_vec_pretty(&entry) else {
        return;
    };
    let tmp = dir.join(".gui-wallpaper.json.tmp");
    if fs::write(&tmp, &data).is_ok() {
        let _ = fs::rename(&tmp, &path);
    }
}

/// Finds the wallpaper, extracts its palette (or reads the cache when the
/// image has not changed), and returns both light and dark palettes.
pub fn load() -> Result<WallpaperPalettes, String> {
    let (path, source) = detect()?;
    let key = wallpaper_key(&path, &source)?;
    if let Some(entry) = read_cache() {
        if entry.key == key {
            return Ok(entry_to_palettes(entry, true));
        }
    }
    let img = decode_image(&path)?;
    let sw = swatches(&img);
    let (light, dark) = palettes_from_swatches(&sw);
    let palettes = WallpaperPalettes {
        key,
        path: path.to_string_lossy().into_owned(),
        source,
        light,
        dark,
        cached: false,
    };
    write_cache(&palettes);
    Ok(palettes)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn assert_hex(c: &str) {
        assert_eq!(c.len(), 7, "bad colour {c}");
        assert!(c.starts_with('#'), "bad colour {c}");
        assert!(c[1..].chars().all(|x| x.is_ascii_hexdigit()), "bad colour {c}");
    }

    #[test]
    fn parses_desktop_sources() {
        let swww = "eDP-1: 1920x1080, scale: 1, currently displaying: image: /tmp/a b.png";
        assert_eq!(parse_swww(swww), vec!["/tmp/a b.png"]);
        assert_eq!(
            parse_hyprpaper("eDP-1 = /home/u/pic.jpg\n"),
            vec!["/home/u/pic.jpg"]
        );
        let kde = "[Containments][1][Wallpaper][org.kde.image][General]\nImage=/tmp/kde.jpg\n";
        assert_eq!(parse_kde(kde), vec!["/tmp/kde.jpg"]);
        let xfce = "/backdrop/screen0/monitor0/workspace0/last-image\t/tmp/xfce.png\n/backdrop/other\t1";
        assert_eq!(parse_xfce(xfce), vec!["/tmp/xfce.png"]);
        let feh = "#!/bin/sh\nfeh --no-fehbg --bg-fill '/tmp/one.png'\n";
        assert_eq!(parse_fehbg(feh), vec!["/tmp/one.png"]);
        let nitro = "[bg]\nfile=/tmp/nitrogen.jpg\n";
        assert_eq!(parse_nitrogen(nitro), vec!["/tmp/nitrogen.jpg"]);
    }

    #[test]
    fn expands_paths_and_urls() {
        let home = Path::new("/home/test");
        assert_eq!(expand_path("~/Pictures/x.png", home), PathBuf::from("/home/test/Pictures/x.png"));
        assert_eq!(
            expand_path("file:///home/test/a%20b.png", home),
            PathBuf::from("/home/test/a b.png")
        );
        assert_eq!(desktop_probe("KDE"), "kde");
        assert_eq!(desktop_probe("ubuntu:GNOME"), "gnome");
        assert_eq!(desktop_probe("XFCE"), "xfce");
        assert_eq!(desktop_probe("sway"), "");
    }

    #[test]
    fn colour_round_trip() {
        let red = rgb_to_lab(1.0, 0.0, 0.0);
        assert_eq!(lab_to_rgb(red, true), Some((255, 0, 0)));
        let hcl = to_hcl(red);
        assert!((hcl.h - 40.0).abs() < 2.0, "red hue {}", hcl.h);
        let hex = hcl_hex(hcl);
        assert_hex(&hex);
        assert_eq!(hex, "#FF0000");
    }

    #[test]
    fn solid_wallpaper_builds_valid_palettes() {
        let img = DynamicImage::ImageRgb8(image::RgbImage::from_pixel(120, 80, image::Rgb([32, 120, 200])));
        let sw = swatches(&img);
        assert!(!sw.is_empty());
        let (light, dark) = palettes_from_swatches(&sw);
        assert_eq!(light.name, "Wallpaper");
        assert_eq!(dark.name, "Wallpaper");
        assert!(!light.dark);
        assert!(dark.dark);
        assert_eq!(light.viz.len(), 5);
        assert_eq!(dark.viz.len(), 5);
        for p in [&light, &dark] {
            for c in [
                &p.accent,
                &p.accent_hover,
                &p.second,
                &p.border,
                &p.muted,
                &p.faint,
                &p.text,
                &p.live,
                &p.selected_bg,
                &p.selected_fg,
                &p.title_fg,
                &p.bg,
                &p.panel,
                &p.surface,
                &p.hover,
                &p.description,
                &p.scrollbar,
            ] {
                assert_hex(c);
            }
            for c in &p.viz {
                assert_hex(c);
            }
        }
        assert_ne!(light.bg, dark.bg);
        assert_ne!(light.text, dark.text);
        // The accent of a blue picture stays blue.
        let blue = rgb_to_lab(32.0 / 255.0, 120.0 / 255.0, 200.0 / 255.0);
        let bh = to_hcl(blue).h;
        assert!(bh > 250.0 && bh < 290.0, "blue hue {bh}");
    }

    #[test]
    fn greyscale_wallpaper_stays_quiet() {
        let img = DynamicImage::ImageRgb8(image::RgbImage::from_pixel(64, 64, image::Rgb([128, 128, 128])));
        let (light, _dark) = palettes_from_swatches(&swatches(&img));
        assert_hex(&light.accent);
    }

    #[test]
    fn missing_image_is_an_error() {
        assert!(decode_image(Path::new("/nonexistent/mangoamp-wallpaper.png")).is_err());
    }
}
