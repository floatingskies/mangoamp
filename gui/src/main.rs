//! Mangoamp GTK4 — the desktop window edition of Mangoamp.
//! Rust + GTK4, same stations, config, themes, and audio backends as the TUI.

mod config;
mod player;
mod stations;
mod theme;
mod wallpaper;

use gtk::prelude::*;
use gtk4 as gtk;
use libadwaita as adw;
use std::cell::{Cell, RefCell};
use std::rc::Rc;
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};

use gtk::{
    Align, ApplicationWindow, Box as GtkBox, Button, CssProvider, DrawingArea, HeaderBar, Label,
    ListBox, ListBoxRow, Orientation, Paned, Popover, Scale, ScrolledWindow, SearchEntry,
    SelectionMode, Separator,
};
use stations::Station;

const VERSION: &str = match option_env!("MANGOAMP_VERSION") {
    Some(v) => v,
    None => env!("CARGO_PKG_VERSION"),
};

const NOTICE_LIFETIME: Duration = Duration::from_secs(4);
const META_POLL: Duration = Duration::from_millis(1800);
const TICK_PLAYING_MS: u64 = 80;
const TICK_IDLE_MS: u64 = 480;

const TAGLINES: [&str; 6] = [
    "Ripe radio, always on.",
    "Fresh frequencies, picked daily.",
    "Squeeze the day.",
    "Warm waves for slow hours.",
    "The orchard is on the air.",
    "Mangoes taste better with a soundtrack.",
];

#[derive(Clone, Copy, PartialEq)]
enum Focus {
    Stations,
    Tracks,
}

struct State {
    stations: Vec<Station>,
    /// Station indices shown in the sidebar, after order and search filter.
    shown: Vec<usize>,
    query: String,
    selected: Option<usize>,
    cfg: config::Config,
    theme_idx: usize,
    dark: bool,
    pal: theme::Palette,
    wallpaper: Option<wallpaper::WallpaperPalettes>,
    browser_random: bool,
    browser_order: Vec<usize>,
    sidebar_shown: bool,
    focus: Focus,
    history: config::History,
    playing_slug: Option<String>,
    now_title: Option<String>,
    started_at: Option<Instant>,
    paused_at: Option<Instant>,
    paused_total: Duration,
    frame: i64,
    pause_frame: i64,
    levels: Vec<f64>,
    status_until: Option<Instant>,
}

struct PlayerSlot {
    backend: String,
    player: Option<player::Player>,
    available: bool,
}

impl PlayerSlot {
    fn new(pref: &str, volume: i32) -> PlayerSlot {
        match player::detect(pref) {
            Ok(backend) => {
                let mut p = player::Player::new(backend.clone());
                p.volume_hint(volume);
                PlayerSlot {
                    backend,
                    player: Some(p),
                    available: true,
                }
            }
            Err(_) => PlayerSlot {
                backend: String::new(),
                player: None,
                available: false,
            },
        }
    }
}

struct Ui {
    window: ApplicationWindow,
    provider: CssProvider,
    sidebar: GtkBox,
    list: ListBox,
    vadj: gtk::Adjustment,
    search: SearchEntry,
    browser_info: Label,
    title: Label,
    genre: Label,
    desc: Label,
    air: Label,
    now: Label,
    visualizer: DrawingArea,
    elapsed: Label,
    play_pause: Button,
    stop_btn: Button,
    prev_btn: Button,
    next_btn: Button,
    fav: Button,
    mute_btn: Button,
    volume: Scale,
    volume_label: Label,
    tracks_heading: Label,
    tracks_list: ListBox,
    status: Label,
    help_popover: Popover,
    state: Rc<RefCell<State>>,
    player: Rc<RefCell<PlayerSlot>>,
    backend_err: Option<String>,
    vol_gen: Cell<u64>,
    updating_list: Cell<bool>,
    meta_at: RefCell<Instant>,
    wallpaper_rx: RefCell<Option<std::sync::mpsc::Receiver<Result<wallpaper::WallpaperPalettes, String>>>>,
    wallpaper_loading: Cell<bool>,
    wallpaper_checked: Cell<Instant>,
    wallpaper_announce: Cell<bool>,
    wallpaper_warned: Cell<bool>,
}

fn parse_hex(s: &str) -> (f64, f64, f64) {
    let h = s.trim_start_matches('#');
    if h.len() != 6 {
        return (0.5, 0.5, 0.5);
    }
    let r = u8::from_str_radix(&h[0..2], 16).unwrap_or(128) as f64 / 255.0;
    let g = u8::from_str_radix(&h[2..4], 16).unwrap_or(128) as f64 / 255.0;
    let b = u8::from_str_radix(&h[4..6], 16).unwrap_or(128) as f64 / 255.0;
    (r, g, b)
}

fn accent_hex(accent: &str) -> String {
    let ok = accent.starts_with('#')
        && accent.len() == 7
        && accent[1..].chars().all(|c| c.is_ascii_hexdigit());
    if ok {
        accent.to_string()
    } else {
        stations::DEFAULT_ACCENT.to_string()
    }
}

fn escape_markup(s: &str) -> String {
    s.replace('&', "&amp;")
        .replace('<', "&lt;")
        .replace('>', "&gt;")
}

fn random_index(n: usize) -> usize {
    if n == 0 {
        return 0;
    }
    let nanos = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_nanos())
        .unwrap_or(0);
    (nanos % n as u128) as usize
}

fn shuffle_indices(n: usize) -> Vec<usize> {
    let mut order: Vec<usize> = (0..n).collect();
    if n <= 1 {
        return order;
    }
    let mut seed = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_nanos() as u64)
        .unwrap_or(0x9E3779B97F4A7C15)
        | 1;
    for i in (1..n).rev() {
        seed ^= seed << 13;
        seed ^= seed >> 7;
        seed ^= seed << 17;
        let j = (seed % (i as u64 + 1)) as usize;
        order.swap(i, j);
    }
    order
}

fn format_elapsed(d: Duration) -> String {
    let secs = d.as_secs();
    format!("{:02}:{:02}", secs / 60, secs % 60)
}

fn format_track_time(at: &str) -> String {
    gtk::glib::DateTime::from_iso8601(at, None)
        .ok()
        .and_then(|d| d.format("%H:%M").ok())
        .map(|s| s.to_string())
        .unwrap_or_else(|| "--:--".to_string())
}

fn iso_now() -> String {
    gtk::glib::DateTime::now_local()
        .ok()
        .and_then(|d| d.format_iso8601().ok())
        .map(|s| s.to_string())
        .unwrap_or_default()
}

impl State {
    fn elapsed(&self) -> Option<Duration> {
        let started = self.started_at?;
        let mut d = started.elapsed();
        let mut paused_now = Duration::ZERO;
        if let Some(p) = self.paused_at {
            paused_now = p.elapsed();
        }
        d = d.saturating_sub(self.paused_total);
        d = d.saturating_sub(paused_now);
        Some(d)
    }

    fn station_index(&self, slug: &str) -> Option<usize> {
        self.stations.iter().position(|s| s.slug == slug)
    }

    fn featured_index(&self) -> Option<usize> {
        if let Some(slug) = &self.playing_slug {
            if let Some(i) = self.station_index(slug) {
                return Some(i);
            }
        }
        self.selected
    }

}

impl Ui {
    fn set_status(&self, msg: &str) {
        self.status.set_text(msg);
        self.state.borrow_mut().status_until = Some(Instant::now() + NOTICE_LIFETIME);
    }

    fn idle_line(&self) -> String {
        let st = self.state.borrow();
        let secs = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .map(|d| d.as_secs())
            .unwrap_or(0);
        let tag = TAGLINES[(secs / 12) as usize % TAGLINES.len()];
        let slot = self.player.borrow();
        let backend = if slot.backend.is_empty() {
            "no audio player".to_string()
        } else {
            slot.backend.clone()
        };
        let _ = st;
        format!("{tag} · {backend} · ? keys")
    }

    fn slot_playing(&self) -> bool {
        self.player
            .borrow()
            .player
            .as_ref()
            .map(|p| p.is_playing())
            .unwrap_or(false)
    }

    fn slot_paused(&self) -> bool {
        self.player
            .borrow()
            .player
            .as_ref()
            .map(|p| p.is_paused())
            .unwrap_or(false)
    }

    /// Reloads the full stylesheet for the current theme and light/dark mode.
    fn apply_theme(self: &Rc<Self>) {
        let (slug, dark, wall) = {
            let st = self.state.borrow();
            (
                theme::themes()[st.theme_idx].slug.to_string(),
                st.dark,
                st.wallpaper.clone(),
            )
        };
        let pal = if slug == theme::WALLPAPER_SLUG {
            match wall {
                Some(w) => w.for_dark(dark),
                None => theme::palette(&slug, dark),
            }
        } else {
            theme::palette(&slug, dark)
        };
        self.provider.load_from_data(&theme::css(&pal));
        self.state.borrow_mut().pal = pal;
        self.visualizer.queue_draw();
    }

    fn wallpaper_active(&self) -> bool {
        theme::themes()[self.state.borrow().theme_idx].slug == theme::WALLPAPER_SLUG
    }

