package main

import (
	"fmt"
	"os"

	"github.com/ebitengine/purego"
)

// Opzioni di libvlc_video_set_adjust_* (libvlc_video_adjust_option_t).
const (
	adjustEnable     = 0
	adjustBrightness = 2
)

// vlc contiene le poche funzioni di libVLC 3 che servono al prototipo,
// caricate a runtime con purego (nessun header, nessun cgo).
type vlc struct {
	New            func(argc int32, argv uintptr) uintptr
	Release        func(inst uintptr)
	GetVersion     func() string
	Errmsg         func() string
	MediaNewPath   func(inst uintptr, path string) uintptr
	MediaAddOption func(media uintptr, opt string)
	MediaRelease   func(media uintptr)
	PlayerNew      func(inst uintptr) uintptr
	PlayerSetMedia func(mp, media uintptr)
	PlayerPlay     func(mp uintptr) int32
	PlayerStop     func(mp uintptr)
	PlayerRelease  func(mp uintptr)
	PlayerSetPause func(mp uintptr, pause int32)
	PlayerGetTime  func(mp uintptr) int64
	SetMouseInput  func(mp uintptr, on uint32)
	SetKeyInput    func(mp uintptr, on uint32)
	AdjustInt      func(mp uintptr, opt uint32, v int32)
	AdjustFloat    func(mp uintptr, opt uint32, v float32)

	// Specifiche per piattaforma: solo una è registrata.
	SetNSObject func(mp uintptr, view uintptr)
	SetHWND     func(mp uintptr, hwnd uintptr)
	SetXWindow  func(mp uintptr, xid uint32)
}

// loadVLC trova e carica libVLC. La cartella si può forzare con
// CUEBLASTER_LIBVLC (vedi specs/08-video.md#video-engine-libvlc).
func loadVLC() (*vlc, string, error) {
	handle, where, err := openLibVLC(os.Getenv("CUEBLASTER_LIBVLC"))
	if err != nil {
		return nil, "", err
	}
	v := &vlc{}
	reg := func(fptr any, name string) (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("simbolo %s: %v", name, r)
			}
		}()
		purego.RegisterLibFunc(fptr, handle, name)
		return nil
	}
	syms := []struct {
		f    any
		name string
	}{
		{&v.New, "libvlc_new"},
		{&v.Release, "libvlc_release"},
		{&v.GetVersion, "libvlc_get_version"},
		{&v.Errmsg, "libvlc_errmsg"},
		{&v.MediaNewPath, "libvlc_media_new_path"},
		{&v.MediaAddOption, "libvlc_media_add_option"},
		{&v.MediaRelease, "libvlc_media_release"},
		{&v.PlayerNew, "libvlc_media_player_new"},
		{&v.PlayerSetMedia, "libvlc_media_player_set_media"},
		{&v.PlayerPlay, "libvlc_media_player_play"},
		{&v.PlayerStop, "libvlc_media_player_stop"},
		{&v.PlayerRelease, "libvlc_media_player_release"},
		{&v.PlayerSetPause, "libvlc_media_player_set_pause"},
		{&v.PlayerGetTime, "libvlc_media_player_get_time"},
		{&v.SetMouseInput, "libvlc_video_set_mouse_input"},
		{&v.SetKeyInput, "libvlc_video_set_key_input"},
		{&v.AdjustInt, "libvlc_video_set_adjust_int"},
		{&v.AdjustFloat, "libvlc_video_set_adjust_float"},
	}
	syms = append(syms, platformSymbols(v)...)
	for _, s := range syms {
		if err := reg(s.f, s.name); err != nil {
			return nil, "", err
		}
	}
	return v, where, nil
}

// player è un MediaPlayer libVLC legato a una finestra.
type player struct {
	lib  *vlc
	inst uintptr
	mp   uintptr
}

func newPlayer(lib *vlc) (*player, error) {
	inst := lib.New(0, 0)
	if inst == 0 {
		return nil, fmt.Errorf("libvlc_new: %s", lib.Errmsg())
	}
	mp := lib.PlayerNew(inst)
	if mp == 0 {
		lib.Release(inst)
		return nil, fmt.Errorf("libvlc_media_player_new: %s", lib.Errmsg())
	}
	// Gli eventi di mouse e tastiera li gestisce la finestra Fyne.
	lib.SetMouseInput(mp, 0)
	lib.SetKeyInput(mp, 0)
	return &player{lib: lib, inst: inst, mp: mp}, nil
}

// load prepara un file (video o immagine), muto: l'audio lo suona il nostro motore.
func (p *player) load(path string, image bool) error {
	m := p.lib.MediaNewPath(p.inst, path)
	if m == 0 {
		return fmt.Errorf("media %q: %s", path, p.lib.Errmsg())
	}
	p.lib.MediaAddOption(m, ":no-audio")
	p.lib.MediaAddOption(m, ":no-video-title-show")
	if image {
		p.lib.MediaAddOption(m, ":image-duration=-1")
	}
	p.lib.PlayerSetMedia(p.mp, m)
	p.lib.MediaRelease(m)
	return nil
}

func (p *player) play() error {
	if p.lib.PlayerPlay(p.mp) != 0 {
		return fmt.Errorf("play: %s", p.lib.Errmsg())
	}
	return nil
}

func (p *player) pause(on bool) {
	v := int32(0)
	if on {
		v = 1
	}
	p.lib.PlayerSetPause(p.mp, v)
}

func (p *player) stop() { p.lib.PlayerStop(p.mp) }

// setBrightness: 1 = normale, 0 = nero (filtro adjust di VLC).
func (p *player) setBrightness(b float32) {
	p.lib.AdjustInt(p.mp, adjustEnable, 1)
	p.lib.AdjustFloat(p.mp, adjustBrightness, b)
}

func (p *player) close() {
	p.lib.PlayerStop(p.mp)
	p.lib.PlayerRelease(p.mp)
	p.lib.Release(p.inst)
}
