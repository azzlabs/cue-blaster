package core

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/azzlabs/cue-blaster/internal/decode"
	"github.com/azzlabs/cue-blaster/internal/engine"
)

// File danneggiati: un file che il decoder non riesce a leggere (errore a metà,
// panic, lettura bloccata o troppo lenta) viene segnato per la sessione. Le
// cue che lo usano restano in errore e non partono, così un GO non lancia di
// nuovo una traccia che si interrompe. Il segno sparisce se il file cambia
// (dimensione o data) o si riapre lo show.

// ErrDamaged indica una cue il cui file è segnato come danneggiato.
var ErrDamaged = errors.New("file audio danneggiato")

// errSlowFile: la preparazione o l'analisi di un file non finisce entro il
// tempo concesso (di solito un file danneggiato).
var errSlowFile = errors.New("lettura del file troppo lenta (file danneggiato?)")

const (
	// syncPrepareTimeout è quanto un avvio aspetta la preparazione di una cue
	// non ancora pronta, con il nucleo bloccato: oltre, la preparazione
	// continua in background e l'avvio fallisce invece di bloccare l'app.
	syncPrepareTimeout = time.Second
	// prepareTimeout è il tempo massimo di una preparazione in background.
	prepareTimeout = 20 * time.Second
)

// damagedError è l'errore delle cue con un file danneggiato: è ErrDamaged e
// insieme la causa (per esempio decode.ErrCorrupt o engine.ErrStalled).
type damagedError struct{ cause error }

func (e damagedError) Error() string {
	if errors.Is(e.cause, decode.ErrCorrupt) {
		return e.cause.Error() // dice già "file audio danneggiato"
	}
	return ErrDamaged.Error() + ": " + e.cause.Error()
}

func (e damagedError) Unwrap() []error { return []error{ErrDamaged, e.cause} }

// damage è un file segnato come danneggiato, con dimensione e data di quando
// è stato segnato.
type damage struct {
	size  int64
	mtime string
	err   error
}

// isDamage dice se err indica un file danneggiato (non un file mancante o un
// formato non supportato).
func isDamage(err error) bool {
	return errors.Is(err, decode.ErrCorrupt) || errors.Is(err, engine.ErrStalled) || errors.Is(err, errSlowFile)
}

// damagedLocked restituisce l'errore se path è segnato come danneggiato e non
// è cambiato da allora; se è cambiato, il segno si toglie.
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

// markDamagedLocked segna path come danneggiato e mette in errore le cue che
// lo usano. Restituisce vero se il segno è nuovo.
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
	prefix := path + "|" // vedi clipKey
	for _, e := range p.clips {
		if strings.HasPrefix(e.key, prefix) {
			e.status, e.err, e.clip = StatusError, err, nil
		}
	}
	return true
}

// markCueDamagedLocked segna il file della cue se err indica un danno.
// Restituisce l'avviso per l'utente se il segno è nuovo, altrimenti "".
func (p *player) markCueDamagedLocked(cueID string, err error) string {
	q, _, _ := p.c.show.FindCue(cueID)
	if q == nil {
		return ""
	}
	t, _, terr := p.trackLocked(q)
	if terr != nil || !p.markDamagedLocked(t.path, err) {
		return ""
	}
	return fmt.Sprintf("%s: %v. La cue non partirà finché il file non cambia.", q.Name, p.damaged[t.path].err)
}

// prepareNowLocked prepara una cue durante un avvio, con c.mu bloccato, ma
// aspetta al massimo syncPrepareTimeout: un file danneggiato che il decoder
// legge a fatica non deve bloccare l'app. Se il tempo scade (ok falso) la
// preparazione continua in background e salva il risultato in e quando
// finisce; se non finisce entro prepareTimeout, il file viene segnato.
func (p *player) prepareNowLocked(cueID string, e *clipEntry, t track, start, end float64) (*engine.Clip, error, bool) {
	mixer := p.mixer
	// late gira dopo che l'avvio ha rinunciato: salva come un worker.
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

// withTimeout esegue f e aspetta al massimo d. Se il tempo scade restituisce
// ok falso: f continua in una goroutine e, quando finisce, il suo risultato
// va a late (se non è nil). Un decoder bloccato dentro una lettura non si può
// interrompere: così almeno chi aspetta va avanti.
func withTimeout[T any](d time.Duration, f func() (T, error), late func(T, error)) (res T, err error, ok bool) {
	type result struct {
		v   T
		err error
	}
	// Chi vince lo scambio da "in corso" decide a chi va il risultato:
	// consegnato a chi aspetta, oppure abbandonato (e passato a late).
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
		r := <-ch // f ha finito proprio adesso: il risultato vale
		return r.v, r.err, true
	}
}
