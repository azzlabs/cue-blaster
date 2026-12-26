package ui

import (
	"fmt"
	"image/color"
	"log/slog"
	"slices"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/ui/i18n"
	"github.com/azzlabs/cue-blaster/internal/video"
	"github.com/azzlabs/cue-blaster/internal/video/vlc"
	"github.com/azzlabs/cue-blaster/internal/winctl"
)

// Finestre di uscita video (vedi specs/08-video.md#finestre-di-uscita-video).

const (
	bringHereW, bringHereH = 640, 360
	identifyDuration       = 3 * time.Second
	cursorHideAfter        = 2 * time.Second
)

// outputs gestisce le finestre di uscita dello show.
type outputs struct {
	m       *MainWindow
	mgr     *video.Manager
	wins    map[string]*outputWindow
	screens []winctl.Screen
	vlcErr  error // libVLC non disponibile (nil = caricata o in caricamento)
	vlcLib  *vlc.Lib
}

// outputWindow è una finestra di uscita.
type outputWindow struct {
	o     *outputs
	id    string
	title string
	// win nasce alla prima apertura (ensureWin), non con la definizione:
	// fyne crea la finestra nativa solo in Show, e una finestra senza
	// finestra nativa fa andare in panic fyne 2.8 su Windows quando riapplica
	// il tema (setDarkMode → GetWin32Window su nil). Succede a ogni modifica
	// nella cartella %APPDATA%\fyne, per esempio la rotazione del log.
	win     fyne.Window
	surface *outputSurface
	view    *winctl.VideoView // dove disegna libVLC (nil se non disponibile)
	open    bool
	full    bool // stato del tutto schermo applicato
	lastPx  [2]int
	placed  winctl.Rect // dove l'ha messa l'app: se non cambia non c'è niente da salvare
}

func newOutputs(m *MainWindow) *outputs {
	o := &outputs{m: m, wins: map[string]*outputWindow{}}
	o.mgr = video.NewManager(func() ([]core.VisualState, []core.VisualState) {
		return m.core.Visuals(), m.core.NextVisuals()
	}, nil)
	o.mgr.Start()
	o.screens, _ = winctl.Screens()
	go func() { // libVLC impiega qualche secondo a caricarsi
		newR, lib, err := video.VLCRenderer()
		fyne.Do(func() {
			o.vlcErr, o.vlcLib = err, lib
			if err != nil {
				slog.Warn("video non disponibile", "err", err)
			} else {
				slog.Info("libVLC caricata", "versione", lib.Version, "da", lib.Path)
				o.mgr.SetRenderer(newR)
				m.core.SetVideoTools(video.Tools(lib))
			}
			m.refreshStatus()
			m.outPanel.refresh()
		})
	}()
	return o
}

func (o *outputs) close() {
	for _, w := range o.wins {
		w.close()
	}
	o.mgr.Close()
}

// sync allinea le finestre alle definizioni dello show. loaded: show appena
// aperto, si aprono le finestre con "apri con lo show".
func (o *outputs) sync(loaded bool) {
	defs := o.m.snap.Show.Settings.VideoOutputs
	for id, w := range o.wins {
		if def, _ := o.m.snap.Show.VideoOutput(id); def == nil || loaded {
			w.hide()
			w.close()
			delete(o.wins, id)
		}
	}
	for i := range defs {
		def := defs[i]
		w := o.wins[def.ID]
		if w == nil {
			w = o.newWindow(def)
			o.wins[def.ID] = w
			if loaded && def.OpenOnLoad {
				w.show()
			}
		}
		w.title = def.Name
		if w.win != nil {
			w.win.SetTitle(def.Name)
		}
		// Uno specchio ha lo sfondo del suo originale.
		root := o.m.snap.Show.RootOutput(&defs[i])
		w.surface.setBackground(root.Background, root.Fit)
		o.mgr.SetBackground(def.ID, root.Background != nil && *root.Background != "")
	}
	o.mgr.SetMirrors(o.mirrors())
	o.syncBackdrops()
}

// mirrors restituisce le finestre specchio dello show (specchio → originale).
func (o *outputs) mirrors() map[string]string {
	out := map[string]string{}
	sh := o.m.snap.Show
	for i := range sh.Settings.VideoOutputs {
		d := &sh.Settings.VideoOutputs[i]
		if root := sh.RootOutput(d); root.ID != d.ID {
			out[d.ID] = root.ID
		}
	}
	return out
}

