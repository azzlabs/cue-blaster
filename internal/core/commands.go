package core

import "github.com/azzlabs/cue-blaster/internal/show"

// Comandi del nucleo (vedi specs/01-architettura.md#nucleo-a-comandi). Sono
// struct serializzabili: in v2 arrivano anche dalla rete.

// Command è un'azione eseguibile dal nucleo.
type Command interface{ commandName() string }

// --- show

// NewShow sostituisce lo show con uno vuoto.
type NewShow struct {
	Name            string `json:"name"`
	FirstCollection string `json:"first_collection"`
	// LoudnessTargetLUFS è il target di livellamento (0 = −16 LUFS).
	LoudnessTargetLUFS float64 `json:"loudness_target_lufs,omitempty"`
}

// ShowSettingsFields sono le impostazioni dello show modificabili: nil = non cambia.
type ShowSettingsFields struct {
	LoudnessTargetLUFS *float64 `json:"loudness_target_lufs,omitempty"`
	PanicFade          *float64 `json:"panic_fade,omitempty"`
	DefaultFadeIn      *float64 `json:"default_fade_in,omitempty"`
	DefaultFadeOut     *float64 `json:"default_fade_out,omitempty"`
	Limiter            *bool    `json:"limiter,omitempty"`         // limiter master della sala
	PreviewLimiter     *bool    `json:"preview_limiter,omitempty"` // limiter della cuffia
}

// UpdateShowSettings modifica le impostazioni dello show. Cambiare il target
// non rilivella le cue: lo fa chi lo chiede con LevelCues.
type UpdateShowSettings struct {
	Fields ShowSettingsFields `json:"fields"`
}

// OpenShow apre uno show da file. Con Recover apre invece il salvataggio di
// recupero di Path (Path vuoto = quello dello show senza titolo), che resta
// da salvare; senza Recover l'eventuale salvataggio di recupero di Path viene
// scartato.
type OpenShow struct {
	Path    string `json:"path"`
	Recover bool   `json:"recover"`
}

// SaveShow salva lo show. Path vuoto = percorso corrente (ErrNoPath se non c'è).
type SaveShow struct {
	Path string `json:"path"`
}

// --- collezioni

// AddCollection aggiunge una collezione in fondo.
type AddCollection struct {
	Name string `json:"name"`
}

// SetCollectionBackground imposta lo sfondo di una collezione: File
// (immagine o video; "" lo toglie) e finestra di uscita (Output nil = la
// prima).
type SetCollectionBackground struct {
	ID     string  `json:"id"`
	File   string  `json:"file"`
	Output *string `json:"output,omitempty"`
}

// RenameCollection rinomina una collezione.
type RenameCollection struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RemoveCollection elimina una collezione (le sue cue attive vengono fermate).
type RemoveCollection struct {
	ID string `json:"id"`
}

// MoveCollection sposta una collezione di Delta posizioni.
type MoveCollection struct {
	ID    string `json:"id"`
	Delta int    `json:"delta"`
}

// --- cue

// AddFiles aggiunge file (o il contenuto di cartelle) a una collezione, dopo
// la cue AfterCueID (vuoto = in fondo).
type AddFiles struct {
	CollectionID string   `json:"collection_id"`
	AfterCueID   string   `json:"after_cue_id"`
	Paths        []string `json:"paths"`
}

// AddSlideshow aggiunge una cue slideshow sulla cartella Folder (vedi
// specs/08-video.md#slideshow-m11f), dopo la cue AfterCueID (vuoto = in fondo).
type AddSlideshow struct {
	CollectionID string `json:"collection_id"`
	AfterCueID   string `json:"after_cue_id"`
	Folder       string `json:"folder"`
}

// AddMIDICue aggiunge una cue MIDI con il messaggio predefinito (vedi
// specs/10-controllo-esterno.md#cue-midi-m11g), dopo AfterCueID (vuoto = in fondo).
type AddMIDICue struct {
	CollectionID string `json:"collection_id"`
	AfterCueID   string `json:"after_cue_id"`
}

// TestMIDICue manda il messaggio di una cue MIDI senza avviarla (Prova).
type TestMIDICue struct {
	ID string `json:"id"`
}

