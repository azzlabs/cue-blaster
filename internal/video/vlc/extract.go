package vlc

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Track types (libvlc_track_type_t).
const (
	trackAudio = 0
	trackVideo = 1
)

// Parse status of a media (libvlc_media_parsed_status_t).
const (
	parsedSkipped = 1
	parsedFailed  = 2
	parsedTimeout = 3
	parsedDone    = 4
)

// mediaTrack mirrors the start of libvlc_media_track_t (only the
// fields up to the type are needed).
type mediaTrack struct {
	_    uint32 // i_codec
	_    uint32 // i_original_fourcc
	_    int32  // i_id
	kind int32
}

// Info describes a media: duration and tracks.
type Info struct {
	Duration float64 // seconds (0 if unknown)
	HasAudio bool
	HasVideo bool
}

// Probe analyzes a local file (duration and tracks) without playing it.
func (l *Lib) Probe(ctx context.Context, path string) (Info, error) {
	m := l.mediaNewPath(l.inst, path)
	if m == 0 {
		return Info{}, fmt.Errorf("media %q: %s", path, l.errmsg())
	}
	defer l.mediaRelease(m)
	if l.mediaParse(m, 0 /* local only */, 10000) != 0 {
		return Info{}, i18n.Errorf("err.vlc_analysis", path, l.errmsg())
	}
	for {
		switch l.mediaParsedStatus(m) {
		case parsedDone:
			return l.info(m), nil
		case parsedSkipped, parsedFailed, parsedTimeout:
			return Info{}, i18n.Errorf("err.vlc_analysis_failed", path)
		}
		select {
		case <-ctx.Done():
			return Info{}, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func (l *Lib) info(m uintptr) Info {
	in := Info{Duration: float64(l.mediaDuration(m)) / 1000}
	if in.Duration < 0 {
		in.Duration = 0
	}
	var tracks **mediaTrack
	n := l.mediaTracksGet(m, &tracks)
	if n > 0 && tracks != nil {
		for _, t := range unsafe.Slice(tracks, n) {
			switch t.kind {
			case trackAudio:
				in.HasAudio = true
			case trackVideo:
				in.HasVideo = true
			}
		}
		l.mediaTracksRelease(tracks, n)
	}
	return in
}

// ErrNoAudio reports that the media has no audio track.
var ErrNoAudio = i18n.NewError("err.vlc_no_audio")

// ExtractAudio extracts the audio track of src into a 16-bit stereo PCM WAV
// (dst), faster than real time. progress receives the progress (0…1).
// It returns the media information; without audio it returns ErrNoAudio
// (with the information) and writes nothing.
func (l *Lib) ExtractAudio(ctx context.Context, src, dst string, progress func(float64)) (Info, error) {
	in, err := l.Probe(ctx, src)
	if err != nil {
		return in, err
	}
	if !in.HasAudio {
		return in, ErrNoAudio
	}
	m := l.mediaNewPath(l.inst, src)
	if m == 0 {
		return in, fmt.Errorf("media %q: %s", src, l.errmsg())
	}
	// In the VLC chain "\" is an escape character: on Windows the path is passed
	// with "/" (accepted by the system).
	quoted := strings.ReplaceAll(filepath.ToSlash(dst), `"`, `\"`)
	l.mediaAddOption(m, `:sout=#transcode{vcodec=none,scodec=none,acodec=s16l,channels=2}:std{access=file,mux=wav,dst="`+quoted+`"}`)
	l.mediaAddOption(m, ":no-sout-video")
	l.mediaAddOption(m, ":no-sout-spu")
	mp := l.playerNew(l.inst)
	if mp == 0 {
		l.mediaRelease(m)
		return in, fmt.Errorf("libvlc_media_player_new: %s", l.errmsg())
	}
	l.playerSetMedia(mp, m)
	l.mediaRelease(m)
	defer func() {
		l.playerStop(mp)
		l.playerRelease(mp)
	}()
	if l.playerPlay(mp) != 0 {
		return in, i18n.Errorf("err.vlc_extract", src, l.errmsg())
	}
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			l.playerStop(mp)
			_ = os.Remove(dst)
			return in, ctx.Err()
		case <-t.C:
		}
		switch State(l.playerGetState(mp)) {
		case StateEnded:
			if progress != nil {
				progress(1)
			}
			if fi, err := os.Stat(dst); err != nil || fi.Size() <= 44 {
				return in, i18n.Errorf("err.vlc_extract_empty", src)
			}
			return in, nil
		case StateError:
			_ = os.Remove(dst)
			return in, i18n.Errorf("err.vlc_extract", src, l.errmsg())
		}
		if progress != nil {
			progress(float64(min(max(l.playerGetPos(mp), 0), 1)))
		}
	}
}
