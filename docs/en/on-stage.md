# On stage

## Before going on stage

- [ ] Show saved, opened from its folder, no red cues (missing or damaged file).
- [ ] **Audio → Output device** on the right card; the **Test tone** reaches the PA.
- [ ] Room volume (**Room**, at the bottom) set with the PA on.
- [ ] Cues are leveled (inspector **Loudness** section) and trims listened to.
- [ ] Playhead on the first cue of each collection you'll use with GO.
- [ ] With images or videos: output windows on the right screens and full screen (see [Images and video](images-and-video.md#on-stage)).
- [ ] **Playback → Lock editing** on.
- [ ] On the computer: notifications off (Do Not Disturb), sleep and screensaver disabled, other apps closed, power supply connected.

## Show mode

**Playback → Lock editing** prevents changing the show by mistake during the performance: no cue edits, deletions, dragging, undo. All playback commands, the room volume and saving stay active. 🔒 appears in the title and "SHOW MODE" in the bottom bar. It's not saved in the show: when you reopen it, it's off.

## GO and playhead

The **playhead** (row with a blue border) marks the next cue of each collection. **GO** (`Space` or the green button) starts it and moves to the next one. Next to the button you can read which cue will start.

- `Shift+↑/↓` moves the playhead; `Shift+Return` moves it to the selected cue; a click on the left margin of the row does the same.
- GO on a cue that's already playing restarts it (the old one fades out).
- Chained cues start by themselves (at the end of the cue, or together with the previous one): with GO you fire only the first of the chain and the playhead skips the cues already started.
- If a cue can't start (missing or damaged file) the playhead moves on anyway, with a warning: the show doesn't stop.

## Damaged files

If an audio file is damaged (half downloaded, badly copied, faulty disk), the app doesn't freeze:

- if the file can't be read, the cue turns red with ✕ and doesn't start;
- if it starts but stops halfway or stays silent for 2 seconds, the cue stops by itself with a warning;
- the loudness analysis too, if it finds a damaged file or takes too long, moves on to the other cues.

In all these cases the cue stays marked as **damaged** (red, ✕): a GO won't fire it again by mistake. Replace the file (or re-encode it with another program): as soon as the file changes, the cue starts normally again. The mark also goes away when you reopen the show.

To find them before the performance: **Tools → Analyze loudness › Whole show** reads all the files in full and marks the damaged ones.

## Direct start

You can fire cues out of sequence, even several at once: select the cue and press `Return` (start, or stop if it's playing), or double click. Useful for effects and improvised stings.

## Stopping

| Key                   | Action                                                          |
| --------------------- | --------------------------------------------------------------- |
| `S`                   | Stop the selected cue, with its fade-out                         |
| `Shift+S`             | Hard stop of the selected cue                                    |
| `P` / `Shift+P`       | Pause / resume the selected cue / all                            |
| `Esc`                 | **Stop all**: all cues fade out with the panic fade              |
| `Esc` twice (within 1 s) | **Hard stop all**: immediate silence                          |

The same commands are in the bottom bar, next to GO: **■** stops everything with the panic fade, **✕** stops everything immediately (panic). Hovering a button in the bar shows its name with the assigned shortcut.

Right after there are two light blue buttons, to stop only part of what's playing:

- **box with a note**: stops only audio cues. Images and videos stay on air;
- **screen with a camera**: stops only cues with images or videos (including an image with its music).

Each cue fades out with its fade-out. They have no default key: you can assign one in **Settings → Shortcuts**, a MIDI key in **External control**, or use OSC (`/stop/audio`, `/stop/visual`).

`Esc` always works, even while you're typing in a field. A stop cancels chaining: the next cue doesn't start.

## The "Now playing" panel

It shows all the cues that are playing, from all collections: elapsed and remaining time, state (fade, loop, pause), meter and pause/stop/hard stop buttons. Clicking or dragging on the progress bar jumps the cue to that point; hovering shows the time before you click. With the compressor on there's also the reduction ("red."). Slideshows also have **⏮** and **⏭** to move by hand to the previous or next image (see [Images and video](images-and-video.md#slideshow)).

## Room volume and limiter

The **Room** slider is the main volume (also `Cmd/Ctrl+↑/↓`, ±1 dB, or the mouse wheel over the slider, 1 dB per notch). Next to it there's the output meter: the rectangle on the right lights up red if the signal hits the maximum.

The **limiter** (on by default) prevents the sum of several cues from going above −1 dBFS and distorting. The **LIM** indicator shows how much it's working:

- a bar moving now and then on peaks is normal;
- if the yellow warning **"LIM: lower the master"** appears, the limiter has been squashing the sound for more than a second: lower the room volume (or the cue's) and turn up the amplifier.

It's turned off in **Show → Show settings…**, for example if there's already a limiter on the mixer downstream.

## Headphone preview

With a second audio output (a USB card, the computer's headphone output) you can listen to cues without sending them to the room. It's turned on in **Settings → Audio → Headphone preview**, choosing a device other than the room's; it stays on at the next starts too.

- The **Phones** row appears in the bottom bar, with its volume (also `Cmd/Ctrl+Shift+↑/↓` or the wheel) and its meter.
- **Start in phones** (`Alt+Return`, context menu or the button in the inspector) plays the selected cue only in the phones; again stops it. It doesn't move the playhead, doesn't start chained cues and doesn't stop anything in the room. In the "Now playing" panel these entries have the headphones icon.
- **Listen to start / end** play in the phones instead of the room.
- **Listen to room** also sends to the phones what's playing in the room (with a small delay, about 40 ms): useful if you're far from the speakers or in a closed control room.
- **Stop all**, the hard stop of everything and the two light blue stops (audio, images and videos) also stop the phones.

## If something goes wrong

- **The sound drops out or clicks**: raise the buffer (**Audio → Buffer**, 1024) and close the other apps. The status bar counts the "driver delays".
- **The sound card disconnects**: audio moves to the default output and a warning appears; reconnect it and choose it again from **Audio → Output device**.
- **The app closes**: reopen it; it offers the recovery save of the unsaved changes.

## Shortcuts

These are the default ones: they're changed in **Settings → Shortcuts** (see [Settings](settings.md#shortcuts)).

| Key                       | Action                                   |
| ------------------------- | ---------------------------------------- |
| `Space`                   | GO                                       |
| `Return`                  | Start / stop the selected cue            |
| `Alt+Return`              | Start / stop in phones                   |
| `↑` / `↓`                 | Previous / next selection                |
| `Shift+↑/↓`               | Move the playhead                        |
| `Shift+Return`            | Playhead to the selected cue             |
| `S` / `Shift+S`           | Stop / hard stop the selected cue        |
| `P` / `Shift+P`           | Pause cue / pause all                    |
| `Esc` / `Esc Esc`         | Stop all / hard stop all                 |
| `Cmd/Ctrl+↑/↓`            | Room volume ±1 dB                        |
| `Cmd/Ctrl+Shift+↑/↓`      | Phones volume ±1 dB                      |
| `Cmd/Ctrl+1…9`            | Collection N                             |
| `I` / `O`                 | Start / end at current position          |
| `Alt+I` / `Alt+O`         | Reset start / end                        |
| `Alt+↑/↓`                 | Move the cue                             |
| `Cmd/Ctrl+S` / `O` / `N`  | Save / open / new show                   |
| `Cmd/Ctrl+Shift+,`        | Show settings                            |
| `Cmd/Ctrl+,`              | App settings                             |
| `Cmd/Ctrl+Shift+L`        | Level…                                   |
| `Cmd/Ctrl+Shift+V`        | Video outputs panel                      |
| `Cmd/Ctrl+Alt+H`          | Bring all output windows here            |
| `Cmd/Ctrl+Z` / `Shift+Z`  | Undo / redo                              |
