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
	Position     float64 // secondi dall'inizio della voce
	Length       float64
	FilePos      float64 // posizione nel file (secondi)
	State        engine.VoiceState
	Peak         float64
	Reduction    float64 // riduzione del compressore (dB) dall'ultima lettura; 0 senza compressore
	Compressor   bool    // la cue ha un compressore acceso
	Loop         bool
}

const prepWorkers = 3

type clipEntry struct {
	key    string
	clip   *engine.Clip
	status CueStatus
	err    error
	// visualMissing: il file del visivo non si trova (la cue resta
	// avviabile se ha l'audio, ma è segnalata come mancante).
	visualMissing bool
}

type prepJob struct {
	cueID, key, path string
	start, end       float64
	silence          float64 // path == "": traccia silenziosa di questa durata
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
	offset   map[engine.VoiceID]float64 // secondi del file all'inizio della clip della voce
	stopping map[string]bool
	follows  map[engine.VoiceID]bool // voci concatenate che non hanno ancora avviato la successiva

	visualSeq map[string]uint64 // cue visive attive → ordine di avvio
	seq       uint64

	waves *waveforms
	loud  *analyzer

	jobs chan prepJob
	quit chan struct{}
}

func newPlayer(c *Core) *player {
	p := &player{
		c:         c,
		clips:     map[string]*clipEntry{},
		cueVoice:  map[string]engine.VoiceID{},
		voiceCue:  map[engine.VoiceID]string{},
		offset:    map[engine.VoiceID]float64{},
		stopping:  map[string]bool{},
		follows:   map[engine.VoiceID]bool{},
		visualSeq: map[string]uint64{},
		jobs:      make(chan prepJob, 4096),
		quit:      make(chan struct{}),
	}
	for range prepWorkers {
		go p.worker()
	}
	p.waves = newWaveforms(c, p.quit)
	p.loud = newAnalyzer(c, p.quit)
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
	clear(p.offset)
	clear(p.stopping)
	clear(p.follows)
	clear(p.visualSeq)
	clear(p.clips)
	p.prepareAllLocked()
	c.mu.Unlock()
	c.emit(Event{Kind: EvPlayback})
	c.emit(Event{Kind: EvCueStatus})
}

// resetLocked prepara le cue di uno show appena caricato.
func (p *player) resetLocked() {
	clear(p.clips)
	p.loud.resetLocked()
	p.prepareAllLocked()
}

func (p *player) prepareAllLocked() {
	for _, col := range p.c.show.Collections {
		for _, q := range col.Cues {
			p.prepareLocked(q)
		}
	}
}

// track descrive la traccia audio di una cue: un file, oppure (immagini
// senza audio) un silenzio della durata dell'immagine.
type track struct {
	path    string
	silence float64
}

func trackOf(q *show.Cue) (track, bool) {
	switch {
	case q.HasAudioFile():
		return track{path: *q.AudioFile}, true
	case q.ImageOnly():
		d := imageForever
		if q.Visual.ImageDuration != nil {
			d = *q.Visual.ImageDuration
		}
		return track{silence: d}, true
	}
	return track{}, false
}

func clipKey(q *show.Cue) string {
	t, _ := trackOf(q)
	visual := ""
	if q.Visual != nil {
		visual = q.Visual.File
	}
	return fmt.Sprintf("%s|%g|%g|%g|%s", t.path, t.silence, q.Start, q.EndSeconds(), visual)
}

func (p *player) prepareClip(m Mixer, t track, start, end float64) (*engine.Clip, error) {
	if t.path == "" {
		return m.PrepareSilence(t.silence)
	}
	return m.PrepareFile(t.path, start, end)
}

// visualMissing dice se il visivo della cue non si trova.
func visualMissing(q *show.Cue) bool {
	if q.Visual == nil {
		return false
	}
	_, _, ok := fileStamp(q.Visual.File)
	return !ok
}

