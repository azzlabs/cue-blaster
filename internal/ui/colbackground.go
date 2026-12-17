package ui

import (
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// Sfondo della collezione (vedi specs/08-video.md#sfondo-della-collezione).

// syncBackdrops mostra sulle finestre lo sfondo della collezione attiva.
func (o *outputs) syncBackdrops() {
	var bs []core.Backdrop
	if b, ok := o.m.core.BackdropOf(o.m.colID); ok {
		bs = append(bs, b)
	}
	o.mgr.SetBackdrops(bs)
}

// collectionBackgroundDialog sceglie lo sfondo (immagine o video in loop) e
// la finestra di uscita di una collezione.
func (m *MainWindow) collectionBackgroundDialog(colID string) {
	col, _ := m.snap.Show.Collection(colID)
	if col == nil || m.snap.SceneMode {
		return
	}
	file, output := "", ""
	if b := col.Background; b != nil {
		file = b.File
		if b.Output != nil {
			output = *b.Output
		}
	}
	fileLabel := widget.NewLabel("")
	fileLabel.Wrapping = fyne.TextWrapBreak
	showFile := func() {
		if file == "" {
			fileLabel.SetText(i18n.T("colbg.none"))
		} else {
			fileLabel.SetText(file)
		}
	}
	showFile()

	outs := m.snap.Show.Settings.VideoOutputs
	ids := []string{""}
	labels := []string{i18n.T("colbg.first_output")}
	for _, o := range outs {
		if o.IsMirror() {
			continue // uno specchio mostra già quello del suo originale
		}
		ids = append(ids, o.ID)
		labels = append(labels, o.Name)
	}
	outSel := widget.NewSelect(labels, nil)
	outSel.SetSelectedIndex(0)
	for i, id := range ids {
		if id == output {
			outSel.SetSelectedIndex(i)
		}
	}

	var d dialog.Dialog
	choose := widget.NewButtonWithIcon(i18n.T("colbg.choose"), theme.FolderOpenIcon(), func() {
		fd := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
			if err != nil || r == nil {
				return
			}
			_ = r.Close()
			file = r.URI().Path()
			m.rememberDir(filepath.Dir(file))
			showFile()
		}, m.win)
		fd.SetFilter(storage.NewExtensionFileFilter(append(show.ImageExtensions(), show.VideoExtensions()...)))
		m.prepareFileDialog(fd)
		fd.Show()
	})
	remove := widget.NewButtonWithIcon(i18n.T("colbg.remove"), theme.ContentClearIcon(), func() {
		file = ""
		showFile()
	})
	form := widget.NewForm(
		widget.NewFormItem(i18n.T("colbg.file"), fileLabel),
		widget.NewFormItem("", container.NewHBox(choose, remove)),
		widget.NewFormItem(i18n.T("visual.output"), outSel),
		widget.NewFormItem("", hint(i18n.T("colbg.hint"))),
	)
	d = dialog.NewCustomConfirm(i18n.T("colbg.title", col.Name), i18n.T("settings.apply"), i18n.T("dialog.cancel"), form,
		func(ok bool) {
			if !ok {
				return
			}
			x := core.SetCollectionBackground{ID: colID, File: file}
			if i := outSel.SelectedIndex(); i > 0 {
				x.Output = &ids[i]
			}
			m.exec(x)
		}, m.win)
	d.Resize(fyne.NewSize(520, d.MinSize().Height))
	d.Show()
}
