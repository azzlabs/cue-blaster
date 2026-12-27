package core

import (
	"log/slog"
	"os"
	"time"

	"github.com/azzlabs/cue-blaster/internal/show"
)

// Recovery save (see specs/01-architecture.md#non-functional-requirements):
// every AutosaveInterval, if there are unsaved changes, the show is
// written next to its file as <name>.cueshow.autosave (for an untitled
// show, to the file set with SetUntitledAutosave). The file is deleted
// on save, when discarding changes or on normal exit: if it is still there on
// reopening, the app did not exit cleanly.

// AutosaveInterval is the interval of the recovery save.
const AutosaveInterval = 60 * time.Second

// AutosaveSuffix is the extension of the recovery file.
const AutosaveSuffix = ".autosave"

// SetUntitledAutosave chooses where to save the recovery of the untitled
// show (usually in the user's config folder). Empty =
// no recovery for untitled shows.
func (c *Core) SetUntitledAutosave(path string) {
	c.mu.Lock()
	c.untitledAutosave = path
	c.mu.Unlock()
}

// autosavePathFor returns the recovery file of a show ("" = untitled).
func (c *Core) autosavePathFor(showPath string) string {
	if showPath == "" {
		return c.untitledAutosave
	}
	return showPath + AutosaveSuffix
}

// RecoveryFile reports whether there is a recovery save for show
// showPath ("" = untitled) newer than the show itself.
func (c *Core) RecoveryFile(showPath string) (string, bool) {
	c.mu.Lock()
	auto := c.autosavePathFor(showPath)
	c.mu.Unlock()
	if auto == "" {
		return "", false
	}
	ai, err := os.Stat(auto)
	if err != nil {
		return "", false
	}
	if showPath != "" {
		if si, err := os.Stat(showPath); err == nil && !ai.ModTime().After(si.ModTime()) {
			return "", false // stale: the show was saved afterwards
		}
	}
	return auto, true
}

func removeAutosave(path string) {
	if path == "" {
		return
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		slog.Warn("salvataggio di recupero", "file", path, "err", err)
	}
}

// Autosave writes the recovery save if there are new changes.
func (c *Core) Autosave() error {
	c.mu.Lock()
	path := c.autosavePathFor(c.path)
	if !c.dirty || path == "" || c.version == c.autosaved {
		c.mu.Unlock()
		return nil
	}
	snap, version, showPath := c.show.Clone(), c.version, c.path
	c.mu.Unlock()

	if err := show.Save(snap, path); err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.dirty || c.path != showPath {
		removeAutosave(path) // show saved or changed in the meantime
		return nil
	}
	c.autosaved = version
	return nil
}

func (c *Core) autosaveLoop(every time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			if err := c.Autosave(); err != nil {
				slog.Warn("salvataggio di recupero", "err", err)
			}
		}
	}
}
