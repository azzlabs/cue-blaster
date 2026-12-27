// Package web is the web interface for tablets and phones (see
// specs/09-network.md#web-interface-m11h): an HTTPS (or HTTP) server with PIN and
// sessions, an embedded static page and a WebSocket with the show state
// and the playback commands.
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

// Default ports.
const (
	DefaultPort     = 7710 // HTTPS
	DefaultHTTPPort = 7712 // HTTP without encryption
)

// Core is the core as seen by the server.
type Core interface {
	Snapshot() core.Snapshot
	Live() []core.ActiveCue
	Room() (masterDB float64, scene bool)
	Execute(core.Command) error
	Subscribe() <-chan core.Event
}

// Host is the app as seen by the server: the global actions (the same as keyboard,
// MIDI and OSC) and the master volume go through here.
type Host interface {
	Action(id string, value float64)
}

// Config is the server configuration.
type Config struct {
	Enabled     bool
	Port        int
	HTTP        bool   // without encryption
	PIN         string // hand-picked (ValidPIN) or generated (6 digits)
	AllowVolume bool   // the web can change the master volume
	CertDir     string // where to save the certificate
}

// Server is the web interface server.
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
	activeID string // active collection in the app
}

// New creates the server (off: it must be turned on with Configure).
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

// Configure applies the configuration; it restarts the server if
// on/off, port, encryption or certificate folder change.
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
				slog.Warn("web: server stopped", "err", err)
			}
		}()
		slog.Info("web: listening", "port", cfg.Port, "http", cfg.HTTP)
		return nil
	}()
	if err != nil {
		err = fmt.Errorf("porta %d: %w", cfg.Port, err)
		slog.Warn("web not started", "err", err)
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

// Close shuts down the server.
func (s *Server) Close() {
	s.stop()
	s.hub.quit()
}

// Running reports whether the server is listening.
func (s *Server) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.srv != nil
}

// Err is the startup error (e.g. port in use), nil if it works or is off.
func (s *Server) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// Fingerprint is the fingerprint of the certificate in use ("" over HTTP or when off).
func (s *Server) Fingerprint() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.certDER == nil {
		return ""
	}
	return Fingerprint(s.certDER)
}

// URLs are the page addresses, one per local address.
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

// Clients is the number of connected pages.
func (s *Server) Clients() int { return s.hub.count() }

// SetPeak passes the linear room peak (called at ~30 Hz by the UI): the
// page meter shows the maximum between two sends.
func (s *Server) SetPeak(linear float64) { s.hub.pushPeak(linear) }

// SetActiveCollection tells which collection is active in the app (the page
// offers it at the start).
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
