package core

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/azzlabs/cue-blaster/internal/dsp"
	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/mediacache"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// CueStatus è lo stato di preparazione di una cue (non salvato nel file).
type CueStatus int

// Stati di preparazione.
const (
	StatusUnknown     CueStatus = iota
	StatusPreparing             // in preparazione (preroll in decodifica)
	StatusReady                 // pronta a partire subito
	StatusMissing               // file non trovato
	StatusError                 // file non decodificabile
	StatusExtracting            // video: audio in estrazione (vedi Snapshot.Extracting)
	StatusUnavailable           // video: libVLC non disponibile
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
	Preview      bool // voce in cuffia (preascolto)
	Slideshow    bool // slideshow: avanti e indietro a mano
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
	// Lanci (vedi specs/04-cue-riproduzione.md#esclusività): un avvio da GO,
	// avvio diretto o controllo esterno più le cue che fa partire per
	// concatenazione. Le cue dello stesso lancio non si fermano tra loro.
	launch    uint64                    // lancio in corso (0 = nessuno)
	launchSeq uint64                    // ultimo lancio assegnato
	launches  map[string]uint64         // cue attive → loro lancio
	holds     map[string]engine.VoiceID // trigger "tieni premuto": voce partita alla pressione

	clips    map[string]*clipEntry
	damaged  map[string]damage // file danneggiati (vedi damaged.go)
	cueVoice map[string]engine.VoiceID
	voiceCue map[engine.VoiceID]string
	offset   map[engine.VoiceID]float64 // secondi del file all'inizio della clip della voce
	stopping map[string]bool
	follows  map[engine.VoiceID]bool // voci concatenate che non hanno ancora avviato la successiva

	visualSeq map[string]uint64 // cue visive attive → ordine di avvio
	seq       uint64
	// Slideshow (M11f): immagini lette all'avvio della voce, e numero di
	// immagini della cartella all'ultima lettura (per l'interfaccia).
	slides     map[string][]string
	slideCount map[string]int
	noteOffs   map[engine.VoiceID]pendingNoteOff // Note Off delle cue MIDI in sospeso
	slideShift map[string]float64                // spostamento dell'immagine a mano (con l'audio)
	slideFade  map[string]slideFade              // cambio a mano in corso
	now        func() time.Time                  // orologio delle dissolvenze a mano (finto nei test)

	cache  *mediacache.Cache
	tools  VideoTools
	videos map[string]*videoAudio // file video → audio estratto
	xsem   chan struct{}

	waves *waveforms
	loud  *analyzer

	jobs chan prepJob
	quit chan struct{}
}

