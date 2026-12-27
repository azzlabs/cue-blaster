package core

import (
	"math"
	"time"

	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Manual slideshow (see specs/08-video.md#slideshow-m11f): forward and
// back pause the cue and move to the adjacent image; pause
// resumes the automatic advance from there.

// ErrNoSlideshow: no slideshow playing.
var ErrNoSlideshow = i18n.NewError("err.no_slideshow")

// slideFade is a manual image change in progress: from image from,
// starting at at (system clock: the voice is paused).
type slideFade struct {
	from string
	at   time.Time
}

// stepSlideshow executes StepSlideshow. The voice jump (slideshow without
// audio) happens without the core lock, like SeekCue.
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

// lastSlideshowLocked returns the last slideshow started among those
// playing (and not stopping).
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

// stepSlideLocked pauses slideshow cueID ("" = the last started)
// and prepares the move by delta images. It returns the position to move
// the voice to (-1 = no jump: with audio only the image moves).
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
	// Start from the image you see: in a crossfade past halfway,
	// from the incoming one.
	base, k := cur, int(math.Floor(eff/dur))
	if next >= 0 && x >= 0.5 {
		base, k = next, k+1
	}
	if !loop {
		k = base // without loop the interval number is the image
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
	start := float64(k)*dur + 1e-6 // just inside the image's interval
	if q.SlideshowOnly() {
		delete(p.slideShift, cueID)
		return start, cueID, nil
	}
	p.slideShift[cueID] = start - v.Position
	return -1, cueID, nil
}

// slideStateLocked completes the state of a slideshow on air: current
// image, next one and crossfade, automatic or manual.
func (p *player) slideStateLocked(q *show.Cue, st *VisualState, pos float64) bool {
	slides := p.slides[q.ID]
	if len(slides) == 0 {
		return false // missing folder: only the audio plays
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
			// The voice jump has not arrived yet: the starting point remains.
			st.File, st.NextFile, st.Cross = f.from, "", 0
		default:
			st.File, st.NextFile, st.Cross = f.from, slides[cur], max(el/xf, 0)
		}
	}
	return true
}
