package core

// Comandi del nucleo (vedi specs/01-architettura.md#nucleo-a-comandi). Sono
// struct serializzabili: in v2 arrivano anche dalla rete.

// Command è un'azione eseguibile dal nucleo.
type Command interface{ commandName() string }

// --- show

// NewShow sostituisce lo show con uno vuoto.
type NewShow struct {
	Name            string `json:"name"`
	FirstCollection string `json:"first_collection"`
}

// OpenShow apre uno show da file.
type OpenShow struct {
	Path string `json:"path"`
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

// RemoveCues elimina delle cue (quelle attive vengono fermate subito).
type RemoveCues struct {
	IDs []string `json:"ids"`
}

// MoveCue sposta una cue di Delta posizioni nella sua collezione.
type MoveCue struct {
	ID    string `json:"id"`
	Delta int    `json:"delta"`
}

// --- riproduzione

// ToggleCue avvia una cue ferma o ferma una cue attiva (interruttore). Su una
// cue già in dissolvenza di uscita fa uno stop secco.
type ToggleCue struct {
	ID string `json:"id"`
}

// StopCue ferma una cue con la sua dissolvenza.
type StopCue struct {
	ID string `json:"id"`
}

// CutCue ferma subito una cue.
type CutCue struct {
	ID string `json:"id"`
}

// StopAll ferma tutte le cue con la dissolvenza di panico dello show.
type StopAll struct{}

// CutAll ferma subito tutte le cue.
type CutAll struct{}

// --- audio

// SetMasterVolume imposta il volume master della sala.
type SetMasterVolume struct {
	DB float64 `json:"db"`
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

func (NewShow) commandName() string          { return "new_show" }
func (OpenShow) commandName() string         { return "open_show" }
func (SaveShow) commandName() string         { return "save_show" }
func (AddCollection) commandName() string    { return "add_collection" }
func (RenameCollection) commandName() string { return "rename_collection" }
func (RemoveCollection) commandName() string { return "remove_collection" }
func (MoveCollection) commandName() string   { return "move_collection" }
func (AddFiles) commandName() string         { return "add_files" }
func (RemoveCues) commandName() string       { return "remove_cues" }
func (MoveCue) commandName() string          { return "move_cue" }
func (ToggleCue) commandName() string        { return "toggle_cue" }
func (StopCue) commandName() string          { return "stop_cue" }
func (CutCue) commandName() string           { return "cut_cue" }
func (StopAll) commandName() string          { return "stop_all" }
func (CutAll) commandName() string           { return "cut_all" }
func (SetMasterVolume) commandName() string  { return "set_master_volume" }
func (SetOutputDevice) commandName() string  { return "set_output_device" }
func (SetBufferFrames) commandName() string  { return "set_buffer_frames" }
func (SetTestTone) commandName() string      { return "set_test_tone" }
