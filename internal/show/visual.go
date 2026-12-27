package show

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Visual cues and output windows (see specs/08-video.md).

// Values of Visual.Kind.
const (
	VisualImage     = "image"
	VisualVideo     = "video"
	VisualSlideshow = "slideshow" // M11f: the images of a folder
)

// Fit of visuals to the window (VideoOutput.Fit, Visual.Fit).
const (
	FitContain = "contain" // black bars
	FitCover   = "cover"   // fills by cropping
	FitStretch = "stretch" // distorts
)

// Fits lists the fits in interface order.
var Fits = []string{FitContain, FitCover, FitStretch}

// Cue types (CueKind).
const (
	KindAudio      = "audio"
	KindImage      = "image"
	KindVideo      = "video"
	KindImageAudio = "image_audio"
	// Slideshow (M11f), without and with an audio file.
	KindSlideshow      = "slideshow"
	KindSlideshowAudio = "slideshow_audio"
)

// Default geometry of an output window in windowed mode.
const (
	DefaultOutputWidth  = 960
	DefaultOutputHeight = 540
)

var (
	imageExts = []string{".png", ".jpg", ".jpeg", ".webp", ".bmp", ".gif"}
	videoExts = []string{".mp4", ".m4v", ".mov", ".mkv", ".webm", ".avi", ".mpg", ".mpeg", ".mts", ".m2ts", ".wmv", ".ogv"}
)

// ImageExtensions lists the image extensions (lowercase, with the dot).
func ImageExtensions() []string { return slices.Clone(imageExts) }

// VideoExtensions lists the video extensions.
func VideoExtensions() []string { return slices.Clone(videoExts) }

// VisualKindOf returns the visual type of a file from its extension ("" if
// it is neither an image nor a video).
func VisualKindOf(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	switch {
	case slices.Contains(imageExts, ext):
		return VisualImage
	case slices.Contains(videoExts, ext):
		return VisualVideo
	}
	return ""
}

// NewVisualCue creates an image or video cue with the show defaults and d.
// An image without audio does not loop (it would make no sense).
func (s *Show) NewVisualCue(number, name, file, kind string, d CueDefaults) *Cue {
	q := s.newCue(number, name, d)
	q.Visual = &Visual{Kind: kind, File: file, UseVideoAudio: d.UseVideoAudio}
	if d.Fit != nil && slices.Contains(Fits, *d.Fit) {
		f := *d.Fit
		q.Visual.Fit = &f
	}
	if kind == VisualImage {
		q.Loop = false
		if d.ImageDuration != nil && *d.ImageDuration > 0 {
			v := *d.ImageDuration
			q.Visual.ImageDuration = &v
		}
	}
	return q
}

// NewVideoOutput creates the definition of an output window (fit "" =
// contain).
func NewVideoOutput(name, fit string) VideoOutput {
	if !slices.Contains(Fits, fit) {
		fit = FitContain
	}
	return VideoOutput{ID: NewID(), Name: name, Fit: fit, OpenOnLoad: true}
}

// HasAudioFile reports whether the cue has an audio file.
func (q *Cue) HasAudioFile() bool { return q.AudioFile != nil && *q.AudioFile != "" }

// HasAudioTrack reports whether the cue has a real audio track: an audio file or
// the audio of a video (if it uses it). Images without audio and videos that do not
// use their audio play silence.
func (q *Cue) HasAudioTrack() bool {
	return q.HasAudioFile() || (q.Kind() == KindVideo && q.Visual.UseVideoAudio)
}

// Kind returns the type of the cue.
func (q *Cue) Kind() string {
	switch {
	case q.MIDIOut != nil:
		return KindMIDI
	case q.Visual == nil:
		return KindAudio
	case q.Visual.Kind == VisualVideo:
		return KindVideo
	case q.Visual.Kind == VisualSlideshow && q.HasAudioFile():
		return KindSlideshowAudio
	case q.Visual.Kind == VisualSlideshow:
		return KindSlideshow
	case q.HasAudioFile():
		return KindImageAudio
	default:
		return KindImage
	}
}

// ImageOnly reports whether the cue is an image without audio: its duration is
// image_duration or infinite.
func (q *Cue) ImageOnly() bool { return q.Kind() == KindImage }

// SlideshowOnly reports whether the cue is a slideshow without audio.
func (q *Cue) SlideshowOnly() bool { return q.Kind() == KindSlideshow }

// IsSlideshow reports whether the cue's visual is a slideshow (with or without audio).
func (q *Cue) IsSlideshow() bool { return q.Visual != nil && q.Visual.Kind == VisualSlideshow }

// SilentVisual reports whether the cue is a visual without its own audio track
// (image or slideshow without audio): in the engine it plays silence, without
// loop, volume or trim.
func (q *Cue) SilentVisual() bool { k := q.Kind(); return k == KindImage || k == KindSlideshow }

