package core

import (
	"log/slog"
	"os"
	"time"

	"github.com/azzlabs/cue-blaster/internal/show"
)

// Salvataggio di recupero (vedi specs/01-architecture.md#non-functional-requirements):
// ogni AutosaveInterval, se ci sono modifiche non salvate, lo show viene
// scritto accanto al suo file come <nome>.cueshow.autosave (per uno show senza
// titolo, nel file indicato con SetUntitledAutosave). Il file si cancella
// salvando, scartando le modifiche o chiudendo normalmente: se c'è ancora alla
// riapertura, l'app si era chiusa male.

// AutosaveInterval è l'intervallo del salvataggio di recupero.
const AutosaveInterval = 60 * time.Second

// AutosaveSuffix è l'estensione del file di recupero.
const AutosaveSuffix = ".autosave"

// SetUntitledAutosave sceglie dove salvare il recupero dello show senza
// titolo (di solito nella cartella di configurazione dell'utente). Vuoto =
// nessun recupero per gli show senza titolo.
func (c *Core) SetUntitledAutosave(path string) {
	c.mu.Lock()
	c.untitledAutosave = path
	c.mu.Unlock()
}

// autosavePathFor restituisce il file di recupero di uno show ("" = senza titolo).
func (c *Core) autosavePathFor(showPath string) string {
	if showPath == "" {
		return c.untitledAutosave
	}
	return showPath + AutosaveSuffix
}

// RecoveryFile dice se esiste un salvataggio di recupero per lo show
// showPath ("" = senza titolo) più recente dello show stesso.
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
			return "", false // vecchio: lo show è stato salvato dopo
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

// Autosave scrive il salvataggio di recupero se ci sono modifiche nuove.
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
		removeAutosave(path) // salvato o cambiato show nel frattempo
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
