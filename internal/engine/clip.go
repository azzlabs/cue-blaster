package engine

import (
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"time"

	"github.com/azzlabs/cue-blaster/internal/decode"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// PrerollSeconds is the duration decoded in advance for instant start
// (see specs/01-architecture.md#fast-cue-start).
const PrerollSeconds = 3.0

// StallSeconds: a voice that stays without data for this long (read
// blocked or much slower than real time) ends with ErrStalled.
const StallSeconds = 2.0

// ErrStalled reports a voice left without data: usually a damaged
// file the decoder struggles to read, or a disk that does not respond.
var ErrStalled = i18n.NewError("err.stalled")

// maxEmptyReads is how many consecutive reads without frames and without error are
// accepted before declaring the source stuck.
const maxEmptyReads = 8

// errNoProgress is the error of a source that does not advance.
var errNoProgress = i18n.Wrap("err.no_progress", decode.ErrCorrupt)

// SourceOpener opens a new PCM source at the engine sample rate. It is
// called once for preparation and once for each read (start, seek).
type SourceOpener func() (decode.Source, error)

// Clip is a media ready to start: source, start and end points and the
// first seconds already decoded. It is immutable and can be started several times.
type Clip struct {
	open    SourceOpener
	start   int64     // frames (engine rate) from the start of the file
	end     int64     // exclusive frame
	preroll []float32 // interleaved, starting from start
	info    decode.Info
}

// Length returns the clip duration in frames.
func (c *Clip) Length() int64 { return c.end - c.start }

// Info describes the original file.
func (c *Clip) Info() decode.Info { return c.info }

// PrepareFile prepares a file. start and end are in seconds; end <= 0 means
// "until the end of the file".
func (e *Engine) PrepareFile(path string, start, end float64) (*Clip, error) {
	open := func() (decode.Source, error) { return decode.Open(path, e.rate) }
	s, en := e.secondsToFrames(start), int64(-1)
	if end > 0 {
		en = e.secondsToFrames(end)
	}
	return e.PrepareSource(open, s, en)
}

// PrepareSource prepares a generic source. startFrame and endFrame are
// at the engine rate; endFrame < 0 means "until the end".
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
		return nil, i18n.Errorf("err.start_past_end", startFrame, endFrame)
	}
	c := &Clip{open: open, start: startFrame, end: endFrame, info: src.Info()}

	if startFrame > 0 {
		if err := src.SeekFrame(startFrame); err != nil {
			return nil, i18n.Errorf("err.seek_start", err)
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
		if n == 0 { // without this check a stuck source loops forever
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

// --------------------------------------------------------------- reading

const (
	ringSeconds = 4.0  // capacity of a voice's ring buffer
	readChunk   = 4096 // frames read at a time from the file
)

// stream reads a clip from disk in the reader goroutine and fills a
// ring buffer for the audio thread.
type stream struct {
	ring *ring
	eof  atomic.Bool
	err  atomic.Pointer[error]
	loop atomic.Bool
	wake chan struct{} // the audio thread signals that it has read
	quit chan struct{} // closed to stop reading
}

// startStream starts reading from absolute frame from (≥ clip.start).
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

// signal wakes the reader goroutine without blocking (audio thread).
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

// failure returns the read error, if there was one.
func (s *stream) failure() error {
	if p := s.err.Load(); p != nil {
		return *p
	}
	return nil
}

func (s *stream) run(c *Clip, from int64) {
	// A panic here would bring down the app: it becomes a voice error.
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

	// Read block: at most a quarter of the ring, so the reader never
	// waits for the ring to be completely empty.
	chunk := min(readChunk, len(s.ring.buf)/Channels/4)
	buf := make([]float32, chunk*Channels)
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	emptyPasses, emptyReads := 0, 0
	for {
		// Wait for space in the ring.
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
			// Empty reads with neither error nor end: without this check the
			// loop would spin idle at 100% of a CPU, slowing down the app.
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
		// Loop: restart from the start point.
		if n == 0 {
			emptyPasses++
			if emptyPasses > 2 { // empty clip: avoids an infinite loop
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

// --------------------------------------------------------------- silence

// PrepareSilence prepares a silent clip of seconds seconds: it is the track
// of cues without audio (images), so fades, stop, panic and
// chaining work as for the others (see specs/08-video.md).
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
