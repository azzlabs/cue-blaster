// Package decode apre i file audio e li trasforma in PCM stereo float32
// interleaved alla frequenza di campionamento richiesta (quella del
// dispositivo). Formati: WAV, MP3, FLAC, OGG Vorbis.
//
// Le sorgenti si aprono da un percorso oppure da un qualsiasi io.ReadSeeker
// (in v2 lo slave decodifica da HTTP a intervalli, vedi specs/09-rete.md).
package decode

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/flac"
	"github.com/gopxl/beep/v2/mp3"
	"github.com/gopxl/beep/v2/vorbis"
	"github.com/gopxl/beep/v2/wav"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Channels è il numero di canali delle sorgenti (sempre stereo).
const Channels = 2

// resampleQuality è la qualità del ricampionatore di beep (interpolazione di
// Lagrange su 2·q punti). 6 è un buon compromesso per musica, e gira nella
// goroutine di lettura, non nel thread audio.
const resampleQuality = 6

// monoGain: un file mono viene duplicato su L e R a −3 dB (legge panoramica a
// potenza costante, vedi specs/03-motore-audio.md#dispositivo).
var monoGain = math.Pow(10, -3.0/20)

// Format identifica il formato di un file.
type Format string

// Formati supportati.
const (
	WAV    Format = "wav"
	MP3    Format = "mp3"
	FLAC   Format = "flac"
	Vorbis Format = "ogg"
)

// ErrUnsupported indica un formato non riconosciuto.
var ErrUnsupported = i18n.NewError("err.unsupported_format")

// ErrCorrupt indica un file danneggiato: il decoder ha dato un errore a metà
// file, è andato in panic o non avanza più. I decoder di beep (go-mp3,
// mewkiz/flac, wav) possono andare in panic su dati rovinati: qui il panic
// diventa un errore, così non fa cadere l'app (le letture girano in
// goroutine).
var ErrCorrupt = i18n.NewError("err.corrupt")

// maxEmptyReads è quante letture di fila senza frame (e senza errore) si
// accettano prima di considerare il decoder bloccato.
const maxEmptyReads = 8

// recovered trasforma un panic del decoder in ErrCorrupt (da usare con defer).
func recovered(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("%w (%v)", ErrCorrupt, r)
	}
}

// Info descrive il file originale.
type Info struct {
	Format     Format
	SampleRate int   // frequenza del file
	Channels   int   // canali del file
	Frames     int64 // durata in frame alla frequenza del file
}

// Duration restituisce la durata del file in secondi.
func (i Info) Duration() float64 {
	if i.SampleRate == 0 {
		return 0
	}
	return float64(i.Frames) / float64(i.SampleRate)
}

// Source è un flusso PCM già convertito. Non è sicuro per l'uso concorrente:
// lo usa una sola goroutine di lettura.
type Source interface {
	// Read riempie dst (interleaved stereo) e restituisce i frame scritti.
	// A fine file restituisce io.EOF (eventualmente con n > 0).
	Read(dst []float32) (frames int, err error)
	// SeekFrame si posiziona al frame indicato (alla frequenza di uscita).
	SeekFrame(frame int64) error
	// Len restituisce la durata in frame alla frequenza di uscita.
	Len() int64
	// Info descrive il file originale.
	Info() Info
	Close() error
}

// SupportedExtensions elenca le estensioni accettate (minuscole, con il punto).
func SupportedExtensions() []string { return []string{".wav", ".mp3", ".flac", ".ogg", ".oga"} }

// FormatFromPath ricava il formato dall'estensione.
func FormatFromPath(path string) (Format, bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".wav", ".wave":
		return WAV, true
	case ".mp3":
		return MP3, true
	case ".flac":
		return FLAC, true
	case ".ogg", ".oga":
		return Vorbis, true
	}
	return "", false
}

// Sniff riconosce il formato dai primi byte.
func Sniff(head []byte) (Format, bool) {
	switch {
	case len(head) >= 12 && bytes.Equal(head[:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WAVE")):
		return WAV, true
	case len(head) >= 4 && bytes.Equal(head[:4], []byte("fLaC")):
		return FLAC, true
	case len(head) >= 4 && bytes.Equal(head[:4], []byte("OggS")):
		return Vorbis, true
	case len(head) >= 3 && bytes.Equal(head[:3], []byte("ID3")):
		return MP3, true
	case len(head) >= 2 && head[0] == 0xFF && head[1]&0xE0 == 0xE0:
		return MP3, true
	}
	return "", false
}

// Open apre un file. Il formato viene riconosciuto dal contenuto e, in
// mancanza, dall'estensione. outRate ≤ 0 = frequenza del file.
func Open(path string, outRate int) (Source, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	head := make([]byte, 12)
	n, _ := io.ReadFull(f, head)
	format, ok := Sniff(head[:n])
	if !ok {
		format, ok = FormatFromPath(path)
	}
	if !ok {
		_ = f.Close()
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), ErrUnsupported)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		_ = f.Close()
		return nil, err
	}
	src, err := OpenReader(newBufferedFile(f), format, outRate)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return src, nil
}

