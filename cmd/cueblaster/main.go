// Command cueblaster starts the application.
package main

import (
	_ "embed"
	"fmt"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/i18n"
	"github.com/azzlabs/cue-blaster/internal/ui"
)

// version is set at build time: -ldflags "-X main.version=…".
var version = "dev"

const appID = "com.azzlabs.cueblaster"

// Icon.png is generated from assets/icon.svg with `go run ./tools/mkicon`; it is
// also used by `fyne package`.
//
//go:embed Icon.png
var iconPNG []byte

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))

	a := app.NewWithID(appID)
	// Language: the one from the settings, or automatically the system one
	// (English if it is not among the available ones). Before building the interface.
	lang := i18n.Resolve(a.Preferences().String(i18n.PrefLanguage), i18n.SystemLanguage())
	if err := i18n.SetLanguage(lang); err != nil {
		slog.Error("traduzioni", "err", err)
	}
	a.SetIcon(fyne.NewStaticResource("Icon.png", iconPNG))
	if md := a.Metadata(); version == "dev" && md.Release && md.Version != "" {
		version = md.Version // package from `fyne package --release --app-version …`
	}
	logPath := setupLog(a)
	slog.Info("avvio", "versione", version, "os", runtime.GOOS, "arch", runtime.GOARCH, "log", logPath)
	started := make(chan struct{})
	a.Lifecycle().SetOnStarted(func() {
		close(started)
		slog.Info("avvio: finestra partita")
	})
	go watchStartup(started)
	a.Settings().SetTheme(ui.NewTheme(a.Preferences()))
	if t := os.Getenv("CUEBLASTER_THEME"); t != "" { // development: theme without touching the preferences
		a.Settings().SetTheme(ui.ThemeFor(t == "light"))
	}

	slog.Info("avvio: sistema audio")
	audio, err := core.NewAudioOutput(a.Preferences())
	if err != nil {
		slog.Error("sistema audio non disponibile", "err", err)
		os.Exit(1)
	}
	defer audio.Close()

	c := core.New(audio, i18n.T("show.untitled"), i18n.T("collection.default_name", 1))
	defer c.Close()
	c.SetAutoAnalyze(a.Preferences().BoolWithFallback(ui.PrefLoudnessAuto, true))
	c.SetDefaults(ui.LoadDefaults(a.Preferences()))
	c.ApplyShowDefaults()
	if root := a.Storage().RootURI(); root != nil {
		if err := os.MkdirAll(root.Path(), 0o755); err == nil {
			c.SetUntitledAutosave(filepath.Join(root.Path(), "untitled.cueshow"+core.AutosaveSuffix))
		}
	}

	slog.Info("avvio: uscita audio")
	if err := audio.Start(); err != nil {
		slog.Error("uscita audio", "err", err)
	}
	slog.Info("avvio: preascolto")
	preview := core.NewPreviewOutput(audio, a.Preferences())
	defer preview.Close() // before audio.Close, which shuts down the audio system
	if err := preview.Start(); err != nil {
		slog.Warn("preascolto non riattivato", "err", err)
	}
	c.SetPreview(preview)
	slog.Info("avvio: finestra principale")
	w := ui.NewMainWindow(a, c, audio, preview, version)
	audio.OnDeviceLost = func(name string) { w.DeviceLost(name) }
	preview.OnDeviceLost = func(name string) { w.PreviewDeviceLost(name) }

	startPath := ""
	if len(os.Args) > 1 {
		startPath = os.Args[1]
	}
	slog.Info("avvio: show iniziale", "path", startPath)
	w.StartUp(startPath)
	var ww, wh float32
	if _, err := fmt.Sscanf(os.Getenv("CUEBLASTER_WINSIZE"), "%fx%f", &ww, &wh); err == nil {
		w.Window().Resize(fyne.NewSize(ww, wh))
	}
	if sel := os.Getenv("CUEBLASTER_SELECT"); sel != "" {
		go func() {
			time.Sleep(1500 * time.Millisecond)
			switch sel {
			case "bottom":
				w.DevSelectFirstAt("comp")
			case "eq":
				w.DevSelectFirstAt("eq")
			default:
				w.DevSelectFirstAt("")
			}
		}()
	}
	if os.Getenv("CUEBLASTER_LEVEL") != "" {
		go devLevel(c)
	}
	if os.Getenv("CUEBLASTER_TAB") == "outputs" {
		go func() { time.Sleep(2500 * time.Millisecond); fyne.Do(w.DevShowOutputsTab) }()
	}
	if dir := os.Getenv("CUEBLASTER_VIDEOREPORT"); dir != "" { // development: video state
		go func() {
			for _, d := range []time.Duration{4 * time.Second, 2 * time.Second, 3 * time.Second} {
				time.Sleep(d)
				fyne.DoAndWait(func() { w.DevVideoReport(dir) })
			}
		}()
	}
	if dir := os.Getenv("CUEBLASTER_OUTPUTTEST"); dir != "" { // development: output windows
		go func() {
			time.Sleep(3 * time.Second)
			w.DevOutputTest(dir, func(f func()) { fyne.DoAndWait(f); time.Sleep(1500 * time.Millisecond) })
			fyne.Do(func() { fyne.CurrentApp().Quit() })
		}()
	}
	switch os.Getenv("CUEBLASTER_VIDEOTEST") {
	case "":
	case "all":
		go devVideoTestAll(c, func() {
			if dir := os.Getenv("CUEBLASTER_VIDEOREPORT"); dir != "" {
				fyne.DoAndWait(func() { w.DevVideoReport(dir) })
			}
		})
	default:
		go devVideoTest(c)
	}
	if os.Getenv("CUEBLASTER_AUTOPLAY") != "" {
		go devAutoplay(c)
	}
	if path := os.Getenv("CUEBLASTER_SCREENSHOT"); path != "" {
		win := w.Window()
		var tab int
		if _, err := fmt.Sscanf(os.Getenv("CUEBLASTER_SETTINGS"), "%d", &tab); err == nil { // development: settings
			win = w.DevOpenSettings(tab)
		}
		go devScreenshot(win, path)
	}
	slog.Info("avvio: ciclo della finestra (GLFW/OpenGL)")
	w.Window().ShowAndRun()
}

