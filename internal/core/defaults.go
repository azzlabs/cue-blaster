package core

import (
	"github.com/azzlabs/cue-blaster/internal/show"
)

// ShowDefaults sono i valori con cui nasce uno show nuovo (impostazioni
// dell'app): da lì in poi valgono quelli salvati nello show.
type ShowDefaults struct {
	LoudnessTargetLUFS float64
	PanicFade          float64
	FadeIn             float64 // fade-in proposto alle nuove cue
	FadeOut            float64 // fade-out proposto alle nuove cue
	Limiter            bool
}

// Defaults sono i default dell'app per show, cue e finestre di uscita nuove.
type Defaults struct {
	Show      ShowDefaults
	Cue       show.CueDefaults
	OutputFit string // adattamento delle nuove finestre di uscita
}

// FactoryDefaults sono i default di fabbrica.
func FactoryDefaults() Defaults {
	return Defaults{
		Show:      ShowDefaults{LoudnessTargetLUFS: DefaultTargetLUFS, PanicFade: 1, FadeIn: 0, FadeOut: 2, Limiter: true},
		Cue:       show.DefaultCueDefaults(),
		OutputFit: show.FitContain,
	}
}

// SetDefaults imposta i default per i prossimi show, cue e finestre.
// Non cambia lo show aperto.
func (c *Core) SetDefaults(d Defaults) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.defaults = d
}

// Defaults restituisce i default correnti.
func (c *Core) Defaults() Defaults {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.defaults
}

// applyShowDefaults imposta su uno show nuovo i default dell'app.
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

// ApplyShowDefaults applica i default dei nuovi show allo show senza nome
// creato all'avvio, se non è ancora stato toccato. A differenza di NewShow
// non cancella il salvataggio di recupero dello show senza nome.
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