    /// Reads the desktop wallpaper off the UI thread and applies its palette
    /// when the wallpaper theme is active.
    fn refresh_wallpaper(self: &Rc<Self>, announce: bool) {
        if announce {
            self.wallpaper_announce.set(true);
        }
        if self.wallpaper_loading.replace(true) {
            return;
        }
        let (tx, rx) = std::sync::mpsc::channel();
        *self.wallpaper_rx.borrow_mut() = Some(rx);
        std::thread::spawn(move || {
            let _ = tx.send(wallpaper::load());
        });
        let ui_c = self.clone();
        gtk::glib::timeout_add_local(Duration::from_millis(100), move || {
            let result = {
                let mut slot = ui_c.wallpaper_rx.borrow_mut();
                let Some(rx) = slot.as_ref() else {
                    return gtk::glib::ControlFlow::Break;
                };
                match rx.try_recv() {
                    Ok(r) => {
                        *slot = None;
                        Some(r)
                    }
                    Err(std::sync::mpsc::TryRecvError::Empty) => None,
                    Err(std::sync::mpsc::TryRecvError::Disconnected) => {
                        *slot = None;
                        Some(Err("wallpaper loader stopped".to_string()))
                    }
                }
            };
            let Some(result) = result else {
                return gtk::glib::ControlFlow::Continue;
            };
            ui_c.wallpaper_loading.set(false);
            let announce = ui_c.wallpaper_announce.replace(false);
            match result {
                Ok(w) => {
                    let changed = ui_c
                        .state
                        .borrow()
                        .wallpaper
                        .as_ref()
                        .map(|old| old.key != w.key)
                        .unwrap_or(true);
                    let active = ui_c.wallpaper_active();
                    let dark = ui_c.state.borrow().dark;
                    ui_c.state.borrow_mut().wallpaper = Some(w.clone());
                    if active && changed {
                        ui_c.apply_theme();
                    }
                    if announce || (active && changed && !w.cached) {
                        let mode = if dark { "dark" } else { "light" };
                        ui_c.set_status(&format!("Wallpaper · {} · {mode} mode", w.source));
                    }
                }
                Err(e) => {
                    if announce || !ui_c.wallpaper_warned.replace(true) {
                        if e.starts_with("no wallpaper found") {
                            ui_c.set_status(
                                "Wallpaper not found · set MANGOAMP_WALLPAPER=/path/to/image",
                            );
                        } else {
                            ui_c.set_status(&format!("Wallpaper: {e}"));
                        }
                    }
                }
            }
            gtk::glib::ControlFlow::Break
        });
    }

    fn cycle_theme(self: &Rc<Self>, dir: i32) {
        let count = theme::themes().len() as i32;
        let slug;
        {
            let mut st = self.state.borrow_mut();
            st.theme_idx = ((st.theme_idx as i32 + dir + count) % count) as usize;
            slug = theme::themes()[st.theme_idx].slug.to_string();
            st.cfg.set_theme(&slug);
        }
        let cfg = self.state.borrow().cfg.clone();
        if let Err(e) = config::save(&cfg) {
            self.set_status(&format!("config: {e}"));
        }
        self.apply_theme();
        if slug == theme::WALLPAPER_SLUG {
            self.wallpaper_checked.set(Instant::now());
            self.refresh_wallpaper(true);
        }
        let (name, dark) = {
            let st = self.state.borrow();
            (st.pal.name.clone(), st.dark)
        };
        let mode = if dark { "dark" } else { "light" };
        self.set_status(&format!("Theme · {name} · {mode} mode"));
    }

    fn toggle_sidebar(self: &Rc<Self>) {
        let shown = {
            let mut st = self.state.borrow_mut();
            st.sidebar_shown = !st.sidebar_shown;
            st.sidebar_shown
        };
        self.sidebar.set_visible(shown);
        if shown {
            if self.state.borrow().focus == Focus::Stations {
                self.list.grab_focus();
            }
            self.set_status("Music browser shown");
        } else {
            self.state.borrow_mut().focus = Focus::Tracks;
            self.tracks_list.grab_focus();
            self.set_status("Music browser hidden");
        }
    }

    fn ordered_station_indices(st: &mut State) -> Vec<usize> {
        let n = st.stations.len();
        if st.browser_random {
            let valid = st.browser_order.len() == n
                && {
                    let mut seen = vec![false; n];
                    let mut ok = true;
                    for &i in &st.browser_order {
                        if i >= n || seen[i] {
                            ok = false;
                            break;
                        }
                        seen[i] = true;
                    }
                    ok
                };
            if !valid {
                st.browser_order = shuffle_indices(n);
            }
            st.browser_order.clone()
        } else {
            let mut order: Vec<usize> = (0..n).collect();
            order.sort_by(|&a, &b| {
                let sa = &st.stations[a];
                let sb = &st.stations[b];
                sa.genre
                    .to_lowercase()
                    .cmp(&sb.genre.to_lowercase())
                    .then_with(|| sa.name.to_lowercase().cmp(&sb.name.to_lowercase()))
                    .then_with(|| sa.slug.cmp(&sb.slug))
            });
            order
        }
    }

    fn rebuild_list(self: &Rc<Self>) {
        while let Some(child) = self.list.first_child() {
            self.list.remove(&child);
        }
        let mut st = self.state.borrow_mut();
        let order = Self::ordered_station_indices(&mut st);
        let q = st.query.trim().to_lowercase();
        let selected = st.selected;
        let playing_slug = st.playing_slug.clone();
        let mut shown: Vec<usize> = Vec::new();
        let mut rows: Vec<(usize, ListBoxRow)> = Vec::new();
        for i in order {
            let s = &st.stations[i];
            let hay = format!(
                "{} {} {} {} {}",
                s.name, s.genre, s.tag, s.description, s.slug
            )
            .to_lowercase();
            if !q.is_empty() && !hay.contains(&q) {
                continue;
            }
            let favorite = st.cfg.is_favorite(&s.slug);
            let playing = playing_slug.as_deref() == Some(s.slug.as_str());
            let row = station_row(s, favorite, playing);
            shown.push(i);
            rows.push((i, row));
        }
        let count = shown.len();
        let random = st.browser_random;
        st.shown = shown;
        drop(st);

        self.browser_info.set_text(&format!(
            "MUSIC · {} · {count}",
            if random { "random" } else { "organized" }
        ));

        self.updating_list.set(true);
        let mut selected_row: Option<ListBoxRow> = None;
        for (i, row) in &rows {
            self.list.append(row);
            if Some(*i) == selected {
                selected_row = Some(row.clone());
            }
        }
        if self.state.borrow().shown.is_empty() {
            let empty = ListBoxRow::new();
            let l = Label::new(Some("No stations match your search."));
            l.add_css_class("muted");
            l.set_margin_top(18);
            l.set_margin_bottom(18);
            empty.set_child(Some(&l));
            empty.set_selectable(false);
            empty.set_activatable(false);
            self.list.append(&empty);
        }
        if let Some(row) = selected_row {
            self.list.select_row(Some(&row));
        }
        self.updating_list.set(false);
        self.scroll_selected_into_view();
    }

    fn scroll_to_pos(&self, pos: usize) {
        let adj = &self.vadj;
        let page = adj.page_size();
        let upper = adj.upper();
        if page <= 0.0 {
            return;
        }
        let row_h = 58.0;
        let top = pos as f64 * row_h;
        let bottom = top + row_h;
        let cur = adj.value();
        let max = (upper - page).max(0.0);
        if top < cur + 4.0 {
            adj.set_value((top - 4.0).clamp(0.0, max));
        } else if bottom > cur + page - 4.0 {
            adj.set_value((bottom - page + 8.0).clamp(0.0, max));
        }
    }

    fn scroll_selected_into_view(&self) {
        let pos = {
            let st = self.state.borrow();
            st.selected
                .and_then(|sel| st.shown.iter().position(|&i| i == sel))
        };
        if let Some(pos) = pos {
            self.scroll_to_pos(pos);
        }
    }

    fn select_station_row(self: &Rc<Self>, idx: usize) {
        let pos = {
            let st = self.state.borrow();
            st.shown.iter().position(|&i| i == idx)
        };
        if let Some(pos) = pos {
            if let Some(row) = self.list.row_at_index(pos as i32) {
                let focus_stations = self.state.borrow().focus == Focus::Stations;
                self.list.select_row(Some(&row));
                if focus_stations {
                    row.grab_focus();
                }
                self.scroll_to_pos(pos);
                return;
            }
        }
        // Not shown (for example when the station comes from --station):
        // refresh details directly.
        self.state.borrow_mut().selected = Some(idx);
        self.update_details();
        self.rebuild_tracks();
    }

    fn update_details(self: &Rc<Self>) {
        let (featured, selected_idx, fav, playing, paused) = {
            let st = self.state.borrow();
            (
                st.featured_index(),
                st.selected,
                st.selected
                    .map(|i| st.cfg.is_favorite(&st.stations[i].slug))
                    .unwrap_or(false),
                st.playing_slug.is_some(),
                st.paused_at.is_some(),
            )
        };
        if let Some(i) = featured {
            let s = {
                let st = self.state.borrow();
                st.stations[i].clone()
            };
            self.title.set_text(&s.name);
            self.genre.set_text(&s.genre);
            self.desc.set_text(&s.description);
            self.window.set_title(Some(&format!("{} · Mangoamp", s.name)));
        } else {
            self.title.set_text("Pick a station");
            self.genre.set_text("");
            self.desc
                .set_text("Choose a channel on the left to start listening.");
            self.window.set_title(Some("Mangoamp"));
        }
        if selected_idx.is_some() {
            self.fav.set_sensitive(true);
            self.fav
                .set_label(if fav { "★ Favorite" } else { "☆ Favorite" });
        } else {
            self.fav.set_sensitive(false);
            self.fav.set_label("☆ Favorite");
        }
        if playing {
            if paused {
                self.air.set_text("❚❚ PAUSED");
                self.air.remove_css_class("live");
                self.air.add_css_class("standby");
            } else {
                self.air.set_text("● ON AIR");
                self.air.add_css_class("live");
                self.air.remove_css_class("standby");
            }
        } else {
            self.air.set_text("○ STANDBY");
            self.air.remove_css_class("live");
            self.air.add_css_class("standby");
        }
    }

