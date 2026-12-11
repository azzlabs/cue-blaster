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
// indicata o, se non c'è (più), la prima. nil se lo show non ne ha.
func (s *Show) OutputOf(q *Cue) *VideoOutput {
	if q.Visual == nil || len(s.Settings.VideoOutputs) == 0 {
		return nil
	}
	if q.Visual.Output != nil {
		if o, _ := s.VideoOutput(*q.Visual.Output); o != nil {
			return o
		}
	}
	return &s.Settings.VideoOutputs[0]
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
