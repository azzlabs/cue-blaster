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

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// CueStatus is the preparation state of a cue (not saved in the file).
type CueStatus int

// Preparation states.
const (
	StatusUnknown     CueStatus = iota
	StatusPreparing             // preparing (preroll being decoded)
	StatusReady                 // ready to start immediately
	StatusMissing               // file not found
	StatusError                 // file cannot be decoded
	StatusExtracting            // video: audio being extracted (see Snapshot.Extracting)
	StatusUnavailable           // video: libVLC not available
)

// ActiveCue is a playing cue, for the UI.
type ActiveCue struct {
	CueID        string
	CollectionID string
	Collection   string
	Number       string
	Name         string
	Position     float64 // seconds from the start of the voice
	Length       float64
	FilePos      float64 // position in the file (seconds)
	State        engine.VoiceState
	Peak         float64
	Reduction    float64 // compressor reduction (dB) since the last read; 0 without a compressor
	Compressor   bool    // the cue has a compressor turned on
	Loop         bool
	Preview      bool // phones voice (preview)
	Slideshow    bool // slideshow: manual forward and back
}

const prepWorkers = 3

type clipEntry struct {
	key    string
	clip   *engine.Clip
	status CueStatus
	err    error
	// visualMissing: the visual's file cannot be found (the cue stays
	// startable if it has audio, but is flagged as missing).
	visualMissing bool
}

type prepJob struct {
	cueID, key, path string
	start, end       float64
	silence          float64 // path == "": silent track of this duration
	gen              int
	mixer            Mixer
}

