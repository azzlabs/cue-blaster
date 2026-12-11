package core

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/azzlabs/cue-blaster/internal/engine"
)

// Preascolto in cuffia (vedi specs/03-motore-audio.md#uscite): un secondo
// dispositivo con il suo motore, il suo volume master e il suo limiter, più la
// copia facoltativa del mix della sala.

// PreviewAudio è l'uscita di preascolto vista dal nucleo.
type PreviewAudio interface {
	Mixer() Mixer // nil = preascolto spento
	SetMixerListener(func(Mixer))
	SetMasterDB(db float64)
	SetLimiter(on bool)
	Configure(enabled bool, deviceID string) error
	SetRoom(on bool)
}

// Preferenze del preascolto (impostazioni dell'app, non dello show).
const (
	PrefPreviewEnabled = "audio.preview.enabled"
	PrefPreviewDevice  = "audio.preview.device_id"
	PrefPreviewRoom    = "audio.preview.room"
)

// ErrSameDevice indica un preascolto sullo stesso dispositivo della sala.
var ErrSameDevice = errors.New("il preascolto deve usare un dispositivo diverso da quello della sala")

// previewTapFrames è la capacità della presa sulla sala (≈ 1 s a 96 kHz).
const previewTapFrames = 96000

// PreviewOutput gestisce l'uscita di preascolto.
type PreviewOutput struct {
	main  *AudioOutput
	prefs PreviewPrefs

	mu       sync.Mutex
	out      *engine.Output
	eng      *engine.Engine
	render   *previewRenderer
	deviceID string
	enabled  bool
	room     bool
	tap      *engine.Tap
	masterDB float64
	limiter  bool
	closing  bool
	listener func(Mixer)

	// OnDeviceLost viene chiamato (da un'altra goroutine) quando il
	// dispositivo della cuffia scompare: il preascolto è già spento.
	OnDeviceLost func(name string)
}

// PreviewPrefs è il sottoinsieme di fyne.Preferences usato dal preascolto.
type PreviewPrefs interface {
	Prefs
	Bool(key string) bool
	SetBool(key string, value bool)
}

// NewPreviewOutput crea il preascolto (spento) accanto all'uscita della sala.
func NewPreviewOutput(main *AudioOutput, prefs PreviewPrefs) *PreviewOutput {
	return &PreviewOutput{main: main, prefs: prefs, limiter: true, masterDB: -6}
}

// Start riaccende il preascolto se era acceso nella sessione precedente.
func (p *PreviewOutput) Start() error {
	if !p.prefs.Bool(PrefPreviewEnabled) {
		return nil
	}
	if err := p.Configure(true, p.prefs.String(PrefPreviewDevice)); err != nil {
		p.setBool(PrefPreviewEnabled, false)
		return err
	}
	p.SetRoom(p.prefs.Bool(PrefPreviewRoom))
	return nil
}

// Mixer restituisce il motore del preascolto (nil se spento).
func (p *PreviewOutput) Mixer() Mixer {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.eng == nil {
		return nil
	}
	return p.eng
}

// SetMixerListener registra chi deve sapere quando il motore cambia (nil =
// preascolto spento).
func (p *PreviewOutput) SetMixerListener(f func(Mixer)) {
	p.mu.Lock()
	p.listener = f
	p.mu.Unlock()
}

// Enabled dice se il preascolto è acceso.
func (p *PreviewOutput) Enabled() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.enabled
}

// DeviceID restituisce il dispositivo scelto per la cuffia ("" = predefinito).
func (p *PreviewOutput) DeviceID() string { return p.prefs.String(PrefPreviewDevice) }

// setBool e setString scrivono le preferenze solo se cambiano: ogni
// scrittura fa ricaricare a Fyne il file delle preferenze.
func (p *PreviewOutput) setBool(key string, v bool) {
	if p.prefs.Bool(key) != v {
		p.prefs.SetBool(key, v)
	}
}

func (p *PreviewOutput) setString(key, v string) {
	if p.prefs.String(key) != v {
		p.prefs.SetString(key, v)
	}
}

// Room dice se la copia della sala è accesa.
func (p *PreviewOutput) Room() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.room
}

// sameAsMain dice se id indica lo stesso dispositivo della sala.
func (p *PreviewOutput) sameAsMain(id string) bool {
	mainID := p.main.DeviceID()
	if id == mainID {
		return true
	}
	devs, err := p.main.Devices()
	if err != nil {
		return false
	}
	def := ""
	for _, d := range devs {
		if d.Default {
			def = d.ID
		}
	}
	return (id == "" && mainID == def) || (mainID == "" && id == def)
}

