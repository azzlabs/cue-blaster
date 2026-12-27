package core

import (
	"fmt"
	"math"
	"slices"

	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Visual cues: edits and state for the output windows (see
// specs/08-video.md).

// imageForever is the duration of the silent track of an image without a
// duration ("until stopped").
const imageForever = 24 * 3600.0

func validateVisual(f CueFields) error {
	bad := func(what string) error { return fmt.Errorf("%w: %s", ErrInvalid, what) }
	if f.VisualFile != nil && show.VisualKindOf(*f.VisualFile) == "" {
		return bad(i18n.T("err.visual_kind"))
	}
	if f.VisualFit != nil && *f.VisualFit != "" && !slices.Contains(show.Fits, *f.VisualFit) {
		return bad("adattamento")
	}
	if d := f.ImageDuration; d != nil && !(*d > 0 && !math.IsInf(*d, 0)) {
		return bad(i18n.T("err.image_duration"))
	}
	if err := validateFraming(f.VisualX, f.VisualY, f.VisualZoom); err != nil {
		return err
	}
	if b := f.Brightness; b != nil && !(*b >= 0 && *b <= 1) {
		return bad(i18n.T("err.brightness"))
	}
	if f.SlideshowFolder != nil && *f.SlideshowFolder == "" {
		return bad(i18n.T("err.slide_folder"))
	}
	if d := f.SlideDuration; d != nil && !(*d >= show.MinSlideDuration && !math.IsInf(*d, 0)) {
		return bad(i18n.T("err.slide_duration", show.MinSlideDuration))
	}
	if d := f.SlideCrossfade; d != nil && !(*d >= 0 && !math.IsInf(*d, 0)) {
		return bad(i18n.T("err.crossfade"))
	}
	return nil
}

// validateFraming checks the framing fields (nil = unchanged).
func validateFraming(x, y, zoom *float64) error {
	off := func(v *float64) bool { return v != nil && !(*v >= -show.MaxOffset && *v <= show.MaxOffset) }
	if off(x) || off(y) {
		return i18n.Errorf("err.framing_shift", ErrInvalid)
	}
	if zoom != nil && !(*zoom >= show.MinZoom && *zoom <= show.MaxZoom) {
		return i18n.Errorf("err.framing_zoom", ErrInvalid, show.MinZoom*100, show.MaxZoom*100)
	}
	return nil
}

// editFraming applies the framing fields to base and returns the
// new one (always a new value: whoever undoes keeps the old pointer).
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

// visualMediaEdited reports whether the edit changes the media or the duration of the
// cue's track (to be prepared again).
func (f CueFields) visualMediaEdited() bool {
	return f.VisualFile != nil || f.ClearVisual || f.Visual != nil || f.ImageDuration != nil || f.ClearImageDuration ||
		f.UseVideoAudio != nil || f.SlideshowFolder != nil || f.SlideDuration != nil || f.SlideLoop != nil
}

// slideEdited reports whether the edit touches the slideshow timing.
func (f CueFields) slideEdited() bool {
	return f.SlideDuration != nil || f.SlideCrossfade != nil || f.SlideLoop != nil
}

// checkMedia checks that after the edit the cue still has at least one
// media.
func checkMedia(q *show.Cue, f CueFields) error {
	if q.IsMIDI() {
		return nil // see checkMIDI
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
		return i18n.Errorf("err.cue_needs_media", ErrInvalid)
	}
	if audio && kind == show.VisualVideo {
		return i18n.Errorf("err.video_with_audio", ErrInvalid)
	}
	return nil
}

// applyVisual applies the visual fields to q and returns the inverse.
// framing is the effective framing before the edit (which the
// individual fields start from on a cue that has no framing of its own).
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
		return // output, fit and duration without a visual: nothing to do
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
		q.Analysis = nil // the track changes: measurements and waveform must be redone
	}
	if f.VisualFile != nil && v.Kind == show.VisualVideo {
		q.Analysis = nil // new video, new audio
	}
}

// ---------------------------------------------------------------- state for the windows

// VisualState is an active visual cue, for whoever draws the output windows.
type VisualState struct {
	CueID    string
	Name     string
	OutputID string
	Kind     string // show.VisualImage / show.VisualVideo / show.VisualSlideshow
	// File is the file to show: for a slideshow the current image, with
	// the next one in NextFile ("" if there is none) and in Cross the progress
	// of the crossfade toward it (0…1, 0 = none).
	File     string
	NextFile string
	Cross    float64
	Fit      string
	// Envelope is the position in the cue's fade (0 black, 1 full).
	Envelope float64
	FilePos  float64 // seconds in the file (for videos)
	Paused   bool
	Stopping bool
	FadeIn   float64
	// Seq grows at every start of a visual cue: on a window the most
	// recent wins. The collection background has Seq 0: it always loses.
	Seq uint64
	// Backdrop: it is the background of the active collection (looping video, not
	// synced to the audio).
	Backdrop bool
	// Framing is the effective framing, Brightness the maximum brightness
	// (the envelope works below it).
	Framing    show.Framing
	Brightness float64
}

// Visuals returns the active visual cues. It does not consume the meters: it can be
// called often (60 Hz).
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

// startVisualLocked records the start of a cue's visual and stops, with their
// fade-out, the other visual cues on the same window: a window
// shows one visual at a time.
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

// NextVisuals returns the video cues under the collections' playheads
// (ready and not playing): free windows preload them, so
// GO only has to unpause them (see specs/08-video.md#synchronization).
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

// setCollectionBackgroundLocked sets or removes a collection's background;
// if the show has no output windows it creates the first.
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
		return i18n.Errorf("err.bg_kind", ErrInvalid)
	}
	bg := &show.CollectionBackground{File: x.File}
	if x.Output != nil && *x.Output != "" {
		if o, _ := c.show.VideoOutput(*x.Output); o == nil {
			return i18n.Errorf("err.unknown_output", ErrInvalid)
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

// Backdrop is a collection background to show on a window.
type Backdrop struct {
	OutputID string
	File     string
	Kind     string // show.VisualImage / show.VisualVideo
	Fit      string
	Framing  show.Framing // the window's default
}

// BackdropOf returns the background of collection id (false if it has none or
// if the show has no output windows).
func (c *Core) BackdropOf(colID string) (Backdrop, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	col, _ := c.show.Collection(colID)
	if col == nil || col.Background == nil || col.Background.File == "" || len(c.show.Settings.VideoOutputs) == 0 {
		return Backdrop{}, false
	}
	o := c.show.OutputOrFirst(col.Background.Output) // a mirror counts as its original
	fit := o.Fit
	if fit == "" {
		fit = show.FitContain
	}
	return Backdrop{OutputID: o.ID, File: col.Background.File, Kind: show.VisualKindOf(col.Background.File), Fit: fit,
		Framing: o.FramingOrDefault()}, true
}
