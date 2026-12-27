//go:build !darwin

package main

import "errors"

// TODO(M0): Windows (EnumDisplayMonitors, SetWindowLongPtr, SetWindowPos) and
// Linux/X11 (XRandR, _MOTIF_WM_HINTS, XMoveResizeWindow). See specs/08-video.md.
var errNotImplemented = errors.New("non ancora implementato su questo sistema")

func listScreens() ([]screen, error)                   { return nil, errNotImplemented }
func setBorderless(any, bool) error                    { return errNotImplemented }
func moveToScreen(any, screen, float64, float64) error { return errNotImplemented }
func screenOf(any, []screen) (int, error)              { return -1, errNotImplemented }
