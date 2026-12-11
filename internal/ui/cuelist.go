package ui

import (
	"fmt"
	"image/color"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
)

// Larghezze delle colonne della lista (0 = colonna flessibile).
var cueColumns = []float32{28, 48, 0, 64, 56, 60, 44, 44, 24}

// columnsLayout dispone gli oggetti in colonne a larghezza fissa; la colonna
// con larghezza 0 prende lo spazio rimanente.
type columnsLayout struct{ widths []float32 }

func (l columnsLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	fixed := float32(0)
	for _, w := range l.widths {
		fixed += w * uiScaleFactor
	}
	flex := max(size.Width-fixed, 40)
	x := float32(0)
	for i, o := range objs {
		w := l.widths[i] * uiScaleFactor
		if w == 0 {
			w = flex
		}
		o.Move(fyne.NewPos(x, 0))
		o.Resize(fyne.NewSize(w, size.Height))
		x += w
	}
}

func (l columnsLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	h := float32(0)
	for _, o := range objs {
		h = max(h, o.MinSize().Height)
	}
	w := float32(0)
	for _, x := range l.widths {
		w += x * uiScaleFactor
	}
	return fyne.NewSize(w+80, h)
}

// fractionLayout dimensiona il primo oggetto a una frazione della larghezza
// (barra di avanzamento dietro al nome).
type fractionLayout struct{ fraction *float32 }

func (l fractionLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objs {
		o.Move(fyne.NewPos(0, 0))
		o.Resize(fyne.NewSize(size.Width*min(max(*l.fraction, 0), 1), size.Height))
	}
}
func (l fractionLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(0, 0) }

// ---------------------------------------------------------------- lista

type cueList struct {
	m           *MainWindow
	title       *widget.Label
	list        *widget.List
	placeholder fyne.CanvasObject
	rows        []*cueRow
	root        fyne.CanvasObject
}

func newCueList(m *MainWindow) *cueList {
	l := &cueList{m: m}
	l.title = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	addFile := widget.NewButtonWithIcon(i18n.T("cues.add_file"), theme.FileAudioIcon(), m.addFilesDialog)
	addFolder := widget.NewButtonWithIcon(i18n.T("cues.add_folder"), theme.FolderOpenIcon(), m.addFolderDialog)
	header := container.NewBorder(nil, nil, nil, container.NewHBox(addFile, addFolder), l.title)

	l.list = widget.NewList(
		func() int {
			if c := m.collection(); c != nil {
				return len(c.Cues)
			}
			return 0
		},
		func() fyne.CanvasObject {
			r := newCueRow(l)
			l.rows = append(l.rows, r)
			return r
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			c := m.collection()
			if c == nil || i >= len(c.Cues) {
				return
			}
			o.(*cueRow).bind(c.Cues[i])
		},
	)
	l.list.HideSeparators = false

	headCells := []fyne.CanvasObject{
		colHeader(""), colHeader(i18n.T("cues.col.number")), colHeader(i18n.T("cues.col.name")),
		colHeader(i18n.T("cues.col.duration")), colHeader(i18n.T("cues.col.volume")), colHeader(i18n.T("cues.col.lufs")),
		colHeader(i18n.T("cues.col.fade_in")), colHeader(i18n.T("cues.col.fade_out")), colHeader("↓"),
	}
	cols := container.New(columnsLayout{cueColumns}, headCells...)

	l.placeholder = placeholder(i18n.T("cues.empty"))
	body := container.NewBorder(container.NewVBox(cols, widget.NewSeparator()), nil, nil, nil,
		container.NewStack(l.list, l.placeholder))
	l.root = container.NewBorder(header, nil, nil, nil, body)
	return l
}

func (l *cueList) object() fyne.CanvasObject { return l.root }

func (l *cueList) refresh() {
	c := l.m.collection()
	if c == nil {
		l.title.SetText(i18n.T("cues.no_collection"))
	} else {
		l.title.SetText(c.Name)
	}
	if c == nil || len(c.Cues) == 0 {
		l.placeholder.Show()
	} else {
		l.placeholder.Hide()
	}
	l.list.Refresh()
}

func (l *cueList) refreshSelection() {
	for _, r := range l.rows {
		r.applyStyle()
	}
}

func (l *cueList) updateLive() {
	for _, r := range l.rows {
		r.updateLive()
	}
}

func (l *cueList) scrollTo(i int) { l.list.ScrollTo(i) }

// ---------------------------------------------------------------- riga

type cueRow struct {
	widget.BaseWidget
	l        *cueList
	cueID    string
	bg       *canvas.Rectangle
	border   *canvas.Rectangle // bordo del playhead
	progress *canvas.Rectangle
	bar      *fyne.Container
	fraction float32
	status   *widget.Label
	number   *widget.Label
	name     *widget.Label
	kind     *widget.Icon
	duration *widget.Label
	volume   *widget.Label
	lufs     *widget.Label
	fadeIn   *widget.Label
	fadeOut  *widget.Label
	follow   *widget.Label
	content  fyne.CanvasObject
	wasLive  bool
	color    string
}

