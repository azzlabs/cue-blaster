// Package core è il nucleo a comandi (vedi specs/01-architettura.md#nucleo-a-comandi):
// possiede lo show e lo stato di riproduzione, esegue i comandi in ordine e
// pubblica eventi. L'interfaccia non tocca mai direttamente modello e motore.
package core

import (
	"errors"
	"fmt"
	"maps"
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
	EvPlayhead                     // playhead spostato
	EvSceneMode                    // modalità scena attivata o disattivata
	EvAnalysis                     // avanzamento o risultati dell'analisi loudness
	EvInfo                         // messaggio informativo (Message)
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
	ErrNoImages     = errors.New("nessuna immagine nella cartella")
	ErrNoAudio      = errors.New("uscita audio non disponibile")
	ErrNoCollection = errors.New("nessuna collezione")
	ErrLocked       = errors.New("modalità scena: modifiche bloccate")
)

// Core è il nucleo dell'applicazione.
type Core struct {
	mu      sync.Mutex
	audio   Audio // nil nei test
	show    *show.Show
	path    string
	dirty   bool
	version uint64

	play      *player
	prev      *previewPlayer // voci in cuffia
	prevAudio PreviewAudio   // nil senza preascolto (test)
	midi      MIDIOut        // uscita delle cue MIDI (nil = nessuna)
	hist      history
	playheads map[string]playhead // per collezione (non salvati nel file)
	locked    bool                // modalità scena
	defaults  Defaults

	untitledAutosave string
	autosaved        uint64 // versione dell'ultimo salvataggio di recupero
	stopAutosave     chan struct{}

	subsMu sync.Mutex
	subs   []chan Event
}

// New crea il nucleo con uno show vuoto. audio può essere nil (test); in
// quel caso il mixer si imposta con SetMixer.
func New(audio Audio, showName, firstCollection string) *Core {
	c := &Core{
		audio:        audio,
		show:         show.New(showName, firstCollection),
		defaults:     FactoryDefaults(),
		playheads:    map[string]playhead{},
		stopAutosave: make(chan struct{}),
	}
	c.fixPlayheadsLocked()
	c.play = newPlayer(c)
	c.prev = newPreviewPlayer(c)
	go c.autosaveLoop(AutosaveInterval, c.stopAutosave)
	if audio != nil {
		audio.SetMixerListener(c.SetMixer)
		if m := audio.Mixer(); m != nil {
			c.SetMixer(m)
		}
	}
	return c
}

// Close ferma le goroutine del nucleo. È la chiusura normale: il salvataggio
// di recupero non serve più (le modifiche sono state salvate o scartate).
func (c *Core) Close() {
	c.mu.Lock()
	select {
	case <-c.stopAutosave:
	default:
		close(c.stopAutosave)
		removeAutosave(c.autosavePathFor(c.path))
	}
	c.mu.Unlock()
	c.play.close()
}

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
	// Playheads: cue sotto il playhead per collezione ("" = dopo l'ultima).
	Playheads map[string]string
	SceneMode bool
	// Analyzing: cue con la misura del loudness in coda o in corso.
	Analyzing map[string]bool
	Analysis  AnalysisProgress
	// Extracting: cue video con l'audio in estrazione → avanzamento (0…1).
	Extracting map[string]float64
	// PreviewOn: preascolto acceso; PreviewActive: cue che suonano in cuffia.
	PreviewOn     bool
	PreviewActive map[string]bool
	// Slides: cue slideshow → numero di immagini nella cartella (all'ultima
	// lettura).
	Slides map[string]int
}

// Snapshot restituisce una copia dello stato.
func (c *Core) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Snapshot{
		Show:      c.show.Clone(),
		Path:      c.path,
		Dirty:     c.dirty,
		Version:   c.version,
		Status:    c.play.statusCopy(),
		Active:    c.play.activeCopy(),
		CanUndo:   len(c.hist.undo) > 0,
		CanRedo:   len(c.hist.redo) > 0,
		Playheads: c.playheadsCopy(),
		SceneMode: c.locked,
		Analyzing: c.play.loud.analyzingCopy(),
		Analysis:  c.play.loud.progressLocked(),

		Extracting: c.play.extractProgressLocked(),
		Slides:     maps.Clone(c.play.slideCount),

		PreviewOn:     c.prev.mixer != nil,
		PreviewActive: c.prev.activeCopy(),
	}
}

// Live restituisce lo stato delle cue in riproduzione (per la UI, ~30 Hz).
func (c *Core) Live() []ActiveCue {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append(c.play.live(), c.prev.live()...)
}

