# Installation

Packages are downloaded from the project's **Releases** page on GitHub. On macOS and Windows nothing else needs to be installed: audio and video (libVLC) are inside the app. On Linux images and videos need the system's VLC (see below).

| System  | File                                   |
| ------- | -------------------------------------- |
| macOS   | `CueBlaster-<version>-macos.zip`       |
| Windows | `CueBlaster-<version>-windows-amd64.zip` |
| Linux   | `CueBlaster-<version>-linux-x86_64.AppImage` or `.tar.xz` |

## macOS

1. Open the zip: **Cue Blaster.app** appears (it works on both Intel Macs and Apple Silicon).
2. Drag it into **Applications**.
3. On the first start macOS blocks it, because the app is not signed with an Apple certificate: close the warning, then go to **System Settings → Privacy & Security** and, at the bottom, press **Open Anyway** next to "Cue Blaster". This is needed only the first time.

Alternatively, from Terminal:

```sh
xattr -dr com.apple.quarantine "/Applications/Cue Blaster.app"
```

## Windows

1. Extract the zip: it contains the **Cue Blaster** folder (put it for example in `C:\Program Files` or on the desktop).
2. Start **Cue Blaster.exe**. The `vlc` subfolder is used for images and videos: keep it next to the exe.
3. If "Windows protected your PC" (SmartScreen) appears, press **More info → Run anyway**. This is needed only the first time.

## Linux

**AppImage** (recommended): a single file, no installation.

```sh
chmod +x CueBlaster-*-linux-x86_64.AppImage
./CueBlaster-*-linux-x86_64.AppImage
```

AppImages need FUSE 2 (`libfuse2` on Debian/Ubuntu). If it's missing, you can start it with `--appimage-extract-and-run`.

**Tarball**: installs the app in the applications menu.

```sh
mkdir cueblaster && tar -xJf CueBlaster-*-linux-x86_64.tar.xz -C cueblaster
cd cueblaster && sudo make install
```

In both cases the graphics libraries (OpenGL, X11) and a sound system (ALSA, PulseAudio or PipeWire) are needed; any desktop has them.

**Images and videos** use the system's VLC 3 library:

```sh
sudo apt install libvlc5 vlc-plugin-base     # Debian, Ubuntu
```

On other distributions install VLC 3 (or just its library) from the package manager.

Output windows require **X11**: in a Wayland session they work through XWayland (the app already starts that way), but if the video doesn't appear choose "X11 session" on the login screen.

## First start: the sound card

- **Audio → Output device**: choose the card connected to the PA system. "System default" follows the output chosen in the operating system. The choice is saved in the show.
- **Audio → Test tone**: a −18 dBFS tone to check that the sound reaches the PA.
- **Audio → Buffer**: 512 samples is fine almost always. If you hear clicks or dropouts raise it to 1024; going down to 256 or 128 reduces the delay but asks more of the computer.
- The status bar at the bottom shows device, sample rate, buffer and the "driver delays": if this number grows while playing, the buffer is too small.

If the card is disconnected while the app is open, audio moves to the default output and a warning appears.

## Appearance and language

The theme is dark by default, designed for working in the dark. **View → Light theme** switches to the light theme (useful in daylight while preparing); the choice is remembered.

The app starts in the system language if it's available (Italian or English), otherwise in English. You can choose the language in **Show → Settings… → Appearance**: the new language is used from the next start of the app.