// RemoveCues elimina delle cue (quelle attive vengono fermate subito).
type RemoveCues struct {
	IDs []string `json:"ids"`
}

// MoveCue sposta una cue di Delta posizioni nella sua collezione.
type MoveCue struct {
	ID    string `json:"id"`
	Delta int    `json:"delta"`
}

// MoveCues sposta un gruppo di cue della stessa collezione di Delta posizioni,
// mantenendone l'ordine. Se una cue arriva al bordo il gruppo si ferma.
type MoveCues struct {
	IDs   []string `json:"ids"`
	Delta int      `json:"delta"`
}

// CueFields sono i campi modificabili di una cue: nil = non cambia.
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
	End           *float64 `json:"end,omitempty"` // 0 = fine del file
	Follow        *string  `json:"follow,omitempty"`
	FollowOverlap *float64 `json:"follow_overlap,omitempty"`
	FollowDelay   *float64 `json:"follow_delay,omitempty"`
	// Esclusività (vedi show.Cue).
	StopOthers       *bool `json:"stop_others,omitempty"`
	StopOnOtherStart *bool `json:"stop_on_other_start,omitempty"`
	// Trigger MIDI (M11): MIDITrigger lo imposta, ClearTrigger lo toglie.
	MIDITrigger  *show.MIDITrigger `json:"midi_trigger,omitempty"`
	ClearTrigger bool              `json:"clear_trigger,omitempty"`
	TriggerMode  *string           `json:"trigger_mode,omitempty"`
	// LevelGainDB imposta il guadagno di livellamento; ClearLevelGain lo
	// toglie (la cue torna "non livellata").
	LevelGainDB    *float64 `json:"level_gain_db,omitempty"`
	ClearLevelGain bool     `json:"clear_level_gain,omitempty"`
	// Compressore: i singoli parametri creano il compressore (con i valori
	// di DefaultCompressor) se la cue non ce l'ha. Compressor lo sostituisce
	// intero; ClearCompressor lo toglie.
	CompEnabled     *bool            `json:"comp_enabled,omitempty"`
	CompThresholdDB *float64         `json:"comp_threshold_db,omitempty"`
	CompRatio       *float64         `json:"comp_ratio,omitempty"`
	CompAttackMS    *float64         `json:"comp_attack_ms,omitempty"`
	CompReleaseMS   *float64         `json:"comp_release_ms,omitempty"`
	CompKneeDB      *float64         `json:"comp_knee_db,omitempty"`
	CompMakeupDB    *float64         `json:"comp_makeup_db,omitempty"`
	Compressor      *show.Compressor `json:"compressor,omitempty"`
	ClearCompressor bool             `json:"clear_compressor,omitempty"`
	// EQ grafico: EQBand + EQBandDB cambiano una banda (creando l'EQ piatto e
	// acceso se la cue non ce l'ha), EQ lo sostituisce intero, ClearEQ lo toglie.
	EQEnabled *bool    `json:"eq_enabled,omitempty"`
	EQBand    *int     `json:"eq_band,omitempty"`
	EQBandDB  *float64 `json:"eq_band_db,omitempty"`
	EQ        *show.EQ `json:"eq,omitempty"`
	ClearEQ   bool     `json:"clear_eq,omitempty"`
	// Loudness misurato attraverso l'elaborazione (dal livellamento).
	ProcessedLoudness      *show.ProcessedLoudness `json:"processed_loudness,omitempty"`
	ClearProcessedLoudness bool                    `json:"clear_processed_loudness,omitempty"`
	// Visivo (vedi specs/08-video.md). VisualFile su una cue senza visivo lo
	// aggiunge (cue immagine + audio); ClearVisual lo toglie. AudioFile ""
	// toglie l'audio a una cue che ha un visivo.
	VisualFile         *string      `json:"visual_file,omitempty"`
	ClearVisual        bool         `json:"clear_visual,omitempty"`
	VisualOutput       *string      `json:"visual_output,omitempty"` // "" = la prima finestra
	VisualFit          *string      `json:"visual_fit,omitempty"`    // "" = quello della finestra
	ImageDuration      *float64     `json:"image_duration,omitempty"`
	Visual             *show.Visual `json:"visual,omitempty"`               // sostituisce il visivo intero (annulla)
	ClearImageDuration bool         `json:"clear_image_duration,omitempty"` // finché non viene fermata
	UseVideoAudio      *bool        `json:"use_video_audio,omitempty"`      // video: usa l'audio del video
	// Inquadratura (vedi show.Framing): un campo su una cue senza inquadratura
	// propria la crea partendo da quella effettiva (della finestra);
	// ClearFraming torna a quella della finestra.
	VisualX      *float64 `json:"visual_x,omitempty"`
	VisualY      *float64 `json:"visual_y,omitempty"`
	VisualZoom   *float64 `json:"visual_zoom,omitempty"`
	ClearFraming bool     `json:"clear_framing,omitempty"`
	// Brightness è la luminosità massima del visivo (0…1).
	Brightness *float64 `json:"brightness,omitempty"`
	// Slideshow (M11f): SlideshowFolder rende il visivo uno slideshow della
	// cartella (o ne cambia la cartella); gli altri ne cambiano i tempi.
	SlideshowFolder *string  `json:"slideshow_folder,omitempty"`
	SlideDuration   *float64 `json:"slide_duration,omitempty"`
	SlideCrossfade  *float64 `json:"slide_crossfade,omitempty"`
	SlideLoop       *bool    `json:"slide_loop,omitempty"`
	// Cue MIDI (M11g): i campi del messaggio; MIDIOut lo sostituisce intero
	// (annulla), ClearMIDINoteOff toglie il Note Off.
	MIDIType         *string       `json:"midi_type,omitempty"`
	MIDIChannel      *int          `json:"midi_channel,omitempty"`
	MIDINumber       *int          `json:"midi_number,omitempty"`
	MIDIValue        *int          `json:"midi_value,omitempty"`
	MIDINoteOffAfter *float64      `json:"midi_note_off_after,omitempty"`
	ClearMIDINoteOff bool          `json:"clear_midi_note_off,omitempty"`
	MIDIOut          *show.MIDIOut `json:"midi_out,omitempty"`
}

