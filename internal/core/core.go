// Package core è il nucleo a comandi (vedi specs/01-architettura.md#nucleo-a-comandi):
// possiede lo show e lo stato di riproduzione, esegue i comandi in ordine e
// pubblica eventi. L'interfaccia non tocca mai direttamente modello e motore.
package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/azzlabs/cue-blaster/internal/decode"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// EventKind è il tipo di un evento del nucleo.
type EventKind int

// Eventi.
const (
	EvShowLoaded  EventKind = iota // nuovo show (nuovo, aperto): azzerare selezioni
	EvShowChanged                  // dati dello show modificati
	EvCueStatus                    // stato di preparazione di una o più cue
	EvPlayback                     // cue avviate o finite
	EvSaved                        // show salvato
	EvAudio                        // dispositivo, buffer, tono
	EvWarning                      // messaggio da mostrare (Message)
)

// Event è un evento del nucleo.
type Event struct {
	Kind    EventKind
	Message string
}

// Errori.
var (
	ErrNoPath       = errors.New("lo show non è ancora stato salvato")
	ErrNotFound     = errors.New("elemento non trovato")
	ErrMissingFile  = errors.New("file non trovato")
	ErrNoAudio      = errors.New("uscita audio non disponibile")
	ErrNoCollection = errors.New("nessuna collezione")
)

// Core è il nucleo dell'applicazione.
type Core struct {
	mu      sync.Mutex
	audio   Audio // nil nei test
	show    *show.Show
	path    string
	dirty   bool
	version uint64

	play *player
	hist history

	subsMu sync.Mutex
	subs   []chan Event
}

// New crea il nucleo con uno show vuoto. audio può essere nil (test); in
// quel caso il mixer si imposta con SetMixer.
func New(audio Audio, showName, firstCollection string) *Core {
	c := &Core{audio: audio, show: show.New(showName, firstCollection)}
	c.play = newPlayer(c)
	if audio != nil {
		audio.SetMixerListener(c.SetMixer)
		if m := audio.Mixer(); m != nil {
			c.SetMixer(m)
		}
	}
	return c
}

// Close ferma le goroutine del nucleo.
func (c *Core) Close() { c.play.close() }

// Subscribe restituisce un canale di eventi. Gli eventi che non trovano posto
// vengono scartati: chi ascolta deve leggere con continuità.
func (c *Core) Subscribe() <-chan Event {
	ch := make(chan Event, 256)
	c.subsMu.Lock()
	c.subs = append(c.subs, ch)
	c.subsMu.Unlock()
	return ch
}

func (c *Core) emit(ev Event) {
	c.subsMu.Lock()
	defer c.subsMu.Unlock()
	for _, ch := range c.subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

// Snapshot è una vista in sola lettura dello stato del nucleo.
type Snapshot struct {
	Show    *show.Show
	Path    string
	Dirty   bool
	Version uint64
	Status  map[string]CueStatus // per cue
	Active  map[string]bool      // cue con una voce attiva
	CanUndo bool
	CanRedo bool
}

// Snapshot restituisce una copia dello stato.
func (c *Core) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Snapshot{
		Show:    c.show.Clone(),
		Path:    c.path,
		Dirty:   c.dirty,
		Version: c.version,
		Status:  c.play.statusCopy(),
		Active:  c.play.activeCopy(),
		CanUndo: len(c.hist.undo) > 0,
		CanRedo: len(c.hist.redo) > 0,
	}
}

// Live restituisce lo stato delle cue in riproduzione (per la UI, ~30 Hz).
func (c *Core) Live() []ActiveCue {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.play.live()
}

