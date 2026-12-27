package ui

import (
	"encoding/json"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/i18n"
	"github.com/azzlabs/cue-blaster/internal/web"
)

// Web interface (see specs/09-network.md#web-interface-m11h).

// Web interface preferences.
const (
	prefWebEnabled  = "web.enabled"
	prefWebHTTP     = "web.http"      // without encryption
	prefWebPort     = "web.port"      // HTTPS port
	prefWebHTTPPort = "web.http_port" // HTTP port
	prefWebPIN      = "web.pin"
	prefWebVolume   = "web.volume" // the web can change the master volume
	prefWebSessions = "web.sessions"
)

// webCtl holds the web server and its indicator in the status bar.
type webCtl struct {
	m        *MainWindow
	s        *web.Server
	label    *tapLabel
	lastMenu string // last menuStatus shown in the menu
}

// webStore saves the sessions in the preferences (token hashes only).
type webStore struct{ p fyne.Preferences }

func (w webStore) LoadSessions() map[string]int64 {
	out := map[string]int64{}
	_ = json.Unmarshal([]byte(w.p.String(prefWebSessions)), &out)
	return out
}

func (w webStore) SaveSessions(s map[string]int64) {
	data, _ := json.Marshal(s)
	w.p.SetString(prefWebSessions, string(data))
}

// webHost: as for external control, actions go through the shortcuts
// (the double "stop all" works from the web too).
func (m *MainWindow) startWeb() {
	p := m.app.Preferences()
	if p.String(prefWebPIN) == "" {
		p.SetString(prefWebPIN, web.NewPIN())
	}
	w := &webCtl{m: m, s: web.New(m.core, extHost{m}, webStore{p})}
	w.label = newTapLabel("WEB", func() { m.openSettingsTab(settingsTabNetwork) })
	w.label.Importance = widget.LowImportance
	w.label.Hide()
	m.web = w
	m.statusRight.Add(w.label)
	w.apply()
}

// webPort is the port of the chosen mode (HTTPS or HTTP).
func (m *MainWindow) webPort() int {
	p := m.app.Preferences()
	if p.BoolWithFallback(prefWebHTTP, false) {
		return p.IntWithFallback(prefWebHTTPPort, web.DefaultHTTPPort)
	}
	return p.IntWithFallback(prefWebPort, web.DefaultPort)
}

// apply realigns the server with the preferences.
func (w *webCtl) apply() {
	p := w.m.app.Preferences()
	dir := ""
	if root := w.m.app.Storage().RootURI(); root != nil {
		dir = root.Path()
	}
	on := p.BoolWithFallback(prefWebEnabled, false)
	w.s.Configure(web.Config{
		Enabled:     on,
		Port:        w.m.webPort(),
		HTTP:        p.BoolWithFallback(prefWebHTTP, false),
		PIN:         p.String(prefWebPIN),
		AllowVolume: p.BoolWithFallback(prefWebVolume, true),
		CertDir:     dir,
	})
	showIf(w.label, on)
	w.update()
}

// update updates the indicator (WEB n, red if the server did not start) and,
// if the state changed (connected clients, error), the menu item.
func (w *webCtl) update() {
	if st := w.menuStatus(); st != w.lastMenu {
		w.lastMenu = st
		w.m.refreshMenu()
	}
	if !w.label.Visible() {
		return
	}
	text, imp := fmt.Sprintf("WEB %d", w.s.Clients()), widget.LowImportance
	switch {
	case w.s.Err() != nil:
		text, imp = "WEB", widget.DangerImportance
	case w.s.Clients() > 0:
		imp = widget.SuccessImportance
	}
	if w.label.Text != text || w.label.Importance != imp {
		w.label.Importance = imp
		w.label.SetText(text)
	}
}

// regeneratePIN changes the PIN to a random one and closes the sessions.
func (w *webCtl) regeneratePIN() { w.setPIN(web.NewPIN()) }

// setPIN changes the PIN (already checked with web.ValidPIN) and closes the
// sessions. It stays saved in the preferences, the same from one session to the next.
func (w *webCtl) setPIN(pin string) {
	w.m.app.Preferences().SetString(prefWebPIN, pin)
	w.apply()
	w.s.RevokeSessions()
	w.m.refreshMenu() // the status item shows the PIN
}

// toggle starts or stops the server (Tools menu).
func (w *webCtl) toggle() {
	p := w.m.app.Preferences()
	p.SetBool(prefWebEnabled, !p.BoolWithFallback(prefWebEnabled, false))
	w.apply()
	w.m.refreshMenu()
}

// menuStatus is the text of the status item in the Tools menu, empty if the
// server is off (the item disappears).
func (w *webCtl) menuStatus() string {
	p := w.m.app.Preferences()
	if !p.BoolWithFallback(prefWebEnabled, false) {
		return ""
	}
	if w.s.Err() != nil {
		return i18n.T("menu.tools.web_status_error")
	}
	if !w.s.Running() {
		return ""
	}
	return i18n.T("menu.tools.web_status", p.String(prefWebPIN), w.s.Clients())
}

func (w *webCtl) close() { w.s.Close() }

// tapLabel is a clickable label (status bar indicators).
type tapLabel struct {
	widget.Label
	onTap func()
}

func newTapLabel(text string, onTap func()) *tapLabel {
	l := &tapLabel{onTap: onTap}
	l.Text = text
	l.ExtendBaseWidget(l)
	return l
}

func (l *tapLabel) Tapped(*fyne.PointEvent) {
	if l.onTap != nil {
		l.onTap()
	}
}
