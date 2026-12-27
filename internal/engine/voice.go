package engine

import (
	"math"
	"sync/atomic"

	"github.com/azzlabs/cue-blaster/internal/dsp"
)

// VoiceID identifica una voce in riproduzione.
type VoiceID uint64

// VoiceState è lo stato di una voce, come lo vede chi la osserva.
type VoiceState uint32

// Stati di una voce.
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

// EndReason dice perché una voce è finita.
type EndReason uint8

// Motivi di fine.
const (
	EndNatural  EndReason = iota // arrivata al punto di fine
	EndStopped                   // fermata con dissolvenza (anche fade a fine cue)
	EndCut                       // stop secco
	EndError                     // errore di lettura
	EndRejected                  // non avviata (troppe voci)
)

func (r EndReason) String() string {
	return [...]string{"fine", "stop", "stop secco", "errore", "rifiutata"}[r]
}

// Durate delle micro-rampe (vedi specs/03-audio-engine.md#commands).
const (
	cutRampSeconds   = 0.005
	pauseRampSeconds = 0.020
	gainRampSeconds  = 0.050
)

// declickAction è cosa fare quando la micro-rampa arriva a zero.
type declickAction uint8

const (
	actNone declickAction = iota
	actCut
	actPause
	actSwap
	actError
)

// VoiceParams sono i parametri di avvio di una voce.
type VoiceParams struct {
	GainDB       float64
	FadeIn       float64 // secondi
	FadeOut      float64 // secondi, usato da Stop con fade < 0 e dal fade a fine cue
	FadeOutAtEnd bool    // la dissolvenza di uscita parte da sola FadeOut secondi prima della fine
	Curve        dsp.Curve
	Loop         bool
	Marks        []float64       // secondi dall'inizio della clip: generano EventMark (solo al primo passaggio)
	Compressor   *dsp.CompParams // nil = nessun compressore
	EQ           *dsp.EQGains    // nil = nessun EQ (prima del compressore)
}

// voice è lo stato di una voce. I campi non atomici appartengono al thread
// audio dopo l'avvio; i campi *Pub sono letti dalle altre goroutine.
type voice struct {
	eng    *Engine
	rateHz int
	id     VoiceID
	clip   *Clip
	stream *stream
	length int64

	preIdx int   // campioni già consumati dal preroll
	pos    int64 // frame dall'inizio della clip
	passes int   // giri completati (loop)
	loop   bool

	gain     dsp.Ramp // guadagno utente, lineare
	curve    dsp.Curve
	env      float64 // posizione nella curva di dissolvenza, 0..1
	envVel   float64 // variazione per frame (>0 fade-in, <0 fade-out)
	fadeOut  int64   // frame della dissolvenza di uscita di default
	atEnd    int64   // frame: inizio del fade a fine cue (0 = disattivato)
	atEndOn  bool
	outCause EndReason // motivo quando il fade-out arriva a zero

	declick   dsp.Ramp
	declickDo declickAction
	paused    bool
	pending   *stream // stream che sostituisce l'attuale dopo un seek
	pendPos   int64
	swapped   bool

	marks    []int64
	nextMark int

	comp *dsp.Compressor // sempre presente; da spento è neutro e viene saltato
	eq   *dsp.EQ         // sempre presente; piatto viene saltato

	done    bool
	reason  EndReason
	err     error
	starved int64 // frame di fila senza dati dal ring (vedi noData)

	loopPub     atomic.Bool
	posPub      atomic.Int64
	statePub    atomic.Uint32
	peakPub     atomic.Uint32 // float32 bits, azzerato da chi legge
	grPub       atomic.Uint32 // riduzione del compressore in dB (float32 bits), azzerata da chi legge
	underrunPub atomic.Uint64
	envPub      atomic.Uint32 // posizione nella dissolvenza 0..1 (float32 bits)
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

// startFadeOut avvia (o accelera) la dissolvenza di uscita.
func (v *voice) startFadeOut(frames int64, cause EndReason) {
	if frames <= 0 {
		v.cut(EndCut)
		return
	}
	vel := -1 / float64(frames)
	if v.envVel >= 0 || vel < v.envVel { // vince il fade che termina prima
		v.envVel = vel
		v.outCause = cause
	}
}

// cut avvia la micro-rampa anti-click verso lo zero e poi termina la voce.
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

// fill legge fino a len(dst)/Channels frame: prima dal preroll, poi dal ring.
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

// process somma in out (interleaved) il contributo della voce. scratch ha
// almeno len(out) campioni. Thread audio.
//
// Legge a sotto-blocchi: quando è in corso una micro-rampa di pausa o di seek
// legge solo fino alla fine della rampa, così nessun campione letto va perso
// e dopo uno scambio di stream il resto del blocco arriva dal nuovo stream.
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

// mix applica guadagno, dissolvenze e micro-rampe a src e lo somma in out.
// Si ferma prima della fine di src se la voce finisce, va in pausa o cambia
// stream. Restituisce i frame consumati.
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

		// Dissolvenze.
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

		// Posizione, marcatori, fade a fine cue, loop.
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

		// Micro-rampe arrivate a zero.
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
				if v.pending != nil { // salto arrivato durante la rampa della pausa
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

// noData gestisce un blocco senza abbastanza dati: fine del file, errore di
// lettura o disco troppo lento (underrun).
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
	// Senza dati da troppo tempo: la lettura è bloccata o molto più lenta del
	// tempo reale (di solito un file danneggiato). Meglio chiudere la voce con
	// un errore che lasciarla muta e appesa.
	if v.starved >= int64(StallSeconds*float64(v.rateHz)) {
		v.finish(EndError, ErrStalled)
	}
}

// swapStream sostituisce lo stream dopo un seek (micro-rampa già a zero).
func (v *voice) swapStream() {
	old := v.stream
	v.stream = v.pending
	v.pending = nil
	v.preIdx = len(v.clip.preroll) // dopo un seek il preroll non vale più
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
