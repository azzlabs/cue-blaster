# 01 — Architecture

## Goals

- **Reliability on stage above all**: no clicks, no audio dropouts, no UI freezes while audio is playing. An error on one cue (missing file, corrupt file) must never stop the others.
- **Instant start**: a cue must start playing with minimal perceived latency (target < 20 ms from command to output).
- **Simple installation**: one package per operating system, with no separate dependencies to install. For audio the binary is enough; for images and video the package includes libVLC (on Linux the system one is used). See [08](08-video.md#technical-notes-and-risks).
- **Portable show**: copying the show folder (`.cueshow` file + media) to another computer, everything works.
- **Audio is in charge**: even for video cues the time reference is the audio engine; video syncs to it.

## Stack

| Area              | Choice                                               | Notes                                                                                         |
| ----------------- | ---------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| Language          | Go (latest stable, ≥ 1.24)                           |                                                                                               |
| UI                | Fyne v2 (≥ 2.6)                                      | UI updates from goroutines go through `fyne.Do`                                               |
| Audio output      | `github.com/gen2brain/malgo` (miniaudio)             | CoreAudio / WASAPI / ALSA-PulseAudio-PipeWire; device enumeration and selection               |
| Decoding          | decoders from `github.com/gopxl/beep/v2`             | `wav`, `mp3` (go-mp3), `flac` (mewkiz/flac), `vorbis` (jfreymuth/oggvorbis); all seekable     |
| Resampling        | `beep.Resample` (high quality) or our own resampler  | To bring every file to the device sample rate                                                 |
| Mixer, fade, DSP  | **our own code** (`internal/engine`, `internal/dsp`) | beep's mixer is not enough: we need independent voices, frame-accurate ramps and meters       |
| Loudness          | our own code (`internal/loudness`)                   | ITU-R BS.1770-4, verified with the EBU Tech 3341 test signals                                 |
| Video and images  | **libVLC 3.0.x**, loaded **at runtime** with `github.com/ebitengine/purego` | Our own minimal bindings (`internal/video/vlc`). If libVLC is missing, video features are disabled. From milestone M8 |
| Native windows    | our own per-OS code (`internal/winctl`)              | Screens, position, borders, fullscreen: Fyne does not expose them                             |
| MIDI              | `gitlab.com/gomidi/midi/v2` + `rtmididrv` (cgo)      | Input only, from M11 (see [10](10-external-control.md))                                      |
| OSC               | our own code (`internal/control/osc`)                | UDP server, OSC 1.0, from M11                                                                 |
| Show file         | JSON (`encoding/json`)                               | Human-readable, versioned with a `version` field                                              |
| App settings      | `fyne.Preferences`                                   | Audio device, buffer, recent files, theme                                                     |
| Tests             | `go test`, `testify` optional                        | The engine is tested with offline rendering (no device)                                       |
| Lint              | `golangci-lint`                                      |                                                                                               |
| Packages          | `fyne package` (`scripts/package.sh`)                | Universal `.app` for macOS (ad-hoc signed), `.exe` for Windows, tarball and AppImage for Linux. Each system is built on its own GitHub Actions runner (`release.yml`, on `vX.Y.Z` tags). Every package includes `LICENSE` (GPL-3.0-or-later) and `THIRD-PARTY-NOTICES.txt`; the copyright notice is in `Info.plist` (macOS) and in the exe version resource (Windows, with `rcedit`), the license and the project URLs in the AppStream metadata (Linux) |

## Repository layout

```
cue-blaster/
├── specs/                    # these specifications
├── docs/                     # user guides, one folder per language (it/, en/)
├── cmd/
│   └── cueblaster/           # main: app startup, module wiring
├── internal/
│   ├── show/                 # data model (Show, Collection, Cue), load/save, format migrations
│   ├── decode/               # file opening, format detection, decoders → float32 PCM stream
│   ├── engine/               # device, mixer, voices, commands, meters, offline render for tests
│   ├── dsp/                  # pure DSP blocks: fade ramps/curves, compressor, limiter, dB conversions
│   ├── loudness/             # BS.1770 measurement (integrated, true peak), analysis cache
│   ├── waveform/             # waveform summary (min/max per block) and its encoding
│   ├── media/                # media cache: audio extracted from videos, thumbnails; keys and LRU cleanup
│   ├── video/                # per-window libVLC player, fade to black, sync with the audio clock
│   ├── winctl/               # native per-OS code: screen list, geometry, borders, fullscreen
│   ├── core/                 # command core: definition of commands, edits and events (serializable),
│   │                         #   in-order execution, show version, undo/redo
│   ├── control/              # MIDI and OSC input (M11): devices, decoding, routing to the core
│   ├── remote/               # (v2) network server and client: mDNS, pairing, WebSocket, files, audio streaming
│   ├── web/                  # (M11h) HTTPS server, PIN and sessions, WebSocket and static page (HTML, CSS, jQuery) via go:embed
│   ├── player/               # show control logic: playhead, GO, chaining, panic
│   │                         #   turns user actions into commands for the audio engine and video
│   └── ui/                   # windows, panels, custom widgets (meter, waveform, timeline),
│                             #   output windows and the "Video outputs" panel
├── assets/                   # graphic sources (icon.svg)
├── tools/mkicon/             # generates cmd/cueblaster/Icon.png from assets/icon.svg
├── scripts/package.sh        # package for the current system (make package, release.yml)
├── scripts/third-party-notices.sh  # writes THIRD-PARTY-NOTICES.txt (make notices)
├── license.go                # root package cueblaster: embeds LICENSE and THIRD-PARTY-NOTICES.txt
├── testdata/                 # short audio files for tests
├── Makefile
└── go.mod
```

Dependency rules: `ui → core → player → engine → dsp`; `remote → core`; `control → core`; `player → show`; `player → video → winctl`; `engine → decode`; `loudness → decode, dsp`; `core → waveform → decode`; `media → video` (extraction). The audio engine knows nothing about the show model, the UI or video; it only receives numeric parameters and exposes the voice clock.

The player talks to the audio engine and video through **interfaces**: this way the player can be tested with fake implementations, and the app also works without libVLC (video features disabled).

### Command core

The UI **never calls** the player, engine or model directly. Every user action becomes:

- a **command** (GO, start/stop cue, panic, master volume, open video window…), or
- a field-level **edit** of the model (add cue, change `fade_out` of cue X, reorder…), the same unit used by undo/redo,

both JSON-serializable Go structs, sent to the **core** (`internal/core`). The core executes them one at a time, in order, on its own goroutine, increments the **show version** and publishes **events** the UI subscribes to. The UI updates only from events and from the live state snapshot.

This way, in v2 the network ([09](09-network.md)) is just another source of commands and another event listener: on the slave the same UI talks to a remote core with the same interface.

## Components and flows

```
┌───────────────┐  user actions  ┌───────────────┐  commands (channel) ┌────────────────────────┐
│      UI       │ ─────────────▶ │    player     │ ──────────────────▶ │        engine          │
│    (Fyne)     │ ◀───────────── │ (show control)│ ◀────────────────── │  mixer + voices + DSP  │
└───────────────┘  state/events  └───────────────┘  events (voice ended,│                        │
        ▲                                │           error, position)    │  miniaudio callback    │
        │ meter snapshot (30 Hz)         ▼                               └───────────┬────────────┘
        └────────────────────────── show (model) ◀── load/save JSON                  │ PCM
                                                                         ┌───────────▼────────────┐
                                                        reader goroutine │ decode: file → buffer  │
                                                                         └────────────────────────┘
        player ── commands (start, fade to black, seek, rate) ──▶ video (libVLC) ──▶ output windows
               ◀── video position ────────────────────────────                  (native Fyne handle)
```

### Threads and concurrency

- **Audio thread** (miniaudio callback): calls the mixer to fill a block of frames. Strict rules: no allocations, no blocking locks, no I/O, no logging. It reads commands from a channel with a non-blocking `select` at the start of each block. On macOS and Linux, on its first call, the callback blocks on its own thread the **SIGURG** signal, which the Go runtime uses for asynchronous goroutine preemption. If the signal hits the driver's I/O thread while it waits for the next cycle, CoreAudio loses sync and drops audio for tens or hundreds of milliseconds (glitches), even if the callback is on time and the samples are correct. The callback remains preemptible at safe points, and lasts a few microseconds.
- **Reader goroutines** (one per active voice): decode from disk and fill the voice's ring buffer, staying at least 2 s ahead. The audio thread reads only from the ring buffer.
- **Player goroutine**: receives engine events (voice ended, error, chaining point reached) and makes show control decisions.
- **UI**: a ~30 Hz ticker reads an atomic snapshot of positions and meters published by the engine and updates widgets with `fyne.Do`.
- **Video**: libVLC has its own decoding and rendering threads. libVLC calls that may block (opening media, stop) are never made from the UI thread or the audio thread, but from a dedicated goroutine per window. A sync goroutine compares audio and video positions every 500 ms.

### Fast cue start

When a collection is opened, the **first few seconds** of every cue (default 3 s from the start point) are **pre-decoded** into memory. On GO the voice starts immediately from this buffer while the reader goroutine opens the file and continues. Memory per cue is small (3 s stereo float32 at 48 kHz ≈ 1.1 MB).

## Non-functional requirements

- Command → output latency ≈ 25 ms with the default buffer (**1024 frames** at 48 kHz ≈ 21 ms, plus driver latency). Buffer configurable from **Audio → Buffer** (128–2048): with dedicated audio interfaces it can go down to 256 (≈ 5 ms).
  - Note M0–M5 (macOS, Mac mini M4): the glitches at 256 and 512 frames, which seemed tied to first playback, were caused by Go runtime preemption signals on the audio thread (see *Audio thread* above), more likely the more Go code runs in the callback and the shorter the period. The callback recorded no delays: the defect only shows when capturing audio downstream with `audioprobe -tap`. The default stays at 1024 for margin.
- At least **32 simultaneous voices** without underruns on a mid-range laptop.
- Device underruns counted and shown in the status bar.
- The UI stays responsive during loudness analysis and loading: these tasks run in the background with progress.
- No data loss: recovery autosave every 60 s, only if there are unsaved changes.
  - The file sits next to the show (`.cueshow.autosave`). For the untitled show it sits in the app data folder (`untitled.cueshow.autosave`).
  - It is deleted on save, when discarding changes (new show, opening another) and on normal exit. If it still exists and is newer than the show, the app did not exit cleanly.
  - In that case it is offered when opening the show, or at startup for the untitled show. Restoring it leaves the show unsaved; discarding it deletes the file.
- Structured logs (`log/slog`) to a file in the user's config folder.
- Video: 1080p at 60 fps on a mid-range laptop with hardware decoding; audio/video offset within ±40 ms at steady state.
