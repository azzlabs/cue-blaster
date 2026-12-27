#!/usr/bin/env bash
# Copies libVLC and the plugins listed in scripts/vlc-plugins.txt into a
# package folder (see specs/08-video.md#distribution).
#
#   scripts/bundle-vlc.sh <VLC folder> <destination>
#
# <VLC folder>: on macOS VLC.app/Contents/MacOS, on Windows the folder
# extracted from the VLC 7z (scripts/fetch-vlc.sh prepares both).
# Result: <destination>/libvlc.*, libvlccore.*, plugins/, VLC-COPYING.txt.
set -euo pipefail

src=${1:?VLC folder}
dst=${2:?destination}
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
	echo "libVLC not found in $src" >&2
	exit 1
fi
[[ -n "$license" ]] && cp "$license" "$dst/VLC-COPYING.txt"
cat >"$dst/VLC-NOTICE.txt" <<-EOF
	This folder contains libVLC and some of its plugins (VideoLAN,
	https://www.videolan.org/vlc/), distributed under the GNU LGPL 2.1 or
	later, unmodified. Sources: https://download.videolan.org/pub/videolan/vlc/
	Cue Blaster loads it at runtime to show images and videos.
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
echo "libVLC: $n plugins copied to $dst ($(du -sh "$dst" | cut -f1))"
[[ -n "$missing" ]] && echo "  not present on this system: $missing"
exit 0
