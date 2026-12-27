package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
)

// logFileName is the log in the app data folder (on Windows
// %APPDATA%\fyne\com.azzlabs.cueblaster): a Windows GUI exe has no
// stderr, so without a file the messages would be lost. The log of the previous
// start stays as cueblaster.old.log.
const logFileName = "cueblaster.log"

// startTimeout: if the window has not started after this time, the stacks
// of all goroutines end up in the log (where startup got stuck).
const startTimeout = 20 * time.Second

// setupLog sends slog to stderr and to the log file; it returns the path
// of the file ("" if it could not be created).
func setupLog(a fyne.App) string {
	root := a.Storage().RootURI()
	if root == nil {
		return ""
	}
	dir := root.Path()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		slog.Warn("log: cartella non creata", "dir", dir, "err", err)
		return ""
	}
	path := filepath.Join(dir, logFileName)
	_ = os.Rename(path, filepath.Join(dir, "cueblaster.old.log"))
	f, err := os.Create(path)
	if err != nil {
		slog.Warn("log: file non creato", "path", path, "err", err)
		return ""
	}
	// The file first: MultiWriter stops at the first error, and the stderr of
	// a Windows GUI exe is not valid.
	logOut = io.MultiWriter(f, os.Stderr)
	slog.SetDefault(slog.New(&fatalWatch{Handler: slog.NewTextHandler(logOut, nil), st: &fatalState{logPath: path}}))
	return path
}

// fatalState is shared by the derived handlers (WithAttrs, WithGroup).
type fatalState struct {
	mu      sync.Mutex
	logPath string
	cause   []string // "Cause:" lines that fyne writes after the error
	fired   bool
}

// fatalWatch forwards the records and recognizes fyne errors after which the app
// cannot go on. "window creation error" (usually: no OpenGL
// driver) in fyne 2.8 leaves the process hanging without a window, because
// initFailed calls Quit before the event loop starts: here we
// explain the problem to the user and exit.
type fatalWatch struct {
	slog.Handler
	st *fatalState
}

func (h *fatalWatch) Handle(ctx context.Context, r slog.Record) error {
	err := h.Handler.Handle(ctx, r)
	s := h.st
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case strings.Contains(r.Message, "window creation error") && !s.fired:
		s.fired = true
		// fyne writes the cause in the following lines: wait for them a moment.
		time.AfterFunc(300*time.Millisecond, s.windowFailed)
	case s.fired && strings.Contains(r.Message, "Cause:"):
		s.cause = append(s.cause, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(r.Message), "Cause:")))
	}
	return err
}

func (h *fatalWatch) WithAttrs(as []slog.Attr) slog.Handler {
	return &fatalWatch{Handler: h.Handler.WithAttrs(as), st: h.st}
}

func (h *fatalWatch) WithGroup(name string) slog.Handler {
	return &fatalWatch{Handler: h.Handler.WithGroup(name), st: h.st}
}

func (s *fatalState) windowFailed() {
	s.mu.Lock()
	cause := strings.Join(s.cause, "\n")
	logPath := s.logPath
	s.mu.Unlock()
	msg := "Cue Blaster non riesce ad aprire la finestra."
	if strings.Contains(cause, "OpenGL") {
		msg += "\n\nSu questo computer non c'è un driver OpenGL (serve almeno la versione 2.1). " +
			"Installa o aggiorna il driver della scheda video. Su una macchina virtuale " +
			"attiva l'accelerazione 3D; in Desktop remoto prova ad avviarlo dalla console locale."
	}
	if cause != "" {
		msg += "\n\nDettagli: " + cause
	}
	if logPath != "" {
		msg += "\n\nLog: " + logPath
	}
	slog.Error("finestra non creata, uscita", "causa", cause)
	fatalDialog("Cue Blaster", msg)
	os.Exit(1)
}

// logOut is where slog writes: it is needed for free text like the stacks.
var logOut io.Writer = os.Stderr

// watchStartup writes the stacks of all goroutines to the log if started
// is not closed within startTimeout.
func watchStartup(started <-chan struct{}) {
	select {
	case <-started:
		return
	case <-time.After(startTimeout):
	}
	buf := make([]byte, 1<<20)
	n := runtime.Stack(buf, true)
	slog.Error("avvio bloccato: la finestra non è partita, seguono gli stack delle goroutine", "dopo", startTimeout)
	_, _ = logOut.Write(append(buf[:n:n], '\n'))
}
