//! Audio process control. Uses the same backends and arguments as the TUI:
//! mpv first, then ffplay and mplayer. For mpv, volume and track title are
//! read and changed over mpv's JSON IPC socket.

use std::io::{Read, Write};
use std::os::unix::net::UnixStream;
use std::os::unix::process::CommandExt;
use std::path::PathBuf;
use std::process::{Child, Command, Stdio};
use std::time::Duration;

pub const BACKENDS: [&str; 3] = ["mpv", "ffplay", "mplayer"];

/// Finds an audio backend on PATH. An explicit preference must exist.
pub fn detect(pref: &str) -> Result<String, String> {
    let pref = pref.trim().to_lowercase();
    if !pref.is_empty() {
        if !BACKENDS.contains(&pref.as_str()) {
            return Err(format!(
                "unknown player \"{pref}\" (use {})",
                BACKENDS.join(", ")
            ));
        }
        if find_in_path(&pref).is_none() {
            return Err(format!("{pref} was not found in PATH"));
        }
        return Ok(pref);
    }
    for name in BACKENDS {
        if find_in_path(name).is_some() {
            return Ok(name.to_string());
        }
    }
    Err("no audio player found; install mpv, ffplay, or mplayer".into())
}

fn find_in_path(name: &str) -> Option<PathBuf> {
    let paths = std::env::var_os("PATH")?;
    std::env::split_paths(&paths)
        .map(|p| p.join(name))
        .find(|p| p.is_file())
}

/// Controls one external audio process at a time.
pub struct Player {
    pub backend: String,
    child: Option<Child>,
    socket: Option<PathBuf>,
    volume: i32,
    paused: bool,
    stream_url: String,
    pub station: Option<String>,
}

impl Player {
    pub fn new(backend: String) -> Self {
        Player {
            backend,
            child: None,
            socket: None,
            volume: 70,
            paused: false,
            stream_url: String::new(),
            station: None,
        }
    }

    pub fn is_playing(&self) -> bool {
        self.child.is_some()
    }

    /// Sets the starting volume without touching any process.
    pub fn volume_hint(&mut self, volume: i32) {
        self.volume = volume.clamp(0, 100);
    }

    pub fn is_paused(&self) -> bool {
        self.paused && self.is_playing()
    }

    /// Pauses the live stream. Only mpv supports pause; the other backends
    /// return false, like the TUI does.
    pub fn pause(&mut self) -> bool {
        if !self.is_playing() || self.paused {
            return self.paused;
        }
        if self.backend != "mpv" {
            return false;
        }
        let Some(socket) = &self.socket else {
            return false;
        };
        let req = "{\"command\":[\"set_property\",\"pause\",true]}\n";
        let ok = ipc(socket, req)
            .and_then(|line| serde_json::from_str::<serde_json::Value>(&line).ok())
            .map(|v| v.get("error").and_then(|e| e.as_str()) == Some("success"))
            .unwrap_or(false);
        if ok {
            self.paused = true;
        }
        ok
    }

    /// Resumes a paused stream.
    pub fn resume(&mut self) -> bool {
        if !self.is_playing() || !self.paused {
            return true;
        }
        if self.backend != "mpv" {
            return false;
        }
        let Some(socket) = &self.socket else {
            return false;
        };
        let req = "{\"command\":[\"set_property\",\"pause\",false]}\n";
        let ok = ipc(socket, req)
            .and_then(|line| serde_json::from_str::<serde_json::Value>(&line).ok())
            .map(|v| v.get("error").and_then(|e| e.as_str()) == Some("success"))
            .unwrap_or(false);
        if ok {
            self.paused = false;
        }
        ok
    }

    pub fn start(&mut self, stream_url: &str, volume: i32, station: &str) -> Result<(), String> {
        self.stop();
        let volume = volume.clamp(0, 100);
        let socket = if self.backend == "mpv" {
            Some(ipc_socket_path())
        } else {
            None
        };
        let args = self.args(stream_url, volume, socket.as_ref().map(|p| p.as_path()));
        let mut cmd = Command::new(&self.backend);
        cmd.args(&args)
            .stdin(Stdio::null())
            .stdout(Stdio::null())
            .stderr(Stdio::null());
        // Ask the kernel to stop the audio process if this GUI dies abruptly
        // (for example SIGTERM or a crash), so no stream is left behind.
        unsafe {
            cmd.pre_exec(|| {
                libc::prctl(libc::PR_SET_PDEATHSIG, libc::SIGTERM);
                Ok(())
            });
        }
        let child = cmd
            .spawn()
            .map_err(|e| format!("start {}: {e}", self.backend))?;
        self.child = Some(child);
        self.socket = socket;
        self.volume = volume;
        self.paused = false;
        self.stream_url = stream_url.to_string();
        self.station = Some(station.to_string());
        Ok(())
    }

