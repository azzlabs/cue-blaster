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
	if f.VisualFile != nil && show.VisualKindOf(*f.VisualFile) == "" {
		return bad("il visivo deve essere un'immagine o un video")
	}
	if f.VisualFit != nil && *f.VisualFit != "" && !slices.Contains(show.Fits, *f.VisualFit) {
		return bad("adattamento")
	}
	if d := f.ImageDuration; d != nil && !(*d > 0 && !math.IsInf(*d, 0)) {
		return bad("la durata dell'immagine deve essere positiva")
	}
	if err := validateFraming(f.VisualX, f.VisualY, f.VisualZoom); err != nil {
		return err
	}
	if b := f.Brightness; b != nil && !(*b >= 0 && *b <= 1) {
		return bad("la luminosità va da 0 a 100 %")
	}
	if f.SlideshowFolder != nil && *f.SlideshowFolder == "" {
		return bad("manca la cartella dello slideshow")
	}
	if d := f.SlideDuration; d != nil && !(*d >= show.MinSlideDuration && !math.IsInf(*d, 0)) {
		return bad(fmt.Sprintf("il tempo per immagine deve essere almeno %g s", show.MinSlideDuration))
	}
	if d := f.SlideCrossfade; d != nil && !(*d >= 0 && !math.IsInf(*d, 0)) {
		return bad("la dissolvenza non può essere negativa")
	}
	return nil
}

// validateFraming controlla i campi dell'inquadratura (nil = non cambia).
func validateFraming(x, y, zoom *float64) error {
	off := func(v *float64) bool { return v != nil && !(*v >= -show.MaxOffset && *v <= show.MaxOffset) }
	if off(x) || off(y) {
		return fmt.Errorf("%w: lo spostamento va da −100 a 100 %%", ErrInvalid)
	}
	if zoom != nil && !(*zoom >= show.MinZoom && *zoom <= show.MaxZoom) {
		return fmt.Errorf("%w: lo zoom va da %.0f a %.0f %%", ErrInvalid, show.MinZoom*100, show.MaxZoom*100)
	}
	return nil
}

// editFraming applica i campi dell'inquadratura a base e restituisce la
// nuova (sempre un valore nuovo: chi annulla tiene il puntatore vecchio).
func editFraming(base show.Framing, x, y, zoom *float64) *show.Framing {
	if x != nil {
		base.X = *x
	}
	if y != nil {
		base.Y = *y
	}
	if zoom != nil {
		base.Zoom = *zoom
	}
	base = base.Clamp()
	return &base
}

func (f CueFields) framingEdited() bool {
	return f.VisualX != nil || f.VisualY != nil || f.VisualZoom != nil || f.ClearFraming
}

// visualMediaEdited dice se la modifica cambia i media o la durata della
// traccia della cue (da ripreparare).
func (f CueFields) visualMediaEdited() bool {
	return f.VisualFile != nil || f.ClearVisual || f.Visual != nil || f.ImageDuration != nil || f.ClearImageDuration ||
		f.UseVideoAudio != nil || f.SlideshowFolder != nil || f.SlideDuration != nil || f.SlideLoop != nil
}

// slideEdited dice se la modifica tocca i tempi dello slideshow.
func (f CueFields) slideEdited() bool {
	return f.SlideDuration != nil || f.SlideCrossfade != nil || f.SlideLoop != nil
}

// checkMedia controlla che dopo la modifica la cue abbia ancora almeno un
// media.
func checkMedia(q *show.Cue, f CueFields) error {
	if q.IsMIDI() {
		return nil // vedi checkMIDI
	}
	audio := q.HasAudioFile()
	if f.AudioFile != nil {
		audio = *f.AudioFile != ""
	}
	kind := ""
	if q.Visual != nil {
		kind = q.Visual.Kind
	}
	switch {
	case f.ClearVisual:
		kind = ""
	case f.SlideshowFolder != nil:
		kind = show.VisualSlideshow
	case f.VisualFile != nil:
		kind = show.VisualKindOf(*f.VisualFile)
	case f.Visual != nil:
		kind = f.Visual.Kind
	}
	if !audio && kind == "" {
		return fmt.Errorf("%w: la cue deve avere almeno un file audio o un visivo", ErrInvalid)
	}
	if audio && kind == show.VisualVideo {
		return fmt.Errorf("%w: un video non può avere anche un file audio", ErrInvalid)
	}
	return nil
}

