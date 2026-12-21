#!/bin/sh
# Mangoamp installer — ripe radio for the terminal.
#
#   curl -fsSL https://raw.githubusercontent.com/floatingskies/mangoamp/main/install.sh | sh
#
# Environment:
#   MANGOAMP_VERSION      pin a release tag (e.g. v0.6.0)
#   MANGOAMP_EDITION      tui (terminal) or gui (desktop window, Go + DemiGlass);
#                         when unset, an interactive run asks which one to install.
#
# Without MANGOAMP_VERSION the installer follows the GitHub release marked
# "latest". Tag v* releases set that marker, so a stable v0.6.0 wins over the
# moving development pre-release. If the lookup fails it uses FALLBACK_VERSION
# below, which is the same stable release.
#   MANGOAMP_INSTALL_DIR  where to put the binary (default: ~/.local/bin)
#
# The script only downloads a prebuilt release and drops one binary in place.
# It never needs root unless you point MANGOAMP_INSTALL_DIR at a system path.
set -eu

REPO="floatingskies/mangoamp"
BIN="mangoamp"
# Used only when the "latest" lookup fails, so the installer still gets v0.6.0.
FALLBACK_VERSION="v0.6.0"

say() { printf '%s\n' "$*"; }
err() { printf 'mangoamp: %s\n' "$*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

# audio_hint prints the native package command for this distribution.
audio_hint() {
	for pm in pacman dnf apt-get zypper apk xbps-install brew pkg; do
		have "$pm" || continue
		case "$pm" in
			pacman) echo "sudo pacman -S mpv" ;;
			dnf) echo "sudo dnf install mpv" ;;
			apt-get) echo "sudo apt install mpv" ;;
			zypper) echo "sudo zypper install mpv" ;;
			apk) echo "sudo apk add mpv" ;;
			xbps-install) echo "sudo xbps-install -S mpv" ;;
			brew) echo "brew install mpv" ;;
			pkg) echo "sudo pkg install mpv" ;;
		esac
		return 0
	done
	return 1
}

# --- platform ---------------------------------------------------------------
os="$(uname -s 2>/dev/null || echo unknown)"
case "$os" in
	Linux) os=linux ;;
	Darwin) os=darwin ;;
	*)
		err "unsupported operating system '$os'. Try: go install github.com/$REPO@latest"
		;;
esac

arch="$(uname -m 2>/dev/null || echo unknown)"
case "$arch" in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*)
		err "unsupported architecture '$arch'. Build from source: go install github.com/$REPO@latest"
		;;
esac

# --- edition (TUI or GUI) ---------------------------------------------------
edition="${MANGOAMP_EDITION:-}"
if [ -z "$edition" ]; then
	if [ -t 0 ] || [ -r /dev/tty ]; then
		say "Which edition of Mangoamp do you want?"
		say "  1) TUI — radio in the terminal (default)"
		say "  2) GUI — desktop window (Go + DemiGlass, Linux)"
		printf 'Choose 1 or 2 [1]: '
		if [ -t 0 ]; then
			read -r choice || choice=1
		else
			read -r choice </dev/tty || choice=1
		fi
		[ -n "$choice" ] || choice=1
		case "$choice" in
			2 | gtk | GTK | gui | GUI) edition=gtk ;;
			1 | tui | TUI) edition=tui ;;
			*) err "invalid choice '$choice' (use 1 for TUI or 2 for GUI)" ;;
		esac
	else
		edition=tui
	fi
fi
case "$edition" in
	tui | TUI) edition=tui; bin_name="mangoamp" ;;
	gtk | GTK | gui | GUI) edition=gtk; bin_name="mangoamp-gui" ;;
	*) err "unknown edition '$edition' (use tui or gui)" ;;
esac
if [ "$edition" = gtk ] && [ "$os" != linux ]; then
	err "the desktop GUI edition is Linux only. Use MANGOAMP_EDITION=tui on $os."
fi

# --- downloader -------------------------------------------------------------
if have curl; then
	fetch() { curl --proto '=https' --tlsv1.2 -fsSL "$1" -o "$2"; }
elif have wget; then
	fetch() { wget -qO "$2" "$1"; }
else
	err "curl or wget is required"
fi

# --- resolve the latest release (no jq needed) ------------------------------
version="${MANGOAMP_VERSION:-}"
if [ -z "$version" ] && have curl; then
	version="$(curl --proto '=https' --tlsv1.2 -fsSLI -o /dev/null -w '%{url_effective}' \
		"https://github.com/$REPO/releases/latest" 2>/dev/null | sed 's#.*/tag/##')"