// Configure accende (sul dispositivo deviceID) o spegne il preascolto.
func (p *PreviewOutput) Configure(enabled bool, deviceID string) error {
	p.setString(PrefPreviewDevice, deviceID)
	if !enabled {
		p.setBool(PrefPreviewEnabled, false)
		p.shutdown()
		return nil
	}
	if p.sameAsMain(deviceID) {
		p.shutdown()
		return ErrSameDevice
	}
	p.mu.Lock()
	p.closeOutputLocked()
	out, err := p.main.sys.OpenOutput(engine.OutputConfig{DeviceID: deviceID, BufferFrames: p.main.BufferFrames()})
	if err != nil {
		p.mu.Unlock()
		p.shutdown()
		return fmt.Errorf("cuffia: %w", err)
	}
	p.out, p.deviceID, p.enabled = out, deviceID, true
	var old *engine.Engine
	replaced := p.eng == nil || p.eng.SampleRate() != out.SampleRate()
	if replaced {
		old = p.eng
		p.eng = engine.New(out.SampleRate())
	}
	p.render = &previewRenderer{eng: p.eng}
	if p.room {
		p.startMonitorLocked()
	}
	out.Bus().SetRenderer(p.render)
	out.Bus().SetMasterDB(p.masterDB)
	out.Bus().SetLimiter(p.limiter)
	listener, eng := p.listener, p.eng
	go p.watch(out)
	p.mu.Unlock()
	p.setBool(PrefPreviewEnabled, true)

	slog.Info("preascolto acceso", "device", out.Name(), "rate", out.SampleRate())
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

// shutdown spegne il preascolto e avvisa il nucleo.
func (p *PreviewOutput) shutdown() {
	p.mu.Lock()
	p.stopMonitorLocked()
	p.closeOutputLocked()
	eng := p.eng
	p.eng, p.render, p.enabled = nil, nil, false
	listener := p.listener
	p.mu.Unlock()
	if eng != nil {
		eng.CutAll()
		eng.Close()
		if listener != nil {
			listener(nil)
		}
	}
}

func (p *PreviewOutput) watch(out *engine.Output) {
	<-out.Stopped()
	p.mu.Lock()
	lost := !p.closing && p.out == out
	cb := p.OnDeviceLost
	p.mu.Unlock()
	if !lost {
		return
	}
	p.shutdown()
	if cb != nil {
		cb(out.Name())
	}
}

func (p *PreviewOutput) closeOutputLocked() {
	if p.out == nil {
		return
	}
	p.closing = true
	p.out.Close()
	p.out = nil
	p.closing = false
}

// SetRoom accende o spegne la copia della sala in cuffia (si ricorda anche a
// preascolto spento).
func (p *PreviewOutput) SetRoom(on bool) {
	p.setBool(PrefPreviewRoom, on)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.room = on
	if on && p.render != nil {
		p.startMonitorLocked()
	} else if !on {
		p.stopMonitorLocked()
	}
}

func (p *PreviewOutput) startMonitorLocked() {
	p.stopMonitorLocked()
	if p.tap == nil {
		p.tap = engine.NewTap(previewTapFrames)
	}
	p.render.mon.Store(engine.NewMonitor(p.tap, p.out.SampleRate()))
	p.main.setTap(p.tap)
}

func (p *PreviewOutput) stopMonitorLocked() {
	if p.render == nil {
		return
	}
	if m := p.render.mon.Swap(nil); m != nil {
		p.main.setTap(nil)
		m.Close()
	}
}

// SetMasterDB imposta il volume master della cuffia.
func (p *PreviewOutput) SetMasterDB(db float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.masterDB = db
	if p.out != nil {
		p.out.Bus().SetMasterDB(db)
	}
}

// SetLimiter accende o spegne il limiter della cuffia.
func (p *PreviewOutput) SetLimiter(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.limiter = on
	if p.out != nil {
		p.out.Bus().SetLimiter(on)
	}
}

// TakePeak restituisce il picco della cuffia dall'ultima lettura.
func (p *PreviewOutput) TakePeak() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.out == nil {
		return 0
	}
	return p.out.Bus().TakePeak()
}

// TakeLimiterReduction restituisce la riduzione massima del limiter della
// cuffia dall'ultima lettura.
func (p *PreviewOutput) TakeLimiterReduction() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.out == nil {
		return 0
	}
	return p.out.Bus().TakeLimiterReduction()
}

// Status restituisce nome e frequenza del dispositivo della cuffia.
func (p *PreviewOutput) Status() (name string, rate int, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.out == nil {
		return "", 0, false
	}
	return p.out.Name(), p.out.SampleRate(), true
}

// Close spegne il preascolto.
func (p *PreviewOutput) Close() { p.shutdown() }

// previewRenderer somma le voci del preascolto e, se accesa, la copia della
// sala.
type previewRenderer struct {
	eng *engine.Engine
	mon atomic.Pointer[engine.Monitor]
}

func (r *previewRenderer) Render(buf []float32) {
	r.eng.Render(buf)
	if m := r.mon.Load(); m != nil {
		m.Mix(buf)
	}
}
