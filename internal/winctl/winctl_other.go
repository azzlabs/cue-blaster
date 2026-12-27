//go:build !darwin && !windows && !((linux || freebsd) && !android)

package winctl

// Screens is not available on this system.
func Screens() ([]Screen, error) { return nil, ErrUnsupported }

// Frame is not available on this system.
func Frame(any) (Rect, error) { return Rect{}, ErrUnsupported }

// SetFrame is not available on this system.
func SetFrame(any, Rect) error { return ErrUnsupported }

// SetBorderless is not available on this system.
func SetBorderless(any, bool) error { return ErrUnsupported }

// Raise is not available on this system.
func Raise(any) error { return ErrUnsupported }

// SetFullscreen is not available on this system.
func SetFullscreen(any, bool, Rect) error { return ErrUnsupported }

// NewVideoView is not available on this system.
func NewVideoView(any) (*VideoView, error) { return nil, ErrUnsupported }

func (v *VideoView) place()    {}
func (v *VideoView) show(bool) {}
func (v *VideoView) destroy()  {}

// Fades: not available.
const Fades = false

func (v *VideoView) opacity(float64) {}

// opacity2: there is no second view (video2 = 0).
func (v *VideoView) opacity2(float64) {}