fi
[ -n "$version" ] || version="$FALLBACK_VERSION"
if [ -n "${version#*}" ] && [ -n "$(printf '%s' "$version" | tr -d '[:space:]')" ]; then
	case "$version" in
		v*) ;;
		*) version="v$version" ;;
	esac
	# A missing release redirects to /releases, not /releases/tag/<version>.
	case "$version" in
		*/* | *releases* | *latest*) version="" ;;
	esac
fi
[ -n "$version" ] || err "could not find a published release. Set MANGOAMP_VERSION, or build with: go install github.com/$REPO@latest"
ver="${version#v}"

# --- fetch the archive ------------------------------------------------------
if [ "$edition" = gtk ]; then
	asset="mangoamp-gui_${ver}_linux_${arch}.tar.gz"
else
	asset="${BIN}_${ver}_${os}_${arch}.tar.gz"
fi
url="https://github.com/$REPO/releases/download/$version/$asset"
tmp="$(mktemp -d 2>/dev/null || mktemp -d -t mangoamp)"
trap 'rm -rf "$tmp"' EXIT INT TERM HUP

say "mangoamp $ver ($edition) · $os/$arch"
say "downloading $asset"
fetch "$url" "$tmp/$asset" || err "download failed: $url"

# Verify the checksum when the tooling is available.
if fetch "https://github.com/$REPO/releases/download/$version/checksums.txt" "$tmp/checksums.txt" 2>/dev/null; then
	want="$(awk -v file="$asset" '$2 == file || $2 == "*" file { print $1 }' "$tmp/checksums.txt" | head -n 1)"
	if [ -n "$want" ]; then
		got=""
		if have sha256sum; then
			got="$(sha256sum "$tmp/$asset" | awk '{ print $1 }')"
		elif have shasum; then
			got="$(shasum -a 256 "$tmp/$asset" | awk '{ print $1 }')"
		fi
		[ -n "$got" ] || err "no sha256sum or shasum found to verify $asset"
		if [ "$got" != "$want" ]; then
			err "checksum mismatch for $asset"
		fi
	fi
fi

tar -xzf "$tmp/$asset" -C "$tmp"
[ -f "$tmp/$bin_name" ] || err "archive did not contain the $bin_name binary"

# --- install ----------------------------------------------------------------
dir="${MANGOAMP_INSTALL_DIR:-$HOME/.local/bin}"
mkdir -p "$dir" || err "cannot create $dir"
if install -m 0755 "$tmp/$bin_name" "$dir/$bin_name" 2>/dev/null; then
	:
else
	cp "$tmp/$bin_name" "$dir/$bin_name" && chmod 0755 "$dir/$bin_name"
fi

say "installed $dir/$bin_name"

if [ "$edition" = gtk ]; then
	# Desktop entry and freedesktop icon in the user's data folders. The
	# desktop file name matches the application id so Wayland docks, panels
	# and the GNOME dash match the window to its icon.
	share="${XDG_DATA_HOME:-$HOME/.local/share}"
	apps="$share/applications"
	icons="$share/icons"
	mkdir -p "$apps" "$icons" || err "cannot create $apps or $icons"
	desktop="$apps/io.github.floatingskies.Mangoamp.desktop"
	# Drop the launcher installed by releases before 0.5.3.
	rm -f "$apps/mangoamp.desktop"
	if [ -d "$tmp/icons" ]; then
		cp -R "$tmp/icons/." "$icons/" || err "cannot install icons"
	fi
	if [ -f "$tmp/io.github.floatingskies.Mangoamp.desktop" ]; then
		sed "s|^Exec=.*|Exec=\"$dir/mangoamp-gui\"|" "$tmp/io.github.floatingskies.Mangoamp.desktop" >"$desktop"
	else
		cat >"$desktop" <<EOF
[Desktop Entry]
Type=Application
Version=1.0
Name=Mangoamp
GenericName=Radio Player
Comment=An always-on radio of ripe channels
Exec="$dir/mangoamp-gui"
Icon=mangoamp
Terminal=false
Categories=AudioVideo;Audio;Player;
Keywords=radio;music;stream;
StartupNotify=true
StartupWMClass=mangoamp-gui
EOF
	fi
	chmod 0644 "$desktop" || err "cannot write $desktop"
	say "installed $desktop"
	say "installed mangoamp icons in $icons/hicolor"
	if have update-desktop-database; then
		update-desktop-database "$apps" >/dev/null 2>&1 || true
	fi
	if have gtk-update-icon-cache; then
		gtk-update-icon-cache -f -t "$icons/hicolor" >/dev/null 2>&1 || true
	fi
fi

case ":$PATH:" in
	*":$dir:"*) ;;
	*)
		say ""
		say "  $dir is not on your PATH. Add it with:"
		say "    bash/zsh:  export PATH=\"$dir:\$PATH\""
		say "    fish:      fish_add_path \"$dir\""
		;;
esac

if ! have mpv && ! have ffplay && ! have mplayer; then
	say ""
	say "  Audio needs mpv, ffplay, or mplayer."
	if hint="$(audio_hint)"; then
		say "    $hint"
	else
		say "    Install one with your package manager."
	fi
fi

say ""
if [ "$edition" = gtk ]; then
	say "run: $bin_name  (or open Mangoamp from your app menu)"
else
	say "run: $bin_name"
fi
