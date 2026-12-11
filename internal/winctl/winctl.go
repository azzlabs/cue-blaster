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
