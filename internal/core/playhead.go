package core

import (
	"errors"
	"fmt"

	"github.com/azzlabs/cue-blaster/internal/engine"
	"github.com/azzlabs/cue-blaster/internal/show"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Playhead, GO e concatenazione (vedi specs/04-cue-riproduzione.md).

// ErrEndOfList indica un GO con il playhead oltre l'ultima cue.
var ErrEndOfList = i18n.NewError("err.end_of_list")

// playhead è la posizione del playhead in una collezione: la cue e il suo
// indice. Se la cue sparisce, il playhead passa a quella che ne ha preso il
// posto; cueID "" = dopo l'ultima cue (index = lunghezza della lista al
// momento), e se poi si aggiungono cue in fondo il playhead le raggiunge.
type playhead struct {
	cueID string
	index int
}

// fixPlayheadsLocked riallinea i playhead dopo una modifica al modello.
func (c *Core) fixPlayheadsLocked() {
	seen := map[string]bool{}
	for _, col := range c.show.Collections {
		seen[col.ID] = true
		ph, ok := c.playheads[col.ID]
		if !ok {
			ph = playhead{index: 0} // collezione nuova: sulla prima cue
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

// movePlayheadLocked sposta il playhead di delta cue (fino a "dopo l'ultima").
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

// advancePlayheadLocked mette il playhead sulla cue dopo cueID.
func (c *Core) advancePlayheadLocked(col *show.Collection, cueID string) {
	next := ""
	if i := col.IndexOf(cueID); i >= 0 && i+1 < len(col.Cues) {
		next = col.Cues[i+1].ID
	}
	_ = c.setPlayheadLocked(col.ID, next)
}

// goLocked avvia la cue sotto il playhead e sposta il playhead sulla
// successiva, anche se l'avvio fallisce (in scena non ci si blocca).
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

// restartLocked avvia una cue; se è già attiva la riavvia: la voce vecchia
// esce con il suo fade-out e ne parte una nuova.
func (p *player) restartLocked(cueID string) error {
	old, active := p.cueVoice[cueID]
	if active {
		p.flushNoteOffLocked(old) // la nota in sospeso si chiude prima del nuovo messaggio
		p.mixer.Stop(old, -1)
		delete(p.follows, old)
		delete(p.cueVoice, cueID) // resta in voiceCue fino all'evento di fine
		delete(p.stopping, cueID)
	}
	return p.startLocked(cueID)
}

// followMarks restituisce il marcatore che fa partire la successiva: prima
// della fine per after con sovrapposizione, dopo il ritardo per with. Se la
// cue finisce prima, la successiva parte alla fine.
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

// followLocked avvia la cue dopo quella della voce vid, se la voce era
// concatenata e non è già stata seguita. natural: la voce è arrivata alla
// fine da sola (o al marcatore di sovrapposizione).
func (p *player) followLocked(vid engine.VoiceID) (warn string) {
	if !p.follows[vid] {
		return ""
	}
	cueID := p.voiceCue[vid]
	q, _, _ := p.c.show.FindCue(cueID)
	if q == nil || !q.Follows() || (q.Follow == show.FollowAfter && q.Loop) {
		return "" // a caldo può essere cambiata, o essere in loop: si riprova alla fine
	}
	delete(p.follows, vid)
	// La successiva fa parte dello stesso lancio della cue che la fa
	// partire: l'esclusività non le mette una contro l'altra.
	if l, ok := p.launches[cueID]; ok && p.launch == 0 {
		p.launch = l
		defer func() { p.launch = 0 }()
	}
	return p.followNextLocked(cueID)
}

// followNextLocked avvia (o riavvia) la cue dopo cueID nella sua collezione.
func (p *player) followNextLocked(cueID string) (warn string) {
	_, col, i := p.c.show.FindCue(cueID)
	if col == nil || i+1 >= len(col.Cues) {
		return ""
	}
	next := col.Cues[i+1]
	// Il playhead segue la catena solo se puntava alla cue che parte.
	if ph := p.c.playheads[col.ID]; ph.cueID == next.ID {
		p.c.advancePlayheadLocked(col, next.ID)
	}
	if err := p.restartLocked(next.ID); err != nil {
		return fmt.Sprintf("%s: %v", next.Name, err)
	}
	return ""
}

// triggerLocked è la pressione (o il rilascio) del trigger delle cue ids,
// ognuna con il suo comportamento (vedi
// specs/10-controllo-esterno.md#trigger-delle-cue). Le cue che partono alla
// stessa pressione sono un solo lancio.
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
				// Si ferma solo la voce partita da questa pressione: se nel
				// frattempo la cue è stata riavviata da altro, niente.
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
