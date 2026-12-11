package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// Colori di stato condivisi (vedi specs/05-interfaccia.md#tema).
var (
	ColorPlaying  = color.NRGBA{R: 0x22, G: 0xc5, B: 0x5e, A: 0xff} // verde
	ColorFading   = color.NRGBA{R: 0xea, G: 0xb3, B: 0x08, A: 0xff} // giallo
	ColorPlayhead = color.NRGBA{R: 0x3b, G: 0x82, B: 0xf6, A: 0xff} // blu
	ColorError    = color.NRGBA{R: 0xef, G: 0x44, B: 0x44, A: 0xff} // rosso
)

// PrefLightTheme è la preferenza dell'app per il tema chiaro.
const PrefLightTheme = "ui.light_theme"

// appTheme forza una variante del tema di Fyne, indipendentemente dalle
// impostazioni del sistema: scuro di default (in scena si lavora al buio),
// chiaro a scelta dal menu Vista.
type appTheme struct {
	fyne.Theme
	variant fyne.ThemeVariant
}

// NewTheme restituisce il tema dell'applicazione secondo le preferenze.
func NewTheme(prefs fyne.Preferences) fyne.Theme { return ThemeFor(prefs.Bool(PrefLightTheme)) }

// ThemeFor restituisce il tema chiaro o scuro.
func ThemeFor(light bool) fyne.Theme {
	v := theme.VariantDark
	if light {
		v = theme.VariantLight
	}
	return appTheme{Theme: theme.DefaultTheme(), variant: v}
}

func (t appTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	switch {
	case name == theme.ColorNamePrimary:
		return ColorPlayhead
	case t.variant == theme.VariantLight && name == theme.ColorNameDisabled:
		// Il grigio di Fyne sul bianco è quasi invisibile (etichette secondarie).
		return color.NRGBA{A: 0x80}
	}
	return t.Theme.Color(name, t.variant)
}

// toggleTheme passa dal tema scuro a quello chiaro e viceversa.
func (m *MainWindow) toggleTheme() {
	p := m.app.Preferences()
	p.SetBool(PrefLightTheme, !p.Bool(PrefLightTheme))
	m.app.Settings().SetTheme(NewTheme(p))
	m.refreshMenu()
}

// cueColors sono i colori delle cue (Cue.Color), nell'ordine di show.CueColors.
var cueColors = map[string]color.NRGBA{
	"red":    {R: 0xe5, G: 0x48, B: 0x4d, A: 0xff},
	"orange": {R: 0xf7, G: 0x6b, B: 0x15, A: 0xff},
	"yellow": {R: 0xff, G: 0xc5, B: 0x3d, A: 0xff},
	"green":  {R: 0x46, G: 0xa7, B: 0x58, A: 0xff},
	"blue":   {R: 0x00, G: 0x90, B: 0xff, A: 0xff},
	"purple": {R: 0x8e, G: 0x4e, B: 0xc6, A: 0xff},
}

// imageAudioIcon è l'icona delle cue immagine + audio: un'immagine con una
// nota (tema chiaro e scuro: il colore lo dà theme.NewThemedResource).
var imageAudioIcon = theme.NewThemedResource(fyne.NewStaticResource("image-audio.svg", []byte(
	`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">`+
		`<path fill="#000" d="M3 4h13a1 1 0 0 1 1 1v6.5a4.5 4.5 0 0 0-2 .5V6H4v10l3.5-4.5 2.5 3 1.6-2.1A4.5 4.5 0 0 0 11 16.5V17H3a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1z"/>`+
		`<path fill="#000" d="M21 11v7.5a2.5 2.5 0 1 1-1.5-2.3V13h-3v5.5a2.5 2.5 0 1 1-1.5-2.3V11z"/></svg>`)))
