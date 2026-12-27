package control

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/show"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Core è la parte del nucleo usata dal router.
type Core interface {
	Execute(core.Command) error
	Snapshot() core.Snapshot
}

// Host è l'interfaccia dell'app: i comandi globali (gli stessi della
// tastiera, con il loro comportamento) e la collezione attiva, che vive
// nell'interfaccia. Può essere chiamato da qualsiasi goroutine.
type Host interface {
	Action(id string, value float64)
	ActiveCollection() string
	SelectCollection(id string)
}

// Comandi globali mappabili su MIDI (vedi specs/10-controllo-esterno.md#comandi-globali-midi).
// Gli id dei pulsanti sono quelli delle scorciatoie da tastiera.
var GlobalActions = []string{
	"go", "stop_all", "cut_all", "stop_audio", "stop_visual", "pause_all", "slide_prev", "slide_next",
	"playhead_up", "playhead_down", "collection_prev", "collection_next",
	"master_up", "master_down", "preview_up", "preview_down", "preview_room",
	FaderMaster, FaderPreview,
}

// Fader: un CC 0–127 sulla scala del fader dell'interfaccia.
const (
	FaderMaster  = "master_fader"
	FaderPreview = "preview_fader"
)

// IsFader dice se l'azione è un fader.
func IsFader(id string) bool { return id == FaderMaster || id == FaderPreview }

// Scala dei fader: 0 = −∞, 127 = FaderMaxDB, con FaderMinDB appena sopra 0.
const (
	FaderMinDB = -60.0
	FaderMaxDB = 6.0
)

// FaderDB converte il valore di un CC nel volume (dB) del fader.
func FaderDB(v int) float64 {
	if v <= 0 {
		return -120 // −∞
	}
	return FaderMinDB + (FaderMaxDB-FaderMinDB)*float64(v)/127
}

// LogEntry è una riga del monitor.
type LogEntry struct {
	Time   time.Time
	Source string // "MIDI" o "OSC"
	Text   string // il messaggio
	Result string // l'azione eseguita, "nessuna corrispondenza" o l'errore
}

const logSize = 20

// Router instrada i messaggi MIDI e OSC verso nucleo e interfaccia.
type Router struct {
	core Core
	host Host

	mu       sync.Mutex
	bindings map[string]show.MIDITrigger // azione globale → messaggio
	learn    func(show.MIDITrigger)
	ccOn     map[[2]int]bool // stato dei CC usati come pulsanti (canale, numero)
	log      []LogEntry
	lastMIDI time.Time
	lastOSC  time.Time
}

// NewRouter crea il router.
func NewRouter(c Core, h Host) *Router {
	return &Router{core: c, host: h, bindings: map[string]show.MIDITrigger{}, ccOn: map[[2]int]bool{}}
}

// SetBindings sostituisce i comandi globali MIDI.
func (r *Router) SetBindings(b map[string]show.MIDITrigger) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bindings = map[string]show.MIDITrigger{}
	for id, t := range b {
		r.bindings[id] = t
	}
}

// Bindings restituisce una copia dei comandi globali MIDI.
func (r *Router) Bindings() map[string]show.MIDITrigger {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]show.MIDITrigger, len(r.bindings))
	for id, t := range r.bindings {
		out[id] = t
	}
	return out
}

// Learn fa sì che il prossimo messaggio MIDI (una pressione, o un CC
// qualsiasi) vada a f invece di essere eseguito. nil annulla.
func (r *Router) Learn(f func(show.MIDITrigger)) {
	r.mu.Lock()
	r.learn = f
	r.mu.Unlock()
}

// Log restituisce le ultime righe del monitor, dalla più recente.
func (r *Router) Log() []LogEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]LogEntry, len(r.log))
	for i, e := range r.log {
		out[len(r.log)-1-i] = e
	}
	return out
}

// Activity restituisce l'ultimo messaggio ricevuto da MIDI e da OSC.
func (r *Router) Activity() (midi, osc time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lastMIDI, r.lastOSC
}

func (r *Router) addLog(source, text, result string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	if source == "MIDI" {
		r.lastMIDI = now
	} else {
		r.lastOSC = now
	}
	r.log = append(r.log, LogEntry{Time: now, Source: source, Text: text, Result: result})
	if len(r.log) > logSize {
		r.log = r.log[len(r.log)-logSize:]
	}
}

// errNoMatch: il messaggio non corrisponde a nessun comando né cue.
var errNoMatch = i18n.NewError("err.no_match")

// ---------------------------------------------------------------- MIDI

