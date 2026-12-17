package show

import (
	"path/filepath"
	"slices"
	"strings"
)

// Cue visive e finestre di uscita (vedi specs/08-video.md).

// Valori di Visual.Kind.
const (
	VisualImage = "image"
	VisualVideo = "video"
)

// Adattamento dei visivi alla finestra (VideoOutput.Fit, Visual.Fit).
const (
	FitContain = "contain" // bande nere
	FitCover   = "cover"   // riempie tagliando
	FitStretch = "stretch" // deforma
)

// Fits elenca gli adattamenti nell'ordine dell'interfaccia.
var Fits = []string{FitContain, FitCover, FitStretch}

// Tipi di cue (CueKind).
const (
	KindAudio      = "audio"
	KindImage      = "image"
	KindVideo      = "video"
	KindImageAudio = "image_audio"
)

// Default della geometria di una finestra di uscita in modalità finestra.
const (
	DefaultOutputWidth  = 960
	DefaultOutputHeight = 540
)

var (
	imageExts = []string{".png", ".jpg", ".jpeg", ".webp", ".bmp", ".gif"}
	videoExts = []string{".mp4", ".m4v", ".mov", ".mkv", ".webm", ".avi", ".mpg", ".mpeg", ".mts", ".m2ts", ".wmv", ".ogv"}
)

// ImageExtensions elenca le estensioni delle immagini (minuscole, con il punto).
func ImageExtensions() []string { return slices.Clone(imageExts) }

// VideoExtensions elenca le estensioni dei video.
func VideoExtensions() []string { return slices.Clone(videoExts) }

// VisualKindOf restituisce il tipo di visivo di un file dall'estensione ("" se
// non è un'immagine né un video).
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

// NewVisualCue crea una cue immagine o video con i default dello show e d.
// Un'immagine senza audio non va in loop (non avrebbe senso).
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

// NewVideoOutput crea la definizione di una finestra di uscita (fit "" =
// contain).
func NewVideoOutput(name, fit string) VideoOutput {
	if !slices.Contains(Fits, fit) {
		fit = FitContain
	}
	return VideoOutput{ID: NewID(), Name: name, Fit: fit, OpenOnLoad: true}
}

// HasAudioFile dice se la cue ha un file audio.
func (q *Cue) HasAudioFile() bool { return q.AudioFile != nil && *q.AudioFile != "" }

// HasAudioTrack dice se la cue ha una traccia audio vera: un file audio o
// l'audio di un video (se lo usa). Le immagini senza audio e i video che non
// ne usano l'audio suonano un silenzio.
func (q *Cue) HasAudioTrack() bool {
	return q.HasAudioFile() || (q.Kind() == KindVideo && q.Visual.UseVideoAudio)
}

// Kind restituisce il tipo della cue.
func (q *Cue) Kind() string {
	switch {
	case q.Visual == nil:
		return KindAudio
	case q.Visual.Kind == VisualVideo:
		return KindVideo
	case q.HasAudioFile():
		return KindImageAudio
	default:
		return KindImage
	}
}

// ImageOnly dice se la cue è un'immagine senza audio: la sua durata è
// image_duration o infinita.
func (q *Cue) ImageOnly() bool { return q.Kind() == KindImage }

// VideoOutput trova una finestra di uscita per id.
func (s *Show) VideoOutput(id string) (*VideoOutput, int) {
	for i := range s.Settings.VideoOutputs {
		if s.Settings.VideoOutputs[i].ID == id {
			return &s.Settings.VideoOutputs[i], i
		}
	}
	return nil, -1
}

// OutputOf restituisce la finestra su cui va il visivo della cue: quella
// indicata o, se non c'è (più), la prima; se è uno specchio, il suo
// originale. nil se lo show non ne ha.
func (s *Show) OutputOf(q *Cue) *VideoOutput {
	if q.Visual == nil || len(s.Settings.VideoOutputs) == 0 {
		return nil
	}
	return s.OutputOrFirst(q.Visual.Output)
}

