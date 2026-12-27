package core

import "github.com/azzlabs/cue-blaster/internal/show"

// Core commands (see specs/01-architecture.md#command-core). They are
// serializable structs: in v2 they also arrive from the network.

// Command is an action the core can execute.
type Command interface{ commandName() string }

// --- show

// NewShow replaces the show with an empty one.
type NewShow struct {
	Name            string `json:"name"`
	FirstCollection string `json:"first_collection"`
	// LoudnessTargetLUFS is the leveling target (0 = −16 LUFS).
	LoudnessTargetLUFS float64 `json:"loudness_target_lufs,omitempty"`
}

// ShowSettingsFields are the editable show settings: nil = unchanged.
type ShowSettingsFields struct {
	LoudnessTargetLUFS *float64 `json:"loudness_target_lufs,omitempty"`
	PanicFade          *float64 `json:"panic_fade,omitempty"`
	DefaultFadeIn      *float64 `json:"default_fade_in,omitempty"`
	DefaultFadeOut     *float64 `json:"default_fade_out,omitempty"`
	Limiter            *bool    `json:"limiter,omitempty"`         // room master limiter
	PreviewLimiter     *bool    `json:"preview_limiter,omitempty"` // phones limiter
}

// UpdateShowSettings edits the show settings. Changing the target
// does not re-level the cues: whoever wants that asks with LevelCues.
type UpdateShowSettings struct {
	Fields ShowSettingsFields `json:"fields"`
}

// OpenShow opens a show from a file. With Recover it instead opens the recovery
// save of Path (empty Path = the one of the untitled show), which stays
// unsaved; without Recover any recovery save of Path is
// discarded.
type OpenShow struct {
	Path    string `json:"path"`
	Recover bool   `json:"recover"`
}

// SaveShow saves the show. Empty Path = current path (ErrNoPath if there is none).
type SaveShow struct {
	Path string `json:"path"`
}

// --- collections

// AddCollection adds a collection at the end.
type AddCollection struct {
	Name string `json:"name"`
}

// SetCollectionBackground sets the background of a collection: File
// (image or video; "" removes it) and output window (Output nil = the
// first).
type SetCollectionBackground struct {
	ID     string  `json:"id"`
	File   string  `json:"file"`
	Output *string `json:"output,omitempty"`
}

// RenameCollection renames a collection.
type RenameCollection struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RemoveCollection deletes a collection (its active cues are stopped).
type RemoveCollection struct {
	ID string `json:"id"`
}

// MoveCollection moves a collection by Delta positions.
type MoveCollection struct {
	ID    string `json:"id"`
	Delta int    `json:"delta"`
}

// --- cue

// AddFiles adds files (or the contents of folders) to a collection, after
// cue AfterCueID (empty = at the end).
type AddFiles struct {
	CollectionID string   `json:"collection_id"`
	AfterCueID   string   `json:"after_cue_id"`
	Paths        []string `json:"paths"`
}

// AddSlideshow adds a slideshow cue on folder Folder (see
// specs/08-video.md#slideshow-m11f), after cue AfterCueID (empty = at the end).
type AddSlideshow struct {
	CollectionID string `json:"collection_id"`
	AfterCueID   string `json:"after_cue_id"`
	Folder       string `json:"folder"`
}

// AddMIDICue adds a MIDI cue with the default message (see
// specs/10-external-control.md#midi-cues-m11g), after AfterCueID (empty = at the end).
type AddMIDICue struct {
	CollectionID string `json:"collection_id"`
	AfterCueID   string `json:"after_cue_id"`
}

// TestMIDICue sends the message of a MIDI cue without starting it (Test).
type TestMIDICue struct {
	ID string `json:"id"`
}

// RemoveCues deletes cues (active ones are stopped immediately).
type RemoveCues struct {
	IDs []string `json:"ids"`
}

// MoveCue moves a cue by Delta positions within its collection.
type MoveCue struct {
	ID    string `json:"id"`
	Delta int    `json:"delta"`
}

