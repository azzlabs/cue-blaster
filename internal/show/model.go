// Package show contains the show data model and the reading/writing of the
// .cueshow file (see specs/02-data-model.md).
package show

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// FormatVersion is the current version of the file format.
const FormatVersion = 1

// MinVolumeDB represents −∞ in volumes.
const MinVolumeDB = -120.0

// Show is the document the user opens and saves.
type Show struct {
	Version     int           `json:"version"`
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Settings    Settings      `json:"settings"`
	Collections []*Collection `json:"collections"`
}

// Settings are the show settings.
type Settings struct {
	Outputs            Outputs       `json:"outputs"`
	VideoOutputs       []VideoOutput `json:"video_outputs"`
	PanicFade          float64       `json:"panic_fade"`
	LoudnessTargetLUFS float64       `json:"loudness_target_lufs"`
	DefaultFadeIn      float64       `json:"default_fade_in"`
	DefaultFadeOut     float64       `json:"default_fade_out"`
	// Compressor and EQ presets saved in the show (see
	// specs/06-dynamics-and-leveling.md#copy-and-presets).
	CompPresets []CompPreset `json:"compressor_presets,omitempty"`
	EQPresets   []EQPreset   `json:"eq_presets,omitempty"`
}

// CompPreset is a named compressor, saved in the show.
type CompPreset struct {
	Name       string     `json:"name"`
	Compressor Compressor `json:"compressor"`
}

// EQPreset is a named EQ, saved in the show.
type EQPreset struct {
	Name string `json:"name"`
	EQ   EQ     `json:"eq"`
}

// Outputs are the show's audio outputs.
type Outputs struct {
	Main    Output `json:"main"`
	Preview Output `json:"preview"`
}

// Output is an audio output.
type Output struct {
	Enabled  bool    `json:"enabled"`
	Device   string  `json:"device"`
	VolumeDB float64 `json:"volume_db"`
	Limiter  bool    `json:"limiter"`
}

// VideoOutput is a video output window (M8).
type VideoOutput struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Screen     *Screen `json:"screen"`
	Geometry   [4]int  `json:"geometry"`
	Borderless bool    `json:"borderless"`
	Fullscreen bool    `json:"fullscreen"`
	Background *string `json:"background"`
	Fit        string  `json:"fit"`
	// Framing is the default framing of the cues (nil = centered, 100 %).
	Framing    *Framing `json:"framing"`
	OpenOnLoad bool     `json:"open_on_load"`
	// MirrorOf is the ID of the window this one mirrors (M11e): it shows
	// its visuals, with its fit, framing and background. nil =
	// normal window.
	MirrorOf *string `json:"mirror_of"`
}

