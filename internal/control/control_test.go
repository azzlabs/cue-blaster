package control

import (
	"fmt"
	"net"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"
)

func TestParseOSC(t *testing.T) {
	msg := EncodeOSC(OSCMessage{Address: "/cue/1.5/trigger", Args: []any{int32(1), float32(-3.5), "Atto 2", true}})
	got, err := ParseOSC(msg)
	if err != nil || len(got) != 1 {
		t.Fatal(err)
	}
	m := got[0]
	if m.Address != "/cue/1.5/trigger" || m.Args[0] != int32(1) || m.Args[1] != float32(-3.5) || m.Args[2] != "Atto 2" || m.Args[3] != true {
		t.Fatalf("messaggio: %+v", m)
	}

	// Bundle annidati.
	b := EncodeBundle(EncodeOSC(OSCMessage{Address: "/go"}),
		EncodeBundle(EncodeOSC(OSCMessage{Address: "/stop"}), EncodeOSC(OSCMessage{Address: "/master", Args: []any{float32(-6)}})))
	got, err = ParseOSC(b)
	if err != nil || len(got) != 3 || got[0].Address != "/go" || got[2].Address != "/master" {
		t.Fatalf("bundle: %v %+v", err, got)
	}

	// Malformati: troncati, senza padding, tipo sconosciuto, dimensione sbagliata.
	for _, bad := range [][]byte{
		msg[:len(msg)-4], []byte("/go"), []byte("abc\x00"),
		append([]byte("/x\x00\x00,b\x00\x00"), 0, 0, 0, 1),
		append([]byte("#bundle\x00"), make([]byte, 8)...)[:12],
		append(append([]byte("#bundle\x00"), make([]byte, 8)...), 0, 0, 1, 0),
	} {
		if _, err := ParseOSC(bad); err == nil {
			t.Fatalf("malformato accettato: %q", bad)
		}
	}
}

func TestParseMIDI(t *testing.T) {
	for _, tc := range []struct {
		b    []byte
		want MIDIMessage
		ok   bool
	}{
		{[]byte{0x90, 60, 100}, MIDIMessage{Type: show.MIDINote, Channel: 1, Number: 60, Value: 100}, true},
		{[]byte{0x9F, 60, 0}, MIDIMessage{Type: show.MIDINote, Channel: 16, Number: 60, Off: true}, true},
		{[]byte{0x81, 61, 40}, MIDIMessage{Type: show.MIDINote, Channel: 2, Number: 61, Value: 40, Off: true}, true},
		{[]byte{0xB2, 7, 127}, MIDIMessage{Type: show.MIDICC, Channel: 3, Number: 7, Value: 127}, true},
		{[]byte{0xC0, 5}, MIDIMessage{Type: show.MIDIProgram, Channel: 1, Number: 5}, true},
		{[]byte{0xE0, 0, 64}, MIDIMessage{}, false},
		{[]byte{0xF8}, MIDIMessage{}, false},
	} {
		got, ok := ParseMIDI(tc.b)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Fatalf("%x: %+v %v", tc.b, got, ok)
		}
	}
	if NoteName(60) != "C3" || Describe(show.MIDITrigger{Type: show.MIDINote, Channel: 1, Number: 60}) != "Nota 60 (C3) · can. 1" {
		t.Fatal("descrizione")
	}
}

type fakeHost struct {
	mu      sync.Mutex
	actions []string
	values  []float64
	col     string
}

func (h *fakeHost) Action(id string, v float64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.actions = append(h.actions, id)
	h.values = append(h.values, v)
}
func (h *fakeHost) ActiveCollection() string { h.mu.Lock(); defer h.mu.Unlock(); return h.col }
func (h *fakeHost) SelectCollection(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.col = id
	h.actions = append(h.actions, "select:"+id)
}

func testdata(name string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "testdata", name)
}

