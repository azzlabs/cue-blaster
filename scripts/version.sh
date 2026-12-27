#!/usr/bin/env bash
# Versione di Cue Blaster, calcolata da VERSION e dalla storia git
# (vedi docs/it/compilazione.md#versione).
#
#   scripts/version.sh           # x.y.z, es. 1.2.4
#   scripts/version.sh --build   # numero di build: commit totali fino a HEAD
#
# VERSION contiene major.minor.patch del commit che l'ha modificato per
# ultimo; ogni commit successivo aggiunge 1 alla patch. La versione dipende
# solo dal commit, quindi è la stessa su macOS, Windows e Linux, in locale e
# in CI. Con VERSION modificato e non ancora committato vale il suo valore.
#
# Serve la storia completa: in un clone superficiale (CI con fetch-depth 1)
# il conteggio sarebbe sbagliato e lo script si ferma.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
base=$(tr -d ' \t\r\n' <"$root/VERSION")
if [[ ! "$base" =~ ^([0-9]+)\.([0-9]+)\.([0-9]+)$ ]]; then
	echo "VERSION non valida: '$base' (serve major.minor.patch, es. 1.3.0)" >&2
	exit 1
fi
major=${BASH_REMATCH[1]} minor=${BASH_REMATCH[2]} patch=${BASH_REMATCH[3]}

g() { git -C "$root" "$@"; }

# Sorgenti in un repository ma senza il comando git (per esempio la shell
# UCRT64 di MSYS2 senza il PATH di Windows): fermarsi, altrimenti patch e
# build sarebbero sbagliate senza che nessuno se ne accorga.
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
	# VERSION modificato a mano e non committato: vale così com'è.
	if [[ -n "$last" ]] && g diff --quiet HEAD -- VERSION; then
		since=$(g rev-list --count "$last..HEAD")
	fi
fi
echo "$major.$minor.$((patch + since))"
