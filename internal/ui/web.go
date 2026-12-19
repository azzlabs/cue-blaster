package ui

import (
	"encoding/json"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/web"
)

// Interfaccia web (vedi specs/09-rete.md#interfaccia-web-m11h).

// Preferenze dell'interfaccia web.
const (
	prefWebEnabled  = "web.enabled"
	prefWebHTTP     = "web.http"      // senza cifratura
	prefWebPort     = "web.port"      // porta HTTPS
	prefWebHTTPPort = "web.http_port" // porta HTTP
	prefWebPIN      = "web.pin"
	prefWebVolume   = "web.volume" // il web può cambiare il volume master
	prefWebSessions = "web.sessions"
)

// webCtl tiene il server web e il suo indicatore nella barra di stato.
type webCtl struct {
	m     *MainWindow
	s     *web.Server
	label *tapLabel
}

// webStore salva le sessioni nelle preferenze (solo gli hash dei token).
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

// webHost: come il controllo esterno, le azioni passano dalle scorciatoie
// (il doppio "stop tutto" vale anche dal web).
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

// webPort è la porta della modalità scelta (HTTPS o HTTP).
func (m *MainWindow) webPort() int {
	p := m.app.Preferences()
	if p.BoolWithFallback(prefWebHTTP, false) {
		return p.IntWithFallback(prefWebHTTPPort, web.DefaultHTTPPort)
	}
	return p.IntWithFallback(prefWebPort, web.DefaultPort)
}

// apply riallinea il server alle preferenze.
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

// update aggiorna l'indicatore (WEB n, rosso se il server non è partito).
func (w *webCtl) update() {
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

// regeneratePIN cambia il PIN e chiude le sessioni.
func (w *webCtl) regeneratePIN() {
	w.m.app.Preferences().SetString(prefWebPIN, web.NewPIN())
	w.apply()
	w.s.RevokeSessions()
}

func (w *webCtl) close() { w.s.Close() }

// tapLabel è un'etichetta cliccabile (indicatori della barra di stato).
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