// rootID restituisce l'originale della finestra id (id stessa se non è uno
// specchio).
func (o *outputs) rootID(id string) string {
	if d := o.def(id); d != nil {
		return o.m.snap.Show.RootOutput(d).ID
	}
	return id
}

// groupOpen dice se, oltre a except, è aperta un'altra finestra del gruppo
// di root (l'originale e i suoi specchi).
func (o *outputs) groupOpen(root, except string) bool {
	for id, w := range o.wins {
		if id != except && w.open && o.rootID(id) == root {
			return true
		}
	}
	return false
}

func (o *outputs) def(id string) *show.VideoOutput {
	d, _ := o.m.snap.Show.VideoOutput(id)
	return d
}

func (o *outputs) newWindow(def show.VideoOutput) *outputWindow {
	w := &outputWindow{o: o, id: def.ID, title: def.Name}
	w.surface = newOutputSurface(w)
	return w
}

// ensureWin crea la finestra fyne se non c'è ancora (vedi outputWindow.win):
// va chiamata subito prima di Show.
func (w *outputWindow) ensureWin() {
	if w.win != nil {
		return
	}
	w.win = w.o.m.app.NewWindow(w.title)
	w.win.SetContent(w.surface)
	w.win.SetPadded(false)
	w.win.Resize(fyne.NewSize(show.DefaultOutputWidth, show.DefaultOutputHeight))
	w.win.SetCloseIntercept(w.hide)
	// Dalla finestra di uscita passano solo GO, pausa e stop: gli altri tasti non
	// devono modificare lo show per errore.
	w.win.Canvas().SetOnTypedKey(func(e *fyne.KeyEvent) { w.o.m.keys.typed(e.Name, false, true) })
}

// close chiude la finestra fyne, se è stata creata.
func (w *outputWindow) close() {
	if w.win != nil {
		w.win.Close()
		w.win = nil
	}
}

// native esegue f con il contesto nativo della finestra (niente se la
// finestra non è ancora stata creata).
func (w *outputWindow) native(f func(ctx any)) {
	if nw, ok := w.win.(driver.NativeWindow); ok {
		nw.RunNative(f)
	}
}

func (w *outputWindow) pixelSize() (int, int) {
	if w.win == nil {
		return 0, 0
	}
	s, sc := w.win.Canvas().Size(), w.win.Canvas().Scale()
	return int(s.Width * sc), int(s.Height * sc)
}

// show apre la finestra sullo schermo e nella posizione salvati.
func (w *outputWindow) show() {
	def := w.o.def(w.id)
	if def == nil {
		return
	}
	w.ensureWin()
	w.win.Show()
	w.open = true
	w.o.refreshScreens()
	scr := w.o.screenFor(def.Screen)
	if scr >= 0 {
		w.native(func(ctx any) {
			if def.Borderless {
				_ = winctl.SetBorderless(ctx, true)
			}
			w.placed = w.o.absGeometry(def, w.o.screens[scr])
			_ = winctl.SetFrame(ctx, w.placed)
		})
	}
	if def.Fullscreen {
		w.applyFullscreen(true)
		w.full = true
	}
	var view video.View
	w.native(func(ctx any) {
		v, err := winctl.NewVideoView(ctx)
		if err != nil {
			slog.Warn("finestra di uscita", "err", err)
			return
		}
		w.view, view = v, uiView{v}
	})
	pw, ph := w.pixelSize()
	w.lastPx = [2]int{pw, ph}
	w.o.mgr.Attach(w.id, view, pw, ph)
	w.o.m.outPanel.refresh()
}

// hide nasconde la finestra; le cue in onda su di lei si fermano con il loro
// fade-out, se non resta aperta un'altra finestra del gruppo (originale e
// specchi).
func (w *outputWindow) hide() {
	if !w.open {
		return
	}
	root := w.o.rootID(w.id)
	if !w.o.groupOpen(root, w.id) {
		for _, v := range w.o.m.core.Visuals() {
			if v.OutputID == root && !v.Stopping {
				w.o.m.exec(core.StopCue{ID: v.CueID})
			}
		}
	}
	w.o.mgr.Detach(w.id)
	if w.view != nil {
		w.view.Close()
		w.view = nil
	}
	if w.full {
		w.applyFullscreen(false)
		w.full = false
	}
	w.win.Hide()
	w.open = false
	w.o.m.outPanel.refresh()
}

