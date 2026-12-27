# Cue Blaster — Specifications

This folder contains the functional and technical specifications of **Cue Blaster**, a desktop application (Go + Fyne) that acts as a music player and **cue launcher** for shows, events and theater. The interface takes its cue from VLC; cue behavior from show control software. As the last increment of v1, cues can also be **images and videos**, shown on separate output windows.

Main features:

- **collections** of tracks (like playlists), gathered in a **show** file;
- several tracks playing **at once**, each with its own volume, fade-in, fade-out and start/end points;
- free launching (click or key on a track) **and** sequential launching with the **GO** button;
- optional chaining to the next track (off by default);
- per-track **compressor** and **automatic leveling** of perceived volume (loudness).

## Index

| #   | Document                                          | Content                                                                   |
| --- | ------------------------------------------------- | ------------------------------------------------------------------------- |
| 01  | [Architecture](01-architecture.md)                | Stack, repository layout, threads, non-functional requirements            |
| 02  | [Data model and show file](02-data-model.md)    | Show, collections, cues, file format, application settings                |
| 03  | [Audio engine](03-audio-engine.md)                | Device, decoding, mixer, voices, fades, meters                            |
| 04  | [Cues and playback](04-cues-and-playback.md)       | States, GO, chaining, quick trim, stop, panic                             |
| 05  | [Interface](05-interface.md)                    | VLC-inspired layout, panels, keyboard shortcuts                           |
| 06  | [Dynamics and leveling](06-dynamics-and-leveling.md) | Per-track compressor, master limiter, loudness analysis, leveling      |
| 07  | [Roadmap](07-roadmap.md)                          | Development milestones and test strategy                                  |
| 08  | [Images, video and output windows](08-video.md)   | Visual cues, libVLC, synchronization, output windows, "Video outputs" panel |
| 09  | [Network control (v2)](09-network.md)                | Master/slave, PIN pairing, protocol, file upload, preview, audio streaming, web interface (M11h) |
| 10  | [External control (MIDI and OSC)](10-external-control.md) | Per-cue MIDI triggers, global commands, OSC addresses, monitor (M11) |

## Glossary

