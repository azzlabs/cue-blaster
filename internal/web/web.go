// Package web è l'interfaccia web per tablet e telefoni (vedi
// specs/09-network.md#web-interface-m11h): un server HTTPS (o HTTP) con PIN e
// sessioni, una pagina statica incorporata e un WebSocket con lo stato dello
// show e i comandi di riproduzione.
package web

import (
	"context"
	"crypto/tls"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/azzlabs/cue-blaster/internal/core"
)

//go:embed static
var staticFS embed.FS

// Porte di default.
const (
	DefaultPort     = 7710 // HTTPS
	DefaultHTTPPort = 7712 // HTTP senza cifratura
)

// Core è il nucleo visto dal server.
type Core interface {
	Snapshot() core.Snapshot
	Live() []core.ActiveCue
	Room() (masterDB float64, scene bool)
	Execute(core.Command) error
	Subscribe() <-chan core.Event
}

// Host è l'app vista dal server: le azioni globali (le stesse di tastiera,
// MIDI e OSC) e il volume master passano da qui.
type Host interface {
	Action(id string, value float64)
}

// Config è la configurazione del server.
type Config struct {
	Enabled     bool
	Port        int
	HTTP        bool   // senza cifratura
	PIN         string // scelto a mano (ValidPIN) o generato (6 cifre)
	AllowVolume bool   // il web può cambiare il volume master
	CertDir     string // dove salvare il certificato
}

// Server è il server dell'interfaccia web.
type Server struct {
	core  Core
	host  Host
	store Store
	hub   *hub
	now   func() time.Time

	mu       sync.Mutex
	cfg      Config
	srv      *http.Server
	err      error
	certDER  []byte
	sessions map[string]int64
	failures map[string][]time.Time
	activeID string // collezione attiva nell'app
}

// New crea il server (spento: va acceso con Configure).
func New(c Core, h Host, store Store) *Server {
	s := &Server{core: c, host: h, store: store, now: time.Now,
		sessions: map[string]int64{}, failures: map[string][]time.Time{}}
	if store != nil {
		for k, v := range store.LoadSessions() {
			s.sessions[k] = v
		}
	}
	s.hub = newHub(s)
	go s.hub.run(c.Subscribe())
	return s
}

// Configure applica la configurazione; riavvia il server se cambiano
// accensione, porta, cifratura o cartella del certificato.
func (s *Server) Configure(cfg Config) {
	s.mu.Lock()
	old := s.cfg
	s.cfg = cfg
	restart := cfg.Enabled != old.Enabled || cfg.Port != old.Port || cfg.HTTP != old.HTTP || cfg.CertDir != old.CertDir ||
		(cfg.Enabled && s.srv == nil)
	s.mu.Unlock()
	if cfg.AllowVolume != old.AllowVolume {
		s.hub.showChanged()
	}
	if !restart {
		return
	}
	s.stop()
	if cfg.Enabled {
		s.start(cfg)
	}
}

func (s *Server) start(cfg Config) {
	err := func() error {
		ln, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Port))
		if err != nil {
			return err
		}
		srv := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 10 * time.Second}
		var der []byte
		if !cfg.HTTP {
			cert, err := loadOrCreateCert(cfg.CertDir, LocalAddresses())
			if err != nil {
				ln.Close()
				return fmt.Errorf("certificato: %w", err)
			}
			der = cert.Certificate[0]
			ln = tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
		}
		s.mu.Lock()
		s.srv, s.certDER = srv, der
		s.mu.Unlock()
		go func() {
			if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				slog.Warn("web: server fermo", "err", err)
			}
		}()
		slog.Info("web: in ascolto", "port", cfg.Port, "http", cfg.HTTP)
		return nil
	}()
	if err != nil {
		err = fmt.Errorf("porta %d: %w", cfg.Port, err)
		slog.Warn("web non avviato", "err", err)
	}
	s.mu.Lock()
	s.err = err
	s.mu.Unlock()
}

func (s *Server) stop() {
	s.mu.Lock()
	srv := s.srv
	s.srv, s.err, s.certDER = nil, nil, nil
	s.mu.Unlock()
	s.hub.closeAll()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
}

// Close spegne il server.
func (s *Server) Close() {
	s.stop()
	s.hub.quit()
}

// Running dice se il server è in ascolto.
func (s *Server) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.srv != nil
}

// Err è l'errore di avvio (es. porta occupata), nil se va o se è spento.
func (s *Server) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// Fingerprint è l'impronta del certificato in uso ("" in HTTP o spento).
func (s *Server) Fingerprint() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.certDER == nil {
		return ""
	}
	return Fingerprint(s.certDER)
}

// URLs sono gli indirizzi della pagina, uno per indirizzo locale.
func (s *Server) URLs() []string {
	s.mu.Lock()
	cfg := s.cfg
	s.mu.Unlock()
	scheme := "https"
	if cfg.HTTP {
		scheme = "http"
	}
	var out []string
	for _, ip := range LocalAddresses() {
		out = append(out, fmt.Sprintf("%s://%s:%d/", scheme, ip, cfg.Port))
	}
	return out
}

// Clients è il numero di pagine collegate.
func (s *Server) Clients() int { return s.hub.count() }

// SetPeak passa il picco lineare della sala (chiamata a ~30 Hz dalla UI): il
// meter della pagina mostra il massimo tra due invii.
func (s *Server) SetPeak(linear float64) { s.hub.pushPeak(linear) }

// SetActiveCollection dice quale collezione è attiva nell'app (la pagina la
// propone all'inizio).
func (s *Server) SetActiveCollection(id string) {
	s.mu.Lock()
	changed := s.activeID != id
	s.activeID = id
	s.mu.Unlock()
	if changed {
		s.hub.showChanged()
	}
}

func (s *Server) config() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(staticFS, "static")
	files := http.StripPrefix("/web/", http.FileServer(http.FS(sub)))
	mux.Handle("/web/", files)
	mux.HandleFunc("/web/api/login", s.handleLogin)
	mux.HandleFunc("/web/api/logout", s.handleLogout)
	mux.HandleFunc("/web/api/session", s.handleSession)
	mux.HandleFunc("/web/ws", s.handleWS)
	mux.HandleFunc("/{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/web/", http.StatusFound)
	})
	return securityHeaders(mux)
}

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("X-Frame-Options", "DENY")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("Content-Security-Policy",
			"default-src 'self'; connect-src 'self' ws: wss:; img-src 'self' data:; style-src 'self'; script-src 'self'; frame-ancestors 'none'")
		h.ServeHTTP(w, r)
	})
}
