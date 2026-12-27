// Package video shows the cues' visuals in the output windows (see
// specs/08-video.md): it chooses what goes on air on each window, does the change
// through black and follows the fades of the cue's track.
package video

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"math"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/azzlabs/cue-blaster/internal/core"
	"github.com/azzlabs/cue-blaster/internal/show"
	"github.com/azzlabs/cue-blaster/internal/video/vlc"
)

// TickRate is the update rate of the windows (brightness).
const TickRate = 60

// identifyTime is how long the name stays with "Identify".
const identifyTime = 3 * time.Second

// Video sync to the audio clock (see
// specs/08-video.md#synchronization).
const (
	syncEvery   = 500 * time.Millisecond
	syncOK      = 40.0  // ms: tolerated offset
	syncSettled = 15.0  // ms: with corrected rate, offset at which it goes back to 1
	syncSeek    = 200.0 // ms: beyond this, jump to the audio position
	syncRate    = 0.02  // soft rate correction
	// seekLead compensates for the delay with which the video restarts after a jump.
	seekLead = 50.0 // ms
	// startLead compensates for the startup delay of a video that was not preloaded.
	startLead = 0.1 // s
	// minStartSeek: below this position a video starts from the beginning.
	minStartSeek = 0.5 // s
	// Minimum and maximum wait between two jumps: if a jump is not enough (the
	// decoder cannot keep up) jumping again freezes the video even
	// more; while waiting, only the rate is corrected.
	seekBackoffMin = 2 * time.Second
	seekBackoffMax = 16 * time.Second
)

// Renderer draws the visuals in a window (libVLC, or a fake in tests).
type Renderer interface {
	// Load prepares a file; start is a video's starting point (s);
	// loop makes it restart from the top at the end.
	Load(path string, image bool, start float64, loop bool) error
	Play() error
	Stop()
	SetPause(on bool)
	SetBrightness(b float32)
	SetFit(fit string, w, h int)
	Marquee(text string, size int)
	// Time is the video position (ms; -1 without media). libVLC
	// updates it in steps (about every 500 ms): the manager interpolates it.
	Time() int64
	SetTime(ms int64)
	SetRate(r float32)
	// Playing reports whether the video has started (opened and buffered).
	Playing() bool
	Release()
}

// View is the output window surface the renderer draws into
// (winctl.VideoView, with the calls moved to the UI thread): the
// manager moves it according to the framing and shows it only when there is a
// visual (see specs/08-video.md#framing-and-brightness).
type View interface {
	// Handle is the native handle for the renderer (0 = not available).
	Handle() uintptr
	// SetRect positions the visual in fractions of the window (origin at the top
	// left); it must be reapplied when the window changes size.
	SetRect(x, y, w, h float64)
	SetVisible(on bool)
	// Fades reports whether the view can fade to black by itself
	// (SetOpacity, exact): then the renderer's filter is not used.
	Fades() bool
	SetOpacity(a float64)
	// Handle2 is the second view, above the first (0 = absent), with its own
	// opacity: it serves the slideshow crossfade.
	Handle2() uintptr
	SetOpacity2(a float64)
}

// Source provides the active visual cues (core.Core.Visuals) and those to
// preload (core.Core.NextVisuals).
type Source func() (active, next []core.VisualState)

// phase of the window.
type phase int

const (
	phaseIdle    phase = iota // nothing on air: the window background shows
	phaseShowing              // visual on air, brightness = cue envelope
	phaseOut                  // change: the previous visual goes to black
	phaseIn                   // change: the new one rises from black
)

type output struct {
	r          Renderer
	view       View
	frame      show.Framing // framing applied to the view
	shown      bool         // view visible
	w, h       int
	phase      phase
	cue        string // cue on air (or leaving during phaseOut)
	file, fit  string
	paused     bool
	next       core.VisualState // during phaseOut: the one coming in
	t0         time.Time
	dur        time.Duration
	from       float64 // brightness at the start of the ramp
	bright     float64
	identUntil time.Time
	background bool // the window has a background image: no preloading

	video bool // a video is on air (synced)
	// Estimate of the video position: last value of Time() and when it
	// changed; seen tells whether it changed at least once since the last jump.
	vLast     int64
	vAt       time.Time
	vSeen     bool
	rate      float64
	nextCheck time.Time
	// Jumps: not before seekAfter; backoff doubles at every jump that does not
	// bring it back and resets when the video is in sync.
	seekAfter time.Time
	backoff   time.Duration
	lagWarned bool

	// Preloading: video cue ready, paused at the start point.
	pre       string
	preFile   string
	prePaused bool

	// Slideshow with crossfade (see
	// specs/08-video.md#slideshow-m11f): r2 draws into the second view,
	// above the first; file2 is its image. two: the slideshow uses both
	// players; cur is the player of the current image (0 = r, 1 = r2) and sx
	// the crossfade progress toward the other one.
	r2    Renderer
	file2 string
	two   bool
	cur   int
	sx    float64
	alpha [2]float64 // last opacities set on the two views
}

