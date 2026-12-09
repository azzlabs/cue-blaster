package core

import (
	"fmt"

	"github.com/azzlabs/cue-blaster/internal/dsp"
	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// CueStatus è lo stato di preparazione di una cue (non salvato nel file).
type CueStatus int

// Stati di preparazione.
const (
	StatusUnknown   CueStatus = iota
	StatusPreparing           // in preparazione (preroll in decodifica)
	StatusReady               // pronta a partire subito
	StatusMissing             // file non trovato
	StatusError               // file non decodificabile
)

// ActiveCue è una cue in riproduzione, per la UI.
type ActiveCue struct {
	CueID        string
	CollectionID string
	Collection   string
	Number       string
	Name         string
	Position     float64
	Length       float64
	State        engine.VoiceState
	Peak         float64
	Loop         bool
}

const prepWorkers = 3

type clipEntry struct {
	key    string
	clip   *engine.Clip
	status CueStatus
	err    error
}

type prepJob struct {
	cueID, key, path string
	start, end       float64
	gen              int
	mixer            Mixer
}

// player collega cue e voci del motore. Tutti i metodi *Locked vanno chiamati
// con c.mu bloccato.
type player struct {
	c         *Core
	mixer     Mixer
	gen       int
	stopWatch chan struct{}

	clips    map[string]*clipEntry
	cueVoice map[string]engine.VoiceID
	voiceCue map[engine.VoiceID]string
	stopping map[string]bool

	jobs chan prepJob
	quit chan struct{}
}

func newPlayer(c *Core) *player {
	p := &player{
		c:        c,
		clips:    map[string]*clipEntry{},
		cueVoice: map[string]engine.VoiceID{},
		voiceCue: map[engine.VoiceID]string{},
		stopping: map[string]bool{},
		jobs:     make(chan prepJob, 4096),
		quit:     make(chan struct{}),
	}
	for range prepWorkers {
		go p.worker()
	}
	return p
}

func (p *player) close() {
	select {
	case <-p.quit:
	default:
		close(p.quit)
	}
	p.c.mu.Lock()
	if p.stopWatch != nil {
		close(p.stopWatch)
		p.stopWatch = nil
	}
	p.c.mu.Unlock()
}

// SetMixer collega il nucleo a un (nuovo) motore: le clip vanno rifatte alla
// nuova frequenza e le voci del motore precedente non esistono più.
func (c *Core) SetMixer(m Mixer) {
	c.mu.Lock()
	p := c.play
	p.gen++
	p.mixer = m
	if p.stopWatch != nil {
		close(p.stopWatch)
	}
	p.stopWatch = make(chan struct{})
	go p.watch(m, p.stopWatch)
	clear(p.cueVoice)
	clear(p.voiceCue)
	clear(p.stopping)
	clear(p.clips)
	p.prepareAllLocked()
	c.mu.Unlock()
	c.emit(Event{Kind: EvPlayback})
	c.emit(Event{Kind: EvCueStatus})
}

// resetLocked prepara le cue di uno show appena caricato.
func (p *player) resetLocked() {
	clear(p.clips)
	p.prepareAllLocked()
}

func (p *player) prepareAllLocked() {
	for _, col := range p.c.show.Collections {
		for _, q := range col.Cues {
			p.prepareLocked(q)
		}
	}
}

func clipKey(q *show.Cue) string {
	return fmt.Sprintf("%s|%g|%g", *q.AudioFile, q.Start, q.EndSeconds())
}

// prepareLocked mette in coda la preparazione della clip di una cue.
func (p *player) prepareLocked(q *show.Cue) {
	if q.AudioFile == nil || *q.AudioFile == "" {
		return
	}
	key := clipKey(q)
	if e := p.clips[q.ID]; e != nil && e.key == key && (e.status == StatusReady || e.status == StatusPreparing) {
		return
	}
	if _, _, ok := fileStamp(*q.AudioFile); !ok {
		p.clips[q.ID] = &clipEntry{key: key, status: StatusMissing, err: ErrMissingFile}
		return
	}
	p.clips[q.ID] = &clipEntry{key: key, status: StatusPreparing}
	if p.mixer == nil {
		return // verrà preparata da SetMixer
	}
	job := prepJob{cueID: q.ID, key: key, path: *q.AudioFile, start: q.Start, end: q.EndSeconds(), gen: p.gen, mixer: p.mixer}
	select {
	case p.jobs <- job:
	default:
		p.clips[q.ID].status = StatusUnknown // coda piena: si prepara all'avvio
	}
}

func (p *player) worker() {
	for {
		select {
		case <-p.quit:
			return
		case j := <-p.jobs:
			clip, err := j.mixer.PrepareFile(j.path, j.start, j.end)
			p.c.mu.Lock()
			e := p.clips[j.cueID]
			if e == nil || e.key != j.key || j.gen != p.gen {
				p.c.mu.Unlock()
				continue
			}
			p.storeClipLocked(j.cueID, e, clip, err)
			p.c.mu.Unlock()
			p.c.emit(Event{Kind: EvCueStatus})
		}
	}
}

func (p *player) storeClipLocked(cueID string, e *clipEntry, clip *engine.Clip, err error) {
	if err != nil {
		e.status, e.err, e.clip = StatusError, err, nil
		return
	}
	e.status, e.err, e.clip = StatusReady, nil, clip
	p.updateAnalysisLocked(cueID, clip)
}

// updateAnalysisLocked aggiorna la cache dei dati del file nella cue.
func (p *player) updateAnalysisLocked(cueID string, clip *engine.Clip) {
	q, _, _ := p.c.show.FindCue(cueID)
	if q == nil || q.AudioFile == nil || clip == nil {
		return
	}
	size, mtime, ok := fileStamp(*q.AudioFile)
	if !ok {
		return
	}
	info := clip.Info()
	a := q.Analysis
	if a == nil || a.FileSize != size || a.FileMtime != mtime {
		a = &show.Analysis{FileSize: size, FileMtime: mtime} // file cambiato: misure vecchie
	}
	a.Duration, a.SampleRate, a.Channels = info.Duration(), info.SampleRate, info.Channels
	q.Analysis = a
}

func (p *player) forgetLocked(cueID string) { delete(p.clips, cueID) }

// ---------------------------------------------------------------- comandi

func (p *player) toggleLocked(cueID string) error {
	if _, ok := p.cueVoice[cueID]; ok {
		if p.stopping[cueID] {
			p.cutCueLocked(cueID)
		} else {
			p.stopCueLocked(cueID)
		}
		return nil
	}
	return p.startLocked(cueID)
}

func (p *player) startLocked(cueID string) error {
	q, _, _ := p.c.show.FindCue(cueID)
	if q == nil {
		return ErrNotFound
	}
	if p.mixer == nil {
		return ErrNoAudio
	}
	if q.AudioFile == nil || *q.AudioFile == "" {
		return fmt.Errorf("la cue %q non ha un file audio", q.Name)
	}
	if _, _, ok := fileStamp(*q.AudioFile); !ok {
		p.clips[cueID] = &clipEntry{key: clipKey(q), status: StatusMissing, err: ErrMissingFile}
		p.c.emit(Event{Kind: EvCueStatus})
		return fmt.Errorf("%w: %s", ErrMissingFile, *q.AudioFile)
	}

	e := p.clips[cueID]
	if e == nil || e.key != clipKey(q) || e.status != StatusReady {
		// Non ancora pronta: si prepara adesso (qualche decina di ms).
		e = &clipEntry{key: clipKey(q)}
		p.clips[cueID] = e
		clip, err := p.mixer.PrepareFile(*q.AudioFile, q.Start, q.EndSeconds())
		p.storeClipLocked(cueID, e, clip, err)
		p.c.emit(Event{Kind: EvCueStatus})
		if err != nil {
			return err
		}
	}

	curve, _ := dsp.ParseCurve(q.FadeCurve)
	vid, err := p.mixer.Start(e.clip, engine.VoiceParams{
		GainDB:       q.GainDB(),
		FadeIn:       q.FadeIn,
		FadeOut:      q.FadeOut,
		FadeOutAtEnd: q.FadeOutAtEnd,
		Curve:        curve,
		Loop:         q.Loop,
	})
	if err != nil {
		return err
	}
	p.cueVoice[cueID] = vid
	p.voiceCue[vid] = cueID
	delete(p.stopping, cueID)
	p.c.emit(Event{Kind: EvPlayback})
	return nil
}

func (p *player) stopCueLocked(cueID string) {
	if vid, ok := p.cueVoice[cueID]; ok {
		p.mixer.Stop(vid, -1)
		p.stopping[cueID] = true
		p.c.emit(Event{Kind: EvPlayback})
	}
}

func (p *player) cutCueLocked(cueID string) {
	if vid, ok := p.cueVoice[cueID]; ok {
		p.mixer.Cut(vid)
		p.stopping[cueID] = true
		p.c.emit(Event{Kind: EvPlayback})
	}
}

func (p *player) stopAllLocked(cut bool) {
	if p.mixer == nil {
		return
	}
	if cut {
		p.mixer.CutAll()
	} else {
		p.mixer.StopAll(p.c.show.Settings.PanicFade)
	}
	for id := range p.cueVoice {
		p.stopping[id] = true
	}
	p.c.emit(Event{Kind: EvPlayback})
}

// ---------------------------------------------------------------- eventi del motore

func (p *player) watch(m Mixer, stop chan struct{}) {
	events := m.Events()
	for {
		select {
		case <-stop:
			return
		case ev := <-events:
			p.c.mu.Lock()
			if p.mixer != m {
				p.c.mu.Unlock()
				return
			}
			var warn string
			if ev.Kind == engine.EventEnded {
				if cueID, ok := p.voiceCue[ev.Voice]; ok {
					delete(p.voiceCue, ev.Voice)
					if p.cueVoice[cueID] == ev.Voice {
						delete(p.cueVoice, cueID)
						delete(p.stopping, cueID)
					}
					if ev.Reason == engine.EndError || ev.Reason == engine.EndRejected {
						name := cueID
						if q, _, _ := p.c.show.FindCue(cueID); q != nil {
							name = q.Name
						}
						warn = fmt.Sprintf("%s: %v", name, ev.Err)
					}
				}
			}
			p.c.mu.Unlock()
			p.c.emit(Event{Kind: EvPlayback})
			if warn != "" {
				p.c.emit(Event{Kind: EvWarning, Message: warn})
			}
		}
	}
}

// ---------------------------------------------------------------- viste

func (p *player) live() []ActiveCue {
	if p.mixer == nil {
		return nil
	}
	voices := p.mixer.Voices()
	out := make([]ActiveCue, 0, len(voices))
	for _, v := range voices {
		cueID, ok := p.voiceCue[v.ID]
		if !ok {
			continue
		}
		q, col, _ := p.c.show.FindCue(cueID)
		if q == nil {
			continue
		}
		state := v.State
		if p.stopping[cueID] && state == engine.StatePlaying {
			state = engine.StateFadingOut
		}
		out = append(out, ActiveCue{
			CueID: cueID, CollectionID: col.ID, Collection: col.Name,
			Number: q.Number, Name: q.Name,
			Position: v.Position, Length: v.Length, State: state, Peak: v.Peak, Loop: q.Loop,
		})
	}
	return out
}

func (p *player) statusCopy() map[string]CueStatus {
	out := make(map[string]CueStatus, len(p.clips))
	for id, e := range p.clips {
		out[id] = e.status
	}
	return out
}

func (p *player) activeCopy() map[string]bool {
	out := make(map[string]bool, len(p.cueVoice))
	for id := range p.cueVoice {
		out[id] = true
	}
	return out
}