func (w *outputWindow) toggle() {
	if w.open {
		w.hide()
	} else {
		w.show()
	}
}

// applyFullscreen mette o toglie il tutto schermo "da proiettore" (vedi
// winctl.SetFullscreen) sullo schermo su cui si trova la finestra; uscendo
// rimette bordi e posizione salvati.
func (w *outputWindow) applyFullscreen(on bool) {
	w.full = on
	def := w.o.def(w.id)
	w.native(func(ctx any) {
		if on {
			r, err := winctl.Frame(ctx)
			if err != nil {
				return
			}
			w.o.refreshScreens()
			if i := winctl.ScreenOf(w.o.screens, r); i >= 0 {
				_ = winctl.SetFullscreen(ctx, true, w.o.screens[i].Bounds)
			}
			return
		}
		_ = winctl.SetFullscreen(ctx, false, winctl.Rect{})
		_ = winctl.SetBorderless(ctx, def != nil && def.Borderless)
		if w.placed.W > 0 {
			_ = winctl.SetFrame(ctx, w.placed)
		}
	})
}

func (w *outputWindow) setFullscreen(on bool) {
	if !w.open {
		w.show()
	}
	if on == w.full {
		return
	}
	if !on {
		w.applyFullscreen(false)
		w.full = false
	} else {
		w.saveGeometry() // la geometria salvata è quella in finestra
		w.applyFullscreen(true)
		w.full = true
	}
	w.o.m.exec(core.SetVideoOutputWindow{ID: w.id, Fullscreen: &on})
}

func (w *outputWindow) setBorderless(on bool) {
	if w.open {
		w.native(func(ctx any) {
			if err := winctl.SetBorderless(ctx, on); err != nil {
				w.o.m.showWarning(err.Error())
			}
		})
	}
	w.o.m.exec(core.SetVideoOutputWindow{ID: w.id, Borderless: &on})
}

// moveTo sposta la finestra su uno schermo (a tutto schermo se lo era).
func (w *outputWindow) moveTo(i int) {
	if i < 0 || i >= len(w.o.screens) {
		return
	}
	s := w.o.screens[i]
	if !w.open {
		w.show()
	}
	full := w.full
	if full {
		w.applyFullscreen(false)
	}
	def := w.o.def(w.id)
	r := winctl.Centered(s, show.DefaultOutputWidth, show.DefaultOutputHeight)
	if def != nil && def.Geometry[2] > 0 {
		r = winctl.Centered(s, def.Geometry[2], def.Geometry[3])
	}
	w.native(func(ctx any) { _ = winctl.SetFrame(ctx, r) })
	w.saveGeometry()
	if full {
		w.applyFullscreen(true)
	}
}

// bringHere porta la finestra, piccola e non a tutto schermo, sullo schermo
// della finestra principale.
func (w *outputWindow) bringHere() {
	if !w.open {
		w.show()
	}
	if w.full {
		w.applyFullscreen(false)
		w.full = false
		off := false
		w.o.m.exec(core.SetVideoOutputWindow{ID: w.id, Fullscreen: &off})
	}
	w.o.refreshScreens()
	i := w.o.mainScreen()
	if i < 0 {
		return
	}
	r := winctl.Centered(w.o.screens[i], bringHereW, bringHereH)
	w.native(func(ctx any) {
		_ = winctl.SetFrame(ctx, r)
		_ = winctl.Raise(ctx)
	})
	w.saveGeometry()
}

// saveGeometry salva schermo e posizione attuali (in finestra).
func (w *outputWindow) saveGeometry() {
	if !w.open || w.full {
		return
	}
	var r winctl.Rect
	var err error
	w.native(func(ctx any) { r, err = winctl.Frame(ctx) })
	if err != nil || r.W <= 0 || r == w.placed {
		return
	}
	w.placed = r
	i := winctl.ScreenOf(w.o.screens, r)
	if i < 0 {
		return
	}
	s := w.o.screens[i]
	geo := [4]int{r.X - s.Bounds.X, r.Y - s.Bounds.Y, r.W, r.H}
	scr := show.Screen{Name: s.Name, Width: s.Bounds.W, Height: s.Bounds.H}
	if d := w.o.def(w.id); d != nil && d.Geometry == geo && d.Screen != nil && *d.Screen == scr {
		return
	}
	w.o.m.exec(core.SetVideoOutputWindow{ID: w.id, Geometry: &geo, Screen: &scr})
}

