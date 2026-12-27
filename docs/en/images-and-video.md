# Images and video

Images and videos are cues like the others: they live in collections, start with GO or a click, have fades, chaining and stop. In addition they're shown in an **output window**, to put on the projector, the LED wall or a second screen.

## Cue types

| Cue                | How to create it                                              | How long it lasts                                              |
| ------------------ | ------------------------------------------------------------- | -------------------------------------------------------------- |
| **Image**          | Add a PNG, JPEG, WebP, BMP or GIF file                         | The **duration** chosen in the inspector, or until you stop it (∞) |
| **Image + audio**  | On an audio cue: **Add image…** in the inspector. On an image cue: **Add audio…** | As long as the audio track                    |
| **Video**          | Add an MP4, MOV, MKV, WebM, AVI, MPG, MTS, WMV, OGV file        | As long as the video (with the quick trim start and end)       |
| **Slideshow**      | **Slideshow…** above the list (or **Edit → Add slideshow…**) and choose a folder | Until you stop it, or number of images × time per image |
| **Slideshow + audio** | On a slideshow: **Add audio…**. On an audio cue: **Slideshow…** in the Image section | As long as the audio track             |

In the list an icon tells images, images with audio, videos and slideshows apart.

- **Fades**: the fade-in rises from black, the fade-out goes down to black, with the same times as the audio. Pause, stop and panic also apply to the image.
- **Slideshow**: see [below](#slideshow). Alternatively, several image cues with a duration and **Start the next one at end of cue**.
- **Video audio**: it's extracted in the background when you add the video (the cue shows "Extracting audio …%", usually a few seconds). From then on it's a track like the others: volume, leveling, compressor, trim and waveform. For a video to keep silent uncheck **Use the video's audio**. If you start a video before extraction is done it starts muted, with a warning.
- **Fit**: *contain* shows the whole image with black bars, *cover* fills the window cropping the edges, *stretch* distorts it. By default the window's applies.
- **Position and zoom**: move and resize the visual in the window, after the fit. Position is in % of the window (X to the right, Y downward, from −100 to 100), zoom goes from 10 to 1000 %. Above 100 % the parts outside the window are cropped; below, black remains around the visual. Until you change them the window's framing applies; **Use the window's** goes back to it.
- **Brightness**: the maximum level of the visual (100 % = full). Fades, pause and changes through black work under this level: a cue at 60 % rises up to 60 % and goes down from there.

Position, zoom and brightness are visible **right away** on the visual on air: adjust them while watching the output. On the position and zoom fields the mouse **wheel** (or trackpad) also works: 1 % per notch, 10 % holding `Shift`; on the brightness slider 5 % per notch. Like other changes they're undone with `Cmd/Ctrl+Z`.

Advice for videos: **H.264 in MP4** is the lightest format to decode; ProRes is fine but weighs a lot on the disk.

## Slideshow

A slideshow cue shows the images of a **folder** one after the other, with a crossfade between them.

- Images are read again from the folder **every time the slideshow starts**: to update the photos just add them to or remove them from the folder, without touching the show. They go in name order, with numbers in natural order (`2.jpg` before `10.jpg`). Subfolders and hidden files are ignored.
- In the inspector, **Slideshow** section: the folder with the number of images, **Change folder…**, **Per image** (how long each image stays, crossfade included; default 5 s), **Crossfade** (default 1 s, at most half the time per image; 0 = hard cut) and **Start over at the end**.
- With **Start over at the end** the slideshow loops until you stop it (∞ in the list). Without it, it ends after the last image and can start the next cue.
- With an **audio track** the cue lasts as long as the music and the images go at their own pace: if they run out first they start over, or (without "Start over at the end") the last one stays.
- Pause and "Go to…" work as for the other cues: after a jump the right image appears immediately.
- **By hand**: in the "Now playing" panel the slideshow row has **⏮** and **⏭**. They pause the slideshow and move to the previous or next image, with the crossfade. Press **pause** to restart the automatic advance from the image you see. With "Start over at the end" it goes round, without it it stops at the first and the last. While paused a slideshow doesn't end by itself; with music, the music stays paused too (and doesn't move: only the image changes).
- The same commands, on the last slideshow started, can be bound to a key (**Settings → Shortcuts**, "Slideshow: previous / next image"), to a MIDI key or arrive via OSC (`/slideshow/prev`, `/slideshow/next`).
- The cue's fade-in and fade-out, fit, position, zoom and brightness apply to the whole slideshow.
- On **macOS** images blend into each other (crossfade). On **Windows and Linux** the change goes through **black** (half the crossfade going down, half going up): the inspector reminds you too.
- A moved folder is found again with **Relink missing files**; a folder without images marks the cue as an error and doesn't let it start.

