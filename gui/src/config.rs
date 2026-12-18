//! Shared config and playlist files with the TUI: favorites, picked songs,
//! last station, volume, mute, theme, and per-station song history.

use serde::{Deserialize, Serialize};
use serde_json::{Map, Value};
use std::collections::HashMap;
use std::fs;
use std::path::PathBuf;

pub const DEFAULT_VOLUME: i32 = 70;
pub const MAX_TRACK_HISTORY: usize = 80;

fn is_false(v: &bool) -> bool {
    !*v
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Config {
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub favorites: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub track_favorites: Vec<String>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub last_station: String,
    #[serde(default = "default_volume")]
    pub volume: i32,
    #[serde(default, skip_serializing_if = "is_false")]
    pub muted: bool,
    #[serde(flatten)]
    extra: Map<String, Value>,
}

fn default_volume() -> i32 {
    DEFAULT_VOLUME
}

impl Default for Config {
    fn default() -> Self {
        Config {
            favorites: Vec::new(),
            track_favorites: Vec::new(),
            last_station: String::new(),
            volume: DEFAULT_VOLUME,
            muted: false,
            extra: Map::new(),
        }
    }
}

/// Normalises a song title so track favorites survive casing and spacing.
pub fn track_key(title: &str) -> String {
    title
        .split_whitespace()
        .collect::<Vec<_>>()
        .join(" ")
        .to_lowercase()
}

impl Config {
    pub fn normalize(&mut self) {
        self.volume = self.volume.clamp(0, 100);
        self.favorites.sort();
        self.favorites.dedup();
        self.track_favorites.sort();
        self.track_favorites.dedup();
    }

    /// Theme slug saved by either edition ("mango", "nord", ...).
    pub fn theme(&self) -> String {
        self.extra
            .get("theme")
            .and_then(|v| v.as_str())
            .unwrap_or("")
            .to_string()
    }

    pub fn set_theme(&mut self, slug: &str) {
        if slug.is_empty() || slug == "mango" {
            self.extra.remove("theme");
        } else {
            self.extra
                .insert("theme".into(), Value::String(slug.to_string()));
        }
    }

    pub fn is_favorite(&self, slug: &str) -> bool {
        self.favorites.iter().any(|s| s == slug)
    }

    pub fn toggle_favorite(&mut self, slug: &str) -> bool {
        if let Some(i) = self.favorites.iter().position(|s| s == slug) {
            self.favorites.remove(i);
            false
        } else {
            self.favorites.push(slug.to_string());
            true
        }
    }

    pub fn is_track_favorite(&self, title: &str) -> bool {
        let key = track_key(title);
        !key.is_empty() && self.track_favorites.iter().any(|s| s == &key)
    }

    pub fn toggle_track_favorite(&mut self, title: &str) -> bool {
        let key = track_key(title);
        if key.is_empty() {
            return false;
        }
        if let Some(i) = self.track_favorites.iter().position(|s| s == &key) {
            self.track_favorites.remove(i);
            false
        } else {
            self.track_favorites.push(key);
            true
        }
    }
}

/// Mangoamp config directory, honouring XDG_CONFIG_HOME.
pub fn dir() -> PathBuf {
    if let Ok(xdg) = std::env::var("XDG_CONFIG_HOME") {
        if !xdg.is_empty() {
            return PathBuf::from(xdg).join("mangoamp");
        }
    }
    let home = std::env::var("HOME").unwrap_or_else(|_| ".".into());
    PathBuf::from(home).join(".config").join("mangoamp")
}

pub fn path() -> PathBuf {
    dir().join("config.json")
}

/// Loads the config. A missing or malformed file gives the defaults.
pub fn load() -> Config {
    let p = path();
    let data = match fs::read_to_string(&p) {
        Ok(d) => d,
        Err(_) => return Config::default(),
    };
    let mut cfg: Config = match serde_json::from_str(&data) {
        Ok(c) => c,
        Err(_) => return Config::default(),
    };
    cfg.normalize();
    cfg
}

/// Writes a file atomically, creating the directory when needed.
fn write_atomic(name: &str, data: &str) -> Result<(), String> {
    let dir = dir();
    fs::create_dir_all(&dir).map_err(|e| format!("{}: {e}", dir.display()))?;
    let tmp = dir.join(format!(".{name}-{}.tmp", std::process::id()));
    fs::write(&tmp, data).map_err(|e| format!("{}: {e}", tmp.display()))?;
    let path = dir.join(name);
    if let Err(e) = fs::rename(&tmp, &path) {
        let _ = fs::remove_file(&tmp);
        return Err(format!("{}: {e}", path.display()));
    }
    Ok(())
}

/// Saves the config atomically, creating the directory when needed.
pub fn save(cfg: &Config) -> Result<(), String> {
    let mut cfg = cfg.clone();
    cfg.normalize();
    let mut data = serde_json::to_string_pretty(&cfg).map_err(|e| e.to_string())?;
    data.push('\n');
    write_atomic("config.json", &data)
}

/// One song a station announced, with the RFC 3339 time it started.
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct HistoryEntry {
    #[serde(default)]
    pub title: String,
    #[serde(default)]
    pub at: String,
}

/// Recent songs of every station, newest first. Same file as the TUI:
/// playlist.json next to config.json.
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct History {
    #[serde(default = "history_version")]
    pub version: i32,
    #[serde(default)]
    pub stations: HashMap<String, Vec<HistoryEntry>>,
}

fn history_version() -> i32 {
    1
}

impl Default for History {
    fn default() -> Self {
        History {
            version: 1,
            stations: HashMap::new(),
        }
    }
}

fn history_path() -> PathBuf {
    dir().join("playlist.json")
}

/// Loads the playlist. A missing or malformed file gives an empty history.
pub fn load_history() -> History {
    let data = match fs::read_to_string(history_path()) {
        Ok(d) => d,
        Err(_) => return History::default(),
    };
    let mut h: History = match serde_json::from_str(&data) {
        Ok(h) => h,
        Err(_) => return History::default(),
    };
    h.version = 1;
    for list in h.stations.values_mut() {
        list.truncate(MAX_TRACK_HISTORY);
        list.retain(|e| !e.title.trim().is_empty());
    }
    h
}

impl History {
    /// Songs heard on a station, newest first.
    pub fn tracks(&self, slug: &str) -> &[HistoryEntry] {
        self.stations
            .get(slug)
            .map(|v| v.as_slice())
            .unwrap_or(&[])
    }

    /// Adds a title at the top of a station's list and writes the file.
    /// Repeats of the newest title are ignored, because ICY metadata repeats
    /// until the next song. Returns true when the list changed.
    pub fn add(&mut self, slug: &str, title: &str, at_iso: &str) -> Result<bool, String> {
        let title = title.trim();
        if slug.is_empty() || title.is_empty() {
            return Ok(false);
        }
        let list = self.stations.entry(slug.to_string()).or_default();
        if let Some(first) = list.first() {
            if first.title.eq_ignore_ascii_case(title) {
                return Ok(false);
            }
        }
        list.insert(
            0,
            HistoryEntry {
                title: title.to_string(),
                at: at_iso.to_string(),
            },
        );
        list.truncate(MAX_TRACK_HISTORY);
        self.save()?;
        Ok(true)
    }

    pub fn save(&self) -> Result<(), String> {
        let mut data = serde_json::to_string_pretty(self).map_err(|e| e.to_string())?;
        data.push('\n');
        write_atomic("playlist.json", &data)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn favorites_toggle() {
        let mut c = Config::default();
        assert!(!c.is_favorite("lofi"));
        assert!(c.toggle_favorite("lofi"));
        assert!(c.is_favorite("lofi"));
        assert!(!c.toggle_favorite("lofi"));
        assert!(!c.is_favorite("lofi"));
    }

    #[test]
    fn track_favorites_use_normalized_titles() {
        let mut c = Config::default();
        assert!(c.toggle_track_favorite("  Mango   Sunset "));
        assert!(c.is_track_favorite("mango sunset"));
        assert!(!c.toggle_track_favorite("MANGO SUNSET"));
        assert!(!c.is_track_favorite("mango sunset"));
    }

    #[test]
    fn unknown_fields_survive_a_round_trip() {
        let mut c: Config =
            serde_json::from_str(r#"{"volume": 50, "theme": "nord", "favorites": ["lofi"]}"#)
                .unwrap();
        c.volume = 80;
        let out = serde_json::to_string(&c).unwrap();
        let v: Value = serde_json::from_str(&out).unwrap();
        assert_eq!(v["theme"], "nord");
        assert_eq!(v["volume"], 80);
        assert_eq!(v["favorites"][0], "lofi");
    }

    #[test]
    fn theme_slug_is_shared() {
        let mut c = Config::default();
        c.set_theme("nord");
        assert_eq!(c.theme(), "nord");
        c.set_theme("mango");
        assert_eq!(c.theme(), "");
    }

    #[test]
    fn history_dedupes_and_caps() {
        let mut h = History::default();
        assert!(h.add("lofi", "Song A", "2026-12-18T12:00:00Z").unwrap());
        assert!(!h.add("lofi", "song a", "2026-12-18T12:01:00Z").unwrap());
        assert!(h.add("lofi", "Song B", "2026-12-18T12:02:00Z").unwrap());
        assert_eq!(h.tracks("lofi").len(), 2);
        assert_eq!(h.tracks("lofi")[0].title, "Song B");
        for i in 0..100 {
            h.add("lofi", &format!("Song {i}"), "2026-12-18T12:03:00Z").unwrap();
        }
        assert_eq!(h.tracks("lofi").len(), MAX_TRACK_HISTORY);
    }

    #[test]
    fn volume_is_clamped() {
        let mut c = Config {
            volume: 250,
            ..Config::default()
        };
        c.normalize();
        assert_eq!(c.volume, 100);
    }
}
