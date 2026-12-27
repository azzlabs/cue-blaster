#!/usr/bin/env bash
# Cue Blaster package for the system it runs on (see specs/07-roadmap.md#m7--polish-and-distribution).
#
#   scripts/package.sh [version]      # e.g. 1.3.0; default: scripts/version.sh
#
# Result in dist/:
#   macOS    CueBlaster-<v>-macos.zip            (universal .app, ad-hoc signed,
#                                                  libVLC in Contents/Frameworks)
#   Windows  CueBlaster-<v>-windows-amd64.zip    (folder with the .exe and vlc/)
#   Linux    CueBlaster-<v>-linux-<arch>.tar.xz  (with an install Makefile)
#            CueBlaster-<v>-linux-<arch>.AppImage
#   On Linux libVLC is not included: the system one is used (libvlc5).
#
# libVLC (see specs/08-video.md#distribution) is taken from VLC_DIR
# (scripts/fetch-vlc.sh downloads it: that is what CI does) or, on macOS, from
# /Applications/VLC.app. With NO_VLC=1 the package has no video.
#
# Requires the `fyne` command (go install fyne.io/tools/cmd/fyne@v1.7.5); for
# the AppImage it downloads appimagetool if it is not in the PATH.
#
# With VERBOSE=1 it also prints every command executed (set -x).
set -euo pipefail
[[ -n "${VERBOSE:-}" ]] && set -x

# Progress messages, with the seconds elapsed since the start.
start=$SECONDS
step() { printf '\n==> [%3ds] %s\n' "$((SECONDS - start))" "$*"; }
info() { printf '    %s\n' "$*"; }
warn() { printf '    attenzione: %s\n' "$*" >&2; }
trap 'echo "errore alla riga $LINENO (exit $?): $BASH_COMMAND" >&2' ERR

root=$(cd "$(dirname "$0")/.." && pwd)
src="$root/cmd/cueblaster"
dist="$root/dist"
name="Cue Blaster"

# Version and build: from VERSION and the commits (scripts/version.sh), the same on the
# three systems for the same commit; an argument or VERSION/BUILD_NUMBER
# override them.
version=${1:-${VERSION:-}}
if [[ -z "$version" ]]; then
	version=$("$root/scripts/version.sh")
fi
if [[ ! "$version" =~ ^[0-9]+(\.[0-9]+){0,2}$ ]]; then
	echo "versione non valida: '$version' (serve x.y.z, es. scripts/package.sh 1.2.0)" >&2
	exit 1
fi
build=${BUILD_NUMBER:-$("$root/scripts/version.sh" --build)}

fyne_bin=$(command -v fyne || echo "$(go env GOPATH)/bin/fyne")
if [[ ! -x "$fyne_bin" && ! -x "$fyne_bin.exe" ]]; then
	echo "comando fyne non trovato: go install fyne.io/tools/cmd/fyne@v1.7.5" >&2
	exit 1
fi

step "Configurazione"
info "sistema:    $(uname -s) $(uname -m)"
info "versione:   $version (build $build)"
info "sorgenti:   $src"
info "uscita:     $dist"
info "fyne:       $fyne_bin"
info "go:         $(go version 2>/dev/null || echo 'non trovato')"

work=$(mktemp -d)
# fyne package rewrites FyneApp.toml (increments Build): it is restored as it was,
# even if something goes wrong. The real version and build are those passed here.
toml="$src/FyneApp.toml"
cp -p "$toml" "$work/.FyneApp.toml.orig" # hidden: it does not end up in "product"
trap 'cp -p "$work/.FyneApp.toml.orig" "$toml"; rm -rf "$work"' EXIT
mkdir -p "$dist"

# VLC folder to take libVLC from ("" = package without video).
vlc_dir=""
if [[ -z "${NO_VLC:-}" ]]; then
	vlc_dir=${VLC_DIR:-}
	if [[ -z "$vlc_dir" && "$(uname -s)" == Darwin && -d /Applications/VLC.app ]]; then
		vlc_dir=/Applications/VLC.app/Contents/MacOS
	fi
	if [[ -z "$vlc_dir" && "$(uname -s)" != Linux ]]; then
		warn "VLC non trovata (VLC_DIR), pacchetto senza video"
	fi
fi
if [[ -n "${NO_VLC:-}" ]]; then
	info "libVLC:     esclusa (NO_VLC=1)"
elif [[ -n "$vlc_dir" ]]; then
	info "libVLC:     $vlc_dir"
elif [[ "$(uname -s)" == Linux ]]; then
	info "libVLC:     quella del sistema (non inclusa)"
fi
info "temporanei: $work"

package() { # $1 = system for fyne
	step "Compilazione e pacchetto con fyne ($1)"
	(cd "$work" && "$fyne_bin" package --os "$1" --src "$src" --release \
		--app-version "$version" --app-build "$build")
	info "prodotto: $(cd "$work" && ls -d -- * | tr '\n' ' ')"
}