    fn update_transport(self: &Rc<Self>) {
        let playing = self.slot_playing();
        let paused = self.slot_paused();
        if playing && paused {
            self.play_pause.set_label("▶ Resume");
        } else if playing {
            self.play_pause.set_label("❚❚ Pause");
        } else {
            self.play_pause.set_label("▶ Play");
        }
        self.stop_btn.set_sensitive(playing);
        let muted = self.state.borrow().cfg.muted;
        self.mute_btn.set_label(if muted { "Muted" } else { "Mute" });
        self.update_volume_label();
        self.update_now_label();
        self.update_details();
        self.visualizer.queue_draw();
    }

    fn update_volume_label(&self) {
        let st = self.state.borrow();
        if st.cfg.muted {
            self.volume_label.set_text("MUTE");
        } else {
            self.volume_label.set_text(&format!("{}%", st.cfg.volume));
        }
    }

    fn update_now_label(self: &Rc<Self>) {
        let (playing, paused, title) = {
            let st = self.state.borrow();
            (
                st.playing_slug.is_some(),
                st.paused_at.is_some(),
                st.now_title.clone(),
            )
        };
        if !playing {
            self.now.set_text("");
            return;
        }
        let prefix = if paused { "❚❚" } else { "♪" };
        match title {
            Some(t) if !t.trim().is_empty() => self.now.set_text(&format!("{prefix} {t}")),
            _ => self
                .now
                .set_text(&format!("{prefix} Live radio · waiting for the song title…")),
        }
    }

    fn rebuild_tracks(self: &Rc<Self>) {
        while let Some(child) = self.tracks_list.first_child() {
            self.tracks_list.remove(&child);
        }
        let featured = {
            let st = self.state.borrow();
            st.featured_index()
        };
        let Some(idx) = featured else {
            self.tracks_heading.set_text("RECENT TRACKS");
            return;
        };
        let (slug, name, tracks, favs) = {
            let st = self.state.borrow();
            let s = &st.stations[idx];
            let tracks = st.history.tracks(&s.slug).to_vec();
            let favs: Vec<bool> = tracks
                .iter()
                .map(|e| st.cfg.is_track_favorite(&e.title))
                .collect();
            (s.slug.clone(), s.name.clone(), tracks, favs)
        };
        let _ = slug;
        self.tracks_heading
            .set_text(&format!("RECENT TRACKS · {} ({})", name, tracks.len()));
        if tracks.is_empty() {
            let row = ListBoxRow::new();
            let l = Label::new(Some(
                "No songs heard yet — tune in and the titles will land here.",
            ));
            l.add_css_class("muted");
            l.set_xalign(0.0);
            l.set_wrap(true);
            l.set_margin_top(8);
            l.set_margin_bottom(8);
            l.set_margin_start(4);
            row.set_child(Some(&l));
            row.set_selectable(false);
            row.set_activatable(false);
            self.tracks_list.append(&row);
            return;
        }
        for (entry, fav) in tracks.iter().zip(favs.iter()) {
            let row = track_row(&entry.title, &format_track_time(&entry.at), *fav);
            row.set_widget_name(&entry.title);
            self.wire_track_star(&row, &entry.title);
            self.tracks_list.append(&row);
        }
    }

    fn toggle_track_favorite(self: &Rc<Self>, title: &str) {
        let now_fav = {
            let mut st = self.state.borrow_mut();
            st.cfg.toggle_track_favorite(title)
        };
        let cfg = self.state.borrow().cfg.clone();
        if let Err(e) = config::save(&cfg) {
            self.set_status(&format!("config: {e}"));
        }
        self.rebuild_tracks();
        if now_fav {
            self.set_status(&format!("Picked {title}"));
        } else {
            self.set_status(&format!("Unpicked {title}"));
        }
    }

    fn current_stream(&self) -> Option<(String, String)> {
        let st = self.state.borrow();
        let slug = st.playing_slug.as_ref()?;
        let i = st.station_index(slug)?;
        let s = &st.stations[i];
        Some((s.stream.clone(), s.name.clone()))
    }

    fn effective_volume(&self) -> i32 {
        let st = self.state.borrow();
        if st.cfg.muted {
            0
        } else {
            st.cfg.volume
        }
    }

    fn play_station(self: &Rc<Self>, idx: usize) {
        let (url, name, slug, vol) = {
            let mut st = self.state.borrow_mut();
            if idx >= st.stations.len() {
                return;
            }
            let s = st.stations[idx].clone();
            st.selected = Some(idx);
            st.cfg.last_station = s.slug.clone();
            st.playing_slug = Some(s.slug.clone());
            st.started_at = Some(Instant::now());
            st.paused_at = None;
            st.paused_total = Duration::ZERO;
            st.now_title = None;
            st.pause_frame = st.frame;
            let vol = if st.cfg.muted { 0 } else { st.cfg.volume };
            (s.stream, s.name, s.slug, vol)
        };
        let cfg = self.state.borrow().cfg.clone();
        if let Err(e) = config::save(&cfg) {
            self.set_status(&format!("config: {e}"));
        }
        let mut slot = self.player.borrow_mut();
        if !slot.available {
            drop(slot);
            let msg = self
                .backend_err
                .clone()
                .unwrap_or_else(|| "no audio player found; install mpv, ffplay, or mplayer".into());
            self.stop_playback_inner();
            self.set_status(&msg);
            return;
        }
        let result = slot
            .player
            .as_mut()
            .expect("available player")
            .start(&url, vol, &name);
        match result {
            Ok(()) => {
                drop(slot);
                self.set_status(&format!(
                    "On air · {name} · {}% volume",
                    self.effective_volume()
                ));
            }
            Err(e) => {
                drop(slot);
                self.stop_playback_inner();
                self.set_status(&e);
                return;
            }
        }
        let _ = slug;
        self.select_station_row(idx);
        self.update_transport();
        self.rebuild_tracks();
    }

    fn stop_playback_inner(&self) {
        if let Some(p) = self.player.borrow_mut().player.as_mut() {
            p.stop();
        }
        let mut st = self.state.borrow_mut();
        st.playing_slug = None;
        st.started_at = None;
        st.paused_at = None;
        st.paused_total = Duration::ZERO;
        st.now_title = None;
    }

    fn stop_playback(self: &Rc<Self>) {
        let was = self.slot_playing() || self.state.borrow().playing_slug.is_some();
        self.stop_playback_inner();
        self.elapsed.set_text("--:--");
        if was {
            self.set_status("Off the air · pick another ripe channel");
        }
        self.update_transport();
        self.rebuild_tracks();
    }

    fn playing_index(&self) -> Option<usize> {
        let st = self.state.borrow();
        st.playing_slug.as_ref().and_then(|s| st.station_index(s))
    }

    fn restart_current(self: &Rc<Self>, idx: usize) {
        let (url, name, vol) = {
            let st = self.state.borrow();
            if idx >= st.stations.len() {
                return;
            }
            let s = &st.stations[idx];
            (
                s.stream.clone(),
                s.name.clone(),
                if st.cfg.muted { 0 } else { st.cfg.volume },
            )
        };
        if let Some(p) = self.player.borrow_mut().player.as_mut() {
            let _ = p.start(&url, vol, &name);
        }
        let mut st = self.state.borrow_mut();
        st.playing_slug = Some(st.stations[idx].slug.clone());
        if st.started_at.is_none() {
            st.started_at = Some(Instant::now());
        }
        st.paused_at = None;
        st.pause_frame = st.frame;
    }

    fn toggle_play_pause(self: &Rc<Self>) {
        if !self.slot_playing() {
            let idx = {
                let st = self.state.borrow();
                st.selected
                    .or_else(|| {
                        if st.cfg.last_station.is_empty() {
                            None
                        } else {
                            st.station_index(&st.cfg.last_station)
                        }
                    })
                    .or(if st.stations.is_empty() { None } else { Some(0) })
            };
            if let Some(i) = idx {
                self.play_station(i);
            }
            return;
        }
        if self.slot_paused() {
            let ok = self
                .player
                .borrow_mut()
                .player
                .as_mut()
                .map(|p| p.resume())
                .unwrap_or(false);
            if ok {
                {
                    let mut st = self.state.borrow_mut();
                    if let Some(p) = st.paused_at.take() {
                        st.paused_total += p.elapsed();
                    }
                }
                self.set_status("Back on the air");
                self.update_transport();
                self.rebuild_tracks();
            } else if let Some(i) = self.playing_index() {
                self.restart_current(i);
                self.set_status("Back on the air");
                self.update_transport();
            } else {
                self.stop_playback();
            }
            return;
        }
        let ok = self
            .player
            .borrow_mut()
            .player
            .as_mut()
            .map(|p| p.pause())
            .unwrap_or(false);
        if ok {
            {
                let mut st = self.state.borrow_mut();
                st.paused_at = Some(Instant::now());
                st.pause_frame = st.frame;
            }
            self.set_status("Paused · space to resume");
            self.update_transport();
            self.rebuild_tracks();
        } else {
            self.stop_playback();
            self.set_status("Pause is unavailable with this audio player");
        }
    }

