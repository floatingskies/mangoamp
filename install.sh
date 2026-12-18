#!/bin/sh
# Mangoamp installer — ripe radio for the terminal.
#
#   curl -fsSL https://raw.githubusercontent.com/floatingskies/mangoamp/main/install.sh | sh
#
# Environment:
#   MANGOAMP_VERSION      pin a release tag (e.g. v0.4.0)
#
# Without MANGOAMP_VERSION the installer follows the GitHub release marked
# "latest". Tag v* releases set that marker, so a stable v0.4.0 wins over the
# moving development pre-release. If the lookup fails it uses FALLBACK_VERSION
# below, which is the same stable release.
#   MANGOAMP_INSTALL_DIR  where to put the binary (default: ~/.local/bin)
#
# The script only downloads a prebuilt release and drops one binary in place.
# It never needs root unless you point MANGOAMP_INSTALL_DIR at a system path.
set -eu

REPO="floatingskies/mangoamp"
BIN="mangoamp"
# Used only when the "latest" lookup fails, so the installer still gets v0.4.0.
FALLBACK_VERSION="v0.4.0"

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
asset="${BIN}_${ver}_${os}_${arch}.tar.gz"
url="https://github.com/$REPO/releases/download/$version/$asset"
tmp="$(mktemp -d 2>/dev/null || mktemp -d -t mangoamp)"
trap 'rm -rf "$tmp"' EXIT INT TERM HUP

say "mangoamp $ver · $os/$arch"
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
[ -f "$tmp/$BIN" ] || err "archive did not contain the $BIN binary"

# --- install ----------------------------------------------------------------
dir="${MANGOAMP_INSTALL_DIR:-$HOME/.local/bin}"
mkdir -p "$dir" || err "cannot create $dir"
if install -m 0755 "$tmp/$BIN" "$dir/$BIN" 2>/dev/null; then
	:
else
	cp "$tmp/$BIN" "$dir/$BIN" && chmod 0755 "$dir/$BIN"
fi

say "installed $dir/$BIN"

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
say "run: $BIN"
