#!/usr/bin/env bash
# Pacchetto di Cue Blaster per il sistema su cui gira (vedi specs/07-roadmap.md#m7--rifiniture-e-distribuzione).
#
#   scripts/package.sh [versione]     # es. 1.3.0; default: scripts/version.sh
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
#
# Con VERBOSE=1 stampa anche ogni comando eseguito (set -x).
set -euo pipefail
[[ -n "${VERBOSE:-}" ]] && set -x

# Messaggi di avanzamento, con i secondi trascorsi dall'inizio.
start=$SECONDS
step() { printf '\n==> [%3ds] %s\n' "$((SECONDS - start))" "$*"; }
info() { printf '    %s\n' "$*"; }
warn() { printf '    attenzione: %s\n' "$*" >&2; }
trap 'echo "errore alla riga $LINENO (exit $?): $BASH_COMMAND" >&2' ERR

root=$(cd "$(dirname "$0")/.." && pwd)
src="$root/cmd/cueblaster"
dist="$root/dist"
name="Cue Blaster"

# Versione e build: da VERSION e dai commit (scripts/version.sh), uguali sui
# tre sistemi per lo stesso commit; argomento o VERSION/BUILD_NUMBER le
# sostituiscono.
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
# fyne package riscrive FyneApp.toml (incrementa Build): lo si rimette com'era,
# anche se qualcosa va storto. Versione e build vere sono quelle passate qui.
toml="$src/FyneApp.toml"
cp -p "$toml" "$work/.FyneApp.toml.orig" # nascosto: non finisce in "prodotto"
trap 'cp -p "$work/.FyneApp.toml.orig" "$toml"; rm -rf "$work"' EXIT
mkdir -p "$dist"

# Cartella di VLC da cui prendere libVLC ("" = pacchetto senza video).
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

package() { # $1 = sistema per fyne
	step "Compilazione e pacchetto con fyne ($1)"
	(cd "$work" && "$fyne_bin" package --os "$1" --src "$src" --release \
		--app-version "$version" --app-build "$build")
	info "prodotto: $(cd "$work" && ls -d -- * | tr '\n' ' ')"
}

# size FILE: dimensione leggibile (du è presente ovunque, anche su macOS).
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
		# Ogni libreria va firmata: su Apple Silicon il codice non firmato non si carica.
		step "Firma ad-hoc delle librerie"
		find "$fw" -name '*.dylib' -print0 | xargs -0 codesign --force --sign - 2>/dev/null
	fi
	# Firma ad-hoc dell'intero bundle: senza, macOS segnala l'app come danneggiata.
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
	# fyne (tools v1.7.x) su Windows lascia l'exe nella cartella dei sorgenti,
	# non in quella corrente come fa con .app e .tar.xz: lo si cerca in tutte e due.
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

	# Le DLL importate devono essere solo di sistema: una DLL del runtime di
	# MinGW (libstdc++, libgcc, libwinpthread) manca sui PC senza MSYS2.
	# Il link statico è in cmd/cueblaster/link_windows.go.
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

	# AppImage: binario, icona e .desktop presi dal tarball di fyne.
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
	# Il nome del .desktop è l'ID AppStream (lo stesso di FyneApp.toml): i
	# metadati in usr/share/metainfo devono avere lo stesso nome.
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
	# Metadati AppStream: nome, descrizione e versione nei software center
	# (GNOME Software, KDE Discover) e negli strumenti come AppImageLauncher.
	# Data della release: quella del commit, uguale su tutte le macchine.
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
	# Il validatore cerca il .desktop del <launchable> in usr/share/applications;
	# appimagetool lo vuole nella radice dell'AppDir: c'è in tutti e due i posti.
	mkdir -p "$appdir/usr/share/applications"
	cp "$appdir/$appid.desktop" "$appdir/usr/share/applications/"
	# appimagetool fallisce anche per i soli avvisi ma non dice quali sono:
	# li si stampa prima. Niente URL nei metadati (il repository è privato e
	# il controllo in rete darebbe url-not-reachable).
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
	# --appimage-extract-and-run: niente FUSE richiesto sulla macchina di build.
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
