package show

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Cue visive e finestre di uscita (vedi specs/08-video.md).

// Valori di Visual.Kind.
const (
	VisualImage     = "image"
	VisualVideo     = "video"
	VisualSlideshow = "slideshow" // M11f: le immagini di una cartella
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
	// Slideshow (M11f), senza e con file audio.
	KindSlideshow      = "slideshow"
	KindSlideshowAudio = "slideshow_audio"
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

// ImageOnly dice se la cue è un'immagine senza audio: la sua durata è
// image_duration o infinita.
func (q *Cue) ImageOnly() bool { return q.Kind() == KindImage }

// SlideshowOnly dice se la cue è uno slideshow senza audio.
func (q *Cue) SlideshowOnly() bool { return q.Kind() == KindSlideshow }

// IsSlideshow dice se il visivo della cue è uno slideshow (con o senza audio).
func (q *Cue) IsSlideshow() bool { return q.Visual != nil && q.Visual.Kind == VisualSlideshow }

// SilentVisual dice se la cue è un visivo senza traccia audio propria
// (immagine o slideshow senza audio): nel motore suona un silenzio, senza
// loop, volume né taglio.
func (q *Cue) SilentVisual() bool { k := q.Kind(); return k == KindImage || k == KindSlideshow }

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

// ---------------------------------------------------------------- slideshow (M11f)

// Tempi dello slideshow (vedi specs/08-video.md#slideshow-m11f).
const (
	DefaultSlideDuration  = 5.0
	MinSlideDuration      = 0.5
	DefaultSlideCrossfade = 1.0
)

// NewSlideshowCue crea una cue slideshow sulla cartella dir con i default
// dello show e d.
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

// SlideTiming restituisce tempo per immagine, dissolvenza incrociata (al
// massimo metà del tempo) e ricomincio alla fine, con i default.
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

// SlideshowDuration è la durata di uno slideshow senza audio di n immagini:
// false se va in loop (finché non viene fermato) o se non ha immagini.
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

// SlideAt dice quale immagine mostra uno slideshow di n immagini alla
// posizione pos (secondi dall'inizio della voce): cur, la successiva (-1 se
// non ce n'è) e l'avanzamento della dissolvenza verso di lei (0…1, 0 = nessuna
// dissolvenza). La dissolvenza occupa la fine dell'intervallo di cur.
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
		return n - 1, -1, 0 // l'ultima resta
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

// SlideshowImages restituisce le immagini della cartella dir (senza
// sottocartelle né file nascosti), in ordine naturale di nome.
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

// naturalCompare confronta due nomi senza distinguere maiuscole e minuscole,
// con le sequenze di cifre confrontate come numeri ("2" prima di "10").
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
