// Package vlc contiene i binding minimi di libVLC 3.0.x, caricata a runtime
// con purego: niente header né cgo, e senza la libreria l'app funziona lo
// stesso (vedi specs/08-video.md#video-engine-libvlc).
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

// ErrNotFound indica che libVLC non è installata o non si carica.
var ErrNotFound = i18n.NewError("err.vlc_not_found")

// Opzioni di libvlc_video_set_adjust_* (libvlc_video_adjust_option_t).
const (
	adjustEnable     = 0
	adjustContrast   = 1
	adjustBrightness = 2
	adjustSaturation = 4
)

// Opzioni di libvlc_video_set_marquee_* (libvlc_video_marquee_option_t).
const (
	marqueeEnable   = 0
	marqueeText     = 1
	marqueeColor    = 2
	marqueeOpacity  = 3
	marqueePosition = 4
	marqueeSize     = 6
	marqueeTimeout  = 7
)

// State è lo stato di un media player (libvlc_state_t).
type State int32

// Stati del player.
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

// Lib è libVLC caricata, con un'istanza condivisa.
type Lib struct {
	Version string
	Path    string // cartella da cui è stata caricata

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

// Load carica libVLC una volta sola. La cartella si può forzare con
// CUEBLASTER_LIBVLC; altrimenti si cerca accanto all'app e nei percorsi di
// sistema.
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
	if os.Getenv("CUEBLASTER_VLC_VERBOSE") != "" { // diagnostica: log di libVLC su stderr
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

// cArgs costruisce argc/argv per libvlc_new. La memoria resta referenziata
// da keep per tutta la vita del processo (libVLC può tenere i puntatori).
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

// Player è un media player libVLC, legato a una finestra.
type Player struct {
	l  *Lib
	mp uintptr
}

// NewPlayer crea un player muto (l'audio lo suona il motore dell'app) che
// non intercetta mouse e tastiera (li gestisce la finestra).
func (l *Lib) NewPlayer() (*Player, error) {
	mp := l.playerNew(l.inst)
	if mp == 0 {
		return nil, fmt.Errorf("libvlc_media_player_new: %s", l.errmsg())
	}
	l.setMouseInput(mp, 0)
	l.setKeyInput(mp, 0)
	return &Player{l: l, mp: mp}, nil
}

// SetDrawable collega il player alla finestra nativa (vedi Drawable).
func (p *Player) SetDrawable(handle uintptr) { p.l.setDrawable(p.mp, handle) }

// Load prepara un file. image: l'immagine resta finché non si ferma il
// player; start: secondi da cui parte un video.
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

// Play avvia (o riprende) la riproduzione.
func (p *Player) Play() error {
	if p.l.playerPlay(p.mp) != 0 {
		return fmt.Errorf("play: %s", p.l.errmsg())
	}
	return nil
}

// SetPause mette in pausa o riprende.
func (p *Player) SetPause(on bool) {
	v := int32(0)
	if on {
		v = 1
	}
	p.l.playerSetPause(p.mp, v)
}

// Stop ferma il player: la finestra torna a mostrare il proprio contenuto.
func (p *Player) Stop() { p.l.playerStop(p.mp) }

// Release libera il player.
func (p *Player) Release() {
	p.l.playerStop(p.mp)
	p.l.playerRelease(p.mp)
	p.mp = 0
}

// Time restituisce la posizione in millisecondi (-1 se non c'è un media).
func (p *Player) Time() int64 { return p.l.playerGetTime(p.mp) }

// SetTime sposta la posizione (millisecondi).
func (p *Player) SetTime(ms int64) { p.l.playerSetTime(p.mp, ms) }

// SetRate cambia la velocità (1 = normale).
func (p *Player) SetRate(r float32) { p.l.playerSetRate(p.mp, r) }

// State restituisce lo stato del player.
func (p *Player) State() State { return State(p.l.playerGetState(p.mp)) }

// Playing dice se il player sta riproducendo (ha superato apertura e
// buffering).
func (p *Player) Playing() bool { return p.State() == StatePlaying }

// SetBrightness porta il visivo verso il nero come un'opacità su fondo nero:
// 1 normale, 0 nero (vedi fadeParams).
func (p *Player) SetBrightness(b float32) {
	c, l, s := fadeParams(float64(min(max(b, 0), 1)))
	p.l.adjustInt(p.mp, adjustEnable, 1)
	p.l.adjustFloat(p.mp, adjustContrast, c)
	p.l.adjustFloat(p.mp, adjustBrightness, l)
	p.l.adjustFloat(p.mp, adjustSaturation, s)
}

// fadeParams restituisce contrasto, luminosità e saturazione del filtro
// "adjust" di libVLC per portare il visivo di k verso il nero, come
// un'opacità su fondo nero.
//
// La luminosità del filtro da sola sottrae una costante alla luma: le zone
// scure finiscono subito a zero (contorni) e la crominanza resta piena
// (colori sporchi). Il filtro calcola
//
//	Y' = clip(lum + 128 − cont/2 + cont·Y/256), lum = (luminosità−1)·255, cont = contrasto·255
//
// (interi troncati). Con contrasto k e lum scelta così che il termine
// costante sia 16·(1−k), si ottiene Y' = 16 + k·(Y−16): la luma scala
// attorno al nero del range video (16), senza schiacciare le ombre. La
// saturazione k porta la crominanza verso il grigio neutro. A k = 0 la luma
// va a 0, nero anche per i contenuti a range pieno. Il mezzo punto tiene il
// troncamento di lum dal lato giusto.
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

// videoBlack è il livello del nero della luma nel range video (limitato).
const videoBlack = 16

// SetFit adatta il visivo a una finestra w×h (pixel): "contain" con bande
// nere, "cover" riempie tagliando, "stretch" deforma.
func (p *Player) SetFit(fit string, w, h int) {
	ratio := ""
	if w > 0 && h > 0 {
		ratio = fmt.Sprintf("%d:%d", w, h)
	}
	p.l.setScale(p.mp, 0) // adatta alla finestra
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

// Marquee mostra (text != "") o toglie un testo grande al centro del video.
func (p *Player) Marquee(text string, size int) {
	if text == "" {
		p.l.marqueeInt(p.mp, marqueeEnable, 0)
		return
	}
	p.l.marqueeString(p.mp, marqueeText, text)
	p.l.marqueeInt(p.mp, marqueeColor, 0xffffff)
	p.l.marqueeInt(p.mp, marqueeOpacity, 255)
	p.l.marqueeInt(p.mp, marqueePosition, 0) // centro
	p.l.marqueeInt(p.mp, marqueeSize, int32(size))
	p.l.marqueeInt(p.mp, marqueeTimeout, 0)
	p.l.marqueeInt(p.mp, marqueeEnable, 1)
}

// VideoSize restituisce la dimensione del video in onda (0, 0 se non c'è
// ancora un'uscita video).
func (p *Player) VideoSize() (int, int) {
	var w, h uint32
	if p.l.videoGetSize(p.mp, 0, &w, &h) != 0 {
		return 0, 0
	}
	return int(w), int(h)
}

// Snapshot salva il fotogramma corrente in un PNG (diagnostica).
func (p *Player) Snapshot(path string, w, h int) error {
	if p.l.takeSnapshot(p.mp, 0, path, uint32(w), uint32(h)) != 0 {
		return fmt.Errorf("snapshot: %s", p.l.errmsg())
	}
	return nil
}