// prepareLocked mette in coda la preparazione della clip di una cue.
func (p *player) prepareLocked(q *show.Cue) {
	t, ok := trackOf(q)
	if !ok {
		return
	}
	key := clipKey(q)
	if e := p.clips[q.ID]; e != nil && e.key == key && (e.status == StatusReady || e.status == StatusPreparing) {
		return
	}
	vmiss := visualMissing(q)
	if t.path != "" {
		if _, _, ok := fileStamp(t.path); !ok {
			p.clips[q.ID] = &clipEntry{key: key, status: StatusMissing, err: ErrMissingFile, visualMissing: vmiss}
			return
		}
	} else if vmiss { // immagine senza audio: senza file non c'è niente da mostrare
		p.clips[q.ID] = &clipEntry{key: key, status: StatusMissing, err: ErrMissingFile, visualMissing: true}
		return
	}
	p.clips[q.ID] = &clipEntry{key: key, status: StatusPreparing, visualMissing: vmiss}
	if p.mixer == nil {
		return // verrà preparata da SetMixer
	}
	job := prepJob{cueID: q.ID, key: key, path: t.path, silence: t.silence, start: q.Start, end: q.EndSeconds(),
		gen: p.gen, mixer: p.mixer}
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
			clip, err := p.prepareClip(j.mixer, track{path: j.path, silence: j.silence}, j.start, j.end)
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
	if q, _, _ := p.c.show.FindCue(cueID); q != nil {
		p.waves.requestLocked(q)
	}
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
	t, ok := trackOf(q)
	if !ok {
		return fmt.Errorf("la cue %q non ha né audio né immagine", q.Name)
	}
	vmiss := visualMissing(q)
	missing := ""
	switch {
	case t.path != "":
		if _, _, ok := fileStamp(t.path); !ok {
			missing = t.path
		}
	case vmiss:
		missing = q.Visual.File
	}
	if missing != "" {
		p.clips[cueID] = &clipEntry{key: clipKey(q), status: StatusMissing, err: ErrMissingFile, visualMissing: vmiss}
		p.c.emit(Event{Kind: EvCueStatus})
		return fmt.Errorf("%w: %s", ErrMissingFile, missing)
	}

	e := p.clips[cueID]
	if e == nil || e.key != clipKey(q) || e.status != StatusReady {
		// Non ancora pronta: si prepara adesso (qualche decina di ms).
		e = &clipEntry{key: clipKey(q), visualMissing: vmiss}
		p.clips[cueID] = e
		clip, err := p.prepareClip(p.mixer, t, q.Start, q.EndSeconds())
		p.storeClipLocked(cueID, e, clip, err)
		p.c.emit(Event{Kind: EvCueStatus})
		if err != nil {
			return err
		}
	}

	params := voiceParams(q)
	if t.path == "" {
		params.Loop = false // il silenzio di un'immagine dura quanto l'immagine
	}
	params.Marks = followMarks(q, e.clip, p.mixer.SampleRate())
	vid, err := p.playLocked(q, e.clip, q.Start, params)
	if err != nil {
		return err
	}
	if q.Follow == show.FollowAfter {
		p.follows[vid] = true
	}
	if q.Visual != nil {
		p.startVisualLocked(q)
		if vmiss {
			p.c.emit(Event{Kind: EvWarning, Message: fmt.Sprintf("%s: immagine non trovata (%s)", q.Name, q.Visual.File)})
		}
	}
	return nil
}

func voiceParams(q *show.Cue) engine.VoiceParams {
	curve, _ := dsp.ParseCurve(q.FadeCurve)
	return engine.VoiceParams{
		GainDB:       q.GainDB(),
		FadeIn:       q.FadeIn,
		FadeOut:      q.FadeOut,
		FadeOutAtEnd: q.FadeOutAtEnd,
		Curve:        curve,
		Loop:         q.Loop,
		Compressor:   compParams(q),
	}
}

// playLocked avvia una voce per la cue. offset è il punto del file da cui
// parte la clip.
func (p *player) playLocked(q *show.Cue, clip *engine.Clip, offset float64, params engine.VoiceParams) (engine.VoiceID, error) {
	vid, err := p.mixer.Start(clip, params)
	if err != nil {
		return 0, err
	}
	p.cueVoice[q.ID] = vid
	p.voiceCue[vid] = q.ID
	p.offset[vid] = offset
	delete(p.stopping, q.ID)
	p.c.emit(Event{Kind: EvPlayback})
	return vid, nil
}

func (p *player) stopCueLocked(cueID string) {
	if vid, ok := p.cueVoice[cueID]; ok {
		p.mixer.Stop(vid, -1)
		delete(p.follows, vid) // uno stop manuale annulla la concatenazione
		p.stopping[cueID] = true
		p.c.emit(Event{Kind: EvPlayback})
	}
}

func (p *player) cutCueLocked(cueID string) {
	if vid, ok := p.cueVoice[cueID]; ok {
		p.mixer.Cut(vid)
		delete(p.follows, vid)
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
	clear(p.follows) // il panico annulla sempre la concatenazione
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
			if ev.Kind == engine.EventMark {
				warn = p.followLocked(ev.Voice)
			}
			if ev.Kind == engine.EventEnded {
				if ev.Reason == engine.EndNatural {
					warn = p.followLocked(ev.Voice)
				}
				delete(p.follows, ev.Voice)
				if cueID, ok := p.voiceCue[ev.Voice]; ok {
					delete(p.voiceCue, ev.Voice)
					delete(p.offset, ev.Voice)
					if p.cueVoice[cueID] == ev.Voice {
						delete(p.cueVoice, cueID)
						delete(p.stopping, cueID)
						delete(p.visualSeq, cueID)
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
		if !ok || p.cueVoice[cueID] != v.ID { // voce vecchia di una cue riavviata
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
		length := v.Length
		if q.ImageOnly() && q.Visual.ImageDuration == nil {
			length = 0 // finché non viene fermata
		}
		out = append(out, ActiveCue{
			CueID: cueID, CollectionID: col.ID, Collection: col.Name,
			Number: q.Number, Name: q.Name,
			Position: v.Position, Length: length, FilePos: p.offset[v.ID] + v.Position,
			State: state, Peak: v.Peak, Reduction: v.Reduction, Compressor: compActive(q), Loop: q.Loop,
		})
	}
	return out
}

func (p *player) statusCopy() map[string]CueStatus {
	out := make(map[string]CueStatus, len(p.clips))
	for id, e := range p.clips {
		out[id] = e.status
		if e.visualMissing {
			out[id] = StatusMissing
		}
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