// Manager connects the output windows to the cues' visuals.
type Manager struct {
	src   Source
	newR  func(native uintptr) (Renderer, error)
	mu    sync.Mutex
	outs  map[string]*output
	bgs   map[string]bool             // windows with a background image
	drops map[string]core.VisualState // background of the active collection, per window
	onAir map[string]string           // window → cue
	// mirrors: mirror window → original (see SetMirrors).
	mirrors map[string]string
	// air is the copy of onAir read by the UI and latency the audio output
	// delay (bits of a float64, s): without a lock, because Tick holds mu during
	// libVLC calls that can last tens of ms (and on macOS wait for
	// the main thread, i.e. the UI itself).
	air     atomic.Pointer[map[string]string]
	latency atomic.Uint64
	syncLog bool // CUEBLASTER_SYNCLOG: logs the sync checks
	stop    chan struct{}
	stopped sync.WaitGroup
}

// NewManager creates a manager. newRenderer creates a renderer for the native
// handle of a window; with newRenderer nil (libVLC missing) the windows
// stay on the background.
func NewManager(src Source, newRenderer func(native uintptr) (Renderer, error)) *Manager {
	return &Manager{src: src, newR: newRenderer, outs: map[string]*output{}, bgs: map[string]bool{}, drops: map[string]core.VisualState{},
		onAir: map[string]string{}, syncLog: os.Getenv("CUEBLASTER_SYNCLOG") != ""}
}

// VLCRenderer returns the libVLC renderer constructor (nil, err if the
// library is not there).
func VLCRenderer() (func(native uintptr) (Renderer, error), *vlc.Lib, error) {
	lib, err := vlc.Load()
	if err != nil {
		return nil, nil, err
	}
	return func(native uintptr) (Renderer, error) {
		p, err := lib.NewPlayer()
		if err != nil {
			return nil, err
		}
		p.SetDrawable(native)
		return p, nil
	}, lib, nil
}

// Available reports whether visuals can be shown.
func (m *Manager) Available() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.newR != nil
}

// Start starts updating at TickRate.
func (m *Manager) Start() {
	m.stop = make(chan struct{})
	m.stopped.Add(1)
	go func() {
		defer m.stopped.Done()
		t := time.NewTicker(time.Second / TickRate)
		defer t.Stop()
		for {
			select {
			case <-m.stop:
				return
			case now := <-t.C:
				m.Tick(now)
			}
		}
	}()
}