// HandleMIDI esegue un messaggio MIDI.
func (r *Router) HandleMIDI(m MIDIMessage) {
	text := describeMessage(m)

	// Pressione o rilascio (i fader usano il valore).
	press, release := false, false
	switch m.Type {
	case show.MIDINote:
		press, release = !m.Off, m.Off
	case show.MIDIProgram:
		press = true
	case show.MIDICC:
		key := [2]int{m.Channel, m.Number}
		r.mu.Lock()
		on := m.Value >= 64
		press, release = on && !r.ccOn[key], !on && r.ccOn[key]
		r.ccOn[key] = on
		r.mu.Unlock()
	}

	r.mu.Lock()
	learn := r.learn
	if learn != nil && (press || m.Type == show.MIDICC) {
		r.learn = nil
		r.mu.Unlock()
		learn(m.Trigger())
		r.addLog("MIDI", text, "Impara")
		return
	}
	var actions []string
	for id, t := range r.bindings {
		if m.Matches(t) {
			actions = append(actions, id)
		}
	}
	r.mu.Unlock()

	// I comandi globali hanno la precedenza sui trigger delle cue.
	if len(actions) > 0 {
		var done []string
		for _, id := range actions {
			switch {
			case IsFader(id) && m.Type == show.MIDICC:
				r.host.Action(id, FaderDB(m.Value))
				done = append(done, id)
			case !IsFader(id) && press:
				r.host.Action(id, 0)
				done = append(done, id)
			}
		}
		if len(done) > 0 {
			r.addLog("MIDI", text, strings.Join(done, ", "))
		}
		return
	}
	if !press && !release {
		r.addLog("MIDI", text, errNoMatch.Error())
		return
	}
	ids, names := r.cueTriggers(m)
	if len(ids) == 0 {
		r.addLog("MIDI", text, errNoMatch.Error())
		return
	}
	err := r.core.Execute(core.TriggerCues{IDs: ids, Release: release})
	r.addLog("MIDI", text, result(strings.Join(names, ", "), err))
}

// cueTriggers restituisce le cue (di tutte le collezioni) con il trigger m.
func (r *Router) cueTriggers(m MIDIMessage) (ids, names []string) {
	s := r.core.Snapshot()
	for _, col := range s.Show.Collections {
		for _, q := range col.Cues {
			if t := q.MIDITrigger(); t != nil && m.Matches(*t) {
				ids = append(ids, q.ID)
				names = append(names, q.Number+" · "+q.Name)
			}
		}
	}
	return ids, names
}

func result(ok string, err error) string {
	if err != nil {
		return i18n.T("msg.ctl_error") + err.Error()
	}
	return ok
}

// ---------------------------------------------------------------- OSC

// HandleOSC esegue un messaggio OSC (vedi specs/10-controllo-esterno.md#indirizzi).
func (r *Router) HandleOSC(m OSCMessage) {
	text := m.Address
	for _, a := range m.Args {
		text += fmt.Sprintf(" %v", a)
	}
	res, err := r.osc(m)
	switch {
	case errors.Is(err, errNoMatch):
		r.addLog("OSC", text, errNoMatch.Error())
	default:
		r.addLog("OSC", text, result(res, err))
	}
}

