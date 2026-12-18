//! Station line-up: the built-in channels embedded in the binary, plus the
//! optional stations.json in the config directory, merged like the TUI does.

use serde::{Deserialize, Serialize};
use std::fs;
use std::path::Path;

pub const DEFAULT_ACCENT: &str = "#FFB347";

/// One always-on radio channel.
#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Station {
    #[serde(default)]
    pub slug: String,
    #[serde(default)]
    pub name: String,
    #[serde(default)]
    pub genre: String,
    #[serde(default)]
    pub tag: String,
    #[serde(default)]
    pub description: String,
    #[serde(default)]
    pub stream: String,
    #[serde(default)]
    pub accent: String,
}

#[derive(Deserialize)]
struct StationFile {
    #[serde(default)]
    stations: Vec<Station>,
}

/// All built-in stations, in the same order as the TUI line-up.
pub fn builtin() -> Vec<Station> {
    serde_json::from_str(include_str!("../data/stations.json"))
        .expect("embedded stations.json is valid")
}

/// Merges custom stations into the built-in line-up. A custom entry with the
/// same slug replaces the built-in one; the rest are appended.
pub fn merge(mut list: Vec<Station>, custom: Vec<Station>) -> Vec<Station> {
    for c in custom {
        match list
            .iter()
            .position(|s| s.slug.eq_ignore_ascii_case(&c.slug))
        {
            Some(i) => list[i] = c,
            None => list.push(c),
        }
    }
    list
}

/// Loads custom stations from path. A missing file is not an error.
pub fn load_file(path: &Path) -> Result<Vec<Station>, String> {
    let data = match fs::read_to_string(path) {
        Ok(d) => d,
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => return Ok(Vec::new()),
        Err(e) => return Err(format!("{}: {e}", path.display())),
    };
    let file: StationFile =
        serde_json::from_str(&data).map_err(|e| format!("{}: {e}", path.display()))?;
    let mut out = Vec::with_capacity(file.stations.len());
    for (i, s) in file.stations.into_iter().enumerate() {
        let st = normalize(s).map_err(|e| format!("station {}: {e}", i + 1))?;
        out.push(st);
    }
    Ok(out)
}

fn slugify(s: &str) -> String {
    let mut out = String::new();
    let mut dash = false;
    for r in s.trim().to_lowercase().chars() {
        match r {
            'a'..='z' | '0'..='9' => {
                out.push(r);
                dash = false;
            }
            ' ' | '_' | '-' => {
                if !dash && !out.is_empty() {
                    out.push('-');
                    dash = true;
                }
            }
            _ => {}
        }
    }
    out.trim_matches('-').to_string()
}

fn normalize(mut s: Station) -> Result<Station, String> {
    s.slug = slugify(&s.slug);
    if s.slug.is_empty() {
        s.slug = slugify(&s.name);
    }
    s.name = s.name.trim().to_string();
    s.genre = s.genre.trim().to_string();
    s.description = s.description.trim().to_string();
    s.tag = s.tag.trim().to_string();
    s.stream = s.stream.trim().to_string();
    s.accent = s.accent.trim().to_string();

    if s.name.is_empty() {
        return Err("missing name".into());
    }
    if s.slug.is_empty() {
        return Err(format!("{}: missing slug", s.name));
    }
    if !(s.stream.starts_with("http://") || s.stream.starts_with("https://"))
        || s.stream.len() <= "https://".len()
    {
        return Err(format!("{}: stream must be an http(s) URL", s.name));
    }
    if s.genre.is_empty() {
        s.genre = "Custom".into();
    }
    if s.description.is_empty() {
        s.description = format!("{} · custom stream", s.name);
    }
    if s.tag.is_empty() {
        let first = s.genre.split_whitespace().next().unwrap_or("custom");
        s.tag = first.to_lowercase();
    }
    s.tag = s.tag.chars().take(8).collect();
    if !s.accent.starts_with('#') {
        s.accent = DEFAULT_ACCENT.into();
    }
    Ok(s)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn builtin_lineup_is_valid() {
        let list = builtin();
        assert_eq!(list.len(), 44);
        assert_eq!(list[0].slug, "lofi");
        for s in &list {
            assert!(!s.name.is_empty(), "station has a name");
            assert!(!s.stream.is_empty(), "{} has a stream", s.slug);
            assert!(s.accent.starts_with('#'), "{} has an accent", s.slug);
        }
    }

    #[test]
    fn custom_station_overrides_and_appends() {
        let custom = vec![
            normalize(Station {
                slug: "".into(),
                name: "My Lofi".into(),
                genre: "".into(),
                tag: "".into(),
                description: "".into(),
                stream: "https://example.com/lofi".into(),
                accent: "".into(),
            })
            .unwrap(),
            normalize(Station {
                slug: "lofi".into(),
                name: "Lofi Custom".into(),
                genre: "Chill".into(),
                tag: "chill".into(),
                description: "".into(),
                stream: "https://example.com/other".into(),
                accent: "#123456".into(),
            })
            .unwrap(),
        ];
        assert_eq!(custom[0].slug, "my-lofi");
        assert_eq!(custom[0].genre, "Custom");
        assert_eq!(custom[0].accent, DEFAULT_ACCENT);
        let merged = merge(builtin(), custom);
        assert_eq!(merged.len(), 45);
        assert_eq!(merged[0].name, "Lofi Custom");
        assert_eq!(merged.last().unwrap().slug, "my-lofi");
    }

    #[test]
    fn bad_stream_is_rejected() {
        let err = normalize(Station {
            slug: "bad".into(),
            name: "Bad".into(),
            genre: "".into(),
            tag: "".into(),
            description: "".into(),
            stream: "ftp://example.com".into(),
            accent: "".into(),
        });
        assert!(err.is_err());
    }
}
