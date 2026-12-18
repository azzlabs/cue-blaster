// Package video mostra i visivi delle cue nelle finestre di uscita (vedi
// specs/08-video.md): sceglie cosa va in onda su ogni finestra, fa il cambio
// via nero e segue le dissolvenze della traccia della cue.
package video

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"math"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/video/vlc"
)

// TickRate è la frequenza di aggiornamento delle finestre (luminosità).
const TickRate = 60

// identifyTime è quanto resta il nome con "Identifica".
const identifyTime = 3 * time.Second

// Sincronizzazione del video sul clock audio (vedi
// specs/08-video.md#sincronizzazione).
const (
	syncEvery   = 500 * time.Millisecond
	syncOK      = 40.0  // ms: scarto tollerato
	syncSettled = 15.0  // ms: con la velocità corretta, scarto a cui si torna a 1
	syncSeek    = 200.0 // ms: oltre si salta alla posizione dell'audio
	syncRate    = 0.02  // correzione morbida della velocità
	// seekLead compensa il ritardo con cui il video riparte dopo un salto.
	seekLead = 50.0 // ms
	// startLead compensa il ritardo di avvio di un video non pre-caricato.
	startLead = 0.1 // s
	// minStartSeek: sotto questa posizione un video parte dall'inizio.
	minStartSeek = 0.5 // s
	// Attesa minima e massima fra due salti: se un salto non basta (il
	// decoder non tiene il passo) saltare di nuovo blocca il video ancora di
	// più; nell'attesa si corregge solo con la velocità.
	seekBackoffMin = 2 * time.Second
	seekBackoffMax = 16 * time.Second
)

// Renderer disegna i visivi in una finestra (libVLC, o un finto nei test).
type Renderer interface {
	// Load prepara un file; start è il punto di partenza di un video (s);
	// loop lo fa ripartire da capo alla fine.
	Load(path string, image bool, start float64, loop bool) error
	Play() error
	Stop()
	SetPause(on bool)
	SetBrightness(b float32)
	SetFit(fit string, w, h int)
	Marquee(text string, size int)
	// Time è la posizione del video (ms; -1 senza media). libVLC la
	// aggiorna a scatti (circa ogni 500 ms): il gestore la interpola.
	Time() int64
	SetTime(ms int64)
	SetRate(r float32)
	// Playing dice se il video è partito (aperto e bufferizzato).
	Playing() bool
	Release()
}

// View è la superficie della finestra di uscita in cui disegna il renderer
// (winctl.VideoView, con le chiamate portate sul thread della UI): il
// gestore la sposta secondo l'inquadratura e la mostra solo quando c'è un
// visivo (vedi specs/08-video.md#inquadratura-e-luminosità).
type View interface {
	// Handle è l'handle nativo per il renderer (0 = non disponibile).
	Handle() uintptr
	// SetRect posiziona il visivo in frazioni della finestra (origine in alto
	// a sinistra); va riapplicato quando la finestra cambia dimensioni.
	SetRect(x, y, w, h float64)
	SetVisible(on bool)
	// Fades dice se la vista sa fare la dissolvenza al nero da sé
	// (SetOpacity, esatta): allora il filtro del renderer non si usa.
	Fades() bool
	SetOpacity(a float64)
	// Handle2 è la seconda vista, sopra la prima (0 = non c'è), con la sua
	// opacità: serve alla dissolvenza incrociata dello slideshow.
	Handle2() uintptr
	SetOpacity2(a float64)
}

