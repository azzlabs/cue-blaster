package ui

import (
	"errors"
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// outputsPanel è la scheda "Uscite video" della barra laterale (vedi
// specs/08-video.md#pannello-uscite-video).
type outputsPanel struct {
	m     *MainWindow
	list  *fyne.Container
	empty fyne.CanvasObject
	vlc   *widget.Label
	root  fyne.CanvasObject
	onAir map[string]string
}

func newOutputsPanel(m *MainWindow) *outputsPanel {
	p := &outputsPanel{m: m, list: container.NewVBox()}
	p.empty = hint(i18n.T("outputs.empty"))
	p.vlc = widget.NewLabel("")
	p.vlc.Wrapping = fyne.TextWrapWord
	p.vlc.Importance = widget.WarningImportance
	p.vlc.Hide()
	add := widget.NewButtonWithIcon("", theme.ContentAddIcon(), func() { m.outputs.add() })
	add.Importance = widget.LowImportance
	ident := widget.NewButtonWithIcon(i18n.T("outputs.identify"), theme.VisibilityIcon(), func() { m.outputs.identify() })
	ident.Importance = widget.LowImportance
	here := widget.NewButtonWithIcon(i18n.T("outputs.bring_all_here"), theme.ViewRestoreIcon(), func() { m.outputs.bringAllHere() })
	here.Importance = widget.LowImportance
	buttons := container.NewVBox(container.NewHBox(add, layout.NewSpacer(), ident), here)
	p.root = container.NewBorder(nil, buttons, nil, nil,
		container.NewVScroll(container.NewVBox(p.vlc, p.empty, p.list)))
	return p
}

func (p *outputsPanel) object() fyne.CanvasObject { return p.root }

// refresh ricostruisce le schede delle finestre.
func (p *outputsPanel) refresh() {
	o := p.m.outputs
	if o == nil {
		return
	}
	if o.vlcErr != nil {
		p.vlc.SetText(i18n.T("outputs.vlc_missing"))
		p.vlc.Show()
	} else {
		p.vlc.Hide()
	}
	defs := p.m.snap.Show.Settings.VideoOutputs
	if len(defs) == 0 {
		p.empty.Show()
	} else {
		p.empty.Hide()
	}
	p.onAir = o.mgr.OnAir()
	p.list.RemoveAll()
	for _, d := range defs {
		p.list.Add(p.card(d))
	}
	p.list.Refresh()
	if p.m.panels != nil {
		p.m.panels.refreshSideRail() // gli occhi della barra laterale chiusa
	}
}

// updateOnAir aggiorna la riga "in onda" se è cambiata (dal ciclo live).
func (p *outputsPanel) updateOnAir() {
	if p.m.outputs == nil {
		return
	}
	cur := p.m.outputs.mgr.OnAir()
	changed := len(cur) != len(p.onAir)
	for k, v := range cur {
		if p.onAir[k] != v {
			changed = true
		}
	}
	if changed {
		p.refresh()
	}
}

func (p *outputsPanel) card(d show.VideoOutput) fyne.CanvasObject {
	o := p.m.outputs
	w := o.wins[d.ID]
	open := w != nil && w.open
	dot := widget.NewLabel("○")
	if open {
		dot.SetText("●")
		dot.Importance = widget.SuccessImportance
	}
	name := widget.NewLabelWithStyle(d.Name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	name.Truncation = fyne.TextTruncateEllipsis
	flags := ""
	if d.Fullscreen {
		flags += " ⛶"
	}
	if d.Borderless {
		flags += " ▢"
	}
	screen := widget.NewLabel(o.screenLabel(d.ID) + flags)
	screen.SizeName = theme.SizeNameCaptionText
	screen.Truncation = fyne.TextTruncateEllipsis
	onAir := i18n.T("outputs.on_air_none")
	if id := p.onAir[d.ID]; id != "" {
		if q, _, _ := p.m.snap.Show.FindCue(id); q != nil {
			onAir = i18n.T("outputs.on_air", q.Number+" · "+q.Name)
		}
	}
	air := widget.NewLabel(onAir)
	air.SizeName = theme.SizeNameCaptionText
	air.Truncation = fyne.TextTruncateEllipsis
	if p.onAir[d.ID] != "" {
		air.Importance = widget.SuccessImportance
	} else {
		air.Importance = widget.LowImportance
	}

	toggleIcon := theme.VisibilityIcon()
	if open {
		toggleIcon = theme.VisibilityOffIcon()
	}
	toggle := widget.NewButtonWithIcon("", toggleIcon, func() {
		if w := o.wins[d.ID]; w != nil {
			w.toggle()
		}
	})
	toggle.Importance = widget.LowImportance
	var more *widget.Button
	more = widget.NewButtonWithIcon("", theme.MoreHorizontalIcon(), func() {
		c := fyne.CurrentApp().Driver().CanvasForObject(more)
		pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(more).Add(fyne.NewPos(0, more.Size().Height))
		widget.ShowPopUpMenuAtPosition(o.menuFor(d.ID), c, pos)
	})
	more.Importance = widget.LowImportance
	head := container.NewBorder(nil, nil, dot, container.NewHBox(toggle, more), name)
	card := container.NewVBox(head)
	if root := o.rootID(d.ID); root != d.ID {
		if rd := o.def(root); rd != nil {
			mirror := widget.NewLabel("↳ " + i18n.T("outputs.mirror_of", rd.Name))
			mirror.SizeName = theme.SizeNameCaptionText
			mirror.Truncation = fyne.TextTruncateEllipsis
			card.Add(mirror)
		}
	}
	card.Add(screen)
	card.Add(air)
	card.Add(widget.NewSeparator())
	return card
}

// ---------------------------------------------------------------- proprietà

func (o *outputs) propertiesDialog(id string) {
	d := o.def(id)
	if d == nil {
		return
	}
	m := o.m
	sh := m.snap.Show
	look := sh.RootOutput(d) // uno specchio ha l'aspetto del suo originale
	name := widget.NewEntry()
	name.SetText(d.Name)
	fitLabels := make([]string, len(show.Fits))
	for i, f := range show.Fits {
		fitLabels[i] = i18n.T("fit." + f)
	}
	fit := widget.NewSelect(fitLabels, nil)
	if i := slices.Index(show.Fits, look.Fit); i >= 0 {
		fit.SetSelectedIndex(i)
	}
	openOnLoad := widget.NewCheck(i18n.T("outputs.open_on_load"), nil)
	openOnLoad.SetChecked(d.OpenOnLoad)
	bg := ""
	if look.Background != nil {
		bg = *look.Background
	}
	bgLabel := widget.NewLabel("")
	bgLabel.Truncation = fyne.TextTruncateEllipsis
	setBG := func(p string) {
		bg = p
		if p == "" {
			bgLabel.SetText(i18n.T("outputs.background_black"))
		} else {
			bgLabel.SetText(show.NameFromPath(p))
		}
	}
	setBG(bg)
	choose := widget.NewButtonWithIcon("", theme.FileImageIcon(), func() {
		fd := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
			if err != nil || r == nil {
				return
			}
			_ = r.Close()
			setBG(r.URI().Path())
		}, m.win)
		fd.SetFilter(storage.NewExtensionFileFilter(show.ImageExtensions()))
		m.prepareFileDialog(fd)
		fd.Show()
	})
	clearBG := widget.NewButtonWithIcon("", theme.ContentClearIcon(), func() { setBG("") })
	// Inquadratura predefinita delle cue (vedi specs/08-video.md#inquadratura-e-luminosità).
	cur := look.FramingOrDefault()
	posX, posY, zoom := widget.NewEntry(), widget.NewEntry(), widget.NewEntry()
	setFraming := func(f show.Framing) {
		posX.SetText(formatPercent(f.X))
		posY.SetText(formatPercent(f.Y))
		zoom.SetText(formatPercent(f.Zoom))
	}
	setFraming(cur)
	center := widget.NewButtonWithIcon(i18n.T("outputs.framing_reset"), theme.ViewRestoreIcon(),
		func() { setFraming(show.DefaultFraming) })
	center.Importance = widget.LowImportance

	// Specchio di: le altre finestre normali. Una finestra con specchi non
	// può diventare uno specchio.
	mirrorIDs := []string{""}
	mirrorLabels := []string{i18n.T("outputs.mirror_none")}
	for _, x := range sh.Settings.VideoOutputs {
		if x.ID != id && !x.IsMirror() {
			mirrorIDs = append(mirrorIDs, x.ID)
			mirrorLabels = append(mirrorLabels, x.Name)
		}
	}
	mirrorOf := widget.NewSelect(mirrorLabels, nil)
	mirrorOf.SetSelectedIndex(0)
	if d.IsMirror() {
		mirrorOf.SetSelectedIndex(max(slices.Index(mirrorIDs, *d.MirrorOf), 0))
	}
	mirrorHint := layout.NewSpacer()
	if len(sh.MirrorsOf(id)) > 0 {
		mirrorOf.Disable()
		mirrorHint = hint(i18n.T("outputs.mirror_has_mirrors"))
	}
	lookInputs := []fyne.Disableable{fit, posX, posY, zoom, center, choose, clearBG}
	mirrorOf.OnChanged = func(string) {
		for _, in := range lookInputs {
			if mirrorOf.SelectedIndex() > 0 {
				in.Disable()
			} else {
				in.Enable()
			}
		}
	}
	mirrorOf.OnChanged("")
	form := []*widget.FormItem{
		widget.NewFormItem(i18n.T("outputs.name"), name),
		widget.NewFormItem(i18n.T("outputs.mirror"), mirrorOf),
		widget.NewFormItem("", mirrorHint),
		widget.NewFormItem(i18n.T("outputs.fit"), fit),
		widget.NewFormItem(i18n.T("outputs.background"), container.NewBorder(nil, nil, nil,
			container.NewHBox(choose, clearBG), bgLabel)),
		widget.NewFormItem(i18n.T("visual.position"), framingPair(posX, posY)),
		widget.NewFormItem(i18n.T("visual.zoom"), container.NewBorder(nil, nil, nil, center, zoom)),
		widget.NewFormItem("", hint(i18n.T("outputs.framing_hint"))),
		widget.NewFormItem("", openOnLoad),
	}
	dlg := dialog.NewForm(i18n.T("outputs.properties_title"), i18n.T("settings.apply"), i18n.T("dialog.cancel"), form,
		func(ok bool) {
			if !ok {
				return
			}
			f := core.VideoOutputFields{}
			newMirror := mirrorIDs[max(mirrorOf.SelectedIndex(), 0)]
			oldMirror := ""
			if d.IsMirror() {
				oldMirror = *d.MirrorOf
			}
			if newMirror != oldMirror {
				f.MirrorOf = &newMirror
			}
			// L'aspetto (adattamento, inquadratura, sfondo) si cambia solo su
			// una finestra che resta o diventa normale; da specchio a normale
			// il nucleo copia quello dell'originale, qui si applicano le
			// modifiche dell'utente rispetto a quello.
			ownLook := newMirror == ""
			var nf show.Framing
			var errs []error
			for _, x := range []struct {
				e   *widget.Entry
				dst *float64
			}{{posX, &nf.X}, {posY, &nf.Y}, {zoom, &nf.Zoom}} {
				v, err := parsePercent(x.e.Text)
				*x.dst = v
				errs = append(errs, err)
			}
			switch {
			case !ownLook:
			case errors.Join(errs...) != nil:
				m.showWarning(i18n.T("warn.bad_framing"))
			case nf != cur && nf == show.DefaultFraming:
				f.ClearFraming = true
			case nf != cur:
				f.Framing = &nf
			}
			if f.Framing != nil && nf.Clamp() != nf {
				m.showWarning(i18n.T("warn.bad_framing"))
				f.Framing = nil
			}
			if name.Text != d.Name {
				f.Name = &name.Text
			}
			if i := fit.SelectedIndex(); ownLook && i >= 0 && show.Fits[i] != look.Fit {
				f.Fit = &show.Fits[i]
			}
			if openOnLoad.Checked != d.OpenOnLoad {
				v := openOnLoad.Checked
				f.OpenOnLoad = &v
			}
			old := ""
			if look.Background != nil {
				old = *look.Background
			}
			if ownLook && bg != old {
				if bg == "" {
					f.ClearBackground = true
				} else {
					f.Background = &bg
				}
			}
			if f != (core.VideoOutputFields{}) {
				m.exec(core.UpdateVideoOutput{ID: id, Fields: f})
			}
		}, m.win)
	dlg.Resize(fyne.NewSize(460, 0))
	dlg.Show()
}

func (o *outputs) remove(id string) {
	d := o.def(id)
	if d == nil {
		return
	}
	dialog.ShowConfirm(i18n.T("outputs.remove_title"), i18n.T("outputs.remove_question", d.Name), func(ok bool) {
		if ok {
			o.m.exec(core.RemoveVideoOutput{ID: id})
		}
	}, o.m.win)
}