// ---------------------------------------------------------------- schermi

func (o *outputs) refreshScreens() {
	if s, err := winctl.Screens(); err == nil {
		o.screens = s
	}
}

// screenFor trova lo schermo salvato (nome e risoluzione, poi solo nome);
// altrimenti il principale.
func (o *outputs) screenFor(s *show.Screen) int {
	if s != nil {
		for i, x := range o.screens {
			if x.Name == s.Name && x.Bounds.W == s.Width && x.Bounds.H == s.Height {
				return i
			}
		}
		for i, x := range o.screens {
			if x.Name == s.Name {
				return i
			}
		}
	}
	return winctl.Primary(o.screens)
}

// absGeometry restituisce la geometria salvata in coordinate globali sullo
// schermo s (centrata se non c'è, ridotta se non ci sta).
func (o *outputs) absGeometry(def *show.VideoOutput, s winctl.Screen) winctl.Rect {
	g := def.Geometry
	if g[2] <= 0 || g[3] <= 0 {
		return winctl.Centered(s, show.DefaultOutputWidth, show.DefaultOutputHeight)
	}
	r := winctl.Rect{X: s.Bounds.X + g[0], Y: s.Bounds.Y + g[1], W: min(g[2], s.Bounds.W), H: min(g[3], s.Bounds.H)}
	if !s.Bounds.Contains(r.Center()) {
		return winctl.Centered(s, r.W, r.H)
	}
	return r
}

// mainScreen è lo schermo della finestra principale.
func (o *outputs) mainScreen() int {
	var r winctl.Rect
	var err error
	if nw, ok := o.m.win.(driver.NativeWindow); ok {
		nw.RunNative(func(ctx any) { r, err = winctl.Frame(ctx) })
	}
	if err != nil {
		return winctl.Primary(o.screens)
	}
	return winctl.ScreenOf(o.screens, r)
}

func (o *outputs) screenLabel(id string) string {
	d := o.def(id)
	if d == nil {
		return ""
	}
	if d.Screen == nil {
		return i18n.T("outputs.screen_main")
	}
	return fmt.Sprintf("%s %d×%d", d.Screen.Name, d.Screen.Width, d.Screen.Height)
}

// poll (1 Hz): salva gli spostamenti fatti a mano, segue le dimensioni e
// recupera le finestre rimaste su uno schermo scollegato.
func (o *outputs) poll() {
	old := o.screens
	o.refreshScreens()
	lost := len(old) > len(o.screens)
	for _, w := range o.wins {
		if !w.open {
			continue
		}
		if pw, ph := w.pixelSize(); [2]int{pw, ph} != w.lastPx {
			w.lastPx = [2]int{pw, ph}
			o.mgr.Resize(w.id, pw, ph)
		}
		if lost {
			var r winctl.Rect
			w.native(func(ctx any) { r, _ = winctl.Frame(ctx) })
			cx, cy := r.Center()
			if !slices.ContainsFunc(o.screens, func(s winctl.Screen) bool { return s.Bounds.Contains(cx, cy) }) {
				name := w.title
				w.bringHere()
				o.m.showWarning(i18n.T("outputs.screen_lost", name))
				continue
			}
		}
		w.saveGeometry()
	}
}

// bringAllHere porta tutte le finestre aperte sullo schermo dell'app.
func (o *outputs) bringAllHere() {
	for _, w := range o.wins {
		if w.open {
			w.bringHere()
		}
	}
}

// identify mostra nome e schermo su ogni finestra aperta.
func (o *outputs) identify() {
	for _, w := range o.wins {
		if !w.open {
			continue
		}
		text := w.title + " — " + o.screenLabel(w.id)
		if root := o.rootID(w.id); root != w.id {
			if d := o.def(root); d != nil {
				text += " — " + i18n.T("outputs.mirror_of", d.Name)
			}
		}
		w.surface.identify(text)
		o.mgr.Identify(w.id, text)
	}
}

