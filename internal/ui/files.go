package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/decode"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

const (
	prefRecent  = "ui.recent_files"
	prefLastDir = "ui.last_dir"
	maxRecent   = 10
)

// ---------------------------------------------------------------- show

func (m *MainWindow) newShow() {
	m.askSaveThen(func() {
		m.exec(core.NewShow{Name: i18n.T("show.untitled"), FirstCollection: i18n.T("collection.default_name", 1),
			LoudnessTargetLUFS: DefaultTarget(m.app.Preferences())})
	})
}

func (m *MainWindow) openShowDialog() {
	m.askSaveThen(func() {
		d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
			if err != nil || r == nil {
				return
			}
			_ = r.Close()
			m.openPath(r.URI().Path())
		}, m.win)
		d.SetFilter(storage.NewExtensionFileFilter([]string{show.Extension}))
		m.setDialogLocation(d)
		d.Show()
	})
}

func (m *MainWindow) openPath(path string) {
	open := func(recover bool) {
		if m.exec(core.OpenShow{Path: path, Recover: recover}) {
			m.addRecent(path)
			m.rememberDir(filepath.Dir(path))
		}
	}
	if auto, ok := m.core.RecoveryFile(path); ok {
		m.askRecover(filepath.Base(path), auto, open)
		return
	}
	open(false)
}

// askRecover propone il salvataggio di recupero trovato all'apertura.
func (m *MainWindow) askRecover(name, auto string, then func(recover bool)) {
	when := ""
	if info, err := os.Stat(auto); err == nil {
		when = info.ModTime().Format("02/01/2006 15:04")
	}
	d := dialog.NewConfirm(i18n.T("recover.title"), i18n.T("recover.body", name, when), then, m.win)
	d.SetConfirmText(i18n.T("recover.yes"))
	d.SetDismissText(i18n.T("recover.no"))
	d.Show()
}

// CheckUntitledRecovery propone il recupero dello show senza titolo rimasto
// da una sessione chiusa male (all'avvio senza file da aprire).
func (m *MainWindow) CheckUntitledRecovery() {
	auto, ok := m.core.RecoveryFile("")
	if !ok {
		return
	}
	m.askRecover(i18n.T("show.untitled"), auto, func(recover bool) {
		if recover {
			m.exec(core.OpenShow{Recover: true})
		} else {
			_ = os.Remove(auto)
		}
	})
}

// save salva sul percorso corrente (o chiede dove); poi esegue then.
func (m *MainWindow) save(then func()) {
	err := m.core.Execute(core.SaveShow{})
	switch {
	case errors.Is(err, core.ErrNoPath):
		m.saveAs(then)
	case err != nil:
		dialog.ShowError(err, m.win)
	default:
		m.addRecent(m.core.Snapshot().Path)
		if then != nil {
			then()
		}
	}
}

func (m *MainWindow) saveAs(then func()) {
	d := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
		if err != nil || w == nil {
			return
		}
		path := w.URI().Path()
		_ = w.Close()
		// Il dialog crea un file vuoto: lo sostituisce il salvataggio atomico.
		if err := m.core.Execute(core.SaveShow{Path: path}); err != nil {
			dialog.ShowError(err, m.win)
			return
		}
		if !strings.EqualFold(filepath.Ext(path), show.Extension) {
			_ = os.Remove(path) // il file vuoto senza estensione
		}
		saved := m.core.Snapshot().Path
		m.addRecent(saved)
		m.rememberDir(filepath.Dir(saved))
		if then != nil {
			then()
		}
	}, m.win)
	d.SetFilter(storage.NewExtensionFileFilter([]string{show.Extension}))
	name := m.snap.Show.Name
	if m.snap.Path != "" {
		name = show.NameFromPath(m.snap.Path)
	}
	d.SetFileName(name + show.Extension)
	m.setDialogLocation(d)
	d.Show()
}

// askSaveThen esegue next, chiedendo prima se salvare le modifiche.
func (m *MainWindow) askSaveThen(next func()) {
	if !m.snap.Dirty {
		next()
		return
	}
	var dlg *dialog.CustomDialog
	saveBtn := widget.NewButton(i18n.T("confirm.unsaved.save"), func() { dlg.Hide(); m.save(next) })
	saveBtn.Importance = widget.HighImportance
	discard := widget.NewButton(i18n.T("confirm.unsaved.discard"), func() { dlg.Hide(); next() })
	cancel := widget.NewButton(i18n.T("confirm.unsaved.cancel"), func() { dlg.Hide() })
	body := widget.NewLabel(i18n.T("confirm.unsaved.body", m.fileName()))
	body.Wrapping = fyne.TextWrapWord
	dlg = dialog.NewCustomWithoutButtons(i18n.T("confirm.unsaved.title"),
		container.NewVBox(body, container.NewHBox(cancel, discard, saveBtn)), m.win)
	dlg.Resize(fyne.NewSize(420, 160))
	dlg.Show()
}

// ---------------------------------------------------------------- media

func (m *MainWindow) addFilesDialog() {
	d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil || r == nil {
			return
		}
		_ = r.Close()
		m.rememberDir(filepath.Dir(r.URI().Path()))
		m.addPaths([]string{r.URI().Path()})
	}, m.win)
	d.SetFilter(storage.NewExtensionFileFilter(decode.SupportedExtensions()))
	m.setDialogLocation(d)
	d.Show()
}

func (m *MainWindow) addFolderDialog() {
	d := dialog.NewFolderOpen(func(u fyne.ListableURI, err error) {
		if err != nil || u == nil {
			return
		}
		m.rememberDir(u.Path())
		m.addPaths([]string{u.Path()})
	}, m.win)
	m.setDialogLocation(d)
	d.Show()
}

// ---------------------------------------------------------------- preferenze

func (m *MainWindow) setDialogLocation(d *dialog.FileDialog) {
	dir := m.app.Preferences().String(prefLastDir)
	if m.snap.Path != "" {
		dir = filepath.Dir(m.snap.Path)
	}
	if dir == "" {
		return
	}
	if l, err := storage.ListerForURI(storage.NewFileURI(dir)); err == nil {
		d.SetLocation(l)
	}
}

func (m *MainWindow) rememberDir(dir string) { m.app.Preferences().SetString(prefLastDir, dir) }

func (m *MainWindow) recentFiles() []string {
	var list []string
	_ = json.Unmarshal([]byte(m.app.Preferences().String(prefRecent)), &list)
	return list
}

func (m *MainWindow) addRecent(path string) {
	if path == "" {
		return
	}
	list := slices.DeleteFunc(m.recentFiles(), func(p string) bool { return p == path })
	list = append([]string{path}, list...)
	if len(list) > maxRecent {
		list = list[:maxRecent]
	}
	data, _ := json.Marshal(list)
	m.app.Preferences().SetString(prefRecent, string(data))
	m.refreshMenu()
}

// replaceFileDialog sceglie un nuovo file audio per le cue ids.
func (m *MainWindow) replaceFileDialog(ids []string) {
	d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil || r == nil {
			return
		}
		_ = r.Close()
		path := r.URI().Path()
		m.rememberDir(filepath.Dir(path))
		m.exec(core.UpdateCues{IDs: ids, Fields: core.CueFields{AudioFile: &path}})
	}, m.win)
	d.SetFilter(storage.NewExtensionFileFilter(decode.SupportedExtensions()))
	m.setDialogLocation(d)
	d.Show()
}
