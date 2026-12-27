# 04 — Cues and playback

Show control logic (`internal/player`): turns user actions into engine commands and reacts to engine events.

## Cue states

```
           start                  fade-in ends
 ready ──────────▶ fade-in ───────────────────▶ playing
   ▲                  │  stop                       │   │ stop / fade at end of cue
   │                  ▼                             │   ▼
   │               fade-out ◀───────────────────────┘ fade-out
   │                  │ fade ends                   │
   └──────────────────┴─────────────────────────────┘ (end of file / hard stop / error)

 playing ⇄ paused
 missing (file not found) · error (file cannot be decoded)
```

A cue can have **several simultaneous voices** only if the user restarts it while it is already active in "restart with overlap" mode (see below); normally one cue = at most one voice.

## Starting cues

Three ways, all equivalent at engine level:

1. **Direct start**: double click on the cue, the row's ▶ button or the `Enter` key on the selected cue. It does not move the playhead.
2. **GO** (space bar or GO button): starts the cue under the playhead of the active collection and moves the playhead to the next cue. At the end of the list the playhead stops (no wrap-around): another GO only gives a warning.
3. **Chaining**: automatic start from the previous cue (see below).

Started cues keep playing even when the active collection changes.

### Playhead

- Each collection has its own playhead, which is not saved in the file: on open it is on the first cue.
- It follows edits: if the cue under the playhead is moved the playhead goes with it, if it is deleted the playhead moves to the cue that takes its place.
- "After the last cue" is a valid position (end of list). If cues are then added at the bottom, the playhead stops on the first one added.

### Starting a cue that is already active

- **Direct start** (click, ▶, `Enter`) on an already active cue = **stop** with its fade (toggle). If the cue is already fading out, a second command does a **hard stop**.
- **GO** on an already active cue = **restarts** it from the top: the old voice leaves with its fade-out and a new one starts (the only case in which a cue has two voices for a moment).

