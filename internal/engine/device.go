package engine

import (
	"errors"
	"fmt"
	"time"
	"unsafe"

	"github.com/gen2brain/malgo"
)

// DeviceInfo descrive un dispositivo di uscita.
type DeviceInfo struct {
	ID      string // identificativo di miniaudio (stringa esadecimale)
	Name    string
	Default bool
}

// System incapsula il contesto di miniaudio. Ne serve uno per processo.
type System struct {
	ctx *malgo.AllocatedContext
}

// NewSystem inizializza il backend audio del sistema operativo.
func NewSystem() (*System, error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, fmt.Errorf("inizializzazione audio: %w", err)
	}
	return &System{ctx: ctx}, nil
}

// Close libera il contesto. Le uscite vanno chiuse prima.
func (s *System) Close() {
	if s.ctx != nil {
		_ = s.ctx.Uninit()
		s.ctx.Free()
		s.ctx = nil
	}
}

// PlaybackDevices elenca i dispositivi di uscita.
func (s *System) PlaybackDevices() ([]DeviceInfo, error) {
	infos, err := s.ctx.Devices(malgo.Playback)
	if err != nil {
		return nil, fmt.Errorf("elenco dispositivi: %w", err)
	}
	out := make([]DeviceInfo, 0, len(infos))
	for _, d := range infos {
		out = append(out, DeviceInfo{ID: d.ID.String(), Name: d.Name(), Default: d.IsDefault != 0})
	}
	return out, nil
}

// OutputConfig configura l'apertura di un'uscita.
type OutputConfig struct {
	DeviceID     string // vuoto = dispositivo predefinito
	BufferFrames int    // dimensione del periodo; 0 = 1024
	SampleRate   int    // 0 = frequenza nativa del dispositivo
}

// Output è un'uscita audio aperta su un dispositivo, con il suo bus.
type Output struct {
	dev        *malgo.Device
	bus        *Bus
	name       string
	buffer     int
	deviceLost chan struct{}
	stats      callbackStats
}

// Stats restituisce le statistiche delle chiamate del driver dall'apertura.
func (o *Output) Stats() Stats { return o.stats.snapshot() }

// ErrNoDevice indica che il dispositivo richiesto non esiste.
var ErrNoDevice = errors.New("dispositivo audio non trovato")

// OpenOutput apre e avvia un'uscita stereo float32.
func (s *System) OpenOutput(cfg OutputConfig) (*Output, error) {
	if cfg.BufferFrames <= 0 {
		cfg.BufferFrames = 1024
	}

	dc := malgo.DefaultDeviceConfig(malgo.Playback)
	dc.Playback.Format = malgo.FormatF32
	dc.Playback.Channels = Channels
	dc.SampleRate = uint32(cfg.SampleRate)
	dc.PeriodSizeInFrames = uint32(cfg.BufferFrames)
	dc.PerformanceProfile = malgo.LowLatency

	name := "predefinito"
	if cfg.DeviceID != "" {
		devs, err := s.PlaybackDevices()
		if err != nil {
			return nil, err
		}
		found := false
		for _, d := range devs {
			if d.ID == cfg.DeviceID {
				found, name = true, d.Name
				break
			}
		}
		if !found {
			return nil, ErrNoDevice
		}
		id, err := malgo.ParseDeviceID(cfg.DeviceID)
		if err != nil {
			return nil, fmt.Errorf("id dispositivo: %w", err)
		}
		dc.Playback.DeviceID = id.Pointer()
	}

	o := &Output{name: name, buffer: cfg.BufferFrames, deviceLost: make(chan struct{}, 1)}
	var bus *Bus // impostato dopo InitDevice, quando si conosce la frequenza

	callbacks := malgo.DeviceCallbacks{
		Data: func(out, _ []byte, frames uint32) {
			blockPreemptSignal()
			start := time.Now()
			if bus == nil || len(out) == 0 {
				clear(out)
				return
			}
			samples := unsafe.Slice((*float32)(unsafe.Pointer(&out[0])), len(out)/4)
			bus.Process(samples)
			o.stats.record(start, time.Since(start), frames, bus.SampleRate())
		},
		Stop: func() {
			select {
			case o.deviceLost <- struct{}{}:
			default:
			}
		},
	}

	dev, err := malgo.InitDevice(s.ctx.Context, dc, callbacks)
	if err != nil {
		return nil, fmt.Errorf("apertura dispositivo: %w", err)
	}
	bus = NewBus(int(dev.SampleRate()))
	o.dev, o.bus = dev, bus
	if cfg.DeviceID == "" {
		o.name = defaultDeviceName(s)
	}

	if err := dev.Start(); err != nil {
		dev.Uninit()
		return nil, fmt.Errorf("avvio dispositivo: %w", err)
	}
	return o, nil
}

func defaultDeviceName(s *System) string {
	devs, err := s.PlaybackDevices()
	if err != nil {
		return "predefinito"
	}
	for _, d := range devs {
		if d.Default {
			return d.Name
		}
	}
	return "predefinito"
}

// Bus restituisce il bus dell'uscita.
func (o *Output) Bus() *Bus { return o.bus }

// Name restituisce il nome del dispositivo.
func (o *Output) Name() string { return o.name }

// SampleRate restituisce la frequenza di lavoro.
func (o *Output) SampleRate() int { return o.bus.SampleRate() }

// Internal descrive il formato con cui miniaudio parla al dispositivo
// (diagnostica: se differisce dal nostro, miniaudio converte).
func (o *Output) Internal() string {
	if o.dev == nil {
		return ""
	}
	return fmt.Sprintf("%d Hz, %d canali, formato %d", o.dev.PlaybackInternalSampleRate(),
		o.dev.PlaybackInternalChannels(), o.dev.PlaybackInternalFormat())
}

// BufferFrames restituisce la dimensione del periodo richiesta.
func (o *Output) BufferFrames() int { return o.buffer }

// Stopped riceve un valore quando il dispositivo si ferma da solo
// (es. scheda USB scollegata) o viene chiuso.
func (o *Output) Stopped() <-chan struct{} { return o.deviceLost }

// Close ferma e libera il dispositivo.
func (o *Output) Close() {
	if o.dev != nil {
		_ = o.dev.Stop()
		o.dev.Uninit()
		o.dev = nil
	}
}
