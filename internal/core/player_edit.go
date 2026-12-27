package core

import (
	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// AuditionSeconds is the duration of "Listen to start/end".
const AuditionSeconds = 5.0

// auditionFade is the fade that closes listening to the start.
const auditionFade = 0.3

// ErrNotPlaying reports an action that requires the cue to be playing.
var ErrNotPlaying = i18n.NewError("err.not_playing")

// voiceStatus returns the state of a cue's voice.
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

// cueEditedLocked applies edits to a cue live (see
// specs/04-cues-and-playback.md#live-volume): volume and loop immediately; the
// end, if it ends before the current position, makes the voice leave. The
// rest applies from the next start, with the clip redone in the background.
func (p *player) cueEditedLocked(q *show.Cue, f CueFields) {
	if f.AudioFile != nil || f.Start != nil || f.End != nil || f.visualMediaEdited() || f.midiEdited() ||
		(q.IsMIDI() && (f.Follow != nil || f.FollowDelay != nil)) { // the MIDI track depends on the "with" delay
		p.prepareLocked(q)
	}
	p.c.prev.cueEditedLocked(q, f)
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
	if f.eqEdited() {
		p.mixer.SetEQ(vid, eqGains(q))
	}
	if f.End != nil && q.End != nil && !p.stopping[q.ID] {
		if v, ok := p.voiceStatus(q.ID); ok && p.offset[vid]+v.Position >= *q.End {
			p.stopCueLocked(q.ID)
		}
	}
}

// ---------------------------------------------------------------- pause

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

// pauseAllLocked pauses all voices; if they were all already paused it
// resumes them.
func (p *player) pauseAllLocked() {
	// Room and phones voices, each with its own engine.
	type voiceRef struct {
		m  Mixer
		id engine.VoiceID
	}
	var refs []voiceRef
	allPaused := true
	add := func(m Mixer, v engine.VoiceStatus) {
		refs = append(refs, voiceRef{m, v.ID})
		if v.State != engine.StatePaused {
			allPaused = false
		}
	}
	if p.mixer != nil {
		for _, v := range p.mixer.Voices() {
			if _, ours := p.voiceCue[v.ID]; ours && v.State != engine.StateEnded {
				add(p.mixer, v)
			}
		}
	}
	for _, v := range p.c.prev.voices() {
		add(p.c.prev.mixer, v)
	}
	for _, r := range refs {
		if allPaused {
			r.m.Resume(r.id)
		} else {
			r.m.Pause(r.id)
		}
	}
	p.c.emit(Event{Kind: EvPlayback})
}

// ---------------------------------------------------------------- quick trim

// setPointHereLocked sets start or end at the voice position.
func (c *Core) setPointHereLocked(cueID string, end bool) error {
	p := c.play
	var pos float64
	if v, ok := p.voiceStatus(cueID); ok {
		pos = p.offset[v.ID] + v.Position
	} else if v, ok := c.prev.voiceStatus(cueID); ok { // the phones voice
		pos = c.prev.offset[v.ID] + v.Position
	} else {
		return ErrNotPlaying
	}
	f := CueFields{Start: &pos}
	if end {
		f = CueFields{End: &pos}
	}
	return c.doLocked(opSetCue{id: cueID, f: f}, "")
}

// auditionLocked plays the start or the end of the cue: the cue's previous
// voice stops immediately and one starts on just the seconds to
// test (with the cue's fade-in at the start, with the end-of-cue fade at the
// end).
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
		return i18n.Errorf("err.no_audio_file", q.Name)
	}
	end := q.EndSeconds()
	if end <= 0 {
		end = p.fileDurationLocked(q)
	}
	if end <= 0 {
		return i18n.Errorf("err.unknown_duration", ErrMissingFile)
	}
	from, to := q.Start, min(q.Start+AuditionSeconds, end)
	if atEnd {
		from, to = max(end-AuditionSeconds, q.Start), end
	}
	params := voiceParams(q)
	params.Loop = false
	if atEnd {
		params.FadeIn = min(q.FadeIn, 0.05)
	} else if to < end || !q.FadeOutAtEnd {
		params.FadeOut, params.FadeOutAtEnd = auditionFade, true
	}
	if p.c.prev.mixer != nil { // with the preview on, listening happens in phones
		return p.c.prev.playLocked(q, from, to, params)
	}
	clip, err := p.mixer.PrepareFile(path, from, to)
	if err != nil {
		return err
	}
	if vid, ok := p.cueVoice[cueID]; ok {
		p.mixer.Cut(vid)
		delete(p.follows, vid)
		delete(p.cueVoice, cueID) // the old voice stays in voiceCue until the end event
	}
	_, err = p.playLocked(q, clip, from, params) // listening does not start the next one
	return err
}

// fileDurationLocked returns the duration of the cue's file: from the cache,
// from the ready clip or, failing that, by preparing the clip now.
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