// player connects cues and engine voices. All *Locked methods must be called
// with c.mu locked.
type player struct {
	c         *Core
	mixer     Mixer
	gen       int
	stopWatch chan struct{}
	// Launches (see specs/04-cues-and-playback.md#exclusivity): a start from GO,
	// direct start or external control plus the cues it starts by
	// chaining. Cues of the same launch do not stop each other.
	launch    uint64                    // launch in progress (0 = none)
	launchSeq uint64                    // last launch assigned
	launches  map[string]uint64         // active cues → their launch
	holds     map[string]engine.VoiceID // "hold" triggers: voice started on press

	clips    map[string]*clipEntry
	damaged  map[string]damage // damaged files (see damaged.go)
	cueVoice map[string]engine.VoiceID
	voiceCue map[engine.VoiceID]string
	offset   map[engine.VoiceID]float64 // file seconds at the start of the voice's clip
	stopping map[string]bool
	follows  map[engine.VoiceID]bool // chained voices that have not yet started the next one

	visualSeq map[string]uint64 // active visual cues → start order
	seq       uint64
	// Slideshow (M11f): images read when the voice starts, and number of
	// images in the folder at the last read (for the interface).
	slides     map[string][]string
	slideCount map[string]int
	noteOffs   map[engine.VoiceID]pendingNoteOff // pending Note Offs of MIDI cues
	slideShift map[string]float64                // manual image offset (with audio)
	slideFade  map[string]slideFade              // manual change in progress
	now        func() time.Time                  // clock of manual crossfades (fake in tests)

	cache  *mediacache.Cache
	tools  VideoTools
	videos map[string]*videoAudio // video file → extracted audio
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

// SetMixer connects the core to a (new) engine: clips must be redone at the
// new sample rate and the voices of the previous engine no longer exist.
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
	p.flushAllNoteOffsLocked() // the voices of the previous engine will not end with an event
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

// resetLocked prepares the cues of a just-loaded show.
func (p *player) resetLocked() {
	clear(p.clips)
	clear(p.damaged) // new or reopened show: try again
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

// track describes a cue's audio track: a file (audio or extracted from
// a video), or (images without audio, silent videos) silence.
type track struct {
	path    string
	silence float64
}

// trackLocked returns the cue's track and whether it is available
// (StatusReady) or why not.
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
	return track{}, StatusError, i18n.Errorf("err.cue_nothing", q.Name)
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

// visualMissing reports whether the cue's visual cannot be found.
func visualMissing(q *show.Cue) bool {
	if q.Visual == nil || q.Kind() == show.KindVideo { // the video is the track: StatusMissing
		return false
	}
	return !visualExists(q.Visual)
}

// visualExists reports whether the visual's file (the folder, for a slideshow)
// exists.
func visualExists(v *show.Visual) bool {
	if v.Kind == show.VisualSlideshow {
		info, err := os.Stat(v.File)
		return err == nil && info.IsDir()
	}
	_, _, ok := fileStamp(v.File)
	return ok
}

// readSlidesLocked reads the images of a slideshow's folder and
// updates their count: StatusMissing if the folder is not there, StatusError
// if it contains no images.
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

// RefreshSlides rereads the folder of a slideshow (e.g. when it is
// selected), to show an up-to-date image count and duration.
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

// prepareLocked queues the preparation of a cue's clip.
func (p *player) prepareLocked(q *show.Cue) {
	t, st, err := p.trackLocked(q)
	if st == StatusReady && q.Kind() == show.KindSlideshowAudio && visualExists(q.Visual) {
		if _, sst, serr := p.readSlidesLocked(q); sst == StatusError {
			st, err = sst, serr // folder without images: the cue does not start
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
		if err := p.damagedLocked(t.path); err != nil { // a damaged file is not reread
			p.clips[q.ID] = &clipEntry{key: key, status: StatusError, err: err, visualMissing: vmiss}
			return
		}
	} else if vmiss { // image without audio: without the file there is nothing to show
		p.clips[q.ID] = &clipEntry{key: key, status: StatusMissing, err: ErrMissingFile, visualMissing: true}
		return
	}
	p.clips[q.ID] = &clipEntry{key: key, status: StatusPreparing, visualMissing: vmiss}
	if p.mixer == nil {
		return // it will be prepared by SetMixer
	}
	job := prepJob{cueID: q.ID, key: key, path: t.path, silence: t.silence, start: q.Start, end: q.EndSeconds(),
		gen: p.gen, mixer: p.mixer}
	select {
	case p.jobs <- job:
	default:
		p.clips[q.ID].status = StatusUnknown // queue full: it is prepared at start
	}
}

func (p *player) worker() {
	for {
		select {
		case <-p.quit:
			return
		case j := <-p.jobs:
			// With a timeout: a decoder stuck on a damaged file
			// must not keep the worker busy forever.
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

// storeClipLocked saves the result of the preparation. If the file turns out
// to be damaged it marks it and returns the warning to show (after
// unlocking c.mu).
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

// updateAnalysisLocked updates the cache of the file data in the cue.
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
		stamp = q.Visual.File // the extracted audio depends on the video
		if _, s := p.audioFileLocked(q); s == "" {
			// Silent track: the duration is that of the video.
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
		a = &show.Analysis{FileSize: size, FileMtime: mtime} // file changed: stale measurements
	}
	a.Duration, a.SampleRate, a.Channels = dur, info.SampleRate, info.Channels
	q.Analysis = a
}

func (p *player) forgetLocked(cueID string) {
	delete(p.clips, cueID)
	delete(p.slideCount, cueID)
}

// ---------------------------------------------------------------- commands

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
	case StatusExtracting: // start with the video muted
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
		// The muted clip is not kept: when the audio is ready that is used.
		clip, err := p.prepareClip(p.mixer, t, q.Start, q.EndSeconds())
		if err != nil {
			return err
		}
		e = &clipEntry{key: key, clip: clip, status: StatusReady}
	} else if e == nil || e.key != key || e.status != StatusReady {
		// Not ready yet: prepare it now (usually a few tens of ms).
		e = &clipEntry{key: key, status: StatusPreparing, visualMissing: vmiss}
		p.clips[cueID] = e
		clip, err, ok := p.prepareNowLocked(cueID, e, t, q.Start, q.EndSeconds())
		if !ok {
			p.c.emit(Event{Kind: EvCueStatus})
			return i18n.Errorf("err.slow_prepare", q.Name)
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
		params.Loop = false // an image's silence lasts as long as the image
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
		// Start together: in the same launch, before the engine processes
		// the next block.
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
		delete(p.slideShift, q.ID) // a restart starts again from the first
		delete(p.slideFade, q.ID)
		if vmiss {
			what := i18n.T("msg.image_missing")
			if q.IsSlideshow() {
				what = i18n.T("msg.slideshow_missing")
			}
			p.c.emit(Event{Kind: EvWarning, Message: fmt.Sprintf("%s: %s (%s)", q.Name, what, q.Visual.File)})
		}
		if muted {
			p.c.emit(Event{Kind: EvWarning, Message: i18n.T("msg.video_muted", q.Name)})
		}
	}
	return nil
}

// exclusiveVictimsLocked returns the active cues to stop when q starts
// (see specs/04-cues-and-playback.md#exclusivity): all of them if q stops the others,
// otherwise those that stop when another starts. They stop with
// their fade-out (and their chaining is cancelled). Cues of the
// same launch (chaining) are excluded.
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

// playLocked starts a voice for the cue. offset is the file point the clip
// starts from.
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
		p.flushNoteOffLocked(vid) // the Note Off does not wait for the fade
		p.mixer.Stop(vid, -1)
		delete(p.follows, vid) // a manual stop cancels chaining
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

// seek moves a playing cue. The engine waits for the new point
// to be ready (a few ms), so it is called without the core lock; the
// visual realigns to the audio by itself.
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
	p.c.prev.stopAllLocked(cut) // stop all applies to phones too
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
		p.flushNoteOffLocked(vid) // the Note Off does not wait for the panic fade
	}
	clear(p.follows) // panic always cancels chaining
	p.c.emit(Event{Kind: EvPlayback})
}

// stopKindLocked stops, each with its own fade-out, the active cues with a
// visual (visual) or audio only, in the room and in phones. Cues already fading out
// are not touched.
func (p *player) stopKindLocked(visual bool) {
	match := func(id string) bool {
		q, _, _ := p.c.show.FindCue(id)
		return q != nil && !q.IsMIDI() && (q.Visual != nil) == visual // MIDI cues are neither one nor the other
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

// ---------------------------------------------------------------- engine events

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
				p.flushNoteOffLocked(ev.Voice) // Note Off before the end (track extended by "with")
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
						// Interrupted by a damaged file or a blocked
						// read: the file is marked, the cue does not restart.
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

// ---------------------------------------------------------------- views

func (p *player) live() []ActiveCue {
	if p.mixer == nil {
		return nil
	}
	voices := p.mixer.Voices()
	out := make([]ActiveCue, 0, len(voices))
	for _, v := range voices {
		cueID, ok := p.voiceCue[v.ID]
		if !ok || p.cueVoice[cueID] != v.ID { // old voice of a restarted cue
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
			length = 0 // until stopped
		}
		if q.SlideshowOnly() {
			if _, ok := q.SlideshowDuration(len(p.slides[cueID])); !ok {
				length = 0 // looping: until stopped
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
