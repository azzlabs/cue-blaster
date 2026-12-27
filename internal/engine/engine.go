package engine

import (
	"errors"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/azzlabs/cue-blaster/internal/dsp"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// MaxVoices è il numero massimo di voci contemporanee.
const MaxVoices = 64

// maxBlockFrames è il blocco massimo elaborato in una volta dal mixer.
const maxBlockFrames = 4096

// EventKind è il tipo di un evento del motore.
type EventKind uint8

// Tipi di evento.
const (
	EventStarted EventKind = iota // la voce è entrata nel mixer
	EventMark                     // la voce ha raggiunto un marcatore (Event.Mark)
	EventEnded                    // la voce è finita (Event.Reason, Event.Err)
)

// Event è un evento emesso dal motore.
type Event struct {
	Kind   EventKind
	Voice  VoiceID
	Mark   int
	Reason EndReason
	Err    error
}

// VoiceStatus è lo stato pubblicato di una voce.
type VoiceStatus struct {
	ID        VoiceID
	State     VoiceState
	Position  float64 // secondi dall'inizio della clip
	Length    float64 // secondi
	Peak      float64 // picco lineare dall'ultima lettura
	Reduction float64 // riduzione massima del compressore in dB dall'ultima lettura
	Underruns uint64
	// Envelope è la posizione nella dissolvenza (0 = silenzio, 1 = piena),
	// lineare nel tempo: la segue la luminosità dei visivi.
	Envelope float64
}

// ErrNoVoice indica una voce inesistente o già finita.
var ErrNoVoice = i18n.NewError("err.no_voice")

type cmdKind uint8

const (
	cmdStart cmdKind = iota
	cmdStop
	cmdCut
	cmdPause
	cmdResume
	cmdGain
	cmdLoop
	cmdSeek
	cmdStopAll
	cmdCutAll
	cmdComp
	cmdEQ
)

type command struct {
	kind   cmdKind
	v      *voice
	id     VoiceID
	frames int64 // durata (stop) o posizione (seek); <0 = default della voce
	value  float64
	flag   bool
	s      *stream
	comp   dsp.CompParams
	eq     dsp.EQGains
}

// Engine è il mixer multi-voce. Implementa Renderer: va collegato al bus di
// un'uscita con Bus.SetRenderer. Tutti i metodi pubblici sono sicuri da
// qualsiasi goroutine; Render va chiamato solo dal thread audio.
type Engine struct {
	rate    int
	preroll float64

	cmds     chan command
	internal chan Event   // thread audio → pump
	garbage  chan *stream // stream da fermare (thread audio → pump)
	events   chan Event   // pump → utente
	dropped  atomic.Uint64
	nextID   atomic.Uint64
	quit     chan struct{}
	pumpDone chan struct{}

	// Solo thread audio.
	voices  []*voice
	scratch []float32

	// Registro delle voci (lato controllo).
	mu      sync.Mutex
	reg     map[VoiceID]*voice
	streams map[*stream]struct{}
	closed  bool
}

// New crea un motore alla frequenza di campionamento indicata.
func New(sampleRate int) *Engine {
	e := &Engine{
		rate:     sampleRate,
		preroll:  PrerollSeconds,
		cmds:     make(chan command, 1024),
		internal: make(chan Event, 1024),
		garbage:  make(chan *stream, 256),
		events:   make(chan Event, 1024),
		quit:     make(chan struct{}),
		pumpDone: make(chan struct{}),
		voices:   make([]*voice, 0, MaxVoices),
		scratch:  make([]float32, maxBlockFrames*Channels),
		reg:      map[VoiceID]*voice{},
		streams:  map[*stream]struct{}{},
	}
	go e.pump()
	return e
}

// SampleRate restituisce la frequenza del motore.
func (e *Engine) SampleRate() int { return e.rate }

// SetPreroll cambia la durata decodificata in anticipo dalle clip preparate
// da ora in poi (usato dai test).
func (e *Engine) SetPreroll(seconds float64) { e.preroll = seconds }

// Events restituisce il canale degli eventi. Va letto: se si riempie, gli
// eventi in eccesso vengono scartati (vedi DroppedEvents).
func (e *Engine) Events() <-chan Event { return e.events }

// DroppedEvents conta gli eventi scartati.
func (e *Engine) DroppedEvents() uint64 { return e.dropped.Load() }

// Close ferma la lettura di tutte le voci. Il motore non va più usato.
func (e *Engine) Close() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	e.mu.Unlock()
	close(e.quit)
	<-e.pumpDone
	e.mu.Lock()
	for s := range e.streams {
		s.stop()
	}
	clear(e.streams)
	e.mu.Unlock()
}

