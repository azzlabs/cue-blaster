package web

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/i18n"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// Page protocol (see specs/09-network.md#page-protocol).

const (
	liveEvery     = 100 * time.Millisecond // 10 Hz
	snapshotEvery = 200 * time.Millisecond // at most one every 200 ms
	sendQueue     = 32
	masterMinDB   = -60.0 // like the app fader: at the bottom = −∞
	masterMaxDB   = 6.0
)

// Global actions allowed from the page.
var webActions = []string{"stop_all", "cut_all", "pause_all", "stop_audio", "stop_visual"}

type wireCue struct {
	ID        string   `json:"id"`
	Number    string   `json:"number"`
	Name      string   `json:"name"`
	Color     string   `json:"color,omitempty"`
	Kind      string   `json:"kind"`
	Duration  *float64 `json:"duration"`           // nil = unknown or infinite
	Infinite  bool     `json:"infinite,omitempty"` // image without a duration
	Slideshow bool     `json:"slideshow,omitempty"`
	Status    string   `json:"status"` // ready, preparing, missing, error
	Detail    string   `json:"detail,omitempty"`
}

type wireCollection struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Color    string    `json:"color,omitempty"`
	Playhead string    `json:"playhead"`
	Cues     []wireCue `json:"cues"`
}

type wireSnapshot struct {
	Type        string           `json:"type"`
	Show        string           `json:"show"`
	Collections []wireCollection `json:"collections"`
	Active      string           `json:"active_collection"`
	Volume      bool             `json:"volume"`
}

type wireActive struct {
	ID        string  `json:"id"`
	Pos       float64 `json:"pos"`
	Len       float64 `json:"len"` // 0 = infinite
	Paused    bool    `json:"paused,omitempty"`
	Fading    bool    `json:"fading,omitempty"`
	Loop      bool    `json:"loop,omitempty"`
	Slideshow bool    `json:"slideshow,omitempty"`
}

type wireLive struct {
	Type     string       `json:"type"`
	Cues     []wireActive `json:"cues"`
	MasterDB float64      `json:"master_db"`
	PeakDB   float64      `json:"peak_db"`
	Scene    bool         `json:"scene"`
	Clients  int          `json:"clients"`
}

type wireError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// wireCmd is a command from the page.
type wireCmd struct {
	Type       string  `json:"type"`
	Collection string  `json:"collection,omitempty"`
	ID         string  `json:"id,omitempty"`
	Name       string  `json:"name,omitempty"`
	Delta      int     `json:"delta,omitempty"`
	DB         float64 `json:"db,omitempty"`
}

// ---------------------------------------------------------------- hub

type client struct {
	conn   *websocket.Conn
	send   chan []byte
	cancel context.CancelFunc
}

// hub keeps the connected pages and sends snapshots and live state.
type hub struct {
	s *Server

	mu      sync.Mutex
	clients map[*client]bool
	peak    float64 // linear maximum since the last send
	dirty   bool    // snapshot to resend
	done    chan struct{}
}

func newHub(s *Server) *hub {
	return &hub{s: s, clients: map[*client]bool{}, dirty: true, done: make(chan struct{})}
}

func (h *hub) quit() {
	select {
	case <-h.done:
	default:
		close(h.done)
	}
}

func (h *hub) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

func (h *hub) pushPeak(v float64) {
	h.mu.Lock()
	h.peak = max(h.peak, v)
	h.mu.Unlock()
}

func (h *hub) showChanged() {
	h.mu.Lock()
	h.dirty = true
	h.mu.Unlock()
}

func (h *hub) closeAll() {
	h.mu.Lock()
	cs := make([]*client, 0, len(h.clients))
	for c := range h.clients {
		cs = append(cs, c)
	}
	h.mu.Unlock()
	for _, c := range cs {
		c.conn.Close(websocket.StatusPolicyViolation, "session closed")
		c.cancel()
	}
}

