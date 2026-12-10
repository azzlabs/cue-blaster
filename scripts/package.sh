#!/usr/bin/env bash
# Pacchetto di Cue Blaster per il sistema su cui gira (vedi specs/07-roadmap.md#m7).
#
#   scripts/package.sh [versione]     # es. 0.7.0; default: ultimo tag vX.Y.Z o FyneApp.toml
#
# Risultato in dist/:
#   macOS    CueBlaster-<v>-macos.zip            (.app universale, firma ad-hoc)
#   Windows  CueBlaster-<v>-windows-amd64.zip    (.exe con icona)
#   Linux    CueBlaster-<v>-linux-<arch>.tar.xz  (con Makefile di installazione)
#            CueBlaster-<v>-linux-<arch>.AppImage
#
# Richiede il comando `fyne` (go install fyne.io/tools/cmd/fyne@latest); per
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
	echo "comando fyne non trovato: go install fyne.io/tools/cmd/fyne@latest" >&2
	exit 1
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$dist"

package() { # $1 = sistema per fyne
	(cd "$work" && "$fyne_bin" package --os "$1" --src "$src" --release \
		--app-version "$version" --app-build "$build")
}

case "$(uname -s)" in
Darwin)
	package darwin
	app="$work/$name.app"
	plutil -replace LSApplicationCategoryType -string public.app-category.music "$app/Contents/Info.plist"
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
	powershell -NoProfile -Command \
		"Compress-Archive -Path '$(cygpath -w "$work/$name.exe")' -DestinationPath '$(cygpath -w "$out")'"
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
