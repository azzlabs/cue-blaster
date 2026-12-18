package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/azzlabs/cue-blaster/internal/show"
)

// Ricollegamento dei file mancanti (vedi specs/02-modello-dati.md#regole).

// relinkMaxEntries limita la scansione di cartelle molto grandi (es. il disco
// intero scelto per sbaglio).
const relinkMaxEntries = 200_000

// MissingFiles restituisce le cue (ID) il cui file non si trova.
func (c *Core) MissingFiles() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	ids := map[string]bool{}
	for ref := range c.missingLocked() {
		ids[ref.id] = true
	}
	return slices.Sorted(func(yield func(string) bool) {
		for id := range ids {
			if !yield(id) {
				return
			}
		}
	})
}

// mediaRef è un media di una cue: il file audio o il visivo.
type mediaRef struct {
	id     string
	visual bool
}

// missingLocked restituisce i media che non si trovano, con il percorso
// salvato.
func (c *Core) missingLocked() map[mediaRef]string {
	out := map[mediaRef]string{}
	for _, col := range c.show.Collections {
		for _, q := range col.Cues {
			if q.HasAudioFile() {
				if _, _, ok := fileStamp(*q.AudioFile); !ok {
					out[mediaRef{id: q.ID}] = *q.AudioFile
				}
			}
			if q.Visual != nil && q.Visual.File != "" {
				if !visualExists(q.Visual) {
					out[mediaRef{id: q.ID, visual: true}] = q.Visual.File
				}
			}
		}
	}
	return out
}

func mediaPath(q *show.Cue, visual bool) string {
	switch {
	case visual && q.Visual != nil:
		return q.Visual.File
	case !visual && q.AudioFile != nil:
		return *q.AudioFile
	}
	return ""
}

func (c *Core) relinkMissing(folder string) error {
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return fmt.Errorf("%w: %s non è una cartella", ErrInvalid, folder)
	}
	c.mu.Lock()
	missing := c.missingLocked()
	if len(missing) == 0 {
		c.mu.Unlock()
		c.emit(Event{Kind: EvInfo, Message: "nessun file mancante"})
		return nil
	}

	// La scansione del disco avviene senza il lock del nucleo. Le cartelle
	// degli slideshow si cercano tra le cartelle, gli altri tra i file.
	wanted, wantedDirs := map[string]bool{}, map[string]bool{}
	dirRef := map[mediaRef]bool{}
	for ref, p := range missing {
		if q, _, _ := c.show.FindCue(ref.id); ref.visual && q != nil && q.IsSlideshow() {
			dirRef[ref] = true
			wantedDirs[strings.ToLower(baseName(p))] = true
		} else {
			wanted[strings.ToLower(baseName(p))] = true
		}
	}
	c.mu.Unlock()
	found, foundDirs, truncated := scanFolder(folder, wanted, wantedDirs)

	c.mu.Lock()
	defer c.mu.Unlock()
	var g opGroup
	for ref, old := range missing {
		q, _, _ := c.show.FindCue(ref.id)
		if q == nil || mediaPath(q, ref.visual) != old {
			continue // cambiata nel frattempo
		}
		cands := found[strings.ToLower(baseName(old))]
		if dirRef[ref] {
			cands = foundDirs[strings.ToLower(baseName(old))]
		}
		path := bestMatch(old, cands)
		if path == "" {
			continue
		}
		o := opRelink{id: ref.id, visual: ref.visual, path: path}
		if !ref.visual {
			o.analysis = keptAnalysis(q.Analysis, path)
		}
		g = append(g, o)
	}
	slices.SortFunc(g, func(a, b op) int {
		x, y := a.(opRelink), b.(opRelink)
		if x.id != y.id {
			return strings.Compare(x.id, y.id)
		}
		return strings.Compare(fmt.Sprint(x.visual), fmt.Sprint(y.visual))
	})
	left := len(missing) - len(g)
	if len(g) > 0 {
		if err := c.doLocked(g, ""); err != nil {
			return err
		}
	}
	msg := fmt.Sprintf("ricollegati %d file", len(g))
	switch {
	case len(g) == 0:
		msg = fmt.Sprintf("nessuno dei %d file mancanti trovato in %s", len(missing), filepath.Base(folder))
	case left > 0:
		msg += fmt.Sprintf(", %d ancora mancanti", left)
	}
	if truncated {
		msg += " (cartella troppo grande: ricerca interrotta)"
	}
	kind := EvInfo
	if left > 0 {
		kind = EvWarning
	}
	c.emit(Event{Kind: kind, Message: msg})
	return nil
}