// Close stops updating and frees the renderers.
func (m *Manager) Close() {
	if m.stop != nil {
		close(m.stop)
		m.stopped.Wait()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, o := range m.outs {
		o.release()
		delete(m.outs, id)
	}
}

// Attach connects output window id (just shown) to its view;
// w×h is the size in pixels. view nil: the window stays on the background.
func (m *Manager) Attach(id string, view View, w, h int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old := m.outs[id]; old != nil {
		old.release()
	}
	o := &output{w: w, h: h, view: view, background: m.bgs[id], rate: 1}
	m.outs[id] = o
	m.placeLocked(o, show.DefaultFraming, true)
	m.createLocked(id, o)
}

func (m *Manager) createLocked(id string, o *output) {
	if m.newR == nil || o.view == nil || o.view.Handle() == 0 || o.r != nil {
		return
	}
	r, err := m.newR(o.view.Handle())
	if err != nil {
		slog.Error("finestra di uscita", "id", id, "err", err)
		return
	}
	o.r = r
	// The second player (crossfade) only where views have
	// true opacity: elsewhere the slideshow changes image through black.
	if h2 := o.view.Handle2(); h2 != 0 && o.view.Fades() {
		if r2, err := m.newR(h2); err != nil {
			slog.Warn("finestra di uscita: secondo player", "id", id, "err", err)
		} else {
			o.r2 = r2
		}
	}
}

// release frees the window's players.
func (o *output) release() {
	if o.r != nil {
		o.r.Release()
	}
	if o.r2 != nil {
		o.r2.Release()
	}
}

// SetRenderer sets the renderer constructor when libVLC is loaded
// (in the background: it takes a few seconds); windows already connected
// use it immediately.
func (m *Manager) SetRenderer(newRenderer func(native uintptr) (Renderer, error)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.newR = newRenderer
	for id, o := range m.outs {
		m.createLocked(id, o)
		o.cue, o.phase, o.pre = "", phaseIdle, "" // reloaded at the next tick
	}
}

// SetMirrors sets the mirror windows (mirror → original): a
// mirror shows what goes on the original, with its own player
// synced on its own (see specs/08-video.md#mirror-outputs-m11e).
func (m *Manager) SetMirrors(mirrors map[string]string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mirrors = maps.Clone(mirrors)
}

// SetLatency sets the audio output delay (s): the video shows the
// position being heard, not the one just mixed.
func (m *Manager) SetLatency(s float64) {
	m.latency.Store(math.Float64bits(max(s, 0)))
}

func (m *Manager) latencyS() float64 { return math.Float64frombits(m.latency.Load()) }

// SetBackground tells whether window id has a background image: in that case
// videos are not preloaded (they would cover the background with black).
func (m *Manager) SetBackground(id string, has bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bgs[id] = has
	if o := m.outs[id]; o != nil {
		o.background = has
		if has {
			m.dropPreload(o)
		}
	}
}

// backdropFade is the rise from black of the collection background.
const backdropFade = 1.0 // s (half rise, as for a visual change)

// SetBackdrops sets the backgrounds of the active collection, per window
// (see specs/08-video.md#collection-background): they show when there is no
// visual cue on the window.
func (m *Manager) SetBackdrops(bs []core.Backdrop) {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.drops)
	for _, b := range bs {
		m.drops[b.OutputID] = core.VisualState{
			CueID: "backdrop:" + b.File, OutputID: b.OutputID, Kind: b.Kind, File: b.File, Fit: b.Fit,
			Envelope: 1, FadeIn: backdropFade, Backdrop: true, Framing: b.Framing, Brightness: 1,
		}
	}
}

// Detach disconnects a window (hidden or deleted).
func (m *Manager) Detach(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o := m.outs[id]; o != nil {
		o.release()
	}
	delete(m.outs, id)
	m.setAirLocked(id, "")
}

// Resize reports the new window size (for fitting).
func (m *Manager) Resize(id string, w, h int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o := m.outs[id]; o != nil && (o.w != w || o.h != h) {
		o.w, o.h = w, h
		m.placeLocked(o, o.frame, true)
		if o.r != nil && (o.cue != "" || o.pre != "") {
			o.r.SetFit(o.fit, o.w, o.h)
		}
		if o.two && o.file2 != "" {
			o.r2.SetFit(o.fit, o.w, o.h)
		}
	}
}

// placeLocked applies framing f to the view (force: even if it has not
// changed, e.g. after a resize).
func (m *Manager) placeLocked(o *output, f show.Framing, force bool) {
	f = f.Clamp()
	if o.view == nil || (!force && f == o.frame) {
		o.frame = f
		return
	}
	o.frame = f
	o.view.SetRect(f.Rect())
}

// showViewLocked shows the view when there is something to draw: a
// visual on air or a preloaded video (at black).
func (m *Manager) showViewLocked(o *output) {
	on := o.r != nil && (o.cue != "" || o.pre != "")
	if o.view != nil && on != o.shown {
		o.view.SetVisible(on)
	}
	o.shown = on
}

// Identify shows text on the visual on air for 3 s (without a visual the
// window itself shows it).
func (m *Manager) Identify(id, text string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if o := m.outs[id]; o != nil && o.r != nil && o.cue != "" {
		o.r.Marquee(text, max(o.h/8, 24))
		o.identUntil = time.Now().Add(identifyTime)
	}
}

// OnAir returns the cue on air on each connected window.
// It does not wait for the manager: it can be called from the UI thread.
func (m *Manager) OnAir() map[string]string {
	out := map[string]string{}
	if p := m.air.Load(); p != nil {
		for k, v := range *p {
			out[k] = v
		}
	}
	return out
}

