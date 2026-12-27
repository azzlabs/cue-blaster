# Preparing a show

A **show** is a `.cueshow` file with all the cues, split into **collections** (for example "Act 1", "Act 2", "Effects"). The file only contains the settings: the audio stays in the original files.

## Audio files and the show folder

Supported formats: WAV, MP3, FLAC, OGG Vorbis. Images and videos are explained in [Images and video](images-and-video.md).

The most important advice: **keep the audio files (and images and videos) in the show folder** (or in subfolders) and save the show there. The paths of files inside that folder are saved as relative, so you just copy the whole folder to another computer or a USB stick and the show works as it is.

If you open a show and some files can't be found (moved folder, different disk), the missing cues turn red and the app offers to look for them:

- **Show → Relink missing files…**: choose a folder; the app looks for the files by name in that folder and all its subfolders and relinks them in one go. If two files have the same name, it picks the one whose folders are most similar to the original. Undo with `Cmd/Ctrl+Z`.
- For a single cue: **Replace…** in the inspector. If the cue was missing, the app offers to look for the other missing files in the same folder.

Loudness measurements already taken stay valid if the relinked file is the same (same size).

## Collections and cues

- Sidebar: `+` new collection, `−` delete, pencil to rename, arrows to reorder (the same items are in the right-click menu). `Cmd/Ctrl+1…9` switches to collection N.
- Adding cues: the **File…** and **Folder…** buttons, the **Edit** menu, or by dragging files and folders onto the list. New cues go after the selected one. A folder adds its audio files in alphabetical order.
- Multiple selection with `Cmd/Ctrl+click` and `Shift+click`; changes in the inspector apply to all selected cues.
- Renaming a cue on the fly: right click → **Rename…**, type and press `Return`.
- Reordering: `Alt+↑/↓`. Deleting: `Del`. Cut/copy/paste also work between collections.
- Every change is undone with `Cmd/Ctrl+Z` and redone with `Cmd/Ctrl+Shift+Z`.

## The inspector

The panel on the right shows the properties of the selected cues. Each section closes with a click on its title: it stays closed even when you move to other cues, so you keep open only the ones you use. The → arrow at the top closes the whole inspector, and the ← arrow above the Collections / Video outputs tabs closes the left bar; to reopen them there's the arrow in the strip that remains (or the **View** menu). A **double click on the divider** also closes or reopens the panel. On stage it's useful to give more room to the list.

The strips of closed panels have shortcuts (hovering an icon shows its name):

- on the left, an **eye** for each output window: shows or hides the window, like "Show" in the Video outputs tab;
- on the right, the icon of each **inspector section**: a click reopens the inspector with only that section open.

In the compressor's number fields (threshold, ratio, attack, release, knee, makeup) you can use the mouse **wheel**, as in the other number fields: one step per notch, ten with `Shift`.

- **Name, number, notes, color**: to recognize cues on stage. Notes are a reminder (for example "starts when the actor exits").
- **Volume**: artistic adjustment in dB, even while the cue is playing (also with the wheel over the slider, 1 dB per notch).
- **Fade-in / Fade-out** in seconds and **Curve** (linear, equal power, exponential). **Fade out at end of cue** fades the tail instead of ending abruptly.
- **Loop**: the cue starts over until you stop it.

### Quick trim

To start a track at the right point or stop it before the end:

- drag the markers on the waveform, or type the times in the **Start** and **End** fields (`m:ss.mmm` or seconds);
- while the cue plays, press `I` to set the start at the current position and `O` for the end; `Alt+I` / `Alt+O` reset them;
- **Listen to start** / **Listen to end** play the first or last 5 seconds of the trim (in the phones, if the [preview](on-stage.md#headphone-preview) is on).

### Chaining

The inspector's **Chaining** menu decides what starts the following cue:

- **After the end**: the following one starts when this one ends. **Overlap** starts it a few seconds earlier, overlapping the two tracks (with fades it becomes a crossfade). In the list: ↓ (with the overlap, e.g. `↓−2`).
- **Together**: the following one starts together with this one, right away or after the given **Delay**. It's used to fire several tracks with a single GO, for example music and ambience, or music and an image. In the list: ⇉ (with the delay, e.g. `⇉+1.5`).

Linked cues form a **chain**, marked by a vertical bar to the left of the numbers. You can mix the two links: "1 together with 2, 2 after the end 3" starts 1 and 2 with one GO and 3 when 2 ends. To move or copy the whole chain, select it with a double click on the bar or with **Select chain** (context menu or Edit).

### Exclusivity

Two checkboxes decide whether a cue can play together with the others:

- **Stops when another cue starts** (on for new cues): as soon as another cue starts, this one fades out with its fade-out. It's the most convenient behavior for a sequence of tracks fired with GO.
- **Stop other cues when it starts** (off by default): useful for a clean scene change, for example the opening music of the second act that must silence everything else.

Turn the first one off for effects, beds and jingles that must play over the music. Cues started together by the same GO (or click) through chaining don't stop each other: the cue passing the baton ends by itself and cues fired with **Together** all play. The defaults for new cues are changed in [Settings → Defaults](settings.md#defaults).

The **LUFS** column of the list shows how loud each cue will sound (loudness measurement plus volume and leveling): cues with similar values have a similar perceived volume.

## Even volume: leveling

Tracks from different sources have very different perceived volumes. Leveling computes a gain for each cue that brings them all to the same **loudness** (measured in LUFS, as in radio and TV).

1. Cues are analyzed in the background when you add them (the status bar shows the progress). It can be turned off from **Tools → Analyze added cues automatically**.
2. **Tools → Level…** (`Cmd/Ctrl+Shift+L`) levels the selected cues, the collection or the whole show.
3. The gain found is shown in the inspector's **Loudness** section and can be removed. The cue's **Volume** stays yours: if you want a track 3 dB below the others, lower the volume after leveling.

The target is chosen in **Show → Show settings…** (`Cmd/Ctrl+Shift+,`): −16 LUFS is fine for live, −23 for broadcast, −14 for streaming. When you change the target the app offers to re-level the cues already leveled.

## The compressor

For tracks with too wide a dynamic range (speech with peaks, music with an ending much louder than the beginning) there's a compressor per cue, in the inspector's **Compressor** section.

- Choose a preset (**Light**, **Voice/speech**, **Containment**) or adjust threshold, ratio, attack, release, knee and makeup.
- While the cue plays, the **Now playing** panel shows how much the compressor is reducing ("red.", orange bar).
- The **graph** under the parameters shows how it works: horizontally the incoming level, vertically the outgoing one. Below the threshold (yellow line) the curve follows the diagonal; above it bends, the more the higher the ratio. While the cue plays, a dot shows where the signal is at that moment.
- The compressor lowers the perceived volume: if the cue was leveled, the app offers to **re-analyze** it (button **Re-analyze with processing**), to find the right gain taking the compression into account.

## The graphic EQ

In the inspector's **Graphic EQ** section (before the compressor) there are 10 sliders, one per octave from 31 Hz to 16 kHz, from −12 to +12 dB. The graph above shows the resulting curve.

- Just move a slider: the EQ turns on by itself. **On** turns it off without losing the settings, **Remove** deletes it.
- Ready-made presets: **Low cut** (removes rumble and mic thumps), **Voice** (cuts the lows and brings speech forward), **Brighter**, **Warmer**.
- It also works while the cue plays.
- The EQ also changes the perceived volume: after adjusting it use **Re-analyze with processing**. Until you do, the LUFS column of that cue shows "—".

## Copying compressor and EQ, show presets

The **⋯** button next to the preset menu (both for the compressor and the EQ):

- **Copy** takes the settings of the selected cue;
- select other cues (even in another collection) and choose **Paste on the selected cues**;
- **Save as show preset…** gives the settings a name: the preset appears in the preset menu of all the show's cues, with a ★, and is saved in the show file;
- **Delete the preset** when the menu shows a show preset.

## Show settings

In **Show → Show settings…**:

- leveling **Loudness target** (and whether to use it for new shows);
- **Panic fade**: how long the "Stop all" fade lasts (default 1 s);
- **Fade-in / Fade-out** proposed for new cues (the other defaults of new cues, such as curve or volume, are in the app [Settings](settings.md#defaults));
- **Room master limiter** (see [On stage](on-stage.md#room-volume-and-limiter)).

## Saving

`Cmd/Ctrl+S` saves, `Cmd/Ctrl+Shift+S` saves as. Every minute the app also makes a **recovery save** next to the show: if the computer shuts down or the app closes badly, on reopening it offers to restore the unsaved changes.