func newPlayer(c *Core) *player {
	p := &player{
		c:          c,
		clips:      map[string]*clipEntry{},
		damaged:    map[string]damage{},
		cueVoice:   map[string]engine.VoiceID{},
		voiceCue:   map[engine.VoiceID]string{},
		offset:     map[engine.VoiceID]float64{},
		stopping:   map[string]bool{},
		follows:    map[engine.VoiceID]bool{},
		launches:   map[string]uint64{},
		holds:      map[string]engine.VoiceID{},
		visualSeq:  map[string]uint64{},
		slides:     map[string][]string{},
		slideCount: map[string]int{},
		slideShift: map[string]float64{},
		noteOffs:   map[engine.VoiceID]pendingNoteOff{},
		slideFade:  map[string]slideFade{},
		now:        time.Now,
		videos:     map[string]*videoAudio{},
		xsem:       make(chan struct{}, extractWorkers),
		jobs:       make(chan prepJob, 4096),
		quit:       make(chan struct{}),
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
	p.flushAllNoteOffsLocked() // le voci del motore precedente non finiranno con un evento
	clear(p.cueVoice)
	clear(p.voiceCue)
	clear(p.offset)
	clear(p.stopping)
	clear(p.follows)
	clear(p.visualSeq)
	clear(p.slides)
	clear(p.slideShift)
	clear(p.slideFade)
	clear(p.clips)
	p.prepareAllLocked()
	c.mu.Unlock()
	c.emit(Event{Kind: EvPlayback})
	c.emit(Event{Kind: EvCueStatus})
}

// resetLocked prepara le cue di uno show appena caricato.
func (p *player) resetLocked() {
	clear(p.clips)
	clear(p.damaged) // show nuovo o riaperto: si riprova
	clear(p.slideCount)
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

// track descrive la traccia audio di una cue: un file (audio o estratto da
// un video), oppure (immagini senza audio, video muti) un silenzio.
type track struct {
	path    string
	silence float64
}

// trackLocked restituisce la traccia della cue e se è disponibile
// (StatusReady) o perché no.
func (p *player) trackLocked(q *show.Cue) (track, CueStatus, error) {
	switch {
	case q.HasAudioFile():
		return track{path: *q.AudioFile}, StatusReady, nil
	case q.IsMIDI():
		return track{silence: midiTrackLength(q)}, StatusReady, nil
	case q.ImageOnly():
		d := imageForever
		if q.Visual.ImageDuration != nil {
			d = *q.Visual.ImageDuration
		}
		return track{silence: d}, StatusReady, nil
	case q.SlideshowOnly():
		slides, st, err := p.readSlidesLocked(q)
		if st != StatusReady {
			return track{}, st, err
		}
		d, ok := q.SlideshowDuration(len(slides))
		if !ok {
			d = imageForever
		}
		return track{silence: d}, StatusReady, nil
	case q.Kind() == show.KindVideo:
		return p.videoTrackLocked(q)
	}
	return track{}, StatusError, fmt.Errorf("la cue %q non ha né audio né visivo", q.Name)
}

func clipKey(q *show.Cue, t track) string {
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
	if q.Visual == nil || q.Kind() == show.KindVideo { // il video è la traccia: StatusMissing
		return false
	}
	return !visualExists(q.Visual)
}

// visualExists dice se il file del visivo (la cartella, per uno slideshow)
// esiste.
func visualExists(v *show.Visual) bool {
	if v.Kind == show.VisualSlideshow {
		info, err := os.Stat(v.File)
		return err == nil && info.IsDir()
	}
	_, _, ok := fileStamp(v.File)
	return ok
}

// readSlidesLocked legge le immagini della cartella di uno slideshow e ne
// aggiorna il conteggio: StatusMissing se la cartella non c'è, StatusError
// se non contiene immagini.
func (p *player) readSlidesLocked(q *show.Cue) ([]string, CueStatus, error) {
	slides, err := show.SlideshowImages(q.Visual.File)
	if err != nil {
		delete(p.slideCount, q.ID)
		return nil, StatusMissing, ErrMissingFile
	}
	p.slideCount[q.ID] = len(slides)
	if len(slides) == 0 {
		return nil, StatusError, ErrNoImages
	}
	return slides, StatusReady, nil
}

// RefreshSlides rilegge la cartella di uno slideshow (es. quando lo si
// seleziona), per mostrarne numero di immagini e durata aggiornati.
func (c *Core) RefreshSlides(cueID string) {
	c.mu.Lock()
	q, _, _ := c.show.FindCue(cueID)
	if q == nil || !q.IsSlideshow() {
		c.mu.Unlock()
		return
	}
	before, had := c.play.slideCount[cueID]
	c.play.prepareLocked(q)
	after, has := c.play.slideCount[cueID]
	c.mu.Unlock()
	if before != after || had != has {
		c.emit(Event{Kind: EvCueStatus})
	}
}

// prepareLocked mette in coda la preparazione della clip di una cue.
func (p *player) prepareLocked(q *show.Cue) {
	t, st, err := p.trackLocked(q)
	if st == StatusReady && q.Kind() == show.KindSlideshowAudio && visualExists(q.Visual) {
		if _, sst, serr := p.readSlidesLocked(q); sst == StatusError {
			st, err = sst, serr // cartella senza immagini: la cue non parte
		}
	}
	if st != StatusReady {
		p.clips[q.ID] = &clipEntry{status: st, err: err}
		return
	}
	key := clipKey(q, t)
	if e := p.clips[q.ID]; e != nil && e.key == key && (e.status == StatusReady || e.status == StatusPreparing) {
		return
	}
	vmiss := visualMissing(q)
	if t.path != "" {
		if _, _, ok := fileStamp(t.path); !ok {
			p.clips[q.ID] = &clipEntry{key: key, status: StatusMissing, err: ErrMissingFile, visualMissing: vmiss}
			return
		}
		if err := p.damagedLocked(t.path); err != nil { // non si rilegge un file danneggiato
			p.clips[q.ID] = &clipEntry{key: key, status: StatusError, err: err, visualMissing: vmiss}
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
			// Con un tempo massimo: un decoder bloccato su un file danneggiato
			// non deve tenere occupato il worker per sempre.
			clip, err, _ := withTimeout(prepareTimeout, func() (*engine.Clip, error) {
				return p.prepareClip(j.mixer, track{path: j.path, silence: j.silence}, j.start, j.end)
			}, nil)
			p.c.mu.Lock()
			e := p.clips[j.cueID]
			if e == nil || e.key != j.key || j.gen != p.gen {
				p.c.mu.Unlock()
				continue
			}
			warn := p.storeClipLocked(j.cueID, e, clip, err)
			p.c.mu.Unlock()
			p.c.emit(Event{Kind: EvCueStatus})
			if warn != "" {
				p.c.emit(Event{Kind: EvWarning, Message: warn})
			}
		}
	}
}

// storeClipLocked salva il risultato della preparazione. Se il file risulta
// danneggiato lo segna e restituisce l'avviso da mostrare (dopo aver
// sbloccato c.mu).
func (p *player) storeClipLocked(cueID string, e *clipEntry, clip *engine.Clip, err error) (warn string) {
	if err != nil {
		e.status, e.err, e.clip = StatusError, err, nil
		return p.markCueDamagedLocked(cueID, err)
	}
	e.status, e.err, e.clip = StatusReady, nil, clip
	p.updateAnalysisLocked(cueID, clip)
	if q, _, _ := p.c.show.FindCue(cueID); q != nil {
		p.waves.requestLocked(q)
	}
	return ""
}

// updateAnalysisLocked aggiorna la cache dei dati del file nella cue.
func (p *player) updateAnalysisLocked(cueID string, clip *engine.Clip) {
	q, _, _ := p.c.show.FindCue(cueID)
	if q == nil || clip == nil {
		return
	}
	info := clip.Info()
	dur := info.Duration()
	var stamp string
	switch {
	case q.HasAudioFile():
		stamp = *q.AudioFile
	case q.Kind() == show.KindVideo:
		stamp = q.Visual.File // l'audio estratto dipende dal video
		if _, s := p.audioFileLocked(q); s == "" {
			// Traccia silenziosa: la durata è quella del video.
			if v := p.videos[stamp]; v != nil && v.entry != nil && v.entry.Duration > 0 {
				dur = v.entry.Duration
			}
		}
	default:
		return
	}
	size, mtime, ok := fileStamp(stamp)
	if !ok {
		return
	}
	a := q.Analysis
	if a == nil || a.FileSize != size || a.FileMtime != mtime {
		a = &show.Analysis{FileSize: size, FileMtime: mtime} // file cambiato: misure vecchie
	}
	a.Duration, a.SampleRate, a.Channels = dur, info.SampleRate, info.Channels
	q.Analysis = a
}

func (p *player) forgetLocked(cueID string) {
	delete(p.clips, cueID)
	delete(p.slideCount, cueID)
}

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
	t, st, err := p.trackLocked(q)
	var slides []string
	if q.IsSlideshow() && st == StatusReady && visualExists(q.Visual) {
		var sst CueStatus
		if slides, sst, err = p.readSlidesLocked(q); sst == StatusError {
			p.clips[cueID] = &clipEntry{status: StatusError, err: err}
			p.c.emit(Event{Kind: EvCueStatus})
			return fmt.Errorf("%s: %w", q.Name, err)
		}
	}
	muted := false
	switch st {
	case StatusReady:
	case StatusExtracting: // si parte con il video muto
		if t, err = p.mutedVideoTrackLocked(q); err != nil {
			return err
		}
		muted = true
	case StatusMissing:
		p.clips[cueID] = &clipEntry{status: StatusMissing, err: ErrMissingFile}
		p.c.emit(Event{Kind: EvCueStatus})
		return fmt.Errorf("%w: %s", ErrMissingFile, q.Visual.File)
	default:
		return fmt.Errorf("%s: %w", q.Name, err)
	}
	key := clipKey(q, t)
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
		p.clips[cueID] = &clipEntry{key: key, status: StatusMissing, err: ErrMissingFile, visualMissing: vmiss}
		p.c.emit(Event{Kind: EvCueStatus})
		return fmt.Errorf("%w: %s", ErrMissingFile, missing)
	}
	if err := p.damagedLocked(t.path); err != nil {
		p.clips[cueID] = &clipEntry{key: key, status: StatusError, err: err, visualMissing: vmiss}
		p.c.emit(Event{Kind: EvCueStatus})
		return fmt.Errorf("%s: %w", q.Name, err)
	}

	e := p.clips[cueID]
	if muted {
		// La clip muta non si conserva: quando l'audio è pronto si usa quello.
		clip, err := p.prepareClip(p.mixer, t, q.Start, q.EndSeconds())
		if err != nil {
			return err
		}
		e = &clipEntry{key: key, clip: clip, status: StatusReady}
	} else if e == nil || e.key != key || e.status != StatusReady {
		// Non ancora pronta: si prepara adesso (di solito qualche decina di ms).
		e = &clipEntry{key: key, status: StatusPreparing, visualMissing: vmiss}
		p.clips[cueID] = e
		clip, err, ok := p.prepareNowLocked(cueID, e, t, q.Start, q.EndSeconds())
		if !ok {
			p.c.emit(Event{Kind: EvCueStatus})
			return fmt.Errorf("%s: il file è lento da leggere, la cue è ancora in preparazione", q.Name)
		}
		if warn := p.storeClipLocked(cueID, e, clip, err); warn != "" {
			p.c.emit(Event{Kind: EvWarning, Message: warn})
		}
		p.c.emit(Event{Kind: EvCueStatus})
		if err != nil {
			return err
		}
	}

	params := voiceParams(q)
	if q.SilentVisual() || q.IsMIDI() {
		params.Loop = false // il silenzio di un'immagine dura quanto l'immagine
	}
	params.Marks = followMarks(q, e.clip, p.mixer.SampleRate())
	noteOffMark := -1
	if q.IsMIDI() {
		params.FadeIn, params.FadeOut, params.FadeOutAtEnd = 0, 0, false
		params.Marks, noteOffMark = midiMarks(q, params.Marks)
	}
	if p.launch == 0 {
		p.launchSeq++
		p.launch = p.launchSeq
		defer func() { p.launch = 0 }()
	}
	others := p.exclusiveVictimsLocked(q)
	vid, err := p.playLocked(q, e.clip, q.Start, params)
	if err != nil {
		return err
	}
	p.launches[q.ID] = p.launch
	if q.IsMIDI() {
		p.startMIDILocked(q, vid, noteOffMark)
	}
	for _, id := range others {
		p.stopCueLocked(id)
	}
	withNow := q.Follow == show.FollowWith && q.FollowDelay <= 0
	if q.Follows() && !withNow {
		p.follows[vid] = true
	}
	if withNow {
		// Parte insieme: nello stesso lancio, prima che il motore processi
		// il prossimo blocco.
		defer func() {
			if warn := p.followNextLocked(q.ID); warn != "" {
				p.c.emit(Event{Kind: EvWarning, Message: warn})
			}
		}()
	}
	if q.Visual != nil {
		p.startVisualLocked(q)
		if slides != nil {
			p.slides[q.ID] = slides
		}
		delete(p.slideShift, q.ID) // un riavvio riparte dalla prima
		delete(p.slideFade, q.ID)
		if vmiss {
			what := "immagine non trovata"
			if q.IsSlideshow() {
				what = "cartella dello slideshow non trovata"
			}
			p.c.emit(Event{Kind: EvWarning, Message: fmt.Sprintf("%s: %s (%s)", q.Name, what, q.Visual.File)})
		}
		if muted {
			p.c.emit(Event{Kind: EvWarning, Message: fmt.Sprintf("%s: audio del video ancora in estrazione, parte muto", q.Name)})
		}
	}
	return nil
}

