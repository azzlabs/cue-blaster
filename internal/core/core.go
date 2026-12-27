// Package core is the command core (see specs/01-architecture.md#command-core):
// it owns the show and the playback state, executes commands in order and
// publishes events. The interface never touches the model and the engine directly.
package core

import (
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

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// EventKind is the type of a core event.
type EventKind int

// Events.
const (
	EvShowLoaded  EventKind = iota // new show (new, opened): reset selections
	EvShowChanged                  // show data changed
	EvCueStatus                    // preparation state of one or more cues
	EvPlayback                     // cues started or ended
	EvSaved                        // show saved
	EvAudio                        // device, buffer, tone
	EvWarning                      // message to show (Message)
	EvPlayhead                     // playhead moved
	EvSceneMode                    // show mode turned on or off
	EvAnalysis                     // progress or results of the loudness analysis
	EvInfo                         // informational message (Message)
)

// Event is a core event.
type Event struct {
	Kind    EventKind
	Message string
}

// Errors.
var (
	ErrNoPath       = i18n.NewError("err.no_path")
	ErrNotFound     = i18n.NewError("err.not_found")
	ErrMissingFile  = i18n.NewError("err.missing_file")
	ErrNoImages     = i18n.NewError("err.no_images")
	ErrNoAudio      = i18n.NewError("err.no_audio")
	ErrNoCollection = i18n.NewError("err.no_collection")
	ErrLocked       = i18n.NewError("err.locked")
)

// Core is the application core.
type Core struct {
	mu      sync.Mutex
	audio   Audio // nil in tests
	show    *show.Show
	path    string
	dirty   bool
	version uint64

	play      *player
	prev      *previewPlayer // phones voices
	prevAudio PreviewAudio   // nil without preview (tests)
	midi      MIDIOut        // output for MIDI cues (nil = none)
	hist      history
	playheads map[string]playhead // per collection (not saved in the file)
	locked    bool                // show mode
	defaults  Defaults

	untitledAutosave string
	autosaved        uint64 // version of the last recovery save
	stopAutosave     chan struct{}

	subsMu sync.Mutex
	subs   []chan Event
}

// New creates the core with an empty show. audio can be nil (tests); in
// that case the mixer is set with SetMixer.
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

// Close stops the core goroutines. It is the normal shutdown: the recovery
// save is no longer needed (the changes were saved or discarded).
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

// Subscribe returns an event channel. Events that find no room
// are discarded: listeners must read continuously.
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

// Snapshot is a read-only view of the core state.
type Snapshot struct {
	Show    *show.Show
	Path    string
	Dirty   bool
	Version uint64
	Status  map[string]CueStatus // per cue
	Active  map[string]bool      // cues with an active voice
	CanUndo bool
	CanRedo bool
	// Playheads: cue under the playhead per collection ("" = after the last).
	Playheads map[string]string
	SceneMode bool
	// Analyzing: cues with the loudness measurement queued or in progress.
	Analyzing map[string]bool
	Analysis  AnalysisProgress
	// Extracting: video cues with audio being extracted → progress (0…1).
	Extracting map[string]float64
	// PreviewOn: preview on; PreviewActive: cues playing in phones.
	PreviewOn     bool
	PreviewActive map[string]bool
	// Slides: slideshow cue → number of images in the folder (at the last
	// read).
	Slides map[string]int
}

// Snapshot returns a copy of the state.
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

// Live returns the state of the playing cues (for the UI, ~30 Hz).
func (c *Core) Live() []ActiveCue {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append(c.play.live(), c.prev.live()...)
}

// Room returns the room master volume and show mode, without
// copying the show (for the live state of the web interface).
func (c *Core) Room() (masterDB float64, scene bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.show.Settings.Outputs.Main.VolumeDB, c.locked
}

// Execute executes a command.
func (c *Core) Execute(cmd Command) error {
	switch x := cmd.(type) {
	// Audio: without the core lock (changing device may
	// replace the mixer, which calls back SetMixer).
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
		removeAutosave(c.autosavePathFor(c.path)) // changes discarded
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

// isEdit reports whether a command edits the show (locked in show mode).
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
		removeAutosave(old) // changes to the previous show discarded
	}
	if !recover {
		removeAutosave(c.autosavePathFor(path)) // recovery declined (or stale)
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
			c.emit(Event{Kind: EvWarning, Message: i18n.T("msg.show_device_unavailable", err)})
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

// IgnoredFilesError lists the files not added because they are not supported.
type IgnoredFilesError struct{ Files []string }

func (e *IgnoredFilesError) Error() string {
	return i18n.T("msg.ignored_files", len(e.Files), strings.Join(e.Files, ", "))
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
			g = append(g, o) // the first visual cue creates "Output 1"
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
		return i18n.Errorf("err.not_folder", ErrInvalid, x.Folder)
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
		g = append(g, o) // the first visual cue creates "Output 1"
	}
	g = append(g, opInsertCues{colID: col.ID, index: at, cues: []*show.Cue{q}})
	return c.doLocked(g, "")
}

// expandPaths expands folders (one level, in alphabetical order) and separates
// supported files from ignored ones.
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

// supported reports whether a file can be added as a cue: audio, image or
// video.
func supported(path string) bool {
	if _, ok := decode.FormatFromPath(path); ok {
		return true
	}
	return show.VisualKindOf(path) != ""
}

// fileStamp returns the size and modification date of a file.
func fileStamp(path string) (int64, string, bool) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return 0, "", false
	}
	return info.Size(), info.ModTime().UTC().Format(time.RFC3339), true
}
