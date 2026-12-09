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

// darkTheme forza la variante scura del tema di Fyne, indipendentemente dalle
// impostazioni del sistema: in scena si lavora al buio.
type darkTheme struct{ fyne.Theme }

// NewTheme restituisce il tema dell'applicazione.
func NewTheme() fyne.Theme { return darkTheme{theme.DefaultTheme()} }

func (t darkTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	if name == theme.ColorNamePrimary {
		return ColorPlayhead
	}
	return t.Theme.Color(name, theme.VariantDark)
}
