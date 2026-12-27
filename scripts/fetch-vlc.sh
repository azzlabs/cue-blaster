#!/usr/bin/env bash
# Downloads VLC (pinned version, verified checksum) to include its libVLC
# in the package, and prints the folder to pass to scripts/bundle-vlc.sh.
#
#   scripts/fetch-vlc.sh <work folder>
#
# macOS: universal DMG (arm64 + x86_64), mounted in <folder>/mnt.
# Windows: 64-bit 7z, extracted into <folder>.
set -euo pipefail

VLC_VERSION=3.0.24
SHA_MACOS=2c8e89f7f42e53c2fb0e87b6dfa39b49f1364b25080aaa2e476ac74c0d7beb3c
SHA_WIN64=1ed59c09152e78aff84663fa76efab26057716576db74332858810e5ef54ae1f
base=https://download.videolan.org/pub/videolan/vlc/$VLC_VERSION

work=${1:?cartella di lavoro}
if command -v cygpath >/dev/null; then # Windows: Unix-style path for bash and find
	work=$(cygpath -u "$work")
fi
mkdir -p "$work"

check() { # $1 file, $2 expected sha256
	local got
	if command -v sha256sum >/dev/null; then
		got=$(sha256sum "$1" | cut -d' ' -f1)
	else
		got=$(shasum -a 256 "$1" | cut -d' ' -f1)
	fi
	if [[ "$got" != "$2" ]]; then
		echo "checksum errato per $1: $got" >&2
		exit 1
	fi
}

case "$(uname -s)" in
Darwin)
	dmg="$work/vlc-$VLC_VERSION-universal.dmg"
	[[ -f "$dmg" ]] || curl -fsSL -o "$dmg" "$base/macosx/vlc-$VLC_VERSION-universal.dmg"
	check "$dmg" "$SHA_MACOS"
	mnt="$work/mnt"
	mkdir -p "$mnt"
	if [[ ! -d "$mnt/VLC.app" ]]; then
		hdiutil attach -nobrowse -readonly -noautoopen -mountpoint "$mnt" "$dmg" >/dev/null
	fi
	echo "$mnt/VLC.app/Contents/MacOS"
	;;
MINGW* | MSYS* | CYGWIN*)
	archive="$work/vlc-$VLC_VERSION-win64.7z"
	[[ -f "$archive" ]] || curl -fsSL -o "$archive" "$base/win64/vlc-$VLC_VERSION-win64.7z"
	check "$archive" "$SHA_WIN64"
	# Relative path: it works both for the Windows 7z (7-Zip) and for MSYS2's
	# p7zip, which do not understand the same absolute paths.
	[[ -d "$work/vlc-$VLC_VERSION" ]] || (cd "$work" && 7z x -y "vlc-$VLC_VERSION-win64.7z" >/dev/null)
	echo "$work/vlc-$VLC_VERSION"
	;;
*)
	echo "su Linux libVLC viene dal sistema (libvlc5, vlc-plugin-base)" >&2
	exit 1
	;;
esac
