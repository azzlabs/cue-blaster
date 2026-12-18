// Package show contiene il modello dati dello show e la lettura/scrittura del
// file .cueshow (vedi specs/02-modello-dati.md).
package show

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// FormatVersion è la versione corrente del formato del file.
const FormatVersion = 1

// MinVolumeDB rappresenta −∞ nei volumi.
const MinVolumeDB = -120.0

// Show è il documento che l'utente apre e salva.
type Show struct {
	Version     int           `json:"version"`
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Settings    Settings      `json:"settings"`
	Collections []*Collection `json:"collections"`
}

// Settings sono le impostazioni dello show.
type Settings struct {
	Outputs            Outputs       `json:"outputs"`
	VideoOutputs       []VideoOutput `json:"video_outputs"`
	PanicFade          float64       `json:"panic_fade"`
	LoudnessTargetLUFS float64       `json:"loudness_target_lufs"`
	DefaultFadeIn      float64       `json:"default_fade_in"`
	DefaultFadeOut     float64       `json:"default_fade_out"`
	// Preset di compressore ed EQ salvati nello show (vedi
	// specs/06-dinamica-livellamento.md#copia-e-preset).
	CompPresets []CompPreset `json:"compressor_presets,omitempty"`
	EQPresets   []EQPreset   `json:"eq_presets,omitempty"`
}

// CompPreset è un compressore con un nome, salvato nello show.
type CompPreset struct {
	Name       string     `json:"name"`
	Compressor Compressor `json:"compressor"`
}

// EQPreset è un EQ con un nome, salvato nello show.
type EQPreset struct {
	Name string `json:"name"`
	EQ   EQ     `json:"eq"`
}

// Outputs sono le uscite audio dello show.
type Outputs struct {
	Main    Output `json:"main"`
	Preview Output `json:"preview"`
}

// Output è un'uscita audio.
type Output struct {
	Enabled  bool    `json:"enabled"`
	Device   string  `json:"device"`
	VolumeDB float64 `json:"volume_db"`
	Limiter  bool    `json:"limiter"`
}

// VideoOutput è una finestra di uscita video (M8).
type VideoOutput struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Screen     *Screen `json:"screen"`
	Geometry   [4]int  `json:"geometry"`
	Borderless bool    `json:"borderless"`
	Fullscreen bool    `json:"fullscreen"`
	Background *string `json:"background"`
	Fit        string  `json:"fit"`
	// Framing è l'inquadratura predefinita delle cue (nil = centrata, 100 %).
	Framing    *Framing `json:"framing"`
	OpenOnLoad bool     `json:"open_on_load"`
	// MirrorOf è l'ID della finestra di cui questa è specchio (M11e): mostra
	// i suoi visivi, con il suo adattamento, inquadratura e sfondo. nil =
	// finestra normale.
	MirrorOf *string `json:"mirror_of"`
}

