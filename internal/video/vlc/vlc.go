// Package vlc contains the minimal bindings of libVLC 3.0.x, loaded at runtime
// with purego: no headers or cgo, and without the library the app works
// anyway (see specs/08-video.md#video-engine-libvlc).
package vlc

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// ErrNotFound reports that libVLC is not installed or does not load.
var ErrNotFound = i18n.NewError("err.vlc_not_found")

// Options of libvlc_video_set_adjust_* (libvlc_video_adjust_option_t).
const (
	adjustEnable     = 0
	adjustContrast   = 1
	adjustBrightness = 2
	adjustSaturation = 4
)

// Options of libvlc_video_set_marquee_* (libvlc_video_marquee_option_t).
const (
	marqueeEnable   = 0
	marqueeText     = 1
	marqueeColor    = 2
	marqueeOpacity  = 3
	marqueePosition = 4
	marqueeSize     = 6
	marqueeTimeout  = 7
)

// State is the state of a media player (libvlc_state_t).
type State int32

// Player states.
const (
	StateNothing State = iota
	StateOpening
	StateBuffering
	StatePlaying
	StatePaused
	StateStopped
	StateEnded
	StateError
)

// Lib is the loaded libVLC, with a shared instance.
type Lib struct {
	Version string
	Path    string // folder it was loaded from

	inst uintptr

	newInst        func(argc int32, argv uintptr) uintptr
	release        func(inst uintptr)
	getVersion     func() string
	errmsg         func() string
	mediaNewPath   func(inst uintptr, path string) uintptr
	mediaAddOption func(media uintptr, opt string)
	mediaRelease   func(media uintptr)
	playerNew      func(inst uintptr) uintptr
	playerSetMedia func(mp, media uintptr)
	playerPlay     func(mp uintptr) int32
	playerStop     func(mp uintptr)
	playerRelease  func(mp uintptr)
	playerSetPause func(mp uintptr, pause int32)
	playerGetTime  func(mp uintptr) int64
	playerSetTime  func(mp uintptr, ms int64)
	playerSetRate  func(mp uintptr, rate float32) int32
	playerGetState func(mp uintptr) int32
	setMouseInput  func(mp uintptr, on uint32)
	setKeyInput    func(mp uintptr, on uint32)
	adjustInt      func(mp uintptr, opt uint32, v int32)
	adjustFloat    func(mp uintptr, opt uint32, v float32)
	setAspect      func(mp uintptr, aspect string)
	setCrop        func(mp uintptr, geometry string)
	setScale       func(mp uintptr, scale float32)
	marqueeInt     func(mp uintptr, opt uint32, v int32)
	marqueeString  func(mp uintptr, opt uint32, v string)
	videoGetSize   func(mp uintptr, num uint32, w, h *uint32) int32
	takeSnapshot   func(mp uintptr, num uint32, path string, w, h uint32) int32
	playerGetPos   func(mp uintptr) float32

	mediaParse         func(media uintptr, flags int32, timeoutMS int32) int32
	mediaParsedStatus  func(media uintptr) int32
	mediaDuration      func(media uintptr) int64
	mediaTracksGet     func(media uintptr, tracks ***mediaTrack) uint32
	mediaTracksRelease func(tracks **mediaTrack, n uint32)

	setDrawable func(mp uintptr, handle uintptr) // nsobject / hwnd / xwindow
}

var (
	loadOnce sync.Once
	loaded   *Lib
	loadErr  error
)

// Load loads libVLC only once. The folder can be forced with
// CUEBLASTER_LIBVLC; otherwise it is looked up next to the app and in the system
// paths.
func Load() (*Lib, error) {
	loadOnce.Do(func() { loaded, loadErr = load() })
	return loaded, loadErr
}