// ---------------------------------------------------------------- comandi

// Start avvia una clip e restituisce l'id della voce.
func (e *Engine) Start(c *Clip, p VoiceParams) (VoiceID, error) {
	id := VoiceID(e.nextID.Add(1))
	length := c.Length()
	v := &voice{
		eng:     e,
		rateHz:  e.rate,
		id:      id,
		clip:    c,
		length:  length,
		loop:    p.Loop,
		curve:   p.Curve,
		gain:    dsp.NewRamp(dsp.DBToLinear(p.GainDB)),
		declick: dsp.NewRamp(1),
		env:     1,
	}
	cp := dsp.NeutralComp
	if p.Compressor != nil {
		cp = *p.Compressor
	}
	v.comp = dsp.NewCompressor(cp, e.rate)
	var eq dsp.EQGains
	if p.EQ != nil {
		eq = *p.EQ
	}
	v.eq = dsp.NewEQ(eq, e.rate)

	fadeIn, fadeOut := e.secondsToFrames(p.FadeIn), e.secondsToFrames(p.FadeOut)
	if p.FadeOutAtEnd && !p.Loop && fadeOut > 0 {
		if fadeIn+fadeOut > length { // cue troppo corta: i fade si scalano in proporzione
			scale := float64(length) / float64(fadeIn+fadeOut)
			fadeIn = int64(float64(fadeIn) * scale)
			fadeOut = length - fadeIn
		}
		v.atEnd, v.atEndOn = length-fadeOut, true
	}
	v.fadeOut = fadeOut
	v.loopPub.Store(p.Loop)
	if fadeIn > 0 {
		v.env, v.envVel = 0, 1/float64(fadeIn)
	}
	for _, m := range p.Marks {
		if f := e.secondsToFrames(m); f >= 0 && f <= length {
			v.marks = append(v.marks, f)
		}
	}
	slices.Sort(v.marks)

	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return 0, errors.New("motore chiuso")
	}
	v.stream = startStream(c, c.start+int64(len(c.preroll)/Channels), p.Loop, e.rate)
	e.streams[v.stream] = struct{}{}
	e.reg[id] = v
	e.mu.Unlock()

	e.cmds <- command{kind: cmdStart, v: v}
	return id, nil
}

// Stop ferma una voce con una dissolvenza di fade secondi; fade < 0 usa la
// dissolvenza di uscita della voce, fade = 0 equivale a Cut.
func (e *Engine) Stop(id VoiceID, fade float64) {
	frames := int64(-1)
	if fade >= 0 {
		frames = e.secondsToFrames(fade)
	}
	e.cmds <- command{kind: cmdStop, id: id, frames: frames}
}

// Cut ferma subito una voce (micro-rampa anti-click di 5 ms).
func (e *Engine) Cut(id VoiceID) { e.cmds <- command{kind: cmdCut, id: id} }

// Pause mette in pausa una voce (micro-rampa di 20 ms).
func (e *Engine) Pause(id VoiceID) { e.cmds <- command{kind: cmdPause, id: id} }

// Resume riprende una voce in pausa.
func (e *Engine) Resume(id VoiceID) { e.cmds <- command{kind: cmdResume, id: id} }

// SetGain cambia il volume di una voce, con una rampa di 50 ms.
func (e *Engine) SetGain(id VoiceID, db float64) {
	e.cmds <- command{kind: cmdGain, id: id, value: dsp.DBToLinear(db)}
}

// SetCompressor cambia i parametri del compressore di una voce (nil = spento:
// la riduzione in corso si rilascia senza salti).
func (e *Engine) SetCompressor(id VoiceID, p *dsp.CompParams) {
	cp := dsp.NeutralComp
	if p != nil {
		cp = *p
	}
	e.cmds <- command{kind: cmdComp, id: id, comp: cp}
}