    fn activate_station(self: &Rc<Self>, idx: usize) {
        let playing_same = {
            let st = self.state.borrow();
            let slug = &st.stations[idx].slug;
            st.playing_slug.as_deref() == Some(slug.as_str()) && st.playing_slug.is_some()
        };
        if playing_same && self.slot_playing() {
            self.toggle_play_pause();
        } else {
            self.play_station(idx);
        }
    }

    fn toggle_favorite(self: &Rc<Self>) {
        let Some(idx) = self.state.borrow().selected else {
            return;
        };
        let (slug, name) = {
            let st = self.state.borrow();
            let s = &st.stations[idx];
            (s.slug.clone(), s.name.clone())
        };
        let now_fav = {
            let mut st = self.state.borrow_mut();
            st.cfg.toggle_favorite(&slug)
        };
        let cfg = self.state.borrow().cfg.clone();
        if let Err(e) = config::save(&cfg) {
            self.set_status(&format!("config: {e}"));
        }
        self.state.borrow_mut().focus = Focus::Stations;
        self.update_details();
        self.rebuild_list();
        if now_fav {
            self.set_status(&format!("Picked {name}"));
        } else {
            self.set_status(&format!("Unpicked {name}"));
        }
        self.rebuild_tracks();
    }

    fn toggle_track_favorite_selected(self: &Rc<Self>) {
        let title = self
            .tracks_list
            .selected_row()
            .map(|r| r.widget_name().to_string())
            .filter(|s| !s.is_empty());
        if let Some(t) = title {
            self.toggle_track_favorite(&t);
        }
    }

    fn set_volume(self: &Rc<Self>, value: i32, from_slider: bool) {
        let v = value.clamp(0, 100);
        let (changed, was_muted) = {
            let mut st = self.state.borrow_mut();
            let was_muted = st.cfg.muted;
            let changed = st.cfg.volume != v || (from_slider && was_muted);
            st.cfg.volume = v;
            if from_slider {
                st.cfg.muted = false;
            }
            (changed, was_muted)
        };
        if !changed {
            self.update_volume_label();
            return;
        }
        let eff = self.effective_volume();
        if let Some((url, name)) = self.current_stream() {
            if let Some(p) = self.player.borrow_mut().player.as_mut() {
                p.set_volume(eff, Some(&url), Some(&name));
            }
        }
        self.update_volume_label();
        if from_slider && was_muted {
            self.set_status(&format!("Volume {v}% · unmuted"));
        } else if self.slot_playing() {
            self.set_status(&format!("Volume {v}%"));
        }
        self.update_transport();
        // Save after the slider rests for a moment.
        let gen = self.vol_gen.get().wrapping_add(1);
        self.vol_gen.set(gen);
        let ui = self.clone();
        gtk::glib::timeout_add_local_once(Duration::from_millis(450), move || {
            if ui.vol_gen.get() == gen {
                let cfg = ui.state.borrow().cfg.clone();
                if let Err(e) = config::save(&cfg) {
                    ui.set_status(&format!("config: {e}"));
                }
            }
        });
    }

    fn toggle_mute(self: &Rc<Self>) {
        let muted = {
            let mut st = self.state.borrow_mut();
            st.cfg.muted = !st.cfg.muted;
            st.cfg.muted
        };
        let cfg = self.state.borrow().cfg.clone();
        if let Err(e) = config::save(&cfg) {
            self.set_status(&format!("config: {e}"));
        }
        let eff = self.effective_volume();
        if let Some((url, name)) = self.current_stream() {
            if let Some(p) = self.player.borrow_mut().player.as_mut() {
                p.set_volume(eff, Some(&url), Some(&name));
            }
        }
        if muted {
            self.set_status("Muted");
        } else {
            let v = self.state.borrow().cfg.volume;
            self.set_status(&format!("Volume {v}%"));
        }
        self.update_transport();
    }

    fn random_station(self: &Rc<Self>) {
        let pool = {
            let st = self.state.borrow();
            if st.shown.is_empty() {
                (0..st.stations.len()).collect::<Vec<_>>()
            } else {
                st.shown.clone()
            }
        };
        let current = self.playing_index();
        let mut candidates: Vec<usize> = pool
            .iter()
            .copied()
            .filter(|&i| Some(i) != current)
            .collect();
        if candidates.is_empty() {
            candidates = pool;
        }
        if candidates.is_empty() {
            return;
        }
        let next = candidates[random_index(candidates.len())];
        let name = {
            let st = self.state.borrow();
            st.stations[next].name.clone()
        };
        self.play_station(next);
        self.set_status(&format!("Surprise · {name}"));
    }

    fn step_station(self: &Rc<Self>, delta: i32) {
        let (len, pos, playing) = {
            let st = self.state.borrow();
            let len = st.shown.len();
            if len == 0 {
                return;
            }
            let pos = st
                .selected
                .and_then(|sel| st.shown.iter().position(|&i| i == sel))
                .unwrap_or(0) as i32;
            (len, pos, st.playing_slug.is_some())
        };
        let next_pos = ((pos + delta + len as i32) % len as i32) as usize;
        let idx = self.state.borrow().shown[next_pos];
        self.state.borrow_mut().selected = Some(idx);
        self.scroll_to_pos(next_pos);
        if let Some(row) = self.list.row_at_index(next_pos as i32) {
            self.updating_list.set(true);
            self.list.select_row(Some(&row));
            self.updating_list.set(false);
            if self.state.borrow().focus == Focus::Stations {
                row.grab_focus();
            }
        }
        if playing {
            self.play_station(idx);
        } else {
            self.update_details();
            self.rebuild_tracks();
        }
    }

    fn quick_tune(self: &Rc<Self>, n: usize) {
        let idx = {
            let st = self.state.borrow();
            if n < 1 || n > st.shown.len() {
                return;
            }
            st.shown[n - 1]
        };
        self.play_station(idx);
    }

    fn move_focus_selection(self: &Rc<Self>, delta: i32) {
        match self.state.borrow().focus {
            Focus::Stations => {
                let (len, pos) = {
                    let st = self.state.borrow();
                    let len = st.shown.len();
                    let pos = st
                        .selected
                        .and_then(|sel| st.shown.iter().position(|&i| i == sel))
                        .unwrap_or(0) as i32;
                    (len, pos)
                };
                if len == 0 {
                    return;
                }
                let np = (pos + delta).clamp(0, len as i32 - 1) as usize;
                let idx = self.state.borrow().shown[np];
                self.state.borrow_mut().selected = Some(idx);
                self.scroll_to_pos(np);
                if let Some(row) = self.list.row_at_index(np as i32) {
                    self.updating_list.set(true);
                    self.list.select_row(Some(&row));
                    self.updating_list.set(false);
                    if self.state.borrow().focus == Focus::Stations {
                        row.grab_focus();
                    }
                }
                self.update_details();
                self.rebuild_tracks();
            }
            Focus::Tracks => {
                let count = self.tracks_list.observe_children().n_items();
                if count == 0 {
                    return;
                }
                let cur = self
                    .tracks_list
                    .selected_row()
                    .map(|r| r.index())
                    .unwrap_or(0);
                let np = (cur + delta).clamp(0, count as i32 - 1);
                if let Some(row) = self.tracks_list.row_at_index(np) {
                    self.tracks_list.select_row(Some(&row));
                    row.grab_focus();
                }
            }
        }
    }

    fn focus_edge(self: &Rc<Self>, end: bool) {
        match self.state.borrow().focus {
            Focus::Stations => {
                let len = self.state.borrow().shown.len();
                if len == 0 {
                    return;
                }
                let pos = if end { len - 1 } else { 0 };
                let idx = self.state.borrow().shown[pos];
                self.state.borrow_mut().selected = Some(idx);
                self.scroll_to_pos(pos);
                if let Some(row) = self.list.row_at_index(pos as i32) {
                    self.updating_list.set(true);
                    self.list.select_row(Some(&row));
                    self.updating_list.set(false);
                    row.grab_focus();
                }
                self.update_details();
                self.rebuild_tracks();
            }
            Focus::Tracks => {
                let count = self.tracks_list.observe_children().n_items();
                if count == 0 {
                    return;
                }
                let pos = if end { count as i32 - 1 } else { 0 };
                if let Some(row) = self.tracks_list.row_at_index(pos) {
                    self.tracks_list.select_row(Some(&row));
                    row.grab_focus();
                }
            }
        }
    }

    fn cycle_focus(self: &Rc<Self>, dir: i32) {
        let next = match (self.state.borrow().focus, dir >= 0) {
            (Focus::Stations, true) => Focus::Tracks,
            (Focus::Stations, false) => Focus::Tracks,
            (Focus::Tracks, true) => Focus::Stations,
            (Focus::Tracks, false) => Focus::Stations,
        };
        // Respect a hidden sidebar: focus the only visible pane.
        let next = if next == Focus::Stations && !self.state.borrow().sidebar_shown {
            Focus::Tracks
        } else {
            next
        };
        self.state.borrow_mut().focus = next;
        match next {
            Focus::Stations => {
                self.list.grab_focus();
                if let Some(sel) = self.state.borrow().selected {
                    self.select_station_row(sel);
                }
                self.set_status("Pane · music browser");
            }
            Focus::Tracks => {
                self.tracks_list.grab_focus();
                self.set_status("Pane · recent tracks");
            }
        }
    }

