package core

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/azzlabs/cue-blaster/internal/mediacache"
	"github.com/azzlabs/cue-blaster/internal/show"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Video audio: extracted in the background into the media cache and used as the
// cue's audio track (see specs/08-video.md#video-audio).

// ErrVideoUnavailable reports that videos cannot be played (libVLC
// is not there).
var ErrVideoUnavailable = i18n.NewError("err.video_unavailable")

// extractWorkers is the number of simultaneous extractions.
const extractWorkers = 2

// VideoTools are the video tools, available when libVLC is
// loaded.
type VideoTools struct {
	// Extract extracts the audio of a video (see mediacache.Extractor).
	Extract mediacache.Extractor
	// Probe returns the duration of a video (seconds).
	Probe func(path string) (float64, error)
}

// videoAudio is the audio of a video file: extracted, being extracted or failed.
type videoAudio struct {
	key      string // cache key at the time of the lookup
	entry    *mediacache.Entry
	running  bool
	progress float64
	err      error
}

// SetMediaCache sets the media cache (at startup).
func (c *Core) SetMediaCache(mc *mediacache.Cache) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.play.cache = mc
	clear(c.play.videos)
	c.play.prepareVideosLocked("")
}

// MediaCache returns the media cache (nil if there is none).
func (c *Core) MediaCache() *mediacache.Cache {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.play.cache
}

// SetVideoTools makes videos available (libVLC loaded): the video cues
// that were waiting are prepared and their audio extracted.
func (c *Core) SetVideoTools(t VideoTools) {
	c.mu.Lock()
	c.play.tools = t
	for _, v := range c.play.videos {
		v.err = nil // try again with the new tools
	}
	c.play.prepareVideosLocked("")
	c.mu.Unlock()
	c.emit(Event{Kind: EvCueStatus})
}

// ClearMediaCache empties the media cache, keeping the video audio of the
// open show.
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

// videoLocked returns the audio of video path, starting the extraction if
// needed. nil if the file is not there.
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

// prepareVideosLocked prepares the video cues of file path ("" = all).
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

// videoTrackLocked returns the track of a video cue: the extracted audio
// or, if the video is silent or the cue does not use its audio, silence as long
// as the (trimmed) video.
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

// trimmedSilence is the duration of the silent track of a video d
// seconds long, trimmed by start and end (d unknown: until
// stopped).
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

// mutedVideoTrackLocked is the track of a video cue started while its
// audio is still being extracted: silence as long as the video.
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

// audioFileLocked returns the audio file to analyze for the cue (the audio
// file or the audio extracted from the video) and the file the analysis cache
// is based on (size and date). "" if the cue has no audio (yet).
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

// extractProgress returns the extraction progress per cue.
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

// trackFileIs reports whether path is still the cue's analyzable audio file.
func (p *player) trackFileIs(q *show.Cue, path string) bool {
	cur, _ := p.audioFileLocked(q)
	return cur != "" && cur == path
}