// setAirLocked updates the cue on air on window id ("" = none) and
// publishes the copy for the UI.
func (m *Manager) setAirLocked(id, cue string) {
	if m.onAir[id] == cue {
		return
	}
	if cue == "" {
		delete(m.onAir, id)
	} else {
		m.onAir[id] = cue
	}
	cp := make(map[string]string, len(m.onAir))
	for k, v := range m.onAir {
		cp[k] = v
	}
	m.air.Store(&cp)
}

// Tick updates all windows.
func (m *Manager) Tick(now time.Time) {
	visuals, next := m.src()
	m.mu.Lock()
	defer m.mu.Unlock()
	byOut := map[string][]core.VisualState{}
	for _, v := range visuals {
		byOut[v.OutputID] = append(byOut[v.OutputID], v)
	}
	nextOf := map[string]*core.VisualState{}
	for i := range next {
		if nextOf[next[i].OutputID] == nil {
			nextOf[next[i].OutputID] = &next[i]
		}
	}
	for id, b := range m.drops {
		byOut[id] = append(byOut[id], b)
	}
	for id, o := range m.outs {
		src := id // visuals are given on the originals
		if orig := m.mirrors[id]; orig != "" {
			src = orig
		}
		m.tickOutput(id, o, byOut[src], now)
		if o.cue == "" && o.phase == phaseIdle {
			m.preload(o, nextOf[src])
		}
		m.showViewLocked(o)
	}
}

func (m *Manager) tickOutput(id string, o *output, vis []core.VisualState, now time.Time) {
	if !o.identUntil.IsZero() && now.After(o.identUntil) {
		o.identUntil = time.Time{}
		if o.r != nil {
			o.r.Marquee("", 0)
		}
	}
	var want *core.VisualState
	var cur *core.VisualState
	for i := range vis {
		v := &vis[i]
		if v.CueID == o.cue {
			cur = v
		}
		// A cue that is stopping does not go back on air if it is not already there.
		if v.Stopping && v.CueID != o.cue {
			continue
		}
		if want == nil || v.Seq > want.Seq {
			want = v
		}
	}

	switch {
	case want == nil:
		// No cue: ended or hard-stopped. Back to the background.
		m.unload(id, o)
		return
	case o.phase == phaseOut:
		o.next = *want
		x := ramp(now, o.t0, o.dur)
		m.setBright(o, o.from*(1-x)*envOf(cur, 1))
		if x >= 1 {
			m.load(id, o, *want, now)
			o.phase, o.t0, o.from = phaseIn, now, 0
			m.setBright(o, 0)
		}
		return
	case want.CueID != o.cue:
		half := time.Duration(want.FadeIn / 2 * float64(time.Second))
		if o.cue != "" && cur != nil && half > 0 && o.bright > 0 {
			o.phase, o.t0, o.dur, o.from, o.next = phaseOut, now, half, o.bright, *want
			return
		}
		m.load(id, o, *want, now)
		o.phase = phaseShowing
		if o.cue != "" && half > 0 { // there was a visual already at black: it rises in the second half
			o.phase, o.t0, o.dur = phaseIn, now, half
		}
	}

	// Slideshow (M11f-1): the image change goes through black, half the
	// crossfade going down and half going up.
	slide := 1.0
	switch {
	case want.Kind == show.VisualSlideshow && o.r2 != nil:
		m.slideTwo(o, want)
	case want.Kind == show.VisualSlideshow:
		file := want.File
		if want.NextFile != "" && want.Cross > 0 {
			if want.Cross < 0.5 {
				slide = 1 - 2*want.Cross
			} else {
				file, slide = want.NextFile, 2*want.Cross-1
			}
		}
		if file != o.file {
			m.swapImage(o, file)
		}
	}

	// Visual on air: brightness = envelope × cue brightness;
	// the framing follows the edits from the inspector.
	lvl := want.Brightness * slide
	b := want.Envelope * lvl
	if o.phase == phaseIn {
		if x := ramp(now, o.t0, o.dur); x < 1 {
			b = x * lvl // the entry ramp is in control until it ends
		} else {
			o.phase = phaseShowing
		}
	}
	m.setBright(o, b)
	m.placeLocked(o, want.Framing, false)
	if o.r != nil && want.Paused != o.paused {
		o.r.SetPause(want.Paused)
		o.vSeen, o.vLast = false, -1 // on resume the estimate restarts
		o.nextCheck = now.Add(syncEvery)
	}
	o.paused = want.Paused
	if o.video && !o.paused && o.phase != phaseOut {
		m.sync(o, want.FilePos, now)
	}
}

