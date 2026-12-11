// Package video mostra i visivi delle cue nelle finestre di uscita (vedi
// specs/08-video.md): sceglie cosa va in onda su ogni finestra, fa il cambio
// via nero e segue le dissolvenze della traccia della cue.
package video

import (
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/video/vlc"
)

// TickRate è la frequenza di aggiornamento delle finestre (luminosità).
const TickRate = 60

// identifyTime è quanto resta il nome con "Identifica".
const identifyTime = 3 * time.Second

// Renderer disegna i visivi in una finestra (libVLC, o un finto nei test).
type Renderer interface {
	Load(path string, image bool) error
	Play() error
	Stop()
	SetPause(on bool)
	SetBrightness(b float32)
	SetFit(fit string, w, h int)
	Marquee(text string, size int)
	Release()
}

// Source fornisce le cue visive attive (core.Core.Visuals).
type Source func() []core.VisualState

// phase della finestra.
type phase int

const (
	phaseIdle    phase = iota // niente in onda: si vede lo sfondo della finestra
	phaseShowing              // visivo in onda, luminosità = inviluppo della cue
	phaseOut                  // cambio: il visivo precedente va al nero
	phaseIn                   // cambio: il nuovo sale dal nero
)

type output struct {
	r          Renderer
	native     uintptr
	w, h       int
	phase      phase
	cue        string // cue in onda (o in uscita durante phaseOut)
	file, fit  string
	paused     bool
	next       core.VisualState // durante phaseOut: chi entra
	t0         time.Time
	dur        time.Duration
	from       float64 // luminosità all'inizio della rampa
	bright     float64
	identUntil time.Time
}

// Manager collega le finestre di uscita ai visivi delle cue.
type Manager struct {
	src     Source
	newR    func(native uintptr) (Renderer, error)
	mu      sync.Mutex
	outs    map[string]*output
	onAir   map[string]string // finestra → cue (per la UI)
	stop    chan struct{}
	stopped sync.WaitGroup
}

// NewManager crea un gestore. newRenderer crea un renderer per l'handle
// nativo di una finestra; con newRenderer nil (libVLC assente) le finestre
// restano allo sfondo.
func NewManager(src Source, newRenderer func(native uintptr) (Renderer, error)) *Manager {
	return &Manager{src: src, newR: newRenderer, outs: map[string]*output{}, onAir: map[string]string{}}
}

// VLCRenderer restituisce il costruttore di renderer libVLC (nil, err se la
// libreria non c'è).
func VLCRenderer() (func(native uintptr) (Renderer, error), *vlc.Lib, error) {
	lib, err := vlc.Load()
	if err != nil {
		return nil, nil, err
	}
	return func(native uintptr) (Renderer, error) {
		p, err := lib.NewPlayer()
		if err != nil {
			return nil, err
		}
		p.SetDrawable(native)
		return p, nil
	}, lib, nil
}

// Available dice se i visivi si possono mostrare.
func (m *Manager) Available() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.newR != nil
}

// Start avvia l'aggiornamento a TickRate.
func (m *Manager) Start() {
	m.stop = make(chan struct{})
	m.stopped.Add(1)
	go func() {
		defer m.stopped.Done()
		t := time.NewTicker(time.Second / TickRate)
		defer t.Stop()
		for {
			select {
			case <-m.stop:
				return
			case now := <-t.C:
				m.Tick(now)
			}
		}
	}()
}

// Close ferma l'aggiornamento e libera i renderer.
func (m *Manager) Close() {
	if m.stop != nil {
		close(m.stop)
		m.stopped.Wait()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, o := range m.outs {
		if o.r != nil {
			o.r.Release()
		}
		delete(m.outs, id)
	}
}

// Attach collega la finestra di uscita id (appena mostrata) al suo handle
// nativo; w×h è la dimensione in pixel.
func (m *Manager) Attach(id string, native uintptr, w, h int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old := m.outs[id]; old != nil && old.r != nil {
		old.r.Release()
	}
	o := &output{w: w, h: h, native: native}
	m.outs[id] = o
	m.createLocked(id, o)
}

func (m *Manager) createLocked(id string, o *output) {
	if m.newR == nil || o.native == 0 || o.r != nil {
		return
	}
	r, err := m.newR(o.native)
	if err != nil {
		slog.Error("finestra di uscita", "id", id, "err", err)
		return
	}
	o.r = r
}

// SetRenderer imposta il costruttore dei renderer quando libVLC è caricata
// (in background: ci mette qualche secondo); le finestre già collegate lo
// usano subito.
func (m *Manager) SetRenderer(newRenderer func(native uintptr) (Renderer, error)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.newR = newRenderer
	for id, o := range m.outs {
		m.createLocked(id, o)
		o.cue, o.phase = "", phaseIdle // si ricarica al prossimo tick
	}
}

// Detach scollega una finestra (nascosta o eliminata).
func (m *Manager) Detach(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o := m.outs[id]; o != nil && o.r != nil {
		o.r.Release()
	}
	delete(m.outs, id)
	delete(m.onAir, id)
}

// Resize comunica la nuova dimensione della finestra (per l'adattamento).
func (m *Manager) Resize(id string, w, h int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o := m.outs[id]; o != nil && (o.w != w || o.h != h) {
		o.w, o.h = w, h
		if o.r != nil && o.cue != "" {
			o.r.SetFit(o.fit, w, h)
		}
	}
}

// Identify mostra text sul visivo in onda per 3 s (senza visivo lo mostra la
// finestra stessa).
func (m *Manager) Identify(id, text string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o := m.outs[id]; o != nil && o.r != nil && o.cue != "" {
		o.r.Marquee(text, max(o.h/8, 24))
		o.identUntil = time.Now().Add(identifyTime)
	}
}

// OnAir restituisce la cue in onda su ogni finestra collegata.
func (m *Manager) OnAir() map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]string, len(m.onAir))
	for k, v := range m.onAir {
		out[k] = v
	}
	return out
}