# size FILE: readable size (du is available everywhere, macOS too).
size() { du -h "$1" | cut -f1; }

case "$(uname -s)" in
Darwin)
	package darwin
	app="$work/$name.app"
	step "Info.plist: categoria musica"
	plutil -replace LSApplicationCategoryType -string public.app-category.music "$app/Contents/Info.plist"
	info "architetture del binario: $(lipo -archs "$app/Contents/MacOS/"* 2>/dev/null || echo '?')"
	if [[ -n "$vlc_dir" ]]; then
		fw="$app/Contents/Frameworks"
		step "libVLC in Contents/Frameworks (da $vlc_dir)"
		"$root/scripts/bundle-vlc.sh" "$vlc_dir" "$fw"
		archs=$(lipo -archs "$fw/libvlc.dylib")
		info "architetture di libVLC: $archs"
		info "plugin: $(find "$fw" -name '*.dylib' | wc -l | tr -d ' ') librerie, $(du -sh "$fw" | cut -f1)"
		if [[ "$archs" != *x86_64* || "$archs" != *arm64* ]]; then
			warn "libVLC solo $archs (per l'universale: VLC_DIR=\$(scripts/fetch-vlc.sh <dir>))"
		fi
		# Every library must be signed: on Apple Silicon unsigned code does not load.
		step "Firma ad-hoc delle librerie"
		find "$fw" -name '*.dylib' -print0 | xargs -0 codesign --force --sign - 2>/dev/null
	fi
	# Ad-hoc signature of the whole bundle: without it, macOS reports the app as damaged.
	step "Firma ad-hoc e verifica del bundle"
	codesign --force --deep --sign - "$app"
	codesign --verify --deep --strict "$app"
	info "firma verificata"
	out="$dist/CueBlaster-$version-macos.zip"
	step "Archivio $(basename "$out")"
	rm -f "$out"
	ditto -c -k --keepParent "$app" "$out"
	info "$out ($(size "$out"))"
	;;
MINGW* | MSYS* | CYGWIN*)
	package windows
	out="$dist/CueBlaster-$version-windows-amd64.zip"
	rm -f "$out"
	dir="$work/zip/$name"
	mkdir -p "$dir"
	# fyne (tools v1.7.x) on Windows leaves the exe in the source folder,
	# not in the current one as it does with .app and .tar.xz: look in both.
	exe=""
	for c in "$work/$name.exe" "$src/$name.exe"; do
		[[ -f "$c" ]] && exe=$c && break
	done
	if [[ -z "$exe" ]]; then
		echo "$name.exe non trovato né in $work né in $src" >&2
		exit 1
	fi
	info "exe trovato in $(dirname "$exe")"
	mv "$exe" "$dir/"
	info "$name.exe ($(size "$dir/$name.exe"))"

	# Imported DLLs must be system ones only: a DLL of the MinGW
	# runtime (libstdc++, libgcc, libwinpthread) is missing on PCs without MSYS2.
	# The static link is in cmd/cueblaster/link_windows.go.
	step "Controllo delle DLL importate"
	if command -v objdump >/dev/null; then
		dlls=$(objdump -p "$dir/$name.exe" | sed -n 's/^[[:space:]]*DLL Name: //p' | tr -d '\r' | sort -fu)
		info "$(echo "$dlls" | tr '\n' ' ')"
		bad=$(echo "$dlls" | grep -iE '^lib(stdc\+\+|gcc|winpthread)' || true)
		if [[ -n "$bad" ]]; then
			echo "l'exe dipende da DLL di MinGW che sugli altri PC non ci sono: $(echo "$bad" | tr '\n' ' ')" >&2
			exit 1
		fi
		info "solo DLL di sistema"
	else
		warn "objdump non trovato, controllo saltato (pacman -S mingw-w64-ucrt-x86_64-binutils)"
	fi
	if [[ -n "$vlc_dir" ]]; then
		step "libVLC in vlc/ (da $vlc_dir)"
		"$root/scripts/bundle-vlc.sh" "$vlc_dir" "$dir/vlc"
		info "vlc/: $(find "$dir/vlc" -type f | wc -l | tr -d ' ') file, $(du -sh "$dir/vlc" | cut -f1)"
	fi
	step "Archivio $(basename "$out")"
	powershell -NoProfile -Command \
		"Compress-Archive -Path '$(cygpath -w "$dir")' -DestinationPath '$(cygpath -w "$out")'"
	info "$out ($(size "$out"))"
	;;