// Source fornisce le cue visive attive (core.Core.Visuals) e quelle da
// pre-caricare (core.Core.NextVisuals).
type Source func() (active, next []core.VisualState)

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
	view       View
	frame      show.Framing // inquadratura applicata alla vista
	shown      bool         // vista visibile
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
	background bool // la finestra ha un'immagine di sfondo: niente pre-caricamento

	video bool // in onda c'è un video (sincronizzato)
	// Stima della posizione del video: ultimo valore di Time() e quando è
	// cambiato; seen dice se dall'ultimo salto è cambiato almeno una volta.
	vLast     int64
	vAt       time.Time
	vSeen     bool
	rate      float64
	nextCheck time.Time
	// Salti: non prima di seekAfter; backoff raddoppia a ogni salto che non
	// rientra e si azzera quando il video è in sincronia.
	seekAfter time.Time
	backoff   time.Duration
	lagWarned bool

	// Pre-caricamento: cue video pronta in pausa sul punto di inizio.
	pre       string
	preFile   string
	prePaused bool

	// Slideshow con dissolvenza incrociata (vedi
	// specs/08-video.md#slideshow-m11f): r2 disegna nella seconda vista,
	// sopra la prima; file2 è la sua immagine. two: lo slideshow usa i due
	// player; cur è il player dell'immagine corrente (0 = r, 1 = r2) e sx
	// l'avanzamento della dissolvenza verso l'altro.
	r2    Renderer
	file2 string
	two   bool
	cur   int
	sx    float64
	alpha [2]float64 // ultime opacità impostate sulle due viste
}

// Manager collega le finestre di uscita ai visivi delle cue.
type Manager struct {
	src   Source
	newR  func(native uintptr) (Renderer, error)
	mu    sync.Mutex
	outs  map[string]*output
	bgs   map[string]bool             // finestre con un'immagine di sfondo
	drops map[string]core.VisualState // sfondo della collezione attiva, per finestra
	onAir map[string]string           // finestra → cue
	// mirrors: finestra specchio → originale (vedi SetMirrors).
	mirrors map[string]string
	// air è la copia di onAir letta dalla UI e latency il ritardo dell'uscita
	// audio (bit di un float64, s): senza lock, perché Tick tiene mu durante
	// chiamate a libVLC che possono durare decine di ms (e su macOS aspettare
	// il thread principale, cioè la UI stessa).
	air     atomic.Pointer[map[string]string]
	latency atomic.Uint64
	syncLog bool // CUEBLASTER_SYNCLOG: registra i controlli di sincronia
	stop    chan struct{}
	stopped sync.WaitGroup
}

// NewManager crea un gestore. newRenderer crea un renderer per l'handle
// nativo di una finestra; con newRenderer nil (libVLC assente) le finestre
// restano allo sfondo.
func NewManager(src Source, newRenderer func(native uintptr) (Renderer, error)) *Manager {
	return &Manager{src: src, newR: newRenderer, outs: map[string]*output{}, bgs: map[string]bool{}, drops: map[string]core.VisualState{},
		onAir: map[string]string{}, syncLog: os.Getenv("CUEBLASTER_SYNCLOG") != ""}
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
		o.release()
		delete(m.outs, id)
	}
}

// Attach collega la finestra di uscita id (appena mostrata) alla sua vista;
// w×h è la dimensione in pixel. view nil: la finestra resta allo sfondo.
func (m *Manager) Attach(id string, view View, w, h int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old := m.outs[id]; old != nil {
		old.release()
	}
	o := &output{w: w, h: h, view: view, background: m.bgs[id], rate: 1}
	m.outs[id] = o
	m.placeLocked(o, show.DefaultFraming, true)
	m.createLocked(id, o)
}

func (m *Manager) createLocked(id string, o *output) {
	if m.newR == nil || o.view == nil || o.view.Handle() == 0 || o.r != nil {
		return
	}
	r, err := m.newR(o.view.Handle())
	if err != nil {
		slog.Error("finestra di uscita", "id", id, "err", err)
		return
	}
	o.r = r
	// Il secondo player (dissolvenza incrociata) solo dove le viste hanno
	// un'opacità vera: altrove lo slideshow cambia immagine via nero.
	if h2 := o.view.Handle2(); h2 != 0 && o.view.Fades() {
		if r2, err := m.newR(h2); err != nil {
			slog.Warn("finestra di uscita: secondo player", "id", id, "err", err)
		} else {
			o.r2 = r2
		}
	}
}

