package core

import (
	"errors"
	"log/slog"
	"sync"

	"github.com/azzlabs/cue-blaster/internal/dsp"
	"github.com/azzlabs/cue-blaster/internal/engine"
)

// Mixer è la parte del motore audio usata dal nucleo (*engine.Engine la
// implementa; i test usano un mixer finto).
type Mixer interface {
	SampleRate() int
	PrepareFile(path string, start, end float64) (*engine.Clip, error)
	PrepareSilence(seconds float64) (*engine.Clip, error)
	Start(c *engine.Clip, p engine.VoiceParams) (engine.VoiceID, error)
	Stop(id engine.VoiceID, fade float64)
	Cut(id engine.VoiceID)
	Pause(id engine.VoiceID)
	Resume(id engine.VoiceID)
	SetGain(id engine.VoiceID, db float64)
	SetCompressor(id engine.VoiceID, p *dsp.CompParams)
	SetEQ(id engine.VoiceID, g *dsp.EQGains)
	SetLoop(id engine.VoiceID, on bool)
	StopAll(fade float64)
	CutAll()
	Seek(id engine.VoiceID, seconds float64) error
	Voices() []engine.VoiceStatus
	Peek() []engine.VoiceStatus
	Events() <-chan engine.Event
}

// Audio è l'uscita audio vista dal nucleo.
type Audio interface {
	Mixer() Mixer
	SetMixerListener(func(Mixer))
	SetMasterDB(db float64)
	SetLimiter(on bool)
	SelectDevice(id string) error
	DeviceID() string
	SetBufferFrames(n int) error
	BufferFrames() int
	SetTestTone(on bool)
	TestTone() bool
}

// Prefs è il sottoinsieme di fyne.Preferences usato dall'audio.
type Prefs interface {
	String(key string) string
	SetString(key, value string)
	IntWithFallback(key string, fallback int) int
	SetInt(key string, value int)
}

const (
	prefDeviceID = "audio.device_id"
	prefBuffer   = "audio.buffer_frames"
)

// DefaultBuffer: 1024 frame (≈ 21 ms a 48 kHz), vedi specs/01-architecture.md#non-functional-requirements.
const DefaultBuffer = 1024

// BufferSizes sono le dimensioni del buffer proposte nel menu.
var BufferSizes = []int{128, 256, 512, 1024, 2048}

const (
	toneFreq    = 440
	toneLevelDB = -18
)

// AudioOutput gestisce l'uscita principale: dispositivo, motore multi-voce,
// tono di prova e volume master.
type AudioOutput struct {
	sys   *engine.System
	prefs Prefs

	mu       sync.Mutex
	out      *engine.Output
	eng      *engine.Engine
	mix      *mixRenderer
	deviceID string
	toneOn   bool
	masterDB float64
	limiter  bool
	closing  bool
	listener func(Mixer)
	tap      *engine.Tap // presa sul mix della sala (sala in cuffia)

	// OnDeviceLost viene chiamato (da un'altra goroutine) quando il
	// dispositivo scompare.
	OnDeviceLost func(name string)
}

// NewAudioOutput inizializza il sistema audio (senza aprire dispositivi).
func NewAudioOutput(prefs Prefs) (*AudioOutput, error) {
	sys, err := engine.NewSystem()
	if err != nil {
		return nil, err
	}
	return &AudioOutput{sys: sys, prefs: prefs, limiter: true}, nil
}

// Start apre il dispositivo salvato nelle preferenze, o il predefinito.
func (a *AudioOutput) Start() error {
	id := a.prefs.String(prefDeviceID)
	err := a.SelectDevice(id)
	if errors.Is(err, engine.ErrNoDevice) {
		slog.Warn("dispositivo salvato non trovato, uso il predefinito", "id", id)
		return a.SelectDevice("")
	}
	return err
}

// Mixer restituisce il motore corrente (nil prima di Start).
func (a *AudioOutput) Mixer() Mixer {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.eng == nil {
		return nil
	}
	return a.eng
}

// SetMixerListener registra chi deve sapere quando il motore viene sostituito
// (cambio di dispositivo con frequenza diversa).
func (a *AudioOutput) SetMixerListener(f func(Mixer)) {
	a.mu.Lock()
	a.listener = f
	a.mu.Unlock()
}

// Devices elenca i dispositivi di uscita.
func (a *AudioOutput) Devices() ([]engine.DeviceInfo, error) { return a.sys.PlaybackDevices() }

// DeviceID restituisce l'id del dispositivo scelto ("" = predefinito).
func (a *AudioOutput) DeviceID() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.deviceID
}