// UpdateCues modifica gli stessi campi su una o più cue. Le modifiche
// ravvicinate agli stessi campi delle stesse cue (cursori, digitazione) si
// annullano in un solo passo.
type UpdateCues struct {
	IDs    []string  `json:"ids"`
	Fields CueFields `json:"fields"`
}

// PasteCues inserisce copie di cue in una collezione, dopo AfterCueID (vuoto =
// in fondo). Gli ID delle cue vanno generati da chi incolla; se uno è già in
// uso il nucleo ne assegna uno nuovo. I numeri già usati nella collezione
// vengono sostituiti dal primo libero.
type PasteCues struct {
	CollectionID string     `json:"collection_id"`
	AfterCueID   string     `json:"after_cue_id"`
	Cues         []show.Cue `json:"cues"`
}

// SetCuePointHere imposta l'inizio (o la fine, End) della cue alla posizione
// corrente della sua voce (taglio rapido in ascolto, tasti I/O).
type SetCuePointHere struct {
	ID  string `json:"id"`
	End bool   `json:"end"`
}

// AuditionCue fa ascoltare i primi (o, con End, gli ultimi) secondi della cue
// tra inizio e fine.
type AuditionCue struct {
	ID  string `json:"id"`
	End bool   `json:"end"`
}

// --- preset dello show

// SaveCompressorPreset salva nello show un compressore con un nome (se il
// nome esiste già lo sostituisce).
type SaveCompressorPreset struct {
	Name       string          `json:"name"`
	Compressor show.Compressor `json:"compressor"`
}

// SaveEQPreset salva nello show un EQ con un nome (se il nome esiste già lo
// sostituisce).
type SaveEQPreset struct {
	Name string  `json:"name"`
	EQ   show.EQ `json:"eq"`
}

// RemovePreset toglie dallo show un preset di compressore (EQ false) o di EQ.
type RemovePreset struct {
	Name string `json:"name"`
	EQ   bool   `json:"eq"`
}

// --- loudness

// AnalyzeLoudness mette in coda la misura del loudness delle cue (in
// background, vedi EvAnalysis). Senza Force salta quelle con una misura valida.
type AnalyzeLoudness struct {
	IDs   []string `json:"ids"`
	Force bool     `json:"force"`
}

