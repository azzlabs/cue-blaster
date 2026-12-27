package core

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/azzlabs/cue-blaster/internal/mediacache"
	"github.com/azzlabs/cue-blaster/internal/show"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Audio dei video: estratto in background nella cache dei media e usato come
// traccia audio della cue (vedi specs/08-video.md#audio-dei-video).

// ErrVideoUnavailable indica che i video non si possono riprodurre (libVLC
// non c'è).
var ErrVideoUnavailable = i18n.NewError("err.video_unavailable")

// extractWorkers è il numero di estrazioni contemporanee.
const extractWorkers = 2

// VideoTools sono gli strumenti per i video, disponibili quando libVLC è
// caricata.
type VideoTools struct {
	// Extract estrae l'audio di un video (vedi mediacache.Extractor).
	Extract mediacache.Extractor
	// Probe restituisce la durata di un video (secondi).
	Probe func(path string) (float64, error)
}

// videoAudio è l'audio di un file video: estratto, in estrazione o fallito.
type videoAudio struct {
	key      string // chiave della cache al momento della ricerca
	entry    *mediacache.Entry
	running  bool
	progress float64
	err      error
}

// SetMediaCache imposta la cache dei media (all'avvio).
func (c *Core) SetMediaCache(mc *mediacache.Cache) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.play.cache = mc
	clear(c.play.videos)
	c.play.prepareVideosLocked("")
}

// MediaCache restituisce la cache dei media (nil se non c'è).
func (c *Core) MediaCache() *mediacache.Cache {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.play.cache
}

// SetVideoTools rende disponibili i video (libVLC caricata): le cue video
// che aspettavano vengono preparate e il loro audio estratto.
func (c *Core) SetVideoTools(t VideoTools) {
	c.mu.Lock()
	c.play.tools = t
	for _, v := range c.play.videos {
		v.err = nil // si riprova con gli strumenti nuovi
	}
	c.play.prepareVideosLocked("")
	c.mu.Unlock()
	c.emit(Event{Kind: EvCueStatus})
}

// ClearMediaCache svuota la cache dei media, tenendo l'audio dei video dello
// show aperto.
func (c *Core) ClearMediaCache() error {
	c.mu.Lock()
	mc := c.play.cache
	var keep []string
	for _, col := range c.show.Collections {
		for _, q := range col.Cues {
			if q.Kind() == show.KindVideo {
				if k, ok := mediacache.Key(q.Visual.File); ok {
					keep = append(keep, k)
				}
			}
		}
	}
	c.mu.Unlock()
	if mc == nil {
		return nil
	}
	return mc.Clear(keep...)
}

// videoLocked restituisce l'audio del video path, avviando l'estrazione se
// serve. nil se il file non c'è.
func (p *player) videoLocked(path string) *videoAudio {
	key, ok := mediacache.Key(path)
	if !ok {
		return nil
	}
	v := p.videos[path]
	if v == nil || v.key != key {
		v = &videoAudio{key: key}
		p.videos[path] = v
		if p.cache != nil {
			if e, ok := p.cache.Lookup(path); ok {
				v.entry = &e
			}
		}
	}
	if v.entry == nil && !v.running && v.err == nil && p.tools.Extract != nil && p.cache != nil {
		p.extractLocked(path, v)
	}
	return v
}

func (p *player) extractLocked(path string, v *videoAudio) {
	v.running, v.progress = true, 0
	mc, x := p.cache, p.tools.Extract
	go func() {
		select {
		case p.xsem <- struct{}{}:
		case <-p.quit:
			return
		}
		defer func() { <-p.xsem }()
		var last time.Time
		e, err := mc.Fill(path, x, func(f float64) {
			p.c.mu.Lock()
			v.progress = f
			p.c.mu.Unlock()
			if time.Since(last) > 250*time.Millisecond {
				last = time.Now()
				p.c.emit(Event{Kind: EvCueStatus})
			}
		})
		p.c.mu.Lock()
		v.running = false
		if err != nil {
			slog.Error("estrazione audio", "file", path, "err", err)
			v.err = err
		} else {
			v.entry = &e
		}
		if p.videos[path] == v {
			p.prepareVideosLocked(path)
		}
		p.c.mu.Unlock()
		p.c.emit(Event{Kind: EvCueStatus})
	}()
}

