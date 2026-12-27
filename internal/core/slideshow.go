package core

import (
	"math"
	"time"

	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Slideshow a mano (vedi specs/08-video.md#slideshow-m11f): avanti e
// indietro mettono la cue in pausa e passano all'immagine accanto; la pausa
// riprende lo scorrimento automatico da lì.

// ErrNoSlideshow: nessuno slideshow in riproduzione.
var ErrNoSlideshow = i18n.NewError("err.no_slideshow")

// slideFade è un cambio d'immagine a mano in corso: dall'immagine from, a
// partire da at (orologio di sistema: la voce è in pausa).
type slideFade struct {
	from string
	at   time.Time
}

// stepSlideshow esegue StepSlideshow. Il salto della voce (slideshow senza
// audio) avviene senza il lock del nucleo, come SeekCue.
func (c *Core) stepSlideshow(x StepSlideshow) error {
	c.mu.Lock()
	seekTo, cueID, err := c.play.stepSlideLocked(x.ID, x.Delta)
	c.mu.Unlock()
	if err != nil {
		return err
	}
	c.emit(Event{Kind: EvPlayback})
	if seekTo >= 0 {
		return c.play.seek(cueID, seekTo)
	}
	return nil
}

// lastSlideshowLocked restituisce l'ultimo slideshow avviato tra quelli in
// riproduzione (e non in fermata).
func (p *player) lastSlideshowLocked() string {
	best, seq := "", uint64(0)
	for id, s := range p.visualSeq {
		if p.stopping[id] || len(p.slides[id]) == 0 || s < seq {
			continue
		}
		best, seq = id, s
	}
	return best
}

// stepSlideLocked mette in pausa lo slideshow cueID ("" = l'ultimo avviato)
// e prepara il passaggio di delta immagini. Restituisce la posizione a cui
// portare la voce (-1 = nessun salto: con l'audio si sposta solo l'immagine).
func (p *player) stepSlideLocked(cueID string, delta int) (float64, string, error) {
	if cueID == "" {
		cueID = p.lastSlideshowLocked()
	}
	q, _, _ := p.c.show.FindCue(cueID)
	slides := p.slides[cueID]
	if q == nil || !q.IsSlideshow() || len(slides) == 0 || p.stopping[cueID] {
		return -1, "", ErrNoSlideshow
	}
	v, ok := p.voiceStatus(cueID)
	if !ok {
		return -1, "", ErrNoSlideshow
	}
	if v.State != engine.StatePaused {
		p.mixer.Pause(v.ID)
	}
	n := len(slides)
	dur, xf, loop := q.Visual.SlideTiming()
	eff := v.Position + p.slideShift[cueID]
	cur, next, x := show.SlideAt(eff, n, dur, xf, loop)
	// Si parte dall'immagine che si vede: in una dissolvenza oltre la metà,
	// da quella che arriva.
	base, k := cur, int(math.Floor(eff/dur))
	if next >= 0 && x >= 0.5 {
		base, k = next, k+1
	}
	if !loop {
		k = base // senza loop il numero dell'intervallo è l'immagine
	}
	target := base + delta
	switch {
	case loop:
		target = ((target % n) + n) % n
		k += delta
		for k < 0 {
			k += n
		}
	default:
		target = min(max(target, 0), n-1)
		k = target
	}
	visible := slides[cur]
	if next >= 0 && x >= 0.5 {
		visible = slides[next]
	}
	if slides[target] != visible && xf > 0 {
		p.slideFade[cueID] = slideFade{from: visible, at: p.now()}
	} else {
		delete(p.slideFade, cueID)
	}
	start := float64(k)*dur + 1e-6 // appena dentro l'intervallo dell'immagine
	if q.SlideshowOnly() {
		delete(p.slideShift, cueID)
		return start, cueID, nil
	}
	p.slideShift[cueID] = start - v.Position
	return -1, cueID, nil
}

// slideStateLocked completa lo stato di uno slideshow in onda: immagine
// corrente, successiva e dissolvenza, automatica o a mano.
func (p *player) slideStateLocked(q *show.Cue, st *VisualState, pos float64) bool {
	slides := p.slides[q.ID]
	if len(slides) == 0 {
		return false // cartella mancante: suona solo l'audio
	}
	dur, xf, loop := q.Visual.SlideTiming()
	cur, next, x := show.SlideAt(pos+p.slideShift[q.ID], len(slides), dur, xf, loop)
	st.File, st.NextFile, st.Cross = slides[cur], "", x
	if next >= 0 {
		st.NextFile = slides[next]
	}
	if f, ok := p.slideFade[q.ID]; ok {
		el := p.now().Sub(f.at).Seconds()
		switch {
		case xf <= 0 || el >= xf:
			delete(p.slideFade, q.ID)
		case f.from == slides[cur]:
			// Il salto della voce non è ancora arrivato: resta la partenza.
			st.File, st.NextFile, st.Cross = f.from, "", 0
		default:
			st.File, st.NextFile, st.Cross = f.from, slides[cur], max(el/xf, 0)
		}
	}
	return true
}
