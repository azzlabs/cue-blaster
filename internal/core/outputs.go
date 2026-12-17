package core

import (
	"fmt"
	"slices"
	"strings"

	"github.com/azzlabs/cue-blaster/internal/show"
)

// Finestre di uscita video (vedi specs/08-video.md#finestre-di-uscita-video).

// DefaultOutputName è il nome della finestra creata con la prima cue visiva.
const DefaultOutputName = "Uscita %d"

// MirrorOutputName è il nome di uno specchio appena creato.
const MirrorOutputName = "%s (specchio)"

// ErrNoOutput indica una finestra di uscita inesistente.
var ErrNoOutput = fmt.Errorf("%w: finestra di uscita", ErrNotFound)

type opInsertOutput struct {
	index int
	out   show.VideoOutput
}

func (o opInsertOutput) apply(c *Core) (op, error) {
	outs := &c.show.Settings.VideoOutputs
	at := min(max(o.index, 0), len(*outs))
	*outs = slices.Insert(*outs, at, o.out)
	return opDeleteOutput{id: o.out.ID}, nil
}

type opDeleteOutput struct{ id string }

func (o opDeleteOutput) apply(c *Core) (op, error) {
	out, i := c.show.VideoOutput(o.id)
	if out == nil {
		return nil, ErrNoOutput
	}
	saved := *out
	c.show.Settings.VideoOutputs = slices.Delete(c.show.Settings.VideoOutputs, i, i+1)
	return opInsertOutput{index: i, out: saved}, nil
}

type opSetOutput struct {
	id string
	f  VideoOutputFields
}

func (o opSetOutput) apply(c *Core) (op, error) {
	out, _ := c.show.VideoOutput(o.id)
	if out == nil {
		return nil, ErrNoOutput
	}
	var inv VideoOutputFields
	if o.f.Name != nil {
		n := strings.TrimSpace(*o.f.Name)
		inv.Name = swapField(&out.Name, &n)
	}
	inv.Fit = swapField(&out.Fit, o.f.Fit)
	if o.f.framingEdited() {
		if out.Framing != nil {
			old := *out.Framing
			inv.Framing = &old
		} else {
			inv.ClearFraming = true
		}
		switch {
		case o.f.ClearFraming:
			out.Framing = nil
		case o.f.Framing != nil:
			out.Framing = editFraming(*o.f.Framing, nil, nil, nil)
		default:
			out.Framing = editFraming(out.FramingOrDefault(), o.f.FramingX, o.f.FramingY, o.f.FramingZoom)
		}
	}
	inv.OpenOnLoad = swapField(&out.OpenOnLoad, o.f.OpenOnLoad)
	if o.f.MirrorOf != nil {
		old := ""
		if out.MirrorOf != nil {
			old = *out.MirrorOf
		}
		inv.MirrorOf = &old
		out.MirrorOf = nil
		if id := *o.f.MirrorOf; id != "" {
			out.MirrorOf = &id
		}
	}
	if o.f.Background != nil || o.f.ClearBackground {
		if out.Background != nil {
			old := *out.Background
			inv.Background = &old
		} else {
			inv.ClearBackground = true
		}
		out.Background = nil
		if o.f.Background != nil && *o.f.Background != "" {
			b := *o.f.Background
			out.Background = &b
		}
	}
	return opSetOutput{id: o.id, f: inv}, nil
}

func (c *Core) updateOutputLocked(x UpdateVideoOutput) error {
	f := x.Fields
	if f.Fit != nil && !slices.Contains(show.Fits, *f.Fit) {
		return fmt.Errorf("%w: adattamento %q", ErrInvalid, *f.Fit)
	}
	if f.Name != nil && strings.TrimSpace(*f.Name) == "" {
		return fmt.Errorf("%w: nome vuoto", ErrInvalid)
	}
	if err := validateFraming(f.FramingX, f.FramingY, f.FramingZoom); err != nil {
		return err
	}
	out, _ := c.show.VideoOutput(x.ID)
	if out == nil {
		return ErrNoOutput
	}
	if f.MirrorOf != nil {
		switch target, _ := c.show.VideoOutput(*f.MirrorOf); {
		case *f.MirrorOf == "":
			if out.IsMirror() { // diventa indipendente: tiene l'aspetto dell'originale
				f = withRootLook(f, c.show.RootOutput(out))
			}
		case target == nil:
			return ErrNoOutput
		case target.ID == x.ID || target.IsMirror():
			return fmt.Errorf("%w: uno specchio deve copiare una finestra normale", ErrInvalid)
		case len(c.show.MirrorsOf(x.ID)) > 0:
			return fmt.Errorf("%w: una finestra con specchi non può diventare uno specchio", ErrInvalid)
		}
	}
	key := ""
	others := f.Fit != nil || f.OpenOnLoad != nil || f.Background != nil || f.ClearBackground || f.MirrorOf != nil
	switch {
	case f.Name != nil && !others && !f.framingEdited():
		key = "output-name:" + x.ID
	case f.Name == nil && !others && f.Framing == nil && !f.ClearFraming:
		// Inquadratura regolata a passi: un solo annulla per campo.
		key = fmt.Sprintf("output-framing:%s:%t%t%t", x.ID, f.FramingX != nil, f.FramingY != nil, f.FramingZoom != nil)
	}
	return c.doLocked(opSetOutput{id: x.ID, f: f}, key)
}