// SetEQ cambia i guadagni dell'EQ di una voce (nil = spento).
func (e *Engine) SetEQ(id VoiceID, g *dsp.EQGains) {
	var eq dsp.EQGains
	if g != nil {
		eq = *g
	}
	e.cmds <- command{kind: cmdEQ, id: id, eq: eq}
}

// SetLoop attiva o disattiva il loop di una voce.
func (e *Engine) SetLoop(id VoiceID, on bool) { e.cmds <- command{kind: cmdLoop, id: id, flag: on} }

// StopAll ferma tutte le voci con una dissolvenza (fade < 0 = quella di ogni voce).
func (e *Engine) StopAll(fade float64) {
	frames := int64(-1)
	if fade >= 0 {
		frames = e.secondsToFrames(fade)
	}
	e.cmds <- command{kind: cmdStopAll, frames: frames}
}

// CutAll ferma subito tutte le voci.
func (e *Engine) CutAll() { e.cmds <- command{kind: cmdCutAll} }

// seekPrefill è quanto audio si aspetta nel nuovo stream prima di scambiarlo.
const (
	seekPrefillSeconds = 0.2
	seekPrefillTimeout = 300 * time.Millisecond
)

// Seek sposta una voce a seconds dall'inizio della clip. Apre un nuovo stream,
// aspetta che abbia dati e lo scambia con una micro-rampa.
func (e *Engine) Seek(id VoiceID, seconds float64) error {
	e.mu.Lock()
	v, ok := e.reg[id]
	if !ok || e.closed {
		e.mu.Unlock()
		return ErrNoVoice
	}
	c := v.clip
	pos := min(max(e.secondsToFrames(seconds), 0), c.Length()-1)
	s := startStream(c, c.start+pos, v.loopPub.Load(), e.rate)
	e.streams[s] = struct{}{}
	e.mu.Unlock()

	want := min(int(seekPrefillSeconds*float64(e.rate)), int(c.Length()-pos)) * Channels
	deadline := time.Now().Add(seekPrefillTimeout)
	for s.ring.available() < want && !s.eof.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	e.cmds <- command{kind: cmdSeek, id: id, s: s, frames: pos}
	return nil
}

// Voices restituisce lo stato delle voci attive. Legge e azzera i picchi.
func (e *Engine) Voices() []VoiceStatus { return e.voiceStatus(true) }

// Peek è come Voices ma non consuma picchi e riduzione (Peak e Reduction
// restano a zero): per chi legge lo stato spesso, come i visivi.
func (e *Engine) Peek() []VoiceStatus { return e.voiceStatus(false) }

func (e *Engine) voiceStatus(take bool) []VoiceStatus {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]VoiceStatus, 0, len(e.reg))
	for id, v := range e.reg {
		st := VoiceStatus{
			ID:        id,
			State:     VoiceState(v.statePub.Load()),
			Position:  e.framesToSeconds(v.posPub.Load()),
			Length:    e.framesToSeconds(v.length),
			Underruns: v.underrunPub.Load(),
			Envelope:  float64(math.Float32frombits(v.envPub.Load())),
		}
		if take {
			st.Peak = float64(math.Float32frombits(v.peakPub.Swap(0)))
			st.Reduction = float64(math.Float32frombits(v.grPub.Swap(0)))
		}
		out = append(out, st)
	}
	slices.SortFunc(out, func(a, b VoiceStatus) int { return int(a.ID) - int(b.ID) })
	return out
}

// ---------------------------------------------------------------- thread audio

// Render implementa Renderer.
func (e *Engine) Render(buf []float32) {
	clear(buf)
	e.drain()
	for off := 0; off < len(buf); off += maxBlockFrames * Channels {
		chunk := buf[off:min(len(buf), off+maxBlockFrames*Channels)]
		for _, v := range e.voices {
			v.process(chunk, e.scratch)
		}
		e.reap()
	}
}

func (e *Engine) find(id VoiceID) *voice {
	for _, v := range e.voices {
		if v.id == id && !v.done {
			return v
		}
	}
	return nil
}

func (e *Engine) drain() {
	for {
		select {
		case c := <-e.cmds:
			e.apply(c)
		default:
			return
		}
	}
}

