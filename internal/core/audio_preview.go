package core

import (
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/azzlabs/cue-blaster/internal/engine"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Headphone preview (see specs/03-audio-engine.md#outputs): a second
// device with its own engine, its own master volume and its own limiter, plus the
// optional copy of the room mix.

// PreviewAudio is the preview output as seen by the core.
type PreviewAudio interface {
	Mixer() Mixer // nil = preview off
	SetMixerListener(func(Mixer))
	SetMasterDB(db float64)
	SetLimiter(on bool)
	Configure(enabled bool, deviceID string) error
	SetRoom(on bool)
}

// Preview preferences (app settings, not show settings).
const (
	PrefPreviewEnabled = "audio.preview.enabled"
	PrefPreviewDevice  = "audio.preview.device_id"
	PrefPreviewRoom    = "audio.preview.room"
)

// ErrSameDevice reports a preview on the same device as the room.
var ErrSameDevice = i18n.NewError("err.same_device")

// previewTapFrames is the capacity of the room tap (≈ 1 s at 96 kHz).
const previewTapFrames = 96000

// PreviewOutput manages the preview output.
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

	// OnDeviceLost is called (from another goroutine) when the
	// phones device disappears: the preview is already off.
	OnDeviceLost func(name string)
}

// PreviewPrefs is the subset of fyne.Preferences used by the preview.
type PreviewPrefs interface {
	Prefs
	Bool(key string) bool
	SetBool(key string, value bool)
}

// NewPreviewOutput creates the preview (off) next to the room output.
func NewPreviewOutput(main *AudioOutput, prefs PreviewPrefs) *PreviewOutput {
	return &PreviewOutput{main: main, prefs: prefs, limiter: true, masterDB: -6}
}

// Start turns the preview back on if it was on in the previous session.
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

// Mixer returns the preview engine (nil if off).
func (p *PreviewOutput) Mixer() Mixer {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.eng == nil {
		return nil
	}
	return p.eng
}

// SetMixerListener registers who must know when the engine changes (nil =
// preview off).
func (p *PreviewOutput) SetMixerListener(f func(Mixer)) {
	p.mu.Lock()
	p.listener = f
	p.mu.Unlock()
}

// Enabled reports whether the preview is on.
func (p *PreviewOutput) Enabled() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.enabled
}

// DeviceID returns the device chosen for the phones ("" = default).
func (p *PreviewOutput) DeviceID() string { return p.prefs.String(PrefPreviewDevice) }

// setBool and setString write the preferences only if they change: every
// write makes Fyne reload the preferences file.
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

// Room reports whether the room copy is on.
func (p *PreviewOutput) Room() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.room
}

// sameAsMain reports whether id refers to the same device as the room.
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

// Configure turns the preview on (on device deviceID) or off.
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
		return i18n.Errorf("err.phones", err)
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

// shutdown turns the preview off and notifies the core.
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

// SetRoom turns the room copy in phones on or off (it is remembered even with
// the preview off).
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

// SetMasterDB sets the phones master volume.
func (p *PreviewOutput) SetMasterDB(db float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.masterDB = db
	if p.out != nil {
		p.out.Bus().SetMasterDB(db)
	}
}

// SetLimiter turns the phones limiter on or off.
func (p *PreviewOutput) SetLimiter(on bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.limiter = on
	if p.out != nil {
		p.out.Bus().SetLimiter(on)
	}
}

// TakePeak returns the phones peak since the last read.
func (p *PreviewOutput) TakePeak() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.out == nil {
		return 0
	}
	return p.out.Bus().TakePeak()
}

// TakeLimiterReduction returns the maximum reduction of the phones
// limiter since the last read.
func (p *PreviewOutput) TakeLimiterReduction() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.out == nil {
		return 0
	}
	return p.out.Bus().TakeLimiterReduction()
}

// Status returns name and sample rate of the phones device.
func (p *PreviewOutput) Status() (name string, rate int, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.out == nil {
		return "", 0, false
	}
	return p.out.Name(), p.out.SampleRate(), true
}

// Close turns the preview off.
func (p *PreviewOutput) Close() { p.shutdown() }

// previewRenderer sums the preview voices and, if on, the room
// copy.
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
