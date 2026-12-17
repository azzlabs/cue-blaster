// Package winctl gestisce schermi e finestre native dove Fyne non arriva:
// elenco degli schermi, posizione e dimensioni delle finestre, bordi (vedi
// specs/08-video.md#note-tecniche-e-rischi).
//
// Le coordinate sono globali, con l'origine in alto a sinistra dello schermo
// principale, nelle unità del sistema (punti su macOS, pixel su Windows e
// X11). ctx è il contesto nativo di driver.NativeWindow.RunNative.
package winctl

import (
	"errors"
	"fmt"
)

// ErrUnsupported indica un sistema (o un ambiente, es. Wayland) non gestito.
var ErrUnsupported = errors.New("non disponibile su questo sistema")

// Rect è un rettangolo in coordinate globali.
type Rect struct{ X, Y, W, H int }

// Center restituisce il centro del rettangolo.
func (r Rect) Center() (int, int) { return r.X + r.W/2, r.Y + r.H/2 }

// Contains dice se il punto sta nel rettangolo.
func (r Rect) Contains(x, y int) bool { return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H }

// Screen è uno schermo collegato.
type Screen struct {
	Name    string
	Bounds  Rect
	Primary bool
}

func (s Screen) String() string { return fmt.Sprintf("%s %d×%d", s.Name, s.Bounds.W, s.Bounds.H) }

// ScreenOf restituisce l'indice dello schermo che contiene il centro di r (o
// il più vicino); -1 se non ci sono schermi.
func ScreenOf(screens []Screen, r Rect) int {
	cx, cy := r.Center()
	best, bestD := -1, 0
	for i, s := range screens {
		if s.Bounds.Contains(cx, cy) {
			return i
		}
		sx, sy := s.Bounds.Center()
		d := (sx-cx)*(sx-cx) + (sy-cy)*(sy-cy)
		if best < 0 || d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// Primary restituisce l'indice dello schermo principale.
func Primary(screens []Screen) int {
	for i, s := range screens {
		if s.Primary {
			return i
		}
	}
	if len(screens) > 0 {
		return 0
	}
	return -1
}

// Centered restituisce un rettangolo w×h centrato sullo schermo (ridotto se
// non ci sta).
func Centered(s Screen, w, h int) Rect {
	w, h = min(w, s.Bounds.W), min(h, s.Bounds.H)
	return Rect{X: s.Bounds.X + (s.Bounds.W-w)/2, Y: s.Bounds.Y + (s.Bounds.H-h)/2, W: w, H: h}
}

// VideoView è la superficie in cui disegna libVLC dentro una finestra di
// uscita: un contenitore nero grande quanto la finestra (nascosto quando non
// c'è un visivo, così si vede il contenuto della finestra) con dentro la
// vista del video, posizionata in frazioni della finestra (vedi
// specs/08-video.md#inquadratura-e-luminosità). Le parti fuori dalla
// finestra vengono tagliate.
//
// Va creata e usata dal thread principale (quello della UI). Dopo Close i
// metodi non fanno nulla.
type VideoView struct {
	parent, container, video uintptr
	x, y, w, h               float64
	visible, closed          bool
}

// Handle restituisce la vista in cui libVLC disegna (NSView, HWND o finestra
// X11).
func (v *VideoView) Handle() uintptr { return v.video }

// SetRect posiziona la vista del video: x, y, w, h in frazioni della
// finestra, origine in alto a sinistra.
func (v *VideoView) SetRect(x, y, w, h float64) {
	if v.closed {
		return
	}
	v.x, v.y, v.w, v.h = x, y, w, h
	v.place()
}

// Refit riapplica la posizione dopo un cambio di dimensioni della finestra.
func (v *VideoView) Refit() {
	if !v.closed {
		v.place()
	}
}

// SetVisible mostra o nasconde il contenitore (e il video).
func (v *VideoView) SetVisible(on bool) {
	if v.closed || on == v.visible {
		return
	}
	v.visible = on
	v.show(on)
}

// SetOpacity regola l'opacità del video sopra il contenitore nero (1 pieno,
// 0 nero): una dissolvenza al nero esatta, fatta dal compositore. Solo dove
// Fades è vero; altrove non fa nulla.
func (v *VideoView) SetOpacity(a float64) {
	if !v.closed && Fades {
		v.opacity(min(max(a, 0), 1))
	}
}

// Close distrugge le viste.
func (v *VideoView) Close() {
	if v.closed {
		return
	}
	v.closed = true
	v.destroy()
}