// videoPos estimates the video position (ms): the last value read plus the
// time elapsed since it changed.
func (o *output) videoPos(now time.Time) (float64, bool) {
	t := o.r.Time()
	if t < 0 {
		return 0, false
	}
	if t != o.vLast {
		// The first value after a load is the starting one, not an
		// update: only a change from a known value counts.
		o.vSeen = o.vSeen || o.vLast >= 0
		o.vLast, o.vAt = t, now
	}
	if !o.vSeen {
		return 0, false
	}
	return float64(t) + float64(now.Sub(o.vAt))/float64(time.Millisecond)*o.rate, true
}

// sync compares the video position with the audio one (filePos,
// seconds in the file) and corrects it: rate ±2 % for small offsets, jump
// for large ones.
func (m *Manager) sync(o *output, filePos float64, now time.Time) {
	if o.r == nil {
		return
	}
	pos, ok := o.videoPos(now) // update the estimate at every tick
	if !ok || now.Before(o.nextCheck) {
		return
	}
	o.nextCheck = now.Add(syncEvery)
	audio := max(filePos-m.latencyS(), 0) * 1000
	diff := pos - audio // > 0: the video is ahead
	rate := o.rate
	if m.syncLog {
		slog.Info("sync", "cue", o.cue, "audio_ms", int(audio), "video_ms", int(pos), "scarto_ms", int(diff), "velocità", rate)
	}
	switch {
	case math.Abs(diff) > syncSeek && now.Before(o.seekAfter):
		// The previous jump was not enough: another one now would freeze
		// the video again (it restarts from the keyframe). Correct with
		// the rate until the wait is over.
		rate = 1 - math.Copysign(syncRate, diff)
	case math.Abs(diff) > syncSeek:
		o.r.SetTime(int64(audio + seekLead))
		o.vLast, o.vSeen = int64(audio+seekLead), false
		o.nextCheck = now.Add(syncEvery + 200*time.Millisecond)
		rate = 1
		o.backoff = min(max(2*o.backoff, seekBackoffMin), seekBackoffMax)
		o.seekAfter = now.Add(o.backoff)
		if o.backoff == seekBackoffMax && !o.lagWarned {
			o.lagWarned = true
			slog.Warn("video fuori sincronia: il decoder non tiene il passo", "cue", o.cue, "scarto_ms", int(diff))
		}
	case math.Abs(diff) > syncOK:
		rate = 1 - math.Copysign(syncRate, diff)
	case math.Abs(diff) < syncSettled || (rate-1)*diff > 0: // back in range (or overshot)
		rate = 1
	}
	if math.Abs(diff) <= syncOK {
		o.backoff, o.seekAfter = 0, time.Time{}
	}
	if rate != o.rate {
		o.r.SetRate(float32(rate))
		o.rate = rate
	}
}

// preload preloads the video of the next cue on a free window and
// stops it at the start point, at black (see specs/08-video.md#synchronization).
func (m *Manager) preload(o *output, v *core.VisualState) {
	if o.r == nil || o.background || v == nil {
		m.dropPreload(o)
		return
	}
	if o.pre != v.CueID || o.preFile != v.File {
		if err := o.r.Load(v.File, false, v.FilePos, false); err != nil {
			slog.Error("pre-caricamento", "file", v.File, "err", err)
			m.dropPreload(o)
			return
		}
		m.placeLocked(o, v.Framing, false)
		o.r.SetFit(v.Fit, o.w, o.h)
		m.applyBright(o, 0)
		o.bright = 0
		if err := o.r.Play(); err != nil {
			m.dropPreload(o)
			return
		}
		o.pre, o.preFile, o.prePaused, o.fit = v.CueID, v.File, false, v.Fit
		return
	}
	if !o.prePaused && o.r.Playing() {
		o.r.SetPause(true)
		o.r.SetTime(int64(v.FilePos * 1000))
		o.prePaused = true
	}
}

