# 05 — Interface

Inspired by VLC: a single window, menu at the top, list in the middle, transport bar at the bottom. Designed for the operator on stage: large main elements, state readable from a distance, everything controllable from the keyboard.

## Layout

```
┌────────────────────────────────────────────────────────────────────────────────────┐
│ Show  Edit  Playback  Audio  Video  Tools  Help                                    │  menu
├──────────────┬──────────────────────────────────────────────────┬──────────────────┤
│[Coll.][Video]│  Act 1                                 [+ File]  │ INSPECTOR        │
│ COLLECTIONS  │                                                  │                  │
│ ▸ Act 1   ●2 │ ┌──┬────┬──────────────┬──────┬─────┬────┬────┬──┐│ Opening          │
│   Act 2      │ │▶ │ #  │ Name         │ Dur. │ Vol │ In │Out │↓ ││ file: opening…   │
│   Effects ●1 │ ├──┼────┼──────────────┼──────┼─────┼────┼────┼──┤│ ┌──────────────┐ │
│   Lobby      │ │  │ 1  │ Opening   ▓▓▓▓░░ 1:12/3:40 │ −3  │ 0  │ 3  │↓ ││ │ ∿∿ waveform ∿│ │
│              │ │▸ │ 2  │ Choir enters │ 2:05 │  0  │ 1  │ 2  │  ││ └──────────────┘ │
│              │ │  │ 3  │ Storm        │ 0:48 │ +2  │ 0  │ 4  │  ││ Volume  ──●── −3 │
│              │ └──┴────┴──────────────┴──────┴─────┴────┴────┴──┘│ Fade in  0.0 s   │
│ [+] [−]      │                                                  │ Fade out 3.0 s   │
├──────────────┴──────────────────────────────────────────────────┤ Start / End      │
│ NOW PLAYING                                                     │ Chaining         │
│ Opening (Act 1)      ▓▓▓▓▓░░░░ 1:12 −2:28  [▮▮] [■] [✕]  ▮▮▮▯  │ Compressor …     │
│ Rain (Effects)       ▓▓▓▓▓▓▓▓░ loop        [▮▮] [■] [✕]  ▮▮▯▯  │ Loudness −14.2   │
├─────────────────────────────────────────────────────────────────┴──────────────────┤
│ [  GO  ][■][✕] [♪■][🖥■]  next: 2 · Choir enters             Room ──●── 0 dB ▮▮▮  Phones ─●─ │ transport
├────────────────────────────────────────────────────────────────────────────────────┤
│ Device: MacBook Speakers · 48 kHz · buffer 512 · voices 2 · driver delays 0        │ status
└────────────────────────────────────────────────────────────────────────────────────┘
```

### Collapsible panels

The sidebar (Collections / Video outputs) and the inspector collapse with the arrow button in their top corner (← above the tabs, → next to the "Inspector" title), or from **View → Collections and video outputs** / **View → Inspector** (remappable actions, no default shortcut). When collapsed, a thin strip with the arrow remains to reopen them; the space goes to the list and the "Now playing" panel. The state is remembered across sessions; on reopening, the dividers go back where they were. Actions that show a sidebar tab (e.g. `Cmd/Ctrl+Shift+V`, Video outputs) reopen it.

