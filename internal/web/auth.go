package web

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// PIN e sessioni (vedi specs/09-network.md#server-and-security).

const (
	cookieName    = "cueblaster_session"
	sessionLife   = 30 * 24 * time.Hour
	maxFailures   = 5
	failureWindow = time.Minute
)

// Store salva le sessioni (hash del token → scadenza in secondi Unix), così
// sopravvivono a un riavvio dell'app.
type Store interface {
	LoadSessions() map[string]int64
	SaveSessions(map[string]int64)
}

// Lunghezza ammessa per un PIN scelto a mano.
const (
	MinPINLength = 4
	MaxPINLength = 32
)

// ValidPIN dice se p va bene come PIN: da MinPINLength a MaxPINLength
// lettere o cifre ASCII (niente spazi né simboli, scomodi sulle tastiere dei
// telefoni). Maiuscole e minuscole contano.
func ValidPIN(p string) bool {
	if len(p) < MinPINLength || len(p) > MaxPINLength {
		return false
	}
	for _, c := range p {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return true
}

// numericPIN dice se il PIN è di sole cifre: la pagina mostra il tastierino.
func numericPIN(p string) bool {
	if p == "" {
		return false
	}
	for _, c := range p {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// NewPIN genera un PIN di 6 cifre.
func NewPIN() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%06d", n.Int64())
}

func hashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

// newSessionLocked crea una sessione e restituisce il token.
func (s *Server) newSessionLocked() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	s.sessions[hashToken(tok)] = s.now().Add(sessionLife).Unix()
	s.saveSessionsLocked()
	return tok
}

func (s *Server) saveSessionsLocked() {
	now := s.now().Unix()
	for h, exp := range s.sessions {
		if exp <= now {
			delete(s.sessions, h)
		}
	}
	if s.store != nil {
		cp := make(map[string]int64, len(s.sessions))
		for k, v := range s.sessions {
			cp[k] = v
		}
		s.store.SaveSessions(cp)
	}
}

// session dice se la richiesta ha una sessione valida; la allunga (e
// rinnova il cookie se w != nil) quando è passato almeno un giorno.
func (s *Server) session(w http.ResponseWriter, r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return false
	}
	h := hashToken(c.Value)
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.sessions[h]
	now := s.now()
	if !ok || exp <= now.Unix() {
		return false
	}
	if time.Unix(exp, 0).Sub(now) < sessionLife-24*time.Hour {
		s.sessions[h] = now.Add(sessionLife).Unix()
		s.saveSessionsLocked()
		if w != nil {
			s.setCookie(w, c.Value, int(sessionLife.Seconds()))
		}
	}
	return true
}

func (s *Server) setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   !s.cfg.HTTP,
		SameSite: http.SameSiteStrictMode,
	})
}

// RevokeSessions chiude tutte le sessioni e le pagine collegate (PIN
// rigenerato).
func (s *Server) RevokeSessions() {
	s.mu.Lock()
	s.sessions = map[string]int64{}
	s.saveSessionsLocked()
	s.mu.Unlock()
	s.hub.closeAll()
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// retryAfterLocked dice tra quanto ip può riprovare (0 = subito).
func (s *Server) retryAfterLocked(ip string, now time.Time) time.Duration {
	fails := s.failures[ip]
	for len(fails) > 0 && now.Sub(fails[0]) >= failureWindow {
		fails = fails[1:]
	}
	if len(fails) == 0 {
		delete(s.failures, ip)
	} else {
		s.failures[ip] = fails
	}
	if len(fails) < maxFailures {
		return 0
	}
	return failureWindow - now.Sub(fails[0])
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// handleLogin: POST {"pin": "..."}.
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		PIN string `json:"pin"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "richiesta non valida"})
		return
	}
	ip := clientIP(r)
	s.mu.Lock()
	now := s.now()
	if d := s.retryAfterLocked(ip, now); d > 0 {
		s.mu.Unlock()
		secs := int(d.Seconds() + 0.999)
		w.Header().Set("Retry-After", fmt.Sprint(secs))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "troppi tentativi", "retry": secs})
		return
	}
	pin := s.cfg.PIN
	if pin == "" || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(req.PIN)), []byte(pin)) != 1 {
		s.failures[ip] = append(s.failures[ip], now)
		s.mu.Unlock()
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "PIN errato"})
		return
	}
	delete(s.failures, ip)
	tok := s.newSessionLocked()
	s.mu.Unlock()
	s.setCookie(w, tok, int(sessionLife.Seconds()))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "", http.StatusMethodNotAllowed)
		return
	}
	if c, err := r.Cookie(cookieName); err == nil {
		s.mu.Lock()
		delete(s.sessions, hashToken(c.Value))
		s.saveSessionsLocked()
		s.mu.Unlock()
	}
	s.setCookie(w, "", -1)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	if !s.session(w, r) {
		// numeric: la pagina sceglie il tastierino numerico o la tastiera completa.
		s.mu.Lock()
		numeric := numericPIN(s.cfg.PIN)
		s.mu.Unlock()
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "numeric": numeric, "lang": i18n.Current()})
		return
	}
	// lang: la pagina usa la lingua dell'app.
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "lang": i18n.Current()})
}