// add crea una nuova finestra di uscita e la apre.
func (o *outputs) add() {
	n := len(o.m.snap.Show.Settings.VideoOutputs) + 1
	if o.m.exec(core.AddVideoOutput{Name: fmt.Sprintf(i18n.T("outputs.default_name"), n)}) {
		defs := o.m.core.Snapshot().Show.Settings.VideoOutputs
		id := defs[len(defs)-1].ID
		o.m.refresh(false)
		if w := o.wins[id]; w != nil {
			w.show()
		}
	}
}

// duplicate crea uno specchio della finestra id e lo apre.
func (o *outputs) duplicate(id string) {
	before := map[string]bool{}
	for _, d := range o.m.snap.Show.Settings.VideoOutputs {
		before[d.ID] = true
	}
	if !o.m.exec(core.DuplicateVideoOutput{ID: id}) {
		return
	}
	o.m.refresh(false)
	for _, d := range o.m.snap.Show.Settings.VideoOutputs {
		if w := o.wins[d.ID]; w != nil && !before[d.ID] {
			w.show()
		}
	}
}

// statusText è il testo per la barra di stato ("" se il video va o non serve).
func (o *outputs) statusText() string {
	if o.vlcErr == nil || len(o.m.snap.Show.Settings.VideoOutputs) == 0 {
		return ""
	}
	return i18n.T("status.video_unavailable")
}

// ---------------------------------------------------------------- superficie

// outputSurface è il contenuto della finestra: lo sfondo (nero o immagine),
// sotto il video di libVLC, e la scritta di "Identifica".
type outputSurface struct {
	widget.BaseWidget
	w        *outputWindow
	bg       *canvas.Image
	bgPath   string
	label    *canvas.Text
	identTo  time.Time
	lastMove time.Time
}

func newOutputSurface(w *outputWindow) *outputSurface {
	s := &outputSurface{w: w}
	s.bg = canvas.NewImageFromFile("")
	s.bg.FillMode = canvas.ImageFillContain
	s.bg.Hide()
	s.label = canvas.NewText("", color.White)
	s.label.TextSize = 48
	s.label.TextStyle.Bold = true
	s.label.Alignment = fyne.TextAlignCenter
	s.label.Hide()
	s.ExtendBaseWidget(s)
	return s
}

func (s *outputSurface) CreateRenderer() fyne.WidgetRenderer {
	black := canvas.NewRectangle(color.Black)
	return widget.NewSimpleRenderer(container.NewStack(black, s.bg, container.NewCenter(s.label)))
}

func (s *outputSurface) setBackground(path *string, fit string) {
	p := ""
	if path != nil {
		p = *path
	}
	switch fit {
	case show.FitCover:
		s.bg.FillMode = canvas.ImageFillCover
	case show.FitStretch:
		s.bg.FillMode = canvas.ImageFillStretch
	default:
		s.bg.FillMode = canvas.ImageFillContain
	}
	if p != s.bgPath {
		s.bgPath = p
		s.bg.File = p
		if p == "" {
			s.bg.Hide()
		} else {
			s.bg.Show()
		}
	}
	s.bg.Refresh()
}

func (s *outputSurface) identify(text string) {
	s.label.Text = text
	s.label.Show()
	s.label.Refresh()
	s.identTo = time.Now().Add(identifyDuration)
	time.AfterFunc(identifyDuration, func() {
		fyne.Do(func() {
			if time.Now().After(s.identTo.Add(-50 * time.Millisecond)) {
				s.label.Hide()
			}
		})
	})
}

// Resize segue la finestra: la vista del video è in frazioni della finestra
// e va ricalcolata subito, non al controllo delle dimensioni (1 Hz).
func (s *outputSurface) Resize(size fyne.Size) {
	s.BaseWidget.Resize(size)
	if s.w.view != nil {
		s.w.view.Refit()
	}
}

// uiView porta sul thread della UI le chiamate del gestore dei visivi alla
// vista nativa: AppKit, Win32 e Xlib vanno usati da lì, e il gestore non
// deve aspettare la UI (vedi video.Manager).
type uiView struct{ v *winctl.VideoView }