    fn toggle_browser_order(self: &Rc<Self>) {
        let selected_slug = {
            let st = self.state.borrow();
            st.selected.map(|i| st.stations[i].slug.clone())
        };
        let random = {
            let mut st = self.state.borrow_mut();
            st.browser_random = !st.browser_random;
            st.browser_order = if st.browser_random {
                shuffle_indices(st.stations.len())
            } else {
                Vec::new()
            };
            st.browser_random
        };
        if let Some(slug) = selected_slug {
            let idx = self.state.borrow().station_index(&slug);
            if let Some(i) = idx {
                self.state.borrow_mut().selected = Some(i);
            }
        }
        self.rebuild_list();
        if random {
            self.set_status("Music browser · random order");
        } else {
            self.set_status("Music browser · organized list");
        }
    }

    fn show_help(&self) {
        self.help_popover.popup();
    }

    fn tick(self: &Rc<Self>) {
        {
            let mut st = self.state.borrow_mut();
            st.frame += 1;
        }
        // Wallpaper changes are picked up every 30 seconds, as in the TUI.
        if self.wallpaper_active()
            && !self.wallpaper_loading.get()
            && self.wallpaper_checked.get().elapsed() >= Duration::from_secs(30)
        {
            self.wallpaper_checked.set(Instant::now());
            self.refresh_wallpaper(false);
        }
        // Elapsed clock.
        let elapsed = self.state.borrow().elapsed();
        self.elapsed
            .set_text(&elapsed.map(format_elapsed).unwrap_or_else(|| "--:--".into()));

        // Notice expiry returns to the rotating tagline.
        let expired = {
            let st = self.state.borrow();
            st.status_until.map(|t| Instant::now() >= t).unwrap_or(false)
        };
        if expired {
            self.state.borrow_mut().status_until = None;
            let line = self.idle_line();
            self.status.set_text(&line);
        }

        // Poll the stream: exit detection and now-playing title.
        let mut stop_changed = false;
        let mut title_update: Option<Option<String>> = None;
        let mut exited = false;
        {
            let mut slot = self.player.borrow_mut();
            if let Some(p) = slot.player.as_mut() {
                if p.is_playing() {
                    if p.check_exited() {
                        exited = true;
                    } else {
                        let now = Instant::now();
                        let mut last = self.meta_at.borrow_mut();
                        if now.duration_since(*last) >= META_POLL {
                            *last = now;
                            let t = p.now_playing();
                            drop(last);
                            let prev = self.state.borrow().now_title.clone();
                            if t != prev {
                                title_update = Some(t);
                            }
                        }
                    }
                }
            }
        }
        if exited {
            let was_playing = self.state.borrow().playing_slug.is_some();
            self.stop_playback_inner();
            if was_playing {
                self.set_status("The stream ended · pick another ripe channel");
                stop_changed = true;
            }
            self.elapsed.set_text("--:--");
            self.update_transport();
            self.rebuild_tracks();
        } else if let Some(new_title) = title_update {
            let (slug, changed) = {
                let mut st = self.state.borrow_mut();
                st.now_title = new_title.clone();
                let slug = st.playing_slug.clone();
                let mut changed = false;
                if let (Some(slug), Some(title)) = (&slug, &new_title) {
                    if !title.trim().is_empty() {
                        match st.history.add(slug, title, &iso_now()) {
                            Ok(added) => changed = added,
                            Err(e) => {
                                drop(st);
                                self.set_status(&format!("playlist: {e}"));
                                return;
                            }
                        }
                    }
                }
                (slug, changed)
            };
            let _ = slug;
            if changed {
                self.rebuild_tracks();
            }
            self.update_now_label();
        }

        if stop_changed {
            self.rebuild_tracks();
        }
        self.visualizer.queue_draw();
    }
}

fn draw_visualizer(cr: &gtk::cairo::Context, width: i32, height: i32, st: &mut State) {
    let w = width as f64;
    let h = height as f64;
    if w <= 0.0 || h <= 0.0 {
        return;
    }
    let playing = st.playing_slug.is_some();
    let paused = st.paused_at.is_some();
    let station_idx = st
        .featured_index()
        .unwrap_or(0) as f64;
    let seed = (station_idx + 1.0) * 0.83;
    let frame = if paused { st.pause_frame } else { st.frame };

    let pad_x = 6.0;
    let pad_y = 8.0;
    let bar_w = 5.0;
    let gap = 2.5;
    let n = ((((w - 2.0 * pad_x + gap) / (bar_w + gap)).floor()) as usize).clamp(8, 140);

    // Same shape as the TUI spectrum: symmetric around the middle.
    let mut targets = vec![0.0f64; n];
    if !playing {
        for (i, v) in targets.iter_mut().enumerate() {
            *v = 0.03 + 0.04 * (1.0 + (i as f64 * 0.7 + seed).sin()) / 2.0;
        }
    } else {
        let t = frame as f64 * 0.08;
        let half = (n as f64 - 1.0) / 2.0;
        let fade = if paused { 0.2 } else { 1.0 };
        for (i, out) in targets.iter_mut().enumerate() {
            let d = if half > 0.0 {
                (i as f64 - half).abs() / half
            } else {
                0.0
            };
            let env = (d * std::f64::consts::FRAC_PI_2).cos().powf(0.9);
            let mut v = 0.44
                + 0.24 * (t * 1.9 + i as f64 * 0.42 + seed).sin()
                + 0.16 * (t * 3.4 - i as f64 * 0.23 + seed * 2.2).sin()
                + 0.09 * (t * 5.7 + i as f64 * 0.11).sin();
            let beat = (-((t % 1.6) * 3.4)).exp() * 0.14;
            v = (v + beat) * (0.35 + 0.65 * env) * fade;
            *out = v.clamp(0.0, 1.0);
        }
    }
    if st.levels.len() != n {
        st.levels = vec![0.0; n];
    }
    for i in 0..n {
        let cur = st.levels[i];
        let dst = targets[i];
        let rate = if dst < cur { 0.14 } else { 0.38 };
        let mut next = cur + (dst - cur) * rate;
        if next < 0.01 {
            next = 0.0;
        }
        st.levels[i] = next.clamp(0.0, 1.0);
    }

    let pal = &st.pal;
    let viz: Vec<(f64, f64, f64)> = pal.viz.iter().map(|s| parse_hex(s)).collect();
    let bg = parse_hex(&pal.bg);
    let total_w = n as f64 * bar_w + (n as f64 - 1.0) * gap;
    let start_x = ((w - total_w) / 2.0).max(pad_x);
    let base_y = h - pad_y;
    let max_h = (h - 2.0 * pad_y).max(4.0);

    // Faint baseline.
    let (br, bgc, bb) = parse_hex(&pal.border);
    cr.set_source_rgba(br, bgc, bb, 0.35);
    cr.set_line_width(1.0);
    cr.move_to(pad_x, base_y + 0.5);
    cr.line_to(w - pad_x, base_y + 0.5);
    let _ = cr.stroke();

    for i in 0..n {
        let lvl = st.levels[i];
        let bh = (lvl * max_h).max(2.5);
        let x = start_x + i as f64 * (bar_w + gap);
        let y = base_y - bh;

        // Colour gradient by height: green at the bottom to mango at the top.
        let pos = (1.0 - lvl.clamp(0.0, 1.0)) * (viz.len() as f64 - 1.0);
        let idx = pos.floor() as usize;
        let frac = pos - idx as f64;
        let c0 = viz[idx.min(viz.len() - 1)];
        let c1 = viz[(idx + 1).min(viz.len() - 1)];
        let mut color = (
            c0.0 + (c1.0 - c0.0) * frac,
            c0.1 + (c1.1 - c0.1) * frac,
            c0.2 + (c1.2 - c0.2) * frac,
        );
        if !playing {
            // Dim standby wave, still visible on both light and dark surfaces.
            color = (
                color.0 * 0.45 + bg.0 * 0.55,
                color.1 * 0.45 + bg.1 * 0.55,
                color.2 * 0.45 + bg.2 * 0.55,
            );
        }
        rounded_rect(cr, x, y, bar_w, bh, bar_w / 2.0);
        cr.set_source_rgb(color.0, color.1, color.2);
        let _ = cr.fill();
    }
}

fn rounded_rect(cr: &gtk::cairo::Context, x: f64, y: f64, w: f64, h: f64, r: f64) {
    let r = r.min(w / 2.0).min(h / 2.0);
    let pi = std::f64::consts::PI;
    cr.new_sub_path();
    cr.arc(x + w - r, y + r, r, -pi / 2.0, 0.0);
    cr.arc(x + w - r, y + h - r, r, 0.0, pi / 2.0);
    cr.arc(x + r, y + h - r, r, pi / 2.0, pi);
    cr.arc(x + r, y + r, r, pi, 3.0 * pi / 2.0);
    cr.close_path();
}

fn station_row(s: &Station, favorite: bool, playing: bool) -> ListBoxRow {
    let row = ListBoxRow::new();
    row.set_widget_name(&s.slug);
    let hbox = GtkBox::new(Orientation::Horizontal, 10);
    hbox.set_halign(Align::Fill);

    let dot = Label::new(None);
    dot.add_css_class("accent-dot");
    dot.set_valign(Align::Center);
    let hex = accent_hex(&s.accent);
    dot.set_markup(&format!(
        "<span foreground=\"{}\">●</span>",
        escape_markup(&hex)
    ));
    hbox.append(&dot);

    let text = GtkBox::new(Orientation::Vertical, 1);
    text.set_hexpand(true);
    let name = Label::new(Some(&s.name));
    name.add_css_class("row-name");
    name.set_xalign(0.0);
    name.set_ellipsize(gtk::pango::EllipsizeMode::End);
    let genre = Label::new(Some(&s.genre));
    genre.add_css_class("row-genre");
    genre.set_xalign(0.0);
    genre.set_ellipsize(gtk::pango::EllipsizeMode::End);
    text.append(&name);
    text.append(&genre);
    hbox.append(&text);

    if playing {
        let on = Label::new(Some("♪"));
        on.add_css_class("live");
        on.set_valign(Align::Center);
        hbox.append(&on);
    }
    if favorite {
        let star = Label::new(Some("★"));
        star.add_css_class("star");
        star.set_valign(Align::Center);
        hbox.append(&star);
    }
    row.set_child(Some(&hbox));
    row.set_tooltip_text(Some(&s.description));
    row
}

