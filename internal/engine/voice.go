package engine

import (
	"math"
	"sync/atomic"

	"github.com/azzlabs/cue-blaster/internal/dsp"
)

// VoiceID identifies a playing voice.
type VoiceID uint64

// VoiceState is the state of a voice, as seen by an observer.
type VoiceState uint32

// Voice states.
const (
	StatePlaying VoiceState = iota
	StateFadingIn
	StateFadingOut
	StatePaused
	StateEnded
)

func (s VoiceState) String() string {
	switch s {
	case StateFadingIn:
		return "fade-in"
	case StateFadingOut:
		return "fade-out"
	case StatePaused:
		return "pausa"
	case StateEnded:
		return "finita"
	default:
		return "in riproduzione"
	}
}

// EndReason tells why a voice ended.
type EndReason uint8

// End reasons.
const (
	EndNatural  EndReason = iota // reached the end point
	EndStopped                   // stopped with a fade (fade at end of cue too)
	EndCut                       // hard stop
	EndError                     // read error
	EndRejected                  // not started (too many voices)
)

func (r EndReason) String() string {
	return [...]string{"fine", "stop", "stop secco", "errore", "rifiutata"}[r]
}

// Micro-ramp durations (see specs/03-audio-engine.md#commands).
const (
	cutRampSeconds   = 0.005
	pauseRampSeconds = 0.020
	gainRampSeconds  = 0.050
)

// declickAction is what to do when the micro-ramp reaches zero.
type declickAction uint8

const (
	actNone declickAction = iota
	actCut
	actPause
	actSwap
	actError
)

// VoiceParams are the start parameters of a voice.
type VoiceParams struct {
	GainDB       float64
	FadeIn       float64 // seconds
	FadeOut      float64 // seconds, used by Stop with fade < 0 and by the fade at end of cue
	FadeOutAtEnd bool    // the fade-out starts by itself FadeOut seconds before the end
	Curve        dsp.Curve
	Loop         bool
	Marks        []float64       // seconds from the start of the clip: they generate EventMark (only on the first pass)
	Compressor   *dsp.CompParams // nil = no compressor
	EQ           *dsp.EQGains    // nil = no EQ (before the compressor)
}

// voice is the state of a voice. Non-atomic fields belong to the audio
// thread after the start; the *Pub fields are read by the other goroutines.
type voice struct {
	eng    *Engine
	rateHz int
	id     VoiceID
	clip   *Clip
	stream *stream
	length int64

	preIdx int   // samples already consumed from the preroll
	pos    int64 // frames from the start of the clip
	passes int   // completed passes (loop)
	loop   bool

	gain     dsp.Ramp // user gain, linear
	curve    dsp.Curve
	env      float64 // position in the fade curve, 0..1
	envVel   float64 // change per frame (>0 fade-in, <0 fade-out)
	fadeOut  int64   // frames of the default fade-out
	atEnd    int64   // frame: start of the fade at end of cue (0 = disabled)
	atEndOn  bool
	outCause EndReason // reason when the fade-out reaches zero

	declick   dsp.Ramp
	declickDo declickAction
	paused    bool
	pending   *stream // stream that replaces the current one after a seek
	pendPos   int64
	swapped   bool

	marks    []int64
	nextMark int

	comp *dsp.Compressor // always present; when off it is neutral and skipped
	eq   *dsp.EQ         // always present; when flat it is skipped

	done    bool
	reason  EndReason
	err     error
	starved int64 // consecutive frames without data from the ring (see noData)

	loopPub     atomic.Bool
	posPub      atomic.Int64
	statePub    atomic.Uint32
	peakPub     atomic.Uint32 // float32 bits, reset by the reader
	grPub       atomic.Uint32 // compressor reduction in dB (float32 bits), reset by the reader
	underrunPub atomic.Uint64
	envPub      atomic.Uint32 // position in the fade 0..1 (float32 bits)
}

func (v *voice) publishPeak(p float32) {
	for {
		old := v.peakPub.Load()
		if p <= math.Float32frombits(old) || v.peakPub.CompareAndSwap(old, math.Float32bits(p)) {
			return
		}
	}
}

func publishMax(a *atomic.Uint32, p float32) {
	for {
		old := a.Load()
		if p <= math.Float32frombits(old) || a.CompareAndSwap(old, math.Float32bits(p)) {
			return
		}
	}
}

func (v *voice) state() VoiceState {
	switch {
	case v.done:
		return StateEnded
	case v.paused || (v.declickDo == actPause):
		return StatePaused
	case v.envVel < 0:
		return StateFadingOut
	case v.envVel > 0:
		return StateFadingIn
	default:
		return StatePlaying
	}
}

// startFadeOut starts (or speeds up) the fade-out.
func (v *voice) startFadeOut(frames int64, cause EndReason) {
	if frames <= 0 {
		v.cut(EndCut)
		return
	}
	vel := -1 / float64(frames)
	if v.envVel >= 0 || vel < v.envVel { // the fade that ends first wins
		v.envVel = vel
		v.outCause = cause
	}
}

// cut starts the anti-click micro-ramp toward zero and then ends the voice.
func (v *voice) cut(reason EndReason) {
	if v.declickDo == actCut {
		return
	}
	v.outCause = reason
	v.declickDo = actCut
	v.declick.Set(0, v.rampFrames(cutRampSeconds))
}

func (v *voice) rampFrames(sec float64) int { return int(sec * float64(v.rateHz)) }

func (v *voice) emitMark(i int) { v.eng.emit(Event{Kind: EventMark, Voice: v.id, Mark: i}) }

func (v *voice) retire(s *stream) { v.eng.retire(s) }

func (v *voice) finish(reason EndReason, err error) {
	v.done = true
	v.reason = reason
	v.err = err
	v.statePub.Store(uint32(StateEnded))
}

