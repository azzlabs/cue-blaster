package core

import (
	"errors"
	"fmt"

	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Voci in cuffia (vedi specs/04-cues-and-playback.md#start-in-phones): non
// muovono il playhead, non concatenano, non applicano l'esclusività e non
// mostrano visivi. Tutti i metodi *Locked vanno chiamati con c.mu bloccato.

// ErrNoPreview indica un comando di preascolto con il preascolto spento.
var ErrNoPreview = i18n.NewError("err.no_preview")

type previewPlayer struct {
	c         *Core
	mixer     Mixer
	stopWatch chan struct{}

	cueVoice map[string]engine.VoiceID
	voiceCue map[engine.VoiceID]string
	offset   map[engine.VoiceID]float64
	stopping map[string]bool
}

func newPreviewPlayer(c *Core) *previewPlayer {
	return &previewPlayer{
		c:        c,
		cueVoice: map[string]engine.VoiceID{},
		voiceCue: map[engine.VoiceID]string{},
		offset:   map[engine.VoiceID]float64{},
		stopping: map[string]bool{},
	}
}

// SetPreview collega il nucleo all'uscita di preascolto.
func (c *Core) SetPreview(pa PreviewAudio) {
	c.mu.Lock()
	c.prevAudio = pa
	c.applyMasterLocked()
	c.mu.Unlock()
	pa.SetMixerListener(c.setPreviewMixer)
	c.setPreviewMixer(pa.Mixer())
}

// setPreviewMixer collega il motore del preascolto (nil = spento): le voci
// del motore precedente non esistono più.
func (c *Core) setPreviewMixer(m Mixer) {
	c.mu.Lock()
	p := c.prev
	if p.stopWatch != nil {
		close(p.stopWatch)
		p.stopWatch = nil
	}
	p.mixer = m
	clear(p.cueVoice)
	clear(p.voiceCue)
	clear(p.offset)
	clear(p.stopping)
	if m != nil {
		p.stopWatch = make(chan struct{})
		go p.watch(m, p.stopWatch)
	}
	c.mu.Unlock()
	c.emit(Event{Kind: EvAudio})
	c.emit(Event{Kind: EvPlayback})
}

// PreviewOn dice se il preascolto è acceso.
func (c *Core) PreviewOn() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.prev.mixer != nil
}

// playLocked suona in cuffia i secondi [from, to] della traccia audio della
// cue, sostituendo la sua voce in cuffia se c'è.
func (p *previewPlayer) playLocked(q *show.Cue, from, to float64, params engine.VoiceParams) error {
	if p.mixer == nil {
		return ErrNoPreview
	}
	path, _ := p.c.play.audioFileLocked(q)
	if path == "" {
		return i18n.Errorf("err.nothing_to_hear", q.Name)
	}
	if _, _, ok := fileStamp(path); !ok {
		return fmt.Errorf("%w: %s", ErrMissingFile, path)
	}
	clip, err := p.mixer.PrepareFile(path, from, to)
	if err != nil {
		return err
	}
	if vid, ok := p.cueVoice[q.ID]; ok {
		p.mixer.Cut(vid)
		delete(p.cueVoice, q.ID) // la voce vecchia resta in voiceCue fino all'evento di fine
	}
	params.Marks = nil
	vid, err := p.mixer.Start(clip, params)
	if err != nil {
		return err
	}
	p.cueVoice[q.ID] = vid
	p.voiceCue[vid] = q.ID
	p.offset[vid] = from
	delete(p.stopping, q.ID)
	p.c.emit(Event{Kind: EvPlayback})
	return nil
}

// toggleLocked avvia la cue intera in cuffia, o la ferma (stop secco se è
// già in dissolvenza).
func (p *previewPlayer) toggleLocked(cueID string) error {
	if p.mixer == nil {
		return ErrNoPreview
	}
	if _, ok := p.cueVoice[cueID]; ok {
		if p.stopping[cueID] {
			p.cutLocked(cueID)
		} else {
			p.stopLocked(cueID)
		}
		return nil
	}
	q, _, _ := p.c.show.FindCue(cueID)
	if q == nil {
		return ErrNotFound
	}
	if q.IsMIDI() {
		return i18n.Errorf("err.midi_no_preview", ErrInvalid)
	}
	return p.playLocked(q, q.Start, q.EndSeconds(), voiceParams(q))
}

func (p *previewPlayer) stopLocked(cueID string) {
	if vid, ok := p.cueVoice[cueID]; ok {
		p.mixer.Stop(vid, -1)
		p.stopping[cueID] = true
		p.c.emit(Event{Kind: EvPlayback})
	}
}

func (p *previewPlayer) cutLocked(cueID string) {
	if vid, ok := p.cueVoice[cueID]; ok {
		p.mixer.Cut(vid)
		p.stopping[cueID] = true
		p.c.emit(Event{Kind: EvPlayback})
	}
}

func (p *previewPlayer) stopAllLocked(cut bool) {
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
}

func (p *previewPlayer) voiceStatus(cueID string) (engine.VoiceStatus, bool) {
	vid, ok := p.cueVoice[cueID]
	if !ok || p.mixer == nil {
		return engine.VoiceStatus{}, false
	}
	for _, v := range p.mixer.Voices() {
		if v.ID == vid {
			return v, true
		}
	}
	return engine.VoiceStatus{}, false
}

func (p *previewPlayer) pauseLocked(cueID string) error {
	v, ok := p.voiceStatus(cueID)
	if !ok {
		return ErrNotPlaying
	}
	if v.State == engine.StatePaused {
		p.mixer.Resume(v.ID)
	} else {
		p.mixer.Pause(v.ID)
	}
	p.c.emit(Event{Kind: EvPlayback})
	return nil
}

// voices restituisce le voci in cuffia ancora in corso.
func (p *previewPlayer) voices() []engine.VoiceStatus {
	if p.mixer == nil {
		return nil
	}
	var out []engine.VoiceStatus
	for _, v := range p.mixer.Voices() {
		if _, ours := p.voiceCue[v.ID]; ours && v.State != engine.StateEnded {
			out = append(out, v)
		}
	}
	return out
}

// cueEditedLocked applica a caldo volume, loop e compressore alla voce in
// cuffia.
func (p *previewPlayer) cueEditedLocked(q *show.Cue, f CueFields) {
	vid, ok := p.cueVoice[q.ID]
	if !ok || p.mixer == nil {
		return
	}
	if f.VolumeDB != nil || f.LevelGainDB != nil || f.ClearLevelGain {
		p.mixer.SetGain(vid, q.GainDB())
	}
	if f.Loop != nil {
		p.mixer.SetLoop(vid, q.Loop)
	}
	if f.compressorEdited() {
		p.mixer.SetCompressor(vid, compParams(q))
	}
	if f.eqEdited() {
		p.mixer.SetEQ(vid, eqGains(q))
	}
}

// seek sposta una voce in cuffia (senza il lock del nucleo, come player.seek).
func (p *previewPlayer) seek(cueID string, pos float64) error {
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

func (p *previewPlayer) watch(m Mixer, stop chan struct{}) {
	events := m.Events()
	for {
		select {
		case <-stop:
			return
		case ev := <-events:
			if ev.Kind != engine.EventEnded {
				continue
			}
			p.c.mu.Lock()
			if p.mixer != m {
				p.c.mu.Unlock()
				return
			}
			warn := ""
			if cueID, ok := p.voiceCue[ev.Voice]; ok {
				delete(p.voiceCue, ev.Voice)
				delete(p.offset, ev.Voice)
				if p.cueVoice[cueID] == ev.Voice {
					delete(p.cueVoice, cueID)
					delete(p.stopping, cueID)
				}
				if ev.Reason == engine.EndError || ev.Reason == engine.EndRejected {
					warn = fmt.Sprintf("cuffia: %v", ev.Err)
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

// live restituisce le voci in cuffia per il pannello "In riproduzione".
func (p *previewPlayer) live() []ActiveCue {
	if p.mixer == nil {
		return nil
	}
	var out []ActiveCue
	for _, v := range p.mixer.Voices() {
		cueID, ok := p.voiceCue[v.ID]
		if !ok || p.cueVoice[cueID] != v.ID {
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
			CueID: cueID, CollectionID: col.ID, Collection: col.Name, Number: q.Number, Name: q.Name,
			Position: v.Position, Length: v.Length, FilePos: p.offset[v.ID] + v.Position,
			State: state, Peak: v.Peak, Reduction: v.Reduction, Compressor: compActive(q), Loop: q.Loop,
			Preview: true,
		})
	}
	return out
}

func (p *previewPlayer) activeCopy() map[string]bool {
	out := make(map[string]bool, len(p.cueVoice))
	for id := range p.cueVoice {
		out[id] = true
	}
	return out
}