// devScreenshot saves an image of the window after 3 s and exits. It is used in
// development to check the layout without screen recording permissions.
func devScreenshot(w fyne.Window, path string) {
	time.Sleep(3 * time.Second)
	fyne.Do(func() {
		img := w.Canvas().Capture()
		f, err := os.Create(path)
		if err == nil {
			err = png.Encode(f, img)
			_ = f.Close()
		}
		if err != nil {
			slog.Error("screenshot", "err", err)
		}
		fyne.CurrentApp().Quit()
	})
}

// devAutoplay starts the first two cues of the first collection after 1 s (development
// only, for screenshots of the "Now playing" panel).
func devAutoplay(c *core.Core) {
	time.Sleep(time.Second)
	cols := c.Snapshot().Show.Collections
	if len(cols) == 0 {
		return
	}
	for i, q := range cols[0].Cues {
		if i == 2 {
			break
		}
		if err := c.Execute(core.ToggleCue{ID: q.ID}); err != nil {
			slog.Warn("autoplay", "err", err)
		}
	}
}

// devVideoTestAll (development) waits for all cues of the first collection
// to be prepared and sends them on air one at a time for 2 s (report halfway), then
// exits.
func devVideoTestAll(c *core.Core, report func()) {
	time.Sleep(time.Second)
	cues := c.Snapshot().Show.Collections[0].Cues
	for range 300 {
		s := c.Snapshot()
		busy := false
		for _, q := range cues {
			switch s.Status[q.ID] {
			case core.StatusPreparing, core.StatusExtracting, core.StatusUnavailable, core.StatusUnknown:
				busy = true
			}
		}
		if !busy {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	s := c.Snapshot()
	for _, q := range cues {
		d, _ := q.Duration()
		slog.Info("videotest: cue", "nome", q.Name, "stato", s.Status[q.ID], "durata", d)
	}
	for _, q := range cues {
		slog.Info("videotest: via", "nome", q.Name)
		if err := c.Execute(core.ToggleCue{ID: q.ID}); err != nil {
			slog.Warn("videotest", "nome", q.Name, "err", err)
			continue
		}
		time.Sleep(1200 * time.Millisecond)
		report()
		time.Sleep(800 * time.Millisecond)
	}
	_ = c.Execute(core.CutAll{})
	time.Sleep(500 * time.Millisecond)
	slog.Info("videotest: fine")
	fyne.Do(func() { fyne.CurrentApp().Quit() })
}

// devVideoTest (development) waits for the cues to be ready, then sends in
// sequence the first cue, the fourth (change through black) and panic.
func devVideoTest(c *core.Core) {
	cols := c.Snapshot().Show.Collections
	if len(cols) == 0 || len(cols[0].Cues) < 4 {
		return
	}
	cues := cols[0].Cues
	for range 100 {
		s := c.Snapshot()
		if s.Status[cues[0].ID] == core.StatusReady && s.Status[cues[3].ID] == core.StatusReady {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(2 * time.Second) // preloading
	slog.Info("videotest: prossime", "next", fmt.Sprint(c.NextVisuals()))
	run := func(cmd core.Command, wait time.Duration) {
		slog.Info("videotest", "cmd", fmt.Sprintf("%T", cmd))
		if err := c.Execute(cmd); err != nil {
			slog.Warn("videotest", "err", err)
		}
		time.Sleep(wait)
	}
	run(core.ToggleCue{ID: cues[0].ID}, 8*time.Second)
	run(core.ToggleCue{ID: cues[3].ID}, 8*time.Second)
	run(core.StopAll{}, 2*time.Second)
	slog.Info("videotest: fine")
}

// devLevel levels all cues of the show after 1 s (development).
func devLevel(c *core.Core) {
	time.Sleep(time.Second)
	var ids []string
	for _, col := range c.Snapshot().Show.Collections {
		for _, q := range col.Cues {
			ids = append(ids, q.ID)
		}
	}
	if err := c.Execute(core.LevelCues{IDs: ids}); err != nil {
		slog.Warn("livellamento", "err", err)
	}
}
