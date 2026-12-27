# Cue Blaster

Desktop music player and cue launcher for shows and events, written in Go with a Fyne interface.

- Track collections (like playlists) gathered in a show file.
- Several tracks playing at once, each with volume, fade-in/fade-out, start/end points and optional chaining.
- GO button for sequential launching, stop / hard stop / panic.
- Per-track compressor and automatic loudness leveling.
- Images and videos as cues, on separate output windows (borderless / fullscreen).
- App settings: defaults for new cues and new shows, theme and scale, remappable keyboard shortcuts.
- Interface in English and Italian.
- (v2) Network control: a slave instance drives the master, audio streaming, web interface.

Platforms: macOS, Windows, Linux. Audio formats: WAV, MP3, FLAC, OGG Vorbis; images and video through libVLC 3 (included in the macOS and Windows packages).

The user guides are in [docs/en/](docs/en/README.md) (in Italian in [docs/it/](docs/it/README.md)), the specifications in [specs/](specs/README.md).

## Development

The complete step-by-step guide for macOS, Windows and Linux is in [docs/en/building.md](docs/en/building.md).

Requirements: Go (the version stated in `go.mod`, currently 1.27.5), a C toolchain (cgo, required by Fyne and miniaudio).

- macOS: Xcode Command Line Tools
- Linux: `gcc`, `libgl1-mesa-dev`, `xorg-dev`, `libasound2-dev`
- Windows: MSYS2 / MinGW-w64

```sh
make run                          # start the app
make test                         # tests
make lint                         # golangci-lint (or go vet)
make spike-video FILE=video.mov   # M0 video prototype (requires VLC 3 installed)
make package                      # package for the current system in dist/ (requires `fyne`)
make icon                         # regenerate the icon from assets/icon.svg
```

The `fyne` command is installed with `go install fyne.io/tools/cmd/fyne@v1.7.5` (the same version used by CI). Packages for all systems are built on GitHub Actions: a `vX.Y.Z` tag creates the release with the packages attached. The version (`major.minor.patch`) comes from the `VERSION` file plus the number of commits since: see [docs/en/building.md](docs/en/building.md#version).

libVLC is loaded at runtime (no headers or libraries needed to build): during development it is looked up in the VLC installation (`/Applications/VLC.app`, `C:\Program Files\VideoLAN\VLC`, `libvlc.so.5`) or in the folder given by `CUEBLASTER_LIBVLC`. The packages include it with only the plugins listed in `scripts/vlc-plugins.txt`: `make package` takes it from `VLC_DIR` (downloadable with `scripts/fetch-vlc.sh <folder>`, with pinned version and checksum) or from `/Applications/VLC.app`.

## License

Copyright (C) 2026 azzlabs

Cue Blaster is free software: you can redistribute it and/or modify it under the terms of the GNU General Public License as published by the Free Software Foundation, either version 3 of the License, or (at your option) any later version. It is distributed in the hope that it will be useful, but without any warranty. See [LICENSE](LICENSE).

The source code is at <https://github.com/azzlabs/cue-blaster>; every GitHub release also has the source archives of that version. The licenses of the software the app is built with are in [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt) (regenerate it with `make notices` after changing `go.mod`).

Every package includes `LICENSE` and `THIRD-PARTY-NOTICES.txt`, and the app shows both in Help → License. The macOS and Windows packages also include libVLC and some of its plugins, distributed unmodified under the GNU LGPL 2.1 or later (see `VLC-NOTICE.txt` next to the library). The Go libraries keep their own licenses (MIT, BSD, ISC, Apache 2.0, public domain), all compatible with the GPLv3.
