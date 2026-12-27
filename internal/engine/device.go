package engine

import (
	"fmt"
	"time"
	"unsafe"

	"github.com/gen2brain/malgo"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// DeviceInfo describes an output device.
type DeviceInfo struct {
	ID      string // miniaudio identifier (hex string)
	Name    string
	Default bool
}

// System wraps the miniaudio context. One is needed per process.
type System struct {
	ctx *malgo.AllocatedContext
}

// NewSystem initializes the operating system's audio backend.
func NewSystem() (*System, error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, i18n.Errorf("err.audio_init", err)
	}
	return &System{ctx: ctx}, nil
}

// Close frees the context. Outputs must be closed first.
func (s *System) Close() {
	if s.ctx != nil {
		_ = s.ctx.Uninit()
		s.ctx.Free()
		s.ctx = nil
	}
}

// PlaybackDevices lists the output devices.
func (s *System) PlaybackDevices() ([]DeviceInfo, error) {
	infos, err := s.ctx.Devices(malgo.Playback)
	if err != nil {
		return nil, i18n.Errorf("err.device_list", err)
	}
	out := make([]DeviceInfo, 0, len(infos))
	for _, d := range infos {
		out = append(out, DeviceInfo{ID: d.ID.String(), Name: d.Name(), Default: d.IsDefault != 0})
	}
	return out, nil
}

// OutputConfig configures opening an output.
type OutputConfig struct {
	DeviceID     string // empty = default device
	BufferFrames int    // period size; 0 = 1024
	SampleRate   int    // 0 = native device sample rate
}

// Output is an audio output open on a device, with its bus.
type Output struct {
	dev        *malgo.Device
	bus        *Bus
	name       string
	buffer     int
	deviceLost chan struct{}
	stats      callbackStats
}

// Stats returns the driver call statistics since opening.
func (o *Output) Stats() Stats { return o.stats.snapshot() }

// ErrNoDevice reports that the requested device does not exist.
var ErrNoDevice = i18n.NewError("err.no_device")

// OpenOutput opens and starts a float32 stereo output.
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
			return nil, i18n.Errorf("err.device_id", err)
		}
		dc.Playback.DeviceID = id.Pointer()
	}

	o := &Output{name: name, buffer: cfg.BufferFrames, deviceLost: make(chan struct{}, 1)}
	var bus *Bus // set after InitDevice, when the sample rate is known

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
		return nil, i18n.Errorf("err.device_open", err)
	}
	bus = NewBus(int(dev.SampleRate()))
	o.dev, o.bus = dev, bus
	if cfg.DeviceID == "" {
		o.name = defaultDeviceName(s)
	}

	if err := dev.Start(); err != nil {
		dev.Uninit()
		return nil, i18n.Errorf("err.device_start", err)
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

// Bus returns the output's bus.
func (o *Output) Bus() *Bus { return o.bus }

// Name returns the device name.
func (o *Output) Name() string { return o.name }

// SampleRate returns the working sample rate.
func (o *Output) SampleRate() int { return o.bus.SampleRate() }

// Internal describes the format miniaudio uses to talk to the device
// (diagnostics: if it differs from ours, miniaudio converts).
func (o *Output) Internal() string {
	if o.dev == nil {
		return ""
	}
	return fmt.Sprintf("%d Hz, %d canali, formato %d", o.dev.PlaybackInternalSampleRate(),
		o.dev.PlaybackInternalChannels(), o.dev.PlaybackInternalFormat())
}

// BufferFrames returns the requested period size.
func (o *Output) BufferFrames() int { return o.buffer }

// Stopped receives a value when the device stops by itself
// (e.g. USB interface unplugged) or is closed.
func (o *Output) Stopped() <-chan struct{} { return o.deviceLost }

// Close stops and frees the device.
func (o *Output) Close() {
	if o.dev != nil {
		_ = o.dev.Stop()
		o.dev.Uninit()
		o.dev = nil
	}
}