// Room restituisce il volume master della sala e la modalità scena, senza
// copiare lo show (per lo stato live dell'interfaccia web).
func (c *Core) Room() (masterDB float64, scene bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.show.Settings.Outputs.Main.VolumeDB, c.locked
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
		if c.isLocked() {
			return ErrLocked
		}
		return c.openShow(x.Path, x.Recover)
	case StepSlideshow:
		return c.stepSlideshow(x)
	case SeekCue:
		if x.Preview {
			return c.prev.seek(x.ID, x.Position)
		}
		return c.play.seek(x.ID, x.Position)
	case SetPreview:
		if c.prevAudio == nil {
			return ErrNoAudio
		}
		err := c.prevAudio.Configure(x.Enabled, x.Device)
		c.emit(Event{Kind: EvAudio})
		return err
	case SetPreviewRoom:
		if c.prevAudio == nil {
			return ErrNoAudio
		}
		c.prevAudio.SetRoom(x.On)
		c.emit(Event{Kind: EvAudio})
		return nil
	case RelinkMissing:
		if c.isLocked() {
			return ErrLocked
		}
		return c.relinkMissing(x.Folder)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.locked && isEdit(cmd) {
		return ErrLocked
	}
	switch x := cmd.(type) {
	case NewShow:
		c.play.stopAllLocked(true)
		removeAutosave(c.autosavePathFor(c.path)) // modifiche scartate
		c.show = show.New(x.Name, x.FirstCollection)
		applyShowDefaults(c.show, c.defaults.Show)
		if x.LoudnessTargetLUFS != 0 {
			c.show.Settings.LoudnessTargetLUFS = min(max(x.LoudnessTargetLUFS, MinTargetLUFS), MaxTargetLUFS)
		}
		c.path, c.dirty = "", false
		c.version++
		c.resetPlayheadsLocked()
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
	case SetCollectionBackground:
		return c.setCollectionBackgroundLocked(x)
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
	case AddSlideshow:
		return c.addSlideshowLocked(x)
	case AddMIDICue:
		return c.addMIDICueLocked(x)
	case TestMIDICue:
		return c.testMIDILocked(x.ID)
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
	case AnalyzeLoudness:
		return c.analyzeLocked(x.IDs, x.Force)
	case LevelCues:
		return c.levelLocked(x.IDs)
	case UpdateShowSettings:
		return c.doLocked(opSetSettings{f: x.Fields}, "settings")
	case AddVideoOutput:
		o := show.NewVideoOutput(strings.TrimSpace(x.Name), c.defaults.OutputFit)
		return c.doLocked(opInsertOutput{index: len(c.show.Settings.VideoOutputs), out: o}, "")
	case UpdateVideoOutput:
		return c.updateOutputLocked(x)
	case RemoveVideoOutput:
		return c.removeOutputLocked(x.ID)
	case DuplicateVideoOutput:
		return c.duplicateOutputLocked(x.ID)
	case SetVideoOutputWindow:
		return c.setOutputWindowLocked(x)
	case Undo:
		return c.undoLocked(false)
	case Redo:
		return c.undoLocked(true)
	case PauseCue:
		if x.Preview {
			return c.prev.pauseLocked(x.ID)
		}
		return c.play.pauseCueLocked(x.ID)
	case SaveCompressorPreset:
		return c.saveCompPresetLocked(x)
	case SaveEQPreset:
		return c.saveEQPresetLocked(x)
	case RemovePreset:
		return c.removePresetLocked(x)
	case StartCue:
		return c.play.restartLocked(x.ID)
	case TriggerCues:
		return c.play.triggerLocked(x.IDs, x.Release)
	case TogglePreviewCue:
		return c.prev.toggleLocked(x.ID)
	case PauseAll:
		c.play.pauseAllLocked()
		return nil
	case Go:
		return c.goLocked(x.CollectionID)
	case SetPlayhead:
		return c.setPlayheadLocked(x.CollectionID, x.CueID)
	case MovePlayhead:
		return c.movePlayheadLocked(x.CollectionID, x.Delta)
	case SetSceneMode:
		c.locked = x.On
		c.emit(Event{Kind: EvSceneMode})
		return nil
	case ToggleCue:
		return c.play.toggleLocked(x.ID)
	case StopCue:
		if x.Preview {
			c.prev.stopLocked(x.ID)
		} else {
			c.play.stopCueLocked(x.ID)
		}
		return nil
	case CutCue:
		if x.Preview {
			c.prev.cutLocked(x.ID)
		} else {
			c.play.cutCueLocked(x.ID)
		}
		return nil
	case StopAll:
		c.play.stopAllLocked(false)
		return nil
	case CutAll:
		c.play.stopAllLocked(true)
		return nil
	case StopAudio:
		c.play.stopKindLocked(false)
		return nil
	case StopVisual:
		c.play.stopKindLocked(true)
		return nil
	case SetMasterVolume:
		c.show.Settings.Outputs.Main.VolumeDB = x.DB
		c.dirty = true
		c.version++
		c.applyMasterLocked()
		return nil
	case SetPreviewVolume:
		c.show.Settings.Outputs.Preview.VolumeDB = x.DB
		c.dirty = true
		c.version++
		c.applyMasterLocked()
		return nil
	}
	return fmt.Errorf("comando non gestito: %T", cmd)
}

// isEdit dice se un comando modifica lo show (bloccato in modalità scena).
func isEdit(cmd Command) bool {
	switch cmd.(type) {
	case NewShow, OpenShow, AddCollection, RenameCollection, RemoveCollection, MoveCollection, SetCollectionBackground,
		AddFiles, RemoveCues, MoveCue, MoveCues, UpdateCues, PasteCues, SetCuePointHere, Undo, Redo,
		LevelCues, UpdateShowSettings, RelinkMissing, SaveCompressorPreset, SaveEQPreset, RemovePreset, AddVideoOutput, UpdateVideoOutput, RemoveVideoOutput,
		DuplicateVideoOutput, AddSlideshow, AddMIDICue:
		return true
	}
	return false
}