// newRouter: nucleo con due collezioni ("Atto 1" con cue 1, 2, 3; "Effetti"
// con cue 1) e motore offline.
func newRouter(t *testing.T) (*Router, *core.Core, *fakeHost) {
	t.Helper()
	eng := engine.New(48000)
	c := core.New(nil, "Prova", "Atto 1")
	c.SetMixer(eng)
	t.Cleanup(func() { c.Close(); eng.Close() })
	tone := testdata("tone-48k-stereo.wav")
	s := c.Snapshot()
	if err := c.Execute(core.AddFiles{CollectionID: s.Show.Collections[0].ID, Paths: []string{tone, tone, tone}}); err != nil {
		t.Fatal(err)
	}
	_ = c.Execute(core.AddCollection{Name: "Effetti"})
	s = c.Snapshot()
	_ = c.Execute(core.AddFiles{CollectionID: s.Show.Collections[1].ID, Paths: []string{tone}})
	h := &fakeHost{col: s.Show.Collections[0].ID}
	return NewRouter(c, h), c, h
}

func cueIDs(c *core.Core, col int) []string {
	var out []string
	for _, q := range c.Snapshot().Show.Collections[col].Cues {
		out = append(out, q.ID)
	}
	return out
}

func lastLog(r *Router) LogEntry { return r.Log()[0] }

func TestRouterMIDI(t *testing.T) {
	r, c, h := newRouter(t)
	atto, fx := cueIDs(c, 0), cueIDs(c, 1)
	note := func(n int) show.MIDITrigger { return show.MIDITrigger{Type: show.MIDINote, Channel: 1, Number: n} }
	set := func(id string, tr show.MIDITrigger) {
		if err := c.Execute(core.UpdateCues{IDs: []string{id}, Fields: core.CueFields{MIDITrigger: &tr}}); err != nil {
			t.Fatal(err)
		}
	}
	set(atto[1], note(60))
	set(fx[0], note(60))                                                      // stesso trigger, altra collezione
	set(atto[2], show.MIDITrigger{Type: show.MIDICC, Channel: 0, Number: 20}) // qualsiasi canale

	// Nota 60: partono le due cue, anche se "Effetti" non è attiva.
	r.HandleMIDI(MIDIMessage{Type: show.MIDINote, Channel: 1, Number: 60, Value: 100})
	s := c.Snapshot()
	if !s.Active[atto[1]] || !s.Active[fx[0]] {
		t.Fatalf("trigger condiviso: %v (%+v)", s.Active, lastLog(r))
	}
	if s.Playheads[s.Show.Collections[0].ID] != atto[0] {
		t.Fatal("il trigger non muove il playhead")
	}
	// Canale sbagliato: niente.
	r.HandleMIDI(MIDIMessage{Type: show.MIDINote, Channel: 2, Number: 60, Value: 100})
	if lastLog(r).Result != errNoMatch.Error() {
		t.Fatal("canale diverso")
	}
	// CC su qualsiasi canale, solo al passaggio sopra 64.
	r.HandleMIDI(MIDIMessage{Type: show.MIDICC, Channel: 9, Number: 20, Value: 127})
	if !c.Snapshot().Active[atto[2]] {
		t.Fatal("CC su qualsiasi canale")
	}
	r.HandleMIDI(MIDIMessage{Type: show.MIDICC, Channel: 9, Number: 20, Value: 120})
	if lastLog(r).Result != errNoMatch.Error() {
		t.Fatal("CC già premuto: nessuna nuova pressione")
	}

	// Comandi globali: precedenza sui trigger, fader sul valore.
	r.SetBindings(map[string]show.MIDITrigger{"go": note(60), FaderMaster: {Type: show.MIDICC, Channel: 1, Number: 7}})
	r.HandleMIDI(MIDIMessage{Type: show.MIDINote, Channel: 1, Number: 60, Value: 100})
	r.HandleMIDI(MIDIMessage{Type: show.MIDINote, Channel: 1, Number: 60, Off: true}) // il rilascio non ripete
	r.HandleMIDI(MIDIMessage{Type: show.MIDICC, Channel: 1, Number: 7, Value: 0})
	r.HandleMIDI(MIDIMessage{Type: show.MIDICC, Channel: 1, Number: 7, Value: 127})
	h.mu.Lock()
	if strings.Join(h.actions, ",") != "go,master_fader,master_fader" || h.values[1] != -120 || h.values[2] != FaderMaxDB {
		t.Fatalf("azioni globali: %v %v", h.actions, h.values)
	}
	h.mu.Unlock()

	// Impara: il messaggio non viene eseguito.
	var learned show.MIDITrigger
	r.Learn(func(tr show.MIDITrigger) { learned = tr })
	r.HandleMIDI(MIDIMessage{Type: show.MIDIProgram, Channel: 4, Number: 9})
	if learned != (show.MIDITrigger{Type: show.MIDIProgram, Channel: 4, Number: 9}) || lastLog(r).Result != "Impara" {
		t.Fatalf("impara: %+v", learned)
	}
	_, last := r.Activity()
	if mi, _ := r.Activity(); mi.IsZero() || !last.IsZero() {
		t.Fatal("attività MIDI, nessuna OSC")
	}
}

