#!/usr/bin/env bash
# Copia libVLC e i plugin elencati in scripts/vlc-plugins.txt in una cartella
# del pacchetto (vedi specs/08-video.md#distribuzione).
#
#   scripts/bundle-vlc.sh <cartella VLC> <destinazione>
#
# <cartella VLC>: su macOS VLC.app/Contents/MacOS, su Windows la cartella
# estratta dal 7z di VLC (scripts/fetch-vlc.sh le prepara entrambe).
# Risultato: <destinazione>/libvlc.*, libvlccore.*, plugins/, VLC-COPYING.txt.
set -euo pipefail

src=${1:?cartella di VLC}
dst=${2:?destinazione}
list="$(cd "$(dirname "$0")" && pwd)/vlc-plugins.txt"

if [[ -f "$src/lib/libvlc.dylib" ]]; then # macOS
	ext=dylib
	mkdir -p "$dst"
	cp -L "$src/lib/libvlc.dylib" "$src/lib/libvlccore.dylib" "$dst/"
	license=$(find "$src/../Resources" -maxdepth 1 -iname 'COPYING*' 2>/dev/null | head -n1 || true)
elif [[ -f "$src/libvlc.dll" ]]; then # Windows
	ext=dll
	mkdir -p "$dst"
	cp "$src/libvlc.dll" "$src/libvlccore.dll" "$dst/"
	license=$(find "$src" -maxdepth 1 -iname 'COPYING*' | head -n1 || true)
else
	echo "libVLC non trovata in $src" >&2
	exit 1
fi
[[ -n "$license" ]] && cp "$license" "$dst/VLC-COPYING.txt"
cat >"$dst/VLC-NOTICE.txt" <<-EOF
	Questa cartella contiene libVLC e alcuni suoi plugin (VideoLAN,
	https://www.videolan.org/vlc/), distribuiti sotto GNU LGPL 2.1 o
	successiva, senza modifiche. Sorgenti: https://download.videolan.org/pub/videolan/vlc/
	Cue Blaster la carica a runtime per mostrare immagini e video.
EOF

wanted=$(sed 's/#.*//' "$list" | tr -s ' \t' '\n' | sed '/^$/d' | sort -u)
found=""
n=0
while IFS= read -r f; do
	mod=$(basename "$f")
	mod=${mod#lib}
	mod=${mod%_plugin.$ext}
	if grep -qxF "$mod" <<<"$wanted"; then
		rel=${f#"$src/plugins/"}
		mkdir -p "$dst/plugins/$(dirname "$rel")"
		cp "$f" "$dst/plugins/$rel"
		found+="$mod"$'\n'
		n=$((n + 1))
	fi
done < <(find "$src/plugins" -name "*_plugin.$ext")

missing=$(comm -23 <(echo "$wanted") <(echo -n "$found" | sort -u) | tr '\n' ' ')
echo "libVLC: $n plugin copiati in $dst ($(du -sh "$dst" | cut -f1))"
[[ -n "$missing" ]] && echo "  non presenti su questo sistema: $missing"
exit 0