func (h *hub) run(events <-chan core.Event) {
	live := time.NewTicker(liveEvery)
	defer live.Stop()
	snap := time.NewTicker(snapshotEvery)
	defer snap.Stop()
	for {
		select {
		case <-h.done:
			return
		case ev := <-events:
			switch ev.Kind {
			case core.EvShowLoaded, core.EvShowChanged, core.EvCueStatus, core.EvPlayhead, core.EvSceneMode, core.EvSaved:
				h.showChanged()
			}
		case <-snap.C:
			h.mu.Lock()
			send := h.dirty && len(h.clients) > 0
			h.mu.Unlock()
			if send {
				h.broadcast(h.buildSnapshot())
			}
		case <-live.C:
			if h.count() > 0 {
				h.broadcast(h.buildLive())
			}
		}
	}
}

// buildSnapshot encodes the snapshot.
func (h *hub) buildSnapshot() []byte {
	snap := h.s.core.Snapshot()
	cfg := h.s.config()
	h.s.mu.Lock()
	active := h.s.activeID
	h.s.mu.Unlock()
	out := wireSnapshot{Type: "snapshot", Active: active, Volume: cfg.AllowVolume, Collections: []wireCollection{}}
	if snap.Path != "" {
		out.Show = show.NameFromPath(snap.Path)
	}
	for _, col := range snap.Show.Collections {
		wc := wireCollection{ID: col.ID, Name: col.Name, Color: col.Color, Playhead: snap.Playheads[col.ID], Cues: []wireCue{}}
		for _, q := range col.Cues {
			wc.Cues = append(wc.Cues, wireCueOf(q, snap))
		}
		out.Collections = append(out.Collections, wc)
	}
	b, _ := json.Marshal(out)
	h.mu.Lock()
	h.dirty = false
	h.mu.Unlock()
	return b
}

func wireCueOf(q *show.Cue, snap core.Snapshot) wireCue {
	w := wireCue{ID: q.ID, Number: q.Number, Name: q.Name, Color: q.Color, Kind: q.Kind(), Slideshow: q.IsSlideshow()}
	if q.IsMIDI() {
		w.Kind = "midi"
		w.Detail = q.MIDIOut.Describe()
	}
	d, ok := q.Duration()
	if q.SlideshowOnly() {
		d, ok = q.SlideshowDuration(snap.Slides[q.ID])
	}
	switch {
	case q.IsMIDI():
	case ok:
		w.Duration = &d
	case q.ImageOnly() || (q.SlideshowOnly() && snap.Slides[q.ID] > 0):
		w.Infinite = true
	}
	switch snap.Status[q.ID] {
	case core.StatusReady:
		w.Status = "ready"
	case core.StatusMissing:
		w.Status = "missing"
	case core.StatusError, core.StatusUnavailable:
		w.Status = "error"
	default:
		w.Status = "preparing"
	}
	return w
}

func (h *hub) buildLive() []byte {
	h.mu.Lock()
	peak := h.peak
	h.peak = 0
	out := wireLive{Type: "live", Clients: len(h.clients), Cues: []wireActive{}}
	h.mu.Unlock()
	out.MasterDB, out.Scene = h.s.core.Room()
	out.PeakDB = -120
	if peak > 0 {
		out.PeakDB = math.Max(-120, 20*math.Log10(peak))
	}
	for _, a := range h.s.core.Live() {
		if a.Preview {
			continue
		}
		l := a.Length
		if math.IsInf(l, 0) || math.IsNaN(l) {
			l = 0
		}
		out.Cues = append(out.Cues, wireActive{
			ID: a.CueID, Pos: a.Position, Len: l, Loop: a.Loop, Slideshow: a.Slideshow,
			Paused: a.State == engine.StatePaused,
			Fading: a.State == engine.StateFadingIn || a.State == engine.StateFadingOut,
		})
	}
	b, _ := json.Marshal(out)
	return b
}

func (h *hub) broadcast(b []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		select {
		case c.send <- b:
		default: // page too slow: close it, it will reconnect
			c.cancel()
		}
	}
}