// release libera i player della finestra.
func (o *output) release() {
	if o.r != nil {
		o.r.Release()
	}
	if o.r2 != nil {
		o.r2.Release()
	}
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
		o.cue, o.phase, o.pre = "", phaseIdle, "" // si ricarica al prossimo tick
	}
}

// SetMirrors imposta le finestre specchio (specchio → originale): uno
// specchio mostra quello che va sull'originale, con il suo player
// sincronizzato per conto suo (vedi specs/08-video.md#uscite-specchio-m11e).
func (m *Manager) SetMirrors(mirrors map[string]string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mirrors = maps.Clone(mirrors)
}

// SetLatency imposta il ritardo dell'uscita audio (s): il video mostra la
// posizione che si sta sentendo, non quella appena mixata.
func (m *Manager) SetLatency(s float64) {
	m.latency.Store(math.Float64bits(max(s, 0)))
}

func (m *Manager) latencyS() float64 { return math.Float64frombits(m.latency.Load()) }

// SetBackground dice se la finestra id ha un'immagine di sfondo: in quel caso
// non si pre-caricano video (coprirebbero lo sfondo con il nero).
func (m *Manager) SetBackground(id string, has bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bgs[id] = has
	if o := m.outs[id]; o != nil {
		o.background = has
		if has {
			m.dropPreload(o)
		}
	}
}

// backdropFade è la salita dal nero dello sfondo della collezione.
const backdropFade = 1.0 // s (metà salita, come per un cambio di visivo)

// SetBackdrops imposta gli sfondi della collezione attiva, per finestra
// (vedi specs/08-video.md#sfondo-della-collezione): si vedono quando sulla
// finestra non c'è nessuna cue visiva.
func (m *Manager) SetBackdrops(bs []core.Backdrop) {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.drops)
	for _, b := range bs {
		m.drops[b.OutputID] = core.VisualState{
			CueID: "backdrop:" + b.File, OutputID: b.OutputID, Kind: b.Kind, File: b.File, Fit: b.Fit,
			Envelope: 1, FadeIn: backdropFade, Backdrop: true, Framing: b.Framing, Brightness: 1,
		}
	}
}

// Detach scollega una finestra (nascosta o eliminata).
func (m *Manager) Detach(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o := m.outs[id]; o != nil {
		o.release()
	}
	delete(m.outs, id)
	m.setAirLocked(id, "")
}

// Resize comunica la nuova dimensione della finestra (per l'adattamento).
func (m *Manager) Resize(id string, w, h int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o := m.outs[id]; o != nil && (o.w != w || o.h != h) {
		o.w, o.h = w, h
		m.placeLocked(o, o.frame, true)
		if o.r != nil && (o.cue != "" || o.pre != "") {
			o.r.SetFit(o.fit, o.w, o.h)
		}
		if o.two && o.file2 != "" {
			o.r2.SetFit(o.fit, o.w, o.h)
		}
	}
}

// placeLocked applica l'inquadratura f alla vista (force: anche se non è
// cambiata, es. dopo un ridimensionamento).
func (m *Manager) placeLocked(o *output, f show.Framing, force bool) {
	f = f.Clamp()
	if o.view == nil || (!force && f == o.frame) {
		o.frame = f
		return
	}
	o.frame = f
	o.view.SetRect(f.Rect())
}

