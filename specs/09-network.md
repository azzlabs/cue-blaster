# 09 — Network control (v2)

Features of **v2** (milestones M12–M15, plus the web interface brought forward as M11h; see [07](07-roadmap.md#v2--network-control)). Some v1 choices already serve to prepare them: they are listed at the end, in [Preparation in v1](#preparation-in-v1).

## Roles

| Role       | What it does                                                                                                                    |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------- |
| **Master** | The instance connected to the PA: it owns the show, the media, the audio and video outputs. It is the **single source of truth**. |
| **Slave**  | Another Cue Blaster instance that controls the master over the network with **the same interface**, as if it were the main one. It plays and shows nothing in the room. |
| **Web**    | A web page served by the master, for tablets and phones: only starting cues and simple commands.                                |

- **Only one slave at a time** connects to the master (plus any web clients).
- **Both are in control**: master and slave have full powers. The master applies commands and edits **in order of arrival**.
- The role is chosen from the app: **Network → Enable remote control** (becomes master) or **Network → Connect to a master…** (becomes slave). A slave has no local show: it always works on the master's.

## Connection and security

### Discovery

- The master announces itself on the local network with **mDNS/DNS-SD** (service `_cueblaster._tcp`), with the instance name, show name and protocol version.
- The slave shows the list of masters found; manual entry of address and port is also available (networks where mDNS is filtered).

### PIN pairing

1. The master shows a **6-digit PIN** (in the **Network** window, can be regenerated).
2. The slave enters it. The master replies with a pairing **token** and its certificate fingerprint.
3. The slave saves token and fingerprint: later connections do not need the PIN. Pairings can be **revoked** from the master.

- All control and file traffic is encrypted with **TLS**, using the web interface's self-generated certificate (M11h). The slave trusts the certificate by checking the fingerprint received during pairing (TOFU).
- The web interface has a **separate PIN** ("commands only", from M11h): with that PIN the show cannot be edited.
- Wrong PIN attempts are limited (5 per minute per address).

## Protocol

A single TCP port (default `7710`) for control, files and web; one UDP port (default `7711`) for audio streaming.

| Channel         | Transport                  | Content                                                                                            |
| --------------- | -------------------------- | -------------------------------------------------------------------------------------------------- |
| Control         | WebSocket over TLS (`/ws`) | JSON messages: commands, edits, events, state snapshots                                            |
| Live state      | same WebSocket             | Voice positions, meters, output state: compact packets at 30 Hz                                    |
| Files           | HTTPS (`/files/…`)         | Resumable chunked upload; download with range requests; thumbnails and waveforms                   |
| Audio streaming | encrypted UDP              | PCM (or Opus) with sequence number and timestamp                                                   |
| Web             | HTTPS (`/web/…`)           | Static page + WebSocket `/web/ws` (M11h), which in M12 becomes a subset of the messages            |

### Messages

- **hello / welcome**: protocol version, token, role; the master replies with a **full snapshot** (show + playback state + version).
- **command**: the same actions as the local core (GO, start/stop cue, hard stop, panic, pause, master volumes, video windows…).
- **edit**: the same model edit operations used by undo/redo (add cue, change field, reorder…), with the show version they are based on.
- **event**: what changed, with the new version. The slave updates its copy of the show **only** on the master's events (no diverging "optimistic" edits).
- **error**: command rejected (e.g. cue deleted in the meantime), shown as a warning.

### Concurrent edits

- Each edit touches a specific field (e.g. `cue X . fade_out`). Two edits to the same field: the last one to reach the master wins; in the other instance's interface the field flashes briefly ("edited by the slave/master").
- Edits to an element deleted in the meantime are rejected with a warning.
- **Undo/redo** per instance: each one undoes only its own edits. If the other instance changed the same field in the meantime, the undo is skipped with a warning.

### Disconnection

- The master **does not depend** on the slave: if the connection drops, playback continues.
- The slave shows a red "Connection lost" banner, locks commands and edits (no queued commands to be executed late) and reconnects by itself with backoff (0.5 s → max 5 s). On reconnection it receives a new snapshot.
- Latency indicator (ping every second) in the slave's status bar; above 100 ms it turns yellow.

## Slave interface

Identical to the master's, with these differences:

- a top bar "Connected to **Master name** — show **Name**", with latency and streaming state;
- commands (GO, stop, volumes, video windows) act on the master; progress and meters come from the master;
- **Show** menu: no open/new; "Save" asks the master to save;
- the slave's **local** audio device for preview and streaming (a slave setting, not a show one), with its own listening volume;
- **Video outputs** panel: controls the master's windows ("Bring here" brings them back to the **master's** primary screen).

### Uploading files

- Adding files on the slave (dialog or drag & drop) **physically uploads them to the master**, into the `media/` folder next to the show (subfolders `audio/`, `img/`, `video/`); existing names → numeric suffix, identical files (same hash) → reuse.
- The cue appears immediately in the list with the upload progress and cannot be started until the upload is finished.
- 4 MB chunked upload, resumable after a disconnection, with hash verification at the end of the transfer.
- The master prepares pre-roll, analysis, waveform, thumbnail and video audio extraction as usual, and notifies the slave.

### Thumbnails and video

- No video preview on the slave. For visual cues the slave shows the **thumbnail**: the first frame at the start point (video) or the image itself, scaled down. The master generates them (media cache) and the slave downloads them.
- In the slave's "Video outputs" panel, for each window, the thumbnail of the cue on air.

### Audio preview of files

- The "Listen" button (inspector, quick trim, "Listen to start/end") on the slave plays **on the slave's local audio**, without touching the master's outputs.
- The file is read from the master **on demand** with HTTP range requests and decoded locally by the slave with the same decoders (for videos the audio extracted into the master's cache is read). A small local cache avoids downloading the same pieces again.
- Files not yet uploaded (chosen from the slave's disk) are played directly from the local disk.

## Audio streaming from the master

To hear on the slave what is happening on the master (e.g. control booth in another room).

- Source of choice: **room mix** (main output, after master and limiter) or **phones mix** (preview bus). If the master has no preview device, the preview bus still exists as a **virtual bus** that serves only streaming.
- Base format: **16-bit stereo PCM** at the master's sample rate (~1.5 Mbit/s at 48 kHz), 5 ms packets. Designed for wired LAN.
- **Opus** (64–128 kbit/s, 10 ms packets) as an option for Wi-Fi. **libopus loaded at runtime** with purego, like libVLC (included in the macOS/Windows packages, system one on Linux): if it is not found, the Opus option is disabled and streaming works in PCM.
- Encryption with a session key exchanged over the TLS channel (AES-GCM).
- Slave side: **adaptive jitter buffer** (20–80 ms), slow resampling to compensate the clock difference between the two audio interfaces, concealment of lost packets (repeat/attenuate).
- Target: total latency < 50 ms on wired LAN. The measured latency is shown next to the streaming button.
- Streaming is enabled on request by the slave: the master sends nothing as long as nobody is listening.

## Web interface (M11h)

A page for tablets and phones, served by the app. It is for starting cues and giving simple commands, not for editing the show. It is brought forward from the rest of v2: in M11h it has its own server, without master/slave. In M12 server, certificate and sessions become part of the network server (see [Protocol](#protocol)).

### Server and security

- Package `internal/web`, with `net/http` and the static files embedded (`go:embed`): HTML, CSS, JS and **jQuery bundled in the package**, not from a CDN, because it must work on a LAN without internet.
- **HTTPS by default** on port `7710`, with a **self-generated certificate** on first start:
  - ECDSA P-256, valid for 10 years;
  - names: `localhost`, the computer name and the local IP addresses;
  - saved in the app settings folder (`web-cert.pem`, `web-key.pem`);
  - regenerated if the local addresses are no longer among its names.

  Browsers show a warning to accept once per device. The Network tab shows the certificate's **SHA-256 fingerprint**, for comparison.
- **HTTP** can be enabled ("Web interface without encryption (HTTP)"), for trusted local networks. In that case the page uses the separate port `7712` and HTTPS turns off. The Network tab warns that the PIN travels in clear text.
- **Web PIN**:
  - generated on first start (6 random digits), saved in the app settings: it stays the same from one session to the next;
  - from the Network tab it can be typed by hand (4 to 32 ASCII letters or digits, case-sensitive, `web.ValidPIN`) or regenerated;
  - `GET api/session` without a session also returns `numeric`: the page shows the numeric keypad for a digits-only PIN, the full keyboard for an alphanumeric one;
  - with the PIN you can control, but not edit the show;
  - wrong attempts limited to 5 per minute per address; after the fifth the page shows "Try again in N s".
- **Session** with a cookie (`HttpOnly`, `SameSite=Strict`, `Secure` over HTTPS):
  - the token is random (32 bytes) and lasts 30 days from last use;
  - tokens are saved only as hashes in the settings, so the phone stays connected even after an app restart;
  - changing the PIN (by hand or by regenerating it) closes all sessions.
- Port in use: error in the Network tab and red `WEB` indicator. The rest of the app works.

### Page protocol

A WebSocket on `/web/ws`, opened after login and checked with the same cookie. Messages are JSON with a `type` field.

**From the server to the page**:

- `snapshot`, on connection and on every show change, grouped every 200 ms at most. It contains:
  - show name and collections;
  - for each cue: id, number, name, duration, type, whether it is a slideshow, and the color;
  - the playhead of each collection;
  - the active collection in the app;
  - permissions (`volume`).
- `live`, at 10 Hz. It contains:
  - active cues, with position, duration, paused, fading;
  - master volume in dB (read from the core without copying the show: volume generates no events);
  - room meter (peak in dB since the previous send);
  - show mode;
  - number of connected clients.
- `error`: a rejected command (e.g. a cue deleted in the meantime), shown as a warning in the page.

**From the page to the server**, only from this closed list:

| Command                   | Effect                                                                                        |
| ------------------------- | --------------------------------------------------------------------------------------------- |
| `go {collection}`         | GO on the playhead of the collection chosen in the page                                       |
| `toggle {id}`             | starts/stops the cue (toggle), like a click in the list                                       |
| `slide {id, delta}`       | previous/next image of the slideshow (pauses it, as in the "Now playing" panel)               |
| `playhead {collection, id}` | puts the collection's playhead on the cue (empty `id` = after the last)                     |
| `move_playhead {collection, delta}` | moves the playhead by one cue (`delta` ±1, up to "after the last")                |
| `pause {id}`              | pause/resume of the cue (also resumes the slideshow autoplay)                                 |
| `action {name}`           | `stop_all`, `cut_all`, `pause_all`, `stop_audio`, `stop_visual`: the same actions as keyboard, MIDI and OSC (the double "stop all" becomes a hard stop from the web too) |
| `master_volume {db}`      | master volume; rejected if volume from the web is off in the Network tab                      |

The server never passes file paths to the page, nor anything beyond what is listed above.

### The page

- **Login**: PIN field (numeric keypad or full keyboard, depending on the PIN) and "Enter".
- **Top bar**: show name, collection choice (initially the one active in the app; afterwards the choice belongs to the page, saved in the browser), connection dot, show mode indicator.
- **Cue list**:
  - for each cue number, name, duration and a strip of its color;
  - tap = start/stop (toggle);
  - long press (0.5 s) = playhead on that cue;
  - active cues show the progress bar and the remaining time;
  - the playhead is highlighted;
  - on active slideshows, the ⏮ ⏸ ⏭ buttons.
- **Transport panel**:
  - large **GO** button with the number and name of the next cue, flanked by ▲ ▼ that move the playhead by one cue;
  - **STOP ALL** (double tap = hard stop, according to the app settings);
  - a separate, smaller **HARD STOP**, which asks for confirmation with a second tap within 2 s;
  - **pause/resume all**;
  - **stop audio** and **stop visuals**, with the same icons and light-blue tints as the transport bar;
  - **master volume** with slider and ±1 dB, hidden if volume from the web is off;
  - **room meter**.
- **Responsive layout**:
  - phone: one column, transport fixed at the bottom;
  - tablet in landscape: list on the left and transport on the right.

  Large buttons (at least 48 px), dark theme with the app's colors.
- **Connection lost**: red banner, commands locked and automatic reconnection (0.5 s → max 5 s). On reconnection a new snapshot arrives. Commands are not queued to be executed late.
- **In show mode** the page works the same: it controls and does not edit.
- Texts live in the page itself (not in the app's translation files), in the app's language: `api/session` returns `lang`.

### Network tab

New **Network** tab in the app settings, after External control. In M12 it will also host master and slave. **Web interface** group:

- on (default off);
- port (default `7710`, or `7712` over HTTP);
- web interface without encryption (HTTP, default off), with the warning;
- editable PIN (Enter to confirm) and "Regenerate"; both warn that connected devices will have to log in again;
- the web can change the master volume (default on);
- page URL for each local address (copyable) and **QR code** of the first;
- certificate fingerprint (HTTPS only);
- connected clients;
- server state, with the error if the port is in use.

In the status bar, when the web is on, the `WEB` indicator appears with the number of connected clients (e.g. `WEB 2`); it is red if the server did not start. Clicking the indicator opens the Network tab.

### Implementation and tests

- Libraries: `github.com/coder/websocket` (WebSocket, origin check), `github.com/skip2/go-qrcode` (QR code in the Network tab); jQuery 3.7.1 in `internal/web/static`.
- The server depends on the core through an interface (`Snapshot`, `Live`, `Room`, `Execute`, `Subscribe`) and on the app through `Action(id, value)`, the same as the MIDI/OSC router: stop all, hard stop, pause, the two light-blue stops and the master fader go through the app's shortcuts.
- The UI passes the server the room peak (from the 30 Hz loop) and the active collection.
- Tests (`internal/web`): PIN and attempt limit, cookie and session after a restart, logout; WebSocket only with a session and from the same origin; snapshot without paths, allowed and rejected commands, volume permission, session revocation; real HTTPS server (certificate served and reused, port in use); certificate regenerated with a new address.
- The page was tested with a headless browser (phone and tablet); it must still be tested by hand on real devices.

- ⏭ Phase 2: several web clients with different permissions, visible collections per client, grid "soundboard" mode.

## Preparation in v1

Choices to make already in v1 so that v2 does not require rewrites:

1. **Command core** ([01](01-architecture.md#command-core)): the interface never calls the engine or the model directly. Every action is a serializable **command** or **edit** (Go struct with JSON tags), executed by the core, which publishes **events**. In v2 the network becomes just another source of commands and another event listener.
2. **Edits as operations**: undo/redo (M3) is based on field-level operations with stable IDs (UUIDs), already suitable for being sent over the network.
3. **Show version** in memory, incremented at every edit.
4. **Live state** published as a snapshot (already planned for the UI at 30 Hz): the same snapshot goes over the network.
5. **Bus taps** in the audio engine: a point from which to read, without blocking, the mix of an output (it will serve streaming), and a preview bus that can exist without a device.
6. **Thumbnails** in the media cache (M8), used both by the inspector and by the slave.
7. **Decoder on a generic `io.ReadSeeker`**, not only on files: in v2 the slave decodes from an HTTP range source.