// SelectDevice (ri)apre l'uscita. Se la frequenza cambia, il motore viene
// sostituito (le voci attive si fermano) e il listener avvisato.
func (a *AudioOutput) SelectDevice(id string) error {
	a.mu.Lock()
	a.closeOutputLocked()
	out, err := a.sys.OpenOutput(engine.OutputConfig{DeviceID: id, BufferFrames: a.BufferFrames()})
	if err != nil {
		a.mu.Unlock()
		return err
	}
	a.out, a.deviceID = out, id
	a.prefs.SetString(prefDeviceID, id)

	var old *engine.Engine
	replaced := false
	if a.eng == nil || a.eng.SampleRate() != out.SampleRate() {
		old = a.eng
		a.eng = engine.New(out.SampleRate())
		replaced = true
	}
	tone := engine.NewTone(toneFreq, toneLevelDB, out.SampleRate())
	tone.SetEnabled(a.toneOn)
	a.mix = newMixRenderer(a.eng, tone)
	out.Bus().SetRenderer(a.mix)
	out.Bus().SetMasterDB(a.masterDB)
	out.Bus().SetLimiter(a.limiter)
	out.Bus().SetTap(a.tap)
	listener, eng := a.listener, a.eng
	go a.watch(out)
	a.mu.Unlock()

	slog.Info("uscita audio aperta", "device", out.Name(), "rate", out.SampleRate(), "buffer", out.BufferFrames(),
		"interno", out.Internal())
	if replaced {
		if old != nil {
			old.CutAll()
			old.Close()
		}
		if listener != nil {
			listener(eng)
		}
	}
	return nil
}

func (a *AudioOutput) watch(out *engine.Output) {
	<-out.Stopped()
	a.mu.Lock()
	lost := !a.closing && a.out == out
	cb := a.OnDeviceLost
	a.mu.Unlock()
	if lost && cb != nil {
		cb(out.Name())
	}
}

func (a *AudioOutput) closeOutputLocked() {
	if a.out == nil {
		return
	}
	a.closing = true
	a.out.Close()
	a.out = nil
	a.closing = false
}

// BufferFrames restituisce la dimensione del buffer salvata.
func (a *AudioOutput) BufferFrames() int { return a.prefs.IntWithFallback(prefBuffer, DefaultBuffer) }

// SetBufferFrames salva la dimensione del buffer e riapre l'uscita.
func (a *AudioOutput) SetBufferFrames(n int) error {
	a.prefs.SetInt(prefBuffer, n)
	return a.SelectDevice(a.DeviceID())
}

// SetTestTone accende o spegne il tono di prova.
func (a *AudioOutput) SetTestTone(on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.toneOn = on
	if a.mix != nil {
		a.mix.tone.SetEnabled(on)
	}
}

// TestTone indica se il tono di prova è acceso.
func (a *AudioOutput) TestTone() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.toneOn
}

// setTap collega una presa al mix della sala (nil = la scollega); resta
// collegata anche cambiando dispositivo.
func (a *AudioOutput) setTap(t *engine.Tap) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tap = t
	if a.out != nil {
		a.out.Bus().SetTap(t)
	}
}

// SetMasterDB imposta il volume master della sala.
func (a *AudioOutput) SetMasterDB(db float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.masterDB = db
	if a.out != nil {
		a.out.Bus().SetMasterDB(db)
	}
}

// SetLimiter accende o spegne il limiter master della sala.
func (a *AudioOutput) SetLimiter(on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.limiter = on
	if a.out != nil {
		a.out.Bus().SetLimiter(on)
	}
}

// TakeLimiterReduction restituisce la riduzione massima del limiter (dB)
// dall'ultima lettura.
func (a *AudioOutput) TakeLimiterReduction() float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.out == nil {
		return 0
	}
	return a.out.Bus().TakeLimiterReduction()
}

// TakePeak restituisce il picco dell'uscita dall'ultima lettura.
func (a *AudioOutput) TakePeak() float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.out == nil {
		return 0
	}
	return a.out.Bus().TakePeak()
}

// Status restituisce nome, frequenza e buffer dell'uscita aperta.
func (a *AudioOutput) Status() (name string, rate, buffer int, ok bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.out == nil {
		return "", 0, 0, false
	}
	return a.out.Name(), a.out.SampleRate(), a.out.BufferFrames(), true
}

// Stats restituisce le statistiche del driver.
func (a *AudioOutput) Stats() (engine.Stats, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.out == nil {
		return engine.Stats{}, false
	}
	return a.out.Stats(), true
}

// Close chiude uscita, motore e sistema audio.
func (a *AudioOutput) Close() {
	a.mu.Lock()
	a.closeOutputLocked()
	if a.eng != nil {
		a.eng.Close()
		a.eng = nil
	}
	a.mu.Unlock()
	a.sys.Close()
}

// mixRenderer somma il motore multi-voce e il tono di prova.
type mixRenderer struct {
	eng     *engine.Engine
	tone    *engine.Tone
	scratch []float32
}

func newMixRenderer(e *engine.Engine, t *engine.Tone) *mixRenderer {
	return &mixRenderer{eng: e, tone: t, scratch: make([]float32, 8192*engine.Channels)}
}

func (m *mixRenderer) Render(buf []float32) {
	m.eng.Render(buf)
	for off := 0; off < len(buf); off += len(m.scratch) {
		chunk := buf[off:min(len(buf), off+len(m.scratch))]
		s := m.scratch[:len(chunk)]
		m.tone.Render(s)
		for i, v := range s {
			chunk[i] += v
		}
	}
}