// MoveCues moves a group of cues of the same collection by Delta positions,
// keeping their order. If a cue reaches the edge the group stops.
type MoveCues struct {
	IDs   []string `json:"ids"`
	Delta int      `json:"delta"`
}

// CueFields are the editable fields of a cue: nil = unchanged.
type CueFields struct {
	Name          *string  `json:"name,omitempty"`
	Number        *string  `json:"number,omitempty"`
	Notes         *string  `json:"notes,omitempty"`
	Color         *string  `json:"color,omitempty"`
	AudioFile     *string  `json:"audio_file,omitempty"`
	VolumeDB      *float64 `json:"volume_db,omitempty"`
	FadeIn        *float64 `json:"fade_in,omitempty"`
	FadeOut       *float64 `json:"fade_out,omitempty"`
	FadeCurve     *string  `json:"fade_curve,omitempty"`
	FadeOutAtEnd  *bool    `json:"fade_out_at_end,omitempty"`
	Loop          *bool    `json:"loop,omitempty"`
	Start         *float64 `json:"start,omitempty"`
	End           *float64 `json:"end,omitempty"` // 0 = end of file
	Follow        *string  `json:"follow,omitempty"`
	FollowOverlap *float64 `json:"follow_overlap,omitempty"`
	FollowDelay   *float64 `json:"follow_delay,omitempty"`
	// Exclusivity (see show.Cue).
	StopOthers       *bool `json:"stop_others,omitempty"`
	StopOnOtherStart *bool `json:"stop_on_other_start,omitempty"`
	// MIDI trigger (M11): MIDITrigger sets it, ClearTrigger removes it.
	MIDITrigger  *show.MIDITrigger `json:"midi_trigger,omitempty"`
	ClearTrigger bool              `json:"clear_trigger,omitempty"`
	TriggerMode  *string           `json:"trigger_mode,omitempty"`
	// LevelGainDB sets the leveling gain; ClearLevelGain
	// removes it (the cue goes back to "not leveled").
	LevelGainDB    *float64 `json:"level_gain_db,omitempty"`
	ClearLevelGain bool     `json:"clear_level_gain,omitempty"`
	// Compressor: the individual parameters create the compressor (with the values
	// of DefaultCompressor) if the cue does not have one. Compressor replaces it
	// entirely; ClearCompressor removes it.
	CompEnabled     *bool            `json:"comp_enabled,omitempty"`
	CompThresholdDB *float64         `json:"comp_threshold_db,omitempty"`
	CompRatio       *float64         `json:"comp_ratio,omitempty"`
	CompAttackMS    *float64         `json:"comp_attack_ms,omitempty"`
	CompReleaseMS   *float64         `json:"comp_release_ms,omitempty"`
	CompKneeDB      *float64         `json:"comp_knee_db,omitempty"`
	CompMakeupDB    *float64         `json:"comp_makeup_db,omitempty"`
	Compressor      *show.Compressor `json:"compressor,omitempty"`
	ClearCompressor bool             `json:"clear_compressor,omitempty"`
	// Graphic EQ: EQBand + EQBandDB change one band (creating the EQ flat and
	// on if the cue does not have one), EQ replaces it entirely, ClearEQ removes it.
	EQEnabled *bool    `json:"eq_enabled,omitempty"`
	EQBand    *int     `json:"eq_band,omitempty"`
	EQBandDB  *float64 `json:"eq_band_db,omitempty"`
	EQ        *show.EQ `json:"eq,omitempty"`
	ClearEQ   bool     `json:"clear_eq,omitempty"`
	// Loudness measured through the processing (from leveling).
	ProcessedLoudness      *show.ProcessedLoudness `json:"processed_loudness,omitempty"`
	ClearProcessedLoudness bool                    `json:"clear_processed_loudness,omitempty"`
	// Visual (see specs/08-video.md). VisualFile on a cue without a visual
	// adds it (image + audio cue); ClearVisual removes it. AudioFile ""
	// removes the audio from a cue that has a visual.
	VisualFile         *string      `json:"visual_file,omitempty"`
	ClearVisual        bool         `json:"clear_visual,omitempty"`
	VisualOutput       *string      `json:"visual_output,omitempty"` // "" = the first window
	VisualFit          *string      `json:"visual_fit,omitempty"`    // "" = the window's
	ImageDuration      *float64     `json:"image_duration,omitempty"`
	Visual             *show.Visual `json:"visual,omitempty"`               // replaces the whole visual (undo)
	ClearImageDuration bool         `json:"clear_image_duration,omitempty"` // until stopped
	UseVideoAudio      *bool        `json:"use_video_audio,omitempty"`      // video: use the video's audio
	// Framing (see show.Framing): a field on a cue without its own
	// framing creates it starting from the effective one (the window's);
	// ClearFraming goes back to the window's.
	VisualX      *float64 `json:"visual_x,omitempty"`
	VisualY      *float64 `json:"visual_y,omitempty"`
	VisualZoom   *float64 `json:"visual_zoom,omitempty"`
	ClearFraming bool     `json:"clear_framing,omitempty"`
	// Brightness is the maximum brightness of the visual (0…1).
	Brightness *float64 `json:"brightness,omitempty"`
	// Slideshow (M11f): SlideshowFolder makes the visual a slideshow of the
	// folder (or changes its folder); the others change its timing.
	SlideshowFolder *string  `json:"slideshow_folder,omitempty"`
	SlideDuration   *float64 `json:"slide_duration,omitempty"`
	SlideCrossfade  *float64 `json:"slide_crossfade,omitempty"`
	SlideLoop       *bool    `json:"slide_loop,omitempty"`
	// MIDI cue (M11g): the message fields; MIDIOut replaces it entirely
	// (undo), ClearMIDINoteOff removes the Note Off.
	MIDIType         *string       `json:"midi_type,omitempty"`
	MIDIChannel      *int          `json:"midi_channel,omitempty"`
	MIDINumber       *int          `json:"midi_number,omitempty"`
	MIDIValue        *int          `json:"midi_value,omitempty"`
	MIDINoteOffAfter *float64      `json:"midi_note_off_after,omitempty"`
	ClearMIDINoteOff bool          `json:"clear_midi_note_off,omitempty"`
	MIDIOut          *show.MIDIOut `json:"midi_out,omitempty"`
}

