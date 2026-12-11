package ui

import (
	"fyne.io/fyne/v2"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// Impostazioni dell'app (fyne.Preferences), vedi specs/05-interfaccia.md#impostazioni.
const (
	// Generale
	PrefReopenLast   = "general.reopen_last"   // riapre l'ultimo show all'avvio
	prefConfirmQuit  = "general.confirm_quit"  // conferma alla chiusura con cue attive
	PrefStartInScene = "scene.start_locked"    // avvio in modalità scena
	prefDoubleStop   = "scene.double_stop_cut" // stop tutto due volte = stop secco
	prefDoubleWindow = "scene.double_stop_window"
	prefBlinkSeconds = "scene.blink_seconds" // lampeggio del tempo rimanente (0 = no)

	// Nuovi show (PrefDefaultTarget è in loudness.go)
	prefShowPanicFade = "defaults.show.panic_fade"
	prefShowFadeIn    = "defaults.show.fade_in"
	prefShowFadeOut   = "defaults.show.fade_out"
	prefShowLimiter   = "defaults.show.limiter"

	// Nuove cue e finestre
	prefCueVolume     = "defaults.cue.volume_db"
	prefCueCurve      = "defaults.cue.fade_curve"
	prefCueFadeAtEnd  = "defaults.cue.fade_out_at_end"
	prefCueLoop       = "defaults.cue.loop"
	prefCueFollow     = "defaults.cue.follow"
	prefCueOverlap    = "defaults.cue.follow_overlap"
	prefCueStopOthers = "defaults.cue.stop_others"
	prefCueStopOnOth  = "defaults.cue.stop_on_other_start"
	prefCueImageDur   = "defaults.cue.image_duration" // ≤ 0 = finché non viene fermata
	prefCueVideoAudio = "defaults.cue.use_video_audio"
	prefCueFit        = "defaults.cue.fit" // "" = quello della finestra
	prefOutputFit     = "defaults.output.fit"

	// Aspetto
	PrefThemeMode = "ui.theme"   // "dark", "light", "system"
	PrefUIScale   = "ui.scale"   // 1 = 100%
	prefKeys      = "ui.keys.v1" // scorciatoie rimappate (JSON)
	defaultBlink  = 10.0         // s
	defaultDouble = 1.0          // s
)

// LoadDefaults legge dalle preferenze i default per show, cue e finestre nuove.
func LoadDefaults(p fyne.Preferences) core.Defaults {
	f := core.FactoryDefaults()
	d := core.Defaults{
		Show: core.ShowDefaults{
			LoudnessTargetLUFS: DefaultTarget(p),
			PanicFade:          p.FloatWithFallback(prefShowPanicFade, f.Show.PanicFade),
			FadeIn:             p.FloatWithFallback(prefShowFadeIn, f.Show.FadeIn),
			FadeOut:            p.FloatWithFallback(prefShowFadeOut, f.Show.FadeOut),
			Limiter:            p.BoolWithFallback(prefShowLimiter, f.Show.Limiter),
		},
		Cue: show.CueDefaults{
			VolumeDB:      p.FloatWithFallback(prefCueVolume, f.Cue.VolumeDB),
			FadeCurve:     p.StringWithFallback(prefCueCurve, f.Cue.FadeCurve),
			FadeOutAtEnd:  p.BoolWithFallback(prefCueFadeAtEnd, f.Cue.FadeOutAtEnd),
			Loop:          p.BoolWithFallback(prefCueLoop, f.Cue.Loop),
			Follow:        p.BoolWithFallback(prefCueFollow, f.Cue.Follow),
			FollowOverlap: p.FloatWithFallback(prefCueOverlap, f.Cue.FollowOverlap),
			StopOthers:    p.BoolWithFallback(prefCueStopOthers, f.Cue.StopOthers),
			StopOnOther:   p.BoolWithFallback(prefCueStopOnOth, f.Cue.StopOnOther),
			UseVideoAudio: p.BoolWithFallback(prefCueVideoAudio, f.Cue.UseVideoAudio),
		},
		OutputFit: p.StringWithFallback(prefOutputFit, f.OutputFit),
	}
	if v := p.Float(prefCueImageDur); v > 0 {
		d.Cue.ImageDuration = &v
	}
	if v := p.String(prefCueFit); v != "" {
		d.Cue.Fit = &v
	}
	return d
}

// themeMode restituisce la modalità del tema: dark, light o system. Migra la
// vecchia preferenza booleana del tema chiaro.
func themeMode(p fyne.Preferences) string {
	switch v := p.String(PrefThemeMode); v {
	case "dark", "light", "system":
		return v
	}
	if p.Bool(PrefLightTheme) {
		return "light"
	}
	return "dark"
}

func uiScale(p fyne.Preferences) float32 {
	s := float32(p.FloatWithFallback(PrefUIScale, 1))
	return min(max(s, 0.75), 2)
}