func TestRouterOSC(t *testing.T) {
	r, c, h := newRouter(t)
	atto, fx := cueIDs(c, 0), cueIDs(c, 1)
	send := func(addr string, args ...any) LogEntry {
		r.HandleOSC(OSCMessage{Address: addr, Args: args})
		return lastLog(r)
	}
	send("/go")
	send("/stop")
	send("/panic")
	send("/stop/audio")
	send("/stop/visual")
	send("/slideshow/next")
	send("/slideshow/prev")
	send("/playhead/next")
	if e := send("/cue/2/start"); !c.Snapshot().Active[atto[1]] {
		t.Fatalf("/cue/2/start: %+v", e)
	}
	if e := send("/collection/Effetti/cue/1/start"); !c.Snapshot().Active[fx[0]] {
		t.Fatalf("collezione per nome: %+v", e)
	}
	_ = c.Execute(core.CutAll{})
	if e := send("/collection/2/cue/1/trigger", int32(1)); !c.Snapshot().Active[fx[0]] {
		t.Fatalf("collezione per posizione: %+v", e)
	}
	if e := send("/cue/9/start"); !strings.Contains(e.Result, "non trovata") {
		t.Fatalf("cue inesistente: %+v", e)
	}
	if e := send("/boh"); e.Result != errNoMatch.Error() {
		t.Fatal("indirizzo sconosciuto")
	}
	if e := send("/master"); !strings.Contains(e.Result, "manca") {
		t.Fatal("argomento mancante")
	}
	send("/master", float32(-12))
	if v := c.Snapshot().Show.Settings.Outputs.Main.VolumeDB; v != -12 {
		t.Fatalf("master %v", v)
	}
	send("/master", int32(20))
	if v := c.Snapshot().Show.Settings.Outputs.Main.VolumeDB; v != FaderMaxDB {
		t.Fatalf("master limitato: %v", v)
	}
	send("/playhead", "3")
	s := c.Snapshot()
	if s.Playheads[s.Show.Collections[0].ID] != atto[2] {
		t.Fatal("/playhead 3")
	}
	send("/collection", "effetti")
	h.mu.Lock()
	defer h.mu.Unlock()
	want := "go,stop_all,cut_all,stop_audio,stop_visual,slide_next,slide_prev,playhead_down,select:" + s.Show.Collections[1].ID
	if strings.Join(h.actions, ",") != want {
		t.Fatalf("azioni: %v", h.actions)
	}
	if _, osc := r.Activity(); osc.IsZero() {
		t.Fatal("attività OSC")
	}
}

func TestOSCServer(t *testing.T) {
	got := make(chan OSCMessage, 4)
	bad := make(chan struct{}, 1)
	s, err := ListenOSC(0, true, func(m OSCMessage) { got <- m }, func() { bad <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	conn, err := net.Dial("udp4", fmt.Sprintf("127.0.0.1:%d", s.Port()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = conn.Write(EncodeOSC(OSCMessage{Address: "/go"}))
	_, _ = conn.Write([]byte("rumore"))
	select {
	case m := <-got:
		if m.Address != "/go" {
			t.Fatal(m.Address)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("messaggio non ricevuto")
	}
	select {
	case <-bad:
	case <-time.After(2 * time.Second):
		t.Fatal("pacchetto malformato non segnalato")
	}
	// Porta occupata: errore.
	if _, err := ListenOSC(s.Port(), true, func(OSCMessage) {}, nil); err == nil {
		t.Fatal("porta occupata")
	}
}