// UpdateCues edits the same fields on one or more cues. Close-together
// edits to the same fields of the same cues (sliders, typing) are
// undone in a single step.
type UpdateCues struct {
	IDs    []string  `json:"ids"`
	Fields CueFields `json:"fields"`
}

// PasteCues inserts copies of cues into a collection, after AfterCueID (empty =
// at the end). Cue IDs must be generated by whoever pastes; if one is already in
// use the core assigns a new one. Numbers already used in the collection
// are replaced by the first free one.
type PasteCues struct {
	CollectionID string     `json:"collection_id"`
	AfterCueID   string     `json:"after_cue_id"`
	Cues         []show.Cue `json:"cues"`
}

// SetCuePointHere sets the start (or the end, End) of the cue to the current
// position of its voice (quick trim while listening, I/O keys).
type SetCuePointHere struct {
	ID  string `json:"id"`
	End bool   `json:"end"`
}

// AuditionCue plays the first (or, with End, the last) seconds of the cue
// between start and end.
type AuditionCue struct {
	ID  string `json:"id"`
	End bool   `json:"end"`
}

// --- show presets

// SaveCompressorPreset saves a named compressor in the show (if the
// name already exists it replaces it).
type SaveCompressorPreset struct {
	Name       string          `json:"name"`
	Compressor show.Compressor `json:"compressor"`
}

// SaveEQPreset saves a named EQ in the show (if the name already exists it
// replaces it).
type SaveEQPreset struct {
	Name string  `json:"name"`
	EQ   show.EQ `json:"eq"`
}

