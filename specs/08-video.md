# 08 — Images, video and output windows

Last increment of v1 ([M8](07-roadmap.md#m8--images-video-and-output-windows)), but the data model and the architecture account for it from the start.

Images and videos are cues like the others: they live in collections, start with a click or GO, have fades, quick trim, chaining and stop. In addition they have a **video output window** on which they are shown.

## Cue types

A cue has up to two media (see [02](02-data-model.md#cue)): an **audio** and a **visual**.

| Audio         | Visual  | Cue type           | Cue duration                                                                      |
| ------------- | ------- | ------------------ | --------------------------------------------------------------------------------- |
| audio file    | —       | **audio**          | That of the file (trimmed by start/end)                                           |
| —             | video   | **video**          | That of the video (trimmed). The video's audio, if any, is the cue's audio track  |
| —             | image   | **image**          | `image_duration` seconds, or **until stopped** (`null`)                           |
| audio file    | image   | **image + audio**  | That of the audio track: the image stays for the whole duration, with the same points and fades |
| —             | slideshow | **slideshow**    | `slide_count × slide_duration` if it does not loop, otherwise **until stopped** (see [Slideshow](#slideshow-m11f)) |
| audio file    | slideshow | **slideshow + audio** | That of the audio track: the images run on their own timing over the music |
| audio file    | video   | ⏭ Phase 2          | (external audio on a video, e.g. music on a silent video)                         |

Consequences:

- with fixed-duration images and `after` chaining you get a slideshow with change through black; the **slideshow** cue (M11f) does the same from a folder, in a single cue, with crossfade;
- volume, leveling, compressor and meters apply to the cue's audio track, whatever its origin (audio file or video audio);
- quick trim applies to the cue: for a video cue it trims picture and audio together.

## Formats

- **Video**: all formats libVLC 3 reads (MP4/H.264/H.265, MOV/ProRes, MKV, WebM/VP9…), with hardware decoding where available.
- **Images**: PNG, JPEG, WebP, BMP, GIF (first frame).

## Video engine: libVLC

- **libVLC 3.0.x loaded at runtime**, not linked at build time: our own minimal bindings in `internal/video/vlc`, with `github.com/ebitengine/purego` (`dlopen`/`LoadLibrary` without additional cgo). A few dozen functions are needed (instance, media, media player, drawable, adjust, events, stream output).
- Library lookup at startup, in order: the app package folder (`.app/Contents/Frameworks`, the exe folder), the `CUEBLASTER_LIBVLC` variable, system paths (`/Applications/VLC.app/Contents/MacOS/lib`, `C:\Program Files\VideoLAN\VLC`, `libvlc.so.5`). Plugins are pointed to with `VLC_PLUGIN_PATH` where needed.
- If libVLC is **not found** or has a version other than 3.0.x: the app works normally for audio; visual cues are marked as unavailable, the "Video outputs" panel explains what to install, the status bar shows "Video unavailable". The show opens and saves without losing the visual cues.
- One libVLC `MediaPlayer` per output window, drawing into the window through its **native handle** (`SetNSObject` on macOS, `SetHWND` on Windows, `SetXWindow` on Linux/X11). Fyne ≥ 2.5 exposes the handle with `driver.NativeWindow.RunNative`.
- libVLC **does not play audio**: media are opened with `:no-audio`. All audio goes through our engine, so master, limiter, panic and meters apply to everything.
- libVLC mouse and keyboard input disabled (`SetMouseInput(false)`, `SetKeyInput(false)`): events are handled by the Fyne window.
- Images are played by libVLC as media with `:image-duration=-1`: duration is governed by the player, not by VLC.

### Video audio

1. When a video cue is added, the audio is **extracted** in the background by libVLC (stream output `#transcode{acodec=s16l}:std{mux=wav,…}`, faster than real time) into a WAV file in the **media cache**, in the user's cache folder (`<UserCacheDir>/cue-blaster/media/<hash>.wav`).
2. Cache key: absolute path, size and date of the file. Configurable cache limit (default 5 GB, the least recently used files are deleted); limit and "Clear" in **Video → Media cache…** (clearing keeps the video audio of the open show).
3. The extracted file is treated as a normal audio file: pre-roll, loudness analysis, waveform.
4. Until the extraction is finished, the cue shows the progress. If it is started anyway, the video starts silent with a warning.
5. A video **without audio**, or a cue with "Use the video's audio" off, plays a silent track as long as the (trimmed) video: fades, stop and chaining stay the same as for other cues. Volume, leveling and compressor apply only with the video's audio.

### Synchronization

- When a video cue starts, audio (engine) and video (libVLC) start together. The video is **preloaded and paused** on the first frame of the start point, so GO only has to unpause it.
- Reference: the **audio engine clock**, i.e. the voice position corrected for the device output latency.
- Every 500 ms the player compares the video position (`MediaPlayer.MediaTime`) with the audio position:
  - offset < 40 ms: nothing;
  - 40–200 ms: soft correction of the video rate (±2 %) until the offset is back in range;
  - > 200 ms: seek the video to the audio position. After a seek, the next one waits at least 2 s, then 4, 8, up to 16 s until the offset drops back below 40 ms; meanwhile only the rate is corrected. This way a decoder that cannot keep up (loaded CPU, several videos at once) does not end up in a burst of seeks that freezes the video; at the maximum wait a warning appears in the log.
- Pause, seek and stop act on both.

## Video output windows

Output windows are defined in the show (`settings.video_outputs`) and have a **name** ("Projector", "Ledwall"). Each visual cue states which window it goes to; if it does not, it goes to the first.

### Properties

| Property      | Description                                                                                       |
| ------------- | ------------------------------------------------------------------------------------------------- |
| Name          |                                                                                                   |
| Screen        | Preferred screen, identified by name and resolution. If missing on open, the primary screen is used |
| Position and size | Last geometry in windowed mode                                                                |
| Borderless    | Window without decorations (title, borders)                                                       |
| Fullscreen    | Covers the whole screen it is on                                                                  |
| Background    | What it shows when no cue is active: black (default) or an image (e.g. a logo)                    |
| Open with the show | Whether it opens automatically when the show is loaded (default yes)                         |
| Fit           | Default for cues: `contain` (black bars), `cover` (fills by cropping), `stretch`                  |

### Behavior

- **Double click** on the window: toggles fullscreen / windowed.
- Context menu (right click): borderless on/off, fullscreen, move to screen…, close. The mouse cursor hides after 2 s of inactivity.
- **Show keys** work even with the focus on the output window: `Space` (GO) and `Esc` (panic) are forwarded to the player. Other keys are ignored, so the show is not edited by mistake.
- Closing the window (from the system or the app) **hides** it: the definition stays in the show and it can be reopened. The cues that were on air on it are stopped with their fade-out.
- Changes to position, borders and fullscreen are saved in the show.

### One visual per window, change through black

A window shows **only one visual at a time**. When a visual cue starts on a window that is already busy:

1. the previous cue is **stopped** (its audio track too, with its fade-out);
2. its visual goes to **black** in half the new cue's fade-in time (minimum 0: hard cut);
3. the new visual rises **from black** in the other half; the new cue's audio track starts immediately with its fade-in.

The visual's fade-in and fade-out are **fades to black** with the same times as the cue, updated at 60 Hz: the visual behaves as if its opacity over a black background were changing (see the implementation notes). A hard stop goes to black immediately.

### Framing and brightness

Each visual cue (image or video) has, in the inspector's **Visual** section:

- **Framing**: horizontal and vertical position (% of the window) and **zoom** (%, from 10 to 1000). It is applied after fitting: the rectangle of the visual fitted to the window is scaled around the center and moved. Parts outside the window are cropped; around a shrunk or moved visual **black** is visible (even if the window has a background image). "Use the window's" goes back to the default.
- **Brightness**: maximum level of the visual, 0–100 % (default 100), like an opacity over black. The cue envelope (fade-in, fade-out, pause, change through black) works below this level: effective brightness = envelope × brightness.

Each output window has a **default framing** (Properties…), used by cues that do not have their own and by the collection background: it serves to correct a misaligned projector once and for all. The cue's framing **replaces** the window's (they do not add up).

The position and zoom fields can also be adjusted with the mouse **wheel** (or trackpad) while hovering over them: 1 % per notch, 10 % with `Shift`.

Edits from the inspector show up **immediately** on the visual on air, without fades, so you can adjust while watching the output. They are normal show edits: they can be undone with `Cmd/Ctrl+Z` and in show mode the inspector stays locked. With several cues selected, differing fields appear empty, like the others.

### Mirror outputs (M11e)

A window can be a **mirror** of another (`mirror_of`): it always shows the same visuals as the original (cues, collection background, window background), with the same fit and the same framing. It has its own name, screen, geometry, borders, fullscreen and "open with the show" instead. Example: the same video on the projector and on a stage monitor.

- It is created with **Duplicate as mirror** ("Video outputs" panel and window context menu): a new window "‹name› (mirror)", opened on the primary screen. In **Properties…** the "Mirror of" field makes it independent again (with the original's fit, framing and background, so it does not change appearance) or links it to another output; fit, framing and background are disabled while it is a mirror.
- Cues and collection backgrounds cannot choose a mirror as their window (it does not appear in the menus); a cue pointing to an output that became a mirror goes to its original.
- A mirror cannot have mirrors: duplicating a mirror creates another mirror of the original, and a window that has mirrors cannot itself become a mirror.
- Deleting the original turns its mirrors into independent outputs, with the original's settings at that moment.
- Closing the original or a mirror stops the cues on air only when **no** window of the group is still open.
- Each window has its own libVLC player, synced on its own to the audio clock (same rule as the original, offset within ~40 ms between the two): the video is decoded once per window.
- In the panel the mirror appears below its original ("↳ mirror of Projector"), with the same cue on air; "Identify" also shows "mirror of …".

### Slideshow (M11f)

A **slideshow** cue shows the images of a **folder** in sequence, with a **crossfade** between one image and the next.

**Folder and images**

- The cue saves only the **folder** (`visual.file`, same path rules as other files). Images are read from the folder **every time the cue starts** (and when the show is opened and when the cue is selected, to show their number and duration): adding or removing files in the folder changes the slideshow without touching the show.
- The folder's files with an image extension are taken (see [Formats](#formats)), **without subfolders**, ignoring hidden files; ordered by **name**, with numbers in natural order (`2.jpg` before `10.jpg`).
- Missing folder: the cue is "missing file" like the others (relinked with **Relink missing files** or from the inspector). Folder without images: the cue is in error ("no images in the folder") and does not start.
- A single image: it stays still for the whole cue, without internal fades.

**Timing**

| Field | Default | Description |
| ----- | ------- | ----------- |
| `slide_duration` | 5 s | How long each image stays, fade included (minimum 0.5 s) |
| `slide_crossfade` | 1 s | Crossfade duration; limited to half of `slide_duration`; 0 = hard cut |
| `slide_loop` | yes | After the last image it starts again from the first |

- Image *i* occupies the interval `[i × slide_duration, (i+1) × slide_duration)` of the cue position; the fade to the next one occupies the **end** of its interval. The position is that of the cue's voice in the engine (audio track or silent track, as for images), so **pause and "Go to…"** work as for other cues: after a jump the right image is shown immediately, without a fade.
- **Without audio**: with `slide_loop` the cue lasts until stopped (∞ in the list); without, it lasts `n × slide_duration` and then ends (fade-out included in the tail, like a fixed-duration image), so it can chain the next one. Start and end (quick trim) are not used, as for images.
- **With audio** (`audio_file`): the duration is that of the track, with its points and fades; images run on their own timing from the start of the voice. With `slide_loop` they start again if they finish before the music; without, the last image stays until the end of the track.
- The cue's fade-in and fade-out are, as for other visuals, fades **to black** of the whole slideshow; the cue's brightness and framing apply to all images, as does the fit.
- The change from or to another visual on the same window remains **through black** (see above).

**Crossfade: two players per window**

- **macOS**: each output window (and each mirror) has **two libVLC players** on two overlapping sub-views in the same black container, equally sized and with the same framing. One shows the current image; the other has the next one already loaded, invisible. During the crossfade the opacities of the two views are computed so that each contributes its share over black: the current `L·(1−x)`, the next `L·x`, where `L` is the visual's brightness (envelope × cue brightness) and `x` the progress. With the second view on top of the first: `a₂ = weight of the second`, `a₁·(1−a₂) = weight of the first`; this way the sum is exact even during a fade or with brightness below 100 %. When the crossfade ends the image stays in the player showing it and the free one loads the next: the roles swap without reloading anything.
- **Windows and X11**: child windows do not blend with transparency, so the image change happens **through black** in `slide_crossfade` (half down, half up), with a single player and libVLC's brightness filter, as in M11f-1. The inspector points this out below the fields ("On this system the image change goes through black").
- The second player is created together with the first when the window opens (the second view must be created from the UI thread, and the visual manager must not wait for it) and stays idle, with a transparent view, until a slideshow goes on air; other visuals use only the first. When the slideshow leaves the window the second player stops.

**Interface**

- **Add slideshow…** (Edit menu, next to "Add folder…", and the **Slideshow…** button above the list): you choose a folder; a slideshow cue named after the folder is created, after the selected cue, on the first window (which is created if there are none, as for the first image). Dragging a folder into the list still adds its files one by one.
- In the list: slideshow icon and duration (∞ when looping without audio, `n × slide_duration` without loop).
- Inspector, **Slideshow** section (title of the Visual section when the selection is made only of slideshows): folder with the number of images, **Change folder…**, **Per image**, **Crossfade**, **Restart at the end**; then window, fit, framing and brightness as for other visuals. Selecting a slideshow rereads the folder, so number and duration are up to date. Timing changes apply live to the image shown (recomputed from the position); the duration of a non-looping slideshow already on air changes at the next start.
- **Manual forward and back**: in the "Now playing" panel the row of a slideshow has **⏮ Back** and **⏭ Forward** buttons next to pause and stop. When pressed, they **pause** the cue (automatic advance stops) and move to the previous or next image with the same crossfade as the automatic change. **Pause** again resumes the automatic advance **from the image shown**, with its full time.
  - It starts from the image you see: during a crossfade, from the incoming one if it is past halfway.
  - With "Restart at the end" it wraps around (forward from the last goes to the first); without, it stops at the first and the last.
  - Without audio the jump moves the voice position to the start of the chosen image (like "Go to…"): the cue duration and its end stay consistent. While paused the cue does not end by itself, so it stays until it is stopped or resumed.
  - With audio the music does not move (it stays paused with the cue): only the image changes, and on resume the images continue from the chosen one.
  - Shortcuts, MIDI and OSC: the global actions **Slideshow: next / previous image** (no default key, mappable in Shortcuts and in the global MIDI commands) and the OSC addresses `/slideshow/next`, `/slideshow/prev` act on the **last slideshow started** among those playing.
- A slideshow cue can have an audio file: **Add audio…** in the inspector header, as for images. On an audio cue, **Slideshow…** in the Image section turns it into a slideshow + audio. An image does not become a slideshow from the inspector: you create a new cue.

⏭ Phase 2: slideshow as collection background; random order; time per image computed from the music duration; subfolders; motion effects (Ken Burns).

### Collection background

Each collection can have a **background**: an image or a video (looping, muted, not synced to any audio), on an output window (default the first). It is set from the collection's context menu (**Background…**: file, window, remove); if the show has no windows it creates one, like the first visual cue.

- It is visible on its window when the collection is the **active** one (selected in the sidebar) and there is no visual cue on the window. Changing collection changes the background (or goes back to the window's).
- It wins over the window background (Properties…), which stays underneath when the collection has none.
- In the visual manager it is a background visual with the lowest priority: a visual cue that starts takes it to black (half of its fade-in) and rises; when the cue ends the background rises back from black in 0.5 s. The "Video outputs" panel does not count it as "on air".
- On a system without libVLC the collection background is not shown.

⏭ Phase 2: animated framing (movements and zoom over time), rotation, keystone correction; crossfade between two different visual cues (the two players per window exist since M11f, only for the slideshow), overlapping layers (logo over video), external audio on video.

## "Video outputs" panel

Section of the app to keep track of the output windows: a tab in the sidebar, next to the collections (see [05](05-interface.md)).

For each window defined in the show:

| Column/action             | Description                                                                                  |
| ------------------------- | -------------------------------------------------------------------------------------------- |
| State                     | Open / hidden; icon for fullscreen and borderless                                            |
| Name and screen           | E.g. "Projector — HDMI-1 1920×1080"                                                          |
| On air                    | Active visual cue, with progress; thumbnail ⏭ Phase 2                                        |
| **Open / Close**          | Shows or hides the window                                                                    |
| **Bring here**            | Leaves fullscreen and brings the window, at reduced size, to the **app's screen**: useful if it ended up on a screen that is no longer visible or was disconnected |
| **Identify**              | Shows for 3 s the window name and screen in large type on every output window               |
| **Duplicate as mirror**   | Creates a mirror window of this one (M11e)                                                   |
| Borderless / Fullscreen   | Switches                                                                                     |
| Screen                    | Menu with the available screens: moves the window (and makes it fullscreen if it was)        |
| Add / Rename / Delete     | Management of the windows defined in the show                                                |

When a screen is disconnected, the windows that were on it are **brought to the primary screen** in windowed mode, and a warning appears.

## Implementation notes

- **Image track**: an image cue without audio plays in the engine a **silent clip** as long as `image_duration` (24 h if `null`). This way fades, stop, hard stop, panic, pause, GO and chaining work as for audio cues, without separate logic; in the list and in the "Now playing" panel the duration is `∞`. Cues without audio are not leveled and have no compressor, volume, loop or trim.
- **Brightness = voice envelope**: the engine publishes for each voice the position in the fade (0…1, linear in time); the visual manager (`internal/video`, 60 Hz) uses it as brightness. Fade-in, fade-out, fade at end of cue, panic and pause of the visual therefore follow the audio exactly. A hard stop ends the voice: the player stops and the window goes back to its background.
- **Framing**: libVLC 3 can only crop the video, not move or shrink it within the window. The player therefore draws into a **sub-view** of the output window (`NSView` child of the content view on macOS, `WS_CHILD` child window on Windows, X11 sub-window), which the manager moves and resizes: the sub-view rectangle is the window's scaled by `zoom` around the center and moved by `x·W, y·H`; inside, libVLC applies the fit as before. A zoom above 100 % makes the sub-view larger than the window, which crops it. The window background is black while a visual is present.
- **Brightness and fades**: the manager multiplies the envelope by the cue brightness. On **macOS** the result is the opacity of the video view over the black container (`alphaValue`): exact for any content, done by the compositor, and libVLC's filter stays off (hardware-decoded frames go straight to the screen). On **Windows and X11** child windows have no opacity usable with video and libVLC's `adjust` filter is used, but not with brightness alone: that subtracts a constant from the luma, crushes the shadows to black (banding) and leaves the chroma full. Contrast k and a compensating brightness are used, so that Y' = 16 + k·(Y−16) (scaling around video-range black), and saturation k; at k = 0 the luma goes to 0. It is exact with software decoding; with hardware decoding libVLC may use another implementation of the filter, to be verified in the field. `Core.Visuals()` reports the effective framing (the cue's or the window's) and brightness, so edits from the inspector arrive at the next tick (60 Hz).
- **Mirrors**: the core keeps reasoning only on originals (one visual per window, cues that stop); the visual manager receives the mirror → original map and on each mirror plays what goes on the original, preloading included.
- **One visual per window**: the core decides it (when a visual cue starts it stops, with their fade-out, the other visual cues on the same window; `Core.Visuals()` reports the active visual cues with a sequence number). The change through black is done by the visual manager: the previous goes to black in half of the new one's fade-in, the new one rises in the other half, then its voice's envelope applies. A cue that is stopping does not go back on air.
- **Manual slideshow**: for each slideshow on air the core keeps an offset (seconds added to the voice position to pick the image, used only with audio) and, during a manual change, the starting image with the time of the change: the manual crossfade runs on the system clock, because the voice is paused. The visual manager receives current, next and progress as always.
- **Slideshow (M11f)**: the core reads the folder (`show.SlideshowImages`) when the cue starts and keeps the list in the voice; `Core.Visuals()` reports for a slideshow the current image, the next and the crossfade progress (0…1), computed from the voice position: the visual manager has no clock of its own, so pause and jumps stay consistent with the audio. On macOS the manager keeps two players per output: at every tick it knows which one has the current image and which the next (loading them if missing, e.g. after a jump) and splits the brightness between the two views (see above); an image renderer does not need to sync with anything. The second view is in `winctl.VideoView` (`Handle2`, `SetOpacity2`), only where `winctl.Fades`.
- **"Projector" fullscreen**: native fullscreen is not used (on macOS it creates a Space, animates, and with "Displays have separate Spaces" off it blacks out the other screens, including the operator's). The window becomes borderless, as large as the screen and, on macOS, above the menu bar and Dock (`winctl.SetFullscreen`); on X11 `_NET_WM_STATE_FULLSCREEN` is added.
- **Window state**: screen, geometry, borders and fullscreen are saved in the show (`SetVideoOutputWindow`) but do not enter the history and can be changed in show mode too. The geometry is saved only when the window is moved or resized (checked every second), not when the app positions it on open. Name, fit, background and "open with the show" are normal, undoable edits.
- **Video cues**: the track is the extracted audio (or silence, see above); the analysis (duration, loudness, waveform) is based on the size and date of the **video**, so regenerating the cache does not make the measurements stale. Without libVLC a video cue is "unavailable" (`StatusUnavailable`), unless its audio is already in the cache: then it plays, with a black window, like images.
- **Video position**: libVLC updates `get_time` in steps (about every 500 ms). The manager interpolates it: last value + time elapsed since it changed (at the current rate); the first value after a load, a jump or a resume does not count. The comparison with the audio uses the voice position minus the output latency, estimated at two device buffers.
- **Preloading**: the video cue under a collection's playhead is preloaded on its window if the window is free and **has no background image** (the video paused on black would cover the background); on GO it only has to be unpaused. Without preloading the video starts 100 ms ahead of the audio position (libVLC's startup time) and sync corrects the rest. Measured on macOS: preloaded, the offset stays below 20 ms; cold ~40 ms, brought back with rate correction in 2–3 s.
- **UI thread**: the manager holds its lock during libVLC calls that can last tens of ms (`set_media`, `stop`), and on macOS the creation of libVLC's video output waits for the main thread. High-frequency UI reads (cues on air, 30 Hz; latency, 1 Hz) therefore do not go through the lock (atomic copy), otherwise UI and video would block each other.
- **Diagnostics**: with `CUEBLASTER_SYNCLOG=1` every sync check goes to the log (positions, offset, rate); `CUEBLASTER_VLC_OPTS` adds options to libVLC media (e.g. `:file-caching=50`) for field tests; `CUEBLASTER_VLC_VERBOSE=1` sends libVLC's log to stderr (modules used, decoding errors).
- **libVLC loads in the background** at startup (the first time, the plugin scan takes a few seconds); until it is ready the windows show the background.
- **On top of the video** libVLC draws in its own view: Fyne's context menu and "Identify" text are visible only when no visual is on air. "Identify" over video uses libVLC's marquee; the commands are always available from the "Video outputs" panel.
- `winctl` coordinates: global with origin at the top left of the primary screen, in points on macOS and in pixels on Windows and X11. The saved geometry is relative to the screen.

## Distribution

- **Pinned version**: VLC 3.0.24, downloaded from `download.videolan.org` with a verified SHA-256 checksum (`scripts/fetch-vlc.sh`): universal DMG (arm64 + x86_64) on macOS, 64-bit 7z on Windows.
- **Reduced plugins**: `scripts/bundle-vlc.sh` copies `libvlc`, `libvlccore` and only the plugins listed in `scripts/vlc-plugins.txt` (77 of 337 on macOS: 33 MB instead of 88 for a single architecture, 73 MB universal). The list comes from libVLC's log (`CUEBLASTER_VLC_VERBOSE=1`) across all video and image formats, audio extraction, brightness, marquee and snapshot. GPL decoders (`faad`, `mad`, `a52`) are excluded: AAC, MP3 and AC3 are decoded by `avcodec`. Next to the library goes a `VLC-NOTICE.txt` (LGPL, where to find the sources).
- **macOS**: in `Cue Blaster.app/Contents/Frameworks` (library and `plugins/`); every dylib is re-signed ad-hoc before signing the bundle (on Apple Silicon unsigned code does not load). Verified on the package: all formats on arm64 and, with Rosetta, on x86_64 (where the first opening of libVLC takes ~12 s).
- **Windows**: the zip contains the `Cue Blaster` folder with the exe and `vlc/` (library and `plugins/` by category); the loader looks for it next to the exe.
- **Linux**: no libVLC in the package, the system one is used (`libvlc5`, `vlc-plugin-base`).
- Without the plugin cache (`plugins.dat`) libVLC reads all of them at startup: with the reduced list loading is shorter. Loading stays in the background.
- **Starting a video**: close to the start of the file (below 0.5 s) playback starts without a seek: on some containers (MPEG-TS) a seek skips past the first keyframe and the video stays black until the next one.

## Technical notes and risks

- **Fyne does not handle screens and window positions**: to list screens, move and resize windows and remove or restore borders a small native package per operating system is needed (`internal/winctl`):
  - macOS: `NSScreen`, `NSWindow setFrame/styleMask`;
  - Windows: `EnumDisplayMonitors`, `SetWindowPos`, `SetWindowLong`;
  - Linux/X11: XRandR and `_MOTIF_WM_HINTS`.
- **Wayland**: libVLC 3 does not draw into an external Wayland surface. On Linux output windows require X11 (XWayland too). To be documented.
- **Distribution**: libVLC with the required plugins is included in the package for macOS and Windows; on Linux the system package is used (see [Distribution](#distribution)).
- **Runtime loading**: building requires neither VLC's headers nor its library, so CI and audio development do not depend on VLC. The bindings must be kept aligned with the libVLC 3.0.x ABI (version check with `libvlc_get_version` at startup).
- The main risks (drawing into the handle of a Fyne window on the three systems, mouse events over the video area, borderless and fullscreen on multiple screens) must be verified with a **prototype in M0**, before consolidating the architecture.
