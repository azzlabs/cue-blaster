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

// logFileName è il log nella cartella dati dell'app (su Windows
// %APPDATA%\fyne\com.azzlabs.cueblaster): un exe GUI di Windows non ha
// stderr, quindi senza file i messaggi andrebbero persi. Il log dell'avvio
// precedente resta come cueblaster.old.log.
const logFileName = "cueblaster.log"

// startTimeout: se dopo questo tempo la finestra non è partita, nel log
// finiscono gli stack di tutte le goroutine (dove si è bloccato l'avvio).
const startTimeout = 20 * time.Second

// setupLog manda slog su stderr e sul file di log; restituisce il percorso
// del file ("" se non si è potuto creare).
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
	// Il file per primo: MultiWriter si ferma al primo errore, e lo stderr di
	// un exe GUI di Windows non è valido.
	logOut = io.MultiWriter(f, os.Stderr)
	slog.SetDefault(slog.New(&fatalWatch{Handler: slog.NewTextHandler(logOut, nil), st: &fatalState{logPath: path}}))
	return path
}

// fatalState è condiviso dagli handler derivati (WithAttrs, WithGroup).
type fatalState struct {
	mu      sync.Mutex
	logPath string
	cause   []string // righe "Cause:" che fyne scrive dopo l'errore
	fired   bool
}

// fatalWatch inoltra i record e riconosce gli errori di fyne dopo cui l'app
// non può andare avanti. "window creation error" (di solito: niente driver
// OpenGL) in fyne 2.8 lascia il processo appeso senza finestra, perché
// initFailed chiama Quit prima che il ciclo degli eventi parta: qui si
// spiega il problema all'utente e si esce.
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
		// fyne scrive la causa nelle righe successive: le si aspetta un attimo.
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

// logOut è dove scrive slog: serve per testo libero come gli stack.
var logOut io.Writer = os.Stderr

// watchStartup scrive nel log gli stack di tutte le goroutine se started
// non si chiude entro startTimeout.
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