// Execute esegue un comando.
func (c *Core) Execute(cmd Command) error {
	switch x := cmd.(type) {
	// Audio: senza il lock del nucleo (il cambio di dispositivo può
	// sostituire il mixer, che richiama SetMixer).
	case SetOutputDevice:
		return c.setOutputDevice(x.ID)
	case SetBufferFrames:
		if c.audio == nil {
			return ErrNoAudio
		}
		err := c.audio.SetBufferFrames(x.Frames)
		c.emit(Event{Kind: EvAudio})
		return err
	case SetTestTone:
		if c.audio == nil {
			return ErrNoAudio
		}
		c.audio.SetTestTone(x.On)
		c.emit(Event{Kind: EvAudio})
		return nil
	case OpenShow:
		return c.openShow(x.Path)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	switch x := cmd.(type) {
	case NewShow:
		c.play.stopAllLocked(true)
		c.show = show.New(x.Name, x.FirstCollection)
		c.path, c.dirty = "", false
		c.version++
		c.play.resetLocked()
		c.hist.clear()
		c.applyMasterLocked()
		c.emit(Event{Kind: EvShowLoaded})
		return nil
	case SaveShow:
		return c.saveLocked(x.Path)
	case AddCollection:
		col := &show.Collection{ID: show.NewID(), Name: strings.TrimSpace(x.Name), Cues: []*show.Cue{}}
		return c.doLocked(opInsertCollection{index: len(c.show.Collections), col: col}, "")
	case RenameCollection:
		return c.doLocked(opRenameCollection{id: x.ID, name: x.Name}, "rename:"+x.ID)
	case RemoveCollection:
		return c.doLocked(opDeleteCollection{id: x.ID}, "")
	case MoveCollection:
		_, i := c.show.Collection(x.ID)
		if i < 0 {
			return ErrNotFound
		}
		if j := min(max(i+x.Delta, 0), len(c.show.Collections)-1); j != i {
			return c.doLocked(opMoveCollection{id: x.ID, index: j}, "")
		}
		return nil
	case AddFiles:
		return c.addFilesLocked(x)
	case RemoveCues:
		return c.doLocked(opDeleteCues{ids: x.IDs}, "")
	case MoveCue:
		return c.moveCuesLocked([]string{x.ID}, x.Delta)
	case MoveCues:
		return c.moveCuesLocked(x.IDs, x.Delta)
	case UpdateCues:
		return c.updateCuesLocked(x)
	case PasteCues:
		return c.pasteCuesLocked(x)
	case SetCuePointHere:
		return c.setPointHereLocked(x.ID, x.End)
	case AuditionCue:
		return c.play.auditionLocked(x.ID, x.End)
	case Undo:
		return c.undoLocked(false)
	case Redo:
		return c.undoLocked(true)
	case PauseCue:
		return c.play.pauseCueLocked(x.ID)
	case PauseAll:
		c.play.pauseAllLocked()
		return nil
	case ToggleCue:
		return c.play.toggleLocked(x.ID)
	case StopCue:
		c.play.stopCueLocked(x.ID)
		return nil
	case CutCue:
		c.play.cutCueLocked(x.ID)
		return nil
	case StopAll:
		c.play.stopAllLocked(false)
		return nil
	case CutAll:
		c.play.stopAllLocked(true)
		return nil
	case SetMasterVolume:
		c.show.Settings.Outputs.Main.VolumeDB = x.DB
		c.dirty = true
		c.version++
		c.applyMasterLocked()
		return nil
	}
	return fmt.Errorf("comando non gestito: %T", cmd)
}

func (c *Core) changedLocked() {
	c.dirty = true
	c.version++
	c.emit(Event{Kind: EvShowChanged})
}

func (c *Core) applyMasterLocked() {
	if c.audio != nil {
		c.audio.SetMasterDB(c.show.Settings.Outputs.Main.VolumeDB)
	}
}

func moveItem[T any](s []T, i, delta int) {
	j := min(max(i+delta, 0), len(s)-1)
	for i < j {
		s[i], s[i+1] = s[i+1], s[i]
		i++
	}
	for i > j {
		s[i], s[i-1] = s[i-1], s[i]
		i--
	}
}

// ---------------------------------------------------------------- show

func (c *Core) openShow(path string) error {
	s, err := show.Load(path)
	if err != nil {
		return err
	}
	s.MakeAbsolute(filepath.Dir(path))

	c.mu.Lock()
	c.play.stopAllLocked(true)
	c.show, c.path, c.dirty = s, path, false
	c.version++
	c.play.resetLocked()
	c.hist.clear()
	c.applyMasterLocked()
	device := s.Settings.Outputs.Main.Device
	c.mu.Unlock()

	if c.audio != nil && device != c.audio.DeviceID() {
		if err := c.audio.SelectDevice(device); err != nil {
			c.emit(Event{Kind: EvWarning, Message: fmt.Sprintf("dispositivo dello show non disponibile (%v): uso quello attuale", err)})
			_ = c.audio.SelectDevice("")
		}
		c.emit(Event{Kind: EvAudio})
	}
	c.emit(Event{Kind: EvShowLoaded})
	return nil
}

func (c *Core) saveLocked(path string) error {
	if path == "" {
		path = c.path
	}
	if path == "" {
		return ErrNoPath
	}
	if !strings.EqualFold(filepath.Ext(path), show.Extension) {
		path += show.Extension
	}
	if err := show.Save(c.show, path); err != nil {
		return err
	}
	c.path, c.dirty = path, false
	c.emit(Event{Kind: EvSaved})
	return nil
}

func (c *Core) setOutputDevice(id string) error {
	if c.audio == nil {
		return ErrNoAudio
	}
	if err := c.audio.SelectDevice(id); err != nil {
		return err
	}
	c.mu.Lock()
	c.show.Settings.Outputs.Main.Device = id
	c.dirty = true
	c.version++
	c.mu.Unlock()
	c.emit(Event{Kind: EvAudio})
	return nil
}

// ---------------------------------------------------------------- file

// IgnoredFilesError elenca i file non aggiunti perché non supportati.
type IgnoredFilesError struct{ Files []string }

func (e *IgnoredFilesError) Error() string {
	return fmt.Sprintf("%d file ignorati (formato non supportato): %s", len(e.Files), strings.Join(e.Files, ", "))
}

func (c *Core) addFilesLocked(x AddFiles) error {
	col, _ := c.show.Collection(x.CollectionID)
	if col == nil {
		if len(c.show.Collections) == 0 {
			return ErrNoCollection
		}
		col = c.show.Collections[0]
	}
	files, ignored := expandPaths(x.Paths)

	at := len(col.Cues)
	if x.AfterCueID != "" {
		if i := col.IndexOf(x.AfterCueID); i >= 0 {
			at = i + 1
		}
	}
	probe := &show.Collection{Cues: slices.Clone(col.Cues)}
	added := make([]*show.Cue, 0, len(files))
	for _, f := range files {
		q := c.show.NewAudioCue(probe.NextNumber(), show.NameFromPath(f), f)
		probe.Cues = append(probe.Cues, q)
		added = append(added, q)
	}
	if len(added) > 0 {
		if err := c.doLocked(opInsertCues{colID: col.ID, index: at, cues: added}, ""); err != nil {
			return err
		}
	}
	if len(ignored) > 0 {
		return &IgnoredFilesError{Files: ignored}
	}
	return nil
}

// expandPaths espande le cartelle (un livello, in ordine alfabetico) e separa
// i file supportati da quelli ignorati.
func expandPaths(paths []string) (files, ignored []string) {
	for _, p := range paths {
		info, err := os.Stat(p)
		if err == nil && info.IsDir() {
			entries, err := os.ReadDir(p)
			if err != nil {
				ignored = append(ignored, filepath.Base(p))
				continue
			}
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
					names = append(names, e.Name())
				}
			}
			sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
			for _, n := range names {
				full := filepath.Join(p, n)
				if _, ok := decode.FormatFromPath(full); ok {
					files = append(files, full)
				}
			}
			continue
		}
		if _, ok := decode.FormatFromPath(p); ok {
			files = append(files, p)
		} else {
			ignored = append(ignored, filepath.Base(p))
		}
	}
	return files, ignored
}

// fileStamp restituisce dimensione e data di modifica di un file.
func fileStamp(path string) (int64, string, bool) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return 0, "", false
	}
	return info.Size(), info.ModTime().UTC().Format(time.RFC3339), true
}
