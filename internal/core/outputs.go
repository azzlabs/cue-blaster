package core

import (
	"fmt"
	"slices"
	"strings"

	"github.com/azzlabs/cue-blaster/internal/show"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Video output windows (see specs/08-video.md#video-output-windows).

// DefaultOutputName is the name of the window created with the first visual cue.
const DefaultOutputName = "Uscita %d"

// MirrorOutputName is the name of a newly created mirror.
const MirrorOutputName = "%s (specchio)"

// ErrNoOutput reports a nonexistent output window.
var ErrNoOutput = i18n.Wrap("err.no_output", ErrNotFound)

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
		return i18n.Errorf("err.output_fit", ErrInvalid, *f.Fit)
	}
	if f.Name != nil && strings.TrimSpace(*f.Name) == "" {
		return i18n.Errorf("err.empty_name", ErrInvalid)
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
			if out.IsMirror() { // it becomes independent: it keeps the original's look
				f = withRootLook(f, c.show.RootOutput(out))
			}
		case target == nil:
			return ErrNoOutput
		case target.ID == x.ID || target.IsMirror():
			return i18n.Errorf("err.mirror_normal", ErrInvalid)
		case len(c.show.MirrorsOf(x.ID)) > 0:
			return i18n.Errorf("err.mirror_has_mirrors", ErrInvalid)
		}
	}
	key := ""
	others := f.Fit != nil || f.OpenOnLoad != nil || f.Background != nil || f.ClearBackground || f.MirrorOf != nil
	switch {
	case f.Name != nil && !others && !f.framingEdited():
		key = "output-name:" + x.ID
	case f.Name == nil && !others && f.Framing == nil && !f.ClearFraming:
		// Framing adjusted in steps: a single undo per field.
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

// withRootLook adds root's fit, framing and background to f (if f
// does not already change them): a mirror that becomes independent does not change
// look.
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

// duplicateOutputLocked creates a mirror of the original of id.
func (c *Core) duplicateOutputLocked(id string) error {
	out, _ := c.show.VideoOutput(id)
	if out == nil {
		return ErrNoOutput
	}
	root := c.show.RootOutput(out)
	m := show.NewVideoOutput(fmt.Sprintf(MirrorOutputName, root.Name), root.Fit)
	rootID := root.ID
	m.MirrorOf = &rootID
	// Right after the original and its mirrors.
	at := 0
	for i, o := range c.show.Settings.VideoOutputs {
		if o.ID == rootID || (o.IsMirror() && *o.MirrorOf == rootID) {
			at = i + 1
		}
	}
	return c.doLocked(opInsertOutput{index: at, out: m}, "")
}

// removeOutputLocked deletes a window; its mirrors become
// independent with its look (a single undo step).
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

// ensureOutputLocked returns the operation that creates the first output
// window, if the show has none (nil otherwise).
func (c *Core) ensureOutputOp() op {
	if len(c.show.Settings.VideoOutputs) > 0 {
		return nil
	}
	return opInsertOutput{index: 0, out: show.NewVideoOutput(fmt.Sprintf(DefaultOutputName, 1), c.defaults.OutputFit)}
}
