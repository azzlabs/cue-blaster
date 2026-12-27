// Comando spike-video: prototipo usa e getta di M0 (vedi specs/07-roadmap.md#m0--foundations).
//
// Verifica che libVLC, caricata a runtime, disegni dentro una finestra Fyne
// tramite l'handle nativo, e che la finestra si possa mettere senza bordi, a
// tutto schermo con doppio click e spostare tra gli schermi.
//
// Uso: go run ./cmd/spike-video [file video o immagine]
package main

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type screen struct {
	Name       string
	X, Y, W, H float64
}

func (s screen) String() string { return fmt.Sprintf("%s %.0f×%.0f", s.Name, s.W, s.H) }

// surface riempie la finestra di uscita e intercetta il doppio click.
type surface struct {
	widget.BaseWidget
	onDouble func()
}

func newSurface(onDouble func()) *surface {
	s := &surface{onDouble: onDouble}
	s.ExtendBaseWidget(s)
	return s
}

func (s *surface) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Black))
}
func (s *surface) Tapped(*fyne.PointEvent)       {}
func (s *surface) DoubleTapped(*fyne.PointEvent) { s.onDouble() }

func nativeCtx(w fyne.Window) any {
	var out any
	if nw, ok := w.(driver.NativeWindow); ok {
		nw.RunNative(func(ctx any) { out = ctx })
	}
	return out
}

func main() {
	a := app.NewWithID("com.azzlabs.cueblaster.spike")
	a.Settings().SetTheme(theme.DarkTheme())
	ctrl := a.NewWindow("Spike video — controlli")
	logBox := widget.NewMultiLineEntry()
	logBox.SetMinRowsVisible(10)
	logf := func(format string, args ...any) {
		line := time.Now().Format("15:04:05.000 ") + fmt.Sprintf(format, args...)
		fmt.Println(line)
		logBox.SetText(strings.TrimSpace(logBox.Text + "\n" + line))
		logBox.CursorRow = len(strings.Split(logBox.Text, "\n"))
	}

	lib, where, err := loadVLC()
	if err != nil {
		ctrl.SetContent(widget.NewLabel("Errore: " + err.Error()))
		ctrl.ShowAndRun()
		return
	}
	pl, err := newPlayer(lib)
	if err != nil {
		ctrl.SetContent(widget.NewLabel("Errore: " + err.Error()))
		ctrl.ShowAndRun()
		return
	}
	defer pl.close()

	path := widget.NewEntry()
	if len(os.Args) > 1 {
		path.SetText(os.Args[1])
	}

	// Finestra di uscita.
	out := a.NewWindow("Uscita 1")
	out.SetContent(newSurface(func() {
		out.SetFullScreen(!out.FullScreen())
		logf("doppio click → tutto schermo = %v", out.FullScreen())
	}))
	out.Canvas().SetOnTypedKey(func(e *fyne.KeyEvent) {
		switch e.Name {
		case fyne.KeySpace:
			logf("Spazio sulla finestra di uscita → GO inoltrato")
		case fyne.KeyEscape:
			logf("Esc sulla finestra di uscita → panico inoltrato")
		}
	})
	out.SetCloseIntercept(func() { out.Hide(); logf("finestra di uscita nascosta") })
	out.Resize(fyne.NewSize(960, 540))
	out.Show()
	attached := false

	playBtn := widget.NewButtonWithIcon("Play", theme.MediaPlayIcon(), func() {
		p := strings.TrimSpace(path.Text)
		if p == "" {
			logf("indica un file")
			return
		}
		if !attached {
			if err := pl.attach(nativeCtx(out)); err != nil {
				logf("attach: %v", err)
				return
			}
			attached = true
		}
		ext := strings.ToLower(filepath.Ext(p))
		isImage := ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".webp" || ext == ".bmp" || ext == ".gif"
		if err := pl.load(p, isImage); err != nil {
			logf("%v", err)
			return
		}
		if err := pl.play(); err != nil {
			logf("%v", err)
			return
		}
		pl.setBrightness(1)
		logf("play %s (immagine=%v)", filepath.Base(p), isImage)
	})
	paused := false
	pauseBtn := widget.NewButtonWithIcon("Pausa", theme.MediaPauseIcon(), func() {
		paused = !paused
		pl.pause(paused)
		logf("pausa = %v, tempo = %d ms", paused, lib.PlayerGetTime(pl.mp))
	})
	stopBtn := widget.NewButtonWithIcon("Stop", theme.MediaStopIcon(), func() { pl.stop(); logf("stop") })

	fade := func(from, to float32, d time.Duration) {
		go func() {
			start := time.Now()
			for t := range time.Tick(time.Second / 60) {
				x := float32(t.Sub(start)) / float32(d)
				if x >= 1 {
					pl.setBrightness(to)
					break
				}
				pl.setBrightness(from + (to-from)*x)
			}
			fyne.Do(func() { logf("fade %.0f→%.0f completato", from, to) })
		}()
	}
	fadeOut := widget.NewButton("Fade al nero (2 s)", func() { fade(1, 0, 2*time.Second) })
	fadeIn := widget.NewButton("Fade dal nero (2 s)", func() { fade(0, 1, 2*time.Second) })

	borderless := widget.NewCheck("Senza bordi", func(on bool) {
		if err := setBorderless(nativeCtx(out), on); err != nil {
			logf("senza bordi: %v", err)
			return
		}
		logf("senza bordi = %v", on)
	})
	full := widget.NewButton("Tutto schermo on/off", func() {
		out.SetFullScreen(!out.FullScreen())
		logf("tutto schermo = %v", out.FullScreen())
	})

	screensBox := container.NewVBox()
	refreshScreens := func() {
		screensBox.RemoveAll()
		scr, err := listScreens()
		if err != nil {
			logf("schermi: %v", err)
			return
		}
		for i, s := range scr {
			screensBox.Add(widget.NewButton(fmt.Sprintf("Sposta su %d: %s", i+1, s), func() {
				out.SetFullScreen(false)
				if err := moveToScreen(nativeCtx(out), s, 960, 540); err != nil {
					logf("sposta: %v", err)
					return
				}
				logf("spostata su %s", s)
			}))
		}
		screensBox.Add(widget.NewButton("Porta qui (schermo dei controlli)", func() {
			scr, _ := listScreens()
			i, err := screenOf(nativeCtx(ctrl), scr)
			if err != nil || i < 0 {
				logf("porta qui: %v", err)
				return
			}
			out.SetFullScreen(false)
			out.Show()
			if err := moveToScreen(nativeCtx(out), scr[i], 640, 360); err != nil {
				logf("porta qui: %v", err)
				return
			}
			logf("portata su %s", scr[i])
		}))
		screensBox.Add(widget.NewButton("Mostra finestra", func() { out.Show() }))
	}
	refreshScreens()

	ctrl.SetContent(container.NewVBox(
		widget.NewLabel(fmt.Sprintf("libVLC %s — %s", lib.GetVersion(), where)),
		path,
		container.NewHBox(playBtn, pauseBtn, stopBtn, fadeOut, fadeIn),
		container.NewHBox(borderless, full),
		widget.NewLabel("Schermi:"),
		screensBox,
		logBox,
	))
	ctrl.SetMaster()
	ctrl.Resize(fyne.NewSize(720, 640))
	logf("libVLC caricata da %s", where)
	if os.Getenv("SPIKE_AUTOTEST") != "" {
		go autotest(logf, playBtn, borderless, pl, out)
	}
	ctrl.ShowAndRun()
}