fn track_row(title: &str, time: &str, favorite: bool) -> ListBoxRow {
    let row = ListBoxRow::new();
    let hbox = GtkBox::new(Orientation::Horizontal, 8);
    hbox.add_css_class("track-row");
    let label = Label::new(Some(title));
    label.add_css_class("track-title");
    label.set_xalign(0.0);
    label.set_hexpand(true);
    label.set_ellipsize(gtk::pango::EllipsizeMode::End);
    label.set_tooltip_text(Some(title));
    hbox.append(&label);
    let t = Label::new(Some(time));
    t.add_css_class("track-time");
    t.set_valign(Align::Center);
    hbox.append(&t);
    let star = Button::with_label(if favorite { "★" } else { "☆" });
    star.add_css_class("track-star");
    if favorite {
        star.add_css_class("star");
    }
    star.set_tooltip_text(Some("Pick or unpick this song (f)"));
    star.set_valign(Align::Center);
    hbox.append(&star);
    row.set_child(Some(&hbox));
    row
}

struct Args {
    version: bool,
    help: bool,
    station: Option<String>,
    play: bool,
    player: String,
}

fn parse_args() -> Args {
    let mut args = Args {
        version: false,
        help: false,
        station: None,
        play: false,
        player: String::new(),
    };
    let mut it = std::env::args().skip(1);
    while let Some(a) = it.next() {
        match a.as_str() {
            "--version" | "-V" => args.version = true,
            "--help" | "-h" => args.help = true,
            "--play" => args.play = true,
            "--station" => {
                if let Some(v) = it.next() {
                    args.station = Some(v);
                }
            }
            "--player" => {
                if let Some(v) = it.next() {
                    args.player = v;
                }
            }
            _ if a.starts_with("--station=") => {
                args.station = Some(a["--station=".len()..].to_string());
            }
            _ if a.starts_with("--player=") => {
                args.player = a["--player=".len()..].to_string();
            }
            _ if a.starts_with('-') => {}
            _ => {
                args.station = Some(a);
                args.play = true;
            }
        }
    }
    args
}

fn usage() -> &'static str {
    "mangoamp-gui — Mangoamp desktop radio (Rust + GTK4)

Usage:
  mangoamp-gui [station]          open and tune in to a station
  mangoamp-gui --station <name>   select a station (slug, name, or number)
  mangoamp-gui --play             start playing as soon as the window opens
  mangoamp-gui --player <name>    audio backend: mpv, ffplay, or mplayer
  mangoamp-gui --version          print the version and exit
  mangoamp-gui --help             show this help

Environment:
  MANGOAMP_PLAYER                 audio backend
  MANGOAMP_VERSION                version reported by --version (build time)

The window follows the desktop's light or dark colour scheme. Keys match the
TUI: space, s, f, m, r, [ ], 1-9, /, b, o, t/T, tab, j/k, g/G, ?.
"
}

fn resolve_station(list: &[Station], arg: &str) -> Option<usize> {
    let arg = arg.trim();
    if arg.is_empty() {
        return None;
    }
    if let Some(i) = list.iter().position(|s| s.slug.eq_ignore_ascii_case(arg)) {
        return Some(i);
    }
    if let Ok(n) = arg.parse::<usize>() {
        if n >= 1 && n <= list.len() {
            return Some(n - 1);
        }
    }
    if let Some(i) = list
        .iter()
        .position(|s| s.name.eq_ignore_ascii_case(arg))
    {
        return Some(i);
    }
    let needle = arg.to_lowercase();
    list.iter()
        .position(|s| s.name.to_lowercase().contains(&needle))
}

fn load_lineup() -> (Vec<Station>, Option<String>) {
    let base = stations::builtin();
    let dir = config::dir();
    match stations::load_file(&dir.join("stations.json")) {
        Ok(custom) if !custom.is_empty() => (stations::merge(base, custom), None),
        Ok(_) => (base, None),
        Err(e) => (base, Some(format!("stations.json: {e}"))),
    }
}

fn build_help_popover() -> Popover {
    let pop = Popover::new();
    let bx = GtkBox::new(Orientation::Vertical, 4);
    bx.set_margin_top(12);
    bx.set_margin_bottom(12);
    bx.set_margin_start(14);
    bx.set_margin_end(14);
    let heading = Label::new(Some("KEYS"));
    heading.add_css_class("section-title");
    heading.set_xalign(0.0);
    bx.append(&heading);
    let keys = [
        ("space / enter", "play, pause, resume"),
        ("s", "stop the stream"),
        ("j k / arrows", "move in the focused pane"),
        ("g / G", "first / last row"),
        ("tab", "switch between stations and recent tracks"),
        ("b", "show or hide the music browser"),
        ("o", "organized list or random station order"),
        ("f", "favorite a station, or pick a song in tracks"),
        ("- / +", "volume down or up by 5"),
        ("m", "mute or unmute"),
        ("r", "surprise me with a random station"),
        ("[ / ]", "previous / next station"),
        ("1-9", "tune the nth visible station"),
        ("t / T", "next / previous colour theme"),
        ("/", "find a station"),
        ("?", "this key sheet"),
    ];
    for (k, v) in keys {
        let row = GtkBox::new(Orientation::Horizontal, 10);
        let key = Label::new(Some(k));
        key.add_css_class("row-name");
        key.set_width_chars(14);
        key.set_xalign(0.0);
        let desc = Label::new(Some(v));
        desc.add_css_class("muted");
        desc.set_xalign(0.0);
        row.append(&key);
        row.append(&desc);
        bx.append(&row);
    }
    pop.set_child(Some(&bx));
    pop
}