// Screen identifica uno schermo.
type Screen struct {
	Name   string `json:"name"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Collection è una lista ordinata di cue.
type Collection struct {
	ID         string                `json:"id"`
	Name       string                `json:"name"`
	Color      string                `json:"color"`
	Background *CollectionBackground `json:"background,omitempty"`
	Cues       []*Cue                `json:"cues"`
}

// CollectionBackground è l'immagine (o il video, in loop e muto) mostrata
// su una finestra di uscita quando la collezione è quella attiva e non c'è
// nessuna cue visiva in onda.
type CollectionBackground struct {
	File   string  `json:"file"`
	Output *string `json:"output"` // nil = la prima finestra
}

// Cue è un elemento di una collezione.
type Cue struct {
	ID            string   `json:"id"`
	Number        string   `json:"number"`
	Name          string   `json:"name"`
	AudioFile     *string  `json:"audio_file"`
	Visual        *Visual  `json:"visual"`
	MIDIOut       *MIDIOut `json:"midi_out,omitempty"` // cue MIDI (M11g)
	Notes         string   `json:"notes"`
	Color         string   `json:"color"`
	VolumeDB      float64  `json:"volume_db"`
	LevelGainDB   *float64 `json:"level_gain_db"`
	Start         float64  `json:"start"`
	End           *float64 `json:"end"`
	FadeIn        float64  `json:"fade_in"`
	FadeOut       float64  `json:"fade_out"`
	FadeOutAtEnd  bool     `json:"fade_out_at_end"`
	FadeCurve     string   `json:"fade_curve"`
	Loop          bool     `json:"loop"`
	Follow        string   `json:"follow"`
	FollowOverlap float64  `json:"follow_overlap"`
	// FollowDelay: con Follow = with, ritardo con cui parte la successiva.
	FollowDelay float64 `json:"follow_delay,omitempty"`
	// Esclusività: StopOthers ferma tutte le altre cue quando questa parte;
	// StopOnOtherStart ferma questa quando ne parte un'altra.
	StopOthers       bool `json:"stop_others"`
	StopOnOtherStart bool `json:"stop_on_other_start"`
	// Trigger: messaggio MIDI che avvia la cue (M11); TriggerMode: cosa fa
	// se la cue è già attiva ("" = TriggerRestart).
	Trigger     *Trigger    `json:"trigger,omitempty"`
	TriggerMode string      `json:"trigger_mode,omitempty"`
	Compressor  *Compressor `json:"compressor"`
	// EQ grafico (prima del compressore); assente = nessuno.
	EQ *EQ `json:"eq,omitempty"`
	// ProcessedLoudness: loudness misurato attraverso EQ e compressore quando
	// la cue è stata livellata con l'elaborazione accesa.
	ProcessedLoudness *ProcessedLoudness `json:"processed_loudness,omitempty"`
	Analysis          *Analysis          `json:"analysis"`
}

// Trigger è il comando esterno legato a una cue (vedi
// specs/10-controllo-esterno.md#trigger-delle-cue).
type Trigger struct {
	MIDI *MIDITrigger `json:"midi,omitempty"`
}

// MIDITrigger è un messaggio MIDI: tipo, canale (1–16, 0 = qualsiasi) e
// numero (nota, controller o programma).
type MIDITrigger struct {
	Type    string `json:"type"` // MIDINote, MIDICC, MIDIProgram
	Channel int    `json:"channel"`
	Number  int    `json:"number"`
}

// Tipi di messaggio MIDI dei trigger.
const (
	MIDINote    = "note"
	MIDICC      = "cc"
	MIDIProgram = "program"
)

// Comportamenti del trigger se la cue è già attiva.
const (
	TriggerRestart = "restart"
	TriggerToggle  = "toggle"
	TriggerHold    = "hold"
)

// TriggerModes sono i comportamenti ammessi, nell'ordine dell'interfaccia.
var TriggerModes = []string{TriggerRestart, TriggerToggle, TriggerHold}

// Valid dice se il trigger MIDI è ben formato.
func (t MIDITrigger) Valid() bool {
	return (t.Type == MIDINote || t.Type == MIDICC || t.Type == MIDIProgram) &&
		t.Channel >= 0 && t.Channel <= 16 && t.Number >= 0 && t.Number <= 127
}

// Mode restituisce il comportamento del trigger (default TriggerRestart).
func (q *Cue) Mode() string {
	if q.TriggerMode == "" {
		return TriggerRestart
	}
	return q.TriggerMode
}

// MIDITrigger restituisce il trigger MIDI della cue (nil se non ce l'ha).
func (q *Cue) MIDITrigger() *MIDITrigger {
	if q.Trigger == nil {
		return nil
	}
	return q.Trigger.MIDI
}

// Visual è il media visivo di una cue (M8).
type Visual struct {
	Kind          string   `json:"kind"`
	File          string   `json:"file"`
	Output        *string  `json:"output"`
	ImageDuration *float64 `json:"image_duration"`
	Fit           *string  `json:"fit"`
	UseVideoAudio bool     `json:"use_video_audio"`
	// Framing è l'inquadratura (nil = quella della finestra); Brightness la
	// luminosità massima 0…1 (nil = 1).
	Framing    *Framing `json:"framing"`
	Brightness *float64 `json:"brightness"`
	// Slideshow (M11f): tempo per immagine, dissolvenza incrociata e
	// ricomincio alla fine (nil = default, vedi SlideTiming).
	SlideDuration  *float64 `json:"slide_duration,omitempty"`
	SlideCrossfade *float64 `json:"slide_crossfade,omitempty"`
	SlideLoop      *bool    `json:"slide_loop,omitempty"`
}

// Compressor sono i parametri del compressore di una cue (M6).
type Compressor struct {
	Enabled     bool    `json:"enabled"`
	ThresholdDB float64 `json:"threshold_db"`
	Ratio       float64 `json:"ratio"`
	AttackMS    float64 `json:"attack_ms"`
	ReleaseMS   float64 `json:"release_ms"`
	KneeDB      float64 `json:"knee_db"`
	MakeupDB    float64 `json:"makeup_db"`
}

// EQBandCount è il numero di bande dell'EQ grafico.
const EQBandCount = 10

// EQ è l'EQ grafico a 10 bande d'ottava di una cue (31,5 Hz … 16 kHz).
type EQ struct {
	Enabled bool                 `json:"enabled"`
	GainsDB [EQBandCount]float64 `json:"gains_db"`
}

// Active dice se l'EQ è acceso e non piatto.
func (e *EQ) Active() bool { return e != nil && e.Enabled && e.GainsDB != [EQBandCount]float64{} }

// ProcessedLoudness è il risultato del livellamento attraverso
// l'elaborazione della cue: vale finché la chiave non cambia.
type ProcessedLoudness struct {
	Key  string  `json:"key"`  // vedi Cue.ProcessingKey
	LUFS float64 `json:"lufs"` // con il guadagno di livellamento, senza il volume
}

// ProcessingKey descrive l'elaborazione attiva della cue (EQ e compressore)
// e il tratto di file: "" senza elaborazione.
func (q *Cue) ProcessingKey() string {
	comp := q.Compressor != nil && q.Compressor.Enabled
	if !comp && !q.EQ.Active() {
		return ""
	}
	key := fmt.Sprintf("%g-%g", q.Start, q.EndSeconds())
	if comp {
		c := *q.Compressor
		key += fmt.Sprintf("|c%g,%g,%g,%g,%g,%g", c.ThresholdDB, c.Ratio, c.AttackMS, c.ReleaseMS, c.KneeDB, c.MakeupDB)
	}
	if q.EQ.Active() {
		key += fmt.Sprintf("|e%v", q.EQ.GainsDB)
	}
	return key
}

// Analysis è la cache dei dati del file audio.
type Analysis struct {
	FileSize       int64       `json:"file_size"`
	FileMtime      string      `json:"file_mtime"`
	Duration       float64     `json:"duration"`
	SampleRate     int         `json:"sample_rate"`
	Channels       int         `json:"channels"`
	IntegratedLUFS *float64    `json:"integrated_lufs"`
	TruePeakDBTP   *float64    `json:"true_peak_dbtp"`
	MeasuredRange  *[2]float64 `json:"measured_range"`
	Waveform       string      `json:"waveform"`
}

// Valori di Cue.Follow.
const (
	FollowNone  = "none"
	FollowAfter = "after"
	FollowWith  = "with" // la successiva parte insieme (dopo FollowDelay)
)

// Follows dice se la cue fa partire la successiva (after o with).
func (q *Cue) Follows() bool { return q.Follow == FollowAfter || q.Follow == FollowWith }

// NewID genera un UUID v4.
func NewID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// New crea uno show vuoto con una collezione.
func New(name, firstCollection string) *Show {
	s := &Show{
		Version: FormatVersion,
		ID:      NewID(),
		Name:    name,
		Settings: Settings{
			Outputs: Outputs{
				Main:    Output{Enabled: true, Limiter: true},
				Preview: Output{Enabled: false, VolumeDB: -6, Limiter: true},
			},
			VideoOutputs:       []VideoOutput{},
			PanicFade:          1.0,
			LoudnessTargetLUFS: -16,
			DefaultFadeIn:      0,
			DefaultFadeOut:     2.0,
		},
	}
	s.AddCollection(firstCollection)
	return s
}

// AddCollection aggiunge una collezione in fondo e la restituisce.
func (s *Show) AddCollection(name string) *Collection {
	c := &Collection{ID: NewID(), Name: name, Cues: []*Cue{}}
	s.Collections = append(s.Collections, c)
	return c
}

// Collection trova una collezione per id.
func (s *Show) Collection(id string) (*Collection, int) {
	for i, c := range s.Collections {
		if c.ID == id {
			return c, i
		}
	}
	return nil, -1
}

// FindCue trova una cue in qualsiasi collezione.
func (s *Show) FindCue(id string) (*Cue, *Collection, int) {
	for _, c := range s.Collections {
		for i, q := range c.Cues {
			if q.ID == id {
				return q, c, i
			}
		}
	}
	return nil, nil, -1
}

// Clone restituisce una copia profonda dello show.
func (s *Show) Clone() *Show {
	data, err := json.Marshal(s)
	if err != nil {
		panic(err) // il modello è sempre serializzabile
	}
	var out Show
	if err := json.Unmarshal(data, &out); err != nil {
		panic(err)
	}
	return &out
}

// Cue ------------------------------------------------------------------------

// CueDefaults sono i valori delle cue nuove che non stanno nello show
// (impostazioni dell'app): i fade proposti invece sono dello show.
type CueDefaults struct {
	VolumeDB      float64
	FadeCurve     string
	FadeOutAtEnd  bool
	Loop          bool
	Follow        bool
	FollowOverlap float64
	StopOthers    bool
	StopOnOther   bool
	ImageDuration *float64 // nil = finché non viene fermata
	UseVideoAudio bool
	Fit           *string // nil = quello della finestra
}

// DefaultCueDefaults sono i default di fabbrica delle cue nuove.
func DefaultCueDefaults() CueDefaults {
	return CueDefaults{FadeCurve: "equal_power", UseVideoAudio: true, StopOnOther: true}
}

// newCue crea una cue con i fade dello show e i default d.
func (s *Show) newCue(number, name string, d CueDefaults) *Cue {
	q := &Cue{
		ID:            NewID(),
		Number:        number,
		Name:          name,
		VolumeDB:      d.VolumeDB,
		FadeIn:        s.Settings.DefaultFadeIn,
		FadeOut:       s.Settings.DefaultFadeOut,
		FadeCurve:     d.FadeCurve,
		FadeOutAtEnd:  d.FadeOutAtEnd,
		Loop:          d.Loop,
		Follow:        FollowNone,
		FollowOverlap: max(d.FollowOverlap, 0),
		StopOthers:    d.StopOthers,

		StopOnOtherStart: d.StopOnOther,
	}
	if q.FadeCurve == "" {
		q.FadeCurve = "equal_power"
	}
	if d.Follow {
		q.Follow = FollowAfter
	}
	return q
}

// NewAudioCue crea una cue audio con i default dello show e d.
func (s *Show) NewAudioCue(number, name, file string, d CueDefaults) *Cue {
	f := file
	q := s.newCue(number, name, d)
	q.AudioFile = &f
	return q
}

// GainDB restituisce il guadagno effettivo: volume manuale + livellamento.
func (q *Cue) GainDB() float64 {
	g := q.VolumeDB
	if q.LevelGainDB != nil {
		g += *q.LevelGainDB
	}
	return g
}

// EndSeconds restituisce il punto di fine (0 = fine del file).
func (q *Cue) EndSeconds() float64 {
	if q.End == nil {
		return 0
	}
	return *q.End
}

// LoudnessMeasured dice se la cue ha una misura di loudness valida per il
// tratto attuale (inizio e fine uguali a quelli misurati).
func (q *Cue) LoudnessMeasured() bool {
	a := q.Analysis
	return a != nil && a.MeasuredRange != nil && a.MeasuredRange[0] == q.Start && a.MeasuredRange[1] == q.EndSeconds()
}

// Duration restituisce la durata tagliata, se la durata del file è nota.
func (q *Cue) Duration() (float64, bool) {
	if q.ImageOnly() {
		if d := q.Visual.ImageDuration; d != nil && *d > 0 {
			return *d, true
		}
		return 0, false // finché non viene fermata
	}
	if q.Analysis == nil || q.Analysis.Duration <= 0 {
		return 0, false
	}
	end := q.Analysis.Duration
	if q.End != nil && *q.End > 0 && *q.End < end {
		end = *q.End
	}
	return max(end-q.Start, 0), true
}

// NameFromPath ricava il nome di una cue dal file.
func NameFromPath(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// NextNumber propone il numero per una nuova cue: il primo intero dopo il
// massimo numero intero della collezione.
func (c *Collection) NextNumber() string {
	maxN := 0
	for _, q := range c.Cues {
		if n, err := strconv.Atoi(strings.TrimSpace(q.Number)); err == nil && n > maxN {
			maxN = n
		}
	}
	return strconv.Itoa(maxN + 1)
}

// IndexOf restituisce la posizione di una cue nella collezione.
func (c *Collection) IndexOf(cueID string) int {
	for i, q := range c.Cues {
		if q.ID == cueID {
			return i
		}
	}
	return -1
}

// Clone restituisce una copia profonda della cue.
func (q *Cue) Clone() *Cue { return cloneJSON(q) }

// Clone restituisce una copia profonda della collezione.
func (c *Collection) Clone() *Collection { return cloneJSON(c) }

func cloneJSON[T any](v *T) *T {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err) // il modello è sempre serializzabile
	}
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		panic(err)
	}
	return &out
}

// HasNumber dice se un numero è già usato nella collezione.
func (c *Collection) HasNumber(n string) bool {
	for _, q := range c.Cues {
		if q.Number == n {
			return true
		}
	}
	return false
}

// Colori delle cue (Cue.Color). "" = nessun colore.
var CueColors = []string{"", "red", "orange", "yellow", "green", "blue", "purple"}
