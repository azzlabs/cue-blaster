package engine

import (
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"time"

	"github.com/azzlabs/cue-blaster/internal/decode"
)

// PrerollSeconds è la durata decodificata in anticipo per l'avvio istantaneo
// (vedi specs/01-architettura.md#avvio-rapido-delle-cue).
const PrerollSeconds = 3.0

// StallSeconds: una voce che resta senza dati per questo tempo (lettura
// bloccata o molto più lenta del tempo reale) finisce con ErrStalled.
const StallSeconds = 2.0

// ErrStalled indica una voce rimasta senza dati: di solito un file
// danneggiato che il decoder legge a fatica, o un disco che non risponde.
var ErrStalled = errors.New("lettura del file bloccata (file danneggiato o disco troppo lento)")

// maxEmptyReads è quante letture di fila senza frame e senza errore si
// accettano prima di dichiarare la sorgente bloccata.
const maxEmptyReads = 8

// errNoProgress è l'errore di una sorgente che non avanza.
var errNoProgress = fmt.Errorf("%w (la lettura non avanza)", decode.ErrCorrupt)

// SourceOpener apre una nuova sorgente PCM alla frequenza del motore. Viene
// chiamata una volta per la preparazione e una per ogni lettura (avvio, seek).
type SourceOpener func() (decode.Source, error)

// Clip è un media pronto per partire: sorgente, punti di inizio e fine e i
// primi secondi già decodificati. È immutabile e si può avviare più volte.
type Clip struct {
	open    SourceOpener
	start   int64     // frame (frequenza del motore) dall'inizio del file
	end     int64     // frame esclusivo
	preroll []float32 // interleaved, a partire da start
	info    decode.Info
}

// Length restituisce la durata della clip in frame.
func (c *Clip) Length() int64 { return c.end - c.start }

// Info descrive il file originale.
func (c *Clip) Info() decode.Info { return c.info }

// PrepareFile prepara un file. start ed end sono in secondi; end <= 0 vale
// "fino alla fine del file".
func (e *Engine) PrepareFile(path string, start, end float64) (*Clip, error) {
	open := func() (decode.Source, error) { return decode.Open(path, e.rate) }
	s, en := e.secondsToFrames(start), int64(-1)
	if end > 0 {
		en = e.secondsToFrames(end)
	}
	return e.PrepareSource(open, s, en)
}

// PrepareSource prepara una sorgente generica. startFrame ed endFrame sono
// alla frequenza del motore; endFrame < 0 vale "fino alla fine".
func (e *Engine) PrepareSource(open SourceOpener, startFrame, endFrame int64) (*Clip, error) {
	src, err := open()
	if err != nil {
		return nil, err
	}
	defer src.Close()

	total := src.Len()
	if endFrame < 0 || endFrame > total {
		endFrame = total
	}
	startFrame = max(startFrame, 0)
	if startFrame >= endFrame {
		return nil, fmt.Errorf("punto di inizio oltre la fine (%d ≥ %d)", startFrame, endFrame)
	}
	c := &Clip{open: open, start: startFrame, end: endFrame, info: src.Info()}

	if startFrame > 0 {
		if err := src.SeekFrame(startFrame); err != nil {
			return nil, fmt.Errorf("seek all'inizio: %w", err)
		}
	}
	frames := min(int64(e.preroll*float64(e.rate)), c.Length())
	c.preroll = make([]float32, frames*Channels)
	got, empty := 0, 0
	for got < int(frames) {
		n, err := src.Read(c.preroll[got*Channels:])
		got += n
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if n == 0 { // senza questo controllo una sorgente bloccata gira all'infinito
			if empty++; empty > maxEmptyReads {
				return nil, errNoProgress
			}
		} else {
			empty = 0
		}
	}
	c.preroll = c.preroll[:got*Channels]
	return c, nil
}

func (e *Engine) secondsToFrames(s float64) int64 {
	return int64(s*float64(e.rate) + 0.5)
}

func (e *Engine) framesToSeconds(f int64) float64 {
	return float64(f) / float64(e.rate)
}

// --------------------------------------------------------------- lettura

const (
	ringSeconds = 4.0  // capacità del ring buffer di una voce
	readChunk   = 4096 // frame letti per volta dal file
)

// stream legge una clip dal disco nella goroutine di lettura e riempie un
// ring buffer per il thread audio.
type stream struct {
	ring *ring
	eof  atomic.Bool
	err  atomic.Pointer[error]
	loop atomic.Bool
	wake chan struct{} // il thread audio segnala che ha letto
	quit chan struct{} // chiuso per fermare la lettura
}