// showViewLocked mostra la vista quando c'è qualcosa da disegnare: un
// visivo in onda o un video pre-caricato (al nero).
func (m *Manager) showViewLocked(o *output) {
	on := o.r != nil && (o.cue != "" || o.pre != "")
	if o.view != nil && on != o.shown {
		o.view.SetVisible(on)
	}
	o.shown = on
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
// Non aspetta il gestore: si può chiamare dal thread della UI.
func (m *Manager) OnAir() map[string]string {
	out := map[string]string{}
	if p := m.air.Load(); p != nil {
		for k, v := range *p {
			out[k] = v
		}
	}
	return out
}

// setAirLocked aggiorna la cue in onda sulla finestra id ("" = nessuna) e
// pubblica la copia per la UI.
func (m *Manager) setAirLocked(id, cue string) {
	if m.onAir[id] == cue {
		return
	}
	if cue == "" {
		delete(m.onAir, id)
	} else {
		m.onAir[id] = cue
	}
	cp := make(map[string]string, len(m.onAir))
	for k, v := range m.onAir {
		cp[k] = v
	}
	m.air.Store(&cp)
}

// Tick aggiorna tutte le finestre.
func (m *Manager) Tick(now time.Time) {
	visuals, next := m.src()
	m.mu.Lock()
	defer m.mu.Unlock()
	byOut := map[string][]core.VisualState{}
	for _, v := range visuals {
		byOut[v.OutputID] = append(byOut[v.OutputID], v)
	}
	nextOf := map[string]*core.VisualState{}
	for i := range next {
		if nextOf[next[i].OutputID] == nil {
			nextOf[next[i].OutputID] = &next[i]
		}
	}
	for id, b := range m.drops {
		byOut[id] = append(byOut[id], b)
	}
	for id, o := range m.outs {
		src := id // i visivi sono indicati sugli originali
		if orig := m.mirrors[id]; orig != "" {
			src = orig
		}
		m.tickOutput(id, o, byOut[src], now)
		if o.cue == "" && o.phase == phaseIdle {
			m.preload(o, nextOf[src])
		}
		m.showViewLocked(o)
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
			m.load(id, o, *want, now)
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
		m.load(id, o, *want, now)
		o.phase = phaseShowing
		if o.cue != "" && half > 0 { // c'era un visivo già al nero: sale nella seconda metà
			o.phase, o.t0, o.dur = phaseIn, now, half
		}
	}

	// Slideshow (M11f-1): il cambio d'immagine passa dal nero, metà
	// dissolvenza a scendere e metà a salire.
	slide := 1.0
	switch {
	case want.Kind == show.VisualSlideshow && o.r2 != nil:
		m.slideTwo(o, want)
	case want.Kind == show.VisualSlideshow:
		file := want.File
		if want.NextFile != "" && want.Cross > 0 {
			if want.Cross < 0.5 {
				slide = 1 - 2*want.Cross
			} else {
				file, slide = want.NextFile, 2*want.Cross-1
			}
		}
		if file != o.file {
			m.swapImage(o, file)
		}
	}

	// Visivo in onda: luminosità = inviluppo × luminosità della cue;
	// l'inquadratura segue le modifiche dall'inspector.
	lvl := want.Brightness * slide
	b := want.Envelope * lvl
	if o.phase == phaseIn {
		if x := ramp(now, o.t0, o.dur); x < 1 {
			b = x * lvl // la rampa di ingresso comanda finché non finisce
		} else {
			o.phase = phaseShowing
		}
	}
	m.setBright(o, b)
	m.placeLocked(o, want.Framing, false)
	if o.r != nil && want.Paused != o.paused {
		o.r.SetPause(want.Paused)
		o.vSeen, o.vLast = false, -1 // alla ripresa la stima riparte
		o.nextCheck = now.Add(syncEvery)
	}
	o.paused = want.Paused
	if o.video && !o.paused && o.phase != phaseOut {
		m.sync(o, want.FilePos, now)
	}
}

// videoPos stima la posizione del video (ms): l'ultimo valore letto più il
// tempo trascorso da quando è cambiato.
func (o *output) videoPos(now time.Time) (float64, bool) {
	t := o.r.Time()
	if t < 0 {
		return 0, false
	}
	if t != o.vLast {
		// Il primo valore dopo un caricamento è quello di partenza, non un
		// aggiornamento: conta solo un cambio rispetto a un valore noto.
		o.vSeen = o.vSeen || o.vLast >= 0
		o.vLast, o.vAt = t, now
	}
	if !o.vSeen {
		return 0, false
	}
	return float64(t) + float64(now.Sub(o.vAt))/float64(time.Millisecond)*o.rate, true
}

// sync confronta la posizione del video con quella dell'audio (filePos,
// secondi nel file) e la corregge: velocità ±2 % per scarti piccoli, salto
// per quelli grandi.
func (m *Manager) sync(o *output, filePos float64, now time.Time) {
	if o.r == nil {
		return
	}
	pos, ok := o.videoPos(now) // aggiorna la stima a ogni tick
	if !ok || now.Before(o.nextCheck) {
		return
	}
	o.nextCheck = now.Add(syncEvery)
	audio := max(filePos-m.latencyS(), 0) * 1000
	diff := pos - audio // > 0: il video è avanti
	rate := o.rate
	if m.syncLog {
		slog.Info("sync", "cue", o.cue, "audio_ms", int(audio), "video_ms", int(pos), "scarto_ms", int(diff), "velocità", rate)
	}
	switch {
	case math.Abs(diff) > syncSeek && now.Before(o.seekAfter):
		// Il salto precedente non è bastato: un altro adesso fermerebbe di
		// nuovo il video (si riparte dal fotogramma chiave). Si corregge con
		// la velocità fino alla fine dell'attesa.
		rate = 1 - math.Copysign(syncRate, diff)
	case math.Abs(diff) > syncSeek:
		o.r.SetTime(int64(audio + seekLead))
		o.vLast, o.vSeen = int64(audio+seekLead), false
		o.nextCheck = now.Add(syncEvery + 200*time.Millisecond)
		rate = 1
		o.backoff = min(max(2*o.backoff, seekBackoffMin), seekBackoffMax)
		o.seekAfter = now.Add(o.backoff)
		if o.backoff == seekBackoffMax && !o.lagWarned {
			o.lagWarned = true
			slog.Warn("video fuori sincronia: il decoder non tiene il passo", "cue", o.cue, "scarto_ms", int(diff))
		}
	case math.Abs(diff) > syncOK:
		rate = 1 - math.Copysign(syncRate, diff)
	case math.Abs(diff) < syncSettled || (rate-1)*diff > 0: // rientrato (o superato)
		rate = 1
	}
	if math.Abs(diff) <= syncOK {
		o.backoff, o.seekAfter = 0, time.Time{}
	}
	if rate != o.rate {
		o.r.SetRate(float32(rate))
		o.rate = rate
	}
}

// preload pre-carica il video della prossima cue su una finestra libera e lo
// ferma sul punto di inizio, al nero (vedi specs/08-video.md#sincronizzazione).
func (m *Manager) preload(o *output, v *core.VisualState) {
	if o.r == nil || o.background || v == nil {
		m.dropPreload(o)
		return
	}
	if o.pre != v.CueID || o.preFile != v.File {
		if err := o.r.Load(v.File, false, v.FilePos, false); err != nil {
			slog.Error("pre-caricamento", "file", v.File, "err", err)
			m.dropPreload(o)
			return
		}
		m.placeLocked(o, v.Framing, false)
		o.r.SetFit(v.Fit, o.w, o.h)
		m.applyBright(o, 0)
		o.bright = 0
		if err := o.r.Play(); err != nil {
			m.dropPreload(o)
			return
		}
		o.pre, o.preFile, o.prePaused, o.fit = v.CueID, v.File, false, v.Fit
		return
	}
	if !o.prePaused && o.r.Playing() {
		o.r.SetPause(true)
		o.r.SetTime(int64(v.FilePos * 1000))
		o.prePaused = true
	}
}

// dropPreload toglie il video pre-caricato.
func (m *Manager) dropPreload(o *output) {
	if o.pre == "" {
		return
	}
	o.pre, o.preFile, o.prePaused = "", "", false
	if o.r != nil && o.cue == "" {
		o.r.Stop()
	}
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
	if math.Abs(b-o.bright) > 0.002 {
		m.applyBright(o, b)
	}
	o.bright = b
}

// applyBright porta il visivo a luminosità b: con l'opacità della vista
// sopra il nero dove c'è (macOS, esatta per ogni contenuto), altrimenti con
// il filtro del renderer. Con i due player di uno slideshow b si divide tra
// le due immagini secondo la dissolvenza.
func (m *Manager) applyBright(o *output, b float64) {
	switch {
	case o.view != nil && o.view.Fades():
		var w [2]float64 // peso di ciascuna vista sul nero
		if o.two {
			w[o.cur], w[1-o.cur] = b*(1-o.sx), b*o.sx
		} else {
			w[0] = b
		}
		a := slideAlphas(w)
		if a[0] != o.alpha[0] || o.bright < 0 {
			o.view.SetOpacity(a[0])
		}
		if o.r2 != nil && (a[1] != o.alpha[1] || o.bright < 0) {
			o.view.SetOpacity2(a[1])
		}
		o.alpha = a
	case o.r != nil:
		o.r.SetBrightness(float32(b))
	}
}

// slideAlphas trasforma i pesi delle due immagini (quanto deve valere
// ciascuna sul nero, somma ≤ 1) nelle opacità delle due viste, con la
// seconda sopra la prima: a1 = w1 e a0·(1−a1) = w0. Così la somma è esatta
// anche con l'inviluppo o la luminosità sotto il 100 %.
func slideAlphas(w [2]float64) [2]float64 {
	a1 := min(max(w[1], 0), 1)
	a0 := 0.0
	if a1 < 1 {
		a0 = min(max(w[0]/(1-a1), 0), 1)
	}
	return [2]float64{a0, a1}
}

// slideTwo prepara i due player per lo slideshow in onda: l'immagine
// corrente in uno, la successiva (pre-caricata, invisibile finché non parte
// la dissolvenza) nell'altro. La luminosità la divide applyBright.
func (m *Manager) slideTwo(o *output, v *core.VisualState) {
	files := [2]string{o.file, o.file2}
	cur := slices.Index(files[:], v.File)
	if cur < 0 { // prima immagine, o dopo un salto
		cur = 0
		if v.NextFile != "" && files[0] == v.NextFile {
			cur = 1
		}
		m.loadSlot(o, cur, v.File)
	}
	if v.NextFile != "" && files[1-cur] != v.NextFile {
		m.loadSlot(o, 1-cur, v.NextFile)
	}
	sx := 0.0
	if v.NextFile != "" {
		sx = v.Cross
	}
	if !o.two || cur != o.cur || math.Abs(sx-o.sx) > 0.002 {
		o.bright = -1 // la divisione è cambiata: si riapplica
	}
	o.two, o.cur, o.sx = true, cur, sx
}

// loadSlot carica un'immagine nel player i (0 = r, 1 = r2), invisibile
// finché applyBright non le dà un peso.
func (m *Manager) loadSlot(o *output, i int, file string) {
	r := o.r
	if i == 1 {
		r = o.r2
	}
	if i == 0 {
		o.file = file
	} else {
		o.file2 = file
	}
	o.bright = -1
	if r == nil {
		return
	}
	if err := r.Load(file, true, 0, false); err != nil {
		slog.Error("slideshow", "file", file, "err", err)
		return
	}
	r.SetFit(o.fit, o.w, o.h)
	if err := r.Play(); err != nil {
		slog.Error("slideshow", "file", file, "err", err)
	}
}

// dropTwo lascia la modalità a due player: il secondo si ferma e la sua
// vista torna trasparente.
func (m *Manager) dropTwo(o *output) {
	if !o.two && o.file2 == "" {
		return
	}
	o.two, o.cur, o.sx = false, 0, 0
	if o.r2 != nil && o.file2 != "" {
		o.r2.Stop()
	}
	o.file2 = ""
	if o.view != nil && o.r2 != nil {
		o.view.SetOpacity2(0)
	}
	o.alpha[1] = 0
}

func (m *Manager) load(id string, o *output, v core.VisualState, now time.Time) {
	m.dropTwo(o)
	preloaded := o.pre == v.CueID && o.preFile == v.File && o.prePaused
	o.pre, o.preFile, o.prePaused = "", "", false
	o.cue, o.file, o.fit, o.paused = v.CueID, v.File, v.Fit, false
	isVideo := v.Kind == show.VisualVideo
	o.video = isVideo && !v.Backdrop // lo sfondo non segue l'audio
	o.bright = -1                    // forza l'impostazione
	o.vSeen, o.vLast, o.nextCheck = false, -1, now.Add(syncEvery)
	o.backoff, o.seekAfter, o.lagWarned = 0, time.Time{}, false
	if v.Backdrop {
		m.setAirLocked(id, "")
	} else {
		m.setAirLocked(id, v.CueID)
	}
	m.placeLocked(o, v.Framing, false)
	if o.r == nil {
		return
	}
	if o.rate != 1 {
		o.r.SetRate(1)
		o.rate = 1
	}
	if m.syncLog {
		slog.Info("sync: in onda", "cue", v.CueID, "pre-caricato", preloaded, "pos", v.FilePos)
	}
	bright := math.Max(v.Envelope*v.Brightness, 0)
	if preloaded { // basta sbloccarlo
		o.r.SetFit(v.Fit, o.w, o.h)
		m.applyBright(o, bright)
		o.bright = bright
		o.r.SetPause(false)
		return
	}
	start := 0.0
	if o.video {
		// Vicino all'inizio si parte da 0 senza salto: su alcuni formati
		// (MPEG-TS) il salto supera il primo fotogramma chiave e il video
		// resta nero fino al successivo. La sincronia recupera il ritardo.
		if s := max(v.FilePos-m.latencyS(), 0) + startLead; s >= minStartSeek {
			start = s
		}
	}
	if err := o.r.Load(v.File, !isVideo, start, v.Backdrop && isVideo); err != nil {
		slog.Error("visivo", "file", v.File, "err", err)
		return
	}
	o.r.SetFit(v.Fit, o.w, o.h)
	m.applyBright(o, bright)
	o.bright = bright
	if err := o.r.Play(); err != nil {
		slog.Error("visivo", "file", v.File, "err", err)
	}
}

// swapImage cambia l'immagine di uno slideshow in onda, senza toccare fase e
// stato della cue; la luminosità la reimposta il tick.
func (m *Manager) swapImage(o *output, file string) {
	o.file = file
	o.bright = -1 // forza l'impostazione
	if o.r == nil {
		return
	}
	if err := o.r.Load(file, true, 0, false); err != nil {
		slog.Error("slideshow", "file", file, "err", err)
		return
	}
	o.r.SetFit(o.fit, o.w, o.h)
	m.applyBright(o, 0)
	if err := o.r.Play(); err != nil {
		slog.Error("slideshow", "file", file, "err", err)
	}
}

func (m *Manager) unload(id string, o *output) {
	if o.cue == "" && o.phase == phaseIdle {
		return
	}
	m.dropTwo(o)
	if o.r != nil {
		o.r.Stop()
		if o.rate != 1 {
			o.r.SetRate(1)
		}
	}
	o.cue, o.phase, o.bright, o.paused, o.video, o.rate = "", phaseIdle, 0, false, false, 1
	m.setAirLocked(id, "")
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

// Tools restituisce gli strumenti per le cue video del nucleo (estrazione
// dell'audio e durata) basati su libVLC.
func Tools(lib *vlc.Lib) core.VideoTools {
	return core.VideoTools{
		Extract: func(src, dst string, progress func(float64)) (float64, bool, error) {
			in, err := lib.ExtractAudio(context.Background(), src, dst, progress)
			if errors.Is(err, vlc.ErrNoAudio) {
				return in.Duration, false, nil
			}
			return in.Duration, err == nil, err
		},
		Probe: func(path string) (float64, error) {
			in, err := lib.Probe(context.Background(), path)
			return in.Duration, err
		},
	}
}
