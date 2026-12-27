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

// fakeHost records the global actions.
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

// memStore keeps the sessions in memory.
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
	c := core.New(nil, "Test", "Collection 1")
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

// PIN, attempt limit, cookie session, logout.
func TestLogin(t *testing.T) {
	e := newEnv(t)
	cl := e.client(t)
	if got := status(t, cl, e.ts.URL+"/web/api/session"); got != http.StatusUnauthorized {
		t.Fatalf("without a session: %d", got)
	}
	if got := status(t, cl, e.ts.URL+"/web/"); got != http.StatusOK {
		t.Fatalf("pagina: %d", got)
	}
	for i := range maxFailures {
		if got := login(t, cl, e.ts.URL, "000000"); got != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, got)
		}
	}
	if got := login(t, cl, e.ts.URL, "123456"); got != http.StatusTooManyRequests {
		t.Fatalf("after 5 errors even the right PIN waits: %d", got)
	}
	// After a minute you can retry.
	e.s.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	if got := login(t, cl, e.ts.URL, "123456"); got != http.StatusOK {
		t.Fatalf("right PIN: %d", got)
	}
	e.s.now = time.Now
	if got := status(t, cl, e.ts.URL+"/web/api/session"); got != http.StatusOK {
		t.Fatalf("session: %d", got)
	}
	u, _ := url.Parse(e.ts.URL)
	for _, c := range cl.Jar.Cookies(u) {
		if c.Name == cookieName && len(c.Value) < 40 {
			t.Fatalf("short token: %q", c.Value)
		}
	}
	// The session survives a restart (same store).
	s2 := New(e.c, e.host, e.store)
	defer s2.Close()
	ts2 := httptest.NewServer(s2.handler())
	defer ts2.Close()
	cl2 := &http.Client{Jar: cl.Jar}
	u2, _ := url.Parse(ts2.URL)
	cl.Jar.SetCookies(u2, cl.Jar.Cookies(u))
	if got := status(t, cl2, ts2.URL+"/web/api/session"); got != http.StatusOK {
		t.Fatalf("after the restart: %d", got)
	}
	// Logout.
	resp, _ := cl.Post(e.ts.URL+"/web/api/logout", "application/json", nil)
	resp.Body.Close()
	if got := status(t, cl, e.ts.URL+"/web/api/session"); got != http.StatusUnauthorized {
		t.Fatalf("after logout: %d", got)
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

// read reads the next message of the wanted type.
func read(t *testing.T, conn *websocket.Conn, typ string) map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("waiting for %s: %v", typ, err)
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

// The WebSocket: only with the session and from the page itself; snapshot, live,
// allowed and rejected commands.
func TestWebSocket(t *testing.T) {
	e := newEnv(t)
	cl := e.client(t)
	if _, err := dial(t, e, cl, ""); err == nil {
		t.Fatal("without a session: rejected")
	}
	login(t, cl, e.ts.URL, "123456")
	if _, err := dial(t, e, cl, "https://evil.example"); err == nil {
		t.Fatal("from another origin: rejected")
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
		t.Fatal("no paths in the page")
	}
	id := q["id"].(string)
	live := read(t, conn, "live")
	if _, ok := live["master_db"]; !ok {
		t.Fatalf("live: %v", live)
	}
	eventually(t, "ready", func() bool { return e.c.Snapshot().Status[id] == core.StatusReady })

	// Tap start: the cue becomes active (in live).
	write(t, conn, wireCmd{Type: "toggle", ID: id})
	eventually(t, "active", func() bool { return e.c.Snapshot().Active[id] })

	// Playhead: on a cue, after the last, back by one; out-of-range delta rejected.
	ph := func() string { return e.c.Snapshot().Playheads[col.ID] }
	write(t, conn, wireCmd{Type: "playhead", Collection: col.ID})
	eventually(t, "playhead at the end", func() bool { return ph() == "" })
	write(t, conn, wireCmd{Type: "move_playhead", Collection: col.ID, Delta: -1})
	eventually(t, "playhead back", func() bool { return ph() == id })
	write(t, conn, wireCmd{Type: "move_playhead", Collection: col.ID, Delta: 5})
	read(t, conn, "error")
	write(t, conn, wireCmd{Type: "playhead", Collection: col.ID, ID: "nope"})
	if m := read(t, conn, "error"); !strings.Contains(m["message"].(string), "Playhead") {
		t.Fatalf("playhead error: %v", m)
	}

	// Global actions from the list, not the others.
	write(t, conn, wireCmd{Type: "action", Name: "stop_audio"})
	write(t, conn, wireCmd{Type: "action", Name: "quit"})
	if m := read(t, conn, "error"); m["message"] != errUnknown.Error() {
		t.Fatalf("action not allowed: %v", m)
	}
	write(t, conn, wireCmd{Type: "master_volume", DB: -3})
	write(t, conn, wireCmd{Type: "master_volume", DB: 20})
	write(t, conn, wireCmd{Type: "master_volume", DB: -80})
	eventually(t, "actions", func() bool {
		return e.host.log() == "stop_audio=0;master_fader=-3;master_fader=6;master_fader=-120"
	})
	// Volume from the web off.
	e.s.Configure(Config{HTTP: true, PIN: "123456", AllowVolume: false})
	if m := read(t, conn, "snapshot"); m["volume"] != false {
		t.Fatalf("permission in the snapshot: %v", m)
	}
	write(t, conn, wireCmd{Type: "master_volume", DB: -3})
	read(t, conn, "error")
	// Nonexistent cue: core error.
	write(t, conn, wireCmd{Type: "toggle", ID: "nope"})
	if m := read(t, conn, "error"); !strings.Contains(m["message"].(string), i18n.T("web.cmd_toggle")) {
		t.Fatalf("error: %v", m)
	}
	if e.s.Clients() != 1 {
		t.Fatalf("client: %d", e.s.Clients())
	}

	// PIN regenerated: page closed and session no longer valid.
	e.s.RevokeSessions()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for {
		if _, _, err := conn.Read(ctx); err != nil {
			if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
				t.Fatalf("close: %v", err)
			}
			break
		}
	}
	if got := status(t, cl, e.ts.URL+"/web/api/session"); got != http.StatusUnauthorized {
		t.Fatalf("session after revocation: %d", got)
	}
	eventually(t, "no clients", func() bool { return e.s.Clients() == 0 })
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

// Real HTTPS server: certificate generated and reused, port in use.
func TestHTTPS(t *testing.T) {
	e := newEnv(t)
	dir := t.TempDir()
	port := freePort(t)
	e.s.Configure(Config{Enabled: true, Port: port, PIN: "123456", CertDir: dir})
	if err := e.s.Err(); err != nil || !e.s.Running() {
		t.Fatalf("start: %v", err)
	}
	fp := e.s.Fingerprint()
	if len(fp) != 95 {
		t.Fatalf("fingerprint: %q", fp)
	}
	cl := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cl.Get(fmt.Sprintf("https://127.0.0.1:%d/", port))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/web/" {
		t.Fatalf("root: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	if peer := resp.TLS.PeerCertificates[0]; Fingerprint(peer.Raw) != fp {
		t.Fatal("different certificate served")
	}
	for _, u := range e.s.URLs() {
		if !strings.HasPrefix(u, "https://") {
			t.Fatalf("URL: %s", u)
		}
	}
	// Restart: same certificate.
	e.s.Configure(Config{})
	if e.s.Running() || e.s.Fingerprint() != "" {
		t.Fatal("off")
	}
	e.s.Configure(Config{Enabled: true, Port: port, PIN: "123456", CertDir: dir})
	if e.s.Fingerprint() != fp {
		t.Fatal("the saved certificate must be reused")
	}
	// Port in use by another server.
	other := New(e.c, e.host, nil)
	defer other.Close()
	other.Configure(Config{Enabled: true, Port: port, HTTP: true})
	if other.Err() == nil || other.Running() {
		t.Fatal("port in use: error")
	}
}

// The certificate is regenerated when a new address appears.
func TestCertRegenerated(t *testing.T) {
	dir := t.TempDir()
	a, err := loadOrCreateCert(dir, []string{"10.0.0.5"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := loadOrCreateCert(dir, []string{"10.0.0.5"})
	if Fingerprint(a.Certificate[0]) != Fingerprint(b.Certificate[0]) {
		t.Fatal("same addresses: same certificate")
	}
	c, _ := loadOrCreateCert(dir, []string{"10.0.0.5", "192.168.1.20"})
	if Fingerprint(a.Certificate[0]) == Fingerprint(c.Certificate[0]) || !certCovers(c.Leaf, []string{"192.168.1.20"}) {
		t.Fatal("new address: new certificate")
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
		"1234": true, "123456": true, "Stage2026": true, "abcDEF": true,
		strings.Repeat("a", MaxPINLength): true,
		"123":                             false, "": false, strings.Repeat("a", MaxPINLength+1): false,
		"12 34": false, "abc-12": false, "stàge": false, " 1234": false,
	} {
		if ValidPIN(p) != ok {
			t.Errorf("ValidPIN(%q) = %v, want %v", p, !ok, ok)
		}
	}
}

// sessionNumeric reads the keyboard hint from the response without a session.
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
		t.Fatalf("response without numeric (%v)", err)
	}
	return *r.Numeric
}

// Hand-picked alphanumeric PIN: you get in only with the right upper and lower
// case, and the page switches from the keypad to the full keyboard.
func TestAlphanumericPIN(t *testing.T) {
	e := newEnv(t)
	cl := e.client(t)
	if !sessionNumeric(t, cl, e.ts.URL) {
		t.Fatal("digits-only PIN: the page must show the keypad")
	}
	e.s.Configure(Config{HTTP: true, PIN: "Stage2026", AllowVolume: true})
	if sessionNumeric(t, cl, e.ts.URL) {
		t.Fatal("alphanumeric PIN: the page must show the full keyboard")
	}
	if got := login(t, cl, e.ts.URL, "stage2026"); got != http.StatusUnauthorized {
		t.Fatalf("wrong case: %d", got)
	}
	if got := login(t, cl, e.ts.URL, "Stage2026"); got != http.StatusOK {
		t.Fatalf("right PIN: %d", got)
	}
}

// api/session reports the app language, with and without a session: the page uses it.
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
		t.Fatalf("lang %q (want %q), err %v", r.Lang, i18n.Current(), err)
	}
}