// exclusiveVictimsLocked restituisce le cue attive da fermare quando parte q
// (vedi specs/04-cue-riproduzione.md#esclusività): tutte se q ferma le altre,
// altrimenti quelle che si fermano quando ne parte un'altra. Si fermano con
// il loro fade-out (e la loro concatenazione è annullata). Le cue dello
// stesso lancio (concatenazione) sono escluse.
func (p *player) exclusiveVictimsLocked(q *show.Cue) []string {
	var out []string
	for id := range p.cueVoice {
		if id == q.ID || p.stopping[id] || (p.launch != 0 && p.launches[id] == p.launch) {
			continue
		}
		if q.StopOthers {
			out = append(out, id)
			continue
		}
		if o, _, _ := p.c.show.FindCue(id); o != nil && o.StopOnOtherStart {
			out = append(out, id)
		}
	}
	return out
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
		EQ:           eqGains(q),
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
		p.flushNoteOffLocked(vid) // il Note Off non aspetta la dissolvenza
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

// seek sposta una cue in riproduzione. Il motore aspetta che il nuovo punto
// sia pronto (pochi ms), quindi lo si chiama senza il lock del nucleo; il
// visivo si riallinea da solo all'audio.
func (p *player) seek(cueID string, pos float64) error {
	p.c.mu.Lock()
	m := p.mixer
	vid, ok := p.cueVoice[cueID]
	stopping := p.stopping[cueID]
	p.c.mu.Unlock()
	if m == nil || !ok || stopping {
		return nil
	}
	if err := m.Seek(vid, max(pos, 0)); err != nil && !errors.Is(err, engine.ErrNoVoice) {
		return err
	}
	p.c.emit(Event{Kind: EvPlayback})
	return nil
}

func (p *player) stopAllLocked(cut bool) {
	p.c.prev.stopAllLocked(cut) // stop tutto vale anche per la cuffia
	if p.mixer == nil {
		p.c.emit(Event{Kind: EvPlayback})
		return
	}
	if cut {
		p.mixer.CutAll()
	} else {
		p.mixer.StopAll(p.c.show.Settings.PanicFade)
	}
	for id, vid := range p.cueVoice {
		p.stopping[id] = true
		p.flushNoteOffLocked(vid) // il Note Off non aspetta il fade di panico
	}
	clear(p.follows) // il panico annulla sempre la concatenazione
	p.c.emit(Event{Kind: EvPlayback})
}

// stopKindLocked ferma, ognuna con il suo fade-out, le cue attive con un
// visivo (visual) o solo audio, in sala e in cuffia. Le cue già in fade-out
// non si toccano.
func (p *player) stopKindLocked(visual bool) {
	match := func(id string) bool {
		q, _, _ := p.c.show.FindCue(id)
		return q != nil && !q.IsMIDI() && (q.Visual != nil) == visual // le cue MIDI non sono né l'una né l'altra cosa
	}
	for id := range p.cueVoice {
		if !p.stopping[id] && match(id) {
			p.stopCueLocked(id)
		}
	}
	pv := p.c.prev
	for id := range pv.cueVoice {
		if !pv.stopping[id] && match(id) {
			pv.stopLocked(id)
		}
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
			switch {
			case ev.Kind == engine.EventMark && p.noteOffMark(ev.Voice, ev.Mark):
				p.flushNoteOffLocked(ev.Voice) // Note Off prima della fine (traccia allungata da "with")
			case ev.Kind == engine.EventMark:
				warn = p.followLocked(ev.Voice)
			}
			if ev.Kind == engine.EventEnded {
				p.flushNoteOffLocked(ev.Voice)
				if ev.Reason == engine.EndNatural {
					warn = p.followLocked(ev.Voice)
				}
				delete(p.follows, ev.Voice)
				if cueID, ok := p.voiceCue[ev.Voice]; ok {
					delete(p.voiceCue, ev.Voice)
					delete(p.offset, ev.Voice)
					if p.cueVoice[cueID] == ev.Voice {
						delete(p.cueVoice, cueID)
						delete(p.launches, cueID)
						delete(p.stopping, cueID)
						delete(p.visualSeq, cueID)
						delete(p.slides, cueID)
						delete(p.slideShift, cueID)
						delete(p.slideFade, cueID)
					}
					if ev.Reason == engine.EndError || ev.Reason == engine.EndRejected {
						name := cueID
						if q, _, _ := p.c.show.FindCue(cueID); q != nil {
							name = q.Name
						}
						warn = fmt.Sprintf("%s: %v", name, ev.Err)
						// Interrotta per un file danneggiato o una lettura
						// bloccata: il file si segna, la cue non riparte.
						if w := p.markCueDamagedLocked(cueID, ev.Err); w != "" {
							warn = w
						}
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
		if q.SlideshowOnly() {
			if _, ok := q.SlideshowDuration(len(p.slides[cueID])); !ok {
				length = 0 // in loop: finché non viene fermato
			}
		}
		out = append(out, ActiveCue{
			CueID: cueID, CollectionID: col.ID, Collection: col.Name,
			Number: q.Number, Name: q.Name,
			Position: v.Position, Length: length, FilePos: p.offset[v.ID] + v.Position,
			State: state, Peak: v.Peak, Reduction: v.Reduction, Compressor: compActive(q), Loop: q.Loop,
			Slideshow: q.IsSlideshow() && len(p.slides[cueID]) > 0,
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
