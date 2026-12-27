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
warn() { printf '    warning: %s\n' "$*" >&2; }
trap 'echo "error at line $LINENO (exit $?): $BASH_COMMAND" >&2' ERR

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
	echo "invalid version: '$version' (x.y.z required, e.g. scripts/package.sh 1.2.0)" >&2
	exit 1
fi
build=${BUILD_NUMBER:-$("$root/scripts/version.sh" --build)}

fyne_bin=$(command -v fyne || echo "$(go env GOPATH)/bin/fyne")
if [[ ! -x "$fyne_bin" && ! -x "$fyne_bin.exe" ]]; then
	echo "fyne command not found: go install fyne.io/tools/cmd/fyne@v1.7.5" >&2
	exit 1
fi

step "Configuration"
info "system:     $(uname -s) $(uname -m)"
info "version:    $version (build $build)"
info "sources:    $src"
info "output:     $dist"
info "fyne:       $fyne_bin"
info "go:         $(go version 2>/dev/null || echo 'not found')"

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
		warn "VLC not found (VLC_DIR), package without video"
	fi
fi
if [[ -n "${NO_VLC:-}" ]]; then
	info "libVLC:     excluded (NO_VLC=1)"
elif [[ -n "$vlc_dir" ]]; then
	info "libVLC:     $vlc_dir"
elif [[ "$(uname -s)" == Linux ]]; then
	info "libVLC:     the system one (not included)"
fi
info "temporary:  $work"

package() { # $1 = system for fyne
	step "Build and package with fyne ($1)"
	(cd "$work" && "$fyne_bin" package --os "$1" --src "$src" --release \
		--app-version "$version" --app-build "$build")
	info "product: $(cd "$work" && ls -d -- * | tr '\n' ' ')"
}

# License (GPL-3.0-or-later): a copy of LICENSE goes into every package, and
# the copyright notice into the metadata each system shows.
license="$root/LICENSE"
notices="$root/THIRD-PARTY-NOTICES.txt"
copyright="Copyright © 2026 azzlabs. Free software under the GNU GPL v3 or later."
# Windows: ASCII only, the MSYS2 shell may garble "©" on the way to rcedit.
copyright_ascii="Copyright (C) 2026 azzlabs. Free software under the GNU GPL v3 or later."
# rcedit writes the copyright into the exe's version resource (pinned version).
RCEDIT_VERSION=2.0.0
RCEDIT_SHA256=3e7801db1a5edbec91b49a24a094aad776cb4515488ea5a4ca2289c400eade2a
[[ -f "$license" ]] || { echo "LICENSE not found in $root" >&2; exit 1; }
"$root/scripts/third-party-notices.sh" --check

# size FILE: readable size (du is available everywhere, macOS too).
size() { du -h "$1" | cut -f1; }

