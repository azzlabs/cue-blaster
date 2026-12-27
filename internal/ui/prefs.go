package ui

import (
	"fyne.io/fyne/v2"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// App settings (fyne.Preferences), see specs/05-interface.md#settings.
const (
	// General
	PrefReopenLast   = "general.reopen_last"   // reopen the last show at startup
	prefConfirmQuit  = "general.confirm_quit"  // confirm on quit with active cues
	PrefStartInScene = "scene.start_locked"    // start in show mode
	prefDoubleStop   = "scene.double_stop_cut" // stop all twice = hard stop
	prefDoubleWindow = "scene.double_stop_window"
	prefBlinkSeconds = "scene.blink_seconds" // remaining-time blinking (0 = no)

	// New shows (PrefDefaultTarget is in loudness.go)
	prefShowPanicFade = "defaults.show.panic_fade"
	prefShowFadeIn    = "defaults.show.fade_in"
	prefShowFadeOut   = "defaults.show.fade_out"
	prefShowLimiter   = "defaults.show.limiter"

	// New cues and windows
	prefCueVolume     = "defaults.cue.volume_db"
	prefCueCurve      = "defaults.cue.fade_curve"
	prefCueFadeAtEnd  = "defaults.cue.fade_out_at_end"
	prefCueLoop       = "defaults.cue.loop"
	prefCueFollow     = "defaults.cue.follow"
	prefCueOverlap    = "defaults.cue.follow_overlap"
	prefCueStopOthers = "defaults.cue.stop_others"
	prefCueStopOnOth  = "defaults.cue.stop_on_other_start"
	prefCueImageDur   = "defaults.cue.image_duration" // ≤ 0 = until stopped
	prefCueVideoAudio = "defaults.cue.use_video_audio"
	prefCueFit        = "defaults.cue.fit" // "" = the window's
	prefOutputFit     = "defaults.output.fit"

	// Appearance
	PrefThemeMode = "ui.theme"   // "dark", "light", "system"
	PrefUIScale   = "ui.scale"   // 1 = 100%
	prefKeys      = "ui.keys.v1" // remapped shortcuts (JSON)
	defaultBlink  = 10.0         // s
	defaultDouble = 1.0          // s
)

// LoadDefaults reads from the preferences the defaults for new shows, cues and windows.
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

// themeMode returns the theme mode: dark, light or system. It migrates the
// old boolean light theme preference.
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
