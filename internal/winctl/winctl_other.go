//go:build !darwin && !windows && !((linux || freebsd) && !android)

package winctl

// Screens non è disponibile su questo sistema.
func Screens() ([]Screen, error) { return nil, ErrUnsupported }

// Frame non è disponibile su questo sistema.
func Frame(any) (Rect, error) { return Rect{}, ErrUnsupported }

// SetFrame non è disponibile su questo sistema.
func SetFrame(any, Rect) error { return ErrUnsupported }

// SetBorderless non è disponibile su questo sistema.
func SetBorderless(any, bool) error { return ErrUnsupported }

// Raise non è disponibile su questo sistema.
func Raise(any) error { return ErrUnsupported }

// SetFullscreen non è disponibile su questo sistema.
func SetFullscreen(any, bool, Rect) error { return ErrUnsupported }

// NewVideoView non è disponibile su questo sistema.
func NewVideoView(any) (*VideoView, error) { return nil, ErrUnsupported }

func (v *VideoView) place()    {}
func (v *VideoView) show(bool) {}
func (v *VideoView) destroy()  {}

// Fades: non disponibile.
const Fades = false

func (v *VideoView) opacity(float64) {}

// opacity2: la seconda vista non c'è (video2 = 0).
func (v *VideoView) opacity2(float64) {}