func (c *Core) setOutputWindowLocked(x SetVideoOutputWindow) error {
	out, _ := c.show.VideoOutput(x.ID)
	if out == nil {
		return ErrNoOutput
	}
	changed := false
	set := func(dst *bool, v *bool) {
		if v != nil && *dst != *v {
			*dst, changed = *v, true
		}
	}
	set(&out.Borderless, x.Borderless)
	set(&out.Fullscreen, x.Fullscreen)
	if x.Geometry != nil && out.Geometry != *x.Geometry {
		out.Geometry, changed = *x.Geometry, true
	}
	switch {
	case x.ClearScreen && out.Screen != nil:
		out.Screen, changed = nil, true
	case x.Screen != nil && (out.Screen == nil || *out.Screen != *x.Screen):
		s := *x.Screen
		out.Screen, changed = &s, true
	}
	if changed {
		c.dirty = true
		c.version++
		c.emit(Event{Kind: EvShowChanged})
	}
	return nil
}

// withRootLook aggiunge a f adattamento, inquadratura e sfondo di root (se f
// non li cambia già): uno specchio che diventa indipendente non cambia
// aspetto.
func withRootLook(f VideoOutputFields, root *show.VideoOutput) VideoOutputFields {
	if f.Fit == nil {
		fit := root.Fit
		f.Fit = &fit
	}
	if !f.framingEdited() {
		if root.Framing != nil {
			fr := *root.Framing
			f.Framing = &fr
		} else {
			f.ClearFraming = true
		}
	}
	if f.Background == nil && !f.ClearBackground {
		if root.Background != nil {
			bg := *root.Background
			f.Background = &bg
		} else {
			f.ClearBackground = true
		}
	}
	return f
}

// duplicateOutputLocked crea uno specchio dell'originale di id.
func (c *Core) duplicateOutputLocked(id string) error {
	out, _ := c.show.VideoOutput(id)
	if out == nil {
		return ErrNoOutput
	}
	root := c.show.RootOutput(out)
	m := show.NewVideoOutput(fmt.Sprintf(MirrorOutputName, root.Name), root.Fit)
	rootID := root.ID
	m.MirrorOf = &rootID
	// Subito dopo l'originale e i suoi specchi.
	at := 0
	for i, o := range c.show.Settings.VideoOutputs {
		if o.ID == rootID || (o.IsMirror() && *o.MirrorOf == rootID) {
			at = i + 1
		}
	}
	return c.doLocked(opInsertOutput{index: at, out: m}, "")
}

// removeOutputLocked elimina una finestra; i suoi specchi diventano
// indipendenti con il suo aspetto (un solo passo di annulla).
func (c *Core) removeOutputLocked(id string) error {
	out, _ := c.show.VideoOutput(id)
	if out == nil {
		return ErrNoOutput
	}
	g := opGroup{}
	free := ""
	for _, m := range c.show.MirrorsOf(id) {
		g = append(g, opSetOutput{id: m, f: withRootLook(VideoOutputFields{MirrorOf: &free}, out)})
	}
	g = append(g, opDeleteOutput{id: id})
	return c.doLocked(g, "")
}

// ensureOutputLocked restituisce l'operazione che crea la prima finestra di
// uscita, se lo show non ne ha (nil altrimenti).
func (c *Core) ensureOutputOp() op {
	if len(c.show.Settings.VideoOutputs) > 0 {
		return nil
	}
	return opInsertOutput{index: 0, out: show.NewVideoOutput(fmt.Sprintf(DefaultOutputName, 1), c.defaults.OutputFit)}
}