func newCueRow(l *cueList) *cueRow {
	r := &cueRow{l: l}
	r.bg = canvas.NewRectangle(color.Transparent)
	r.border = canvas.NewRectangle(color.Transparent)
	r.border.StrokeColor = ColorPlayhead
	r.border.StrokeWidth = 2
	r.border.Hide()
	r.progress = canvas.NewRectangle(withAlpha(ColorPlaying, 0x40))
	lbl := func() *widget.Label {
		w := widget.NewLabel("")
		w.Truncation = fyne.TextTruncateEllipsis
		return w
	}
	r.status, r.number, r.name, r.duration = lbl(), lbl(), lbl(), lbl()
	r.volume, r.fadeIn, r.fadeOut, r.follow, r.lufs = lbl(), lbl(), lbl(), lbl(), lbl()
	r.bar = container.New(fractionLayout{&r.fraction}, r.progress)
	r.kind = widget.NewIcon(nil)
	r.kind.Hide()
	nameCell := container.NewStack(r.bar, container.NewBorder(nil, nil, r.kind, nil, r.name))
	r.content = container.New(columnsLayout{cueColumns},
		r.status, r.number, nameCell, r.duration, r.volume, r.lufs, r.fadeIn, r.fadeOut, r.follow)
	r.ExtendBaseWidget(r)
	return r
}

func (r *cueRow) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(r.bg, r.content, r.border))
}

func (r *cueRow) bind(q *show.Cue) {
	r.cueID = q.ID
	r.color = q.Color
	r.number.SetText(q.Number)
	r.name.SetText(q.Name)
	switch q.Kind() {
	case show.KindImage:
		r.kind.SetResource(theme.MediaPhotoIcon())
		r.kind.Show()
	case show.KindImageAudio:
		r.kind.SetResource(imageAudioIcon)
		r.kind.Show()
	case show.KindVideo:
		r.kind.SetResource(theme.MediaVideoIcon())
		r.kind.Show()
	default:
		r.kind.SetResource(theme.MediaMusicIcon())
		r.kind.Show()
	}
	switch d, ok := q.Duration(); {
	case ok:
		r.duration.SetText(formatTime(d))
	case q.ImageOnly():
		r.duration.SetText("∞")
	default:
		r.duration.SetText("—")
	}
	r.volume.SetText(formatVolume(q.VolumeDB)) // il livellamento è nell'inspector
	r.lufs.SetText(effectiveLUFS(q, r.l.m.snap.Analyzing[q.ID]))
	r.fadeIn.SetText(formatSeconds(q.FadeIn))
	r.fadeOut.SetText(formatSeconds(q.FadeOut))
	if q.Follow == show.FollowAfter {
		r.follow.SetText("↓")
	} else {
		r.follow.SetText("")
	}
	r.applyStyle()
	r.updateLive()
}

// applyStyle colora la riga secondo selezione e stato.
func (r *cueRow) applyStyle() {
	m := r.l.m
	status := m.snap.Status[r.cueID]
	_, live := m.live[r.cueID]
	playhead := m.snap.Playheads[m.colID] == r.cueID
	if playhead {
		r.border.Show()
	} else {
		r.border.Hide()
	}
	switch {
	case m.sel[r.cueID]:
		r.bg.FillColor = theme.Color(theme.ColorNameSelection)
	case status == core.StatusMissing || status == core.StatusError:
		r.bg.FillColor = withAlpha(ColorError, 0x30)
	case r.color != "":
		r.bg.FillColor = withAlpha(cueColors[r.color], 0x38)
	default:
		r.bg.FillColor = color.Transparent
	}
	r.bg.Refresh()

	switch {
	case live || m.snap.Active[r.cueID]:
		r.status.SetText("●")
		r.status.Importance = widget.SuccessImportance
	case status == core.StatusMissing:
		r.status.SetText("⚠")
		r.status.Importance = widget.DangerImportance
	case status == core.StatusError:
		r.status.SetText("✕")
		r.status.Importance = widget.DangerImportance
	case playhead:
		r.status.SetText("▸")
		r.status.Importance = widget.HighImportance
	case status == core.StatusPreparing || status == core.StatusExtracting:
		r.status.SetText("…")
		r.status.Importance = widget.LowImportance
	case status == core.StatusUnavailable:
		r.status.SetText("⚠")
		r.status.Importance = widget.WarningImportance
	default:
		r.status.SetText("")
		r.status.Importance = widget.MediumImportance
	}
	r.status.Refresh()
}

