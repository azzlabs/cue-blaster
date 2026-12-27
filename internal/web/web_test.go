package web

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// fakeHost registra le azioni globali.
type fakeHost struct {
	mu      sync.Mutex
	actions []string
}

func (h *fakeHost) Action(id string, v float64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.actions = append(h.actions, fmt.Sprintf("%s=%g", id, v))
}

func (h *fakeHost) log() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return strings.Join(h.actions, ";")
}

// memStore tiene le sessioni in memoria.
type memStore struct {
	mu sync.Mutex
	m  map[string]int64
}

func (s *memStore) LoadSessions() map[string]int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := map[string]int64{}
	for k, v := range s.m {
		cp[k] = v
	}
	return cp
}

func (s *memStore) SaveSessions(m map[string]int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m = m
}

type env struct {
	c     *core.Core
	host  *fakeHost
	store *memStore
	s     *Server
	ts    *httptest.Server
}

func newEnv(t *testing.T) *env {
	t.Helper()
	eng := engine.New(48000)
	c := core.New(nil, "Prova", "Collezione 1")
	c.SetMixer(eng)
	e := &env{c: c, host: &fakeHost{}, store: &memStore{}}
	e.s = New(c, e.host, e.store)
	e.s.Configure(Config{HTTP: true, PIN: "123456", AllowVolume: true})
	e.ts = httptest.NewServer(e.s.handler())
	t.Cleanup(func() { e.ts.Close(); e.s.Close(); c.Close(); eng.Close() })
	return e
}

func (e *env) client(t *testing.T) *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar}
}