// dropPreload removes the preloaded video.
func (m *Manager) dropPreload(o *output) {
	if o.pre == "" {
		return
	}
	o.pre, o.preFile, o.prePaused = "", "", false
	if o.r != nil && o.cue == "" {
		o.r.Stop()
	}
}

func envOf(v *core.VisualState, def float64) float64 {
	if v == nil {
		return def
	}
	return v.Envelope
}

func ramp(now, t0 time.Time, d time.Duration) float64 {
	if d <= 0 {
		return 1
	}
	return math.Min(float64(now.Sub(t0))/float64(d), 1)
}

func (m *Manager) setBright(o *output, b float64) {
	b = math.Min(math.Max(b, 0), 1)
	if math.Abs(b-o.bright) > 0.002 {
		m.applyBright(o, b)
	}
	o.bright = b
}

// applyBright takes the visual to brightness b: with the opacity of the view
// over black where available (macOS, exact for any content), otherwise with
// the renderer's filter. With the two players of a slideshow b is split between
// the two images according to the crossfade.
func (m *Manager) applyBright(o *output, b float64) {
	switch {
	case o.view != nil && o.view.Fades():
		var w [2]float64 // weight of each view over black
		if o.two {
			w[o.cur], w[1-o.cur] = b*(1-o.sx), b*o.sx
		} else {
			w[0] = b
		}
		a := slideAlphas(w)
		if a[0] != o.alpha[0] || o.bright < 0 {
			o.view.SetOpacity(a[0])
		}
		if o.r2 != nil && (a[1] != o.alpha[1] || o.bright < 0) {
			o.view.SetOpacity2(a[1])
		}
		o.alpha = a
	case o.r != nil:
		o.r.SetBrightness(float32(b))
	}
}

// slideAlphas turns the weights of the two images (how much each
// must contribute over black, sum ≤ 1) into the opacities of the two views, with the
// second above the first: a1 = w1 and a0·(1−a1) = w0. This way the sum is exact
// even with the envelope or brightness below 100 %.
func slideAlphas(w [2]float64) [2]float64 {
	a1 := min(max(w[1], 0), 1)
	a0 := 0.0
	if a1 < 1 {
		a0 = min(max(w[0]/(1-a1), 0), 1)
	}
	return [2]float64{a0, a1}
}

// slideTwo prepares the two players for the slideshow on air: the current
// image in one, the next (preloaded, invisible until the crossfade
// starts) in the other. applyBright splits the brightness.
func (m *Manager) slideTwo(o *output, v *core.VisualState) {
	files := [2]string{o.file, o.file2}
	cur := slices.Index(files[:], v.File)
	if cur < 0 { // first image, or after a jump
		cur = 0
		if v.NextFile != "" && files[0] == v.NextFile {
			cur = 1
		}
		m.loadSlot(o, cur, v.File)
	}
	if v.NextFile != "" && files[1-cur] != v.NextFile {
		m.loadSlot(o, 1-cur, v.NextFile)
	}
	sx := 0.0
	if v.NextFile != "" {
		sx = v.Cross
	}
	if !o.two || cur != o.cur || math.Abs(sx-o.sx) > 0.002 {
		o.bright = -1 // the split changed: reapply
	}
	o.two, o.cur, o.sx = true, cur, sx
}

// loadSlot loads an image into player i (0 = r, 1 = r2), invisible
// until applyBright gives it a weight.
func (m *Manager) loadSlot(o *output, i int, file string) {
	r := o.r
	if i == 1 {
		r = o.r2
	}
	if i == 0 {
		o.file = file
	} else {
		o.file2 = file
	}
	o.bright = -1
	if r == nil {
		return
	}
	if err := r.Load(file, true, 0, false); err != nil {
		slog.Error("slideshow", "file", file, "err", err)
		return
	}
	r.SetFit(o.fit, o.w, o.h)
	if err := r.Play(); err != nil {
		slog.Error("slideshow", "file", file, "err", err)
	}
}

// dropTwo leaves two-player mode: the second stops and its
// view goes back to transparent.
func (m *Manager) dropTwo(o *output) {
	if !o.two && o.file2 == "" {
		return
	}
	o.two, o.cur, o.sx = false, 0, 0
	if o.r2 != nil && o.file2 != "" {
		o.r2.Stop()
	}
	o.file2 = ""
	if o.view != nil && o.r2 != nil {
		o.view.SetOpacity2(0)
	}
	o.alpha[1] = 0
}