// RemovePreset removes a compressor (EQ false) or EQ preset from the show.
type RemovePreset struct {
	Name string `json:"name"`
	EQ   bool   `json:"eq"`
}

// --- loudness

// AnalyzeLoudness queues the loudness measurement of the cues (in the
// background, see EvAnalysis). Without Force it skips those with a valid measurement.
type AnalyzeLoudness struct {
	IDs   []string `json:"ids"`
	Force bool     `json:"force"`
}

// LevelCues levels the cues to the show target. Those without a valid measurement
// are analyzed first: the leveling is applied, in a single undo
// step, when the measurements are ready (the result arrives as EvInfo or
// EvWarning).
type LevelCues struct {
	IDs []string `json:"ids"`
}

// RelinkMissing searches folder Folder (and its subfolders) by name for the
// files of cues that can no longer be found, and relinks them in a single
// undo step. The result arrives as EvInfo or EvWarning.
type RelinkMissing struct {
	Folder string `json:"folder"`
}

// --- video output windows

// AddVideoOutput adds an output window at the end.
type AddVideoOutput struct {
	Name string `json:"name"`
}

// VideoOutputFields are the properties of an output window that go into
// the history: nil = unchanged.
type VideoOutputFields struct {
	Name            *string `json:"name,omitempty"`
	Fit             *string `json:"fit,omitempty"`
	OpenOnLoad      *bool   `json:"open_on_load,omitempty"`
	Background      *string `json:"background,omitempty"`
	ClearBackground bool    `json:"clear_background,omitempty"`
	// Default framing: the individual fields start from the current one;
	// Framing replaces it entirely (undo), ClearFraming removes it.
	FramingX     *float64      `json:"framing_x,omitempty"`
	FramingY     *float64      `json:"framing_y,omitempty"`
	FramingZoom  *float64      `json:"framing_zoom,omitempty"`
	Framing      *show.Framing `json:"framing,omitempty"`
	ClearFraming bool          `json:"clear_framing,omitempty"`
	// MirrorOf makes it a mirror of another window; "" makes it
	// independent, with the original's fit, framing and background.
	MirrorOf *string `json:"mirror_of,omitempty"`
}

func (f VideoOutputFields) framingEdited() bool {
	return f.FramingX != nil || f.FramingY != nil || f.FramingZoom != nil || f.Framing != nil || f.ClearFraming
}

// UpdateVideoOutput edits an output window.
type UpdateVideoOutput struct {
	ID     string            `json:"id"`
	Fields VideoOutputFields `json:"fields"`
}

// DuplicateVideoOutput creates a mirror of window ID (of its
// original, if it is already a mirror), right after the original and its
// mirrors.
type DuplicateVideoOutput struct {
	ID string `json:"id"`
}

// RemoveVideoOutput deletes an output window; the cues that used it
// go to the first one, its mirrors become independent.
type RemoveVideoOutput struct {
	ID string `json:"id"`
}

// SetVideoOutputWindow saves the window state (screen, geometry,
// borders, fullscreen). It does not go into the history and works in show
// mode too, like the master volume: windows get arranged during the show.
type SetVideoOutputWindow struct {
	ID          string       `json:"id"`
	Screen      *show.Screen `json:"screen,omitempty"`
	ClearScreen bool         `json:"clear_screen,omitempty"`
	Geometry    *[4]int      `json:"geometry,omitempty"`
	Borderless  *bool        `json:"borderless,omitempty"`
	Fullscreen  *bool        `json:"fullscreen,omitempty"`
}

// --- undo/redo

// Undo undoes the last model edit.
type Undo struct{}

// Redo redoes the last undone edit.
type Redo struct{}

// --- playback

// ToggleCue starts a stopped cue or stops an active cue (toggle). On a
// cue already fading out it does a hard stop.
type ToggleCue struct {
	ID string `json:"id"`
}