// OutputOrFirst restituisce la finestra id (l'originale, se è uno
// specchio) o, se id è nil o non c'è, la prima finestra non specchio. nil se
// lo show non ha finestre.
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

// IsMirror dice se la finestra è specchio di un'altra.
func (o *VideoOutput) IsMirror() bool { return o.MirrorOf != nil && *o.MirrorOf != "" }

// RootOutput restituisce la finestra di cui o mostra i visivi: l'originale
// per uno specchio, o stessa altrimenti.
func (s *Show) RootOutput(o *VideoOutput) *VideoOutput {
	if o != nil && o.IsMirror() {
		if r, _ := s.VideoOutput(*o.MirrorOf); r != nil {
			return r
		}
	}
	return o
}

// MirrorsOf restituisce gli ID degli specchi della finestra id.
func (s *Show) MirrorsOf(id string) []string {
	var out []string
	for _, o := range s.Settings.VideoOutputs {
		if o.IsMirror() && *o.MirrorOf == id {
			out = append(out, o.ID)
		}
	}
	return out
}

// normalizeMirrors toglie i riferimenti non validi: a sé stessa, a una
// finestra che non c'è, a uno specchio (niente catene).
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

// FitOf restituisce l'adattamento effettivo del visivo della cue.
func (s *Show) FitOf(q *Cue) string {
	if q.Visual != nil && q.Visual.Fit != nil && *q.Visual.Fit != "" {
		return *q.Visual.Fit
	}
	if o := s.OutputOf(q); o != nil && o.Fit != "" {
		return o.Fit
	}
	return FitContain
}

// ---------------------------------------------------------------- inquadratura e luminosità

// Limiti dell'inquadratura (vedi specs/08-video.md#inquadratura-e-luminosità).
const (
	MinZoom   = 0.1
	MaxZoom   = 10.0
	MaxOffset = 1.0 // spostamento massimo, in frazioni della finestra
)

// Framing è l'inquadratura di un visivo nella finestra, applicata dopo
// l'adattamento: X e Y spostano (frazioni di larghezza e altezza, positivo a
// destra e in basso), Zoom scala attorno al centro.
type Framing struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Zoom float64 `json:"zoom"`
}

// DefaultFraming è il visivo centrato al 100 %.
var DefaultFraming = Framing{Zoom: 1}

// Clamp riporta l'inquadratura nei limiti (zoom 0 o non valido = 1).
func (f Framing) Clamp() Framing {
	ok := func(v float64) bool { return v == v && v-v == 0 } // né NaN né ±Inf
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

// Rect restituisce il rettangolo del visivo in frazioni della finestra
// (origine in alto a sinistra): la finestra scalata di Zoom attorno al
// centro e spostata di X, Y.
func (f Framing) Rect() (x, y, w, h float64) {
	w, h = f.Zoom, f.Zoom
	return (1-w)/2 + f.X, (1-h)/2 + f.Y, w, h
}

// ClampBrightness riporta una luminosità in 0…1 (NaN = 1).
func ClampBrightness(b float64) float64 {
	if b != b {
		return 1
	}
	return min(max(b, 0), 1)
}

// FramingOf restituisce l'inquadratura effettiva del visivo della cue: la
// sua, o quella della finestra, o quella predefinita.
func (s *Show) FramingOf(q *Cue) Framing {
	if q.Visual != nil && q.Visual.Framing != nil {
		return *q.Visual.Framing
	}
	if o := s.OutputOf(q); o != nil {
		return o.FramingOrDefault()
	}
	return DefaultFraming
}

// FramingOrDefault restituisce l'inquadratura predefinita della finestra.
func (o *VideoOutput) FramingOrDefault() Framing {
	if o.Framing != nil {
		return *o.Framing
	}
	return DefaultFraming
}

// BrightnessOf restituisce la luminosità massima del visivo della cue.
func BrightnessOf(q *Cue) float64 {
	if q.Visual != nil && q.Visual.Brightness != nil {
		return *q.Visual.Brightness
	}
	return 1
}