func (m *Manager) load(id string, o *output, v core.VisualState, now time.Time) {
	m.dropTwo(o)
	preloaded := o.pre == v.CueID && o.preFile == v.File && o.prePaused
	o.pre, o.preFile, o.prePaused = "", "", false
	o.cue, o.file, o.fit, o.paused = v.CueID, v.File, v.Fit, false
	isVideo := v.Kind == show.VisualVideo
	o.video = isVideo && !v.Backdrop // the background does not follow the audio
	o.bright = -1                    // force the setting
	o.vSeen, o.vLast, o.nextCheck = false, -1, now.Add(syncEvery)
	o.backoff, o.seekAfter, o.lagWarned = 0, time.Time{}, false
	if v.Backdrop {
		m.setAirLocked(id, "")
	} else {
		m.setAirLocked(id, v.CueID)
	}
	m.placeLocked(o, v.Framing, false)
	if o.r == nil {
		return
	}
	if o.rate != 1 {
		o.r.SetRate(1)
		o.rate = 1
	}
	if m.syncLog {
		slog.Info("sync: in onda", "cue", v.CueID, "pre-caricato", preloaded, "pos", v.FilePos)
	}
	bright := math.Max(v.Envelope*v.Brightness, 0)
	if preloaded { // just unpause it
		o.r.SetFit(v.Fit, o.w, o.h)
		m.applyBright(o, bright)
		o.bright = bright
		o.r.SetPause(false)
		return
	}
	start := 0.0
	if o.video {
		// Close to the start we begin from 0 without a jump: on some formats
		// (MPEG-TS) the jump skips past the first keyframe and the video
		// stays black until the next one. Sync makes up the delay.
		if s := max(v.FilePos-m.latencyS(), 0) + startLead; s >= minStartSeek {
			start = s
		}
	}
	if err := o.r.Load(v.File, !isVideo, start, v.Backdrop && isVideo); err != nil {
		slog.Error("visivo", "file", v.File, "err", err)
		return
	}
	o.r.SetFit(v.Fit, o.w, o.h)
	m.applyBright(o, bright)
	o.bright = bright
	if err := o.r.Play(); err != nil {
		slog.Error("visivo", "file", v.File, "err", err)
	}
}

// swapImage changes the image of a slideshow on air, without touching the phase and
// state of the cue; the tick resets the brightness.
func (m *Manager) swapImage(o *output, file string) {
	o.file = file
	o.bright = -1 // force the setting
	if o.r == nil {
		return
	}
	if err := o.r.Load(file, true, 0, false); err != nil {
		slog.Error("slideshow", "file", file, "err", err)
		return
	}
	o.r.SetFit(o.fit, o.w, o.h)
	m.applyBright(o, 0)
	if err := o.r.Play(); err != nil {
		slog.Error("slideshow", "file", file, "err", err)
	}
}

func (m *Manager) unload(id string, o *output) {
	if o.cue == "" && o.phase == phaseIdle {
		return
	}
	m.dropTwo(o)
	if o.r != nil {
		o.r.Stop()
		if o.rate != 1 {
			o.r.SetRate(1)
		}
	}
	o.cue, o.phase, o.bright, o.paused, o.video, o.rate = "", phaseIdle, 0, false, false, 1
	m.setAirLocked(id, "")
}

// Debug describes the state of the windows (development diagnostics): for each
// connected window, cue on air, phase and brightness, and the renderer.
func (m *Manager) Debug(f func(id, cue string, phase int, bright float64, r Renderer)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, o := range m.outs {
		f(id, o.cue, int(o.phase), o.bright, o.r)
	}
}

// Tools returns the tools for the core's video cues (audio
// extraction and duration) based on libVLC.
func Tools(lib *vlc.Lib) core.VideoTools {
	return core.VideoTools{
		Extract: func(src, dst string, progress func(float64)) (float64, bool, error) {
			in, err := lib.ExtractAudio(context.Background(), src, dst, progress)
			if errors.Is(err, vlc.ErrNoAudio) {
				return in.Duration, false, nil
			}
			return in.Duration, err == nil, err
		},
		Probe: func(path string) (float64, error) {
			in, err := lib.Probe(context.Background(), path)
			return in.Duration, err
		},
	}
}