// prepareVideosLocked prepara le cue video del file path ("" = tutte).
func (p *player) prepareVideosLocked(path string) {
	for _, col := range p.c.show.Collections {
		for _, q := range col.Cues {
			if q.Kind() == show.KindVideo && (path == "" || q.Visual.File == path) {
				p.prepareLocked(q)
				p.loud.autoLocked(q)
			}
		}
	}
}

// videoTrackLocked restituisce la traccia di una cue video: l'audio estratto
// o, se il video è muto o la cue non ne usa l'audio, un silenzio lungo
// quanto il video (tagliato).
func (p *player) videoTrackLocked(q *show.Cue) (track, CueStatus, error) {
	v := p.videoLocked(q.Visual.File)
	switch {
	case v == nil:
		return track{}, StatusMissing, ErrMissingFile
	case v.entry != nil:
		if q.Visual.UseVideoAudio && v.entry.HasAudio {
			return track{path: v.entry.Audio}, StatusReady, nil
		}
		return track{silence: trimmedSilence(q, v.entry.Duration)}, StatusReady, nil
	case v.running:
		return track{}, StatusExtracting, nil
	case v.err != nil:
		return track{}, StatusError, v.err
	}
	return track{}, StatusUnavailable, ErrVideoUnavailable
}

// trimmedSilence è la durata della traccia silenziosa di un video lungo d
// secondi, tagliato da inizio e fine (d sconosciuta: finché non viene
// fermata).
func trimmedSilence(q *show.Cue, d float64) float64 {
	if d <= 0 {
		return imageForever
	}
	end := d
	if e := q.EndSeconds(); e > 0 && e < d {
		end = e
	}
	return max(end-q.Start, 0.1)
}

// mutedVideoTrackLocked è la traccia di una cue video avviata mentre il suo
// audio è ancora in estrazione: un silenzio lungo quanto il video.
func (p *player) mutedVideoTrackLocked(q *show.Cue) (track, error) {
	if p.tools.Probe == nil {
		return track{}, ErrVideoUnavailable
	}
	d, err := p.tools.Probe(q.Visual.File)
	if err != nil {
		return track{}, fmt.Errorf("%s: %w", q.Name, err)
	}
	return track{silence: trimmedSilence(q, d)}, nil
}

// audioFileLocked restituisce il file audio da analizzare per la cue (il file
// audio o l'audio estratto dal video) e il file su cui si basa la cache
// dell'analisi (dimensione e data). "" se la cue non ha (ancora) audio.
func (p *player) audioFileLocked(q *show.Cue) (path, stamp string) {
	switch {
	case q.HasAudioFile():
		return *q.AudioFile, *q.AudioFile
	case q.Kind() == show.KindVideo && q.Visual.UseVideoAudio:
		if v := p.videoLocked(q.Visual.File); v != nil && v.entry != nil && v.entry.HasAudio {
			return v.entry.Audio, q.Visual.File
		}
	}
	return "", ""
}

// extractProgress restituisce l'avanzamento delle estrazioni per cue.
func (p *player) extractProgressLocked() map[string]float64 {
	out := map[string]float64{}
	for _, col := range p.c.show.Collections {
		for _, q := range col.Cues {
			if q.Kind() != show.KindVideo {
				continue
			}
			if v := p.videos[q.Visual.File]; v != nil && v.running {
				out[q.ID] = v.progress
			}
		}
	}
	return out
}

// trackFileIs dice se path è ancora il file audio analizzabile della cue.
func (p *player) trackFileIs(q *show.Cue, path string) bool {
	cur, _ := p.audioFileLocked(q)
	return cur != "" && cur == path
}