// applyVisual applica a q i campi del visivo e restituisce l'inverso.
// framing è l'inquadratura effettiva prima della modifica (da cui partono i
// singoli campi su una cue che non ne ha una propria).
func applyVisual(q *show.Cue, f CueFields, inv *CueFields, framing show.Framing) {
	if !f.visualMediaEdited() && f.VisualOutput == nil && f.VisualFit == nil && f.UseVideoAudio == nil &&
		!f.framingEdited() && f.Brightness == nil && !f.slideEdited() {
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
	if f.SlideshowFolder != nil {
		if q.Visual == nil {
			q.Visual = &show.Visual{UseVideoAudio: true}
		}
		q.Visual.File, q.Visual.Kind = *f.SlideshowFolder, show.VisualSlideshow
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
	switch {
	case f.ClearFraming:
		v.Framing = nil
	case f.framingEdited():
		v.Framing = editFraming(framing, f.VisualX, f.VisualY, f.VisualZoom)
	}
	if f.Brightness != nil {
		b := show.ClampBrightness(*f.Brightness)
		v.Brightness = &b
	}
	if f.SlideDuration != nil {
		d := *f.SlideDuration
		v.SlideDuration = &d
	}
	if f.SlideCrossfade != nil {
		d := *f.SlideCrossfade
		v.SlideCrossfade = &d
	}
	if f.SlideLoop != nil {
		l := *f.SlideLoop
		v.SlideLoop = &l
	}
	if f.UseVideoAudio != nil && *f.UseVideoAudio != v.UseVideoAudio {
		v.UseVideoAudio = *f.UseVideoAudio
		q.Analysis = nil // la traccia cambia: misure e forma d'onda vanno rifatte
	}
	if f.VisualFile != nil && v.Kind == show.VisualVideo {
		q.Analysis = nil // nuovo video, nuovo audio
	}
}

// ---------------------------------------------------------------- stato per le finestre

// VisualState è una cue visiva attiva, per chi disegna le finestre di uscita.
type VisualState struct {
	CueID    string
	Name     string
	OutputID string
	Kind     string // show.VisualImage / show.VisualVideo / show.VisualSlideshow
	// File è il file da mostrare: per uno slideshow l'immagine corrente, con
	// la successiva in NextFile ("" se non ce n'è) e in Cross l'avanzamento
	// della dissolvenza verso di lei (0…1, 0 = nessuna).
	File     string
	NextFile string
	Cross    float64
	Fit      string
	// Envelope è la posizione nella dissolvenza della cue (0 nero, 1 pieno).
	Envelope float64
	FilePos  float64 // secondi nel file (per i video)
	Paused   bool
	Stopping bool
	FadeIn   float64
	// Seq cresce a ogni avvio di una cue visiva: su una finestra vince la più
	// recente. Lo sfondo della collezione ha Seq 0: perde sempre.
	Seq uint64
	// Backdrop: è lo sfondo della collezione attiva (video in loop, non
	// sincronizzato con l'audio).
	Backdrop bool
	// Framing è l'inquadratura effettiva, Brightness la luminosità massima
	// (l'inviluppo lavora sotto).
	Framing    show.Framing
	Brightness float64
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
		st := VisualState{
			CueID: cueID, Name: q.Name, OutputID: o.ID, Kind: q.Visual.Kind, File: q.Visual.File,
			Fit: p.c.show.FitOf(q), Envelope: v.Envelope, FilePos: p.offset[v.ID] + v.Position,
			Paused: v.State == engine.StatePaused, Stopping: p.stopping[cueID],
			FadeIn: q.FadeIn, Seq: seq, Framing: p.c.show.FramingOf(q), Brightness: show.BrightnessOf(q),
		}
		if q.IsSlideshow() && !p.slideStateLocked(q, &st, v.Position) {
			continue
		}
		out = append(out, st)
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

// NextVisuals restituisce le cue video sotto il playhead delle collezioni
// (pronte e non in riproduzione): le finestre libere le pre-caricano, così
// il GO deve solo sbloccarle (vedi specs/08-video.md#sincronizzazione).
func (c *Core) NextVisuals() []VisualState {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []VisualState
	for _, col := range c.show.Collections {
		id := c.playheads[col.ID].cueID
		if id == "" {
			continue
		}
		q, _, _ := c.show.FindCue(id)
		if q == nil || q.Kind() != show.KindVideo {
			continue
		}
		if _, active := c.play.cueVoice[id]; active {
			continue
		}
		if e := c.play.clips[id]; e == nil || e.status != StatusReady {
			continue
		}
		o := c.show.OutputOf(q)
		if o == nil {
			continue
		}
		out = append(out, VisualState{CueID: id, Name: q.Name, OutputID: o.ID, Kind: show.VisualVideo,
			File: q.Visual.File, Fit: c.show.FitOf(q), FilePos: q.Start, FadeIn: q.FadeIn,
			Framing: c.show.FramingOf(q), Brightness: show.BrightnessOf(q)})
	}
	return out
}

// setCollectionBackgroundLocked imposta o toglie lo sfondo di una collezione;
// se lo show non ha finestre di uscita crea la prima.
func (c *Core) setCollectionBackgroundLocked(x SetCollectionBackground) error {
	col, _ := c.show.Collection(x.ID)
	if col == nil {
		return ErrNotFound
	}
	if x.File == "" {
		if col.Background == nil {
			return nil
		}
		return c.doLocked(opSetCollectionBackground{id: x.ID}, "")
	}
	if show.VisualKindOf(x.File) == "" {
		return fmt.Errorf("%w: lo sfondo deve essere un'immagine o un video", ErrInvalid)
	}
	bg := &show.CollectionBackground{File: x.File}
	if x.Output != nil && *x.Output != "" {
		if o, _ := c.show.VideoOutput(*x.Output); o == nil {
			return fmt.Errorf("%w: finestra di uscita sconosciuta", ErrInvalid)
		}
		id := *x.Output
		bg.Output = &id
	}
	g := opGroup{}
	if o := c.ensureOutputOp(); o != nil {
		g = append(g, o)
	}
	g = append(g, opSetCollectionBackground{id: x.ID, bg: bg})
	return c.doLocked(g, "")
}

// Backdrop è lo sfondo di una collezione da mostrare su una finestra.
type Backdrop struct {
	OutputID string
	File     string
	Kind     string // show.VisualImage / show.VisualVideo
	Fit      string
	Framing  show.Framing // quella predefinita della finestra
}

// BackdropOf restituisce lo sfondo della collezione id (false se non ne ha o
// se lo show non ha finestre di uscita).
func (c *Core) BackdropOf(colID string) (Backdrop, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	col, _ := c.show.Collection(colID)
	if col == nil || col.Background == nil || col.Background.File == "" || len(c.show.Settings.VideoOutputs) == 0 {
		return Backdrop{}, false
	}
	o := c.show.OutputOrFirst(col.Background.Output) // uno specchio vale il suo originale
	fit := o.Fit
	if fit == "" {
		fit = show.FitContain
	}
	return Backdrop{OutputID: o.ID, File: col.Background.File, Kind: show.VisualKindOf(col.Background.File), Fit: fit,
		Framing: o.FramingOrDefault()}, true
}