fn build_ui(
    app: &adw::Application,
    args: &Args,
    lineup: Vec<Station>,
    custom_notice: Option<String>,
) -> Rc<Ui> {
    let cfg = config::load();
    let dark = adw::StyleManager::default().is_dark();
    let theme_idx = theme::theme_index(&cfg.theme()).unwrap_or(0);
    let theme_slug = theme::themes()[theme_idx].slug;
    let initial_wallpaper = if theme_slug == theme::WALLPAPER_SLUG {
        wallpaper::cached()
    } else {
        None
    };
    let pal = match &initial_wallpaper {
        Some(w) => w.for_dark(dark),
        None => theme::palette(theme_slug, dark),
    };

    let pref = if args.player.is_empty() {
        std::env::var("MANGOAMP_PLAYER").unwrap_or_default()
    } else {
        args.player.clone()
    };
    let initial_slug = args
        .station
        .as_deref()
        .and_then(|a| resolve_station(&lineup, a).map(|i| lineup[i].slug.clone()))
        .or_else(|| {
            if cfg.last_station.is_empty() {
                None
            } else {
                Some(cfg.last_station.clone())
            }
        });
    let initial_idx = initial_slug
        .as_deref()
        .and_then(|slug| lineup.iter().position(|s| s.slug == slug))
        .or(if lineup.is_empty() { None } else { Some(0) });

    let volume = cfg.volume;
    let slot = PlayerSlot::new(&pref, if cfg.muted { 0 } else { volume });
    let backend_err = if slot.available {
        None
    } else {
        Some(player::detect(&pref).err().unwrap_or_default())
    };

    let history = config::load_history();

    let state = Rc::new(RefCell::new(State {
        stations: lineup,
        shown: Vec::new(),
        query: String::new(),
        selected: initial_idx,
        cfg,
        theme_idx,
        dark,
        pal,
        wallpaper: initial_wallpaper,
        browser_random: false,
        browser_order: Vec::new(),
        sidebar_shown: true,
        focus: Focus::Stations,
        history,
        playing_slug: None,
        now_title: None,
        started_at: None,
        paused_at: None,
        paused_total: Duration::ZERO,
        frame: 0,
        pause_frame: 0,
        levels: Vec::new(),
        status_until: None,
    }));

    let provider = CssProvider::new();
    if let Some(display) = gtk::gdk::Display::default() {
        gtk::style_context_add_provider_for_display(
            &display,
            &provider,
            gtk::STYLE_PROVIDER_PRIORITY_APPLICATION,
        );
    }

    // A plain GTK4 window: AdwApplicationWindow rejects a custom titlebar,
    // and the app only needs the Adwaita style manager for light/dark mode.
    let window = ApplicationWindow::builder()
        .application(app)
        .title("Mangoamp")
        .icon_name("mangoamp")
        .default_width(1060)
        .default_height(740)
        .build();

    let header_title = Label::new(Some("🥭 Mangoamp"));
    let header = HeaderBar::new();
    header.set_title_widget(Some(&header_title));

    let ver_label = Label::new(Some(&format!("v{VERSION}")));
    ver_label.add_css_class("muted");
    header.pack_start(&ver_label);

    let help_btn = Button::with_label("?");
    help_btn.set_tooltip_text(Some("Keys (?)"));
    let theme_btn = Button::with_label("Theme");
    theme_btn.set_tooltip_text(Some("Cycle colour theme (t / T)"));
    let side_btn = Button::with_label("☰");
    side_btn.set_tooltip_text(Some("Show or hide the music browser (b)"));
    header.pack_end(&help_btn);
    header.pack_end(&theme_btn);
    header.pack_end(&side_btn);
    window.set_titlebar(Some(&header));

    let root = GtkBox::new(Orientation::Vertical, 0);
    window.set_child(Some(&root));

    let paned = Paned::new(Orientation::Horizontal);
    paned.set_vexpand(true);
    paned.set_hexpand(true);
    paned.set_position(316);
    paned.set_shrink_start_child(false);
    paned.set_resize_start_child(false);
    root.append(&paned);

    // Left pane: music browser with search and station list.
    let sidebar = GtkBox::new(Orientation::Vertical, 8);
    sidebar.add_css_class("pane-left");
    sidebar.set_size_request(290, -1);
    sidebar.set_margin_top(10);
    sidebar.set_margin_bottom(10);
    sidebar.set_margin_start(10);
    sidebar.set_margin_end(8);

    let search = SearchEntry::new();
    search.set_placeholder_text(Some("Search stations… (/ to focus)"));
    sidebar.append(&search);

    let browser_info = Label::new(Some("MUSIC · organized"));
    browser_info.add_css_class("section-title");
    browser_info.set_xalign(0.0);
    browser_info.set_margin_start(2);
    sidebar.append(&browser_info);

    let scroller = ScrolledWindow::new();
    scroller.set_vexpand(true);
    scroller.set_hexpand(true);
    scroller.set_policy(gtk::PolicyType::Never, gtk::PolicyType::Automatic);
    let vadj = scroller.vadjustment();
    let list = ListBox::new();
    list.set_selection_mode(SelectionMode::Single);
    list.set_activate_on_single_click(true);
    scroller.set_child(Some(&list));
    sidebar.append(&scroller);

    // Right pane: station details, visualizer, transport, recent tracks.
    let right = GtkBox::new(Orientation::Vertical, 8);
    right.add_css_class("pane-right");
    right.set_hexpand(true);
    right.set_vexpand(true);
    right.set_margin_top(18);
    right.set_margin_bottom(16);
    right.set_margin_start(24);
    right.set_margin_end(24);

    let top = GtkBox::new(Orientation::Horizontal, 14);
    let emoji = Label::new(Some("🥭"));
    emoji.add_css_class("mango-emoji");
    emoji.set_valign(Align::Start);
    top.append(&emoji);
    let head_text = GtkBox::new(Orientation::Vertical, 2);
    head_text.set_hexpand(true);
    let title = Label::new(Some("Pick a station"));
    title.add_css_class("station-title");
    title.set_xalign(0.0);
    title.set_wrap(true);
    head_text.append(&title);
    let genre = Label::new(None);
    genre.add_css_class("genre");
    genre.set_xalign(0.0);
    head_text.append(&genre);
    let desc = Label::new(None);
    desc.add_css_class("description");
    desc.set_xalign(0.0);
    desc.set_wrap(true);
    desc.set_max_width_chars(64);
    head_text.append(&desc);
    top.append(&head_text);
    let air = Label::new(Some("○ STANDBY"));
    air.add_css_class("standby");
    air.set_valign(Align::Start);
    top.append(&air);
    right.append(&top);

    let now = Label::new(None);
    now.add_css_class("now");
    now.set_xalign(0.0);
    now.set_wrap(true);
    now.set_max_width_chars(70);
    right.append(&now);

    let visualizer = DrawingArea::new();
    visualizer.add_css_class("visualizer");
    visualizer.set_height_request(96);
    visualizer.set_hexpand(true);
    right.append(&visualizer);

    let controls = GtkBox::new(Orientation::Horizontal, 8);
    controls.set_valign(Align::Center);
    let prev_btn = Button::with_label("◀◀");
    prev_btn.add_css_class("transport");
    prev_btn.set_tooltip_text(Some("Previous station ([)"));
    let play_pause = Button::with_label("▶ Play");
    play_pause.add_css_class("play");
    play_pause.set_tooltip_text(Some("Play or pause (space)"));
    let stop_btn = Button::with_label("■");
    stop_btn.add_css_class("transport");
    stop_btn.set_tooltip_text(Some("Stop the stream (s)"));
    let next_btn = Button::with_label("▶▶");
    next_btn.add_css_class("transport");
    next_btn.set_tooltip_text(Some("Next station (])"));
    controls.append(&prev_btn);
    controls.append(&play_pause);
    controls.append(&stop_btn);
    controls.append(&next_btn);

    let elapsed = Label::new(Some("--:--"));
    elapsed.add_css_class("muted");
    elapsed.set_margin_start(6);
    controls.append(&elapsed);

    let ctrl_spacer = GtkBox::new(Orientation::Horizontal, 0);
    ctrl_spacer.set_hexpand(true);
    controls.append(&ctrl_spacer);

    let fav = Button::with_label("☆ Favorite");
    fav.add_css_class("fav");
    fav.set_tooltip_text(Some("Favorite the selected station (f)"));
    controls.append(&fav);

    let mute_btn = Button::with_label("Mute");
    mute_btn.add_css_class("mute");
    mute_btn.set_tooltip_text(Some("Mute or unmute (m)"));
    controls.append(&mute_btn);

    let volume = Scale::with_range(Orientation::Horizontal, 0.0, 100.0, 1.0);
    volume.set_draw_value(false);
    volume.set_size_request(150, -1);
    volume.set_value(volume_value(&state.borrow().cfg));
    volume.set_tooltip_text(Some("Volume (0-100) · - and + keys"));
    controls.append(&volume);
    let volume_label = Label::new(Some(""));
    volume_label.add_css_class("muted");
    volume_label.set_width_chars(5);
    controls.append(&volume_label);
    right.append(&controls);

    right.append(&Separator::new(Orientation::Horizontal));

    let tracks_heading = Label::new(Some("RECENT TRACKS"));
    tracks_heading.add_css_class("section-title");
    tracks_heading.set_xalign(0.0);
    right.append(&tracks_heading);

    let tracks_scroll = ScrolledWindow::new();
    tracks_scroll.set_vexpand(true);
    tracks_scroll.set_hexpand(true);
    tracks_scroll.set_min_content_height(150);
    tracks_scroll.set_policy(gtk::PolicyType::Never, gtk::PolicyType::Automatic);
    let tracks_list = ListBox::new();
    tracks_list.set_selection_mode(SelectionMode::Single);
    tracks_list.set_activate_on_single_click(true);
    tracks_scroll.set_child(Some(&tracks_list));
    right.append(&tracks_scroll);

    paned.set_start_child(Some(&sidebar));
    paned.set_end_child(Some(&right));

    let status = Label::new(None);
    status.add_css_class("status");
    status.set_xalign(0.0);
    root.append(&status);

    let help_popover = build_help_popover();

    let ui = Rc::new(Ui {
        window,
        provider,
        sidebar,
        list,
        vadj,
        search,
        browser_info,
        title,
        genre,
        desc,
        air,
        now,
        visualizer,
        elapsed,
        play_pause,
        stop_btn,
        prev_btn,
        next_btn,
        fav,
        mute_btn,
        volume,
        volume_label,
        tracks_heading,
        tracks_list,
        status,
        help_popover,
        state,
        player: Rc::new(RefCell::new(slot)),
        backend_err,
        vol_gen: Cell::new(0),
        updating_list: Cell::new(false),
        meta_at: RefCell::new(Instant::now() - META_POLL),
        wallpaper_rx: RefCell::new(None),
        wallpaper_loading: Cell::new(false),
        wallpaper_checked: Cell::new(Instant::now()),
        wallpaper_announce: Cell::new(false),
        wallpaper_warned: Cell::new(false),
    });

    ui.apply_theme();
    if ui.wallpaper_active() {
        ui.refresh_wallpaper(false);
    }

    // Follow desktop light/dark switches.
    {
        let ui_c = ui.clone();
        adw::StyleManager::default().connect_dark_notify(move |sm| {
            ui_c.state.borrow_mut().dark = sm.is_dark();
            ui_c.apply_theme();
            let mode = if sm.is_dark() { "dark" } else { "light" };
            ui_c.set_status(&format!("Desktop switched to {mode} mode"));
        });
    }

    // Visualizer painting reads the live state.
    {
        let state_rc = ui.state.clone();
        ui.visualizer
            .set_draw_func(move |_, cr, w, h| {
                let mut st = state_rc.borrow_mut();
                draw_visualizer(cr, w, h, &mut st);
            });
    }

    // Search filter.
    {
        let ui_c = ui.clone();
        ui.search.clone().connect_search_changed(move |entry| {
            ui_c.state.borrow_mut().query = entry.text().to_string();
            ui_c.rebuild_list();
        });
    }

    // Selection in the station list updates the details and tracks header.
    {
        let ui_c = ui.clone();
        ui.list.connect_row_selected(move |_, row| {
            if ui_c.updating_list.get() {
                return;
            }
            let Some(row) = row else { return };
            let idx = row.index();
            if idx < 0 {
                return;
            }
            let target = {
                let st = ui_c.state.borrow();
                st.shown.get(idx as usize).copied()
            };
            if let Some(t) = target {
                ui_c.state.borrow_mut().selected = Some(t);
                ui_c.update_details();
                ui_c.rebuild_tracks();
            }
        });
    }

    // Tuning in from the station list.
    {
        let ui_c = ui.clone();
        ui.list.connect_row_activated(move |_, row| {
            let row_index = row.index();
            if row_index < 0 {
                return;
            }
            let target = {
                let st = ui_c.state.borrow();
                st.shown.get(row_index as usize).copied()
            };
            if let Some(idx) = target {
                ui_c.activate_station(idx);
            }
        });
    }

    // Recent tracks: row activation and per-row star buttons.
    {
        let ui_c = ui.clone();
        ui.tracks_list.connect_row_activated(move |_, _| {
            ui_c.set_status("Live radio · this list is what already played");
        });
    }

    // Transport buttons.
    {
        let ui_c = ui.clone();
        ui.play_pause
            .connect_clicked(move |_| ui_c.toggle_play_pause());
    }
    {
        let ui_c = ui.clone();
        ui.stop_btn.connect_clicked(move |_| ui_c.stop_playback());
    }
    {
        let ui_c = ui.clone();
        ui.prev_btn.connect_clicked(move |_| ui_c.step_station(-1));
    }
    {
        let ui_c = ui.clone();
        ui.next_btn.connect_clicked(move |_| ui_c.step_station(1));
    }
    {
        let ui_c = ui.clone();
        ui.fav.connect_clicked(move |_| ui_c.toggle_favorite());
    }
    {
        let ui_c = ui.clone();
        ui.mute_btn.connect_clicked(move |_| ui_c.toggle_mute());
    }
    {
        let ui_c = ui.clone();
        ui.volume.connect_value_changed(move |scale| {
            let v = scale.value().round() as i32;
            ui_c.set_volume(v, true);
        });
    }

    // Header buttons.
    {
        let ui_c = ui.clone();
        theme_btn.connect_clicked(move |_| ui_c.cycle_theme(1));
    }
    {
        let ui_c = ui.clone();
        help_btn.connect_clicked(move |_| ui_c.show_help());
    }
    {
        let ui_c = ui.clone();
        side_btn.connect_clicked(move |_| ui_c.toggle_sidebar());
    }

    // Keyboard shortcuts, matching the TUI.
    install_keys(&ui);

    // Stop audio when the window closes.
    {
        let player = ui.player.clone();
        ui.window.connect_close_request(move |_| {
            if let Some(p) = player.borrow_mut().player.as_mut() {
                p.stop();
            }
            gtk::glib::Propagation::Proceed
        });
    }

    // First paint of the window contents.
    ui.update_details();
    ui.rebuild_list();
    ui.rebuild_tracks();
    ui.update_transport();
    if let Some(sel) = ui.state.borrow().selected {
        ui.select_station_row(sel);
    }

    if let Some(e) = ui.backend_err.clone() {
        ui.set_status(&e);
    } else {
        let line = ui.idle_line();
        ui.status.set_text(&line);
        ui.state.borrow_mut().status_until = None;
    }
    if let Some(n) = custom_notice {
        ui.set_status(&n);
    }

    ui.window.present();
    schedule_tick(ui.clone());

    // After layout, make sure the selected station is visible in the list.
    {
        let ui_c = ui.clone();
        gtk::glib::timeout_add_local_once(Duration::from_millis(120), move || {
            ui_c.scroll_selected_into_view();
        });
    }

    if args.play || args.station.is_some() {
        if let Some(idx) = initial_idx {
            ui.play_station(idx);
        }
    }

    ui
}

