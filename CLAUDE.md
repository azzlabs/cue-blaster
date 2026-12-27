# Cue Blaster — notes for Claude

## Language

- Commit messages in **English** (title and body).
- Code comments, tests, specifications, READMEs and log messages in English. Texts the user sees go through `internal/i18n` (Italian and English); a text without a translation is in English. User guides are in `docs/it/` and `docs/en/`; UI texts live in `internal/i18n/translations`.
- In English, use the terms of the English interface: Room (sala), Phones (cuffia), Chaining (concatenazione), Hard stop (stop secco), Quick trim (taglio rapido), Show mode (modalità scena), Now playing (in riproduzione). Specs, guides, messages and comments use the same words.

## Branches

- Never push to `main`: the user does it.
- Work only on `develop` or on the current branch.
- When a feature is large and touches many files and the other features, always propose creating a `dev-<feature>` branch (like `dev-i18n`), to be merged into `develop` afterwards.

## Where things are

- [specs/README.md](specs/README.md): index of the specifications, glossary and decisions made. [specs/01-architecture.md](specs/01-architecture.md) has the repository layout, the dependency rules between packages and the threads.
- `internal/core` is the command core: the UI never calls the player, the engine or the model directly, it sends commands and edits and updates from events. A new user action is a command or an edit in `internal/core`, not code in `internal/ui`.
- `docs/` holds the user guides (embedded in the app's Help window), `cmd/audioprobe` and `cmd/spike-video` are developer tools, `scripts/` builds the packages.

## Translations

- Every new key goes into both `internal/i18n/translations/it.json` and `en.json`, with the same format verbs in the same order. `internal/i18n` tests fail if a key used in the code is missing or the languages differ.
- Texts in widgets always go through `i18n.T("key")`. Errors that can reach the user are `i18n.NewError("key")` (or `i18n.Wrap`), translated when they are read; `i18n.Errorf` translates immediately.
- The web page (`internal/web/static`) has its own text table in `app.js`, in both languages; English is the default until the server reports the app language.
- Tests run in English (`TestMain` in each package that checks texts).
- A new remappable action (keyboard shortcuts, global MIDI commands) needs the label `action.<id>` in both languages, and its settings group `prefs.keys.<group>`: `internal/ui` tests fail without them.

## User guides (`docs/`)

- Every change goes into both `docs/it/` and `docs/en/` (the file names differ: `uso-in-scena.md` / `on-stage.md`, and so on). The app shows the guide in its own language, and `internal/ui` tests check that links and anchors exist in every language.
- The guides are for operators, not developers: no checkbox lists and no references or links to `specs/`.
- The index order is the order of the links in each `README.md`. `compilazione.md` / `building.md` is for developers and does not appear in the app (`docs.Excluded`).

## Specifications

- When a behavior changes, update the related spec in the same commit.
- Show file (`.cueshow`): a new or changed field is documented in [specs/02-data-model.md](specs/02-data-model.md). If files saved by older versions need converting, add a migration in `internal/show/file.go` and increment `FormatVersion`; if older versions can no longer open the new files, it is a major version (see Versions).
- Code comments link to spec sections (`specs/08-video.md#framing-and-brightness`). Renaming a heading changes its anchor: search for `specs/` across the repository and update the references.

## Before committing

- `gofmt -l .`, `make test` (or `go test ./...`), `make lint` (golangci-lint if installed, otherwise `go vet`).
- After changing `go.mod` (a dependency added, removed or updated), run `make notices` to regenerate `THIRD-PARTY-NOTICES.txt`: packaging and CI fail if it is out of date. A new dependency must have a license compatible with GPL-3.0-or-later (no GPLv2-only, no proprietary).
- After editing a file that builds only on some systems (`_linux`, `_windows`, `_unix`, `_darwin`, `_other`), also run `GOOS=linux go vet` and `GOOS=windows go vet` on that package. It works only for packages that do not need cgo: `internal/video/vlc` and `internal/winctl`. The system-specific files in `internal/control`, `internal/engine` and `cmd/` (rtmidi, miniaudio, Fyne) are checked only by CI.
- CI (vet, test, build on macOS, Windows and Linux) runs only on pushes to `main` and on pull requests: on other branches nobody checks the other systems.

## Audio thread

Code called by the audio thread (the miniaudio callback: `Render`, the mixer, voices, DSP blocks) must not allocate memory, take blocking locks, do I/O or log. `TestRenderDoesNotAllocate` in `internal/engine` checks allocations.

## Running the app to check a change

`make run` starts the app; a show file can be passed as an argument (`go run ./cmd/cueblaster show.cueshow`). Development-only environment variables:

| Variable | Effect |
| --- | --- |
| `CUEBLASTER_SCREENSHOT=file.png` | Saves a screenshot of the window after 3 s and exits (no screen recording permission needed) |
| `CUEBLASTER_SETTINGS=N` | With `CUEBLASTER_SCREENSHOT`: opens the settings on tab N and captures that window |
| `CUEBLASTER_WINSIZE=1400x900` | Window size |
| `CUEBLASTER_THEME=light` / `dark` | Theme, without touching the preferences |
| `CUEBLASTER_LANG=it` / `en` | Interface language |
| `CUEBLASTER_SELECT=1` / `bottom` / `eq` | Selects the first cue; `bottom` and `eq` scroll the inspector to the compressor or the EQ |
| `CUEBLASTER_TAB=outputs` | Opens the "Video outputs" tab of the sidebar |
| `CUEBLASTER_AUTOPLAY=1` | Starts the first two cues of the first collection |
| `CUEBLASTER_LEVEL=1` | Levels all cues of the show |
| `CUEBLASTER_LIBVLC=folder` | Folder of libVLC, if VLC 3 is not in the standard paths |
| `CUEBLASTER_SYNCLOG=1`, `CUEBLASTER_VLC_VERBOSE=1`, `CUEBLASTER_VLC_OPTS` | Video diagnostics (see [specs/08-video.md](specs/08-video.md#implementation-notes)) |
| `CUEBLASTER_VIDEOTEST`, `CUEBLASTER_VIDEOREPORT=dir`, `CUEBLASTER_OUTPUTTEST=dir` | Automatic video and output window tests, with reports in `dir` |

## Versions

Versions are `major.minor.patch` (see [docs/en/building.md](docs/en/building.md#version)):

- the `VERSION` file contains the version of the commit that last changed it;
- **the patch grows by itself**: every following commit adds 1 ([`scripts/version.sh`](scripts/version.sh)). It must never be changed by hand;
- **Claude changes minor and major**, by editing `VERSION` in the same commit as the change that justifies them, with the patch at 0 (`1.4.7` → `1.5.0`, `1.5.3` → `2.0.0`).

### When to bump the minor

With a commit that gives the user something they could not do before:

- a completed [roadmap](specs/07-roadmap.md) milestone ("Step M…" commit). Milestones split into steps (M11f-1, M11f-2) take a single minor, at the first step;
- outside the roadmap, a new visible feature: a cue type, a window, a panel or a settings tab, an external control command (MIDI, OSC, web), a supported file format, a new field in the show file.

### When to bump the major

- When a roadmap "vN" is completed: **2.0.0** comes with M13, when a second computer can control the master over the network.
- With an incompatible change: a saved `.cueshow` file that previous versions can no longer open, settings or protocol (web, OSC, MIDI) that stop working as before, a removed feature.

### When to leave the automatic patch (do not touch `VERSION`)

Bug fixes, polish of existing features, performance, refactoring, tests, documentation, build, CI. Examples from the project history: "Rotella del mouse sui cursori" (mouse wheel on sliders), "Inspector: i titoli delle sezioni non spariscono più" (inspector section titles no longer disappear), "Windows build fix".

If it is unclear whether a commit deserves the minor, leave the patch and ask in the reply to the user.

### What to do when changing `VERSION`

- Update the roadmap's [Versions](specs/07-roadmap.md#versions) table and the "Version" line below the milestone title (the version does not go in the title: it would change the link anchor).
- Write the new version in the commit message (for example "Step M12 - Protocol and master (1.6.0)").
- Do not create or push `v…` tags unless the user asks: a tag starts the release on GitHub.
- `cmd/cueblaster/FyneApp.toml` must not be updated: `scripts/package.sh` passes the computed version and build to fyne and restores the file as it was.