func login(t *testing.T, cl *http.Client, base, pin string) int {
	t.Helper()
	resp, err := cl.Post(base+"/web/api/login", "application/json", strings.NewReader(`{"pin":"`+pin+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func status(t *testing.T, cl *http.Client, url string) int {
	t.Helper()
	resp, err := cl.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// PIN, limite dei tentativi, sessione con cookie, uscita.
func TestLogin(t *testing.T) {
	e := newEnv(t)
	cl := e.client(t)
	if got := status(t, cl, e.ts.URL+"/web/api/session"); got != http.StatusUnauthorized {
		t.Fatalf("senza sessione: %d", got)
	}
	if got := status(t, cl, e.ts.URL+"/web/"); got != http.StatusOK {
		t.Fatalf("pagina: %d", got)
	}
	for i := range maxFailures {
		if got := login(t, cl, e.ts.URL, "000000"); got != http.StatusUnauthorized {
			t.Fatalf("tentativo %d: %d", i, got)
		}
	}
	if got := login(t, cl, e.ts.URL, "123456"); got != http.StatusTooManyRequests {
		t.Fatalf("dopo 5 errori anche il PIN giusto aspetta: %d", got)
	}
	// Passato il minuto si riprova.
	e.s.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	if got := login(t, cl, e.ts.URL, "123456"); got != http.StatusOK {
		t.Fatalf("PIN giusto: %d", got)
	}
	e.s.now = time.Now
	if got := status(t, cl, e.ts.URL+"/web/api/session"); got != http.StatusOK {
		t.Fatalf("sessione: %d", got)
	}
	u, _ := url.Parse(e.ts.URL)
	for _, c := range cl.Jar.Cookies(u) {
		if c.Name == cookieName && len(c.Value) < 40 {
			t.Fatalf("token corto: %q", c.Value)
		}
	}
	// La sessione sopravvive a un riavvio (stesso store).
	s2 := New(e.c, e.host, e.store)
	defer s2.Close()
	ts2 := httptest.NewServer(s2.handler())
	defer ts2.Close()
	cl2 := &http.Client{Jar: cl.Jar}
	u2, _ := url.Parse(ts2.URL)
	cl.Jar.SetCookies(u2, cl.Jar.Cookies(u))
	if got := status(t, cl2, ts2.URL+"/web/api/session"); got != http.StatusOK {
		t.Fatalf("dopo il riavvio: %d", got)
	}
	// Uscita.
	resp, _ := cl.Post(e.ts.URL+"/web/api/logout", "application/json", nil)
	resp.Body.Close()
	if got := status(t, cl, e.ts.URL+"/web/api/session"); got != http.StatusUnauthorized {
		t.Fatalf("dopo l'uscita: %d", got)
	}
}

func dial(t *testing.T, e *env, cl *http.Client, origin string) (*websocket.Conn, error) {
	t.Helper()
	u, _ := url.Parse(e.ts.URL)
	h := http.Header{}
	for _, c := range cl.Jar.Cookies(u) {
		h.Add("Cookie", c.Name+"="+c.Value)
	}
	if origin != "" {
		h.Set("Origin", origin)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(e.ts.URL, "http")+"/web/ws", &websocket.DialOptions{HTTPHeader: h})
	return conn, err
}

// read legge il prossimo messaggio del tipo voluto.
func read(t *testing.T, conn *websocket.Conn, typ string) map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("aspettando %s: %v", typ, err)
		}
		var m map[string]any
		_ = json.Unmarshal(data, &m)
		if m["type"] == typ {
			return m
		}
	}
}

func write(t *testing.T, conn *websocket.Conn, v any) {
	t.Helper()
	b, _ := json.Marshal(v)
	if err := conn.Write(context.Background(), websocket.MessageText, b); err != nil {
		t.Fatal(err)
	}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for range 200 {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout: %s", what)
}

// Il WebSocket: solo con la sessione e dalla pagina stessa; snapshot, live,
// comandi ammessi e rifiutati.
func TestWebSocket(t *testing.T) {
	e := newEnv(t)
	cl := e.client(t)
	if _, err := dial(t, e, cl, ""); err == nil {
		t.Fatal("senza sessione: rifiutato")
	}
	login(t, cl, e.ts.URL, "123456")
	if _, err := dial(t, e, cl, "https://evil.example"); err == nil {
		t.Fatal("da un'altra origine: rifiutato")
	}
	col := e.c.Snapshot().Show.Collections[0]
	if err := e.c.Execute(core.AddMIDICue{CollectionID: col.ID}); err != nil {
		t.Fatal(err)
	}
	e.s.SetActiveCollection(col.ID)
	conn, err := dial(t, e, cl, "")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	snap := read(t, conn, "snapshot")
	cols := snap["collections"].([]any)
	cues := cols[0].(map[string]any)["cues"].([]any)
	q := cues[0].(map[string]any)
	if snap["active_collection"] != col.ID || q["kind"] != "midi" || q["name"] != "MIDI" || snap["volume"] != true {
		t.Fatalf("snapshot: %v", snap)
	}
	if _, ok := q["audio_file"]; ok {
		t.Fatal("niente percorsi nella pagina")
	}
	id := q["id"].(string)
	live := read(t, conn, "live")
	if _, ok := live["master_db"]; !ok {
		t.Fatalf("live: %v", live)
	}
	eventually(t, "pronta", func() bool { return e.c.Snapshot().Status[id] == core.StatusReady })

	// Avvio a tocco: la cue diventa attiva (nel live).
	write(t, conn, wireCmd{Type: "toggle", ID: id})
	eventually(t, "attiva", func() bool { return e.c.Snapshot().Active[id] })

	// Playhead: su una cue, dopo l'ultima, indietro di una; delta fuori misura rifiutato.
	ph := func() string { return e.c.Snapshot().Playheads[col.ID] }
	write(t, conn, wireCmd{Type: "playhead", Collection: col.ID})
	eventually(t, "playhead in fondo", func() bool { return ph() == "" })
	write(t, conn, wireCmd{Type: "move_playhead", Collection: col.ID, Delta: -1})
	eventually(t, "playhead indietro", func() bool { return ph() == id })
	write(t, conn, wireCmd{Type: "move_playhead", Collection: col.ID, Delta: 5})
	read(t, conn, "error")
	write(t, conn, wireCmd{Type: "playhead", Collection: col.ID, ID: "nope"})
	if m := read(t, conn, "error"); !strings.Contains(m["message"].(string), "Playhead") {
		t.Fatalf("errore playhead: %v", m)
	}

	// Azioni globali dall'elenco, le altre no.
	write(t, conn, wireCmd{Type: "action", Name: "stop_audio"})
	write(t, conn, wireCmd{Type: "action", Name: "quit"})
	if m := read(t, conn, "error"); m["message"] != errUnknown.Error() {
		t.Fatalf("azione non ammessa: %v", m)
	}
	write(t, conn, wireCmd{Type: "master_volume", DB: -3})
	write(t, conn, wireCmd{Type: "master_volume", DB: 20})
	write(t, conn, wireCmd{Type: "master_volume", DB: -80})
	eventually(t, "azioni", func() bool {
		return e.host.log() == "stop_audio=0;master_fader=-3;master_fader=6;master_fader=-120"
	})
	// Volume dal web spento.
	e.s.Configure(Config{HTTP: true, PIN: "123456", AllowVolume: false})
	if m := read(t, conn, "snapshot"); m["volume"] != false {
		t.Fatalf("permesso nello snapshot: %v", m)
	}
	write(t, conn, wireCmd{Type: "master_volume", DB: -3})
	read(t, conn, "error")
	// Cue inesistente: errore del nucleo.
	write(t, conn, wireCmd{Type: "toggle", ID: "nope"})
	if m := read(t, conn, "error"); !strings.Contains(m["message"].(string), "Avvio") {
		t.Fatalf("errore: %v", m)
	}
	if e.s.Clients() != 1 {
		t.Fatalf("client: %d", e.s.Clients())
	}

	// PIN rigenerato: pagina chiusa e sessione non più valida.
	e.s.RevokeSessions()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for {
		if _, _, err := conn.Read(ctx); err != nil {
			if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
				t.Fatalf("chiusura: %v", err)
			}
			break
		}
	}
	if got := status(t, cl, e.ts.URL+"/web/api/session"); got != http.StatusUnauthorized {
		t.Fatalf("sessione dopo la revoca: %d", got)
	}
	eventually(t, "nessun client", func() bool { return e.s.Clients() == 0 })
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// Server vero in HTTPS: certificato generato e riusato, porta occupata.
func TestHTTPS(t *testing.T) {
	e := newEnv(t)
	dir := t.TempDir()
	port := freePort(t)
	e.s.Configure(Config{Enabled: true, Port: port, PIN: "123456", CertDir: dir})
	if err := e.s.Err(); err != nil || !e.s.Running() {
		t.Fatalf("avvio: %v", err)
	}
	fp := e.s.Fingerprint()
	if len(fp) != 95 {
		t.Fatalf("impronta: %q", fp)
	}
	cl := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cl.Get(fmt.Sprintf("https://127.0.0.1:%d/", port))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/web/" {
		t.Fatalf("radice: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	if peer := resp.TLS.PeerCertificates[0]; Fingerprint(peer.Raw) != fp {
		t.Fatal("certificato servito diverso")
	}
	for _, u := range e.s.URLs() {
		if !strings.HasPrefix(u, "https://") {
			t.Fatalf("URL: %s", u)
		}
	}
	// Riavvio: stesso certificato.
	e.s.Configure(Config{})
	if e.s.Running() || e.s.Fingerprint() != "" {
		t.Fatal("spento")
	}
	e.s.Configure(Config{Enabled: true, Port: port, PIN: "123456", CertDir: dir})
	if e.s.Fingerprint() != fp {
		t.Fatal("il certificato salvato va riusato")
	}
	// Porta occupata da un altro server.
	other := New(e.c, e.host, nil)
	defer other.Close()
	other.Configure(Config{Enabled: true, Port: port, HTTP: true})
	if other.Err() == nil || other.Running() {
		t.Fatal("porta occupata: errore")
	}
}

// Il certificato si rigenera quando compare un indirizzo nuovo.
func TestCertRegenerated(t *testing.T) {
	dir := t.TempDir()
	a, err := loadOrCreateCert(dir, []string{"10.0.0.5"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := loadOrCreateCert(dir, []string{"10.0.0.5"})
	if Fingerprint(a.Certificate[0]) != Fingerprint(b.Certificate[0]) {
		t.Fatal("stessi indirizzi: stesso certificato")
	}
	c, _ := loadOrCreateCert(dir, []string{"10.0.0.5", "192.168.1.20"})
	if Fingerprint(a.Certificate[0]) == Fingerprint(c.Certificate[0]) || !certCovers(c.Leaf, []string{"192.168.1.20"}) {
		t.Fatal("indirizzo nuovo: certificato nuovo")
	}
}

func TestNewPIN(t *testing.T) {
	for range 50 {
		if p := NewPIN(); len(p) != 6 || strings.Trim(p, "0123456789") != "" {
			t.Fatalf("PIN: %q", p)
		}
	}
}

func TestValidPIN(t *testing.T) {
	for p, ok := range map[string]bool{
		"1234": true, "123456": true, "Palco2026": true, "abcDEF": true,
		strings.Repeat("a", MaxPINLength): true,
		"123":                             false, "": false, strings.Repeat("a", MaxPINLength+1): false,
		"12 34": false, "abc-12": false, "pàlco": false, " 1234": false,
	} {
		if ValidPIN(p) != ok {
			t.Errorf("ValidPIN(%q) = %v, atteso %v", p, !ok, ok)
		}
	}
}

// sessionNumeric legge il suggerimento della tastiera dalla risposta senza sessione.
func sessionNumeric(t *testing.T, cl *http.Client, base string) bool {
	t.Helper()
	resp, err := cl.Get(base + "/web/api/session")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var r struct {
		Numeric *bool `json:"numeric"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || r.Numeric == nil {
		t.Fatalf("risposta senza numeric (%v)", err)
	}
	return *r.Numeric
}

// PIN alfanumerico scelto a mano: si entra solo con maiuscole e minuscole
// giuste, e la pagina passa dal tastierino alla tastiera completa.
func TestAlphanumericPIN(t *testing.T) {
	e := newEnv(t)
	cl := e.client(t)
	if !sessionNumeric(t, cl, e.ts.URL) {
		t.Fatal("PIN di cifre: la pagina deve mostrare il tastierino")
	}
	e.s.Configure(Config{HTTP: true, PIN: "Palco2026", AllowVolume: true})
	if sessionNumeric(t, cl, e.ts.URL) {
		t.Fatal("PIN alfanumerico: la pagina deve mostrare la tastiera completa")
	}
	if got := login(t, cl, e.ts.URL, "palco2026"); got != http.StatusUnauthorized {
		t.Fatalf("maiuscole sbagliate: %d", got)
	}
	if got := login(t, cl, e.ts.URL, "Palco2026"); got != http.StatusOK {
		t.Fatalf("PIN giusto: %d", got)
	}
}

// api/session indica la lingua dell'app, con e senza sessione: la pagina la usa.
func TestSessionLanguage(t *testing.T) {
	e := newEnv(t)
	cl := e.client(t)
	resp, err := cl.Get(e.ts.URL + "/web/api/session")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var r struct {
		Lang string `json:"lang"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || r.Lang != i18n.Current() {
		t.Fatalf("lang %q (attesa %q), err %v", r.Lang, i18n.Current(), err)
	}
}