func (h *hub) add(c *client) {
	h.mu.Lock()
	h.clients[c] = true
	h.mu.Unlock()
}

func (h *hub) remove(c *client) {
	h.mu.Lock()
	delete(h.clients, c)
	h.mu.Unlock()
}

// ---------------------------------------------------------------- connection

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	if !s.session(nil, r) {
		http.Error(w, "accesso richiesto", http.StatusUnauthorized)
		return
	}
	// Accept checks that the origin is the page itself.
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(4096)
	ctx, cancel := context.WithCancel(r.Context())
	c := &client{conn: conn, send: make(chan []byte, sendQueue), cancel: cancel}
	c.send <- s.hub.buildSnapshot()
	c.send <- s.hub.buildLive()
	s.hub.add(c)
	defer func() {
		s.hub.remove(c)
		cancel()
		conn.CloseNow()
	}()
	go func() {
		defer cancel()
		for {
			select {
			case <-ctx.Done():
				return
			case b := <-c.send:
				wctx, wcancel := context.WithTimeout(ctx, 5*time.Second)
				err := conn.Write(wctx, websocket.MessageText, b)
				wcancel()
				if err != nil {
					return
				}
			}
		}
	}()
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var cmd wireCmd
		if err := json.Unmarshal(data, &cmd); err != nil {
			s.reply(c, i18n.T("web.err_bad_message"))
			continue
		}
		if err := s.run(cmd); err != nil {
			s.reply(c, err.Error())
		}
	}
}

func (s *Server) reply(c *client, msg string) {
	b, _ := json.Marshal(wireError{Type: "error", Message: msg})
	select {
	case c.send <- b:
	default:
	}
}

var (
	errUnknown   = i18n.NewError("web.err_unknown_command")
	errVolumeOff = i18n.NewError("web.err_volume_off")
)

// run executes a command from the page.
func (s *Server) run(cmd wireCmd) error {
	var err error
	switch cmd.Type {
	case "go":
		err = s.core.Execute(core.Go{CollectionID: cmd.Collection})
	case "toggle":
		err = s.core.Execute(core.ToggleCue{ID: cmd.ID})
	case "pause":
		err = s.core.Execute(core.PauseCue{ID: cmd.ID})
	case "playhead":
		err = s.core.Execute(core.SetPlayhead{CollectionID: cmd.Collection, CueID: cmd.ID})
	case "move_playhead":
		if cmd.Delta != 1 && cmd.Delta != -1 {
			return errUnknown
		}
		err = s.core.Execute(core.MovePlayhead{CollectionID: cmd.Collection, Delta: cmd.Delta})
	case "slide":
		if cmd.Delta != 1 && cmd.Delta != -1 {
			return errUnknown
		}
		err = s.core.Execute(core.StepSlideshow{ID: cmd.ID, Delta: cmd.Delta})
	case "action":
		if !slices.Contains(webActions, cmd.Name) {
			return errUnknown
		}
		s.host.Action(cmd.Name, 0)
	case "master_volume":
		if !s.config().AllowVolume {
			return errVolumeOff
		}
		db := cmd.DB
		if math.IsNaN(db) {
			return errUnknown
		}
		if db <= masterMinDB {
			db = -120
		}
		s.host.Action("master_fader", min(db, masterMaxDB))
	default:
		return errUnknown
	}
	if err != nil {
		slog.Debug("web: command rejected", "cmd", cmd.Type, "err", err)
		return fmt.Errorf("%s: %w", cmdLabel(cmd.Type), err)
	}
	return nil
}

func cmdLabel(t string) string {
	switch t {
	case "go":
		return "GO"
	case "toggle":
		return i18n.T("web.cmd_toggle")
	case "pause":
		return i18n.T("web.cmd_pause")
	case "slide":
		return "Slideshow"
	case "playhead", "move_playhead":
		return "Playhead"
	}
	return t
}
