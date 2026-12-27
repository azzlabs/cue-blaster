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
	ColorStopKind = color.NRGBA{R: 0x02, G: 0x84, B: 0xc7, A: 0xff} // azzurro
)

// PrefLightTheme è la vecchia preferenza del tema chiaro (sostituita da
// PrefThemeMode, letta solo per migrare).
const PrefLightTheme = "ui.light_theme"

// appTheme è il tema di Fyne con la variante scelta nelle impostazioni
// (scuro di default: in scena si lavora al buio; chiaro; o quella del
// sistema) e la scala dell'interfaccia.
type appTheme struct {
	fyne.Theme
	mode  string // dark, light, system
	scale float32
}

// uiScaleFactor è la scala corrente, per le misure fisse del layout (colonne
// della lista).
var uiScaleFactor float32 = 1

// NewTheme restituisce il tema dell'applicazione secondo le preferenze.
func NewTheme(prefs fyne.Preferences) fyne.Theme {
	uiScaleFactor = uiScale(prefs)
	return appTheme{Theme: theme.DefaultTheme(), mode: themeMode(prefs), scale: uiScaleFactor}
}

// ThemeFor restituisce il tema chiaro o scuro a scala 1 (sviluppo).
func ThemeFor(light bool) fyne.Theme {
	mode := "dark"
	if light {
		mode = "light"
	}
	return appTheme{Theme: theme.DefaultTheme(), mode: mode, scale: 1}
}

func (t appTheme) variant(v fyne.ThemeVariant) fyne.ThemeVariant {
	switch t.mode {
	case "light":
		return theme.VariantLight
	case "system":
		return v
	}
	return theme.VariantDark
}

func (t appTheme) Color(name fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	v = t.variant(v)
	switch {
	case name == theme.ColorNamePrimary:
		return ColorPlayhead
	case v == theme.VariantLight && name == theme.ColorNameDisabled:
		// Il grigio di Fyne sul bianco è quasi invisibile (etichette secondarie).
		return color.NRGBA{A: 0x80}
	case name == theme.ColorNameSeparator:
		// Separatori più chiari di quelli di Fyne (nero pieno sul tema scuro).
		// Traslucidi, così restano leggeri sia sullo sfondo della finestra
		// sia su quello, più chiaro, dei menu.
		if v == theme.VariantLight {
			return color.NRGBA{A: 0x14}
		}
		return color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x1a}
	}
	return t.Theme.Color(name, v)
}

// compactInnerPadding riduce il margine interno di Fyne (8): voci dei menu,
// pulsanti, campi ed elenchi un po' più bassi.
const compactInnerPadding = 0.75

// compactPadding riduce lo spazio tra gli elementi di Fyne (4 → 3): tra le
// voci dei menu (che Fyne impila con questo spazio, senza una misura solo
// loro) e, di conseguenza, in tutti i layout.
const compactPadding = 0.75

func (t appTheme) Size(name fyne.ThemeSizeName) float32 {
	if name == sizeNameSection {
		// Di solito la dà roomyTheme (override dell'inspector), ma Fyne
		// dimentica l'override di un widget quando ne libera il renderer
		// (rimasto nascosto per un po'): senza questo il tema di base
		// risponderebbe 0 e il titolo della sezione sparirebbe.
		return t.Theme.Size(theme.SizeNameText)*t.scale + 3
	}
	switch name {
	case theme.SizeNameInnerPadding:
		return t.Theme.Size(name) * compactInnerPadding * t.scale
	case theme.SizeNamePadding:
		return t.Theme.Size(name) * compactPadding * t.scale
	}
	return t.Theme.Size(name) * t.scale
}

// applyTheme applica il tema delle preferenze.
func (m *MainWindow) applyTheme() {
	m.app.Settings().SetTheme(NewTheme(m.app.Preferences()))
	m.refreshMenu()
}

// toggleTheme passa dal tema scuro a quello chiaro e viceversa (menu Vista).
func (m *MainWindow) toggleTheme() {
	p := m.app.Preferences()
	mode := "light"
	if themeMode(p) == "light" {
		mode = "dark"
	}
	p.SetString(PrefThemeMode, mode)
	m.applyTheme()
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

// headphonesIcon segna le voci in cuffia (preascolto).
var headphonesIcon = theme.NewThemedResource(fyne.NewStaticResource("headphones.svg", []byte(
	`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">`+
		`<path fill="#000" d="M3 15v-3a9 9 0 0 1 18 0v3h-2v-3a7 7 0 0 0-14 0v3z"/>`+ // archetto pieno: Fyne ricolora il fill, non lo stroke
		`<rect fill="#000" x="3" y="13" width="5" height="8" rx="1.5"/>`+
		`<rect fill="#000" x="16" y="13" width="5" height="8" rx="1.5"/></svg>`)))

// slideshowIcon è l'icona delle cue slideshow: due immagini sovrapposte
// (tema chiaro e scuro: il colore lo dà theme.NewThemedResource).
var slideshowIcon = theme.NewThemedResource(fyne.NewStaticResource("slideshow.svg", []byte(
	`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">`+
		`<path fill="#000" d="M7 3h13a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2h-1v-2h1V5H7v1H5V5a2 2 0 0 1 2-2z"/>`+
		`<path fill="#000" d="M4 7h12a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V9a2 2 0 0 1 2-2zm0 2v10h12V9zm1.5 8 3-4 2.2 2.7 1.6-2 2.2 3.3z"/></svg>`)))

// midiIcon è l'icona delle cue MIDI: una presa DIN a 5 poli.
var midiIcon = theme.NewThemedResource(fyne.NewStaticResource("midi.svg", []byte(
	`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">`+
		`<path fill="#000" fill-rule="evenodd" d="M12 2a10 10 0 1 1 0 20 10 10 0 0 1 0-20zm0 2a8 8 0 1 0 0 16 8 8 0 0 0 0-16z"/>`+
		`<rect fill="#000" x="10.5" y="4.5" width="3" height="2" rx=".5"/>`+
		`<circle fill="#000" cx="7" cy="12" r="1.4"/><circle fill="#000" cx="17" cy="12" r="1.4"/>`+
		`<circle fill="#000" cx="8.5" cy="15.6" r="1.4"/><circle fill="#000" cx="15.5" cy="15.6" r="1.4"/>`+
		`<circle fill="#000" cx="12" cy="17" r="1.4"/></svg>`)))
