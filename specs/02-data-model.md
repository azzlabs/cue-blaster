# 02 — Data model and show file

## Entities

```
Show
├── settings (ShowSettings)
└── collections []Collection
        └── cues []Cue
```

The application opens **one show at a time** (as VLC opens a playlist). All the collections of a show are available together: there can be active voices from several collections at once.

### Show

| Field         | Type           | Description                                   |
| ------------- | -------------- | --------------------------------------------- |
| `version`     | int            | File format version (starts at `1`)           |
| `id`          | string (UUID)  |                                               |
| `name`        | string         |                                               |
| `settings`    | ShowSettings   |                                               |
| `collections` | []Collection   | Ordered as in the sidebar                     |

### ShowSettings

| Field                  | Type    | Default    | Description                                                                 |
| ---------------------- | ------- | ---------- | --------------------------------------------------------------------------- |
| `outputs.main`         | Output  |            | Main output (room)                                                         |
| `outputs.preview`      | Output  | disabled   | Preview output (headphones), M10: the show only holds master volume and limiter |
| `video_outputs`        | []VideoOutput | `[]` | Video output windows (see below)                                            |
| `panic_fade`           | float s | `1.0`      | Panic fade duration                                                         |
| `loudness_target_lufs` | float   | `-16`      | Automatic leveling reference; new shows take the default from the app settings |
| `default_fade_in`      | float s | `0`        | Values suggested for new cues                                               |
| `default_fade_out`     | float s | `2.0`      |                                                                             |
| `compressor_presets`   | [{name, compressor}] | absent | Show compressor presets (M11b), see [06](06-dynamics-and-leveling.md#copy-and-presets) |
| `eq_presets`           | [{name, eq}] | absent    | Show EQ presets (M11b)                                                      |

### Output

| Field       | Type   | Default (main) | Default (preview) | Description                                                     |
| ----------- | ------ | -------------- | ----------------- | --------------------------------------------------------------- |
| `enabled`   | bool   | `true`         | `false`           | The main output is always enabled                               |
| `device`    | string | `""`           | `""`              | Device ID/name; empty = system default                          |
| `volume_db` | float  | `0`            | `0`               | Output **master volume**, from −∞ to +6 dB                      |
| `limiter`   | bool   | `true`         | `true`            | Safety limiter (see [06](06-dynamics-and-leveling.md#master-limiter)) |

Devices (and enabling the preview) are **app** settings, not show settings: they depend on the computer the show is played on (`enabled` and `device` remain in the file only for compatibility and are not used). The show holds the master volume and limiter of each output. If the saved device does not exist, the default is used (room) or the preview is turned off, with a warning. The preview cannot use the same device as the room.

### VideoOutput

`settings.video_outputs` is a list (empty by default; the first visual cue added creates "Output 1"). See [08](08-video.md#video-output-windows).

| Field          | Type     | Default     | Description                                                       |
| -------------- | -------- | ----------- | ----------------------------------------------------------------- |
| `id`           | string (UUID) |        |                                                                   |
| `name`         | string   | "Output N"  |                                                                   |
| `screen`       | Screen \| null | `null` | Preferred screen: `{ "name": "HDMI-1", "width": 1920, "height": 1080 }`; `null` = primary |
| `geometry`     | [4]int   | 960×540 centered | `x, y, w, h` in windowed mode, relative to the screen         |
| `borderless`   | bool     | `false`     |                                                                   |
| `fullscreen`   | bool     | `false`     |                                                                   |
| `background`   | string \| null | `null` | Image shown at rest; `null` = black                               |
| `fit`          | enum     | `contain`   | Default fit for cues                                              |
| `framing`      | Framing \| null | `null` | Default framing for cues; `null` = centered, 100 % zoom           |
| `open_on_load` | bool     | `true`      |                                                                   |
| `mirror_of`    | string \| null | `null` | ID of the output this one **mirrors** (M11e); `null` = normal output. It cannot itself be a mirror |

### Framing

Framing of a visual in the window (see [08](08-video.md#framing-and-brightness)): applied after fitting.

| Field  | Type  | Default | Description                                                                              |
| ------ | ----- | ------- | ---------------------------------------------------------------------------------------- |
| `x`    | float | `0`     | Horizontal offset as a fraction of the window width (−1…1, positive to the right)        |
| `y`    | float | `0`     | Vertical offset as a fraction of the height (−1…1, positive downward)                    |
| `zoom` | float | `1`     | Scale factor around the center (0.1…10)                                                  |

### Collection

| Field   | Type          | Description                   |
| ------- | ------------- | ----------------------------- |
| `id`    | string (UUID) |                               |
| `name`  | string        |                               |
| `color` | string        | Optional, to tell it apart    |
| `background` | CollectionBackground \| absent | Background of the active collection: `{"file": …, "output": id \| null}` (image or video; relative path like other media; `output` `null` = first window). See [08](08-video.md#collection-background) |
| `cues`  | []Cue         | Ordered                       |

The playhead is **not** saved in the file: on reopening it is on the first cue.

### Cue

| Field             | Type             | Default      | Description                                                                                     |
| ----------------- | ---------------- | ------------ | ----------------------------------------------------------------------------------------------- |
| `id`              | string (UUID)    |              |                                                                                                 |
| `number`          | string           | sequential   | Number shown in the list (string: allows "1", "1.5", "A3")                                      |
| `name`            | string           | file name    |                                                                                                 |
| `audio_file`      | string \| null   |              | Audio file. Path **relative to the show folder** when possible, otherwise absolute              |
| `visual`          | Visual \| null   | `null`       | Image or video (see below and [08](08-video.md)). At least one of `audio_file`, `visual` and `midi_out` is present |
| `midi_out`        | MIDIOut \| absent | absent      | MIDI cue (M11g): the message to send; excludes audio and visual. See [10](10-external-control.md#midi-cues-m11g) |
| `notes`           | string           | `""`         | Operator notes                                                                                  |
| `color`           | string           | `""`         |                                                                                                 |
| `volume_db`       | float            | `0`          | Manual gain, from −∞ (`null`/−120) to +12 dB                                                    |
| `level_gain_db`   | float \| null    | `null`       | Gain computed by leveling; `null` = not applied                                                 |
| `start`           | float s          | `0`          | Start point (quick trim at the start)                                                           |
| `end`             | float s \| null  | `null`       | End point (quick trim at the end); `null` = end of file. Constraint: `0 ≤ start < end ≤ duration` |
| `fade_in`         | float s          | show default |                                                                                                 |
| `fade_out`        | float s          | show default | Used by **stop**                                                                                |
| `fade_out_at_end` | bool             | `false`      | If enabled, the fade-out starts automatically `fade_out` seconds before the end                 |
| `fade_curve`      | enum             | `equal_power` | `linear`, `equal_power`, `exponential` (see [03](03-audio-engine.md#fade-curves))              |
| `loop`            | bool             | `false`      | Repeats between start and end until stopped (proposal: useful for ambiences/beds)               |
| `follow`          | enum             | `none`       | `none`, `after` (the next one starts at the end of the cue), `with` (starts together with this one, M9). See [04](04-cues-and-playback.md#chaining) |
| `follow_overlap`  | float s          | `0`          | With `follow = after`: how early the next one starts (overlap / crossfade)                      |
| `follow_delay`    | float s          | `0`          | With `follow = with`: delay before the next one starts. Absent = 0                              |
| `stop_others`     | bool             | `false`      | When it starts, stops all other active cues (see [04](04-cues-and-playback.md#exclusivity))      |
| `stop_on_other_start` | bool         | `true` for new cues | Stops when another cue starts. Absent in old files = `false` (existing shows do not change) |
| `trigger`         | Trigger \| absent | absent      | MIDI note, CC or Program Change that starts the cue (M11); via OSC cues are addressed by number. See [10](10-external-control.md#cue-triggers) |
| `trigger_mode`    | enum             | `restart`    | What the trigger does if the cue is already active: `restart`, `toggle`, `hold`. Absent = `restart` |
| `compressor`      | Compressor \| null | `null`     | See [06](06-dynamics-and-leveling.md)                                                           |
| `eq`              | EQ \| absent    | absent       | 10-band graphic EQ (M11b): `{"enabled": true, "gains_db": [10 values]}`. See [06](06-dynamics-and-leveling.md#graphic-eq) |
| `processed_loudness` | {key, lufs} \| absent | absent | Loudness measured through EQ and compressor at leveling time; valid as long as `key` matches the current processing |
| `analysis`        | Analysis \| null | `null`       | Cache of the audio track analysis results                                                       |

Effective cue gain = `volume_db + (level_gain_db ?? 0)`.

The cue's **audio track** is `audio_file` or, for a video cue, the audio extracted from the video. Volume, leveling, compressor and analysis refer to it. In v1 `audio_file` and a `visual` of kind video cannot coexist (⏭ Phase 2).

### Visual

| Field            | Type            | Default       | Description                                                                               |
| ---------------- | --------------- | ------------- | ----------------------------------------------------------------------------------------- |
| `kind`           | enum            | from the file | `image`, `video`, `slideshow` (M11f)                                                      |
| `file`           | string          |               | Same path rules as `audio_file`; for `slideshow` it is a **folder**                       |
| `output`         | string \| null  | `null`        | Output window ID; `null` = the first one defined                                          |
| `image_duration` | float s \| null | `null`        | Images without audio only: duration; `null` = until stopped                               |
| `fit`            | enum \| null    | `null`        | `contain`, `cover`, `stretch`; `null` = window default                                    |
| `use_video_audio` | bool           | `true`        | Video only: use the video's audio track                                                   |
| `framing`        | Framing \| null | `null`        | Framing; `null` = that of the output window                                               |
| `brightness`     | float \| null   | `null`        | Maximum brightness 0…1; `null` = 1. Fades work below this level                           |
| `slide_duration` | float s \| null | `null`        | Slideshow only: time per image, fade included; `null` = 5 s (minimum 0.5)                 |
| `slide_crossfade` | float s \| null | `null`       | Slideshow only: crossfade; `null` = 1 s; at most half of `slide_duration`                 |
| `slide_loop`     | bool \| null    | `null`        | Slideshow only: restart after the last image; `null` = yes                                |

### MIDIOut

| Field            | Type            | Default | Description                                                                |
| ---------------- | --------------- | ------- | -------------------------------------------------------------------------- |
| `type`           | enum            |         | `note_on`, `note_off`, `cc`, `program`                                     |
| `channel`        | int             | `1`     | 1–16                                                                       |
| `number`         | int             | `60`    | Note, controller or program (0–127)                                        |
| `value`          | int             | `127`   | Velocity or CC value (0–127); ignored for `program`                        |
| `note_off_after` | float s \| null | `null`  | `note_on` only: seconds after which to send the Note Off; `null` = never   |

### Analysis (cache)

| Field               | Type    | Description                                                        |
| ------------------- | ------- | ------------------------------------------------------------------ |
| `file_size`         | int     | To invalidate the cache if the file changes                        |
| `file_mtime`        | string  | RFC 3339                                                           |
| `duration`          | float s |                                                                    |
| `sample_rate`       | int     |                                                                    |
| `channels`          | int     |                                                                    |
| `integrated_lufs`   | float   | Measured between `start` and `end` at analysis time                |
| `true_peak_dbtp`    | float   |                                                                    |
| `measured_range`    | [2]float | `start`/`end` used for the measurement (`end` 0 = end of file): if they change, the measurement is stale. `null` = not measured. With `integrated_lufs` `null` and `measured_range` present, the cue was measured but is silent or shorter than 400 ms. Like the waveform, the measurement is a cache and does not mark the show as "modified" |
| `waveform`          | string  | Waveform summary for the UI: base64 of (min, max) pairs as int8 (−127…127) across all channels, up to 1000 blocks (at least 256 frames per block). Computed in the background after preparation; it is a cache and does not mark the show as "modified" |

## Show file

- Extension **`.cueshow`**, indented JSON, UTF-8.
- The file contains only references to the media, not the media. Audio extracted from videos lives in the user cache, not next to the show (it is regenerated).
- Atomic write: written to `<name>.tmp` and then renamed.
- **Migrations**: on load, if `version` is lower than the current one, migrations are applied in order; if it is higher, the file is rejected with a clear message.
- **Missing files**: the show opens anyway; cues without a file are flagged in red and cannot be started. On open, if files are missing, the UI offers to look for them. Command **Show → Relink missing files…** (`RelinkMissing`), which searches by name in a chosen folder and relinks in bulk:
  - recursive search, skipping hidden folders, names compared case-insensitively (the show may come from another system; Windows paths with `\` are recognized too); it stops after 200,000 entries so as not to get stuck on a whole disk;
  - if several files have the same name, the one sharing the most trailing folders with the original path wins; on a tie, the first in alphabetical order;
  - all relinked cues are a single undo step; if the file found has the same size, the analysis (loudness, waveform) stays valid;
  - the disk scan runs without blocking the core; the result arrives as a message ("relinked N files, M still missing");
  - when manually replacing the file of a missing cue (**Replace…**), the UI offers to look for the others in the same folder.
- ⏭ Phase 2: "Collect show" — copies all audio into an `audio/` folder next to the show and updates the paths.

### Example

```json
{
  "version": 1,
  "id": "6f1c…",
  "name": "End of year show",
  "settings": {
    "outputs": {
      "main":    { "enabled": true,  "device": "", "volume_db": 0,  "limiter": true },
      "preview": { "enabled": false, "device": "", "volume_db": -6, "limiter": true }
    },
    "video_outputs": [
      { "id": "v01…", "name": "Projector", "screen": { "name": "HDMI-1", "width": 1920, "height": 1080 },
        "geometry": [480, 270, 960, 540], "borderless": true, "fullscreen": true,
        "background": "img/logo.png", "fit": "contain", "framing": null, "open_on_load": true,
        "mirror_of": null },
      { "id": "v02…", "name": "Stage monitor", "screen": null, "geometry": [0, 0, 960, 540],
        "borderless": false, "fullscreen": false, "background": null, "fit": "contain",
        "framing": null, "open_on_load": true, "mirror_of": "v01…" }
    ],
    "panic_fade": 1.0, "loudness_target_lufs": -16, "default_fade_in": 0, "default_fade_out": 2.0
  },
  "collections": [
    {
      "id": "a12…", "name": "Act 1", "color": "#3b82f6",
      "cues": [
        { "id": "c01…", "number": "1", "name": "Opening", "audio_file": "audio/opening.flac",
          "visual": { "kind": "image", "file": "img/title.png", "output": "v01…",
                      "image_duration": null, "fit": null, "use_video_audio": true,
                      "framing": { "x": 0, "y": -0.1, "zoom": 1.2 }, "brightness": 0.8 },
          "volume_db": -3, "level_gain_db": -1.8, "start": 0, "end": null,
          "fade_in": 0, "fade_out": 3, "fade_out_at_end": false, "fade_curve": "equal_power",
          "loop": false, "follow": "after", "follow_overlap": 2,
          "stop_others": false, "stop_on_other_start": true, "compressor": null, "analysis": null }
      ]
    }
  ]
}
```

## Application settings

Saved with `fyne.Preferences` (not in the show):

- audio device, buffer size (frames) and preferred sample rate;
- preview (M10): enabled, device, room in phones;
- external control (M11): MIDI inputs, OSC (enabled, port, local only), global commands mapped to MIDI;
- recent files (max 10), last folder, reopening the last show at startup;
- defaults for new shows (copied into the show on creation): loudness target (−16 LUFS), panic fade (1 s), suggested fade-in (0) and fade-out (2 s), limiter (on);
- defaults for new cues, app only: volume, curve, fade-out at end of cue, loop, chaining, overlap, image duration, video audio, fit; fit of new output windows;
- theme (dark / light / system) and interface size;
- collapsed panels (sidebar, inspector) and collapsed inspector sections;
- stage behavior: double "stop all" = hard stop and its time window, remaining-time blinking, starting in stage mode;
- remapped shortcuts (only those that differ from the default);
- window size and layout;
- confirmation on quit with active voices (default on);
- automatic loudness analysis;
- media cache limit (default 5 GB; Video → Media cache…);
- web interface (M11h): enabled, port, HTTP, PIN, session hashes, volume from the web; the certificate in a separate file in the same folder;
- (v2) network: port, slave PIN, saved pairings (token and certificate fingerprint), slave's local audio device.