func (u uiView) Handle() uintptr            { return u.v.Handle() }
func (u uiView) SetRect(x, y, w, h float64) { fyne.Do(func() { u.v.SetRect(x, y, w, h) }) }
func (u uiView) SetVisible(on bool)         { fyne.Do(func() { u.v.SetVisible(on) }) }
func (u uiView) Fades() bool                { return winctl.Fades }
func (u uiView) SetOpacity(a float64)       { fyne.Do(func() { u.v.SetOpacity(a) }) }
func (u uiView) Handle2() uintptr           { return u.v.Handle2() }
func (u uiView) SetOpacity2(a float64)      { fyne.Do(func() { u.v.SetOpacity2(a) }) }

// DoubleTapped alterna tutto schermo e finestra.
func (s *outputSurface) DoubleTapped(*fyne.PointEvent) { s.w.setFullscreen(!s.w.full) }

// Tapped implementa fyne.Tappable (necessario per il doppio click).
func (s *outputSurface) Tapped(*fyne.PointEvent) {}

// TappedSecondary apre il menu della finestra.
func (s *outputSurface) TappedSecondary(e *fyne.PointEvent) {
	menu := s.w.o.menuFor(s.w.id)
	if s.w.win == nil {
		return
	}
	widget.ShowPopUpMenuAtPosition(menu, s.w.win.Canvas(), e.AbsolutePosition)
}

// MouseMoved implementa desktop.Hoverable (per nascondere il cursore).
func (s *outputSurface) MouseMoved(*desktop.MouseEvent) { s.lastMove = time.Now() }

// MouseIn implementa desktop.Hoverable.
func (s *outputSurface) MouseIn(*desktop.MouseEvent) { s.lastMove = time.Now() }

// MouseOut implementa desktop.Hoverable.
func (s *outputSurface) MouseOut() {}

// Cursor nasconde il cursore dopo 2 s di inattività.
func (s *outputSurface) Cursor() desktop.Cursor {
	if time.Since(s.lastMove) > cursorHideAfter {
		return desktop.HiddenCursor
	}
	return desktop.DefaultCursor
}

// menuFor è il menu di una finestra (click destro e pannello).
func (o *outputs) menuFor(id string) *fyne.Menu {
	w := o.wins[id]
	def := o.def(id)
	if w == nil || def == nil {
		return fyne.NewMenu("")
	}
	openLabel := i18n.T("outputs.open")
	if w.open {
		openLabel = i18n.T("outputs.close")
	}
	border := fyne.NewMenuItem(i18n.T("outputs.borderless"), func() { w.setBorderless(!def.Borderless) })
	border.Checked = def.Borderless
	full := fyne.NewMenuItem(i18n.T("outputs.fullscreen"), func() { w.setFullscreen(!w.full) })
	full.Checked = w.full
	o.refreshScreens()
	var screenItems []*fyne.MenuItem
	cur := o.screenFor(def.Screen)
	for i, s := range o.screens {
		it := fyne.NewMenuItem(s.String(), func() { w.moveTo(i) })
		it.Checked = w.open && i == cur
		screenItems = append(screenItems, it)
	}
	screens := fyne.NewMenuItem(i18n.T("outputs.move_to"), nil)
	screens.ChildMenu = fyne.NewMenu("", screenItems...)
	if len(screenItems) == 0 {
		screens.Disabled = true
	}
	return fyne.NewMenu("",
		fyne.NewMenuItem(openLabel, w.toggle),
		fyne.NewMenuItem(i18n.T("outputs.bring_here"), w.bringHere),
		fyne.NewMenuItem(i18n.T("outputs.identify"), o.identify),
		fyne.NewMenuItem(i18n.T("outputs.duplicate_mirror"), func() { o.duplicate(id) }),
		fyne.NewMenuItemSeparator(),
		border, full, screens,
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem(i18n.T("outputs.properties"), func() { o.propertiesDialog(id) }),
		fyne.NewMenuItem(i18n.T("outputs.remove"), func() { o.remove(id) }),
	)
}

// updateLatency comunica al gestore dei visivi il ritardo dell'uscita audio:
// circa due buffer (quello in riproduzione e quello in coda nel driver).
func (o *outputs) updateLatency() {
	if _, rate, buffer, ok := o.m.audio.Status(); ok && rate > 0 {
		o.mgr.SetLatency(2 * float64(buffer) / float64(rate))
	}
}