- **Double-clicking the divider** collapses the panel, or reopens it if collapsed (our own divider, `panelSplit`: Fyne's does not allow intercepting the double click).
- In the **sidebar strip**: an eye for each output window, which works like "Show" in the Video outputs tab (opens or hides the window); at the bottom "Collections and outputs", written vertically.
- In the **inspector strip**: the icon of every section shown for the current selection, in inspector order. A click opens the inspector with only that section expanded (the others collapse). At the bottom "Inspector", written vertically.
- Every strip icon has a **tooltip** with the function name. Tooltips live in a layer above the content that does not respond to the mouse (a Fyne overlay would intercept mouse hover).

### Collections (sidebar)

- List of the show's collections; a dot with the number of active voices per collection.
- Context menu (right click): **Rename…** (popup with the name preselected), **Background…** (see [08](08-video.md#collection-background)), move up/down, new collection, delete. An icon next to the name marks collections with a background.
- Add, rename, duplicate, delete (with confirmation if not empty), reorder, color. Reordering with the ↑/↓ buttons (Fyne does not offer dragging of list items; ⏭ dragging with a custom widget).
- The selected collection is the **active collection**: GO acts on it.

The sidebar has two tabs: **Collections** and **Video outputs**. The second lists the output windows, with state and commands to open them, close them, make them borderless or fullscreen and **bring them back to the current screen** (details in [08](08-video.md#video-outputs-panel)). The tab appears from milestone M8; a dot marks windows with a cue on air.

### Cue list

- Columns: state/▶, number, type (note icon for audio-only cues, image, video, image+audio) and name (with a built-in progress bar when active), effective duration (between start and end), volume (the manual one: leveling is shown in the inspector), **effective LUFS** (measured + volume + leveling, i.e. how loud it will sound; "…" while analyzing, "—" if not measured or stale, "−∞" at volume −∞, empty without audio), fade-in, fade-out, chaining. For visual cues, the output window name below the name.
- The cues of a **chain** (see [04](04-cues-and-playback.md#chains)) are joined by a vertical bar on the left, with the link indicator in the chaining column: ↓ `after` (with the overlap), ⇉ `with` (with the delay). Double-clicking the bar or **Select chain** in the context menu selects the whole chain.
- The **playhead** row is highlighted with a ▸ indicator and a strong border; the **selected** row (for the inspector) is distinct from the playhead.
- Active cues have a colored background and progress; missing/error ones are red.
- Adding files: «File…» and «Folder…» buttons, menu, **drag & drop** of files or folders from the system (inserted after the selection). Folders are read in alphabetical order (one level), filtering the supported formats; unsupported files are reported. File dialogs open at 90% of the window (Fyne's cannot be resized by hand). Fyne's dialog opens one file at a time: to add many, use the folder or drag & drop. Images and videos create visual cues. To get an image + audio cue use the inspector: **Add image…** on an audio cue, **Add audio…** on an image cue (instead of dropping onto a row, which Fyne cannot tell apart from dropping onto the list).
- Selection happens on mouse button press (not on release, which Fyne delays to detect double clicks), so the inspector and highlighting respond immediately.
- Context menu (right click): **Rename…** (popup with the name preselected, `Enter` confirms), playhead, start/pause/stop, **Start in phones** (with the preview enabled), **Select chain**, cut/copy/paste, move, delete.
- Reordering with `⌥↑`/`⌥↓` or from the context menu (right click), cut/copy/paste between collections (M3), delete with `Del` (with confirmation if active).
- Multiple selection: `Cmd/Ctrl+click` adds or removes a cue, `Shift+click` selects the range, `Cmd/Ctrl+A` the whole collection. With several cues the inspector shows only the common fields (volume, fades, curve, fade at end of cue, loop, color; chaining from M4); a field with different values stays empty with the text "(mixed)" and typing into it applies it to all.
- Cut/copy/paste (`Cmd/Ctrl+X/C/V`, also from the context menu): pasting goes after the last selected cue, even in another collection. Copies get new IDs; the number is kept if it is free in the destination collection, otherwise it becomes the first free integer. The cue color tints the row.
- "Set playhead here" (click on the left margin of the row, context menu or `Shift+Enter` on the selected cue).
- Next to GO is the name of the next cue ("end of list" when the playhead is past the last one).

### "Now playing" panel

One row per active voice, from any collection: name and collection, progress with elapsed and remaining time (**scrub**: a click or drag on the bar moves the cue to that point; on hover a line and an `m:ss.d` label show the point; the visual follows the audio; not for images without a duration), state (fade-in/out, paused, loop), pause/stop/hard stop buttons, meter. For cues with the compressor on, next to the meter, the gain reduction ("red.", orange bar growing from the right, 20 dB full scale). The remaining time blinks in the last 10 s.

### Inspector

The exclusivity flags ("Stop other cues when it starts", "Stops when another cue starts") are in the Playback section (see [04](04-cues-and-playback.md#exclusivity)).

Editing of the selected cue, in titled sections (Playback, Image/Video, Loudness, Graphic EQ, Compressor, Quick trim, External control, Color and notes) with wider spacing than the rest of the interface. Each section has an icon next to its title (the same as in the collapsed inspector strip) and collapses and expands with a click on the title (▾ expanded, ▸ collapsed): the state is per section, stays the same when moving from one cue to another and is remembered across sessions (app preferences); a right margin keeps the controls (and the waveform end marker) clear of the scroll bar. Content: name, number, notes, file (replace), volume, fade-in/out and curve, `fade_out_at_end`, start/end (also by dragging the markers on the **waveform**), loop, chaining and overlap, compressor, loudness results and leveling gain. "Listen to start" and "Listen to end" buttons to test the trim points.

- Fields apply on `Enter` or when leaving the field; times accept `m:ss.mmm`, `h:mm:ss.mmm` or seconds, with comma or dot. An invalid value reverts to the previous one with a warning in the status bar.
- Volume, loop and end also apply immediately to the playing cue; the volume slider goes from −∞ (at the bottom, −60 dB) to +12 dB.
- The waveform is scaled to the file's peak, so quiet tracks stay readable too. The playback position moves over it.
- **Loudness** section (also with several cues): measurement (`−14.2 LUFS · peak −1.3 dBTP`, or "not measured", "analyzing…", "stale" if start or end changed; with several cues "N of M measured"), leveling gain ("not leveled", "+2.1 dB"), **Analyze** (re-measure), **Level** (to the show target) and **Clear** (removes the leveling) buttons. Level and Clear are locked in show mode.
- **Graphic EQ** section (M11b, before the Compressor): see [06](06-dynamics-and-leveling.md#graphic-eq).
- **Compressor** section (also with several cues): **On** checkbox, preset menu (or "Custom", plus the show presets with ★), **⋯** menu (copy, paste, save as preset, delete preset, see [06](06-dynamics-and-leveling.md#copy-and-presets)), threshold, ratio, attack, release, knee and makeup (empty if they differ between cues), the curve **graph** with the live point, **Re-analyze with processing** (only with EQ or compressor on) and **Remove** buttons. The parameters appear only if at least one cue has a compressor. Turning it on for already leveled cues offers to re-analyze them.

Loudness-related menus (M5):

- **Tools → Analyze loudness** › selected cues / collection / whole show (also re-measures those already measured).
- **Tools → Level…** (`Cmd/Ctrl+Shift+L`): picks the scope (selection, active collection, show) and remembers target and limits. The result ("N cues leveled…", limited cues or cues without a measurement) goes to the status bar.
- **Tools → Analyze added cues automatically**: checkbox, app setting (default on). It applies to added cues and to those whose file, start or end change; opening a show analyzes nothing by itself.
- **Tools → Start / Stop the web interface**: like the "On" checkbox in the Network tab. With the server running it is followed by a status item ("Web on · PIN … · devices: N", or the error if it did not start) that opens the Network tab. See [09](09-network.md#web-interface-m11h).
- **Show → Show settings…** (`Cmd/Ctrl+Shift+,`): loudness target with the −23 / −16 / −14 shortcuts and "Use as target for new shows"; panic fade; fade-in and fade-out suggested for new cues; room master limiter. Changes can be undone with `Cmd/Ctrl+Z`. If the target changes and there are leveled cues, it asks "Re-level the N already leveled cues?".
- During analysis the status bar shows "Loudness analysis 3/12".

For visual cues, **Visual** section: file (replace/remove), thumbnail, output window, fit, **framing** (X %, Y %, zoom %, "Use the window's") and **brightness** (0–100 %), applied immediately to the visual on air (see [08](08-video.md#framing-and-brightness)), image duration (or "until stopped"), use of the video's audio, audio extraction state. A button to add or remove the audio file on an image cue.

**Playback** section: chaining is a menu (None / After the end / Together) with the field it needs next to it: **overlap** for "After the end", **delay** for "Together". With the preview enabled, the 🎧 **Start / stop in phones** button sits below "Listen to start/end" (which then play in phones).

**External control** section (M11, after quick trim): the cue's MIDI trigger (e.g. "Note 60 (C3) · ch. 1"), **Learn**, **Remove**, and **If already playing** (Restart / Stop / Hold). See [10](10-external-control.md).

### Transport bar

A large GO, with the name of the next cue; two icon-only buttons: **■ stop all with fade** (the show's panic fade) and **✕ hard stop all** (panic, no fade). Next to them, slightly apart, two light-blue buttons: **♪■ stop audio** (only cues without a visual: images stay on air) and **🖥■ stop visuals** (only cues with images or videos), each with the cue's fade-out (see [04](04-cues-and-playback.md#stop-hard-stop-and-panic)). The buttons have a translucent background and a border in the action's color (green, yellow, red, light blue), readable on both dark and light themes. **Master volumes** always visible:

- **Room master** (main output): large fader with the value in dB, stereo meter, limiter indicator ("LIM" with the reduction in orange; yellow warning "LIM: lower the master"; "LIM off"). Double click = back to 0 dB.
- **Phones master** (preview, M10): visible when the preview is enabled, in a row above the room master with the same fader, meter and limiter indicator; at the end of the row the **Listen to room** switch (room in phones), highlighted when on.

The master volume can also be adjusted from the keyboard and from **Audio → Master volume**. Changes are saved in the show.

### Mouse wheel on sliders

The volume sliders (room and phones master, cue volume), the EQ bands and the visual's brightness can also be adjusted with the mouse **wheel** (or trackpad) while hovering over them: 1 dB per notch for volumes, 0.5 dB for the EQ, 5 % for brightness. The value snaps to the step grid; trackpad half-notches add up. Outside the sliders the wheel scrolls the panel as usual; a disabled slider ignores it.

## Guide

**Help → Cue Blaster guide** (`F1`, remappable) opens a window with the guides from `docs/` in the interface language (`docs/it/`, `docs/en/`), embedded in the binary (`docs` package, `go:embed`): the app does not depend on the folder on disk. The build guide (`compilazione.md`, `building.md`) is for developers and does not appear; the lines that mention it are removed, as are those that point to the guide in the other language.

- On the left the index: the guides in README order (the README acts as the introduction), each with its sections (`##` headings). A click shows the guide and scrolls to the section.
- Above the index the **search**: it keeps only guides and sections containing the text, with the number of sections found.
- On the right the formatted text (headings, lists, tables, code). Links to other guides stay in the window, including to a section (`uso-in-scena.md#preascolto-in-cuffia`; an anchor to a `###` heading leads to the section containing it); external links open in the browser; links to files the app does not contain (specifications) become plain text.
- A single window: reopening it brings it to the front.

**Help → License** opens a window with the GNU GPL v3 text and the third-party notices (`THIRD-PARTY-NOTICES.txt`), in two tabs, embedded in the binary (root package `cueblaster`, `go:embed`). The license texts stay in English, as published; the short introduction above them (copyright, GPL version 3 or later, no warranty, source address) is translated. A single window, like the guide.

## Settings

**Show → Settings…** (`Cmd/Ctrl+,`) opens a separate window with the app settings (saved with `fyne.Preferences`, valid for all shows). Every change is applied and saved immediately; numeric fields on `Enter` or when leaving the field. The tabs, on the left:

- **General**: reopen the last show at startup (default off); confirm on quit with cues playing (default on); automatic loudness analysis of added cues (the same checkbox as in the Tools menu); media cache limit.
- **Defaults**, in three groups, plus "Restore factory defaults":
  - *New shows*: loudness target, panic fade, fade-in and fade-out suggested for new cues, room limiter. They act as a **template**: they are copied into the show when it is created (new show or untitled show at startup); from then on the Show settings apply.
  - *New cues* (app only, not in the show): volume, fade curve, fade-out at end of cue, loop, start the next one, overlap, exclusivity (stop the others: off; stop when another starts: on).
  - *New images, videos and windows*: image duration (empty = until stopped), use of the video's audio, cue fit (default "like the window"), fit of new output windows. Images without audio do not take the loop.
- **Audio**: output device (with "System default" and a button to refresh the list), buffer (with the indicative latency), test tone, device state. These are the same commands as in the Audio menu. **Preview** group (M10): on, phones device (error if it is the room one), room in phones, phones limiter (saved in the show, like the phones volume), device state. The **Audio** menu has "Headphone preview…" (opens this tab), "Room in phones" and the phones volume ±1 dB; the status bar shows the phones device.
- **External control** (M11): MIDI inputs, global commands with Learn, OSC and monitor, see [10](10-external-control.md#settings).
- **Network** (M11h, last tab): web interface (on, port, HTTP, PIN, volume from the web, URL and QR code, fingerprint, connected clients), see [09](09-network.md#network-tab). In M12 also master and slave.
- **Appearance**: dark / light / system theme (the View → Light theme menu toggles dark and light); interface size 90–150% (scales all theme measures and the list columns); language (automatic, Italian, English; applies from the next start, see [Language](#language)).
- **On stage**: "Stop all" pressed twice within N s (default 1) becomes a hard stop (can be disabled; does not apply to the transport ■ button); blinking of the remaining time in the "Now playing" panel in the last N s (default 10, 0 = never: the time turns red and blinks, not when paused); start in show mode (after opening the show).
- **Shortcuts**: see below.

## Keyboard shortcuts

Show control and editing actions are **remappable** in the **Shortcuts** tab of the settings: for each action the current combination (highlighted if different from the default), **Learn** (press the new combination, including `Esc`, `Tab` or with `Cmd/Ctrl/Alt`), remove and restore; at the bottom "Restore all shortcuts". If the combination is already used by another action it asks whether to move it. Only actions that differ from the default are saved.

- Combinations with `Cmd/Ctrl/Alt` are shortcuts: they work even while typing in a field; if the action has a menu item the combination sits on the item (on macOS the native menu handles it). Other keys (including with `Shift`) apply only outside fields and appear in brackets in menu items.
- During "Learn" the action shortcuts are suspended, in the native menu too.
- `Esc` in a field applies the value, leaves the field and runs the action bound to `Esc`.
- From the output window only GO, pause all, stop all, hard stop all, stop audio and stop visuals apply.
- Fixed (not remappable): new, open, save, save as, undo/redo, cut/copy/paste, select all, settings and `Cmd/Ctrl+1…9`.

Actions and defaults:

| Key                | Action                                         |
| ------------------ | ---------------------------------------------- |
| `Space`            | GO                                             |
| `Esc`              | Stop all (twice: hard stop all)                |
| —                  | Hard stop all (panic)                          |
| —                  | Stop audio, stop visuals                       |
| `F2`               | Rename the selected cue                        |
| `Del` / `⌫`        | Delete the selected cues                       |
| `⌥↑` / `⌥↓`        | Move the selected cues                         |
| —                  | Show mode, Identify, Light theme               |
| `↑` / `↓`          | Previous/next selection                        |
| `Shift+↑/↓`        | Move the playhead                              |
| `Enter`            | Start/stop the selected cue                    |
| `Alt+Enter`        | Start/stop the selected cue in phones (M10)    |
| `S` / `Shift+S`    | Stop / hard stop the selected cue              |
| `P` / `Shift+P`    | Pause cue / pause all                          |
| `I` / `O`          | Cue start / end at the current position (quick trim) |
| `Alt+I` / `Alt+O`  | Reset start / end                              |
| `Cmd/Ctrl+↑/↓`     | Room master +1 / −1 dB                         |
| `Cmd/Ctrl+Shift+↑/↓` | Phones master +1 / −1 dB (M10)               |
| —                  | Room in phones, Select chain                   |
| `Cmd/Ctrl+Shift+V` | Opens the "Video outputs" panel                |
| `Cmd/Ctrl+Alt+H`   | Brings all output windows to the current screen (emergency) |
| `Cmd/Ctrl+1…9`     | Switch to collection N                         |
| `Shift+Enter`      | Playhead on the selected cue                   |
| `Cmd/Ctrl+S`, `O`, `N` | Save, open, new show                       |
| `Cmd/Ctrl+Shift+,` | Show settings                                  |
| `Cmd/Ctrl+,`       | Settings (fixed)                               |
| `F1`               | Guide                                          |
| `Cmd/Ctrl+Shift+L` | Level…                                         |
| `Cmd/Ctrl+Z` / `Shift+Z` | Undo / redo model edits                  |
| `Cmd/Ctrl+X` / `C` / `V` / `A` | Cut / copy / paste / select all cues |

The space bar must work as GO even when the focus is on the list; in the inspector's text fields it goes back to its normal behavior, and so do the editing shortcuts (`Cmd/Ctrl+Z`, `X`, `C`, `V`, `A` act on the text). `Esc` works **always**: in a field it applies the value, leaves the field and stops everything.

### Undo / redo

Every model edit (cue properties, add, delete, move, paste, collections, `I`/`O`) is an invertible operation with stable IDs. Continuous adjustments (volume slider, numeric fields) on the same fields of the same cues, less than 2 s apart, are undone in a single step. Playback and master volume do not enter the history. New show and open clear the history; save does not.

MIDI/OSC control: see [10](10-external-control.md) (M11). ⏭ Phase 2: per-cue keyboard hotkeys ("soundboard" mode).

## Show mode

Option **Playback → Lock editing**: disables editing, deleting and drag & drop to avoid mistakes during the show; only playback commands remain active.

- The lock lives in the core, so it applies to every command source (including the network in v2). Locked: edits to cues and collections, adding files, paste, `I`/`O`, undo and redo, new show and opening another show.
- Still active: playback and GO, playhead, pause, stop and panic, "Listen", master volume, saving and audio settings.
- It is a session setting: it is not saved in the show. It is signaled by 🔒 in the title and a show-mode label in the transport bar; the inspector stays visible but with its fields disabled.

## Theme

Dark theme by default (dark venues), light theme selectable from **View → Light theme**. The choice is an app preference (not a show one) and does not follow the operating system theme: on stage, darkness must not depend on an external setting. Consistent state colors: green = playing, yellow = fade, blue = playhead, red = error/clip.

App icon: green play button with sound waves on a dark background; the source is `assets/icon.svg`, the PNG used by the packages and the window is regenerated with `make icon`.

## Language

**Italian and English**. All texts go through `i18n.T("key")` (`internal/i18n`, files `translations/it.json` and `en.json` embedded in the binary): no text is written directly in the widgets, so adding a language means adding a file and an entry in `i18n.Languages`. The core also uses `internal/i18n` for errors and warnings that reach the user: sentinel errors are `i18n.NewError("key")` (or `i18n.Wrap`), translated when they are read, so they work even if created at startup, before the language is chosen; `i18n.Errorf` translates immediately. Logs, internal errors that only end up in the log, and the output of the developer tools (`cmd/audioprobe`, `cmd/spike-video`) are in English, with no translation; a text that reaches the user (including the web page messages and the dialog shown when the window cannot open) goes through `i18n`. At startup the language is the one in the `ui.language` preference (**Settings → Appearance → Language**: automatic, Italian, English); in automatic mode the system one (`fyne.io/fyne/v2/lang`) if available, otherwise English. The `CUEBLASTER_LANG` environment variable overrides the system language (testing). Changing language applies from the next start: texts are read when the interface is built, and restarting the app by itself would reopen MIDI ports and the web server before the old instance has closed them. A key missing in the chosen language falls back to English. Tests check that every key used in the code exists and that the languages have the same keys with the same format verbs; tests run in English (`TestMain`), and a test checks that a sentinel error follows a language change. Numbers use the language's decimal separator (`format.decimal`: comma in Italian, dot in English); fields accept both. The guide (`docs/it/`, `docs/en/`) and the web interface follow the app language.
