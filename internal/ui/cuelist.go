package ui

import (
	"fmt"
	"image/color"
	"math"
	"strconv"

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
var cueColumns = []float32{28, 48, 0, 64, 56, 60, 44, 44, 60}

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
	addSlides := widget.NewButtonWithIcon(i18n.T("cues.add_slideshow"), slideshowIcon, m.addSlideshowDialog)
	addMIDI := widget.NewButtonWithIcon(i18n.T("cues.add_midi"), midiIcon, m.addMIDICue)
	header := container.NewBorder(nil, nil, nil, container.NewHBox(addFile, addFolder, addSlides, addMIDI), l.title)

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
	l.list.HideSeparators = true // li disegnano le righe, sotto la barra delle catene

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
	phones   *widget.Icon // la cue suona in cuffia
	number   *widget.Label
	name     *widget.Label
	kind     *widget.Icon
	duration *widget.Label
	volume   *widget.Label
	lufs     *widget.Label
	fadeIn   *widget.Label
	fadeOut  *widget.Label
	follow   *widget.Label
	chain    *canvas.Rectangle // barra della catena nel margine sinistro
	chainPos chainPos
	sep      *canvas.Rectangle // separatore sotto la riga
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
	r.chain = canvas.NewRectangle(ColorPlayhead)
	r.chain.Hide()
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
	r.phones = widget.NewIcon(headphonesIcon)
	r.phones.Hide()
	nameCell := container.NewStack(r.bar, container.NewBorder(nil, nil, r.kind, nil, r.name))
	r.content = container.New(columnsLayout{cueColumns},
		container.NewStack(r.status, r.phones), r.number, nameCell, r.duration, r.volume, r.lufs, r.fadeIn, r.fadeOut, r.follow)
	r.ExtendBaseWidget(r)
	return r
}

