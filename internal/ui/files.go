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
		m.exec(core.NewShow{Name: i18n.T("show.untitled"), FirstCollection: i18n.T("collection.default_name", 1)})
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
		m.prepareFileDialog(d)
		d.Show()
	})
}

func (m *MainWindow) openPath(path string) { m.openPathThen(path, nil) }

// openPathThen apre uno show e poi esegue then (anche se l'apertura non riesce).
func (m *MainWindow) openPathThen(path string, then func()) {
	open := func(recover bool) {
		if m.exec(core.OpenShow{Path: path, Recover: recover}) {
			m.addRecent(path)
			m.rememberDir(filepath.Dir(path))
			m.checkMissing()
		}
		if then != nil {
			then()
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
func (m *MainWindow) CheckUntitledRecovery() { m.checkUntitledRecoveryThen(nil) }

func (m *MainWindow) checkUntitledRecoveryThen(then func()) {
	auto, ok := m.core.RecoveryFile("")
	if !ok {
		if then != nil {
			then()
		}
		return
	}
	m.askRecover(i18n.T("show.untitled"), auto, func(recover bool) {
		if recover {
			if m.exec(core.OpenShow{Recover: true}) {
				m.checkMissing()
			}
		} else {
			_ = os.Remove(auto)
		}
		if then != nil {
			then()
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
	m.prepareFileDialog(d)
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
	exts := append(decode.SupportedExtensions(), show.ImageExtensions()...)
	d.SetFilter(storage.NewExtensionFileFilter(append(exts, show.VideoExtensions()...)))
	m.prepareFileDialog(d)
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
	m.prepareFileDialog(d)
	d.Show()
}

// addSlideshowDialog sceglie una cartella e ne fa una cue slideshow (vedi
// specs/08-video.md#slideshow-m11f).
func (m *MainWindow) addSlideshowDialog() {
	m.slideshowFolderDialog(func(dir string) {
		if m.colID != "" {
			m.exec(core.AddSlideshow{CollectionID: m.colID, AfterCueID: m.selCueID, Folder: dir})
		}
	})
}

// slideshowFolderDialog chiede la cartella di uno slideshow.
func (m *MainWindow) slideshowFolderDialog(done func(dir string)) {
	d := dialog.NewFolderOpen(func(u fyne.ListableURI, err error) {
		if err != nil || u == nil {
			return
		}
		m.rememberDir(filepath.Dir(u.Path()))
		done(u.Path())
	}, m.win)
	m.prepareFileDialog(d)
	d.Show()
}

// ---------------------------------------------------------------- preferenze

// prepareFileDialog apre il dialogo grande (quasi tutta la finestra: quello
// di Fyne non si ridimensiona a mano) nell'ultima cartella usata.
func (m *MainWindow) prepareFileDialog(d *dialog.FileDialog) {
	ws := m.win.Canvas().Size()
	d.Resize(fyne.NewSize(max(ws.Width*0.9, 640), max(ws.Height*0.9, 480)))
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
		wasMissing := slices.ContainsFunc(ids, func(id string) bool { return m.snap.Status[id] == core.StatusMissing })
		if m.exec(core.UpdateCues{IDs: ids, Fields: core.CueFields{AudioFile: &path}}) && wasMissing {
			m.offerRelinkIn(filepath.Dir(path))
		}
	}, m.win)
	d.SetFilter(storage.NewExtensionFileFilter(decode.SupportedExtensions()))
	m.prepareFileDialog(d)
	d.Show()
}

// ---------------------------------------------------------------- file mancanti

// relinkDialog sceglie la cartella in cui cercare i file mancanti.
func (m *MainWindow) relinkDialog() {
	d := dialog.NewFolderOpen(func(u fyne.ListableURI, err error) {
		if err != nil || u == nil {
			return
		}
		m.rememberDir(u.Path())
		m.exec(core.RelinkMissing{Folder: u.Path()})
	}, m.win)
	m.prepareFileDialog(d)
	d.Show()
}

// checkMissing, dopo l'apertura di uno show, propone di cercare i file che
// non si trovano.
func (m *MainWindow) checkMissing() {
	n := len(m.core.MissingFiles())
	if n == 0 {
		return
	}
	d := dialog.NewConfirm(i18n.T("relink.title"), i18n.T("relink.on_open", n), func(ok bool) {
		if ok {
			m.relinkDialog()
		}
	}, m.win)
	d.SetConfirmText(i18n.T("relink.search"))
	d.SetDismissText(i18n.T("relink.later"))
	d.Show()
}

// offerRelinkIn propone, dopo aver ricollegato a mano un file mancante, di
// cercare gli altri nella stessa cartella.
func (m *MainWindow) offerRelinkIn(dir string) {
	n := len(m.core.MissingFiles())
	if n == 0 {
		return
	}
	d := dialog.NewConfirm(i18n.T("relink.title"), i18n.T("relink.same_folder", n, filepath.Base(dir)), func(ok bool) {
		if ok {
			m.exec(core.RelinkMissing{Folder: dir})
		}
	}, m.win)
	d.SetConfirmText(i18n.T("relink.search"))
	d.SetDismissText(i18n.T("relink.later"))
	d.Show()
}

// visualFileDialog sceglie un visivo per le cue ids: un'immagine da
// aggiungere alle cue audio, un'immagine o un video per sostituire quello
// delle altre (un video non può avere anche un file audio).
func (m *MainWindow) visualFileDialog(ids []string) {
	exts := show.ImageExtensions()
	if !slices.ContainsFunc(ids, func(id string) bool {
		q, _, _ := m.snap.Show.FindCue(id)
		return q != nil && q.HasAudioFile()
	}) {
		exts = append(exts, show.VideoExtensions()...)
	}
	d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil || r == nil {
			return
		}
		_ = r.Close()
		path := r.URI().Path()
		m.rememberDir(filepath.Dir(path))
		m.exec(core.UpdateCues{IDs: ids, Fields: core.CueFields{VisualFile: &path}})
	}, m.win)
	d.SetFilter(storage.NewExtensionFileFilter(exts))
	m.prepareFileDialog(d)
	d.Show()
}