func (r *Router) osc(m OSCMessage) (string, error) {
	parts := strings.Split(strings.Trim(m.Address, "/"), "/")
	arg := func(i int) any {
		if i < len(m.Args) {
			return m.Args[i]
		}
		return nil
	}
	action := func(id string) (string, error) {
		r.host.Action(id, 0)
		return id, nil
	}
	switch {
	case len(parts) == 1 && parts[0] == "go":
		return action("go")
	case len(parts) == 1 && parts[0] == "stop":
		return action("stop_all")
	case len(parts) == 2 && parts[0] == "stop" && parts[1] == "audio":
		return action("stop_audio")
	case len(parts) == 2 && parts[0] == "stop" && parts[1] == "visual":
		return action("stop_visual")
	case len(parts) == 2 && parts[0] == "slideshow" && parts[1] == "next":
		return action("slide_next")
	case len(parts) == 2 && parts[0] == "slideshow" && parts[1] == "prev":
		return action("slide_prev")
	case len(parts) == 1 && parts[0] == "panic":
		return action("cut_all")
	case len(parts) == 1 && parts[0] == "pause":
		return action("pause_all")
	case len(parts) == 2 && parts[0] == "playhead" && parts[1] == "next":
		return action("playhead_down")
	case len(parts) == 2 && parts[0] == "playhead" && parts[1] == "prev":
		return action("playhead_up")
	case len(parts) == 1 && parts[0] == "playhead":
		col := r.host.ActiveCollection()
		q, err := r.findCue(col, argString(arg(0)))
		if err != nil {
			return "", err
		}
		return "playhead " + q.Number, r.core.Execute(core.SetPlayhead{CollectionID: col, CueID: q.ID})
	case len(parts) == 1 && parts[0] == "collection":
		col, err := r.findCollection(argString(arg(0)))
		if err != nil {
			return "", err
		}
		r.host.SelectCollection(col.ID)
		return i18n.T("msg.ctl_collection") + col.Name, nil
	case len(parts) == 1 && parts[0] == "master":
		db, ok := argNumber(arg(0))
		if !ok {
			return "", i18n.NewError("err.missing_volume")
		}
		return i18n.T("msg.ctl_room", db), r.core.Execute(core.SetMasterVolume{DB: clampDB(db)})
	case len(parts) == 2 && parts[0] == "preview" && parts[1] == "master":
		db, ok := argNumber(arg(0))
		if !ok {
			return "", i18n.NewError("err.missing_volume")
		}
		return i18n.T("msg.ctl_phones", db), r.core.Execute(core.SetPreviewVolume{DB: clampDB(db)})
	case len(parts) == 2 && parts[0] == "preview" && parts[1] == "room":
		on, ok := argBool(arg(0))
		if !ok {
			return "", i18n.NewError("err.missing_onoff")
		}
		return i18n.T("msg.ctl_room_in_phones"), r.core.Execute(core.SetPreviewRoom{On: on})
	case len(parts) == 3 && parts[0] == "cue":
		return r.oscCue(r.host.ActiveCollection(), parts[1], parts[2], arg(0))
	case len(parts) == 5 && parts[0] == "collection" && parts[2] == "cue":
		col, err := r.findCollection(parts[1])
		if err != nil {
			return "", err
		}
		return r.oscCue(col.ID, parts[3], parts[4], arg(0))
	}
	return "", errNoMatch
}

func (r *Router) oscCue(colID, number, verb string, arg any) (string, error) {
	q, err := r.findCue(colID, unescape(number))
	if err != nil {
		return "", err
	}
	name := q.Number + " · " + q.Name
	switch verb {
	case "start":
		return name, r.core.Execute(core.StartCue{ID: q.ID})
	case "stop":
		return name, r.core.Execute(core.StopCue{ID: q.ID})
	case "cut":
		return name, r.core.Execute(core.CutCue{ID: q.ID})
	case "pause":
		return name, r.core.Execute(core.PauseCue{ID: q.ID})
	case "trigger":
		release := false
		if b, ok := argBool(arg); ok {
			release = !b
		}
		return name, r.core.Execute(core.TriggerCues{IDs: []string{q.ID}, Release: release})
	}
	return "", errNoMatch
}

func (r *Router) findCue(colID, number string) (*show.Cue, error) {
	s := r.core.Snapshot()
	col, _ := s.Show.Collection(colID)
	if col == nil {
		return nil, i18n.NewError("err.no_active_collection")
	}
	for _, q := range col.Cues {
		if q.Number == number {
			return q, nil
		}
	}
	return nil, i18n.Errorf("err.cue_not_found_in", number, col.Name)
}

// findCollection trova una collezione per posizione (da 1) o per nome (senza
// distinguere maiuscole e minuscole; "_" e "%20" valgono come spazi).
func (r *Router) findCollection(key string) (*show.Collection, error) {
	key = unescape(key)
	s := r.core.Snapshot()
	if n, err := strconv.Atoi(key); err == nil && n >= 1 && n <= len(s.Show.Collections) {
		return s.Show.Collections[n-1], nil
	}
	for _, col := range s.Show.Collections {
		if strings.EqualFold(col.Name, key) {
			return col, nil
		}
	}
	return nil, i18n.Errorf("err.collection_not_found", key)
}

func unescape(s string) string {
	if u, err := url.PathUnescape(s); err == nil {
		s = u
	}
	return strings.ReplaceAll(s, "_", " ")
}

func argString(a any) string {
	switch v := a.(type) {
	case string:
		return v
	case int32:
		return strconv.Itoa(int(v))
	case float32:
		return strconv.FormatFloat(float64(v), 'f', -1, 32)
	}
	return ""
}

func clampDB(db float64) float64 {
	if db <= FaderMinDB {
		return -120
	}
	return min(db, FaderMaxDB)
}

// Malformed registra nel monitor un pacchetto OSC scartato.
func (r *Router) Malformed() { r.addLog("OSC", "(pacchetto)", "malformato, scartato") }