    fn args(&self, url: &str, volume: i32, socket: Option<&std::path::Path>) -> Vec<String> {
        match self.backend.as_str() {
            "mplayer" => vec![
                "-really-quiet".into(),
                "-nolirc".into(),
                "-vo".into(),
                "null".into(),
                "-softvol".into(),
                "-softvol-max".into(),
                "100".into(),
                "-volume".into(),
                volume.to_string(),
                url.into(),
            ],
            "ffplay" => vec![
                "-nodisp".into(),
                "-autoexit".into(),
                "-hide_banner".into(),
                "-loglevel".into(),
                "error".into(),
                "-volume".into(),
                volume.to_string(),
                "-window_title".into(),
                "Mangoamp".into(),
                url.into(),
            ],
            _ => {
                let mut args = vec![
                    "--no-video".to_string(),
                    "--no-terminal".to_string(),
                    "--really-quiet".to_string(),
                    "--audio-display=no".to_string(),
                    "--cache=yes".to_string(),
                    "--network-timeout=12".to_string(),
                    format!("--volume={volume}"),
                ];
                if let Some(s) = socket {
                    args.push(format!("--input-ipc-server={}", s.display()));
                }
                args.push(url.into());
                args
            }
        }
    }

    /// Stops the current process, if any.
    pub fn stop(&mut self) {
        if let Some(mut child) = self.child.take() {
            let _ = child.kill();
            let _ = child.wait();
        }
        if let Some(s) = self.socket.take() {
            let _ = std::fs::remove_file(s);
        }
        self.station = None;
        self.paused = false;
    }

    /// Returns true when the player stopped on its own since the last check.
    pub fn check_exited(&mut self) -> bool {
        let exited = match self.child.as_mut() {
            Some(child) => matches!(child.try_wait(), Ok(Some(_)) | Err(_)),
            None => false,
        };
        if exited {
            self.child = None;
            if let Some(s) = self.socket.take() {
                let _ = std::fs::remove_file(s);
            }
            self.station = None;
            self.paused = false;
        }
        exited
    }

    /// Changes the volume. mpv updates live; the other backends restart the
    /// stream at the new volume.
    pub fn set_volume(&mut self, volume: i32, stream_url: Option<&str>, station: Option<&str>) {
        let volume = volume.clamp(0, 100);
        if volume == self.volume {
            return;
        }
        self.volume = volume;
        if !self.is_playing() {
            return;
        }
        if self.backend == "mpv" {
            if let Some(socket) = &self.socket {
                let cmd = format!(
                    "{{\"command\":[\"set_property\",\"volume\",{volume}]}}\n"
                );
                let _ = ipc(socket, &cmd);
            }
        } else if !self.paused {
            if let (Some(url), Some(st)) = (stream_url, station) {
                let _ = self.start(url, volume, st);
            }
        }
    }

    /// Reads the current track title from mpv's media-title, if available.
    pub fn now_playing(&self) -> Option<String> {
        if self.backend != "mpv" {
            return None;
        }
        let socket = self.socket.as_ref()?;
        let req = "{\"command\":[\"get_property\",\"media-title\"]}\n";
        let line = ipc(socket, req)?;
        let v: serde_json::Value = serde_json::from_str(&line).ok()?;
        let title = v.get("data")?.as_str()?.trim().to_string();
        if title.is_empty() {
            return None;
        }
        let st = self.station.as_deref().unwrap_or("");
        if title.eq_ignore_ascii_case(st) || title.starts_with("http") {
            return None;
        }
        // Before the first ICY block mpv reports the URL's last path part
        // as the media title (for example "stream"); ignore that placeholder.
        let base = self
            .stream_url
            .split(['?', '#'])
            .next()
            .unwrap_or("")
            .trim_end_matches('/')
            .rsplit('/')
            .next()
            .unwrap_or("");
        if !base.is_empty() && title.eq_ignore_ascii_case(base) {
            return None;
        }
        Some(title)
    }
}

impl Drop for Player {
    fn drop(&mut self) {
        self.stop();
    }
}

fn ipc_socket_path() -> PathBuf {
    let t = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map(|d| d.as_nanos())
        .unwrap_or(0);
    std::env::temp_dir().join(format!("mangoamp-gui-{}-{t}.sock", std::process::id()))
}

/// Sends one JSON line to mpv and returns the first response line.
fn ipc(socket: &PathBuf, line: &str) -> Option<String> {
    let mut stream = UnixStream::connect(socket).ok()?;
    stream
        .set_read_timeout(Some(Duration::from_millis(250)))
        .ok()?;
    stream
        .set_write_timeout(Some(Duration::from_millis(250)))
        .ok()?;
    stream.write_all(line.as_bytes()).ok()?;
    let mut buf = [0u8; 4096];
    let mut out = String::new();
    // Read until one full JSON line is available.
    for _ in 0..8 {
        match stream.read(&mut buf) {
            Ok(0) => break,
            Ok(n) => {
                out.push_str(&String::from_utf8_lossy(&buf[..n]));
                if out.contains('\n') {
                    break;
                }
            }
            Err(_) => break,
        }
    }
    let first = out.lines().next()?.trim();
    if first.is_empty() {
        None
    } else {
        Some(first.to_string())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn unknown_backend_is_reported() {
        assert!(detect("nope").is_err());
    }

    #[test]
    fn mpv_args_match_the_tui() {
        let p = Player::new("mpv".into());
        let sock = PathBuf::from("/tmp/x.sock");
        let args = p.args("https://example.com/s", 55, Some(&sock));
        assert!(args.contains(&"--no-video".to_string()));
        assert!(args.contains(&"--volume=55".to_string()));
        assert!(args.contains(&"--input-ipc-server=/tmp/x.sock".to_string()));
        assert_eq!(args.last().unwrap(), "https://example.com/s");
    }
}