// StopCue stops a cue with its fade.
type StopCue struct {
	ID      string `json:"id"`
	Preview bool   `json:"preview,omitempty"` // the phones voice
}

// CutCue stops a cue immediately.
type CutCue struct {
	ID      string `json:"id"`
	Preview bool   `json:"preview,omitempty"` // the phones voice
}

// Go starts the cue under the collection's playhead and moves the playhead
// to the next one. On an already active cue it restarts it.
type Go struct {
	CollectionID string `json:"collection_id"`
}

// SetPlayhead puts the playhead on a cue (empty = after the last).
type SetPlayhead struct {
	CollectionID string `json:"collection_id"`
	CueID        string `json:"cue_id"`
}

// MovePlayhead moves the playhead by Delta cues.
type MovePlayhead struct {
	CollectionID string `json:"collection_id"`
	Delta        int    `json:"delta"`
}

// SetSceneMode turns show mode (editing locked) on or off.
type SetSceneMode struct {
	On bool `json:"on"`
}

// PauseCue pauses an active cue, or resumes it if it is paused.
type PauseCue struct {
	ID      string `json:"id"`
	Preview bool   `json:"preview,omitempty"` // the phones voice
}

// PauseAll pauses all voices; if they are all already paused it resumes them.
type PauseAll struct{}

// StopAll stops all cues with the show's panic fade.
type StopAll struct{}

// CutAll stops all cues immediately.
type CutAll struct{}

// StopAudio stops, each with its own fade-out, the active cues without a visual
// (in the room and in phones): images and videos stay on air.
type StopAudio struct{}

// StopVisual stops, each with its own fade-out, the active cues with a visual
// (images, videos, images with audio), in the room and in phones.
type StopVisual struct{}

// SeekCue moves a playing cue to Position seconds from the start
// of the voice (i.e. from the start of the trim).
type SeekCue struct {
	ID       string  `json:"id"`
	Position float64 `json:"position"`
	Preview  bool    `json:"preview,omitempty"` // the phones voice
}

// StepSlideshow moves the playing slideshow ID by Delta images (−1 back, +1 forward)
// ("" = the last started) and pauses it; pause
// resumes the automatic advance from there (see specs/08-video.md#slideshow-m11f).
type StepSlideshow struct {
	ID    string `json:"id,omitempty"`
	Delta int    `json:"delta"`
}

// StartCue starts a cue without touching the playhead; if it is already active it
// restarts it like GO (OSC /cue/{n}/start).
type StartCue struct {
	ID string `json:"id"`
}

// TriggerCues is the press (or, with Release, the release) of the trigger of the
// cues IDs, each with its own trigger_mode. Cues that start together are
// a single launch (see specs/10-external-control.md#cue-triggers).
type TriggerCues struct {
	IDs     []string `json:"ids"`
	Release bool     `json:"release,omitempty"`
}

// TogglePreviewCue starts the cue in phones (preview) or, if it is already
// playing there, stops it (see specs/04-cues-and-playback.md#start-in-phones).
type TogglePreviewCue struct {
	ID string `json:"id"`
}

// --- audio

// SetMasterVolume sets the room master volume.
type SetMasterVolume struct {
	DB float64 `json:"db"`
}

// SetPreviewVolume sets the phones (preview) master volume.
type SetPreviewVolume struct {
	DB float64 `json:"db"`
}

// SetPreview turns the preview on or off on device Device ("" =
// system default). App setting.
type SetPreview struct {
	Enabled bool   `json:"enabled"`
	Device  string `json:"device"`
}

// SetPreviewRoom turns the room copy in phones on or off.
type SetPreviewRoom struct {
	On bool `json:"on"`
}

// SetOutputDevice chooses the room device ("" = default).
type SetOutputDevice struct {
	ID string `json:"id"`
}

// SetBufferFrames changes the audio buffer size (app setting).
type SetBufferFrames struct {
	Frames int `json:"frames"`
}

// SetTestTone turns the test tone on or off.
type SetTestTone struct {
	On bool `json:"on"`
}