// baseName è il nome del file anche per percorsi salvati su un altro sistema
// (separatori / e \).
func baseName(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}
	return p
}

// scanFolder cerca nella cartella (ricorsivamente, saltando quelle nascoste)
// i file e le cartelle con i nomi indicati (in minuscolo).
func scanFolder(root string, wanted, wantedDirs map[string]bool) (found, foundDirs map[string][]string, truncated bool) {
	found, foundDirs = map[string][]string{}, map[string][]string{}
	n := 0
	errStop := errors.New("stop")
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // cartella illeggibile: si va avanti
		}
		if n++; n > relinkMaxEntries {
			truncated = true
			return errStop
		}
		if d.IsDir() {
			if path != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			if k := strings.ToLower(d.Name()); path != root && wantedDirs[k] {
				foundDirs[k] = append(foundDirs[k], path)
			}
			return nil
		}
		if k := strings.ToLower(d.Name()); wanted[k] {
			found[k] = append(found[k], path)
		}
		return nil
	})
	return found, foundDirs, truncated
}

// bestMatch sceglie tra i candidati quello che condivide con il vecchio
// percorso più cartelle finali (es. "musica/atto1/x.wav" preferisce
// ".../atto1/x.wav" a ".../atto2/x.wav"); a parità, il primo in ordine
// alfabetico.
func bestMatch(old string, candidates []string) string {
	split := func(p string) []string {
		return strings.FieldsFunc(strings.ToLower(p), func(r rune) bool { return r == '/' || r == '\\' })
	}
	oldParts := split(old)
	best, bestScore := "", -1
	for _, cand := range slices.Sorted(slices.Values(candidates)) {
		parts := split(cand)
		score := 0
		for score < len(parts) && score < len(oldParts) &&
			parts[len(parts)-1-score] == oldParts[len(oldParts)-1-score] {
			score++
		}
		if score > bestScore {
			best, bestScore = cand, score
		}
	}
	return best
}

// keptAnalysis conserva l'analisi della cue se il file trovato ha la stessa
// dimensione (è lo stesso file spostato o copiato): niente nuova analisi.
func keptAnalysis(a *show.Analysis, path string) *show.Analysis {
	size, mtime, ok := fileStamp(path)
	if a == nil || !ok || a.FileSize != size {
		return nil
	}
	b := *a
	b.FileMtime = mtime
	return &b
}

// opRelink cambia il file di una cue (audio, sostituendone anche l'analisi,
// o visivo).
type opRelink struct {
	id       string
	visual   bool
	path     string
	analysis *show.Analysis
}

func (o opRelink) apply(c *Core) (op, error) {
	q, _, _ := c.show.FindCue(o.id)
	if q == nil || (o.visual && q.Visual == nil) {
		return nil, ErrNotFound
	}
	inv := opRelink{id: o.id, visual: o.visual, path: mediaPath(q, o.visual)}
	path := o.path
	if o.visual {
		q.Visual.File = path
		c.play.prepareLocked(q)
		return inv, nil
	}
	inv.analysis = q.Analysis
	q.AudioFile, q.Analysis = &path, o.analysis
	c.play.cueEditedLocked(q, CueFields{AudioFile: &path})
	c.play.loud.autoLocked(q)
	return inv, nil
}