func (r *cueRow) CreateRenderer() fyne.WidgetRenderer {
	sep := canvas.NewRectangle(theme.Color(theme.ColorNameSeparator))
	r.sep = sep
	return widget.NewSimpleRenderer(container.NewStack(r.bg, container.New(separatorLayout{}, sep),
		container.New(chainLayout{&r.chainPos}, r.chain), r.content, r.border))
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
	case show.KindSlideshow, show.KindSlideshowAudio:
		r.kind.SetResource(slideshowIcon)
		r.kind.Show()
	case show.KindMIDI:
		r.kind.SetResource(midiIcon)
		r.kind.Show()
	default:
		r.kind.SetResource(theme.MediaMusicIcon())
		r.kind.Show()
	}
	d, ok := q.Duration()
	if q.SlideshowOnly() {
		d, ok = q.SlideshowDuration(r.l.m.snap.Slides[q.ID])
	}
	switch {
	case q.IsMIDI(): // il messaggio al posto della durata
		r.duration.SetText(q.MIDIOut.Describe())
	case ok:
		r.duration.SetText(formatTime(d))
	case q.ImageOnly() || (q.SlideshowOnly() && r.l.m.snap.Slides[q.ID] > 0):
		r.duration.SetText("∞")
	default:
		r.duration.SetText("—")
	}
	r.volume.SetText(formatVolume(q.VolumeDB)) // il livellamento è nell'inspector
	if q.IsMIDI() {
		r.volume.SetText("")
	}
	r.lufs.SetText(effectiveLUFS(q, r.l.m.snap.Analyzing[q.ID]))
	r.fadeIn.SetText(formatSeconds(q.FadeIn))
	r.fadeOut.SetText(formatSeconds(q.FadeOut))
	r.follow.SetText(followText(q))
	r.bindChain(q)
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
	if r.sep != nil { // il tema può essere cambiato
		r.sep.FillColor = theme.Color(theme.ColorNameSeparator)
		r.sep.Refresh()
	}

	_, phones := m.livePrev[r.cueID]
	phones = phones || m.snap.PreviewActive[r.cueID]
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
	if phones && !live && !m.snap.Active[r.cueID] {
		r.status.SetText("")
		r.phones.Show()
	} else {
		r.phones.Hide()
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

func (r *cueRow) DoubleTapped(e *fyne.PointEvent) {
	if e.Position.X < cueColumns[0]*uiScaleFactor && r.chainPos != chainNone {
		r.l.m.selectChain(r.cueID) // doppio click sulla barra della catena
		return
	}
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
	selChain := m.keys.contextItem("select_chain", func() { m.selectChain(id) })
	prevItem := m.keys.contextItem("preview_toggle", func() { m.exec(core.TogglePreviewCue{ID: id}) })
	prevItem.Disabled = !m.snap.PreviewOn
	selChain.Disabled = r.chainPos == chainNone
	menu := fyne.NewMenu("",
		rename,
		fyne.NewMenuItemSeparator(),
		item(i18n.T("menu.playback.playhead_here"), func() { m.exec(core.SetPlayhead{CollectionID: m.colID, CueID: id}) }),
		m.keys.contextItem("toggle", func() { m.exec(core.ToggleCue{ID: id}) }),
		prevItem,
		m.keys.contextItem("pause_cue", func() { m.exec(core.PauseCue{ID: id}) }),
		m.keys.contextItem("stop_cue", func() { m.exec(core.StopCue{ID: id}) }),
		m.keys.contextItem("cut_cue", func() { m.exec(core.CutCue{ID: id}) }),
		fyne.NewMenuItemSeparator(),
		selChain,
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

// ---------------------------------------------------------------- catene

// chainPos è la posizione di una cue nella sua catena (vedi
// specs/04-cue-riproduzione.md#catene).
type chainPos int

const (
	chainNone chainPos = iota
	chainFirst
	chainMiddle
	chainLast
)

// chainBounds restituisce gli indici della prima e dell'ultima cue della
// catena che contiene la cue i (first == last: nessuna catena).
func chainBounds(cues []*show.Cue, i int) (first, last int) {
	first, last = i, i
	for first > 0 && cues[first-1].Follows() {
		first--
	}
	for last+1 < len(cues) && cues[last].Follows() {
		last++
	}
	return first, last
}

func (r *cueRow) bindChain(q *show.Cue) {
	r.chainPos = chainNone
	_, col, i := r.l.m.snap.Show.FindCue(q.ID)
	if col != nil {
		first, last := chainBounds(col.Cues, i)
		switch {
		case first == last:
		case i == first:
			r.chainPos = chainFirst
		case i == last:
			r.chainPos = chainLast
		default:
			r.chainPos = chainMiddle
		}
		if r.chainPos != chainNone {
			c := ColorPlayhead
			if name := col.Cues[first].Color; name != "" {
				c = cueColors[name]
			}
			r.chain.FillColor = c
		}
	}
	if r.chainPos == chainNone {
		r.chain.Hide()
	} else {
		r.chain.Show()
	}
	r.chain.Refresh()
}

// chainLayout disegna la barra della catena a sinistra della riga: dalla metà
// in giù sulla prima cue, piena in mezzo, fino a metà sull'ultima.
type chainLayout struct{ pos *chainPos }

func (l chainLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	w := 4 * uiScaleFactor
	x := 3 * uiScaleFactor
	// La barra esce dalla riga di quanto basta a coprire lo spazio tra le
	// righe della lista, così la catena resta continua.
	gap := theme.Padding()
	top, bottom := -gap, size.Height+gap
	switch *l.pos {
	case chainFirst:
		top = size.Height / 2
	case chainLast:
		bottom = size.Height / 2
	}
	for _, o := range objs {
		o.Move(fyne.NewPos(x, top))
		o.Resize(fyne.NewSize(w, bottom-top))
	}
}

func (chainLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.Size{} }

// separatorLayout mette il separatore nello spazio sotto la riga, come quelli
// della lista (nascosti perché verrebbero disegnati sopra la barra).
type separatorLayout struct{}

func (separatorLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	t := theme.SeparatorThicknessSize()
	for _, o := range objs {
		o.Move(fyne.NewPos(0, size.Height+(theme.Padding()-t)/2))
		o.Resize(fyne.NewSize(size.Width, t))
	}
}

func (separatorLayout) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.Size{} }

// followText è l'indicatore della concatenazione in lista: ↓ dopo la fine
// (con l'anticipo), ⇉ insieme (con il ritardo).
func followText(q *show.Cue) string {
	switch q.Follow {
	case show.FollowAfter:
		if q.FollowOverlap > 0 {
			return "↓−" + strconv.FormatFloat(q.FollowOverlap, 'f', -1, 64)
		}
		return "↓"
	case show.FollowWith:
		if q.FollowDelay > 0 {
			return "⇉+" + strconv.FormatFloat(q.FollowDelay, 'f', -1, 64)
		}
		return "⇉"
	}
	return ""
}

// selectChain seleziona tutta la catena della cue id.
func (m *MainWindow) selectChain(id string) {
	_, col, i := m.snap.Show.FindCue(id)
	if col == nil {
		return
	}
	first, last := chainBounds(col.Cues, i)
	clear(m.sel)
	for _, q := range col.Cues[first : last+1] {
		m.sel[q.ID] = true
	}
	m.selCueID = id
	m.selectionChanged()
}

// ---------------------------------------------------------------- formattazione

func withAlpha(c color.NRGBA, a uint8) color.NRGBA { c.A = a; return c }

// effectiveLUFS è il loudness che si sentirà: quello misurato più volume e
// livellamento ("…" in analisi, "—" se non misurato, vuoto senza audio). Con
// EQ o compressore attivi vale la misura fatta attraverso l'elaborazione al
// livellamento, più il volume; se l'elaborazione è cambiata da allora (o la
// cue non è stata livellata con l'elaborazione) è "—" fino al prossimo
// livellamento.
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
	if key := q.ProcessingKey(); key != "" {
		pl := q.ProcessedLoudness
		if pl == nil || pl.Key != key {
			return "—"
		}
		return formatSigned(pl.LUFS+q.VolumeDB, 1, false)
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