- **External control** (MIDI note or OSC message bound to the cue, M11): the behavior is chosen per cue with `trigger_mode`. See [10](10-external-control.md#cue-triggers).

⏭ Phase 2: behavior configurable per cue for click and GO too (`retrigger`: `toggle` | `restart` | `ignore` | `overlap`).

## Chaining

The cue's `follow` property (default `none`):

| Value   | Behavior                                                                                                                         |
| ------- | -------------------------------------------------------------------------------------------------------------------------------- |
| `none`  | Nothing happens at the end of the cue.                                                                                           |
| `after` | When the cue reaches its natural end (minus `follow_overlap` seconds), the next cue in the collection starts.                    |
| `with`  | The next cue starts **together** with this one, after `follow_delay` seconds (default 0): several tracks with a single GO.       |

- For `after` and `with`: if the playhead was on the cue that starts by chaining, it moves past it. This way a chain started with GO moves the playhead forward to the end of the chain; a direct start does not touch it.
- With `follow_overlap > 0` and `fade_out_at_end` enabled you get a **crossfade**: the current cue fades out while the next one comes in with its fade-in.
- `with` applies to every start of the cue (GO, direct start, chaining, restart). With a delay of 0 the cues start in the same audio block; with a delay, time is counted on the cue's voice (a pause suspends it). If the cue ends before the delay, the next one starts at its end.
- Cues linked by `with` are independent once started: each has its own end, its own stop and its own chaining (a chain can mix `with` and `after`).
- A manual **stop** or **hard stop** cancels the cue's chaining (the next one does not start, even if the `with` delay has not yet elapsed). Panic always cancels it.
- A cue in `loop` never reaches its natural end: `after` chaining fires only if the loop is turned off live (in that case at the end, without overlap). `with` does not depend on the end and works with loop too.
- The next cue starts with the same rules as GO: if it is already active it is restarted. "Listen to start/end" and starting in phones never start the next cue.
- If the next cue cannot start (missing file) the chain stops there, with a warning.

### Chains

A **chain** is a sequence of consecutive cues in the same collection in which every cue, except the last, has `follow` other than `none`. In the list:

- the cues of a chain are joined by a vertical bar in the color of the first cue, to the left of the number, with the link indicator: ↓ for `after`, ⇉ for `with` (with the delay, if any);
- double-clicking the bar, or **Select chain** in the context menu, selects the whole chain: from there it can be moved, copied or edited like any multiple selection;
- moving a cue out of a chain or into it changes the chain: the cues stay the same, the links follow the position (`follow` is a property of the cue, not of the pair).

## Exclusivity

Two cue flags, in the inspector (Playback section) and in the defaults for new cues:

| Flag | Default (new cues) | Effect |
| ---- | ------------------ | ------ |
| **Stop other cues when it starts** (`stop_others`) | off | When the cue starts, all other active cues, in any collection, stop. |
| **Stops when another cue starts** (`stop_on_other_start`) | on | If another cue starts while this one is active, this one stops. |

- They apply to every start (GO, `Enter`, double click, chaining, restart) and to all cues, including images and videos without audio; not to "Listen to start/end".
- Cues stopped this way use **their own fade-out**, like a stop: their chaining is cancelled.
- Exception: cues started by the **same launch** do not stop each other. A launch is a start from GO, direct start or external control, plus all the cues it starts by chaining (`after` and `with`, including chained ones). This way the overlap (`follow_overlap`), the crossfade and the cues launched together with `with` stay as configured, while a cue launched later, separately, stops as usual those that ask for it.
- Shows created before the flags were introduced have them off: their behavior does not change.

## Start in phones

With the **preview** enabled (see [03](03-audio-engine.md#outputs)) a cue can be played in the headphones, without sending it to the room: **Start in phones** (`Alt+Enter`, context menu, 🎧 button in the inspector). Again on the same cue = stop with its fade-out.

- It plays the whole cue with volume, leveling, fades, start/end points, loop and compressor, on the preview engine.
- It is not a "show" start: it does not move the playhead, does not start chaining, does not apply exclusivity in either direction and does not show the visual (for a video only the audio is heard).
- It appears in the "Now playing" panel with the 🎧 icon, where it can be paused, stopped and moved like the other voices; in the list the cue has a 🎧 icon in the status column (if it is not also playing in the room).
- The same cue can play in the room and in phones at the same time (they are two voices on two engines). `I`/`O` use the room voice if there is one, otherwise the phones one.
- Stop all, hard stop all and pause all also apply to voices in phones.
- Without the preview enabled the command is disabled.

## Stop, hard stop and panic

| Action         | Shortcut            | Effect                                                                                |
| -------------- | ------------------- | ------------------------------------------------------------------------------------- |
| Stop cue       | `S` / ■ button      | Fade-out with the cue's `fade_out`                                                    |
| Hard stop cue  | `Shift+S`           | Immediate stop (5 ms anti-click ramp)                                                 |
| Stop all       | `Esc`, transport ■ button | All voices, global fade `panic_fade`                                            |
| Hard stop all (panic) | `Esc` twice within 1 s, transport ✕ button | Immediate stop of all voices                                    |
| Stop audio     | — (remappable), transport ♪■ button | Active cues **without a visual**, each with its own `fade_out`; images and videos stay on air |
| Stop visuals   | — (remappable), transport 🖥■ button | Active cues **with a visual** (image, video, image + audio), each with its own `fade_out` |
| Go to…         | click or drag on the bar in "Now playing" | Moves the cue to the chosen point (micro-ramp); the visual realigns  |
| Pause / resume | `P`                 | On the selected cue; `Shift+P` on all voices: if they are all already paused it resumes them, otherwise it pauses everything |

Stop audio and stop visuals apply to room and phones, do not touch cues already fading out and cancel the chaining of the cues they stop, like a manual stop. An image + audio cue is a visual cue: stop visuals stops it, not stop audio. The collection and window backgrounds are not cues and stay.

For visual cues all these actions also apply to the visual: stop takes the window to black with the cue's fade-out, hard stop and double panic take it to black immediately (then to the window background), pause freezes the frame.

## Visual cues

Images and videos follow the same rules as audio cues (start, GO, toggle, chaining, quick trim, stop). The differences are described in [08](08-video.md):

- an image cue without audio lasts `image_duration` seconds, or until stopped;
- an output window shows only one visual at a time: starting a visual cue on a busy window **stops** the cue that was there, with a change through black;
- the quick trim of a video cue uses the video position; `I`/`O` work the same way;
- if the output window is closed, starting a visual cue reopens it.

## Quick trim (start and end points)

Each cue can start and end at any point of the file (`start` / `end`), without modifying the file. It must be **quick** to set, even while listening:

| Way                      | How                                                                                                   |
| ------------------------ | ----------------------------------------------------------------------------------------------------- |
| Numeric fields           | In the inspector, format `mm:ss.mmm` (also accepts plain seconds, e.g. `83.5`)                        |
| Waveform                 | Dragging the start and end markers; click with `Alt` = move the start, with `Alt+Shift` = the end     |
| On the fly, while listening | `I` = start at the current position of the selected cue, `O` = end at the current position        |
| Reset                    | `Alt+I` / `Alt+O` bring the start back to 0 and the end to the end of the file                        |
| Test                     | "Listen to start" (the first 5 s) and "Listen to end" (the last 5 s before `end`)                     |

- `O` sets the end at the current position: the voice leaves immediately with its fade-out (see below). `I` and `O` are undoable edits; without the cue playing they give a warning.
- "Listen to start/end" immediately stops the cue's voice, if any, and starts one on just the seconds to test: the start with the cue's fade-in and a 0.3 s closing fade, the end with the end-of-cue fade (if enabled). While listening `I`/`O` work as usual (the position refers to the file).
- With the preview enabled, "Listen to start/end" plays **in phones** (the cue's room voice, if any, is not touched). Without the preview it plays in the room, as in v1.
- An empty end field (or `0`) means "end of file"; dragging the marker all the way to the end does the same.
- The duration shown in the list is the **trimmed** one (`end − start`).
- The fade-in starts at `start`; the end-of-cue fade-out (`fade_out_at_end`) ends on `end`.
- Changing start or end marks the loudness measurement as stale (see [06](06-dynamics-and-leveling.md)).
- Edits to a playing cue apply from the next start, except the end: if `end` is moved before the current position, the voice leaves with its fade-out.

## Live volume

While a cue is playing, the volume slider in the inspector acts immediately (50 ms ramp). Changes are saved in the cue (they are model edits, not just voice edits).

## Errors

- Missing or undecodable file: the cue does not start, the row flashes red, message in the status bar. If the cue was reached by GO or chaining, the playhead **advances anyway** (on stage nothing must get stuck).
- Error while reading (file removed halfway): the voice leaves with a short fade and `VoiceEnded(error)`.
- **Damaged files**:
  - decoder panics (go-mp3, mewkiz/flac, beep's wav on corrupted data) become `decode.ErrCorrupt`: a background read never brings the app down; the same for a decoder that does not advance (empty reads with neither error nor end);
  - files are read through a buffer: on a corrupted stretch go-mp3 looks for the next frame one byte at a time, and without a buffer every byte is a system call (opening a file with 1 MB of corruption: 2.3 s without, 42 ms with);
  - a voice without data for 2 s (`engine.StallSeconds`, read blocked or slower than real time) ends with `engine.ErrStalled`;
  - a start waits at most 1 s for the preparation of a cue that is not ready, with the core blocked; beyond that it fails ("still preparing") and the preparation continues in the background. Background preparations have a 20 s timeout;
  - the loudness analysis of a file has a timeout of 20 s plus 1 s per MB;
  - a file that gives one of these errors (during preparation, playback or analysis) is **marked as damaged** for the session: the cues using it are in error (red row, ✕) and do not start, with a warning. The mark disappears if the file changes (size or date) or the show is reopened.
- Video error (libVLC not available, unsupported format): the cue's audio track plays anyway, the window stays on the background, warning in the status bar.