func load() (*Lib, error) {
	handle, where, err := openLibrary(os.Getenv("CUEBLASTER_LIBVLC"))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotFound, err)
	}
	l := &Lib{Path: where}
	syms := []struct {
		f    any
		name string
	}{
		{&l.newInst, "libvlc_new"},
		{&l.release, "libvlc_release"},
		{&l.getVersion, "libvlc_get_version"},
		{&l.errmsg, "libvlc_errmsg"},
		{&l.mediaNewPath, "libvlc_media_new_path"},
		{&l.mediaAddOption, "libvlc_media_add_option"},
		{&l.mediaRelease, "libvlc_media_release"},
		{&l.playerNew, "libvlc_media_player_new"},
		{&l.playerSetMedia, "libvlc_media_player_set_media"},
		{&l.playerPlay, "libvlc_media_player_play"},
		{&l.playerStop, "libvlc_media_player_stop"},
		{&l.playerRelease, "libvlc_media_player_release"},
		{&l.playerSetPause, "libvlc_media_player_set_pause"},
		{&l.playerGetTime, "libvlc_media_player_get_time"},
		{&l.playerSetTime, "libvlc_media_player_set_time"},
		{&l.playerSetRate, "libvlc_media_player_set_rate"},
		{&l.playerGetState, "libvlc_media_player_get_state"},
		{&l.setMouseInput, "libvlc_video_set_mouse_input"},
		{&l.setKeyInput, "libvlc_video_set_key_input"},
		{&l.adjustInt, "libvlc_video_set_adjust_int"},
		{&l.adjustFloat, "libvlc_video_set_adjust_float"},
		{&l.setAspect, "libvlc_video_set_aspect_ratio"},
		{&l.setCrop, "libvlc_video_set_crop_geometry"},
		{&l.setScale, "libvlc_video_set_scale"},
		{&l.marqueeInt, "libvlc_video_set_marquee_int"},
		{&l.marqueeString, "libvlc_video_set_marquee_string"},
		{&l.videoGetSize, "libvlc_video_get_size"},
		{&l.takeSnapshot, "libvlc_video_take_snapshot"},
		{&l.playerGetPos, "libvlc_media_player_get_position"},
		{&l.mediaParse, "libvlc_media_parse_with_options"},
		{&l.mediaParsedStatus, "libvlc_media_get_parsed_status"},
		{&l.mediaDuration, "libvlc_media_get_duration"},
		{&l.mediaTracksGet, "libvlc_media_tracks_get"},
		{&l.mediaTracksRelease, "libvlc_media_tracks_release"},
		{&l.setDrawable, drawableSymbol},
	}
	for _, s := range syms {
		if err := register(s.f, handle, s.name); err != nil {
			return nil, err
		}
	}
	l.Version = l.getVersion()
	if !strings.HasPrefix(l.Version, "3.0") {
		return nil, i18n.Errorf("err.vlc_version", ErrNotFound, l.Version)
	}
	args := []string{"--no-video-title-show", "--no-snapshot-preview", "--quiet"}
	if os.Getenv("CUEBLASTER_VLC_VERBOSE") != "" { // diagnostics: libVLC log on stderr
		args = []string{"--no-video-title-show", "--no-snapshot-preview", "-vv"}
	}
	l.inst = l.newInst(cArgs(args))
	if l.inst == 0 {
		return nil, fmt.Errorf("libvlc_new: %s", l.errmsg())
	}
	return l, nil
}

func register(fptr any, handle uintptr, name string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = i18n.Errorf("err.vlc_symbol", ErrNotFound, name, r)
		}
	}()
	purego.RegisterLibFunc(fptr, handle, name)
	return nil
}

// cArgs builds argc/argv for libvlc_new. The memory stays referenced
// by keep for the whole life of the process (libVLC may keep the pointers).
var keep [][]byte

func cArgs(args []string) (int32, uintptr) {
	ptrs := make([]uintptr, len(args))
	for i, a := range args {
		b := append([]byte(a), 0)
		keep = append(keep, b)
		ptrs[i] = uintptr(unsafe.Pointer(&b[0]))
	}
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&ptrs[0])), len(ptrs)*int(unsafe.Sizeof(uintptr(0))))
	keep = append(keep, raw)
	runtime.KeepAlive(ptrs)
	return int32(len(args)), uintptr(unsafe.Pointer(&ptrs[0]))
}

// ---------------------------------------------------------------- player

// Player is a libVLC media player, bound to a window.
type Player struct {
	l  *Lib
	mp uintptr
}

// NewPlayer creates a muted player (the audio is played by the app engine) that
// does not intercept mouse and keyboard (the window handles them).
func (l *Lib) NewPlayer() (*Player, error) {
	mp := l.playerNew(l.inst)
	if mp == 0 {
		return nil, fmt.Errorf("libvlc_media_player_new: %s", l.errmsg())
	}
	l.setMouseInput(mp, 0)
	l.setKeyInput(mp, 0)
	return &Player{l: l, mp: mp}, nil
}

// SetDrawable binds the player to the native window (see Drawable).
func (p *Player) SetDrawable(handle uintptr) { p.l.setDrawable(p.mp, handle) }

// Load prepares a file. image: the image stays until the player is
// stopped; start: seconds a video starts from.
func (p *Player) Load(path string, image bool, start float64, loop bool) error {
	m := p.l.mediaNewPath(p.l.inst, path)
	if m == 0 {
		return fmt.Errorf("media %q: %s", path, p.l.errmsg())
	}
	p.l.mediaAddOption(m, ":no-audio")
	p.l.mediaAddOption(m, ":no-video-title-show")
	if image {
		p.l.mediaAddOption(m, ":image-duration=-1")
	} else if start > 0 {
		p.l.mediaAddOption(m, fmt.Sprintf(":start-time=%.3f", start))
	}
	if loop && !image {
		p.l.mediaAddOption(m, ":input-repeat=65535")
	}
	for _, o := range strings.Fields(os.Getenv("CUEBLASTER_VLC_OPTS")) {
		p.l.mediaAddOption(m, o)
	}
	p.l.playerSetMedia(p.mp, m)
	p.l.mediaRelease(m)
	return nil
}

// Play starts (or resumes) playback.
func (p *Player) Play() error {
	if p.l.playerPlay(p.mp) != 0 {
		return fmt.Errorf("play: %s", p.l.errmsg())
	}
	return nil
}