// LevelCues livella le cue al target dello show. Quelle senza misura valida
// vengono prima analizzate: il livellamento si applica, in un solo passo di
// annulla, quando le misure sono pronte (il risultato arriva come EvInfo o
// EvWarning).
type LevelCues struct {
	IDs []string `json:"ids"`
}

// RelinkMissing cerca nella cartella Folder (e nelle sottocartelle) i file
// delle cue che non si trovano più, per nome, e li ricollega in un solo
// passo di annulla. Il risultato arriva come EvInfo o EvWarning.
type RelinkMissing struct {
	Folder string `json:"folder"`
}

// --- finestre di uscita video

// AddVideoOutput aggiunge una finestra di uscita in fondo.
type AddVideoOutput struct {
	Name string `json:"name"`
}

// VideoOutputFields sono le proprietà di una finestra di uscita che entrano
// nella cronologia: nil = non cambia.
type VideoOutputFields struct {
	Name            *string `json:"name,omitempty"`
	Fit             *string `json:"fit,omitempty"`
	OpenOnLoad      *bool   `json:"open_on_load,omitempty"`
	Background      *string `json:"background,omitempty"`
	ClearBackground bool    `json:"clear_background,omitempty"`
	// Inquadratura predefinita: i singoli campi partono da quella attuale;
	// Framing la sostituisce intera (annulla), ClearFraming la toglie.
	FramingX     *float64      `json:"framing_x,omitempty"`
	FramingY     *float64      `json:"framing_y,omitempty"`
	FramingZoom  *float64      `json:"framing_zoom,omitempty"`
	Framing      *show.Framing `json:"framing,omitempty"`
	ClearFraming bool          `json:"clear_framing,omitempty"`
	// MirrorOf la rende specchio di un'altra finestra; "" la rende
	// indipendente, con adattamento, inquadratura e sfondo dell'originale.
	MirrorOf *string `json:"mirror_of,omitempty"`
}

func (f VideoOutputFields) framingEdited() bool {
	return f.FramingX != nil || f.FramingY != nil || f.FramingZoom != nil || f.Framing != nil || f.ClearFraming
}

// UpdateVideoOutput modifica una finestra di uscita.
type UpdateVideoOutput struct {
	ID     string            `json:"id"`
	Fields VideoOutputFields `json:"fields"`
}

// DuplicateVideoOutput crea uno specchio della finestra ID (del suo
// originale, se è già uno specchio), subito dopo l'originale e i suoi
// specchi.
type DuplicateVideoOutput struct {
	ID string `json:"id"`
}

// RemoveVideoOutput elimina una finestra di uscita; le cue che la usavano
// vanno sulla prima, i suoi specchi diventano indipendenti.
type RemoveVideoOutput struct {
	ID string `json:"id"`
}

// SetVideoOutputWindow salva lo stato della finestra (schermo, geometria,
// bordi, tutto schermo). Non entra nella cronologia e vale anche in modalità
// scena, come il volume master: le finestre si sistemano durante lo show.
type SetVideoOutputWindow struct {
	ID          string       `json:"id"`
	Screen      *show.Screen `json:"screen,omitempty"`
	ClearScreen bool         `json:"clear_screen,omitempty"`
	Geometry    *[4]int      `json:"geometry,omitempty"`
	Borderless  *bool        `json:"borderless,omitempty"`
	Fullscreen  *bool        `json:"fullscreen,omitempty"`
}

// --- annulla/ripeti

// Undo annulla l'ultima modifica al modello.
type Undo struct{}

// Redo ripete l'ultima modifica annullata.
type Redo struct{}

// --- riproduzione

// ToggleCue avvia una cue ferma o ferma una cue attiva (interruttore). Su una
// cue già in dissolvenza di uscita fa uno stop secco.
type ToggleCue struct {
	ID string `json:"id"`
}

// StopCue ferma una cue con la sua dissolvenza.
type StopCue struct {
	ID      string `json:"id"`
	Preview bool   `json:"preview,omitempty"` // la voce in cuffia
}

// CutCue ferma subito una cue.
type CutCue struct {
	ID      string `json:"id"`
	Preview bool   `json:"preview,omitempty"` // la voce in cuffia
}

