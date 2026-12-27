# 07 — Roadmap

Milestones in development order. Each one ends with something usable and tested. One "Step Mx - …" commit per milestone.

## Versions

Versions are `major.minor.patch`. The patch grows by itself with every commit; minor and major are changed in the `VERSION` file (see [building](../docs/en/building.md#version) and the rules in [`CLAUDE.md`](../CLAUDE.md#versions)). From now on every milestone brings a new minor.

Versions up to 1.2.0 were assigned afterwards, when automatic versioning did not exist yet: they group the milestones into the distributed builds. Those of future milestones are indicative: if something else comes first, the numbers shift.

| Version | Content | Build, date |
| --- | --- | --- |
| 0.1.0 | M0 — Foundations | 09/12 |
| 0.2.0 | M1 — Audio engine | 09/12 |
| 0.3.0 | M2 — Shows and collections (first MVP) | 09/12 |
| 0.4.0 | M3 — Cue properties | 09/12 |
| 0.5.0 | M4 — GO and chaining | 09/12 |
| 0.6.0 | M5 — Loudness and leveling | 09/12 |
| 0.6.1 | Fix for audio glitches (SIGURG on the audio thread) | 10/12 |
| 0.7.0 | M6 — Dynamics | 10/12 |
| 0.8.0 | M7 — Polish and distribution (first packages) | 10/12 |
| 0.9.0 | M8a–M8f — Images, video, output windows, app settings | 11/12 |
| **1.0.0** | M9–M11c — chains, preview, MIDI and OSC, EQ, collapsible panels; in-app guide | first distributed build, 11/12 |
| 1.1.0 | M11d, M11e — framing and brightness, mirror outputs | build of 17/12 |
| 1.1.1 | M11f, M11g — slideshow, MIDI cues; stop audio and stop visuals, mouse wheel on sliders | build of 18/12 |
| 1.2.0 | M11h — web interface, moving the playhead from the web | build of 19/12 |
| 1.2.1 | Windows fixes (MIDI warnings, crash with closed output windows); automatic versioning | 26/12 |
| 1.3.0 | Web interface from the Tools menu (start, stop, status and PIN), hand-picked PIN; settings with tabs on one row, more compact menus and UI; responsiveness on Windows | 27/12 |
| 1.4.0 | English besides Italian: interface, messages, web interface and guides; system language at startup, selector in the settings | 27/12 |
| 1.5.0 | GPL-3.0-or-later license: Help → License window, LICENSE and third-party notices in every package, copyright in the macOS and Windows metadata | 27/12 |
| 1.6.0 | M12 — Protocol and master | to do |
| **2.0.0** | M13 — Slave interface: v2 is usable | to do |
| 2.1.0 | M14 — Audio preview on the slave | to do |
| 2.2.0 | M15 — Audio streaming | to do |

1.1.1 contains new features even though it is a patch: it is an exception among the versions assigned afterwards. Under the current rules it would have been a minor.

## M0 — Foundations

Version **0.1.0**

- Go module, folder structure, `Makefile` (`run`, `test`, `lint`, `package`), `golangci-lint`.
- Fyne window with the empty layout (menu, sidebar, list, active panel, transport, status bar), dark theme.
- Opening the audio device with malgo, device enumeration, test tone from the **Audio → Test tone** menu.
- CI (GitHub Actions) that builds and tests on macOS, Windows and Linux.
- **Video prototype** (throwaway code in `cmd/spike-video`, not in the app): a Fyne window in which libVLC, loaded at runtime with purego, draws a video through the native handle; double click for fullscreen; borderless; moving to a second screen. To be tried on all three systems. It serves to confirm (or change) the choices in [08](08-video.md) before building on them.

## M1 — Audio engine

Version **0.2.0**

- WAV/MP3/FLAC/OGG decoding, channel conversion, resampling.
- Voices with ring buffer and reader goroutine, pre-roll.
- Multi-voice mixer organized by outputs (in v1 only `main`), Start/Stop/Cut/Pause/SetGain/Seek commands, events, per-output master volume.
- Fades with the three curves, start/end points, loop.
- Meters and atomic snapshot.
- Offline render and tests on: voice summing, frame-accurate fades, stop during fade-in, hard stop, loop, end of file.

## M2 — Shows and collections (first usable MVP)

Version **0.3.0**

- **Command core** (`internal/core`): serializable commands, edits and events; the UI goes only through it.
- Model, `.cueshow` save/load with atomic write, relative paths, format version.
- Collections bar (CRUD, reordering), cue list, adding files with dialog and drag & drop.
- Direct start of several cues at once, "Now playing" panel with progress and meters.
- Stop, hard stop, stop all / hard stop all, click/`Enter` toggle.
- Room master volume in the transport bar, with meter and shortcuts.
- Interface strings through a translation file (`it.json`).
- Recent files, confirmation on quit, handling of missing files.

## M3 — Cue properties

Version **0.4.0**

- Complete inspector: volume (live too), fade-in/out and curve, fade at end of cue, loop, notes, color.
- **Quick trim**: start/end fields, waveform computed in the background with draggable markers, `I`/`O` keys while listening, "Listen to start/end".
- Multiple editing, undo/redo, cut/copy/paste between collections.
- Pause/resume (also from the "Now playing" panel).
- Chaining and overlap stay out of the inspector until M4, when they work.

## M4 — GO and chaining

Version **0.5.0**

- Playhead, GO button, complete keyboard shortcuts.
- `after` chaining with overlap (crossfade), indicators in the list.
- GO on an already active cue = restart with fade-out of the previous voice.
- Show mode (editing lock).
- Automatic recovery save.
- Note: Fyne does not generate shortcuts with `Shift` alone (`Shift+letter` arrives as a plain key), so the `Shift` state is tracked by hand for `⇧S`, `⇧P`, `⇧Enter`, `⇧↑/↓`.

## M5 — Loudness and leveling

Version **0.6.0**

- BS.1770-4 measurement (integrated and true peak) with EBU Tech 3341 tests.
- Background analysis with progress and cache in the show file.
- "Level…" command on selection/collection/show, target in the settings.
- **Show settings** window (target, panic fade, fades suggested for new cues) and default target for new shows in the app settings.
- 0.6.1: fix for audio glitches. Go runtime preemption sent SIGURG to the audio thread and on macOS CoreAudio lost sync; the callback now blocks SIGURG on its thread (macOS and Linux). `cmd/audioprobe` to look for gaps in the audio.

## M6 — Dynamics

Version **0.7.0**

- Per-cue compressor with presets and reduction meter.
- Master limiter with indicator and warning.
- "Re-analyze with compressor".
- Note: "Re-analyze with compressor" is a leveling that measures the compressed signal and searches for the gain iteratively (see [06](06-dynamics-and-leveling.md#leveling-through-the-compressor)); with the limiter on, leveling no longer limits the gain on the true peak.

## M7 — Polish and distribution

Version **0.8.0**

- Bulk relinking of missing files.
- Light theme, graphic polish, icons.
- Packages for macOS (`.app`, ad-hoc signed), Windows (`.exe`), Linux (tarball / AppImage).
- Guides in `docs/`: installation, preparing a show, use on stage.
- Note: each package is built on its own system (`scripts/package.sh`), in CI with the `release.yml` workflow on `vX.Y.Z` tags (or manual run, which leaves the packages as artifacts). On macOS the `.app` is universal (Intel + Apple Silicon) with an ad-hoc signature, not notarized: on first launch "Open Anyway" is needed. The Linux AppImage is built on Ubuntu 22.04 so it also works with older glibc. The app version in the packages comes from `scripts/version.sh` (see [Versions](#versions)), passed to `fyne package`.

## M8 — Images, video and output windows

Version **0.9.0**

Last increment of v1. Details in [08](08-video.md). Delivered in three steps, each with its own commit, plus three polish steps requested during testing:

- **M8a**: libVLC bindings, `internal/winctl` (macOS, Windows, X11), output windows, "Video outputs" panel, image and image + audio cues.
- **M8b**: video cues, audio extraction into the media cache, synchronization.
- **M8c**: packages with libVLC (reduced plugins) and guides.
- **M8d — Interface polish**: scrub on the progress bar in "Now playing", selection on mouse press, sectioned inspector, "Rename…" in the context menu, redesigned GO / stop all / hard stop buttons.
- **M8e — App settings and remappable shortcuts**: Settings window (General, Defaults, Audio, Appearance, On stage, Shortcuts), defaults for new shows and new cues, dark / light / system theme, 32 remappable actions with "Learn".
- **M8f — Collection background, exclusivity and LUFS column**: looping image or video beneath the visual cues, "Stop other cues" / "Stops when another cue starts", effective LUFS column.

- libVLC bindings loaded at runtime (`internal/video/vlc`, purego), library lookup and "video unavailable" mode; `internal/winctl` for the three systems.
- Output windows defined in the show: borderless, fullscreen with double click, screen choice, background, forwarding of GO/panic.
- **Video outputs** panel: open/close, bring here, identify, screen; recovery when a screen is disconnected.
- Image cues (duration or until stopped), image + audio, video.
- Extraction of video audio into the media cache, loudness analysis and waveform on the extracted audio.
- Video sync to the audio clock, fade to black, change through black between cues on the same window.
- Packages updated with libVLC and the required plugins.

## Phase 2, first block — chains, preview, external control

Version **1.0.0**

Three milestones taken from Phase 2, before v2, each with its own commit, plus EQ and collapsible panels requested before manual testing. Together with the in-app guide they make up 1.0.0, the first distributed build.

### M9 — `with` chaining and chains

- `follow: with` with `follow_delay`; start together in the same audio block, delay counted on the voice (see [04](04-cues-and-playback.md#chaining)).
- "Launch" for exclusivity: cues started by the same start do not stop each other (generalizes the `after` chaining exception).
- Chains in the list: vertical bar, ↓ / ⇉ indicators, **Select chain** (menu and double click on the bar).
- Inspector: chaining menu with overlap or delay.
- Tests: `with` with and without delay, pause during the delay, stop before the delay, mixed `with`/`after` chains, playhead after a GO on a chain, exclusivity inside and outside the launch.

### M10 — Headphone preview

- Second output with its own engine, master volume and limiter; device and enabling in the app settings, volume and limiter in the show (see [03](03-audio-engine.md#outputs)).
- "Listen to start/end" in phones; **Start in phones** (`Alt+Enter`, menu, inspector) with 🎧 voices in the "Now playing" panel (see [04](04-cues-and-playback.md#start-in-phones)).
- **Room in phones**: tap on the main bus, ring buffer and adaptive resampling against drift between the two clocks.
- Transport bar: phones master with meter and Room switch; `Cmd/Ctrl+Shift+↑/↓` shortcuts.
- Tests: offline render of the two engines, phones voices excluded from playhead, chaining and exclusivity; stop all on both; adaptive resampler with simulated clocks (±0.1 % drift, underrun/overrun) without discontinuities.

### M11 — MIDI and OSC

Details in [10](10-external-control.md).

- `internal/control`: MIDI inputs (gomidi + rtmidi, device rescan), UDP OSC server with our own decoding, routing to the core.
- Per-cue MIDI triggers with `trigger_mode` (restart / stop / hold) and Learn in the inspector.
- Global MIDI commands (buttons and faders) with Learn in the settings; fixed OSC addresses.
- **External control** tab with message monitor; indicator in the status bar.
- CI and packages: ALSA dependency on Linux, verification of the rtmidi cgo build on the three systems.

### M11b — Graphic EQ and presets

Requested before manual testing of v1.

- 10 octave-band graphic EQ per cue, before the compressor, live (see [06](06-dynamics-and-leveling.md#graphic-eq)).
- Compressor graph (static curve and live point).
- Copy/paste of compressor and EQ between cues and presets saved in the show.
- Leveling through EQ and compressor ("Re-analyze with processing"), with the processed loudness saved in the cue and used by the LUFS column.

### M11c — Collapsible sections and panels

- Inspector sections that collapse with a click on the title (▾/▸), per-section state saved in the preferences.
- Sidebar (Collections / Video outputs) and inspector that collapse leaving a strip to reopen them; items in the View menu, remappable actions, dividers remembered.

### In-app guide

- The `docs/` guides embedded in the binary (`go:embed`), except the build guide; **Help → Cue Blaster guide** window (`F1`) with index, search and internal links.

## Advanced video

Version **1.1**

### M11d — Framing and brightness of visuals

Version **1.1.0**

Details in [08](08-video.md#framing-and-brightness).

- Model: `framing` and `brightness` on the visual, `framing` on the output window.
- Player sub-view in `internal/winctl` (macOS, Windows, X11; tested on macOS), moved and resized by the visual manager; black background around the visual.
- Inspector: X, Y, zoom, "Use the window's", brightness; window Properties: default framing. Live edits on the visual on air, undoable.
- Tests: sub-view geometry (fit × framing), effective brightness in the ramps, JSON round-trip.

### M11e — Mirror outputs

Version **1.1.0**

Details in [08](08-video.md#mirror-outputs-m11e).

- Model: `mirror_of` on the output window; resolution of the original in the core; mirrors excluded from the cue and background menus.
- Visual manager: each mirror plays what goes on the original, with its own synchronized player and preloading.
- "Duplicate as mirror", "Mirror of" in Properties, panel with the mirrors below the original; closing and deleting the original.
- Tests: mirror following the original (change through black, collection background), cues stopped only when the last window of the group is closed, deleting the original.

### M11f — Slideshow

Version **1.1.1**

Details in [08](08-video.md#slideshow-m11f). In two steps, tested and committed separately.

#### M11f-1 — Slideshow cue (change through black)

- Model: `slideshow` visual with folder, `slide_duration`, `slide_crossfade`, `slide_loop`; folder reading (image filter, natural order), "missing" / "no images" state; cue duration with and without audio.
- Core: current image, next image and fade progress computed from the voice position (pause and jumps included), exposed in the visual state.
- Visual manager: a single player; the image change goes through black in `slide_crossfade` on all systems.
- UI: "Add slideshow…", icon and count in the list, inspector fields, replacing and relinking the folder.
- Manual forward / back from the "Now playing" panel (they pause; pause resumes the automatic advance), global actions for keyboard and MIDI, OSC `/slideshow/next|prev`.
- Tests: folder listing (filters, order, empty or missing folder), index and fade from the position (loop, end, with audio, pause and jump), JSON round-trip, manager with a fake renderer.

#### M11f-2 — Crossfade

- Visual manager: second player per window (and mirror) where views have true opacity (macOS), created with the first; preloading of the next image; exact crossfade over black even with fades and brightness. On Windows and X11 the M11f-1 change through black remains.
- `internal/winctl`: second video view in the same container (macOS).
- Inspector: warning "On this system the change goes through black" where true crossfade is not available.
- Tests: manager with a fake renderer (player swap, preloading, mirrors).

### M11g — MIDI cues

Version **1.1.1**

Details in [10](10-external-control.md#midi-cues-m11g).

- Model: `midi_out` on the cue (Note On, Note Off, CC, Program Change; channel, number, value, Note Off after); `midi` cue type.
- `internal/control`: MIDI output with rtmidi, chosen by name, device rescan; app setting and state in the External control tab.
- Core: silent track, message on start, Note Off at the end or on stop; warning without an output.
- UI: "Add MIDI cue" and a button above the list, icon and message in the list, MIDI section of the inspector with Test.
- Tests: message bytes, Note Off in all end cases, chaining, output with fake ports, JSON round-trip.

### Outside milestones in 1.1.1

- **Stop audio and stop visuals**: commands that stop with their fade-out only the cues without a visual or only those with images and videos; buttons in the transport bar, shortcuts, MIDI commands, OSC `/stop/audio` and `/stop/visual`.
- **Mouse wheel on sliders**: master, cue volume, EQ bands and brightness are adjusted by hovering over them.

## Web interface

Version **1.2**

### M11h — Web interface

Version **1.2.0**

Details in [09](09-network.md#web-interface-m11h). Brought forward from v2 (it was M16): its own server, without master/slave; M12 will reuse certificate, port and sessions.

- `internal/web`: HTTPS server with a self-generated certificate (saved in the settings folder, with SHA-256 fingerprint), HTTP on a separate port as an option; 6-digit web PIN, cookie session, limited attempts.
- WebSocket `/web/ws`: read-only snapshot (collections and cues), live state at 10 Hz (active cues, playhead, master volume, room meter), commands from a closed list.
- Static page in HTML, CSS and jQuery (bundled, no CDN) embedded with `go:embed`: collection, list with tap start/stop and progress, GO with the next cue, STOP ALL, hard stop, pause, stop audio, stop visuals, forward/back on active slideshows, master volume (can be disabled), meter. Responsive (phone and tablet), dark theme.
- Settings → new **Network** tab: on, port, HTTPS/HTTP, PIN (regenerate), volume from the web yes/no, URL, QR code, fingerprint, connected clients; `WEB` indicator in the status bar.
- Tests: server with `httptest` (PIN, attempt limit, cookies, permissions), WebSocket protocol with a real core (snapshot, commands, live), certificate; manual test of the page on phone and tablet.
- After M11h, still in 1.2.0: moving the playhead from the web (▲ ▼ at the sides of GO, long press on a cue).

### 1.2.1 — Windows fixes and versioning

- No RtMidi warnings at every rescan when there are no MIDI devices (check with `winmm.dll` before creating the client).
- No crash when opening a show with closed output windows: the fyne window is created on first opening.
- Automatic versioning: `VERSION` file, `scripts/version.sh`, patch from commits, the same on the three systems.

## v2 — Network control

Version **2.0**

Details in [09](09-network.md). The v1 command core is the prerequisite. M12 remains a 1.x minor (the networked master does not yet change how the app is used); 2.0.0 comes with M13, when a second computer can control the master.

### M12 — Protocol and master

Version **1.6.0**

- Network server in the master: TLS with the M11h certificate, mDNS announcement, pairing with PIN and token, revocation.
- Control WebSocket: hello/welcome, snapshot, commands, versioned edits, events, errors; live state at 30 Hz.
- Network client (library) and **remote core** with the same interface as the local one.
- Tests with two instances in the same process: command sequences and concurrent edits, disconnection and resync.

### M13 — Slave interface

Version **2.0.0**

- Slave mode of the UI: connection, list of discovered masters, status bar with latency, disconnection banner and automatic reconnection.
- All commands and edits from the slave; undo/redo per instance; fields edited by the other instance highlighted.
- Uploading files to the master: resumable chunked upload, hash, progress in the list, reuse of identical files.
- Thumbnails (first frame or image) and waveforms downloaded from the master; remote "Video outputs" panel.

### M14 — Audio preview on the slave

Version **2.1.0**

- Slave's local audio device and listening volume.
- Decoder from an HTTP range source with local cache; "Listen", "Listen to start/end" and `I`/`O` on the slave.
- Preview of local files before uploading.

### M15 — Audio streaming

Version **2.2.0**

- Bus taps in the master; virtual preview bus.
- Encrypted UDP transmission in PCM; adaptive jitter buffer, clock drift compensation, loss concealment.
- Source choice (room/phones), volume and latency indicator on the slave.
- Opus as an option for Wi-Fi, with libopus loaded at runtime (automatic fallback to PCM).

### ~~M16 — Web interface~~

Brought forward as [M11h](#m11h--web-interface). In M12 the web server becomes part of the network server (same port, same certificate) and the web WebSocket a subset of the protocol.

## Phase 2 (after v1, not planned)

Each of these, when done, takes the first free minor (a 1.x before M12, a 2.x after M13).

- **Per-cue output device** (several devices open together; each device with its own mixer, master volume and limiter).
- Multichannel routing (outputs beyond the stereo pair).
- Group cue (container of cues, expandable in the list).
- Per-cue keyboard hotkeys (soundboard); OSC feedback and MIDI controller LEDs; velocity → volume.
- Per-cue pan, loop crossfade.
- Per-collection leveling target, "Collect show".
- AAC/M4A: with libVLC present they can be extracted like video audio, without ffmpeg.
- Video: crossfade between visuals, overlapping layers, external audio on a video, live thumbnails in the "Video outputs" panel.

## Test strategy

- **dsp**: unit tests on fade curves, dB conversions, compressor (static curve with steady signals) and limiter (no sample above the ceiling).
- **engine**: tests with offline render, without a device, on frame-timed command sequences; stress test with 64 voices to measure the time per block (`go test -bench`).
- **decode**: decoding of the files in `testdata/` for each format, seek, corrupt files.
- **loudness**: synthetic EBU Tech 3341 signals generated in the tests.
- **show**: JSON round-trip, migrations, relative/absolute paths, missing files.
- **player**: GO/playhead/chaining logic with a fake engine that records commands and emits events; with a fake video: change through black, one visual per window, sync correction (simulated offsets).
- **media**: cache keys and cleanup.
- **core**: every command and edit goes to and comes back from JSON identical; undo/redo; execution order.
- **remote** (v2): pairing, wrong PINs, resync, concurrent edits; streaming with simulated loss and jitter.
- **video/winctl**: guided manual test on macOS, Windows and Linux/X11 with two screens.
- **ui**: widget tests with `fyne/test` where useful; guided manual test at the end of each milestone.
