package control

import (
	"fmt"
	"log/slog"
	"net"
	"slices"
	"sort"
	"sync"
	"time"

	"gitlab.com/gomidi/midi/v2/drivers/rtmididrv/imported/rtmidi"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// ---------------------------------------------------------------- MIDI

// midiRescan is the interval at which MIDI inputs are rescanned.
const midiRescan = 3 * time.Second

// PortInfo is a MIDI input that was found.
type PortInfo struct {
	Name     string
	Open     bool
	Excluded bool
}

// MIDIInputs opens the MIDI inputs (all except the excluded ones) and rescans
// them every 3 s: a controller plugged in after startup is opened by itself.
type MIDIInputs struct {
	handle func(MIDIMessage)

	mu       sync.Mutex
	enabled  bool
	excluded map[string]bool
	names    []string // inputs present at the last scan
	open     map[string]rtmidi.MIDIIn
	err      error
	quit     chan struct{}
	kick     chan struct{}
	msgs     chan []byte
}

// NewMIDIInputs creates the inputs (off); messages go to handle, from
// a dedicated goroutine.
func NewMIDIInputs(handle func(MIDIMessage)) *MIDIInputs {
	mi := &MIDIInputs{handle: handle, excluded: map[string]bool{}, open: map[string]rtmidi.MIDIIn{},
		quit: make(chan struct{}), kick: make(chan struct{}, 1), msgs: make(chan []byte, 512)}
	go mi.loop()
	return mi
}

// Configure turns MIDI on or off and excludes the given inputs.
func (mi *MIDIInputs) Configure(enabled bool, excluded []string) {
	mi.mu.Lock()
	mi.enabled = enabled
	mi.excluded = map[string]bool{}
	for _, n := range excluded {
		mi.excluded[n] = true
	}
	mi.mu.Unlock()
	select {
	case mi.kick <- struct{}{}:
	default:
	}
}

// Ports returns the inputs found at the last scan.
func (mi *MIDIInputs) Ports() ([]PortInfo, error) {
	mi.mu.Lock()
	defer mi.mu.Unlock()
	out := make([]PortInfo, 0, len(mi.names))
	for _, n := range mi.names {
		_, open := mi.open[n]
		out = append(out, PortInfo{Name: n, Open: open, Excluded: mi.excluded[n]})
	}
	return out, mi.err
}

// Close closes all inputs.
func (mi *MIDIInputs) Close() {
	close(mi.quit)
	mi.mu.Lock()
	mi.closeAllLocked()
	mi.mu.Unlock()
}

func (mi *MIDIInputs) loop() {
	t := time.NewTicker(midiRescan)
	defer t.Stop()
	for {
		select {
		case <-mi.quit:
			return
		case b := <-mi.msgs:
			if m, ok := ParseMIDI(b); ok {
				mi.handle(m)
			}
		case <-mi.kick:
			mi.scan(true)
		case <-t.C:
			mi.scan(false)
		}
	}
}

// ErrNoSequencer: on Linux the ALSA sequencer (/dev/snd/seq) is missing,
// usually because the snd-seq module is not loaded.
var ErrNoSequencer = i18n.NewError("err.no_sequencer")

// listPorts lists the inputs with a throwaway client.
func listPorts() ([]string, error) {
	if err := midiAvailable(); err != nil {
		return nil, err
	}
	if !hasMIDIInputs() {
		return nil, nil
	}
	in, err := rtmidi.NewMIDIInDefault()
	if err != nil {
		return nil, err
	}
	defer in.Close()
	n, err := in.PortCount()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, n)
	for i := range n {
		name, err := in.PortName(i)
		if err != nil {
			name = fmt.Sprintf("MIDI %d", i+1)
		}
		names = append(names, name)
	}
	return names, nil
}

// scan rescans the inputs; if the list changed (or force) it reopens the ones
// to use. Port indexes change with the devices: everything is reopened.
func (mi *MIDIInputs) scan(force bool) {
	mi.mu.Lock()
	enabled := mi.enabled
	if !enabled {
		// MIDI off: no ALSA/CoreMIDI/WinMM client, cleanup only.
		mi.closeAllLocked()
		mi.names, mi.err = nil, nil
	}
	mi.mu.Unlock()
	if !enabled {
		return
	}
	names, err := listPorts()
	mi.mu.Lock()
	defer mi.mu.Unlock()
	mi.err = err
	if err != nil {
		return
	}
	sorted := slices.Clone(names)
	sort.Strings(sorted)
	old := slices.Clone(mi.names)
	sort.Strings(old)
	if !force && slices.Equal(sorted, old) {
		return
	}
	mi.names = names
	mi.closeAllLocked()
	if !mi.enabled {
		return
	}
	for i, name := range names {
		if mi.excluded[name] {
			continue
		}
		in, err := rtmidi.NewMIDIInDefault()
		if err != nil {
			slog.Warn("MIDI: client non creato", "err", err)
			continue
		}
		if err := in.OpenPort(i, "Cue Blaster"); err != nil {
			slog.Warn("MIDI: ingresso non aperto", "port", name, "err", err)
			_ = in.Close()
			continue
		}
		_ = in.IgnoreTypes(true, true, true) // no sysex, clock or active sensing
		if err := in.SetCallback(mi.receive); err != nil {
			_ = in.Close()
			continue
		}
		mi.open[name] = in
		slog.Info("MIDI: ingresso aperto", "port", name)
	}
}

// receive arrives from the driver thread: copy and hand over to the goroutine.
func (mi *MIDIInputs) receive(_ rtmidi.MIDIIn, b []byte, _ float64) {
	select {
	case mi.msgs <- slices.Clone(b):
	default: // queue full: the message is lost, the driver never waits
	}
}

func (mi *MIDIInputs) closeAllLocked() {
	for name, in := range mi.open {
		_ = in.CancelCallback()
		_ = in.Close()
		delete(mi.open, name)
	}
}

// ---------------------------------------------------------------- OSC

// DefaultOSCPort is the default UDP port.
const DefaultOSCPort = 7720

// OSCServer receives OSC messages over UDP.
type OSCServer struct {
	conn      *net.UDPConn
	handle    func(OSCMessage)
	malformed func()
	done      chan struct{}
}

// ListenOSC opens the server on the given port (only on 127.0.0.1 if local).
func ListenOSC(port int, local bool, handle func(OSCMessage), malformed func()) (*OSCServer, error) {
	ip := net.IPv4zero
	if local {
		ip = net.IPv4(127, 0, 0, 1)
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: port})
	if err != nil {
		return nil, err
	}
	s := &OSCServer{conn: conn, handle: handle, malformed: malformed, done: make(chan struct{})}
	go s.loop()
	return s, nil
}

func (s *OSCServer) loop() {
	defer close(s.done)
	buf := make([]byte, 65536)
	for {
		n, _, err := s.conn.ReadFromUDP(buf)
		if err != nil {
			return // closed
		}
		msgs, err := ParseOSC(buf[:n])
		if err != nil {
			if s.malformed != nil {
				s.malformed()
			}
			continue
		}
		for _, m := range msgs {
			s.handle(m)
		}
	}
}

// Port returns the listening port.
func (s *OSCServer) Port() int { return s.conn.LocalAddr().(*net.UDPAddr).Port }

// Close stops the server.
func (s *OSCServer) Close() {
	_ = s.conn.Close()
	<-s.done
}

// LocalAddresses returns this computer's IPv4 addresses (to tell
// where to send OSC messages).
func LocalAddresses() []string {
	var out []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() {
			out = append(out, n.IP.String())
		}
	}
	return out
}