| Term                       | Meaning                                                                                                                           |
| -------------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| **Show**                   | The document the user opens and saves (`.cueshow`). It contains one or more collections and the show's audio settings.            |
| **Collection**             | An ordered list of cues, like a playlist. Examples: "Act 1", "Walk-in music", "Effects".                                          |
| **Cue**                    | An item of a collection: an audio file and/or a visual (image or video), plus the settings to play them with (volume, fades, points, chaining…). |
| **Visual**                 | A cue's visual media: an image or a video.                                                                                        |
| **Output window** (video output) | A separate, named window (e.g. "Projector") on which visuals go on air. It can be borderless or fullscreen.                 |
| **Voice**                  | A playing instance of a cue inside the audio engine. A running cue corresponds to one voice.                                     |
| **Playhead**               | The cursor that marks, in a collection, the cue that will start at the next **GO**.                                               |
| **GO**                     | The command that starts the cue under the playhead and moves the playhead to the next one.                                        |
| **Chaining** (follow)      | The automatic start of the next cue when the current cue ends (or slightly before, with overlap), or together with it (`with`).   |
| **Chain**                  | A sequence of consecutive cues linked by chaining: in the list it appears as a block.                                             |
| **Trigger**                | A MIDI message bound to a cue, which starts it from an external controller (M11).                                                 |
| **MIDI cue**               | A cue without audio or visual that, when it starts, sends a MIDI message on the app's MIDI output (M11g).                         |
| **Quick trim**             | Choosing the cue's **start point** and **end point**: positions (in seconds) where it starts and stops, without modifying the file. |
| **Room output**            | The main output: the audio device that feeds the PA (the room), with its **master volume**.                                       |
| **Preview** (cue output)   | A separate output (typically the operator's headphones, "phones") to listen to a cue without sending it to the room, with its own master volume. From M10. |
| **Stop**                   | Stopping a cue with its fade-out.                                                                                                 |
| **Hard stop** (cut)        | Immediate stop, without a fade (only an anti-click micro-ramp of a few milliseconds).                                             |
| **Panic**                  | Stop of **all** voices with a short global fade; pressed twice it becomes a hard stop.                                            |
| **Master / Slave**         | (v2) The master is the instance connected to the PA and owns show and media; the slave is another instance that controls it over the network with the same interface. |
| **Web interface**          | (M11h) A page served by the app for tablets and phones: starting cues and simple commands.                                        |
| **Loudness**               | Perceived volume, measured in LUFS according to ITU-R BS.1770 / EBU R128.                                                         |
| **Leveling**               | Automatic computation of a per-cue gain that brings all tracks to the same reference loudness.                                    |

## Conventions

- Specifications, code, identifiers and show file fields in English.
- Terms follow the app's English interface (Room, Phones, Chaining, Hard stop, Quick trim, Show mode…).
- Decisions still open are marked with **❓ To be decided**.
- Features postponed after v1, not yet planned, are marked with **⏭ Phase 2**. **v2** is planned (M12–M15, network control; the web interface is brought forward as M11h).
- Volumes are always expressed in **dB** in the model and in the interface; linear gains exist only inside the audio engine.
- Times are expressed in **seconds** (float) in the model and in **frames** inside the audio engine.

## Decisions made

| #   | Topic             | Decision                                                                                                                                        |
| --- | ----------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Language          | **Go**, a single module.                                                                                                                        |
| 2   | UI                | **Fyne v2**.                                                                                                                                    |
| 3   | Platforms         | **macOS, Windows, Linux**.                                                                                                                      |
| 4   | Audio output      | **miniaudio** through `malgo` (cgo, already required by Fyne). Audio interface chosen in the app settings; headphone preview from M10; per-cue interface in ⏭ Phase 2. |
| 5   | Formats           | Audio: **WAV, MP3, FLAC, OGG Vorbis**, decoded in pure Go. Images and video: those read by libVLC (M8).                                         |
| 6   | Usage model       | **Hybrid**: VLC-style list where each cue starts/stops on its own, plus a GO button with playhead. A panel with all active voices.              |
| 7   | Chaining          | Off by default on every cue.                                                                                                                    |
| 8   | Quick trim        | It is the choice of the cue's **start and end points** (trim), quick to set: numeric fields, markers on the waveform, `I`/`O` keys at the current position. |
| 9   | Restart           | Click / `Enter` on an already active cue **stops** it (toggle, with its fade-out). GO on an already active cue **restarts** it from the top.     |
| 10  | Language          | **Italian only** in v1, with centralized, translatable strings. From 1.4.0 **English** too (see [05](05-interface.md#language)).               |
| 11  | Leveling          | Default target **−16 LUFS**, editable per show (and as the default for new shows in the app settings).                                          |
| 12  | Master volumes    | **One master volume per output**: room output and preview, independent and always visible in the transport bar.                                 |
| 13  | Images and video  | Last increment of v1 (M8), accounted for from the start in the model and the architecture. Same logic as audio cues.                            |
| 14  | Video engine      | **libVLC 3**, one player per output window, drawing into the native handle of the Fyne window. libVLC plays no audio.                           |
| 15  | Video audio       | Extracted into a cache (through libVLC) and played by **our engine**: fades, compressor, leveling, master and limiter apply to videos too. Video synced to the audio clock. |
| 16  | Image + audio     | **One cue, two media**: a cue can have an audio file and a visual; the image lasts as long as the track. Image alone: fixed duration or until stopped. |
| 17  | Transitions       | **One visual per window**; change with a fade **to black**. Exception from M11f: the **slideshow** cue crossfades between its images with two players per window (true crossfade on macOS, through black on Windows and X11). Crossfade between different cues and layers in ⏭ Phase 2. |
| 18  | libVLC linking    | **Runtime loading** (purego, our own minimal bindings): without libVLC the app works audio-only, with video features disabled.                  |
| 19  | v2: network       | One **master** and **only one slave**, both with full powers; the master is the single source of truth and applies everything in order of arrival. |
| 20  | v2: slave media   | Files added on the slave are **uploaded to the master**. The slave receives metadata, thumbnails and waveforms; audio preview reads files from the master on demand. |
| 21  | v2: streaming     | Low-latency streaming of the **room or phones mix** (selectable) from master to slave; PCM on LAN, Opus as an option.                           |
| 22  | v2: connection    | Automatic discovery (**mDNS**) and **PIN** pairing; encrypted traffic (TLS). Separate PIN for the web interface.                                |
| 23  | Web (M11h)        | Web interface in **HTML, CSS and jQuery**, served by the app: starting cues and simple commands. Brought forward from v2, with its own server that in M12 becomes part of the network server. |
| 24  | Command core      | Already from v1 every action goes through serializable commands and events, so the network can be added without rewrites.                      |
| 25  | v2: Opus          | **libopus loaded at runtime** (purego), like libVLC: if missing, streaming remains available in PCM.                                            |
| 26  | Web and HTTPS     | Web interface over **HTTPS by default** (self-generated certificate), with PIN and session; **HTTP** can be enabled from the Network tab.       |
| 27  | Cue groups        | `with` (the next one starts together, with a delay) plus visual **chains** in the list; no container cue (⏭ Phase 2). Cues from the same launch do not stop each other through exclusivity. |
| 28  | Preview           | A second device with its own engine: test listening, **start in phones** and **room in phones** (copy of the mix with drift correction). Device in the app settings. |
| 29  | External control  | **MIDI** (gomidi + rtmidi via cgo) and **OSC** (UDP, our own decoding), inbound; from M11g a **MIDI output** for MIDI cues (one message per cue, instantaneous, output chosen in the app settings). Per-cue MIDI triggers with per-cue behavior (restart / stop / hold); global commands mapped in the app. Per-cue keyboard hotkeys in ⏭ Phase 2. |
| 30  | License           | **GPL-3.0-or-later**, copyright azzlabs. GPLv2 is not possible: `purego` and `go-mp3` are Apache 2.0. libVLC (LGPL 2.1+) is bundled unmodified with its notice. |

## Open decisions

None at the moment.