// ReadSeekCloser è ciò che serve per decodificare con seek.
type ReadSeekCloser interface {
	io.ReadSeeker
	io.Closer
}

// OpenReader decodifica da un ReadSeekCloser già aperto. In caso di errore
// rc viene chiuso.
func OpenReader(rc ReadSeekCloser, format Format, outRate int) (Source, error) {
	dec, bf, err := openDecoder(rc, format)
	if err != nil {
		_ = rc.Close()
		return nil, err
	}
	if outRate <= 0 { // frequenza del file, senza ricampionare
		outRate = int(bf.SampleRate)
	}
	if bf.NumChannels < 1 || bf.NumChannels > 2 {
		_ = dec.Close()
		return nil, i18n.Errorf("err.channels", bf.NumChannels, ErrUnsupported)
	}
	s := &beepSource{
		dec:     dec,
		closer:  rc,
		srcRate: int(bf.SampleRate),
		outRate: outRate,
		gain:    1,
		info: Info{
			Format:     format,
			SampleRate: int(bf.SampleRate),
			Channels:   bf.NumChannels,
			Frames:     int64(dec.Len()),
		},
	}
	if bf.NumChannels == 1 {
		s.gain = monoGain
	}
	s.resetStream()
	return s, nil
}

// openDecoder crea il decoder di beep; un panic (intestazione rovinata)
// diventa ErrCorrupt.
func openDecoder(rc ReadSeekCloser, format Format) (dec beep.StreamSeekCloser, bf beep.Format, err error) {
	defer recovered(&err)
	switch format {
	case WAV:
		return wav.Decode(rc)
	case MP3:
		return mp3.Decode(rc)
	case FLAC:
		return flac.Decode(rc)
	case Vorbis:
		return vorbis.Decode(rc)
	}
	return nil, beep.Format{}, ErrUnsupported
}

type beepSource struct {
	dec     beep.StreamSeekCloser
	closer  io.Closer
	stream  beep.Streamer
	srcRate int
	outRate int
	gain    float64
	info    Info
	buf     [][2]float64
}

func (s *beepSource) resetStream() {
	if s.srcRate == s.outRate {
		s.stream = s.dec
		return
	}
	s.stream = beep.Resample(resampleQuality, beep.SampleRate(s.srcRate), beep.SampleRate(s.outRate), s.dec)
}

func (s *beepSource) Info() Info { return s.info }

func (s *beepSource) Len() int64 {
	return s.info.Frames * int64(s.outRate) / int64(s.srcRate)
}

func (s *beepSource) Read(dst []float32) (n int, err error) {
	frames := len(dst) / Channels
	if frames == 0 {
		return 0, nil
	}
	defer recovered(&err)
	if cap(s.buf) < frames {
		s.buf = make([][2]float64, frames)
	}
	buf := s.buf[:frames]
	ok := true
	for empty := 0; ; empty++ {
		n, ok = s.stream.Stream(buf)
		if n > 0 || !ok {
			break
		}
		if empty >= maxEmptyReads { // nessun frame, nessun errore, nessuna fine: bloccato
			return 0, i18n.Errorf("err.decoder_stuck", ErrCorrupt)
		}
	}
	for i := range n {
		dst[2*i] = float32(buf[i][0] * s.gain)
		dst[2*i+1] = float32(buf[i][1] * s.gain)
	}
	if !ok || n < frames {
		if err := s.stream.Err(); err != nil {
			return n, fmt.Errorf("%w: %v", ErrCorrupt, err)
		}
		if err := s.dec.Err(); err != nil {
			return n, fmt.Errorf("%w: %v", ErrCorrupt, err)
		}
		return n, io.EOF
	}
	return n, nil
}

func (s *beepSource) SeekFrame(frame int64) (err error) {
	defer recovered(&err)
	if frame < 0 {
		frame = 0
	}
	src := frame * int64(s.srcRate) / int64(s.outRate)
	if src > s.info.Frames {
		src = s.info.Frames
	}
	if err := s.dec.Seek(int(src)); err != nil {
		return err
	}
	s.resetStream() // il ricampionatore ha stato interno: va ricreato
	return nil
}

func (s *beepSource) Close() error {
	err := s.dec.Close()
	if s.closer != nil {
		if cerr := s.closer.Close(); err == nil && !errors.Is(cerr, os.ErrClosed) {
			err = cerr
		}
	}
	return err
}
