package core

import (
	"github.com/azzlabs/cue-blaster/internal/show"
)

// ShowDefaults are the values a new show is created with (app
// settings): from then on those saved in the show apply.
type ShowDefaults struct {
	LoudnessTargetLUFS float64
	PanicFade          float64
	FadeIn             float64 // fade-in suggested for new cues
	FadeOut            float64 // fade-out suggested for new cues
	Limiter            bool
}

// Defaults are the app defaults for new shows, cues and output windows.
type Defaults struct {
	Show      ShowDefaults
	Cue       show.CueDefaults
	OutputFit string // fit of new output windows
}

// FactoryDefaults are the factory defaults.
func FactoryDefaults() Defaults {
	return Defaults{
		Show:      ShowDefaults{LoudnessTargetLUFS: DefaultTargetLUFS, PanicFade: 1, FadeIn: 0, FadeOut: 2, Limiter: true},
		Cue:       show.DefaultCueDefaults(),
		OutputFit: show.FitContain,
	}
}

// SetDefaults sets the defaults for the next shows, cues and windows.
// It does not change the open show.
func (c *Core) SetDefaults(d Defaults) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.defaults = d
}

// Defaults returns the current defaults.
func (c *Core) Defaults() Defaults {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.defaults
}

// applyShowDefaults sets the app defaults on a new show.
func applyShowDefaults(s *show.Show, d ShowDefaults) {
	st := &s.Settings
	if d.LoudnessTargetLUFS != 0 {
		st.LoudnessTargetLUFS = min(max(d.LoudnessTargetLUFS, MinTargetLUFS), MaxTargetLUFS)
	}
	st.PanicFade = max(d.PanicFade, 0)
	st.DefaultFadeIn = max(d.FadeIn, 0)
	st.DefaultFadeOut = max(d.FadeOut, 0)
	st.Outputs.Main.Limiter = d.Limiter
}

// ApplyShowDefaults applies the new-show defaults to the untitled show
// created at startup, if it has not been touched yet. Unlike NewShow
// it does not delete the recovery save of the untitled show.
func (c *Core) ApplyShowDefaults() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.path != "" || c.dirty {
		return
	}
	applyShowDefaults(c.show, c.defaults.Show)
	c.version++
	c.applyMasterLocked()
	c.emit(Event{Kind: EvShowLoaded})
}