// autotest esegue in sequenza le operazioni del prototipo e stampa i risultati.
func autotest(logf func(string, ...any), play *widget.Button, borderless *widget.Check, pl *player, out fyne.Window) {
	step := func(d time.Duration, f func()) {
		time.Sleep(d)
		fyne.DoAndWait(f)
	}
	step(time.Second, func() { play.OnTapped() })
	step(2*time.Second, func() { logf("autotest: posizione video = %d ms", pl.lib.PlayerGetTime(pl.mp)) })
	step(0, func() {
		scr, err := listScreens()
		logf("autotest: schermi = %v (err %v)", scr, err)
	})
	step(0, func() { borderless.SetChecked(true) })
	step(time.Second, func() {
		scr, _ := listScreens()
		if len(scr) > 1 {
			if err := moveToScreen(nativeCtx(out), scr[1], 960, 540); err != nil {
				logf("autotest: sposta: %v", err)
			} else {
				logf("autotest: spostata su %s", scr[1])
			}
		}
	})
	step(time.Second, func() { out.SetFullScreen(true); logf("autotest: tutto schermo") })
	step(2*time.Second, func() { logf("autotest: posizione video = %d ms", pl.lib.PlayerGetTime(pl.mp)) })
	step(0, func() { out.SetFullScreen(false); borderless.SetChecked(false) })
	step(time.Second, func() { logf("autotest: fine"); fyne.CurrentApp().Quit() })
}
