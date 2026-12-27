# 10 — External control (MIDI and OSC)

Milestone **M11** (see [07](07-roadmap.md#m11--midi-and-osc)). Cue Blaster receives commands from MIDI controllers (pads, keyboards, control surfaces) and from OSC messages (TouchOSC, Companion, other control software). Commands and triggers are **inbound**; from M11g there is also a **MIDI output** used by [MIDI cues](#midi-cues-m11g). No feedback to the controllers (⏭ Phase 2: OSC feedback and MIDI controller LEDs).

Everything goes through the command core, like the UI: the same rules apply (show mode included) and the same commands. The package is `internal/control` (`control → core`).

## MIDI

- Library: `gitlab.com/gomidi/midi/v2` with the `rtmididrv` driver (cgo; rtmidi is compiled into the binary: CoreMIDI on macOS, WinMM on Windows, ALSA on Linux, which in the packages requires `libasound2`, already needed by miniaudio).
- **Inputs**: by default all those present; individual devices can be excluded in the settings. The list is rescanned every 3 s: a controller plugged in after startup is opened by itself, one unplugged is closed without errors.
- Recognized messages: **Note On** (velocity > 0) and **Note Off** (also Note On with velocity 0), **Control Change**, **Program Change**. Others are ignored.
- A message is described by type, channel (1–16) and number (0–127); in the interface: `Note 60 (C3) · ch. 1`, `CC 7 · ch. 2`, `PC 5 · ch. 1`. Middle C (60) is C3. A trigger can apply to **any channel**.
- For button commands a CC counts as "pressed" with a value ≥ 64 and as "released" below 64 (pads that send 127/0 work like notes). Program Change only has the press.
- Velocity is not used (⏭ Phase 2: velocity → cue volume).

## OSC

- **UDP** server, off by default; default port **7720** (away from the v2 ones, 7710/7711), editable. It listens on all interfaces; with **Local only** it listens only on `127.0.0.1`.
- OSC has no authentication: anyone on the network can send commands. That is why it is off until enabled, and the settings point this out next to the checkbox.
- Our own decoding (OSC 1.0: messages and bundles, arguments `i`, `f`, `s`, `T`, `F`; bundle timetags are ignored and the bundle is executed immediately). Malformed messages are silently discarded, counted in the monitor.

### Addresses

`{n}` is a cue number (the string shown in the list, e.g. `1`, `1.5`, `A3`); `{c}` is a collection, by position (from 1) or by name (case-insensitive; spaces are written as `_` or as `%20`).

| Address | Arguments | Action |
| ------- | --------- | ------ |
| `/go` | — | GO on the active collection |
| `/stop` | — | Stop all (panic fade) |
| `/panic` | — | Hard stop all |
| `/stop/audio` | — | Stop the cues without a visual, each with its own fade-out |
| `/stop/visual` | — | Stop the cues with images or videos, each with its own fade-out |
| `/slideshow/next`, `/slideshow/prev` | — | Next / previous image of the last slideshow started (pauses it) |
| `/pause` | — | Pause all (like `Shift+P`) |
| `/playhead/next`, `/playhead/prev` | — | Moves the playhead |
| `/playhead` | `s` or `i` cue number | Playhead on the cue |
| `/collection` | `i` position or `s` name | Makes the collection active |
| `/master` | `f` dB | Room master (clamped to −∞…+6; ≤ −60 = −∞) |
| `/preview/master` | `f` dB | Phones master |
| `/preview/room` | `i`/`T`/`F` | Room in phones on/off |
| `/cue/{n}/start` | — | Direct start (if active: restart like GO) |
| `/cue/{n}/stop`, `/cue/{n}/cut` | — | Stop / hard stop |
| `/cue/{n}/pause` | — | Pause / resume |
| `/cue/{n}/trigger` | optional `i`/`T`/`F` (pressed/released) | Like the cue's MIDI trigger, with its `trigger_mode`; without argument = pressed |
| `/collection/{c}/cue/{n}/…` | as above | The same on a collection that is not the active one |

`/cue/…` addresses without a collection look in the active collection. An address that matches nothing appears in the monitor as "not recognized".

## Cue triggers

Each cue can have a MIDI **trigger** (`trigger` in the file, see [02](02-data-model.md#cue)): `{"midi": {"type": "note" | "cc" | "program", "channel": 0–16, "number": 0–127}}`, with `channel` 0 = any.

- It is set in the inspector, **External control** section: **Learn** (the next MIDI message received becomes the trigger: a press, or any CC; a second click or a selection change cancels), remove, and the **If already playing** menu with the behavior. With several cues selected the behavior is set, not the trigger.
- Triggers apply to **all collections**, not only the active one ("soundboard" mode).
- The same message can be the trigger of several cues: they all start, as a single launch (see [04](04-cues-and-playback.md#exclusivity)). Learn warns if the message is already used by another cue or by a global command; **global commands take precedence**.
- A start from a trigger is a **direct start**: it does not move the playhead, it applies exclusivity and chaining.
- The trigger is part of the model: setting or removing it is an undoable edit, locked in show mode. Triggers stay active in show mode.

### Behavior if the cue is already active (`trigger_mode`)

| Value | Press with the cue stopped | Press with the cue active | Release |
| ----- | -------------------------- | ------------------------- | ------- |
| `restart` (default) | starts | restarts it, like GO (the old voice leaves with its fade-out) | — |
| `toggle` | starts | stop with its fade-out; if already fading out, hard stop | — |
| `hold` | starts | restarts it | stop with its fade-out |

- The `hold` release stops the voice started by that press: if in the meantime the cue was restarted by something else (GO, click) nothing happens.
- For Program Change, which has no release, `hold` behaves like `restart`.

## Global MIDI commands

Mapped in the app settings (they depend on the controller, not on the show), with **Learn** as for keyboard shortcuts:

| Command | Type |
| ------- | ---- |
| GO, Stop all, Hard stop all, Stop audio, Stop visuals, Pause all | button |
| Slideshow: next / previous image | button |
| Previous / next playhead | button |
| Previous / next collection | button |
| Room master +1 / −1 dB, Phones master +1 / −1 dB | button |
| Room in phones (toggle) | button |
| Room master, Phones master | **fader**: a CC 0–127 mapped onto the interface fader scale (0 = −∞, 127 = +6 dB) |

- A button command acts on press. The ids are those of the keyboard shortcuts, so the behavior is the same (e.g. the double "stop all").
- Learn on a global command takes the message away from another global command that was using it. A fader accepts only a CC.
- Faders have no "pickup": the first movement of the controller brings the volume to its value immediately.
- The double "stop all" within the settings window becomes a hard stop from MIDI and OSC too, as from the keyboard.

## Settings

**External control** tab in the app settings window:

- **MIDI**: on (default on); list of the inputs found with a checkbox each; table of global commands with Learn / remove.
- **OSC**: on (default off), port, local only, the address to send messages to (`IP:port` of this computer) and the warning about the lack of authentication. If the port is in use: error next to the field, the rest of the app works.
- **Monitor**: the last 20 messages received (MIDI and OSC), with the action executed or "no match". It helps understand what a controller sends.

In the status bar, when MIDI or OSC are on, a `MIDI` / `OSC` indicator lights up briefly at every message received; `OSC` is red if the server did not start (port in use).

## MIDI cues (M11g)

A **MIDI cue** has no audio or visual: when it starts it sends **one MIDI message** on the **MIDI output** chosen in the app settings. It serves to control other devices or programs from the same GO: recalling a digital mixer scene (Program Change), moving a control (Control Change), starting a clip or an effect in another app (Note On).

### Message

| Field | Values | Notes |
| ----- | ------ | ----- |
| Type | **Note On**, **Note Off**, **Control Change**, **Program Change** | |
| Channel | 1–16 | |
| Number | 0–127 | Note (60 = C3), controller or program number. As for triggers the numbers are the protocol ones (0–127): devices that show programs from 1 to 128 are one number ahead |
| Value | 0–127 | Velocity for notes (default 127), value for CC; not present for Program Change |
| Note Off after | seconds \| empty | Note On only: if set, the cue sends the Note Off of the same note after this time; empty = Note On only |

- In the list and in the inspector the message is described like triggers: `Note 60 (C3) · vel. 127 · ch. 1`, `CC 7 = 100 · ch. 2`, `PC 5 · ch. 1`, `Note Off 60 (C3) · ch. 1`.
- One message per cue: to send several at once, use several MIDI cues linked by `with` (they start at the same instant, in list order).

### Behavior

- The cue is **instantaneous**: the message goes out on start (GO, click, trigger, OSC, chaining) and the cue ends immediately, so `after` starts the next one right away and `with` with a delay works as for other cues.
- With **Note Off after** the cue stays active for that time (in "Now playing", with the progress bar) and at the end sends the Note Off. If it is stopped earlier (stop, hard stop, stop all, panic, exclusivity) the Note Off goes out **immediately**: no note is left hanging. When paused, time stops (the Note Off waits for resume).
- Starting the cue while it is already active restarts it like the others: it sends the message again (and, if a note was pending, its Note Off first).
- No fades, volume, trim, loop, compressor, EQ or leveling: the inspector sections that are not needed do not appear. Number, name, color, notes, chaining, exclusivity and trigger apply.
- Stop audio and stop visuals do not touch it (it is neither one nor the other); stop all and panic do.
- **Without a MIDI output** (not chosen, or device unplugged) the cue starts anyway, so chaining continues, and a warning appears: "MIDI output not available: ‹message› not sent". In the list MIDI cues have no error state: the output belongs to the app, not to the cue.
- Show mode: MIDI cues start like the others; the inspector is locked.
- Start in phones: not available (no audio).

### MIDI output

- In the app settings (**External control → MIDI** tab): **Output for MIDI cues**, with "None" and the system's MIDI outputs (USB interfaces, IAC bus on macOS, loopMIDI on Windows). The port **name** is saved, not its position in the list.
- The list is rescanned like the inputs (every 3 s): if the chosen output is not there at startup or is unplugged, it reopens by itself when it reappears; meanwhile MIDI cues give the warning above. Next to the menu: the state ("connected" / "not found").
- The output is independent of the inputs: you can send and receive on the same interface. Beware of loops: a message sent on an output that comes back through the inputs (e.g. an IAC bus in loopback) can fire a trigger or a global command.
- ⏭ Phase 2: per-cue output, our own virtual port, MIDI Show Control and SysEx.

### Interface

- **Add MIDI cue** (Edit menu and **MIDI** button above the list): a "MIDI" cue is created after the selected one with Note On 60 (C3), velocity 127, channel 1, no Note Off. Unlike other cues it is created with "Stops when another cue starts" **off** (and without fades): its Note Off must not go out early because another cue started.
- In the list: MIDI icon, the message in place of the duration (e.g. `PC 5 · ch. 1`), no volume or LUFS.
- Inspector, **MIDI** section: Type, Channel, Note / Controller / Program (with the note name next to it for notes), Velocity / Value, Note Off after (s), and the **Test** button, which sends the message (and its Note Off after the given time) without starting the cue. Numeric fields can also be adjusted with the wheel. Edits are undoable like the others.
- With several MIDI cues selected, differing fields appear empty; a selection mixing MIDI cues with audio or visual cues shows only the common fields.

## Implementation

- `internal/control`: `ParseMIDI`, `ParseOSC`, `Router` (global commands, triggers, OSC addresses, Learn, monitor), `MIDIInputs` (rtmidi binding included in gomidi, `drivers/rtmididrv/imported/rtmidi`: the gomidi driver is not needed) and `OSCServer`.
- The active collection lives in the interface: the router asks the app for it (`Host`), which also executes global commands on the UI thread.
- Core: `TriggerCues{IDs, Release}` (one launch per press) and `StartCue` (OSC `/cue/{n}/start`).
- MIDI messages arrive from the driver thread: they are copied into a queue (512) read by a goroutine; if the queue is full the message is lost, the driver never waits.

- **MIDI cues**: in the core a MIDI cue plays a **silent track** as long as the Note Off (or a few ms without), like images: start, stop, panic, pause, chaining and exclusivity work without separate logic. On start the core sends the message through the `core.MIDIOut` interface (set by the app; `nil` in tests or without an output) and keeps the Note Off pending until the end of the voice, whatever the reason. The output is in `internal/control` (`MIDIOutput`, rtmidi like the inputs).

## Tests

- MIDI cues: message sent on start (correct bytes for the four types), Note Off at natural end and on early stop, restart with a pending note, warning without an output, `after` and `with` chaining, JSON round-trip. Output with fake ports: chosen by name, reopening when it reappears.

- OSC decoding: messages, nested bundles, arguments, padding, truncated messages.
- Routing: addresses → core commands, lookup by number and collection (position, name with `_`), missing or wrong arguments.
- Triggers: the three modes with press and release, `hold` after an external restart, triggers shared by several cues (a single launch), precedence of global commands, "any" channel.
- MIDI: tested with a fake source that injects messages (the real driver is tested by hand with a controller and, on macOS, with the IAC bus).
