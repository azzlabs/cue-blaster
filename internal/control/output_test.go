package control

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
)

// fakeOut simula le uscite del sistema: l'elenco lo decide il test.
type fakeOut struct {
	mu    sync.Mutex
	names []string
	sent  map[string][][]byte
	open  int
}

type fakePort struct {
	d    *fakeOut
	name string
}

func (f *fakeOut) List() ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.names), nil
}

func (f *fakeOut) Open(i int) (outPort, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.open++
	return fakePort{d: f, name: f.names[i]}, nil
}

func (p fakePort) Send(b []byte) error {
	p.d.mu.Lock()
	defer p.d.mu.Unlock()
	p.d.sent[p.name] = append(p.d.sent[p.name], slices.Clone(b))
	return nil
}
func (p fakePort) Close() {}

func (f *fakeOut) set(names ...string) {
	f.mu.Lock()
	f.names = names
	f.mu.Unlock()
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for range 200 {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timeout: %s", what)
}

// L'uscita si sceglie per nome, segue gli spostamenti nell'elenco e si
// riapre da sola quando il dispositivo ricompare.
func TestMIDIOutput(t *testing.T) {
	drv := &fakeOut{names: []string{"IAC Bus 1", "Mixer"}, sent: map[string][][]byte{}}
	mo := newMIDIOutput(drv, 10*time.Millisecond)
	defer mo.Close()
	if err := mo.Send([]byte{0x90, 60, 127}); !errors.Is(err, ErrNoMIDIOutput) {
		t.Fatalf("senza uscita: %v", err)
	}
	mo.Configure(true, "Mixer")
	waitFor(t, "aperta", mo.Connected)
	if err := mo.Send([]byte{0xC0, 5}); err != nil {
		t.Fatal(err)
	}
	if got := drv.sent["Mixer"]; len(got) != 1 || got[0][0] != 0xC0 {
		t.Fatalf("inviato: %v", drv.sent)
	}
	// Scollegato: niente uscita; ricollegato in un'altra posizione: si riapre.
	drv.set("IAC Bus 1")
	waitFor(t, "chiusa", func() bool { return !mo.Connected() })
	drv.set("Mixer", "IAC Bus 1")
	waitFor(t, "riaperta", mo.Connected)
	if ports, _ := mo.Ports(); !slices.Equal(ports, []string{"Mixer", "IAC Bus 1"}) {
		t.Fatalf("elenco: %v", ports)
	}
	// MIDI spento: chiusa.
	mo.Configure(false, "Mixer")
	waitFor(t, "spenta", func() bool { return !mo.Connected() })
}
