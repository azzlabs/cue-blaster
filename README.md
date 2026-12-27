# Cue Blaster

**Open-source cue player and show control for theatre, concerts and live events.** Build your show from audio, image and video cues, then run it with a single GO button — on macOS, Windows and Linux.

[![CI](https://github.com/azzlabs/cue-blaster/actions/workflows/ci.yml/badge.svg)](https://github.com/azzlabs/cue-blaster/actions/workflows/ci.yml)
[![Latest release](https://img.shields.io/github/v/release/azzlabs/cue-blaster)](https://github.com/azzlabs/cue-blaster/releases/latest)
[![License: GPL v3+](https://img.shields.io/badge/license-GPL--3.0--or--later-blue)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/azzlabs/cue-blaster)](go.mod)
![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-lightgrey)

> [!IMPORTANT]
> **This project is entirely vibe-coded with [Claude](https://www.anthropic.com/claude).** Every line of code, test, spec and guide was written through AI-assisted development, with a human directing, testing and deciding. You are welcome to use it, fork it and extend it — issues and pull requests are appreciated — but it is provided **as-is**, without warranty or guaranteed support. Rehearse with it before you trust it in front of an audience.

![Cue Blaster: cue list, Now playing panel and inspector](assets/screenshots/main-dark.png)

## What it is

Cue Blaster is a desktop **cue launcher**: a playlist-like player built for the people running sound and projections at a show. You organize tracks, sound effects, images and videos into **collections** (Act 1, Walk-in music, Effects…), set how each one should start, fade and end, and on the night you press **GO** — the next cue plays and the playhead moves on. Several cues can play at once, any cue can be fired directly, and a panic button stops everything cleanly.

Think of it as a lightweight, cross-platform cue player in the spirit of dedicated show control software, with a VLC-like interface that is easy to learn.

## Highlights

**Playback built for the stage**
- GO button with playhead, direct start of any cue, several cues playing simultaneously
- Fade-in / fade-out with linear, equal-power and exponential curves; automatic fade at the end of a cue
- **Quick trim**: start and end points set with markers on the waveform, or with `I` / `O` while listening
- **Chaining**: start the next cue after this one (with overlap for crossfades) or together with it (with a delay)
- Stop, hard stop, **panic**, stop only audio or only visuals, pause everything
- Exclusivity rules (a cue can stop the others, or stop when another starts), loops, colors and notes
- **Show mode** locks editing during the performance; autosave and crash recovery

**Sound you can trust**
- Own real-time audio engine: frame-accurate fades, no clicks, about 25 ms from GO to sound with the default buffer (less on dedicated audio interfaces)
- **Loudness analysis** (ITU-R BS.1770 / EBU R128) and **automatic leveling** to a LUFS target
- Per-cue **compressor** and **10-band graphic EQ**, with presets; safety **master limiter**
- **Headphone preview** on a second audio device, plus "room in phones" to monitor the PA mix
- WAV, MP3, FLAC and OGG Vorbis

**Images and video**
- Image, video and slideshow cues on separate **output windows** for projectors and LED walls
- Borderless "projector" fullscreen, multi-screen, per-cue framing, zoom and brightness
- **Mirror outputs**, collection backgrounds, crossfading slideshows from a folder
- Video audio goes through the same engine (fades, leveling, compressor) and the picture follows the audio clock

**Remote and external control**
- **MIDI**: a trigger per cue, global commands mapped to pads and faders, **MIDI cues** that send messages to mixers and other software
- **OSC** addresses for GO, stop, cues, collections and master volume (TouchOSC, Companion…)
- **Web interface** for phones and tablets: GO, stop, cue list and volume, protected by PIN over HTTPS

**Made for real use**
- Remappable keyboard shortcuts, dark and light themes, adjustable interface size
- English and Italian interface, built-in user guide (Help → Cue Blaster guide)
- Portable show files: copy the folder, open it anywhere; missing files can be relinked in bulk

![Graphic EQ and compressor in the inspector, light theme](assets/screenshots/eq-compressor-light.png)

## How it works

- **Shows and collections.** A show (`.cueshow`, plain JSON) holds collections; a collection is an ordered list of cues; a cue is an audio file and/or a visual, plus everything about how to play it.
- **Command core.** The interface never touches the audio engine directly: every action is a command or an edit sent to a core that runs them in order, keeps undo/redo and publishes events. MIDI, OSC and the web interface use the same commands.
- **Audio engine.** Written in Go on top of [miniaudio](https://miniaud.io/): independent voices, frame-accurate fades, a pre-decoded start of every cue for instant playback, and a final limiter per output.
- **Video.** [libVLC](https://www.videolan.org/vlc/libvlc.html) is loaded at runtime and draws into the output windows; it plays no sound. The audio of videos is extracted and played by the engine, and the picture is kept in sync with it.
- **Interface.** Built with [Fyne](https://fyne.io/), one codebase for the three systems.

The full specifications are in [specs/](specs/README.md).

## Download

Get the package for your system from the **[Releases](https://github.com/azzlabs/cue-blaster/releases)** page:

| System | File | Notes |
| --- | --- | --- |
| macOS (Intel and Apple Silicon) | `CueBlaster-<version>-macos.zip` | Not signed with an Apple certificate: on first start use System Settings → Privacy & Security → **Open Anyway** |
| Windows | `CueBlaster-<version>-windows-amd64.zip` | Extract and run `Cue Blaster.exe`; SmartScreen may ask once (**More info → Run anyway**) |
| Linux | `CueBlaster-<version>-linux-x86_64.AppImage` or `.tar.xz` | Images and videos need the system's VLC 3 (`libvlc5`, `vlc-plugin-base`) |

On macOS and Windows everything, libVLC included, is inside the package. Step-by-step instructions: [Installation](docs/en/installation.md).

## User guides

- [Installation](docs/en/installation.md) · [Preparing a show](docs/en/preparing-a-show.md) · [On stage](docs/en/on-stage.md) · [Images and video](docs/en/images-and-video.md) · [Settings](docs/en/settings.md) · [External control](docs/en/external-control.md) · [Web interface](docs/en/web-interface.md)
- Guide in italiano: [docs/it/](docs/it/README.md)

## Build from source

You need Go (the version in `go.mod`) and a C toolchain for cgo: Xcode Command Line Tools on macOS, MSYS2 / MinGW-w64 on Windows, `gcc libgl1-mesa-dev xorg-dev libasound2-dev` on Linux.

```sh
make run       # start the app
make test      # run the tests
make lint      # golangci-lint, or go vet
make package   # package for the current system in dist/ (needs the fyne tool)
```

libVLC is loaded at runtime, so building needs no VLC headers; to try video cues in development, install VLC 3. Packaging, versioning and troubleshooting are covered in the [build guide](docs/en/building.md). Packages for all systems are built by GitHub Actions when a `vX.Y.Z` tag is pushed.

## Roadmap

The next big step (v2) is **network control**: a second computer running Cue Blaster drives the one connected to the PA, uploads files to it and receives its audio stream. See the [roadmap](specs/07-roadmap.md).

## License

Copyright (C) 2026 azzlabs

Cue Blaster is free software: you can redistribute it and/or modify it under the terms of the GNU General Public License as published by the Free Software Foundation, either version 3 of the License, or (at your option) any later version. It is distributed in the hope that it will be useful, but without any warranty. See [LICENSE](LICENSE).

The source code is at <https://github.com/azzlabs/cue-blaster>; every GitHub release also has the source archives of that version. The licenses of the software the app is built with are in [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt) (regenerate it with `make notices` after changing `go.mod`).

Every package includes `LICENSE` and `THIRD-PARTY-NOTICES.txt`, and the app shows both in Help → License. The macOS and Windows packages also include libVLC and some of its plugins, distributed unmodified under the GNU LGPL 2.1 or later (see `VLC-NOTICE.txt` next to the library). The Go libraries keep their own licenses (MIT, BSD, ISC, Apache 2.0, public domain), all compatible with the GPLv3.