func (e *Engine) apply(c command) {
	if c.kind == cmdStart {
		if len(e.voices) >= MaxVoices {
			c.v.finish(EndRejected, i18n.NewError("err.too_many_voices"))
			e.emit(Event{Kind: EventEnded, Voice: c.v.id, Reason: EndRejected, Err: c.v.err})
			e.retire(c.v.stream)
			return
		}
		e.voices = append(e.voices, c.v)
		e.emit(Event{Kind: EventStarted, Voice: c.v.id})
		return
	}
	if c.kind == cmdStopAll || c.kind == cmdCutAll {
		for _, v := range e.voices {
			e.stopVoice(v, c.kind == cmdCutAll, c.frames)
		}
		return
	}

	v := e.find(c.id)
	if v == nil {
		if c.s != nil {
			e.retire(c.s)
		}
		return
	}
	switch c.kind {
	case cmdStop:
		e.stopVoice(v, false, c.frames)
	case cmdCut:
		e.stopVoice(v, true, 0)
	case cmdPause:
		if !v.paused && v.declickDo == actNone {
			v.declickDo = actPause
			v.declick.Set(0, v.rampFrames(pauseRampSeconds))
		}
	case cmdResume:
		if v.paused || v.declickDo == actPause {
			v.paused = false
			v.declickDo = actNone
			v.declick.Set(1, v.rampFrames(pauseRampSeconds))
		}
	case cmdGain:
		v.gain.Set(c.value, v.rampFrames(gainRampSeconds))
	case cmdComp:
		v.comp.SetParams(c.comp)
	case cmdEQ:
		v.eq.SetGains(c.eq)
	case cmdLoop:
		v.loop = c.flag
		v.loopPub.Store(c.flag)
		v.stream.loop.Store(c.flag)
	case cmdSeek:
		if v.declickDo == actCut {
			e.retire(c.s)
			return
		}
		if v.pending != nil {
			e.retire(v.pending)
		}
		v.pending, v.pendPos = c.s, c.frames
		if v.paused {
			v.swapStream()
			return
		}
		if v.declickDo == actPause {
			return // si scambia a pausa fatta: la voce resta in pausa
		}
		v.declickDo = actSwap
		v.declick.Set(0, v.rampFrames(cutRampSeconds))
	}
}

func (e *Engine) stopVoice(v *voice, cut bool, frames int64) {
	if v.paused { // in pausa è già muta: finisce subito
		reason := EndStopped
		if cut {
			reason = EndCut
		}
		v.finish(reason, nil)
		return
	}
	if cut {
		v.cut(EndCut)
		return
	}
	if frames < 0 {
		frames = v.fadeOut
	}
	if frames <= 0 {
		v.cut(EndStopped)
		return
	}
	v.startFadeOut(frames, EndStopped)
}

// reap toglie dal mixer le voci finite (senza allocare).
func (e *Engine) reap() {
	j := 0
	for _, v := range e.voices {
		if !v.done {
			e.voices[j] = v
			j++
			continue
		}
		e.emit(Event{Kind: EventEnded, Voice: v.id, Reason: v.reason, Err: v.err})
		e.retire(v.stream)
		if v.pending != nil {
			e.retire(v.pending)
		}
	}
	clear(e.voices[j:])
	e.voices = e.voices[:j]
}

func (e *Engine) emit(ev Event) {
	select {
	case e.internal <- ev:
	default:
		e.dropped.Add(1)
	}
}

func (e *Engine) retire(s *stream) {
	select {
	case e.garbage <- s:
	default:
		s.stop() // coda piena: si ferma qui (chiusura di un canale, non blocca)
	}
}

// ---------------------------------------------------------------- pump

// pump riceve eventi e stream da fermare dal thread audio, fa pulizia e
// inoltra gli eventi all'utente.
func (e *Engine) pump() {
	defer close(e.pumpDone)
	for {
		select {
		case <-e.quit:
			return
		case s := <-e.garbage:
			s.stop()
			e.mu.Lock()
			delete(e.streams, s)
			e.mu.Unlock()
		case ev := <-e.internal:
			if ev.Kind == EventEnded {
				e.mu.Lock()
				delete(e.reg, ev.Voice)
				e.mu.Unlock()
			}
			select {
			case e.events <- ev:
			default:
				e.dropped.Add(1)
			}
		}
	}
}