// Screen identifies a screen.
type Screen struct {
	Name   string `json:"name"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Collection is an ordered list of cues.
type Collection struct {
	ID         string                `json:"id"`
	Name       string                `json:"name"`
	Color      string                `json:"color"`
	Background *CollectionBackground `json:"background,omitempty"`
	Cues       []*Cue                `json:"cues"`
}

// CollectionBackground is the image (or video, looping and muted) shown
// on an output window when the collection is the active one and there is
// no visual cue on air.
type CollectionBackground struct {
	File   string  `json:"file"`
	Output *string `json:"output"` // nil = the first window
}

// Cue is an item of a collection.
type Cue struct {
	ID            string   `json:"id"`
	Number        string   `json:"number"`
	Name          string   `json:"name"`
	AudioFile     *string  `json:"audio_file"`
	Visual        *Visual  `json:"visual"`
	MIDIOut       *MIDIOut `json:"midi_out,omitempty"` // MIDI cue (M11g)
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
	// FollowDelay: with Follow = with, delay before the next one starts.
	FollowDelay float64 `json:"follow_delay,omitempty"`
	// Exclusivity: StopOthers stops all other cues when this one starts;
	// StopOnOtherStart stops this one when another one starts.
	StopOthers       bool `json:"stop_others"`
	StopOnOtherStart bool `json:"stop_on_other_start"`
	// Trigger: MIDI message that starts the cue (M11); TriggerMode: what it does
	// if the cue is already active ("" = TriggerRestart).
	Trigger     *Trigger    `json:"trigger,omitempty"`
	TriggerMode string      `json:"trigger_mode,omitempty"`
	Compressor  *Compressor `json:"compressor"`
	// Graphic EQ (before the compressor); absent = none.
	EQ *EQ `json:"eq,omitempty"`
	// ProcessedLoudness: loudness measured through EQ and compressor when
	// the cue was leveled with processing on.
	ProcessedLoudness *ProcessedLoudness `json:"processed_loudness,omitempty"`
	Analysis          *Analysis          `json:"analysis"`
}

// Trigger is the external command bound to a cue (see
// specs/10-external-control.md#cue-triggers).
type Trigger struct {
	MIDI *MIDITrigger `json:"midi,omitempty"`
}

// MIDITrigger is a MIDI message: type, channel (1–16, 0 = any) and
// number (note, controller or program).
type MIDITrigger struct {
	Type    string `json:"type"` // MIDINote, MIDICC, MIDIProgram
	Channel int    `json:"channel"`
	Number  int    `json:"number"`
}

// MIDI message types of triggers.
const (
	MIDINote    = "note"
	MIDICC      = "cc"
	MIDIProgram = "program"
)

// Trigger behaviors if the cue is already active.
const (
	TriggerRestart = "restart"
	TriggerToggle  = "toggle"
	TriggerHold    = "hold"
)

// TriggerModes are the allowed behaviors, in interface order.
var TriggerModes = []string{TriggerRestart, TriggerToggle, TriggerHold}

// Valid reports whether the MIDI trigger is well formed.
func (t MIDITrigger) Valid() bool {
	return (t.Type == MIDINote || t.Type == MIDICC || t.Type == MIDIProgram) &&
		t.Channel >= 0 && t.Channel <= 16 && t.Number >= 0 && t.Number <= 127
}

// Mode returns the trigger behavior (default TriggerRestart).
func (q *Cue) Mode() string {
	if q.TriggerMode == "" {
		return TriggerRestart
	}
	return q.TriggerMode
}

// MIDITrigger returns the cue's MIDI trigger (nil if it has none).
func (q *Cue) MIDITrigger() *MIDITrigger {
	if q.Trigger == nil {
		return nil
	}
	return q.Trigger.MIDI
}

// Visual is the visual media of a cue (M8).
type Visual struct {
	Kind          string   `json:"kind"`
	File          string   `json:"file"`
	Output        *string  `json:"output"`
	ImageDuration *float64 `json:"image_duration"`
	Fit           *string  `json:"fit"`
	UseVideoAudio bool     `json:"use_video_audio"`
	// Framing is the framing (nil = the window's); Brightness the
	// maximum brightness 0…1 (nil = 1).
	Framing    *Framing `json:"framing"`
	Brightness *float64 `json:"brightness"`
	// Slideshow (M11f): time per image, crossfade and
	// restart at the end (nil = default, see SlideTiming).
	SlideDuration  *float64 `json:"slide_duration,omitempty"`
	SlideCrossfade *float64 `json:"slide_crossfade,omitempty"`
	SlideLoop      *bool    `json:"slide_loop,omitempty"`
}

// Compressor holds the compressor parameters of a cue (M6).
type Compressor struct {
	Enabled     bool    `json:"enabled"`
	ThresholdDB float64 `json:"threshold_db"`
	Ratio       float64 `json:"ratio"`
	AttackMS    float64 `json:"attack_ms"`
	ReleaseMS   float64 `json:"release_ms"`
	KneeDB      float64 `json:"knee_db"`
	MakeupDB    float64 `json:"makeup_db"`
}

// EQBandCount is the number of graphic EQ bands.
const EQBandCount = 10

// EQ is the 10 octave-band graphic EQ of a cue (31.5 Hz … 16 kHz).
type EQ struct {
	Enabled bool                 `json:"enabled"`
	GainsDB [EQBandCount]float64 `json:"gains_db"`
}

// Active reports whether the EQ is on and not flat.
func (e *EQ) Active() bool { return e != nil && e.Enabled && e.GainsDB != [EQBandCount]float64{} }

// ProcessedLoudness is the result of leveling through
// the cue's processing: it is valid as long as the key does not change.
type ProcessedLoudness struct {
	Key  string  `json:"key"`  // see Cue.ProcessingKey
	LUFS float64 `json:"lufs"` // with the leveling gain, without the volume
}

// ProcessingKey describes the cue's active processing (EQ and compressor)
// and the file stretch: "" without processing.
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

// Analysis is the cache of the audio file data.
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

// Values of Cue.Follow.
const (
	FollowNone  = "none"
	FollowAfter = "after"
	FollowWith  = "with" // the next one starts together (after FollowDelay)
)

// Follows reports whether the cue starts the next one (after or with).
func (q *Cue) Follows() bool { return q.Follow == FollowAfter || q.Follow == FollowWith }

// NewID generates a v4 UUID.
func NewID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// New creates an empty show with one collection.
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

// AddCollection adds a collection at the end and returns it.
func (s *Show) AddCollection(name string) *Collection {
	c := &Collection{ID: NewID(), Name: name, Cues: []*Cue{}}
	s.Collections = append(s.Collections, c)
	return c
}

// Collection finds a collection by id.
func (s *Show) Collection(id string) (*Collection, int) {
	for i, c := range s.Collections {
		if c.ID == id {
			return c, i
		}
	}
	return nil, -1
}

// FindCue finds a cue in any collection.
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

// Clone returns a deep copy of the show.
func (s *Show) Clone() *Show {
	data, err := json.Marshal(s)
	if err != nil {
		panic(err) // the model is always serializable
	}
	var out Show
	if err := json.Unmarshal(data, &out); err != nil {
		panic(err)
	}
	return &out
}

// Cue ------------------------------------------------------------------------

// CueDefaults are the values for new cues that are not stored in the show
// (app settings): the suggested fades instead belong to the show.
type CueDefaults struct {
	VolumeDB      float64
	FadeCurve     string
	FadeOutAtEnd  bool
	Loop          bool
	Follow        bool
	FollowOverlap float64
	StopOthers    bool
	StopOnOther   bool
	ImageDuration *float64 // nil = until stopped
	UseVideoAudio bool
	Fit           *string // nil = the window's
}

// DefaultCueDefaults are the factory defaults for new cues.
func DefaultCueDefaults() CueDefaults {
	return CueDefaults{FadeCurve: "equal_power", UseVideoAudio: true, StopOnOther: true}
}

// newCue creates a cue with the show's fades and the defaults d.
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

// NewAudioCue creates an audio cue with the show defaults and d.
func (s *Show) NewAudioCue(number, name, file string, d CueDefaults) *Cue {
	f := file
	q := s.newCue(number, name, d)
	q.AudioFile = &f
	return q
}

// GainDB returns the effective gain: manual volume + leveling.
func (q *Cue) GainDB() float64 {
	g := q.VolumeDB
	if q.LevelGainDB != nil {
		g += *q.LevelGainDB
	}
	return g
}

// EndSeconds returns the end point (0 = end of file).
func (q *Cue) EndSeconds() float64 {
	if q.End == nil {
		return 0
	}
	return *q.End
}

// LoudnessMeasured reports whether the cue has a valid loudness measurement for the
// current stretch (start and end equal to the measured ones).
func (q *Cue) LoudnessMeasured() bool {
	a := q.Analysis
	return a != nil && a.MeasuredRange != nil && a.MeasuredRange[0] == q.Start && a.MeasuredRange[1] == q.EndSeconds()
}

// Duration returns the trimmed duration, if the file duration is known.
func (q *Cue) Duration() (float64, bool) {
	if q.ImageOnly() {
		if d := q.Visual.ImageDuration; d != nil && *d > 0 {
			return *d, true
		}
		return 0, false // until stopped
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

// NameFromPath derives a cue name from the file.
func NameFromPath(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// NextNumber suggests the number for a new cue: the first integer after the
// highest integer number in the collection.
func (c *Collection) NextNumber() string {
	maxN := 0
	for _, q := range c.Cues {
		if n, err := strconv.Atoi(strings.TrimSpace(q.Number)); err == nil && n > maxN {
			maxN = n
		}
	}
	return strconv.Itoa(maxN + 1)
}

// IndexOf returns the position of a cue in the collection.
func (c *Collection) IndexOf(cueID string) int {
	for i, q := range c.Cues {
		if q.ID == cueID {
			return i
		}
	}
	return -1
}

// Clone returns a deep copy of the cue.
func (q *Cue) Clone() *Cue { return cloneJSON(q) }

// Clone returns a deep copy of the collection.
func (c *Collection) Clone() *Collection { return cloneJSON(c) }

func cloneJSON[T any](v *T) *T {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err) // the model is always serializable
	}
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		panic(err)
	}
	return &out
}

// HasNumber reports whether a number is already used in the collection.
func (c *Collection) HasNumber(n string) bool {
	for _, q := range c.Cues {
		if q.Number == n {
			return true
		}
	}
	return false
}

// Cue colors (Cue.Color). "" = no color.
var CueColors = []string{"", "red", "orange", "yellow", "green", "blue", "purple"}
