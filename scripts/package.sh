#!/usr/bin/env bash
# Pacchetto di Cue Blaster per il sistema su cui gira (vedi specs/07-roadmap.md#m7).
#
#   scripts/package.sh [versione]     # es. 0.7.0; default: ultimo tag vX.Y.Z o FyneApp.toml
#
# Risultato in dist/:
#   macOS    CueBlaster-<v>-macos.zip            (.app universale, firma ad-hoc,
#                                                  libVLC in Contents/Frameworks)
#   Windows  CueBlaster-<v>-windows-amd64.zip    (cartella con l'.exe e vlc/)
#   Linux    CueBlaster-<v>-linux-<arch>.tar.xz  (con Makefile di installazione)
#            CueBlaster-<v>-linux-<arch>.AppImage
#   Su Linux libVLC non è inclusa: si usa quella del sistema (libvlc5).
#
# libVLC (vedi specs/08-video.md#distribuzione) viene presa da VLC_DIR
# (scripts/fetch-vlc.sh la scarica: è quello che fa il CI) o, su macOS, da
# /Applications/VLC.app. Con NO_VLC=1 il pacchetto è senza video.
#
# Richiede il comando `fyne` (go install fyne.io/tools/cmd/fyne@v1.7.5); per
# l'AppImage scarica appimagetool se non è nel PATH.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
src="$root/cmd/cueblaster"
dist="$root/dist"
name="Cue Blaster"

version=${1:-${VERSION:-}}
if [[ -z "$version" ]]; then
	version=$(git -C "$root" describe --tags --abbrev=0 --match 'v[0-9]*' 2>/dev/null || true)
	version=${version#v}
fi
if [[ -z "$version" ]]; then
	version=$(sed -n 's/^ *Version *= *"\(.*\)"/\1/p' "$src/FyneApp.toml")
fi
build=${BUILD_NUMBER:-1}

fyne_bin=$(command -v fyne || echo "$(go env GOPATH)/bin/fyne")
if [[ ! -x "$fyne_bin" && ! -x "$fyne_bin.exe" ]]; then
	echo "comando fyne non trovato: go install fyne.io/tools/cmd/fyne@v1.7.5" >&2
	exit 1
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$dist"

# Cartella di VLC da cui prendere libVLC ("" = pacchetto senza video).
vlc_dir=""
if [[ -z "${NO_VLC:-}" ]]; then
	vlc_dir=${VLC_DIR:-}
	if [[ -z "$vlc_dir" && "$(uname -s)" == Darwin && -d /Applications/VLC.app ]]; then
		vlc_dir=/Applications/VLC.app/Contents/MacOS
	fi
	if [[ -z "$vlc_dir" && "$(uname -s)" != Linux ]]; then
		echo "attenzione: VLC non trovata (VLC_DIR), pacchetto senza video" >&2
	fi
fi

package() { # $1 = sistema per fyne
	(cd "$work" && "$fyne_bin" package --os "$1" --src "$src" --release \
		--app-version "$version" --app-build "$build")
}

case "$(uname -s)" in
Darwin)
	package darwin
	app="$work/$name.app"
	plutil -replace LSApplicationCategoryType -string public.app-category.music "$app/Contents/Info.plist"
	if [[ -n "$vlc_dir" ]]; then
		fw="$app/Contents/Frameworks"
		"$root/scripts/bundle-vlc.sh" "$vlc_dir" "$fw"
		archs=$(lipo -archs "$fw/libvlc.dylib")
		if [[ "$archs" != *x86_64* || "$archs" != *arm64* ]]; then
			echo "attenzione: libVLC solo $archs (per l'universale: VLC_DIR=\$(scripts/fetch-vlc.sh <dir>))" >&2
		fi
		# Ogni libreria va firmata: su Apple Silicon il codice non firmato non si carica.
		find "$fw" -name '*.dylib' -print0 | xargs -0 codesign --force --sign - 2>/dev/null
	fi
	# Firma ad-hoc dell'intero bundle: senza, macOS segnala l'app come danneggiata.
	codesign --force --deep --sign - "$app"
	codesign --verify --deep --strict "$app"
	out="$dist/CueBlaster-$version-macos.zip"
	rm -f "$out"
	ditto -c -k --keepParent "$app" "$out"
	;;
MINGW* | MSYS* | CYGWIN*)
	package windows
	out="$dist/CueBlaster-$version-windows-amd64.zip"
	rm -f "$out"
	dir="$work/zip/$name"
	mkdir -p "$dir"
	mv "$work/$name.exe" "$dir/"
	if [[ -n "$vlc_dir" ]]; then
		"$root/scripts/bundle-vlc.sh" "$vlc_dir" "$dir/vlc"
	fi
	powershell -NoProfile -Command \
		"Compress-Archive -Path '$(cygpath -w "$dir")' -DestinationPath '$(cygpath -w "$out")'"
	;;
Linux)
	arch=$(uname -m)
	package linux
	out="$dist/CueBlaster-$version-linux-$arch.tar.xz"
	mv "$work/$name.tar.xz" "$out"

	# AppImage: binario, icona e .desktop presi dal tarball di fyne.
	appdir="$work/AppDir"
	mkdir -p "$work/tar" "$appdir/usr/bin"
	tar -xJf "$out" -C "$work/tar"
	bin=$(find "$work/tar" -type f -path '*/bin/*' | head -n1)
	cp "$bin" "$appdir/usr/bin/cueblaster"
	cp "$src/Icon.png" "$appdir/cueblaster.png"
	cat >"$appdir/cueblaster.desktop" <<-EOF
		[Desktop Entry]
		Type=Application
		Name=$name
		GenericName=Cue launcher
		Comment=Riproduttore di cue audio per spettacoli ed eventi
		Exec=cueblaster %f
		Icon=cueblaster
		Categories=AudioVideo;Audio;
		Terminal=false
	EOF
	ln -s usr/bin/cueblaster "$appdir/AppRun"
	tool=$(command -v appimagetool || true)
	if [[ -z "$tool" ]]; then
		tool="$work/appimagetool"
		curl -fsSL -o "$tool" \
			"https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-$arch.AppImage"
		chmod +x "$tool"
	fi
	# --appimage-extract-and-run: niente FUSE richiesto sulla macchina di build.
	ARCH=$arch "$tool" --appimage-extract-and-run "$appdir" "$dist/CueBlaster-$version-linux-$arch.AppImage"
	;;
*)
	echo "sistema non supportato: $(uname -s)" >&2
	exit 1
	;;
esac

echo "pacchetti in $dist:"
ls -l "$dist"