// VideoOutput finds an output window by id.
func (s *Show) VideoOutput(id string) (*VideoOutput, int) {
	for i := range s.Settings.VideoOutputs {
		if s.Settings.VideoOutputs[i].ID == id {
			return &s.Settings.VideoOutputs[i], i
		}
	}
	return nil, -1
}

// OutputOf returns the window the cue's visual goes to: the one
// given or, if it is not there (anymore), the first; if it is a mirror, its
// original. nil if the show has none.
func (s *Show) OutputOf(q *Cue) *VideoOutput {
	if q.Visual == nil || len(s.Settings.VideoOutputs) == 0 {
		return nil
	}
	return s.OutputOrFirst(q.Visual.Output)
}

// OutputOrFirst returns window id (the original, if it is a
// mirror) or, if id is nil or missing, the first non-mirror window. nil if
// the show has no windows.
func (s *Show) OutputOrFirst(id *string) *VideoOutput {
	if id != nil {
		if o, _ := s.VideoOutput(*id); o != nil {
			return s.RootOutput(o)
		}
	}
	outs := s.Settings.VideoOutputs
	for i := range outs {
		if !outs[i].IsMirror() {
			return &outs[i]
		}
	}
	if len(outs) == 0 {
		return nil
	}
	return s.RootOutput(&outs[0])
}

// IsMirror reports whether the window mirrors another one.
func (o *VideoOutput) IsMirror() bool { return o.MirrorOf != nil && *o.MirrorOf != "" }

// RootOutput returns the window whose visuals o shows: the original
// for a mirror, o itself otherwise.
func (s *Show) RootOutput(o *VideoOutput) *VideoOutput {
	if o != nil && o.IsMirror() {
		if r, _ := s.VideoOutput(*o.MirrorOf); r != nil {
			return r
		}
	}
	return o
}

// MirrorsOf returns the IDs of the mirrors of window id.
func (s *Show) MirrorsOf(id string) []string {
	var out []string
	for _, o := range s.Settings.VideoOutputs {
		if o.IsMirror() && *o.MirrorOf == id {
			out = append(out, o.ID)
		}
	}
	return out
}

// normalizeMirrors removes invalid references: to itself, to a
// missing window, to a mirror (no chains).
func (s *Show) normalizeMirrors() {
	outs := s.Settings.VideoOutputs
	for i := range outs {
		if o := &outs[i]; o.MirrorOf != nil {
			if t, _ := s.VideoOutput(*o.MirrorOf); t == nil || t.ID == o.ID {
				o.MirrorOf = nil
			}
		}
	}
	for i := range outs {
		if o := &outs[i]; o.IsMirror() {
			if t, _ := s.VideoOutput(*o.MirrorOf); t.IsMirror() {
				o.MirrorOf = nil
			}
		}
	}
}

// FitOf returns the effective fit of the cue's visual.
func (s *Show) FitOf(q *Cue) string {
	if q.Visual != nil && q.Visual.Fit != nil && *q.Visual.Fit != "" {
		return *q.Visual.Fit
	}
	if o := s.OutputOf(q); o != nil && o.Fit != "" {
		return o.Fit
	}
	return FitContain
}

// ---------------------------------------------------------------- framing and brightness

// Framing limits (see specs/08-video.md#framing-and-brightness).
const (
	MinZoom   = 0.1
	MaxZoom   = 10.0
	MaxOffset = 1.0 // maximum offset, in fractions of the window
)

// Framing is the framing of a visual in the window, applied after
// fitting: X and Y move it (fractions of width and height, positive to the
// right and down), Zoom scales around the center.
type Framing struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Zoom float64 `json:"zoom"`
}

// DefaultFraming is the visual centered at 100 %.
var DefaultFraming = Framing{Zoom: 1}

// Clamp brings the framing back within limits (zoom 0 or invalid = 1).
func (f Framing) Clamp() Framing {
	ok := func(v float64) bool { return v == v && v-v == 0 } // neither NaN nor ±Inf
	if !ok(f.Zoom) || f.Zoom <= 0 {
		f.Zoom = 1
	}
	if !ok(f.X) {
		f.X = 0
	}
	if !ok(f.Y) {
		f.Y = 0
	}
	f.Zoom = min(max(f.Zoom, MinZoom), MaxZoom)
	f.X = min(max(f.X, -MaxOffset), MaxOffset)
	f.Y = min(max(f.Y, -MaxOffset), MaxOffset)
	return f
}

func (f *Framing) normalized() *Framing {
	if f == nil {
		return nil
	}
	c := f.Clamp()
	return &c
}

// Rect returns the visual's rectangle in fractions of the window
// (origin at the top left): the window scaled by Zoom around the
// center and moved by X, Y.
func (f Framing) Rect() (x, y, w, h float64) {
	w, h = f.Zoom, f.Zoom
	return (1-w)/2 + f.X, (1-h)/2 + f.Y, w, h
}

// ClampBrightness brings a brightness into 0…1 (NaN = 1).
func ClampBrightness(b float64) float64 {
	if b != b {
		return 1
	}
	return min(max(b, 0), 1)
}