// updateLive aggiorna la barra di avanzamento della cue, se è attiva.
func (r *cueRow) updateLive() {
	a, live := r.l.m.live[r.cueID]
	if !live {
		if r.wasLive {
			r.wasLive = false
			r.fraction = 0
			r.bar.Refresh()
			r.applyStyle()
		}
		return
	}
	if !r.wasLive {
		r.wasLive = true
		r.applyStyle()
	}
	if a.Length > 0 {
		r.fraction = float32(a.Position / a.Length)
	}
	if a.State == engine.StateFadingOut {
		r.progress.FillColor = withAlpha(ColorFading, 0x40)
	} else {
		r.progress.FillColor = withAlpha(ColorPlaying, 0x40)
	}
	r.bar.Refresh() // rifà il layout della barra con la nuova frazione
}

// MouseDown seleziona subito: Tapped arriverebbe solo dopo l'attesa del
// doppio click (~300 ms), perché la riga gestisce anche DoubleTapped.
func (r *cueRow) MouseDown(e *desktop.MouseEvent) {
	m := r.l.m
	m.shift = e.Modifier&fyne.KeyModifierShift != 0 // riallinea lo Shift seguito a mano
	if e.Button != desktop.MouseButtonPrimary || r.cueID == "" {
		return
	}
	m.win.Canvas().Unfocus()                        // i tasti tornano alla lista
	if e.Position.X < cueColumns[0]*uiScaleFactor { // click sul margine: playhead qui
		m.exec(core.SetPlayhead{CollectionID: m.colID, CueID: r.cueID})
		return
	}
	m.clickCue(r.cueID, e.Modifier)
}
func (r *cueRow) MouseUp(*desktop.MouseEvent) {}

func (r *cueRow) Tapped(*fyne.PointEvent) {}

func (r *cueRow) DoubleTapped(*fyne.PointEvent) {
	r.l.m.selectCue(r.cueID)
	r.l.m.exec(core.ToggleCue{ID: r.cueID})
}

func (r *cueRow) TappedSecondary(e *fyne.PointEvent) {
	m := r.l.m
	m.win.Canvas().Unfocus()
	if !m.sel[r.cueID] { // il tasto destro su una cue fuori selezione la seleziona
		m.selectCue(r.cueID)
	}
	id := r.cueID
	paste := item(i18n.T("menu.edit.paste"), m.paste)
	paste.Disabled = len(m.clipboard) == 0
	rename := m.keys.contextItem("rename", func() { m.renameCue(id) })
	rename.Disabled = m.snap.SceneMode
	menu := fyne.NewMenu("",
		rename,
		fyne.NewMenuItemSeparator(),
		item(i18n.T("menu.playback.playhead_here"), func() { m.exec(core.SetPlayhead{CollectionID: m.colID, CueID: id}) }),
		m.keys.contextItem("toggle", func() { m.exec(core.ToggleCue{ID: id}) }),
		m.keys.contextItem("pause_cue", func() { m.exec(core.PauseCue{ID: id}) }),
		m.keys.contextItem("stop_cue", func() { m.exec(core.StopCue{ID: id}) }),
		m.keys.contextItem("cut_cue", func() { m.exec(core.CutCue{ID: id}) }),
		fyne.NewMenuItemSeparator(),
		item(i18n.T("menu.edit.cut"), m.cutSelected),
		item(i18n.T("menu.edit.copy"), m.copySelected),
		paste,
		fyne.NewMenuItemSeparator(),
		m.keys.contextItem("move_up", func() { m.moveSelected(-1) }),
		m.keys.contextItem("move_down", func() { m.moveSelected(+1) }),
		fyne.NewMenuItemSeparator(),
		m.keys.contextItem("remove", m.removeSelected),
	)
	widget.ShowPopUpMenuAtPosition(menu, m.win.Canvas(), e.AbsolutePosition)
}

// ---------------------------------------------------------------- formattazione

func withAlpha(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }

// effectiveLUFS è il loudness che si sentirà: quello misurato più volume e
// livellamento ("…" in analisi, "—" se non misurato, vuoto senza audio).
func effectiveLUFS(q *show.Cue, analyzing bool) string {
	switch {
	case !q.HasAudioTrack():
		return ""
	case analyzing:
		return "…"
	case !q.LoudnessMeasured() || q.Analysis.IntegratedLUFS == nil:
		return "—"
	case q.VolumeDB <= show.MinVolumeDB:
		return "−∞"
	}
	return formatSigned(*q.Analysis.IntegratedLUFS+q.GainDB(), 1, false)
}

// formatTime: m:ss (o h:mm:ss).
func formatTime(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	s := int(math.Round(sec))
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func formatSeconds(sec float64) string {
	if sec == 0 {
		return "0"
	}
	return fmt.Sprintf("%.1f", sec)
}

func formatVolume(db float64) string {
	if db <= show.MinVolumeDB {
		return "−∞"
	}
	if math.Abs(db) < 0.05 {
		return "0"
	}
	return fmt.Sprintf("%+.1f", db)
}
