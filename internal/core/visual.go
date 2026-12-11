package core

import (
	"fmt"
	"math"
	"slices"

	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// Cue visive: modifiche e stato per le finestre di uscita (vedi
// specs/08-video.md).

// imageForever è la durata della traccia silenziosa di un'immagine senza
// durata ("finché non viene fermata").
const imageForever = 24 * 3600.0

func validateVisual(f CueFields) error {
	bad := func(what string) error { return fmt.Errorf("%w: %s", ErrInvalid, what) }
	if f.VisualFile != nil && show.VisualKindOf(*f.VisualFile) != show.VisualImage {
		return bad("il visivo deve essere un'immagine (PNG, JPEG, WebP, BMP, GIF)")
	}
	if f.VisualFit != nil && *f.VisualFit != "" && !slices.Contains(show.Fits, *f.VisualFit) {
		return bad("adattamento")
	}
	if d := f.ImageDuration; d != nil && !(*d > 0 && !math.IsInf(*d, 0)) {
		return bad("la durata dell'immagine deve essere positiva")
	}
	return nil
}

// visualMediaEdited dice se la modifica cambia i media o la durata della
// traccia della cue (da ripreparare).
func (f CueFields) visualMediaEdited() bool {
	return f.VisualFile != nil || f.ClearVisual || f.Visual != nil || f.ImageDuration != nil || f.ClearImageDuration
}

// checkMedia controlla che dopo la modifica la cue abbia ancora almeno un
// media.
func checkMedia(q *show.Cue, f CueFields) error {
	audio := q.HasAudioFile()
	if f.AudioFile != nil {
		audio = *f.AudioFile != ""
	}
	visual := q.Visual != nil
	switch {
	case f.ClearVisual:
		visual = false
	case f.Visual != nil || f.VisualFile != nil:
		visual = true
	}
	if !audio && !visual {
		return fmt.Errorf("%w: la cue deve avere almeno un file audio o un'immagine", ErrInvalid)
	}
	return nil
}

// applyVisual applica a q i campi del visivo e restituisce l'inverso.
func applyVisual(q *show.Cue, f CueFields, inv *CueFields) {
	if !f.visualMediaEdited() && f.VisualOutput == nil && f.VisualFit == nil {
		return
	}
	if q.Visual != nil {
		old := *q.Visual
		inv.Visual = &old
	} else {
		inv.ClearVisual = true
	}
	switch {
	case f.ClearVisual:
		q.Visual = nil
		return
	case f.Visual != nil:
		v := *f.Visual
		q.Visual = &v
	}
	if f.VisualFile != nil {
		if q.Visual == nil {
			q.Visual = &show.Visual{UseVideoAudio: true}
		}
		q.Visual.File, q.Visual.Kind = *f.VisualFile, show.VisualKindOf(*f.VisualFile)
	}
	v := q.Visual
	if v == nil {
		return // output, fit e durata senza visivo: niente da fare
	}
	if f.VisualOutput != nil {
		v.Output = nil
		if *f.VisualOutput != "" {
			o := *f.VisualOutput
			v.Output = &o
		}
	}
	if f.VisualFit != nil {
		v.Fit = nil
		if *f.VisualFit != "" {
			fit := *f.VisualFit
			v.Fit = &fit
		}
	}
	switch {
	case f.ClearImageDuration:
		v.ImageDuration = nil
	case f.ImageDuration != nil:
		d := *f.ImageDuration
		v.ImageDuration = &d
	}
}

// ---------------------------------------------------------------- stato per le finestre

// VisualState è una cue visiva attiva, per chi disegna le finestre di uscita.
type VisualState struct {
	CueID    string
	Name     string
	OutputID string
	Kind     string // show.VisualImage / show.VisualVideo
	File     string
	Fit      string
	// Envelope è la posizione nella dissolvenza della cue (0 nero, 1 pieno).
	Envelope float64
	FilePos  float64 // secondi nel file (per i video)
	Paused   bool
	Stopping bool
	FadeIn   float64
	// Seq cresce a ogni avvio di una cue visiva: su una finestra vince la più
	// recente.
	Seq uint64
}

// Visuals restituisce le cue visive attive. Non consuma i meter: si può
// chiamare spesso (60 Hz).
func (c *Core) Visuals() []VisualState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.play.visualsLocked()
}

func (p *player) visualsLocked() []VisualState {
	if p.mixer == nil || len(p.visualSeq) == 0 {
		return nil
	}
	var out []VisualState
	for _, v := range p.mixer.Peek() {
		cueID, ok := p.voiceCue[v.ID]
		if !ok || p.cueVoice[cueID] != v.ID {
			continue
		}
		seq, ok := p.visualSeq[cueID]
		if !ok {
			continue
		}
		q, _, _ := p.c.show.FindCue(cueID)
		if q == nil || q.Visual == nil {
			continue
		}
		o := p.c.show.OutputOf(q)
		if o == nil {
			continue
		}
		out = append(out, VisualState{
			CueID: cueID, Name: q.Name, OutputID: o.ID, Kind: q.Visual.Kind, File: q.Visual.File,
			Fit: p.c.show.FitOf(q), Envelope: v.Envelope, FilePos: p.offset[v.ID] + v.Position,
			Paused: v.State == engine.StatePaused, Stopping: p.stopping[cueID],
			FadeIn: q.FadeIn, Seq: seq,
		})
	}
	return out
}

// startVisualLocked registra l'avvio del visivo di una cue e ferma, con il
// loro fade-out, le altre cue visive sulla stessa finestra: una finestra
// mostra un solo visivo alla volta.
func (p *player) startVisualLocked(q *show.Cue) {
	o := p.c.show.OutputOf(q)
	if o == nil {
		return
	}
	for id := range p.visualSeq {
		if id == q.ID || p.stopping[id] {
			continue
		}
		if other, _, _ := p.c.show.FindCue(id); other != nil {
			if oo := p.c.show.OutputOf(other); oo != nil && oo.ID == o.ID {
				p.stopCueLocked(id)
			}
		}
	}
	p.seq++
	p.visualSeq[q.ID] = p.seq
}
