package core

import (
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"github.com/azzlabs/cue-blaster/internal/decode"
	"github.com/azzlabs/cue-blaster/internal/engine"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Damaged files: a file the decoder cannot read (error halfway through,
// panic, blocked or too slow read) is marked for the session. The
// cues using it stay in error and do not start, so a GO does not launch
// again a track that breaks off. The mark disappears if the file changes
// (size or date) or the show is reopened.

// ErrDamaged reports a cue whose file is marked as damaged.
var ErrDamaged = i18n.NewError("err.corrupt")

// errSlowFile: preparing or analyzing a file does not finish within the
// allotted time (usually a damaged file).
var errSlowFile = i18n.NewError("err.slow_file")

const (
	// syncPrepareTimeout is how long a start waits for the preparation of a cue
	// that is not ready yet, with the core blocked: beyond that, preparation
	// continues in the background and the start fails instead of blocking the app.
	syncPrepareTimeout = time.Second
	// prepareTimeout is the maximum time of a background preparation.
	prepareTimeout = 20 * time.Second
)

// damagedError is the error of cues with a damaged file: it is ErrDamaged and
// at the same time the cause (for example decode.ErrCorrupt or engine.ErrStalled).
type damagedError struct{ cause error }

func (e damagedError) Error() string {
	if errors.Is(e.cause, decode.ErrCorrupt) {
		return e.cause.Error() // already says i18n.T("err.corrupt")
	}
	return ErrDamaged.Error() + ": " + e.cause.Error()
}

func (e damagedError) Unwrap() []error { return []error{ErrDamaged, e.cause} }

// damage is a file marked as damaged, with size and date from when
// it was marked.
type damage struct {
	size  int64
	mtime string
	err   error
}

// isDamage reports whether err indicates a damaged file (not a missing file or an
// unsupported format).
func isDamage(err error) bool {
	return errors.Is(err, decode.ErrCorrupt) || errors.Is(err, engine.ErrStalled) || errors.Is(err, errSlowFile)
}

// damagedLocked returns the error if path is marked as damaged and has not
// changed since; if it has changed, the mark is removed.
func (p *player) damagedLocked(path string) error {
	d, ok := p.damaged[path]
	if !ok || path == "" {
		return nil
	}
	if size, mtime, ok := fileStamp(path); !ok || size != d.size || mtime != d.mtime {
		delete(p.damaged, path)
		return nil
	}
	return d.err
}

// markDamagedLocked marks path as damaged and puts the cues that
// use it in error. It returns true if the mark is new.
func (p *player) markDamagedLocked(path string, cause error) bool {
	if path == "" || !isDamage(cause) {
		return false
	}
	if _, ok := p.damaged[path]; ok {
		return false
	}
	size, mtime, ok := fileStamp(path)
	if !ok {
		return false
	}
	err := damagedError{cause}
	p.damaged[path] = damage{size: size, mtime: mtime, err: err}
	prefix := path + "|" // see clipKey
	for _, e := range p.clips {
		if strings.HasPrefix(e.key, prefix) {
			e.status, e.err, e.clip = StatusError, err, nil
		}
	}
	return true
}

// markCueDamagedLocked marks the cue's file if err indicates damage.
// It returns the warning for the user if the mark is new, otherwise "".
func (p *player) markCueDamagedLocked(cueID string, err error) string {
	q, _, _ := p.c.show.FindCue(cueID)
	if q == nil {
		return ""
	}
	t, _, terr := p.trackLocked(q)
	if terr != nil || !p.markDamagedLocked(t.path, err) {
		return ""
	}
	return i18n.T("msg.damaged_warning", q.Name, p.damaged[t.path].err)
}

// prepareNowLocked prepares a cue during a start, with c.mu locked, but
// waits at most syncPrepareTimeout: a damaged file the decoder
// struggles to read must not block the app. If the time expires (ok false) the
// preparation continues in the background and saves the result in e when
// it finishes; if it does not finish within prepareTimeout, the file is marked.
func (p *player) prepareNowLocked(cueID string, e *clipEntry, t track, start, end float64) (*engine.Clip, error, bool) {
	mixer := p.mixer
	// late runs after the start has given up: it saves like a worker.
	finish := func(clip *engine.Clip, err error) {
		p.c.mu.Lock()
		warn := ""
		still := p.clips[cueID] == e && e.status == StatusPreparing && p.mixer == mixer
		if still {
			warn = p.storeClipLocked(cueID, e, clip, err)
		}
		p.c.mu.Unlock()
		if still {
			p.c.emit(Event{Kind: EvCueStatus})
		}
		if warn != "" {
			p.c.emit(Event{Kind: EvWarning, Message: warn})
		}
	}
	clip, err, ok := withTimeout(syncPrepareTimeout, func() (*engine.Clip, error) {
		return p.prepareClip(mixer, t, start, end)
	}, finish)
	if !ok {
		time.AfterFunc(prepareTimeout, func() { finish(nil, errSlowFile) })
	}
	return clip, err, ok
}

// withTimeout runs f and waits at most d. If the time expires it returns
// ok false: f continues in a goroutine and, when it finishes, its result
// goes to late (if it is not nil). A decoder stuck inside a read cannot be
// interrupted: this way at least whoever waits moves on.
func withTimeout[T any](d time.Duration, f func() (T, error), late func(T, error)) (res T, err error, ok bool) {
	type result struct {
		v   T
		err error
	}
	// Whoever wins the swap from "in progress" decides who gets the result:
	// delivered to whoever waits, or abandoned (and passed to late).
	const (
		running = iota
		delivered
		abandoned
	)
	var state atomic.Int32
	ch := make(chan result, 1)
	go func() {
		v, err := f()
		if state.CompareAndSwap(running, delivered) {
			ch <- result{v, err}
		} else if late != nil {
			late(v, err)
		}
	}()
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case r := <-ch:
		return r.v, r.err, true
	case <-timer.C:
		if state.CompareAndSwap(running, abandoned) {
			return res, errSlowFile, false
		}
		r := <-ch // f finished right now: the result is valid
		return r.v, r.err, true
	}
}