fn volume_value(cfg: &config::Config) -> f64 {
    cfg.volume as f64
}

fn schedule_tick(ui: Rc<Ui>) {
    let delay = if ui.state.borrow().playing_slug.is_some() && !ui.slot_paused() {
        TICK_PLAYING_MS
    } else {
        TICK_IDLE_MS
    };
    gtk::glib::timeout_add_local_once(Duration::from_millis(delay), move || {
        ui.tick();
        schedule_tick(ui.clone());
    });
}

fn install_keys(ui: &Rc<Ui>) {
    let controller = gtk::EventControllerKey::new();
    controller.set_propagation_phase(gtk::PropagationPhase::Bubble);
    let ui_c = ui.clone();
    controller.connect_key_pressed(move |_, key, _code, _mods| {
        let name = key.name().map(|s| s.to_string()).unwrap_or_default();
        let k = name.as_str();
        let editing = ui_c.search.has_focus();
        if editing {
            if k == "Escape" {
                ui_c.search.set_text("");
                ui_c.list.grab_focus();
                ui_c.state.borrow_mut().focus = Focus::Stations;
                return gtk::glib::Propagation::Stop;
            }
            // Let the search field receive all typing.
            return gtk::glib::Propagation::Proceed;
        }
        let mut handled = true;
        match k {
            "space" => ui_c.toggle_play_pause(),
            "Return" | "KP_Enter" => match ui_c.state.borrow().focus {
                Focus::Stations => {
                    if let Some(idx) = ui_c.state.borrow().selected {
                        ui_c.activate_station(idx);
                    }
                }
                Focus::Tracks => ui_c.toggle_track_favorite_selected(),
            },
            "s" => ui_c.stop_playback(),
            "/" => {
                ui_c.search.grab_focus();
                ui_c.set_status("Find a station · type to filter, Esc to clear");
            }
            "Escape" => {}
            "f" => match ui_c.state.borrow().focus {
                Focus::Tracks => ui_c.toggle_track_favorite_selected(),
                Focus::Stations => ui_c.toggle_favorite(),
            },
            "-" | "_" | "minus" | "KP_Subtract" => {
                let v = ui_c.state.borrow().cfg.volume - 5;
                ui_c.set_volume(v, false);
            }
            "+" | "=" | "plus" | "KP_Add" => {
                let v = ui_c.state.borrow().cfg.volume + 5;
                ui_c.set_volume(v, false);
            }
            "m" => ui_c.toggle_mute(),
            "r" => ui_c.random_station(),
            "]" | "n" | "greater" => ui_c.step_station(1),
            "[" | "p" | "less" => ui_c.step_station(-1),
            "t" => ui_c.cycle_theme(1),
            "T" => ui_c.cycle_theme(-1),
            "b" => ui_c.toggle_sidebar(),
            "o" => ui_c.toggle_browser_order(),
            "?" => ui_c.show_help(),
            "Tab" | "ISO_Left_Tab" => ui_c.cycle_focus(if k == "Tab" { 1 } else { -1 }),
            "j" | "Down" | "KP_Down" => ui_c.move_focus_selection(1),
            "k" | "Up" | "KP_Up" => ui_c.move_focus_selection(-1),
            "g" | "Home" | "KP_Home" => ui_c.focus_edge(false),
            "G" | "End" | "KP_End" => ui_c.focus_edge(true),
            _ => {
                if let Some(ch) = key.to_unicode() {
                    if ('1'..='9').contains(&ch) {
                        ui_c.quick_tune(ch.to_digit(10).unwrap_or(1) as usize);
                    } else {
                        handled = false;
                    }
                } else {
                    handled = false;
                }
            }
        }
        if handled {
            gtk::glib::Propagation::Stop
        } else {
            gtk::glib::Propagation::Proceed
        }
    });
    ui.window.add_controller(controller);
}

fn main() {
    let args = parse_args();
    if args.version {
        println!("mangoamp-gui {VERSION}");
        return;
    }
    if args.help {
        print!("{}", usage());
        return;
    }

    let (lineup, notice) = load_lineup();

    gtk::glib::set_prgname(Some("mangoamp-gui"));
    gtk::glib::set_application_name("Mangoamp");

    let app = adw::Application::builder()
        .application_id("io.github.floatingskies.Mangoamp")
        .build();

    let args = Rc::new(args);
    let lineup = Rc::new(RefCell::new(Some(lineup)));
    let notice = Rc::new(RefCell::new(notice));
    let started = Rc::new(Cell::new(false));

    app.connect_activate(move |app| {
        if started.replace(true) {
            return;
        }
        // Let GTK find the bundled icons when running from the source tree
        // or unpacked release archive, as well as the installed hicolor theme.
        gtk::Window::set_default_icon_name("mangoamp");
        if let Some(display) = gtk::gdk::Display::default() {
            let icon_theme = gtk::IconTheme::for_display(&display);
            let dev_assets = std::path::Path::new(env!("CARGO_MANIFEST_DIR")).join("assets");
            if dev_assets.is_dir() {
                icon_theme.add_search_path(&dev_assets);
            }
            if let Ok(exe) = std::env::current_exe() {
                if let Some(dir) = exe.parent() {
                    let loose = dir.join("icons");
                    if loose.is_dir() {
                        icon_theme.add_search_path(&loose);
                    }
                }
            }
        }
        let list = lineup.borrow_mut().take().unwrap_or_default();
        let n = notice.borrow_mut().take();
        build_ui(app, &args, list, n);
    });

    // Our flags are parsed above, so GApplication only sees argv[0].
    // Otherwise GTK rejects options such as --station as unknown.
    let prog = std::env::args()
        .next()
        .unwrap_or_else(|| "mangoamp-gui".to_string());
    let code = app.run_with_args(&[prog]);
    if code != gtk::glib::ExitCode::SUCCESS {
        std::process::exit(1);
    }
}

// Keep the tracks star buttons connected when rows are built.
impl Ui {
    fn wire_track_star(self: &Rc<Self>, row: &ListBoxRow, title: &str) {
        if let Some(hbox) = row.child().and_then(|c| c.downcast::<GtkBox>().ok()) {
            let mut child = hbox.first_child();
            while let Some(w) = child {
                if let Ok(btn) = w.clone().downcast::<Button>() {
                    let ui_c = self.clone();
                    let title = title.to_string();
                    btn.connect_clicked(move |_| ui_c.toggle_track_favorite(&title));
                }
                child = w.next_sibling();
            }
        }
    }
}
