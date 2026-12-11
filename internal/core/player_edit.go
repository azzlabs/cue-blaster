package core

import (
	"errors"
	"fmt"

	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"
)

// AuditionSeconds è la durata di "Ascolta inizio/fine".
const AuditionSeconds = 5.0

// auditionFade è la dissolvenza che chiude l'ascolto dell'inizio.
const auditionFade = 0.3

// ErrNotPlaying indica un'azione che richiede la cue in riproduzione.
var ErrNotPlaying = errors.New("la cue non è in riproduzione")

// voiceStatus restituisce lo stato della voce di una cue.
func (p *player) voiceStatus(cueID string) (engine.VoiceStatus, bool) {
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

// cueEditedLocked applica a caldo le modifiche a una cue (vedi
// specs/04-cue-riproduzione.md#volume-a-caldo): volume e loop subito; la
// fine, se finisce prima della posizione corrente, fa uscire la voce. Il
// resto vale dal prossimo avvio, con la clip rifatta in background.
func (p *player) cueEditedLocked(q *show.Cue, f CueFields) {
	if f.AudioFile != nil || f.Start != nil || f.End != nil || f.visualMediaEdited() {
		p.prepareLocked(q)
	}
	vid, active := p.cueVoice[q.ID]
	if !active || p.mixer == nil {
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
	if f.End != nil && q.End != nil && !p.stopping[q.ID] {
		if v, ok := p.voiceStatus(q.ID); ok && p.offset[vid]+v.Position >= *q.End {
			p.stopCueLocked(q.ID)
		}
	}
}

// ---------------------------------------------------------------- pausa

func (p *player) pauseCueLocked(cueID string) error {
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

// pauseAllLocked mette in pausa tutte le voci; se erano già tutte in pausa le
// riprende.
func (p *player) pauseAllLocked() {
	if p.mixer == nil {
		return
	}
	var ids []engine.VoiceID
	allPaused := true
	for _, v := range p.mixer.Voices() {
		if _, ours := p.voiceCue[v.ID]; !ours || v.State == engine.StateEnded {
			continue
		}
		ids = append(ids, v.ID)
		if v.State != engine.StatePaused {
			allPaused = false
		}
	}
	for _, id := range ids {
		if allPaused {
			p.mixer.Resume(id)
		} else {
			p.mixer.Pause(id)
		}
	}
	p.c.emit(Event{Kind: EvPlayback})
}

// ---------------------------------------------------------------- taglio rapido

// setPointHereLocked imposta inizio o fine alla posizione della voce.
func (c *Core) setPointHereLocked(cueID string, end bool) error {
	p := c.play
	v, ok := p.voiceStatus(cueID)
	if !ok {
		return ErrNotPlaying
	}
	pos := p.offset[v.ID] + v.Position
	f := CueFields{Start: &pos}
	if end {
		f = CueFields{End: &pos}
	}
	return c.doLocked(opSetCue{id: cueID, f: f}, "")
}

// auditionLocked fa ascoltare l'inizio o la fine della cue: la voce
// precedente della cue si ferma subito e ne parte una sui soli secondi da
// provare (con il fade-in della cue all'inizio, con il fade a fine cue alla
// fine).
func (p *player) auditionLocked(cueID string, atEnd bool) error {
	q, _, _ := p.c.show.FindCue(cueID)
	if q == nil {
		return ErrNotFound
	}
	if p.mixer == nil {
		return ErrNoAudio
	}
	path, _ := p.audioFileLocked(q)
	if path == "" {
		return fmt.Errorf("la cue %q non ha un file audio", q.Name)
	}
	end := q.EndSeconds()
	if end <= 0 {
		end = p.fileDurationLocked(q)
	}
	if end <= 0 {
		return fmt.Errorf("durata del file sconosciuta: %w", ErrMissingFile)
	}
	from, to := q.Start, min(q.Start+AuditionSeconds, end)
	if atEnd {
		from, to = max(end-AuditionSeconds, q.Start), end
	}
	clip, err := p.mixer.PrepareFile(path, from, to)
	if err != nil {
		return err
	}
	if vid, ok := p.cueVoice[cueID]; ok {
		p.mixer.Cut(vid)
		delete(p.follows, vid)
		delete(p.cueVoice, cueID) // la voce vecchia resta in voiceCue fino all'evento di fine
	}
	params := voiceParams(q)
	params.Loop = false
	if atEnd {
		params.FadeIn = min(q.FadeIn, 0.05)
	} else if to < end || !q.FadeOutAtEnd {
		params.FadeOut, params.FadeOutAtEnd = auditionFade, true
	}
	_, err = p.playLocked(q, clip, from, params) // l'ascolto non avvia la successiva
	return err
}

// fileDurationLocked restituisce la durata del file della cue: dalla cache,
// dalla clip pronta o, in mancanza, preparando la clip adesso.
func (p *player) fileDurationLocked(q *show.Cue) float64 {
	if q.Analysis != nil && q.Analysis.Duration > 0 {
		return q.Analysis.Duration
	}
	if e := p.clips[q.ID]; e != nil && e.clip != nil {
		return e.clip.Info().Duration()
	}
	path, _ := p.audioFileLocked(q)
	if path == "" {
		return 0
	}
	clip, err := p.mixer.PrepareFile(path, 0, 0)
	if err != nil {
		return 0
	}
	return clip.Info().Duration()
}