// fill reads up to len(dst)/Channels frames: first from the preroll, then from the ring.
func (v *voice) fill(dst []float32) int {
	n := 0
	if pre := v.clip.preroll; v.preIdx < len(pre) {
		k := copy(dst, pre[v.preIdx:])
		v.preIdx += k
		n = k
	}
	if n < len(dst) {
		k := v.stream.ring.read(dst[n:])
		n += k
		v.stream.signal()
	}
	return n / Channels
}

// process adds the voice's contribution into out (interleaved). scratch has
// at least len(out) samples. Audio thread.
//
// It reads in sub-blocks: when a pause or seek micro-ramp is in progress
// it reads only up to the end of the ramp, so no sample read is lost
// and after a stream swap the rest of the block comes from the new stream.
func (v *voice) process(out, scratch []float32) {
	if v.done {
		return
	}
	frames := len(out) / Channels
	var peak float32
	for off := 0; off < frames && !v.done && !v.paused; {
		want := frames - off
		if v.declickDo == actPause || v.declickDo == actSwap {
			want = min(want, max(v.declick.Remaining(), 1))
		}
		got := v.fill(scratch[:want*Channels])
		off += v.mix(out[off*Channels:], scratch[:got*Channels], &peak)
		if v.done || v.paused {
			break
		}
		if v.swapped {
			v.swapped = false
			continue
		}
		if got < want {
			if got == 0 {
				v.starved += int64(want)
			} else {
				v.starved = 0
			}
			v.noData()
			break
		}
		v.starved = 0
	}
	v.publishPeak(peak)
	if gr := v.comp.TakeMaxReduction(); gr > 0 {
		publishMax(&v.grPub, float32(gr))
	}
	v.posPub.Store(v.pos)
	v.envPub.Store(math.Float32bits(float32(v.env)))
	v.statePub.Store(uint32(v.state()))
}

// mix applies gain, fades and micro-ramps to src and adds it into out.
// It stops before the end of src if the voice ends, pauses or changes
// stream. It returns the frames consumed.
func (v *voice) mix(out, src []float32, peak *float32) int {
	n := len(src) / Channels
	comp := v.comp
	if comp.Idle() {
		comp = nil
	}
	eq := v.eq
	if eq.Idle() {
		eq = nil
	}
	for i := range n {
		g := v.gain.Next() * v.curve.Shape(v.env) * v.declick.Next()

		// Fades.
		if v.envVel != 0 {
			v.env += v.envVel
			if v.env >= 1 {
				v.env, v.envVel = 1, 0
			} else if v.env <= 0 {
				v.env = 0
				v.finish(v.outCause, nil)
				return i
			}
		}

		l, r := src[2*i]*float32(g), src[2*i+1]*float32(g)
		if eq != nil {
			l, r = eq.Process(l, r)
		}
		if comp != nil {
			l, r = comp.Process(l, r)
		}
		out[2*i] += l
		out[2*i+1] += r
		if a := float32(math.Abs(float64(l))); a > *peak {
			*peak = a
		}
		if a := float32(math.Abs(float64(r))); a > *peak {
			*peak = a
		}

		// Position, marks, fade at end of cue, loop.
		v.pos++
		if v.passes == 0 {
			for v.nextMark < len(v.marks) && v.pos >= v.marks[v.nextMark] {
				v.emitMark(v.nextMark)
				v.nextMark++
			}
		}
		if v.atEndOn && !v.loop && v.pos >= v.atEnd && v.envVel >= 0 {
			v.startFadeOut(v.fadeOut, EndNatural)
			v.atEndOn = false
		}
		if v.pos >= v.length {
			if !v.loop {
				v.finish(EndNatural, nil)
				return i + 1
			}
			v.pos -= v.length
			v.passes++
		}

		// Micro-ramps that reached zero.
		if v.declickDo != actNone && v.declick.Done() && v.declick.Value() == 0 {
			act := v.declickDo
			v.declickDo = actNone
			switch act {
			case actCut:
				v.finish(v.outCause, nil)
			case actError:
				v.finish(EndError, v.stream.failure())
			case actPause:
				v.paused = true
				if v.pending != nil { // jump that arrived during the pause ramp
					v.swapStream()
				}
			case actSwap:
				v.swapStream()
				v.swapped = true
			}
			return i + 1
		}
	}
	return n
}

// noData handles a block without enough data: end of file, read
// error or disk too slow (underrun).
func (v *voice) noData() {
	preDone := v.preIdx >= len(v.clip.preroll)
	if preDone && v.stream.eof.Load() && v.stream.ring.available() == 0 {
		if err := v.stream.failure(); err != nil {
			v.finish(EndError, err)
		} else {
			v.finish(EndNatural, nil)
		}
		return
	}
	v.underrunPub.Add(1)
	// No data for too long: reading is blocked or much slower than
	// real time (usually a damaged file). Better to close the voice with
	// an error than leave it silent and hanging.
	if v.starved >= int64(StallSeconds*float64(v.rateHz)) {
		v.finish(EndError, ErrStalled)
	}
}

// swapStream replaces the stream after a seek (micro-ramp already at zero).
func (v *voice) swapStream() {
	old := v.stream
	v.stream = v.pending
	v.pending = nil
	v.preIdx = len(v.clip.preroll) // after a seek the preroll is no longer valid
	v.pos = v.pendPos
	v.passes = 0
	v.nextMark = 0
	for v.nextMark < len(v.marks) && v.marks[v.nextMark] <= v.pos {
		v.nextMark++
	}
	v.atEndOn = v.atEnd > 0 && v.pos < v.atEnd
	v.retire(old)
	v.declick.Set(1, v.rampFrames(cutRampSeconds))
}