// SetPause pauses or resumes.
func (p *Player) SetPause(on bool) {
	v := int32(0)
	if on {
		v = 1
	}
	p.l.playerSetPause(p.mp, v)
}

// Stop stops the player: the window goes back to showing its own content.
func (p *Player) Stop() { p.l.playerStop(p.mp) }

// Release frees the player.
func (p *Player) Release() {
	p.l.playerStop(p.mp)
	p.l.playerRelease(p.mp)
	p.mp = 0
}

// Time returns the position in milliseconds (-1 if there is no media).
func (p *Player) Time() int64 { return p.l.playerGetTime(p.mp) }

// SetTime moves the position (milliseconds).
func (p *Player) SetTime(ms int64) { p.l.playerSetTime(p.mp, ms) }

// SetRate changes the rate (1 = normal).
func (p *Player) SetRate(r float32) { p.l.playerSetRate(p.mp, r) }

// State returns the player state.
func (p *Player) State() State { return State(p.l.playerGetState(p.mp)) }

// Playing reports whether the player is playing (it got past opening and
// buffering).
func (p *Player) Playing() bool { return p.State() == StatePlaying }

// SetBrightness takes the visual toward black like an opacity over black:
// 1 normal, 0 black (see fadeParams).
func (p *Player) SetBrightness(b float32) {
	c, l, s := fadeParams(float64(min(max(b, 0), 1)))
	p.l.adjustInt(p.mp, adjustEnable, 1)
	p.l.adjustFloat(p.mp, adjustContrast, c)
	p.l.adjustFloat(p.mp, adjustBrightness, l)
	p.l.adjustFloat(p.mp, adjustSaturation, s)
}

// fadeParams returns contrast, brightness and saturation of libVLC's "adjust"
// filter to take the visual k of the way toward black, like
// an opacity over black.
//
// The filter's brightness alone subtracts a constant from the luma: dark
// areas go to zero immediately (banding) and the chroma stays full
// (dirty colors). The filter computes
//
//	Y' = clip(lum + 128 − cont/2 + cont·Y/256), lum = (brightness−1)·255, cont = contrast·255
//
// (truncated integers). With contrast k and lum chosen so that the constant
// term is 16·(1−k), we get Y' = 16 + k·(Y−16): the luma scales
// around video-range black (16), without crushing the shadows. The
// saturation k takes the chroma toward neutral gray. At k = 0 the luma
// goes to 0, black even for full-range content. The half point keeps the
// truncation of lum on the right side.
func fadeParams(k float64) (contrast, brightness, saturation float32) {
	cont := int(float32(k) * 255)
	black := int(math.Round(videoBlack * (1 - k)))
	if k <= 0 {
		black = 0
	}
	lum := black - 128 + cont/2
	half := -0.5
	if lum > 0 {
		half = 0.5
	}
	return float32(k), float32(1 + (float64(lum)+half)/255), float32(k)
}

// videoBlack is the luma black level in video (limited) range.
const videoBlack = 16

// SetFit fits the visual to a w×h window (pixels): "contain" with black
// bars, "cover" fills by cropping, "stretch" distorts.
func (p *Player) SetFit(fit string, w, h int) {
	ratio := ""
	if w > 0 && h > 0 {
		ratio = fmt.Sprintf("%d:%d", w, h)
	}
	p.l.setScale(p.mp, 0) // fit to the window
	switch fit {
	case "cover":
		p.l.setAspect(p.mp, "")
		p.l.setCrop(p.mp, ratio)
	case "stretch":
		p.l.setCrop(p.mp, "")
		p.l.setAspect(p.mp, ratio)
	default:
		p.l.setCrop(p.mp, "")
		p.l.setAspect(p.mp, "")
	}
}

// Marquee shows (text != "") or removes a large text in the middle of the video.
func (p *Player) Marquee(text string, size int) {
	if text == "" {
		p.l.marqueeInt(p.mp, marqueeEnable, 0)
		return
	}
	p.l.marqueeString(p.mp, marqueeText, text)
	p.l.marqueeInt(p.mp, marqueeColor, 0xffffff)
	p.l.marqueeInt(p.mp, marqueeOpacity, 255)
	p.l.marqueeInt(p.mp, marqueePosition, 0) // center
	p.l.marqueeInt(p.mp, marqueeSize, int32(size))
	p.l.marqueeInt(p.mp, marqueeTimeout, 0)
	p.l.marqueeInt(p.mp, marqueeEnable, 1)
}

// VideoSize returns the size of the video on air (0, 0 if there is no
// video output yet).
func (p *Player) VideoSize() (int, int) {
	var w, h uint32
	if p.l.videoGetSize(p.mp, 0, &w, &h) != 0 {
		return 0, 0
	}
	return int(w), int(h)
}

// Snapshot saves the current frame to a PNG (diagnostics).
func (p *Player) Snapshot(path string, w, h int) error {
	if p.l.takeSnapshot(p.mp, 0, path, uint32(w), uint32(h)) != 0 {
		return fmt.Errorf("snapshot: %s", p.l.errmsg())
	}
	return nil
}