// startStream avvia la lettura dal frame assoluto from (≥ clip.start).
func startStream(c *Clip, from int64, loop bool, rate int) *stream {
	s := &stream{
		ring: newRing(int(ringSeconds*float64(rate)) * Channels),
		wake: make(chan struct{}, 1),
		quit: make(chan struct{}),
	}
	s.loop.Store(loop)
	go s.run(c, from)
	return s
}

func (s *stream) stop() {
	select {
	case <-s.quit:
	default:
		close(s.quit)
	}
}

// signal sveglia la goroutine di lettura senza bloccare (thread audio).
func (s *stream) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *stream) fail(err error) {
	s.err.Store(&err)
	s.eof.Store(true)
}

// failure restituisce l'errore di lettura, se c'è stato.
func (s *stream) failure() error {
	if p := s.err.Load(); p != nil {
		return *p
	}
	return nil
}

func (s *stream) run(c *Clip, from int64) {
	// Un panic qui farebbe cadere l'app: diventa un errore della voce.
	defer func() {
		if r := recover(); r != nil {
			s.fail(fmt.Errorf("%w (%v)", decode.ErrCorrupt, r))
		}
	}()
	src, err := c.open()
	if err != nil {
		s.fail(err)
		return
	}
	defer src.Close()

	pos := from
	if pos >= c.end {
		pos = c.start
		if !s.loop.Load() {
			s.eof.Store(true)
			return
		}
	}
	if err := src.SeekFrame(pos); err != nil {
		s.fail(err)
		return
	}

	// Blocco di lettura: al massimo un quarto del ring, così il lettore non
	// aspetta mai che il ring sia del tutto vuoto.
	chunk := min(readChunk, len(s.ring.buf)/Channels/4)
	buf := make([]float32, chunk*Channels)
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	emptyPasses, emptyReads := 0, 0
	for {
		// Aspetta spazio nel ring.
		for s.ring.space() < len(buf) {
			timer.Reset(20 * time.Millisecond)
			select {
			case <-s.quit:
				return
			case <-s.wake:
			case <-timer.C:
			}
		}
		select {
		case <-s.quit:
			return
		default:
		}

		want := min(int64(chunk), c.end-pos)
		n := 0
		var rerr error
		if want > 0 {
			n, rerr = src.Read(buf[:want*Channels])
			s.ring.write(buf[:n*Channels])
			pos += int64(n)
		}
		if rerr != nil && !errors.Is(rerr, io.EOF) {
			s.fail(rerr)
			return
		}
		atEnd := want <= 0 || errors.Is(rerr, io.EOF) || pos >= c.end
		if !atEnd {
			emptyPasses = 0
			// Letture vuote senza errore né fine: senza questo controllo il
			// ciclo girerebbe a vuoto al 100% di una CPU, rallentando l'app.
			if n == 0 {
				if emptyReads++; emptyReads > maxEmptyReads {
					s.fail(errNoProgress)
					return
				}
			} else {
				emptyReads = 0
			}
			continue
		}
		if !s.loop.Load() {
			s.eof.Store(true)
			return
		}
		// Loop: si riparte dal punto di inizio.
		if n == 0 {
			emptyPasses++
			if emptyPasses > 2 { // clip vuota: evita un ciclo infinito
				s.eof.Store(true)
				return
			}
		}
		pos = c.start
		if err := src.SeekFrame(pos); err != nil {
			s.fail(err)
			return
		}
	}
}

// --------------------------------------------------------------- silenzio

// PrepareSilence prepara una clip silenziosa di seconds secondi: è la traccia
// delle cue senza audio (immagini), così dissolvenze, stop, panico e
// concatenazione funzionano come per le altre (vedi specs/08-video.md).
func (e *Engine) PrepareSilence(seconds float64) (*Clip, error) {
	frames := max(e.secondsToFrames(seconds), 1)
	rate := e.rate
	open := func() (decode.Source, error) { return &silence{len: frames, rate: rate}, nil }
	return e.PrepareSource(open, 0, -1)
}

type silence struct {
	len, pos int64
	rate     int
}

func (s *silence) Read(dst []float32) (int, error) {
	n := min(int64(len(dst)/Channels), s.len-s.pos)
	clear(dst[:n*Channels])
	s.pos += n
	if s.pos >= s.len {
		return int(n), io.EOF
	}
	return int(n), nil
}

func (s *silence) SeekFrame(f int64) error { s.pos = min(max(f, 0), s.len); return nil }
func (s *silence) Len() int64              { return s.len }
func (s *silence) Close() error            { return nil }

func (s *silence) Info() decode.Info {
	return decode.Info{SampleRate: s.rate, Channels: Channels, Frames: s.len}
}