// FramingOf returns the effective framing of the cue's visual: its
// own, or the window's, or the default one.
func (s *Show) FramingOf(q *Cue) Framing {
	if q.Visual != nil && q.Visual.Framing != nil {
		return *q.Visual.Framing
	}
	if o := s.OutputOf(q); o != nil {
		return o.FramingOrDefault()
	}
	return DefaultFraming
}

// FramingOrDefault returns the default framing of the window.
func (o *VideoOutput) FramingOrDefault() Framing {
	if o.Framing != nil {
		return *o.Framing
	}
	return DefaultFraming
}

// BrightnessOf returns the maximum brightness of the cue's visual.
func BrightnessOf(q *Cue) float64 {
	if q.Visual != nil && q.Visual.Brightness != nil {
		return *q.Visual.Brightness
	}
	return 1
}

// ---------------------------------------------------------------- slideshow (M11f)

// Slideshow timing (see specs/08-video.md#slideshow-m11f).
const (
	DefaultSlideDuration  = 5.0
	MinSlideDuration      = 0.5
	DefaultSlideCrossfade = 1.0
)

// NewSlideshowCue creates a slideshow cue on folder dir with the defaults
// of the show and d.
func (s *Show) NewSlideshowCue(number, name, dir string, d CueDefaults) *Cue {
	q := s.newCue(number, name, d)
	q.Loop = false
	q.Visual = &Visual{Kind: VisualSlideshow, File: dir}
	if d.Fit != nil && slices.Contains(Fits, *d.Fit) {
		f := *d.Fit
		q.Visual.Fit = &f
	}
	return q
}

// SlideTiming returns time per image, crossfade (at most
// half the time) and restart at the end, with the defaults.
func (v *Visual) SlideTiming() (dur, xf float64, loop bool) {
	dur, xf, loop = DefaultSlideDuration, DefaultSlideCrossfade, true
	if v.SlideDuration != nil && *v.SlideDuration > 0 {
		dur = max(*v.SlideDuration, MinSlideDuration)
	}
	if v.SlideCrossfade != nil && *v.SlideCrossfade >= 0 {
		xf = *v.SlideCrossfade
	}
	if v.SlideLoop != nil {
		loop = *v.SlideLoop
	}
	return dur, min(xf, dur/2), loop
}

// SlideshowDuration is the duration of a slideshow without audio of n images:
// false if it loops (until stopped) or has no images.
func (q *Cue) SlideshowDuration(n int) (float64, bool) {
	if !q.SlideshowOnly() || n <= 0 {
		return 0, false
	}
	dur, _, loop := q.Visual.SlideTiming()
	if loop {
		return 0, false
	}
	return float64(n) * dur, true
}

// SlideAt tells which image a slideshow of n images shows at
// position pos (seconds from the start of the voice): cur, the next (-1 if
// there is none) and the progress of the crossfade toward it (0…1, 0 = no
// crossfade). The crossfade occupies the end of cur's interval.
func SlideAt(pos float64, n int, dur, xf float64, loop bool) (cur, next int, x float64) {
	if n <= 0 || dur <= 0 {
		return -1, -1, 0
	}
	if pos < 0 || math.IsNaN(pos) {
		pos = 0
	}
	k := int(math.Floor(pos / dur))
	t := pos - float64(k)*dur
	switch {
	case loop:
		cur, next = k%n, (k+1)%n
	case k >= n-1:
		return n - 1, -1, 0 // the last one stays
	default:
		cur, next = k, k+1
	}
	if n == 1 {
		return cur, -1, 0
	}
	if xf > 0 && t > dur-xf {
		x = min((t-(dur-xf))/xf, 1)
	}
	return cur, next, x
}

// SlideshowImages returns the images of folder dir (without
// subfolders or hidden files), in natural name order.
func SlideshowImages(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || strings.HasPrefix(n, ".") || VisualKindOf(n) != VisualImage {
			continue
		}
		names = append(names, n)
	}
	slices.SortFunc(names, naturalCompare)
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = filepath.Join(dir, n)
	}
	return out, nil
}

// naturalCompare compares two names case-insensitively,
// with digit sequences compared as numbers ("2" before "10").
func naturalCompare(a, b string) int {
	a, b = strings.ToLower(a), strings.ToLower(b)
	digit := func(c byte) bool { return c >= '0' && c <= '9' }
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if digit(a[i]) && digit(b[j]) {
			si, sj := i, j
			for i < len(a) && digit(a[i]) {
				i++
			}
			for j < len(b) && digit(b[j]) {
				j++
			}
			x, y := strings.TrimLeft(a[si:i], "0"), strings.TrimLeft(b[sj:j], "0")
			if len(x) != len(y) {
				return len(x) - len(y)
			}
			if c := strings.Compare(x, y); c != 0 {
				return c
			}
			continue
		}
		if a[i] != b[j] {
			return int(a[i]) - int(b[j])
		}
		i, j = i+1, j+1
	}
	if c := (len(a) - i) - (len(b) - j); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}
