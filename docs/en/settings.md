# Settings

**Show → Settings…** (`Cmd/Ctrl+,`) opens the app settings window. They apply to all shows, persist from one session to the next and take effect right away, with no "Apply" button (in number fields just press `Return` or move to another field).

Not to be confused with **Show → Show settings…** (`Cmd/Ctrl+Shift+,`), which concern only the open show and are saved in the file (see [Preparing a show](preparing-a-show.md#show-settings)).

## General

- **Reopen the last show at startup**.
- **Ask for confirmation when quitting** with cues playing.
- **Analyze the loudness** of added cues **automatically** (as in Tools).
- **Media cache limit**: the space for audio extracted from videos (see [Images and video](images-and-video.md#the-media-cache)).

## Defaults

The values new things start with. They never change existing shows and cues.

- **New shows**: loudness target, panic fade, proposed fade-in and fade-out, limiter. They're copied into the show when you create it; then they're changed in the Show settings.
- **New cues**: volume, fade curve, fade out at end of cue, loop, start the next one, overlap, exclusivity (see [Preparing a show](preparing-a-show.md#exclusivity)). For example, if you always work with chained cues, check "Start the next one at end of cue" (new cues start with the "After the end" chaining).
- **New images, videos and windows**: image duration (empty = until you stop them), use of the video's audio, fit of cues and of new output windows.

**Restore factory defaults** brings this page back to the initial values.

## Audio

Room output device (the ↻ button reads the list again if you've just connected a card), buffer and test tone: the same commands as the **Audio** menu.

**Headphone preview**: turn it on and choose a device other than the room's. "Room in phones" also lets you hear the room mix in the phones; the phones limiter is saved in the show, like its volume. See [On stage](on-stage.md#headphone-preview).

## Appearance

- **Theme**: dark (recommended in the control room), light or same as the system.
- **Interface size**: from 90% to 150%, to read better from a distance or on small high-resolution screens.
- **Language**: automatic (the system language, if it's Italian or English; otherwise English), Italian or English. The new language is used from the next start of the app. The guide and the web interface follow the app language.

## On stage

- **Stop all pressed twice** within the given time (default 1 s) becomes a hard stop of everything. If you turn it off, `Esc` always fades; for the hard stop there's the ✕ button (or a shortcut of your choice).
- **Remaining time blink**: in the last seconds (default 10) the time in the "Now playing" panel turns red and blinks. 0 turns it off.
- **Start in show mode**: the app opens with editing locked, ready for the performance.

## Shortcuts

All playback and editing actions can be bound to the keys you prefer, for example to a remote or a foot pedal that emulates a keyboard.

1. Press **Learn** next to the action.
2. Press the new combination (also `Esc`, `Tab`, or with `Cmd/Ctrl`, `Alt`, `Shift`).
3. If the combination already belonged to another action, the app asks whether to move it.

✕ removes the combination, ↻ restores the default one; at the bottom there's **Restore all shortcuts**. Changed combinations are highlighted.

- Keys without `Cmd/Ctrl` or `Alt` don't work while you're typing in an inspector field, except `Esc`.
- From the output window only GO, pause all, stop all, hard stop all, stop audio and stop visuals work.
- The standard shortcuts (new, open, save, undo, cut/copy/paste, select all), `Cmd/Ctrl+,` for settings and `Cmd/Ctrl+1…9` for collections stay fixed.

## Network

The **web interface**: a page for phones and tablets on the same network, to fire cues and stop them. Here you turn it on and find the address, the QR code, the PIN (typed by hand or with **Regenerate**), the port, the permission to change the master volume and the unencrypted option. All in [Web interface](web-interface.md).
