# Cue Blaster — notes for Claude

## Language

- Commit messages in **English** (title and body).
- Code comments, tests, specifications, READMEs and log messages in English. Texts the user sees go through `internal/i18n` (Italian and English); a text without a translation is in English. User guides are in `docs/it/` and `docs/en/`; UI texts live in `internal/i18n/translations`.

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
- Write the new version in the commit message (for example "Step M12 - Protocol and master (1.5.0)").
- Do not create or push `v…` tags unless the user asks: a tag starts the release on GitHub.
- `cmd/cueblaster/FyneApp.toml` must not be updated: `scripts/package.sh` passes the computed version and build to fyne and restores the file as it was.