func (c *Core) isLocked() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.locked
}

func (c *Core) resetPlayheadsLocked() {
	clear(c.playheads)
	c.fixPlayheadsLocked()
	c.emit(Event{Kind: EvPlayhead})
}

func (c *Core) playheadsCopy() map[string]string {
	out := make(map[string]string, len(c.playheads))
	for id, ph := range c.playheads {
		out[id] = ph.cueID
	}
	return out
}

func (c *Core) changedLocked() {
	c.fixPlayheadsLocked()
	c.dirty = true
	c.version++
	c.emit(Event{Kind: EvShowChanged})
}

func (c *Core) applyMasterLocked() {
	if c.audio != nil {
		c.audio.SetMasterDB(c.show.Settings.Outputs.Main.VolumeDB)
		c.audio.SetLimiter(c.show.Settings.Outputs.Main.Limiter)
	}
	if c.prevAudio != nil {
		c.prevAudio.SetMasterDB(c.show.Settings.Outputs.Preview.VolumeDB)
		c.prevAudio.SetLimiter(c.show.Settings.Outputs.Preview.Limiter)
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

func (c *Core) openShow(path string, recover bool) error {
	c.mu.Lock()
	from := path
	if recover {
		from = c.autosavePathFor(path)
	}
	c.mu.Unlock()
	if from == "" {
		return ErrNoPath
	}
	s, err := show.Load(from)
	if err != nil {
		return err
	}
	s.MakeAbsolute(filepath.Dir(from))

	c.mu.Lock()
	c.play.stopAllLocked(true)
	if old := c.autosavePathFor(c.path); old != from {
		removeAutosave(old) // modifiche allo show precedente scartate
	}
	if !recover {
		removeAutosave(c.autosavePathFor(path)) // recupero rifiutato (o vecchio)
	}
	c.show, c.path, c.dirty = s, path, recover
	c.version++
	c.autosaved = 0
	c.resetPlayheadsLocked()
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
	removeAutosave(c.autosavePathFor(c.path))
	removeAutosave(c.autosavePathFor(path))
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
	visual := false
	for _, f := range files {
		var q *show.Cue
		if kind := show.VisualKindOf(f); kind != "" {
			q = c.show.NewVisualCue(probe.NextNumber(), show.NameFromPath(f), f, kind, c.defaults.Cue)
			visual = true
		} else {
			q = c.show.NewAudioCue(probe.NextNumber(), show.NameFromPath(f), f, c.defaults.Cue)
		}
		probe.Cues = append(probe.Cues, q)
		added = append(added, q)
	}
	if len(added) > 0 {
		g := opGroup{}
		if o := c.ensureOutputOp(); o != nil && visual {
			g = append(g, o) // la prima cue visiva crea "Uscita 1"
		}
		g = append(g, opInsertCues{colID: col.ID, index: at, cues: added})
		if err := c.doLocked(g, ""); err != nil {
			return err
		}
	}
	if len(ignored) > 0 {
		return &IgnoredFilesError{Files: ignored}
	}
	return nil
}

func (c *Core) addSlideshowLocked(x AddSlideshow) error {
	col, _ := c.show.Collection(x.CollectionID)
	if col == nil {
		if len(c.show.Collections) == 0 {
			return ErrNoCollection
		}
		col = c.show.Collections[0]
	}
	if info, err := os.Stat(x.Folder); err != nil || !info.IsDir() {
		return fmt.Errorf("%w: %s non è una cartella", ErrInvalid, x.Folder)
	}
	at := len(col.Cues)
	if x.AfterCueID != "" {
		if i := col.IndexOf(x.AfterCueID); i >= 0 {
			at = i + 1
		}
	}
	q := c.show.NewSlideshowCue(col.NextNumber(), filepath.Base(x.Folder), x.Folder, c.defaults.Cue)
	g := opGroup{}
	if o := c.ensureOutputOp(); o != nil {
		g = append(g, o) // la prima cue visiva crea "Uscita 1"
	}
	g = append(g, opInsertCues{colID: col.ID, index: at, cues: []*show.Cue{q}})
	return c.doLocked(g, "")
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
				if supported(full) {
					files = append(files, full)
				}
			}
			continue
		}
		if supported(p) {
			files = append(files, p)
		} else {
			ignored = append(ignored, filepath.Base(p))
		}
	}
	return files, ignored
}

// supported dice se un file si può aggiungere come cue: audio, immagine o
// video.
func supported(path string) bool {
	if _, ok := decode.FormatFromPath(path); ok {
		return true
	}
	return show.VisualKindOf(path) != ""
}

// fileStamp restituisce dimensione e data di modifica di un file.
func fileStamp(path string) (int64, string, bool) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return 0, "", false
	}
	return info.Size(), info.ModTime().UTC().Format(time.RFC3339), true
}
