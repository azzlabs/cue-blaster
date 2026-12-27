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

// midiRescan è l'intervallo con cui si rileggono gli ingressi MIDI.
const midiRescan = 3 * time.Second

// PortInfo è un ingresso MIDI trovato.
type PortInfo struct {
	Name     string
	Open     bool
	Excluded bool
}

// MIDIInputs apre gli ingressi MIDI (tutti tranne gli esclusi) e li rilegge
// ogni 3 s: un controller collegato dopo l'avvio viene aperto da solo.
type MIDIInputs struct {
	handle func(MIDIMessage)

	mu       sync.Mutex
	enabled  bool
	excluded map[string]bool
	names    []string // ingressi presenti all'ultima lettura
	open     map[string]rtmidi.MIDIIn
	err      error
	quit     chan struct{}
	kick     chan struct{}
	msgs     chan []byte
}

// NewMIDIInputs crea gli ingressi (spenti); i messaggi vanno a handle, da
// una goroutine dedicata.
func NewMIDIInputs(handle func(MIDIMessage)) *MIDIInputs {
	mi := &MIDIInputs{handle: handle, excluded: map[string]bool{}, open: map[string]rtmidi.MIDIIn{},
		quit: make(chan struct{}), kick: make(chan struct{}, 1), msgs: make(chan []byte, 512)}
	go mi.loop()
	return mi
}

// Configure accende o spegne il MIDI ed esclude gli ingressi indicati.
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

// Ports restituisce gli ingressi trovati all'ultima lettura.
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

// Close chiude tutti gli ingressi.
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

// ErrNoSequencer: su Linux manca il sequencer ALSA (/dev/snd/seq), di
// solito perché il modulo snd-seq non è caricato.
var ErrNoSequencer = i18n.NewError("err.no_sequencer")

// listPorts elenca gli ingressi con un client usa e getta.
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

// scan rilegge gli ingressi; se l'elenco è cambiato (o force) riapre quelli
// da usare. Gli indici dei port cambiano con i dispositivi: si riapre tutto.
func (mi *MIDIInputs) scan(force bool) {
	mi.mu.Lock()
	enabled := mi.enabled
	if !enabled {
		// MIDI spento: nessun client ALSA/CoreMIDI/WinMM, solo pulizia.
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
		_ = in.IgnoreTypes(true, true, true) // niente sysex, clock e active sensing
		if err := in.SetCallback(mi.receive); err != nil {
			_ = in.Close()
			continue
		}
		mi.open[name] = in
		slog.Info("MIDI: ingresso aperto", "port", name)
	}
}

// receive arriva dal thread del driver: copia e passa alla goroutine.
func (mi *MIDIInputs) receive(_ rtmidi.MIDIIn, b []byte, _ float64) {
	select {
	case mi.msgs <- slices.Clone(b):
	default: // coda piena: si perde il messaggio, il driver non aspetta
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

// DefaultOSCPort è la porta UDP di default.
const DefaultOSCPort = 7720

// OSCServer riceve messaggi OSC via UDP.
type OSCServer struct {
	conn      *net.UDPConn
	handle    func(OSCMessage)
	malformed func()
	done      chan struct{}
}

// ListenOSC apre il server sulla porta indicata (solo su 127.0.0.1 se local).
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
			return // chiuso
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

// Port restituisce la porta in ascolto.
func (s *OSCServer) Port() int { return s.conn.LocalAddr().(*net.UDPAddr).Port }

// Close ferma il server.
func (s *OSCServer) Close() {
	_ = s.conn.Close()
	<-s.done
}

// LocalAddresses restituisce gli indirizzi IPv4 di questo computer (per
// dire dove mandare i messaggi OSC).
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
