# Building

How to build Cue Blaster from source and make the packages on macOS, Windows and Linux. To install the ready-made packages see [Installation](installation.md).

Cue Blaster uses cgo (Fyne for the interface, miniaudio through malgo for audio), so every system needs Go **and** a C compiler. You build on the target system: cross-compiling is not supported (see [Packages for all systems](#packages-for-all-systems)).

## Common requirements

- **Go**: the version stated in `go.mod`. With a recent Go already installed there's no need to update it by hand: on the first command it downloads the required toolchain by itself (`GOTOOLCHAIN=auto`, the default).
- **C compiler**: different for each system, see below.
- **`make`** (optional): the `make …` commands are shortcuts for `go build`, `go test` and the scripts in `scripts/`.
- **The `fyne` command**, only for packages. Better to use the same version as the CI:

  ```sh
  go install fyne.io/tools/cmd/fyne@v1.7.5
  ```

  It ends up in `$(go env GOPATH)/bin`: `scripts/package.sh` looks for it there even if the folder isn't in the `PATH`.
- **VLC 3** (optional): only needed to try images and videos. libVLC is loaded at runtime, so building needs neither headers nor libraries.

## macOS

1. Install the Xcode Command Line Tools (C compiler, `make`, `git`):

   ```sh
   xcode-select --install
   ```

2. Install Go (from [go.dev/dl](https://go.dev/dl/) or `brew install go`).
3. For images and videos install VLC in `/Applications` (or in `~/Applications`).

Build and run:

```sh
make run      # starts the app
make build    # binary in bin/cueblaster
make test
```

**Package** (`dist/CueBlaster-<version>-macos.zip`):

```sh
make package
```

`make package` takes libVLC from `/Applications/VLC.app`, which only contains the architecture of the installed VLC. To include the universal libVLC (Intel and Apple Silicon), as the CI does:

```sh
VLC_DIR=$(scripts/fetch-vlc.sh /tmp/vlc) make package
```

`fetch-vlc.sh` downloads the VLC DMG (version and checksum fixed in the script) and mounts it in `<folder>/mnt`. The script signs the app ad hoc (`codesign --sign -`): enough to make it start, but when opening it macOS still shows the warning described in [Installation](installation.md#macos).

## Windows

On Windows you use **MSYS2**: it provides the MinGW-w64 compiler for cgo and the bash shell for `make` and the scripts in `scripts/`.

1. Install Go with the installer from [go.dev/dl](https://go.dev/dl/) (it goes in `C:\Program Files\Go`).
2. Install [MSYS2](https://www.msys2.org/) and open the **MSYS2 UCRT64** shell from the Start menu.
3. Install compiler, `make` and 7-Zip (7-Zip is needed by `fetch-vlc.sh`):

   ```sh
   pacman -S --needed mingw-w64-ucrt-x86_64-gcc make p7zip git
   ```

4. Make Go and the commands installed with `go install` visible (you can add these lines to `~/.bashrc`):

   ```sh
   export PATH="/c/Program Files/Go/bin:$PATH"
   export PATH="$(cygpath -u "$(go env GOPATH)")/bin:$PATH"
   ```

5. Check that cgo finds the compiler:

   ```sh
   go env CC CGO_ENABLED    # gcc  1
   gcc --version
   ```

   If `CGO_ENABLED` is `0`, run `go env -w CGO_ENABLED=1`.

6. For images and videos during development install 64-bit VLC 3 (in `C:\Program Files\VideoLAN\VLC`).

From here the commands are the same as on macOS (`make run`, `make build`, `make test`), always from the UCRT64 shell. Without MSYS2 you can also build from PowerShell or the Command Prompt with `go build ./cmd/cueblaster`, as long as a MinGW-w64 `gcc` is in the `PATH`. The packaging scripts, however, require bash.

**Package** (`dist/CueBlaster-<version>-windows-amd64.zip`, with the `vlc/` folder next to the exe):

```sh
VLC_DIR=$(scripts/fetch-vlc.sh "$TEMP/vlc") make package
```

Without `VLC_DIR` the package is created anyway, but without video (with a warning). The zip is created with PowerShell (`Compress-Archive`), which the script calls by itself.

## Linux

Install Go (from the package manager, if it's recent enough, or from [go.dev/dl](https://go.dev/dl/)) and the development libraries for OpenGL, X11, Wayland and ALSA:

```sh
# Debian, Ubuntu (it's what the CI uses)
sudo apt install gcc make libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev wayland-protocols libasound2-dev

# Fedora
sudo dnf install gcc make mesa-libGL-devel libXcursor-devel libXrandr-devel \
  libXinerama-devel libXi-devel libXxf86vm-devel wayland-devel libxkbcommon-devel \
  wayland-protocols-devel alsa-lib-devel
```

Images and videos need the system's libVLC:

```sh
sudo apt install libvlc5 vlc-plugin-base     # Debian, Ubuntu
```

Then `make run`, `make build`, `make test` as on the other systems.

**Packages** (in `dist/`: `CueBlaster-<version>-linux-<arch>.tar.xz` and `.AppImage`):

```sh
make package
```

On Linux libVLC is not included: the packages use the system's. For the AppImage the script downloads `appimagetool` if it doesn't find it in the `PATH`, and FUSE is not needed on the build machine. The AppImage contains the AppStream metadata (`usr/share/metainfo/com.azzlabs.cueblaster.appdata.xml`, with the commit's version and date), which `appimagetool` validates if it finds `appstreamcli` (package `appstream`).

The AppImage only starts on distributions with a glibc equal to or newer than that of the machine it was built on. That's why the CI builds it on Ubuntu 22.04: if you build it on a recent distribution, it only runs on equally recent systems.

## Packages for all systems

The official packages are built on GitHub Actions ([`.github/workflows/release.yml`](../../.github/workflows/release.yml)), one machine per system:

- **tag `vX.Y.Z`**: builds the three packages and publishes them in a GitHub release. Better to use the commit's version, the one printed by `make version`:

  ```sh
  v=$(scripts/version.sh) && git tag "v$v" && git push origin "v$v"
  ```

- **manual run** (Actions → Release → Run workflow): builds the packages and leaves them as artifacts of the run, without a release. It's the simplest way to get the package for a system you don't have at hand.

Every package includes `LICENSE` and `THIRD-PARTY-NOTICES.txt`, the licenses of the libraries compiled into the app. After adding, removing or updating a dependency in `go.mod`, regenerate it with `make notices`: `scripts/package.sh` and CI stop if it's out of date.

## Version

Versions are `major.minor.patch` and are computed by [`scripts/version.sh`](../../scripts/version.sh) (`make version` prints them):

- the [`VERSION`](../../VERSION) file contains the version of the commit that last changed it (for example `1.3.0`);
- each following commit adds 1 to the patch: three commits later, the version is `1.3.3`;
- the **build number** is the total number of commits, and always grows, even when the patch goes back to 0.

The version depends only on the commit, so packages built on the three systems (locally or in CI) have the same patch. The full git history is needed: in a shallow clone the script stops (`git fetch --unshallow`).

Minor and major don't change by themselves: you edit `VERSION` (for example from `1.3.4` to `1.4.0`) in the same commit as the new feature, and from that commit the patch starts again from 0. The rules on when to do it are in [`CLAUDE.md`](../../CLAUDE.md).

- `make run` and `make build` write the version into the binary, with `-dirty` if there are uncommitted changes (for example `1.3.3-dirty`).
- `make package` uses `PKG_VERSION` (`make package PKG_VERSION=1.3.0`) or the `VERSION` variable if set, otherwise the computed one; the build number comes from `BUILD_NUMBER` or is the computed one.
- `fyne package` rewrites [`cmd/cueblaster/FyneApp.toml`](../../cmd/cueblaster/FyneApp.toml) (it increments `Build`): `scripts/package.sh` puts it back as it was, so after a package there's nothing to commit.

## Common problems

| Symptom | Cause and solution |
| --- | --- |
| `cgo: C compiler "gcc" not found` / `build constraints exclude all Go files` in fyne or malgo | The C compiler is missing, or cgo is disabled. Install it as described above and check `go env CGO_ENABLED` (it must be `1`). |
| `fatal error: GL/gl.h` or `X11/Xlib.h: No such file` (Linux) | The development libraries are missing: `libgl1-mesa-dev xorg-dev`. |
| `fyne command not found` | `go install fyne.io/tools/cmd/fyne@v1.7.5`. |
| `VLC not found (VLC_DIR), package without video` | Pass `VLC_DIR=$(scripts/fetch-vlc.sh <folder>)`, or on macOS install VLC in `/Applications`. With `NO_VLC=1` the script creates the package without video on purpose and doesn't show the warning. |
| `libVLC arm64 only` (or `x86_64`) on macOS | The installed VLC is not universal: use `fetch-vlc.sh` as above. |
| Outside MSYS2 the exe says that `libstdc++-6.dll`, `libgcc_s_seh-1.dll` or `libwinpthread-1.dll` was not found (Windows) | The MinGW runtime was not linked statically. [`cmd/cueblaster/link_windows.go`](../../cmd/cueblaster/link_windows.go) does it with `-static`; `scripts/package.sh` checks with `objdump` that the exe imports only system DLLs. Rebuild with the updated source. |
| `git not found: it is needed to compute the version` (Windows) | The MSYS2 UCRT64 shell doesn't see Git for Windows. Install git in MSYS2 (`pacman -S git`) or inherit the Windows `PATH` (`MSYS2_PATH_TYPE=inherit` in `C:\msys64\ucrt64.ini`). |
| `7z: command not found` (Windows) | `pacman -S p7zip`, or install 7-Zip and add it to the `PATH`. |
| Video cues in development say libVLC is missing | VLC 3 is not installed in the standard paths: point to the folder containing the library with `CUEBLASTER_LIBVLC=<folder> make run`. |
