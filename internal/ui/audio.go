package ui

import (
	"errors"
	"log/slog"
	"sync"

	"fyne.io/fyne/v2"

	"github.com/azzlabs/cue-blaster/internal/engine"
)

// Chiavi delle preferenze dell'applicazione.
const (
	prefDeviceID = "audio.device_id"
	prefMasterDB = "audio.master_db"
	prefBuffer   = "audio.buffer_frames"
)

// defaultBuffer: 512 frame (≈ 11 ms a 48 kHz). Vedi la nota M0 in
// specs/01-architettura.md#requisiti-non-funzionali.
const defaultBuffer = 512

const (
	toneFreq    = 440
	toneLevelDB = -18
)

// Audio gestisce l'uscita principale per l'interfaccia: apertura del
// dispositivo, cambio a caldo, tono di prova, volume master.
//
// M0: vive nella UI. Da M2 questi comandi passano dal nucleo a comandi
// (internal/core, vedi specs/01-architettura.md#nucleo-a-comandi).
type Audio struct {
	sys   *engine.System
	prefs fyne.Preferences

	mu       sync.Mutex
	out      *engine.Output
	deviceID string
	tone     *engine.Tone
	toneOn   bool
	closing  bool

	// OnDeviceLost viene chiamato (fuori dal thread della UI) quando il
	// dispositivo scompare; name è il nome del dispositivo perso.
	OnDeviceLost func(name string)
}

// NewAudio inizializza il sistema audio.
func NewAudio(prefs fyne.Preferences) (*Audio, error) {
	sys, err := engine.NewSystem()
	if err != nil {
		return nil, err
	}
	return &Audio{sys: sys, prefs: prefs}, nil
}

// Start apre il dispositivo salvato nelle preferenze, o il predefinito se non
// esiste più.
func (a *Audio) Start() error {
	id := a.prefs.String(prefDeviceID)
	err := a.SelectDevice(id)
	if errors.Is(err, engine.ErrNoDevice) {
		slog.Warn("dispositivo salvato non trovato, uso il predefinito", "id", id)
		return a.SelectDevice("")
	}
	return err
}

// Devices elenca i dispositivi di uscita.
func (a *Audio) Devices() ([]engine.DeviceInfo, error) { return a.sys.PlaybackDevices() }

// DeviceID restituisce l'id del dispositivo scelto ("" = predefinito).
func (a *Audio) DeviceID() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.deviceID
}

// SelectDevice (ri)apre l'uscita sul dispositivo indicato ("" = predefinito).
func (a *Audio) SelectDevice(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.closeOutputLocked()
	out, err := a.sys.OpenOutput(engine.OutputConfig{
		DeviceID:     id,
		BufferFrames: a.BufferFrames(),
	})
	if err != nil {
		return err
	}
	a.out, a.deviceID = out, id
	a.prefs.SetString(prefDeviceID, id)

	a.tone = engine.NewTone(toneFreq, toneLevelDB, out.SampleRate())
	a.tone.SetEnabled(a.toneOn)
	out.Bus().SetRenderer(a.tone)
	out.Bus().SetMasterDB(a.prefs.FloatWithFallback(prefMasterDB, 0))

	go a.watch(out)
	slog.Info("uscita audio aperta", "device", out.Name(), "rate", out.SampleRate(), "buffer", out.BufferFrames())
	return nil
}

func (a *Audio) watch(out *engine.Output) {
	<-out.Stopped()
	a.mu.Lock()
	lost := !a.closing && a.out == out
	a.mu.Unlock()
	if lost && a.OnDeviceLost != nil {
		a.OnDeviceLost(out.Name())
	}
}

func (a *Audio) closeOutputLocked() {
	if a.out == nil {
		return
	}
	a.closing = true
	a.out.Close()
	a.out = nil
	a.closing = false
}

// BufferSizes sono le dimensioni del buffer proposte nel menu.
var BufferSizes = []int{128, 256, 512, 1024, 2048}

// BufferFrames restituisce la dimensione del buffer salvata.
func (a *Audio) BufferFrames() int { return a.prefs.IntWithFallback(prefBuffer, defaultBuffer) }

// SetBufferFrames salva la dimensione del buffer e riapre l'uscita.
func (a *Audio) SetBufferFrames(n int) error {
	a.prefs.SetInt(prefBuffer, n)
	return a.SelectDevice(a.DeviceID())
}

// SetTestTone accende o spegne il tono di prova.
func (a *Audio) SetTestTone(on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.toneOn = on
	if a.tone != nil {
		a.tone.SetEnabled(on)
	}
}

// TestTone indica se il tono di prova è acceso.
func (a *Audio) TestTone() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.toneOn
}

// SetMasterDB imposta e salva il volume master della sala.
func (a *Audio) SetMasterDB(db float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.prefs.SetFloat(prefMasterDB, db)
	if a.out != nil {
		a.out.Bus().SetMasterDB(db)
	}
}

// MasterDB restituisce il volume master salvato.
func (a *Audio) MasterDB() float64 { return a.prefs.FloatWithFallback(prefMasterDB, 0) }

// TakePeak restituisce il picco dell'uscita dall'ultima lettura.
func (a *Audio) TakePeak() float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.out == nil {
		return 0
	}
	return a.out.Bus().TakePeak()
}

// Status restituisce nome, frequenza e buffer dell'uscita aperta.
func (a *Audio) Status() (name string, rate, buffer int, ok bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.out == nil {
		return "", 0, 0, false
	}
	return a.out.Name(), a.out.SampleRate(), a.out.BufferFrames(), true
}

// Stats restituisce le statistiche del driver dell'uscita aperta.
func (a *Audio) Stats() (engine.Stats, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.out == nil {
		return engine.Stats{}, false
	}
	return a.out.Stats(), true
}

// Close chiude uscita e sistema audio.
func (a *Audio) Close() {
	a.mu.Lock()
	a.closeOutputLocked()
	a.mu.Unlock()
	a.sys.Close()
}