// Tick aggiorna tutte le finestre.
func (m *Manager) Tick(now time.Time) {
	visuals := m.src()
	m.mu.Lock()
	defer m.mu.Unlock()
	byOut := map[string][]core.VisualState{}
	for _, v := range visuals {
		byOut[v.OutputID] = append(byOut[v.OutputID], v)
	}
	for id, o := range m.outs {
		m.tickOutput(id, o, byOut[id], now)
	}
}

func (m *Manager) tickOutput(id string, o *output, vis []core.VisualState, now time.Time) {
	if !o.identUntil.IsZero() && now.After(o.identUntil) {
		o.identUntil = time.Time{}
		if o.r != nil {
			o.r.Marquee("", 0)
		}
	}
	var want *core.VisualState
	var cur *core.VisualState
	for i := range vis {
		v := &vis[i]
		if v.CueID == o.cue {
			cur = v
		}
		// Una cue che si sta fermando non torna in onda se non c'è già.
		if v.Stopping && v.CueID != o.cue {
			continue
		}
		if want == nil || v.Seq > want.Seq {
			want = v
		}
	}

	switch {
	case want == nil:
		// Nessuna cue: finita o fermata di colpo. Si torna allo sfondo.
		m.unload(id, o)
		return
	case o.phase == phaseOut:
		o.next = *want
		x := ramp(now, o.t0, o.dur)
		m.setBright(o, o.from*(1-x)*envOf(cur, 1))
		if x >= 1 {
			m.load(id, o, *want)
			o.phase, o.t0, o.from = phaseIn, now, 0
			m.setBright(o, 0)
		}
		return
	case want.CueID != o.cue:
		half := time.Duration(want.FadeIn / 2 * float64(time.Second))
		if o.cue != "" && cur != nil && half > 0 && o.bright > 0 {
			o.phase, o.t0, o.dur, o.from, o.next = phaseOut, now, half, o.bright, *want
			return
		}
		m.load(id, o, *want)
		o.phase = phaseShowing
		if o.cue != "" && half > 0 { // c'era un visivo già al nero: sale nella seconda metà
			o.phase, o.t0, o.dur = phaseIn, now, half
		}
	}

	// Visivo in onda.
	b := want.Envelope
	if o.phase == phaseIn {
		if x := ramp(now, o.t0, o.dur); x < 1 {
			b = x // la rampa di ingresso comanda finché non finisce
		} else {
			o.phase = phaseShowing
		}
	}
	m.setBright(o, b)
	if o.r != nil && want.Paused != o.paused {
		o.r.SetPause(want.Paused)
	}
	o.paused = want.Paused
}

func envOf(v *core.VisualState, def float64) float64 {
	if v == nil {
		return def
	}
	return v.Envelope
}

func ramp(now, t0 time.Time, d time.Duration) float64 {
	if d <= 0 {
		return 1
	}
	return math.Min(float64(now.Sub(t0))/float64(d), 1)
}

func (m *Manager) setBright(o *output, b float64) {
	b = math.Min(math.Max(b, 0), 1)
	if o.r != nil && math.Abs(b-o.bright) > 0.002 {
		o.r.SetBrightness(float32(b))
	}
	o.bright = b
}

func (m *Manager) load(id string, o *output, v core.VisualState) {
	o.cue, o.file, o.fit, o.paused = v.CueID, v.File, v.Fit, false
	o.bright = -1 // forza l'impostazione
	m.onAir[id] = v.CueID
	if o.r == nil {
		return
	}
	if err := o.r.Load(v.File, v.Kind == show.VisualImage); err != nil {
		slog.Error("visivo", "file", v.File, "err", err)
		return
	}
	o.r.SetFit(v.Fit, o.w, o.h)
	o.r.SetBrightness(float32(math.Max(v.Envelope, 0)))
	if err := o.r.Play(); err != nil {
		slog.Error("visivo", "file", v.File, "err", err)
	}
}

func (m *Manager) unload(id string, o *output) {
	if o.cue == "" && o.phase == phaseIdle {
		return
	}
	if o.r != nil {
		o.r.Stop()
	}
	o.cue, o.phase, o.bright, o.paused = "", phaseIdle, 0, false
	delete(m.onAir, id)
}

// Debug descrive lo stato delle finestre (diagnostica di sviluppo): per ogni
// finestra collegata, cue in onda, fase e luminosità, e il renderer.
func (m *Manager) Debug(f func(id, cue string, phase int, bright float64, r Renderer)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, o := range m.outs {
		f(id, o.cue, int(o.phase), o.bright, o.r)
	}
}