Linux)
	arch=$(uname -m)
	package linux
	out="$dist/CueBlaster-$version-linux-$arch.tar.xz"
	mv "$work/$name.tar.xz" "$out"
	info "$out ($(size "$out"))"

	# AppImage: binary, icon and .desktop taken from fyne's tarball.
	step "Preparazione AppDir"
	appdir="$work/AppDir"
	mkdir -p "$work/tar" "$appdir/usr/bin"
	tar -xJf "$out" -C "$work/tar"
	bin=$(find "$work/tar" -type f -path '*/bin/*' | head -n1)
	if [[ -z "$bin" ]]; then
		echo "binario non trovato nel tarball di fyne:" >&2
		tar -tJf "$out" >&2
		exit 1
	fi
	info "binario: ${bin#"$work/tar/"} ($(size "$bin"))"
	cp "$bin" "$appdir/usr/bin/cueblaster"
	cp "$src/Icon.png" "$appdir/cueblaster.png"
	# The .desktop name is the AppStream ID (the same as FyneApp.toml): the
	# metadata in usr/share/metainfo must have the same name.
	appid=com.azzlabs.cueblaster
	cat >"$appdir/$appid.desktop" <<-EOF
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
	# AppStream metadata: name, description and version in software centers
	# (GNOME Software, KDE Discover) and in tools like AppImageLauncher.
	# Release date: the commit's, the same on all machines.
	reldate=$(git -C "$root" log -1 --format=%cs 2>/dev/null || date +%F)
	mkdir -p "$appdir/usr/share/metainfo"
	cat >"$appdir/usr/share/metainfo/$appid.appdata.xml" <<-EOF
		<?xml version="1.0" encoding="UTF-8"?>
		<component type="desktop-application">
		  <id>$appid</id>
		  <metadata_license>CC0-1.0</metadata_license>
		  <name>$name</name>
		  <summary>Cue player for theatre shows and live events</summary>
		  <summary xml:lang="it">Riproduttore di cue audio e video per spettacoli ed eventi</summary>
		  <developer id="com.azzlabs">
		    <name>azzlabs</name>
		  </developer>
		  <description>
		    <p>Cue Blaster plays the sound, image and video cues of a show: collections of cues in a show file, a GO button to run them in order, several cues playing at once with fades, start and end points, chaining and crossfades.</p>
		    <p>It levels loudness automatically, has a compressor and a graphic EQ per cue, can preview on headphones, shows images and videos on separate output windows, and can be controlled from MIDI, OSC and a web page on a phone or tablet.</p>
		    <p xml:lang="it">Cue Blaster riproduce le cue audio, immagine e video di uno spettacolo: collezioni di cue in un file di show, pulsante GO per lanciarle in sequenza, più cue insieme con fade, punti di inizio e fine, concatenazione e dissolvenze.</p>
		    <p xml:lang="it">Livella il loudness in automatico, ha compressore ed EQ grafico per cue, preascolto in cuffia, immagini e video su finestre di uscita separate, e si controlla da MIDI, OSC e da una pagina web su telefono o tablet.</p>
		  </description>
		  <launchable type="desktop-id">$appid.desktop</launchable>
		  <categories>
		    <category>AudioVideo</category>
		    <category>Audio</category>
		  </categories>
		  <keywords>
		    <keyword>cue</keyword>
		    <keyword>theatre</keyword>
		    <keyword>show</keyword>
		    <keyword>audio</keyword>
		    <keyword>teatro</keyword>
		  </keywords>
		  <provides>
		    <binary>cueblaster</binary>
		  </provides>
		  <content_rating type="oars-1.1"/>
		  <releases>
		    <release version="$version" date="$reldate"/>
		  </releases>
		</component>
	EOF
	info "AppStream: usr/share/metainfo/$appid.appdata.xml ($version, $reldate)"
	# The validator looks for the <launchable>'s .desktop in usr/share/applications;
	# appimagetool wants it in the AppDir root: it is in both places.
	mkdir -p "$appdir/usr/share/applications"
	cp "$appdir/$appid.desktop" "$appdir/usr/share/applications/"
	# appimagetool fails even for warnings alone but does not say which ones:
	# they are printed first. No URL in the metadata (the repository is private and
	# the network check would give url-not-reachable).
	if command -v appstreamcli >/dev/null; then
		step "Convalida AppStream"
		appstreamcli validate-tree --explain "$appdir" || warn "appstreamcli segnala problemi (sopra): appimagetool si fermerà"
	fi
	ln -s usr/bin/cueblaster "$appdir/AppRun"
	tool=$(command -v appimagetool || true)
	if [[ -z "$tool" ]]; then
		tool="$work/appimagetool"
		url="https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-$arch.AppImage"
		step "Download di appimagetool"
		info "$url"
		curl -fsSL -o "$tool" "$url"
		chmod +x "$tool"
	else
		info "appimagetool: $tool"
	fi
	# --appimage-extract-and-run: no FUSE required on the build machine.
	appimage="$dist/CueBlaster-$version-linux-$arch.AppImage"
	step "AppImage $(basename "$appimage")"
	ARCH=$arch "$tool" --appimage-extract-and-run "$appdir" "$appimage"
	info "$appimage ($(size "$appimage"))"
	;;
*)
	echo "sistema non supportato: $(uname -s)" >&2
	exit 1
	;;
esac

step "Fatto in $((SECONDS - start)) s, pacchetti in $dist:"
ls -lh "$dist"
