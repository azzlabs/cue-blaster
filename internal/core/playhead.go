package core

import (
	"errors"
	"fmt"

	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Playhead, GO and chaining (see specs/04-cues-and-playback.md).

// ErrEndOfList reports a GO with the playhead past the last cue.
var ErrEndOfList = i18n.NewError("err.end_of_list")

// playhead is the playhead position in a collection: the cue and its
// index. If the cue disappears, the playhead moves to the one that took its
// place; cueID "" = after the last cue (index = length of the list at the
// time), and if cues are then added at the end the playhead reaches them.
type playhead struct {
	cueID string
	index int
}

// fixPlayheadsLocked realigns the playheads after a model edit.
func (c *Core) fixPlayheadsLocked() {
	seen := map[string]bool{}
	for _, col := range c.show.Collections {
		seen[col.ID] = true
		ph, ok := c.playheads[col.ID]
		if !ok {
			ph = playhead{index: 0} // new collection: on the first cue
		}
		if i := col.IndexOf(ph.cueID); ph.cueID != "" && i >= 0 {
			ph.index = i
		} else {
			ph.index = min(max(ph.index, 0), len(col.Cues))
			ph.cueID = ""
			if ph.index < len(col.Cues) {
				ph.cueID = col.Cues[ph.index].ID
			}
		}
		c.playheads[col.ID] = ph
	}
	for id := range c.playheads {
		if !seen[id] {
			delete(c.playheads, id)
		}
	}
}

func (c *Core) setPlayheadLocked(colID, cueID string) error {
	col, _ := c.show.Collection(colID)
	if col == nil {
		return ErrNotFound
	}
	i := len(col.Cues)
	if cueID != "" {
		if i = col.IndexOf(cueID); i < 0 {
			return ErrNotFound
		}
	}
	c.playheads[colID] = playhead{cueID: cueID, index: i}
	c.emit(Event{Kind: EvPlayhead})
	return nil
}

// movePlayheadLocked moves the playhead by delta cues (up to "after the last").
func (c *Core) movePlayheadLocked(colID string, delta int) error {
	col, _ := c.show.Collection(colID)
	if col == nil {
		return ErrNotFound
	}
	i := min(max(c.playheads[colID].index+delta, 0), len(col.Cues))
	id := ""
	if i < len(col.Cues) {
		id = col.Cues[i].ID
	}
	return c.setPlayheadLocked(colID, id)
}

// advancePlayheadLocked puts the playhead on the cue after cueID.
func (c *Core) advancePlayheadLocked(col *show.Collection, cueID string) {
	next := ""
	if i := col.IndexOf(cueID); i >= 0 && i+1 < len(col.Cues) {
		next = col.Cues[i+1].ID
	}
	_ = c.setPlayheadLocked(col.ID, next)
}

// goLocked starts the cue under the playhead and moves the playhead to the
// next one, even if the start fails (on stage nothing must get stuck).
func (c *Core) goLocked(colID string) error {
	col, _ := c.show.Collection(colID)
	if col == nil {
		return ErrNotFound
	}
	ph := c.playheads[colID]
	if ph.cueID == "" {
		return ErrEndOfList
	}
	c.advancePlayheadLocked(col, ph.cueID)
	return c.play.restartLocked(ph.cueID)
}

// ---------------------------------------------------------------- player

// restartLocked starts a cue; if it is already active it restarts it: the old voice
// leaves with its fade-out and a new one starts.
func (p *player) restartLocked(cueID string) error {
	old, active := p.cueVoice[cueID]
	if active {
		p.flushNoteOffLocked(old) // the pending note is closed before the new message
		p.mixer.Stop(old, -1)
		delete(p.follows, old)
		delete(p.cueVoice, cueID) // stays in voiceCue until the end event
		delete(p.stopping, cueID)
	}
	return p.startLocked(cueID)
}

// followMarks returns the mark that starts the next one: before
// the end for after with overlap, after the delay for with. If the
// cue ends earlier, the next one starts at the end.
func followMarks(q *show.Cue, clip *engine.Clip, rate int) []float64 {
	if rate <= 0 {
		return nil
	}
	switch {
	case q.Follow == show.FollowAfter && q.FollowOverlap > 0:
		length := float64(clip.Length()) / float64(rate)
		return []float64{max(length-q.FollowOverlap, 0)}
	case q.Follow == show.FollowWith && q.FollowDelay > 0:
		return []float64{q.FollowDelay}
	}
	return nil
}

// followLocked starts the cue after the one of voice vid, if the voice was
// chained and has not already been followed. natural: the voice reached the
// end by itself (or the overlap mark).
func (p *player) followLocked(vid engine.VoiceID) (warn string) {
	if !p.follows[vid] {
		return ""
	}
	cueID := p.voiceCue[vid]
	q, _, _ := p.c.show.FindCue(cueID)
	if q == nil || !q.Follows() || (q.Follow == show.FollowAfter && q.Loop) {
		return "" // it may have been changed live, or be looping: try again at the end
	}
	delete(p.follows, vid)
	// The next one is part of the same launch as the cue that
	// starts it: exclusivity does not set them against each other.
	if l, ok := p.launches[cueID]; ok && p.launch == 0 {
		p.launch = l
		defer func() { p.launch = 0 }()
	}
	return p.followNextLocked(cueID)
}

// followNextLocked starts (or restarts) the cue after cueID in its collection.
func (p *player) followNextLocked(cueID string) (warn string) {
	_, col, i := p.c.show.FindCue(cueID)
	if col == nil || i+1 >= len(col.Cues) {
		return ""
	}
	next := col.Cues[i+1]
	// The playhead follows the chain only if it pointed to the cue that starts.
	if ph := p.c.playheads[col.ID]; ph.cueID == next.ID {
		p.c.advancePlayheadLocked(col, next.ID)
	}
	if err := p.restartLocked(next.ID); err != nil {
		return fmt.Sprintf("%s: %v", next.Name, err)
	}
	return ""
}

// triggerLocked is the press (or release) of the trigger of cues ids,
// each with its own behavior (see
// specs/10-external-control.md#cue-triggers). Cues that start on the
// same press are a single launch.
func (p *player) triggerLocked(ids []string, release bool) error {
	if !release && p.launch == 0 {
		p.launchSeq++
		p.launch = p.launchSeq
		defer func() { p.launch = 0 }()
	}
	var errs []error
	for _, id := range ids {
		q, _, _ := p.c.show.FindCue(id)
		if q == nil {
			continue
		}
		var err error
		switch q.Mode() {
		case show.TriggerToggle:
			if !release {
				err = p.toggleLocked(id)
			}
		case show.TriggerHold:
			if release {
				// Only the voice started by this press is stopped: if in the
				// meantime the cue was restarted by something else, nothing.
				if vid, ok := p.holds[id]; ok && p.cueVoice[id] == vid && !p.stopping[id] {
					p.stopCueLocked(id)
				}
				delete(p.holds, id)
				continue
			}
			if err = p.restartLocked(id); err == nil {
				p.holds[id] = p.cueVoice[id]
			}
		default:
			if !release {
				err = p.restartLocked(id)
			}
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", q.Name, err))
		}
	}
	return errors.Join(errs...)
}
