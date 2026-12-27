// Package winctl handles native screens and windows where Fyne does not reach:
// screen list, window position and size, borders (see
// specs/08-video.md#technical-notes-and-risks).
//
// Coordinates are global, with the origin at the top left of the primary
// screen, in system units (points on macOS, pixels on Windows and
// X11). ctx is the native context of driver.NativeWindow.RunNative.
package winctl

import (
	"errors"
	"fmt"
)

// ErrUnsupported reports an unsupported system (or environment, e.g. Wayland).
var ErrUnsupported = errors.New("non disponibile su questo sistema")

// Rect is a rectangle in global coordinates.
type Rect struct{ X, Y, W, H int }

// Center returns the center of the rectangle.
func (r Rect) Center() (int, int) { return r.X + r.W/2, r.Y + r.H/2 }

// Contains reports whether the point is inside the rectangle.
func (r Rect) Contains(x, y int) bool { return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H }

// Screen is a connected screen.
type Screen struct {
	Name    string
	Bounds  Rect
	Primary bool
}

func (s Screen) String() string { return fmt.Sprintf("%s %d×%d", s.Name, s.Bounds.W, s.Bounds.H) }

// ScreenOf returns the index of the screen containing the center of r (or
// the nearest); -1 if there are no screens.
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

// Primary returns the index of the primary screen.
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

// Centered returns a w×h rectangle centered on the screen (shrunk if it
// does not fit).
func Centered(s Screen, w, h int) Rect {
	w, h = min(w, s.Bounds.W), min(h, s.Bounds.H)
	return Rect{X: s.Bounds.X + (s.Bounds.W-w)/2, Y: s.Bounds.Y + (s.Bounds.H-h)/2, W: w, H: h}
}

// VideoView is the surface libVLC draws into inside an output
// window: a black container as large as the window (hidden when there is no
// visual, so the window content shows through) containing the
// video view, positioned in fractions of the window (see
// specs/08-video.md#framing-and-brightness). Parts outside the
// window are cropped.
//
// It must be created and used from the main thread (the UI one). After Close the
// methods do nothing.
//
// Where Fades is true (macOS) there is a second video view, above the first and
// equally sized, for the slideshow crossfade (see
// specs/08-video.md#slideshow-m11f): it starts transparent.
type VideoView struct {
	parent, container, video uintptr
	video2                   uintptr // second view (0 if absent)
	x, y, w, h               float64
	visible, closed          bool
}

// Handle returns the view libVLC draws into (NSView, HWND or X11
// window).
func (v *VideoView) Handle() uintptr { return v.video }

// Handle2 returns the second video view (0 where there is none).
func (v *VideoView) Handle2() uintptr { return v.video2 }

// SetRect positions the video view: x, y, w, h in fractions of the
// window, origin at the top left.
func (v *VideoView) SetRect(x, y, w, h float64) {
	if v.closed {
		return
	}
	v.x, v.y, v.w, v.h = x, y, w, h
	v.place()
}

// Refit reapplies the position after a window size change.
func (v *VideoView) Refit() {
	if !v.closed {
		v.place()
	}
}

// SetVisible shows or hides the container (and the video).
func (v *VideoView) SetVisible(on bool) {
	if v.closed || on == v.visible {
		return
	}
	v.visible = on
	v.show(on)
}

// SetOpacity sets the opacity of the video over the black container (1 full,
// 0 black): an exact fade to black, done by the compositor. Only where
// Fades is true; elsewhere it does nothing.
func (v *VideoView) SetOpacity(a float64) {
	if !v.closed && Fades {
		v.opacity(min(max(a, 0), 1))
	}
}

// SetOpacity2 sets the opacity of the second view, above the first.
func (v *VideoView) SetOpacity2(a float64) {
	if !v.closed && v.video2 != 0 {
		v.opacity2(min(max(a, 0), 1))
	}
}

// Close destroys the views.
func (v *VideoView) Close() {
	if v.closed {
		return
	}
	v.closed = true
	v.destroy()
}