// Go avvia la cue sotto il playhead della collezione e sposta il playhead
// sulla successiva. Su una cue già attiva la riavvia.
type Go struct {
	CollectionID string `json:"collection_id"`
}

// SetPlayhead mette il playhead su una cue (vuoto = dopo l'ultima).
type SetPlayhead struct {
	CollectionID string `json:"collection_id"`
	CueID        string `json:"cue_id"`
}

// MovePlayhead sposta il playhead di Delta cue.
type MovePlayhead struct {
	CollectionID string `json:"collection_id"`
	Delta        int    `json:"delta"`
}

// SetSceneMode attiva o disattiva la modalità scena (modifiche bloccate).
type SetSceneMode struct {
	On bool `json:"on"`
}

// PauseCue mette in pausa una cue attiva, o la riprende se è in pausa.
type PauseCue struct {
	ID      string `json:"id"`
	Preview bool   `json:"preview,omitempty"` // la voce in cuffia
}

// PauseAll mette in pausa tutte le voci; se sono già tutte in pausa le riprende.
type PauseAll struct{}

// StopAll ferma tutte le cue con la dissolvenza di panico dello show.
type StopAll struct{}

// CutAll ferma subito tutte le cue.
type CutAll struct{}

// StopAudio ferma, ognuna con il suo fade-out, le cue attive senza visivo
// (in sala e in cuffia): immagini e video restano in onda.
type StopAudio struct{}

// StopVisual ferma, ognuna con il suo fade-out, le cue attive con un visivo
// (immagini, video, immagini con audio), in sala e in cuffia.
type StopVisual struct{}

// SeekCue sposta una cue in riproduzione a Position secondi dall'inizio
// della voce (cioè dall'inizio del taglio).
type SeekCue struct {
	ID       string  `json:"id"`
	Position float64 `json:"position"`
	Preview  bool    `json:"preview,omitempty"` // la voce in cuffia
}

// StepSlideshow passa di Delta immagini (−1 indietro, +1 avanti) lo slideshow
// ID in riproduzione ("" = l'ultimo avviato) e lo mette in pausa; la pausa
// riprende lo scorrimento automatico da lì (vedi specs/08-video.md#slideshow-m11f).
type StepSlideshow struct {
	ID    string `json:"id,omitempty"`
	Delta int    `json:"delta"`
}

// StartCue avvia una cue senza toccare il playhead; se è già attiva la
// riavvia come il GO (OSC /cue/{n}/start).
type StartCue struct {
	ID string `json:"id"`
}

// TriggerCues è la pressione (o, con Release, il rilascio) del trigger delle
// cue IDs, ognuna con il suo trigger_mode. Le cue che partono insieme sono
// un solo lancio (vedi specs/10-controllo-esterno.md#trigger-delle-cue).
type TriggerCues struct {
	IDs     []string `json:"ids"`
	Release bool     `json:"release,omitempty"`
}

// TogglePreviewCue avvia la cue in cuffia (preascolto) o, se ci sta già
// suonando, la ferma (vedi specs/04-cue-riproduzione.md#avvio-in-cuffia).
type TogglePreviewCue struct {
	ID string `json:"id"`
}

// --- audio

// SetMasterVolume imposta il volume master della sala.
type SetMasterVolume struct {
	DB float64 `json:"db"`
}

// SetPreviewVolume imposta il volume master della cuffia (preascolto).
type SetPreviewVolume struct {
	DB float64 `json:"db"`
}

// SetPreview accende o spegne il preascolto sul dispositivo Device ("" =
// predefinito di sistema). Impostazione dell'app.
type SetPreview struct {
	Enabled bool   `json:"enabled"`
	Device  string `json:"device"`
}

// SetPreviewRoom accende o spegne la copia della sala in cuffia.
type SetPreviewRoom struct {
	On bool `json:"on"`
}

// SetOutputDevice sceglie il dispositivo della sala ("" = predefinito).
type SetOutputDevice struct {
	ID string `json:"id"`
}

// SetBufferFrames cambia la dimensione del buffer audio (impostazione dell'app).
type SetBufferFrames struct {
	Frames int `json:"frames"`
}

// SetTestTone accende o spegne il tono di prova.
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
