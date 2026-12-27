#!/usr/bin/env bash
# Writes THIRD-PARTY-NOTICES.txt: the licenses of the software compiled into
# Cue Blaster (Go modules linked on macOS, Windows and Linux, the Go standard
# library, the fonts embedded by Fyne, jQuery in the web page), as their
# licenses require for binary distribution. The packages include it next to
# LICENSE, and the app shows it in Help → License.
#
#   scripts/third-party-notices.sh           # rewrites THIRD-PARTY-NOTICES.txt
#   scripts/third-party-notices.sh --check   # exit 1 if the file is out of date
#
# Run it after changing go.mod (adding, removing or updating a dependency).
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
out="$root/THIRD-PARTY-NOTICES.txt"
cd "$root"

# Extra license files inside a module, besides the root one and those in the
# folders of the compiled packages: the fonts Fyne embeds in its theme.
extra_dirs() {
	case "$1" in
	fyne.io/fyne/v2) echo "theme/font" ;;
	esac
}

license_files() { # $1 folder: license-like files directly inside it
	find "$1" -maxdepth 1 -type f \( -iname 'licen[cs]e*' -o -iname 'copying*' -o -iname 'unlicense*' -o -iname 'notice*' \) 2>/dev/null | LC_ALL=C sort
}

rule() { printf '%s\n' "================================================================================"; }

# Module folder → folders of its compiled packages, for every system.
pkgs=$(for os in darwin linux windows; do
	GOOS=$os CGO_ENABLED=1 go list -deps -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}|{{.Dir}}{{end}}{{end}}' ./cmd/cueblaster
done | tr '\\' '/' | LC_ALL=C sort -u) # Windows: go prints C:\…\… paths
modules=$(cut -d'|' -f1 <<<"$pkgs" | LC_ALL=C sort -u)

# The Go license: in GOROOT, or one folder up (Homebrew).
golicense=""
for f in "$(go env GOROOT)/LICENSE" "$(go env GOROOT)/../LICENSE"; do
	[[ -f "$f" ]] && golicense=$f && break
done
[[ -n "$golicense" ]] || { echo "Go LICENSE not found near $(go env GOROOT)" >&2; exit 1; }

generate() {
	cat <<-EOF
		Cue Blaster — third-party notices

		Cue Blaster is free software under the GNU General Public License version 3
		or later (see LICENSE). It is built with the software listed below, each
		under its own license, reproduced here as those licenses require.

		The macOS and Windows packages also include libVLC and some of its plugins
		(VideoLAN, https://www.videolan.org/vlc/), distributed unmodified under the
		GNU LGPL 2.1 or later: see VLC-NOTICE.txt next to the library.

	EOF

	rule
	echo "Go standard library and runtime"
	rule
	echo
	tr -d '\r' <"$golicense"
	echo

	for m in $modules; do
		read -r version dir < <(go list -m -f '{{.Version}} {{.Dir}}' "$m" | tr '\\' '/')
		rule
		echo "$m $version"
		rule
		files=$(license_files "$dir")
		# Licenses in the folders of the compiled packages (bundled C code, …).
		while IFS='|' read -r pm pd; do
			[[ "$pm" == "$m" && "$pd" != "$dir" ]] && files+=$'\n'$(license_files "$pd")
		done <<<"$pkgs"
		for x in $(extra_dirs "$m"); do
			files+=$'\n'$(license_files "$dir/$x")
		done
		while IFS= read -r f; do
			[[ -z "$f" ]] && continue
			echo
			[[ "$(dirname "$f")" != "$dir" ]] && echo "--- ${f#"$dir/"}" && echo
			tr -d '\r' <"$f"
		done < <(LC_ALL=C sort -u <<<"$files")
		echo
	done

	rule
	echo "jQuery 3.7.1 (internal/web/static/jquery.min.js)"
	rule
	echo
	cat <<-'EOF'
		Copyright OpenJS Foundation and other contributors, https://openjsf.org/

		Permission is hereby granted, free of charge, to any person obtaining
		a copy of this software and associated documentation files (the
		"Software"), to deal in the Software without restriction, including
		without limitation the rights to use, copy, modify, merge, publish,
		distribute, sublicense, and/or sell copies of the Software, and to
		permit persons to whom the Software is furnished to do so, subject to
		the following conditions:

		The above copyright notice and this permission notice shall be
		included in all copies or substantial portions of the Software.

		THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
		EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
		MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND
		NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE
		LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION
		OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION
		WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
	EOF
}

if [[ "${1:-}" == "--check" ]]; then
	# CRs ignored: a Windows checkout (core.autocrlf) may turn LF into CRLF.
	if ! diff -q <(generate) <(tr -d '\r' <"$out") >/dev/null 2>&1; then
		echo "THIRD-PARTY-NOTICES.txt is out of date: run scripts/third-party-notices.sh" >&2
		exit 1
	fi
	echo "THIRD-PARTY-NOTICES.txt is up to date"
else
	generate >"$out"
	echo "wrote $out ($(wc -l <"$out" | tr -d ' ') lines)"
fi