## Output windows

The first visual cue creates the "Output 1" window. Windows are managed in the **Video outputs** tab of the sidebar (`Cmd/Ctrl+Shift+V`), which shows for each one whether it's open, the screen, ⛶ if it's full screen, ▢ if it's borderless and what's on air.

- The eye icon opens or closes the window; `+` adds one (for example "Projector" and "LED wall").
- The **⋯** menu contains: **Bring here**, **Identify**, **Borderless**, **Full screen**, **Move to screen**, **Duplicate as mirror**, **Properties…** (name, mirror of, fit, background, framing, open with the show) and **Delete**.
- In the inspector, **Window** chooses where the cue goes.

On the output window:

- **double click** toggles full screen and window; the right click opens the same menu;
- the mouse pointer hides after 2 seconds;
- only `Space` (GO), `Esc` (stop all) and the keys for pause and the other stop-all commands (hard stop, stop audio, stop visuals) work, if you've assigned them: other keys are ignored, so the show isn't changed by mistake;
- closing it hides it and stops the cues that were on air in it.

A window shows **one visual at a time**: if a cue starts on the same window, the previous one stops and the image goes through black (half the new one's fade-in going down, half going up).

The **framing** in **Properties…** (position and zoom) applies to all the window's cues that don't have their own, and to the collection background: it's used for example to align once and for all a projector that doesn't center the screen. **Center** resets it.

The **background** (in **Properties…**) is what's shown when nothing is on air: black, or an image like the event logo.

Each **collection** can also have its own background, an image or a **looping video** (without audio): right click on the collection → **Background…**, choose the file and the window. It's shown when that collection is selected and no visual cue is on air, instead of the window background: for example a loop for act 1 and the sponsor logo for the interval. Changing collection changes the background.

### Mirrors

To show the same thing on two screens (for example the projector and a monitor on stage) use **Duplicate as mirror**: "‹name› (mirror)" is created, which always shows what's on the original (cues, collection background, window background), with the same fit and framing. Screen, position, borders, full screen and "open with the show" are its own instead.

- In the panel the mirror sits under the original, with "↳ mirror of …" and the same cue on air.
- Cues are sent to the original: mirrors don't appear in the inspector's **Window** menu nor in the collection background's.
- In **Properties…**, **Mirror of** links a window to another or makes it independent again (it keeps the look it had). A window that already has mirrors can't become a mirror.
- Closing the original or a mirror stops the cues on air only if the last open window of the group is closed.
- Deleting the original, its mirrors become independent windows with its settings.
- Each window decodes the video on its own: two windows weigh twice as much on the computer.

Position, screen, borders and full screen of the windows are saved in the show: when you reopen it they go back where you left them (if the screen is still there).

## On stage

- **Identify** (panel or **Video** menu) writes the name of each window on it for 3 seconds: useful to understand which window is on which projector.
- **Bring here** (`Cmd/Ctrl+Alt+H` for all of them) brings the windows, shrunk, back to the app's screen: useful if a window ended up on a screen that's off or disconnected.
- If a screen is disconnected, its windows go back by themselves to the main screen and a warning appears.

Before the performance:

- [ ] Windows open on the right screens (**Identify**), full screen.
- [ ] Every video cue tried at least once on the projector.
- [ ] No cue in "Extracting audio".
- [ ] Sleep and screensaver disabled for the external screens too.

## The media cache

Audio extracted from videos lives in the user's cache folder, not next to the show: copying the show to another computer it's extracted again, by itself. **Video → Media cache…** shows the space used, the limit (default 5 GB, beyond it the least recently used files are deleted) and lets you empty it.

## If there's no video

Images and videos are shown by **libVLC**, included in the macOS and Windows packages. On Linux it must be installed (see [Installation](installation.md#linux)). Without libVLC the app works for audio: the **Video outputs** panel explains what to install, video cues are marked "Video unavailable" and output windows stay black.
