#!/usr/bin/env bash
# Cue Blaster version, computed from VERSION and the git history
# (see docs/en/building.md#version).
#
#   scripts/version.sh           # x.y.z, e.g. 1.2.4
#   scripts/version.sh --build   # build number: total commits up to HEAD
#
# VERSION contains major.minor.patch of the commit that last changed
# it; every following commit adds 1 to the patch. The version depends
# only on the commit, so it is the same on macOS, Windows and Linux, locally and
# in CI. With VERSION changed and not yet committed, its value applies.
#
# The full history is needed: in a shallow clone (CI with fetch-depth 1)
# the count would be wrong and the script stops.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
base=$(tr -d ' \t\r\n' <"$root/VERSION")
if [[ ! "$base" =~ ^([0-9]+)\.([0-9]+)\.([0-9]+)$ ]]; then
	echo "VERSION non valida: '$base' (serve major.minor.patch, es. 1.3.0)" >&2
	exit 1
fi
major=${BASH_REMATCH[1]} minor=${BASH_REMATCH[2]} patch=${BASH_REMATCH[3]}

g() { git -C "$root" "$@"; }

# Sources in a repository but without the git command (for example MSYS2's
# UCRT64 shell without the Windows PATH): stop, otherwise patch and
# build would be wrong without anyone noticing.
if [[ -e "$root/.git" ]] && ! command -v git >/dev/null; then
	echo "git non trovato: serve per calcolare la versione (MSYS2: pacman -S git, oppure MSYS2_PATH_TYPE=inherit)" >&2
	exit 1
fi

ingit=false
if g rev-parse --verify -q HEAD >/dev/null 2>&1; then
	ingit=true
	if [[ "$(g rev-parse --is-shallow-repository)" == true ]]; then
		echo "clone superficiale: serve la storia completa (git fetch --unshallow, in CI fetch-depth: 0)" >&2
		exit 1
	fi
fi

if [[ "${1:-}" == --build ]]; then
	if $ingit; then g rev-list --count HEAD; else echo 1; fi
	exit 0
fi

since=0
if $ingit; then
	last=$(g log -1 --format=%H -- VERSION)
	# VERSION changed by hand and not committed: it applies as it is.
	if [[ -n "$last" ]] && g diff --quiet HEAD -- VERSION; then
		since=$(g rev-list --count "$last..HEAD")
	fi
fi
echo "$major.$minor.$((patch + since))"