case "$(uname -s)" in
Darwin)
	package darwin
	app="$work/$name.app"
	step "Info.plist: music category"
	plutil -replace LSApplicationCategoryType -string public.app-category.music "$app/Contents/Info.plist"
	step "License: Info.plist copyright, LICENSE.txt and THIRD-PARTY-NOTICES.txt in Contents/Resources"
	plutil -replace NSHumanReadableCopyright -string "$copyright" "$app/Contents/Info.plist"
	mkdir -p "$app/Contents/Resources"
	cp "$license" "$app/Contents/Resources/LICENSE.txt"
	cp "$notices" "$app/Contents/Resources/THIRD-PARTY-NOTICES.txt"
	info "binary architectures: $(lipo -archs "$app/Contents/MacOS/"* 2>/dev/null || echo '?')"
	if [[ -n "$vlc_dir" ]]; then
		fw="$app/Contents/Frameworks"
		step "libVLC in Contents/Frameworks (from $vlc_dir)"
		"$root/scripts/bundle-vlc.sh" "$vlc_dir" "$fw"
		archs=$(lipo -archs "$fw/libvlc.dylib")
		info "libVLC architectures: $archs"
		info "plugin: $(find "$fw" -name '*.dylib' | wc -l | tr -d ' ') libraries, $(du -sh "$fw" | cut -f1)"
		if [[ "$archs" != *x86_64* || "$archs" != *arm64* ]]; then
			warn "libVLC $archs only (for the universal one: VLC_DIR=\$(scripts/fetch-vlc.sh <dir>))"
		fi
		# Every library must be signed: on Apple Silicon unsigned code does not load.
		step "Ad-hoc signing of the libraries"
		find "$fw" -name '*.dylib' -print0 | xargs -0 codesign --force --sign - 2>/dev/null
	fi
	# Ad-hoc signature of the whole bundle: without it, macOS reports the app as damaged.
	step "Ad-hoc signing and verification of the bundle"
	codesign --force --deep --sign - "$app"
	codesign --verify --deep --strict "$app"
	info "signature verified"
	out="$dist/CueBlaster-$version-macos.zip"
	step "Archive $(basename "$out")"
	rm -f "$out"
	# The zip holds the app and, next to it, LICENSE.txt.
	zipdir="$work/zip"
	mkdir -p "$zipdir"
	mv "$app" "$zipdir/"
	cp "$license" "$zipdir/LICENSE.txt"
	cp "$notices" "$zipdir/THIRD-PARTY-NOTICES.txt"
	(cd "$zipdir" && ditto -c -k . "$out")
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
		echo "$name.exe found neither in $work nor in $src" >&2
		exit 1
	fi
	info "exe found in $(dirname "$exe")"
	mv "$exe" "$dir/"
	info "$name.exe ($(size "$dir/$name.exe"))"

	# Copyright in the exe's file properties: fyne package writes the version
	# resource without it, and has no option to add it.
	step "Copyright in the exe properties (rcedit $RCEDIT_VERSION)"
	rcedit="$work/rcedit-x64.exe"
	curl -fsSL -o "$rcedit" "https://github.com/electron/rcedit/releases/download/v$RCEDIT_VERSION/rcedit-x64.exe"
	got=$(sha256sum "$rcedit" | cut -d' ' -f1)
	if [[ "$got" != "$RCEDIT_SHA256" ]]; then
		echo "wrong checksum for rcedit: $got" >&2
		exit 1
	fi
	"$rcedit" "$dir/$name.exe" --set-version-string LegalCopyright "$copyright_ascii" --set-version-string CompanyName azzlabs
	info "LegalCopyright: $(powershell -NoProfile -Command "(Get-Item '$(cygpath -w "$dir/$name.exe")').VersionInfo.LegalCopyright" | tr -d '\r')"

	# Imported DLLs must be system ones only: a DLL of the MinGW
	# runtime (libstdc++, libgcc, libwinpthread) is missing on PCs without MSYS2.
	# The static link is in cmd/cueblaster/link_windows.go.
	step "Checking the imported DLLs"
	if command -v objdump >/dev/null; then
		dlls=$(objdump -p "$dir/$name.exe" | sed -n 's/^[[:space:]]*DLL Name: //p' | tr -d '\r' | sort -fu)
		info "$(echo "$dlls" | tr '\n' ' ')"
		bad=$(echo "$dlls" | grep -iE '^lib(stdc\+\+|gcc|winpthread)' || true)
		if [[ -n "$bad" ]]; then
			echo "the exe depends on MinGW DLLs that other PCs do not have: $(echo "$bad" | tr '\n' ' ')" >&2
			exit 1
		fi
		info "system DLLs only"
	else
		warn "objdump not found, check skipped (pacman -S mingw-w64-ucrt-x86_64-binutils)"
	fi
	cp "$license" "$dir/LICENSE.txt"
	cp "$notices" "$dir/THIRD-PARTY-NOTICES.txt"
	if [[ -n "$vlc_dir" ]]; then
		step "libVLC in vlc/ (from $vlc_dir)"
		"$root/scripts/bundle-vlc.sh" "$vlc_dir" "$dir/vlc"
		info "vlc/: $(find "$dir/vlc" -type f | wc -l | tr -d ' ') files, $(du -sh "$dir/vlc" | cut -f1)"
	fi
	step "Archive $(basename "$out")"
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
	step "Preparing the AppDir"
	appdir="$work/AppDir"
	mkdir -p "$work/tar" "$appdir/usr/bin"
	tar -xJf "$out" -C "$work/tar"
	bin=$(find "$work/tar" -type f -path '*/bin/*' | head -n1)
	if [[ -z "$bin" ]]; then
		echo "binary not found in fyne's tarball:" >&2
		tar -tJf "$out" >&2
		exit 1
	fi
	info "binary: ${bin#"$work/tar/"} ($(size "$bin"))"
	cp "$bin" "$appdir/usr/bin/cueblaster"
	# LICENSE and the third-party notices in the tarball (next to Makefile and
	# usr/, which newer fyne versions put in a cueblaster/ folder) and in the
	# AppImage.
	makefile=$(find "$work/tar" -maxdepth 2 -type f -name Makefile | head -n1)
	top=$(dirname "${makefile:-$work/tar/Makefile}")
	cp "$license" "$top/LICENSE"
	cp "$notices" "$top/THIRD-PARTY-NOTICES.txt"
	(cd "$work/tar" && tar -cJf "$out" -- *)
	info "$out repacked with LICENSE and THIRD-PARTY-NOTICES.txt ($(size "$out"))"
	mkdir -p "$appdir/usr/share/licenses/cueblaster"
	cp "$license" "$appdir/usr/share/licenses/cueblaster/LICENSE"
	cp "$notices" "$appdir/usr/share/licenses/cueblaster/THIRD-PARTY-NOTICES.txt"
	cp "$src/Icon.png" "$appdir/cueblaster.png"
	# The .desktop name is the AppStream ID (the same as FyneApp.toml): the
	# metadata in usr/share/metainfo must have the same name.
	appid=com.azzlabs.cueblaster
	cat >"$appdir/$appid.desktop" <<-EOF
		[Desktop Entry]
		Type=Application
		Name=$name
		GenericName=Cue launcher
		Comment=Audio cue player for shows and events
		Comment[it]=Riproduttore di cue audio per spettacoli ed eventi
		Keywords=cue;theatre;show;audio;
		Keywords[it]=cue;teatro;spettacolo;audio;
		Exec=cueblaster %f
		Icon=cueblaster
		Categories=AudioVideo;Audio;
		Terminal=false
	EOF
	# AppStream metadata: name, description and version in software centers
	# (GNOME Software, KDE Discover) and in tools like AppImageLauncher.
	# Release date: the commit's, the same on all machines.
	# Only tags known to appstreamcli 0.15 (Ubuntu 22.04, where the release is
	# built): no <developer> or url type="vcs-browser", which make it fail.
	reldate=$(git -C "$root" log -1 --format=%cs 2>/dev/null || date +%F)
	mkdir -p "$appdir/usr/share/metainfo"
	cat >"$appdir/usr/share/metainfo/$appid.appdata.xml" <<-EOF
		<?xml version="1.0" encoding="UTF-8"?>
		<component type="desktop-application">
		  <id>$appid</id>
		  <metadata_license>CC0-1.0</metadata_license>
		  <project_license>GPL-3.0-or-later</project_license>
		  <url type="homepage">https://github.com/azzlabs/cue-blaster</url>
		  <url type="bugtracker">https://github.com/azzlabs/cue-blaster/issues</url>
		  <name>$name</name>
		  <summary>Cue player for theatre shows and live events</summary>
		  <summary xml:lang="it">Riproduttore di cue audio e video per spettacoli ed eventi</summary>
		  <developer_name>azzlabs</developer_name>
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
		    <keyword xml:lang="it">teatro</keyword>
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
	# they are printed first. The validation also checks that the URLs in the
	# metadata are reachable (url-not-reachable): the repository must be public.
	if command -v appstreamcli >/dev/null; then
		step "AppStream validation"
		appstreamcli validate-tree --explain "$appdir" || warn "appstreamcli reports problems (above): appimagetool will stop"
	fi
	ln -s usr/bin/cueblaster "$appdir/AppRun"
	tool=$(command -v appimagetool || true)
	if [[ -z "$tool" ]]; then
		tool="$work/appimagetool"
		url="https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-$arch.AppImage"
		step "Downloading appimagetool"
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
	echo "unsupported system: $(uname -s)" >&2
	exit 1
	;;
esac

step "Done in $((SECONDS - start)) s, packages in $dist:"
ls -lh "$dist"