func (NewShow) commandName() string                 { return "new_show" }
func (OpenShow) commandName() string                { return "open_show" }
func (SaveShow) commandName() string                { return "save_show" }
func (AddCollection) commandName() string           { return "add_collection" }
func (RenameCollection) commandName() string        { return "rename_collection" }
func (SetCollectionBackground) commandName() string { return "set_collection_background" }
func (RemoveCollection) commandName() string        { return "remove_collection" }
func (MoveCollection) commandName() string          { return "move_collection" }
func (AddFiles) commandName() string                { return "add_files" }
func (AddSlideshow) commandName() string            { return "add_slideshow" }
func (AddMIDICue) commandName() string              { return "add_midi_cue" }
func (TestMIDICue) commandName() string             { return "test_midi_cue" }
func (RemoveCues) commandName() string              { return "remove_cues" }
func (MoveCue) commandName() string                 { return "move_cue" }
func (MoveCues) commandName() string                { return "move_cues" }
func (UpdateCues) commandName() string              { return "update_cues" }
func (PasteCues) commandName() string               { return "paste_cues" }
func (SetCuePointHere) commandName() string         { return "set_cue_point_here" }
func (AuditionCue) commandName() string             { return "audition_cue" }
func (Undo) commandName() string                    { return "undo" }
func (Redo) commandName() string                    { return "redo" }
func (PauseCue) commandName() string                { return "pause_cue" }
func (PauseAll) commandName() string                { return "pause_all" }
func (Go) commandName() string                      { return "go" }
func (SetPlayhead) commandName() string             { return "set_playhead" }
func (MovePlayhead) commandName() string            { return "move_playhead" }
func (SetSceneMode) commandName() string            { return "set_scene_mode" }
func (ToggleCue) commandName() string               { return "toggle_cue" }
func (StopCue) commandName() string                 { return "stop_cue" }
func (CutCue) commandName() string                  { return "cut_cue" }
func (StopAll) commandName() string                 { return "stop_all" }
func (CutAll) commandName() string                  { return "cut_all" }
func (StopAudio) commandName() string               { return "stop_audio" }
func (StopVisual) commandName() string              { return "stop_visual" }
func (SeekCue) commandName() string                 { return "seek_cue" }
func (SetMasterVolume) commandName() string         { return "set_master_volume" }
func (SetPreviewVolume) commandName() string        { return "set_preview_volume" }
func (SetPreview) commandName() string              { return "set_preview" }
func (SetPreviewRoom) commandName() string          { return "set_preview_room" }
func (TogglePreviewCue) commandName() string        { return "toggle_preview_cue" }
func (SaveCompressorPreset) commandName() string    { return "save_compressor_preset" }
func (SaveEQPreset) commandName() string            { return "save_eq_preset" }
func (RemovePreset) commandName() string            { return "remove_preset" }
func (StepSlideshow) commandName() string           { return "step_slideshow" }
func (StartCue) commandName() string                { return "start_cue" }
func (TriggerCues) commandName() string             { return "trigger_cues" }
func (SetOutputDevice) commandName() string         { return "set_output_device" }
func (SetBufferFrames) commandName() string         { return "set_buffer_frames" }
func (SetTestTone) commandName() string             { return "set_test_tone" }
func (AnalyzeLoudness) commandName() string         { return "analyze_loudness" }
func (LevelCues) commandName() string               { return "level_cues" }
func (RelinkMissing) commandName() string           { return "relink_missing" }
func (AddVideoOutput) commandName() string          { return "add_video_output" }
func (UpdateVideoOutput) commandName() string {
	return "update_video_output"
}
func (RemoveVideoOutput) commandName() string    { return "remove_video_output" }
func (DuplicateVideoOutput) commandName() string { return "duplicate_video_output" }
func (SetVideoOutputWindow) commandName() string {
	return "set_video_output_window"
}
func (UpdateShowSettings) commandName() string {
	return "update_show_settings"
}
