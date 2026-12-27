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

// MaxVoices is the maximum number of simultaneous voices.
const MaxVoices = 64

// maxBlockFrames is the largest block processed at once by the mixer.
const maxBlockFrames = 4096

// EventKind is the type of an engine event.
type EventKind uint8

// Event types.
const (
	EventStarted EventKind = iota // the voice entered the mixer
	EventMark                     // the voice reached a mark (Event.Mark)
	EventEnded                    // the voice ended (Event.Reason, Event.Err)
)

// Event is an event emitted by the engine.
type Event struct {
	Kind   EventKind
	Voice  VoiceID
	Mark   int
	Reason EndReason
	Err    error
}

// VoiceStatus is the published state of a voice.
type VoiceStatus struct {
	ID        VoiceID
	State     VoiceState
	Position  float64 // seconds from the start of the clip
	Length    float64 // seconds
	Peak      float64 // linear peak since the last read
	Reduction float64 // maximum compressor reduction in dB since the last read
	Underruns uint64
	// Envelope is the position in the fade (0 = silence, 1 = full),
	// linear in time: the brightness of visuals follows it.
	Envelope float64
}

// ErrNoVoice reports a nonexistent or already ended voice.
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
	frames int64 // duration (stop) or position (seek); <0 = voice default
	value  float64
	flag   bool
	s      *stream
	comp   dsp.CompParams
	eq     dsp.EQGains
}

// Engine is the multi-voice mixer. It implements Renderer: it must be connected to the bus of
// an output with Bus.SetRenderer. All public methods are safe from
// any goroutine; Render must be called only by the audio thread.
type Engine struct {
	rate    int
	preroll float64

	cmds     chan command
	internal chan Event   // audio thread → pump
	garbage  chan *stream // streams to stop (audio thread → pump)
	events   chan Event   // pump → user
	dropped  atomic.Uint64
	nextID   atomic.Uint64
	quit     chan struct{}
	pumpDone chan struct{}

	// Audio thread only.
	voices  []*voice
	scratch []float32

	// Voice registry (control side).
	mu      sync.Mutex
	reg     map[VoiceID]*voice
	streams map[*stream]struct{}
	closed  bool
}

// New creates an engine at the given sample rate.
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

// SampleRate returns the engine sample rate.
func (e *Engine) SampleRate() int { return e.rate }

// SetPreroll changes the duration decoded in advance by clips prepared
// from now on (used by tests).
func (e *Engine) SetPreroll(seconds float64) { e.preroll = seconds }

// Events returns the event channel. It must be read: if it fills up, the
// excess events are discarded (see DroppedEvents).
func (e *Engine) Events() <-chan Event { return e.events }

// DroppedEvents counts the discarded events.
func (e *Engine) DroppedEvents() uint64 { return e.dropped.Load() }

// Close stops reading for all voices. The engine must not be used anymore.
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

// ---------------------------------------------------------------- commands

// Start starts a clip and returns the voice id.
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
		if fadeIn+fadeOut > length { // cue too short: the fades are scaled proportionally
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
		return 0, errors.New("engine closed")
	}
	v.stream = startStream(c, c.start+int64(len(c.preroll)/Channels), p.Loop, e.rate)
	e.streams[v.stream] = struct{}{}
	e.reg[id] = v
	e.mu.Unlock()

	e.cmds <- command{kind: cmdStart, v: v}
	return id, nil
}

// Stop stops a voice with a fade of fade seconds; fade < 0 uses the
// voice's fade-out, fade = 0 is the same as Cut.
func (e *Engine) Stop(id VoiceID, fade float64) {
	frames := int64(-1)
	if fade >= 0 {
		frames = e.secondsToFrames(fade)
	}
	e.cmds <- command{kind: cmdStop, id: id, frames: frames}
}

// Cut stops a voice immediately (5 ms anti-click micro-ramp).
func (e *Engine) Cut(id VoiceID) { e.cmds <- command{kind: cmdCut, id: id} }

// Pause pauses a voice (20 ms micro-ramp).
func (e *Engine) Pause(id VoiceID) { e.cmds <- command{kind: cmdPause, id: id} }

// Resume resumes a paused voice.
func (e *Engine) Resume(id VoiceID) { e.cmds <- command{kind: cmdResume, id: id} }

// SetGain changes a voice's volume, with a 50 ms ramp.
func (e *Engine) SetGain(id VoiceID, db float64) {
	e.cmds <- command{kind: cmdGain, id: id, value: dsp.DBToLinear(db)}
}

// SetCompressor changes a voice's compressor parameters (nil = off:
// the ongoing reduction releases without jumps).
func (e *Engine) SetCompressor(id VoiceID, p *dsp.CompParams) {
	cp := dsp.NeutralComp
	if p != nil {
		cp = *p
	}
	e.cmds <- command{kind: cmdComp, id: id, comp: cp}
}

// SetEQ changes a voice's EQ gains (nil = off).
func (e *Engine) SetEQ(id VoiceID, g *dsp.EQGains) {
	var eq dsp.EQGains
	if g != nil {
		eq = *g
	}
	e.cmds <- command{kind: cmdEQ, id: id, eq: eq}
}

// SetLoop turns a voice's loop on or off.
func (e *Engine) SetLoop(id VoiceID, on bool) { e.cmds <- command{kind: cmdLoop, id: id, flag: on} }

// StopAll stops all voices with a fade (fade < 0 = each voice's own).
func (e *Engine) StopAll(fade float64) {
	frames := int64(-1)
	if fade >= 0 {
		frames = e.secondsToFrames(fade)
	}
	e.cmds <- command{kind: cmdStopAll, frames: frames}
}

// CutAll stops all voices immediately.
func (e *Engine) CutAll() { e.cmds <- command{kind: cmdCutAll} }

// seekPrefill is how much audio is awaited in the new stream before swapping it.
const (
	seekPrefillSeconds = 0.2
	seekPrefillTimeout = 300 * time.Millisecond
)

// Seek moves a voice to seconds from the start of the clip. It opens a new stream,
// waits for it to have data and swaps it with a micro-ramp.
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

// Voices returns the state of the active voices. It reads and resets the peaks.
func (e *Engine) Voices() []VoiceStatus { return e.voiceStatus(true) }

// Peek is like Voices but does not consume peaks and reduction (Peak and Reduction
// stay at zero): for those who read the state often, like the visuals.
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

// ---------------------------------------------------------------- audio thread

// Render implements Renderer.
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
			return // swap once paused: the voice stays paused
		}
		v.declickDo = actSwap
		v.declick.Set(0, v.rampFrames(cutRampSeconds))
	}
}

func (e *Engine) stopVoice(v *voice, cut bool, frames int64) {
	if v.paused { // when paused it is already silent: it ends immediately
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

// reap removes ended voices from the mixer (without allocating).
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
		s.stop() // queue full: stop here (closing a channel, does not block)
	}
}

// ---------------------------------------------------------------- pump

// pump receives events and streams to stop from the audio thread, cleans up and
// forwards the events to the user.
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
