// Package decode opens audio files and turns them into interleaved stereo
// float32 PCM at the requested sample rate (that of the
// device). Formats: WAV, MP3, FLAC, OGG Vorbis.
//
// Sources are opened from a path or from any io.ReadSeeker
// (in v2 the slave decodes from HTTP ranges, see specs/09-network.md).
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

// Channels is the number of channels of the sources (always stereo).
const Channels = 2

// resampleQuality is the quality of beep's resampler (Lagrange
// interpolation over 2·q points). 6 is a good compromise for music, and it runs in the
// reader goroutine, not in the audio thread.
const resampleQuality = 6

// monoGain: a mono file is duplicated on L and R at −3 dB (constant-power
// pan law, see specs/03-audio-engine.md#device).
var monoGain = math.Pow(10, -3.0/20)

// Format identifies the format of a file.
type Format string

// Supported formats.
const (
	WAV    Format = "wav"
	MP3    Format = "mp3"
	FLAC   Format = "flac"
	Vorbis Format = "ogg"
)

// ErrUnsupported reports an unrecognized format.
var ErrUnsupported = i18n.NewError("err.unsupported_format")

// ErrCorrupt reports a damaged file: the decoder gave an error halfway through the
// file, panicked or no longer advances. beep's decoders (go-mp3,
// mewkiz/flac, wav) can panic on corrupted data: here the panic
// becomes an error, so it does not bring down the app (reads run in
// goroutines).
var ErrCorrupt = i18n.NewError("err.corrupt")

// maxEmptyReads is how many consecutive reads without frames (and without error) are
// accepted before considering the decoder stuck.
const maxEmptyReads = 8

// recovered turns a decoder panic into ErrCorrupt (to be used with defer).
func recovered(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("%w (%v)", ErrCorrupt, r)
	}
}

// Info describes the original file.
type Info struct {
	Format     Format
	SampleRate int   // file sample rate
	Channels   int   // file channels
	Frames     int64 // duration in frames at the file sample rate
}

// Duration returns the file duration in seconds.
func (i Info) Duration() float64 {
	if i.SampleRate == 0 {
		return 0
	}
	return float64(i.Frames) / float64(i.SampleRate)
}

// Source is an already converted PCM stream. It is not safe for concurrent use:
// a single reader goroutine uses it.
type Source interface {
	// Read fills dst (interleaved stereo) and returns the frames written.
	// At end of file it returns io.EOF (possibly with n > 0).
	Read(dst []float32) (frames int, err error)
	// SeekFrame moves to the given frame (at the output rate).
	SeekFrame(frame int64) error
	// Len returns the duration in frames at the output rate.
	Len() int64
	// Info describes the original file.
	Info() Info
	Close() error
}

// SupportedExtensions lists the accepted extensions (lowercase, with the dot).
func SupportedExtensions() []string { return []string{".wav", ".mp3", ".flac", ".ogg", ".oga"} }

// FormatFromPath derives the format from the extension.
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

// Sniff recognizes the format from the first bytes.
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

// Open opens a file. The format is recognized from the content and,
// failing that, from the extension. outRate ≤ 0 = file sample rate.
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

// ReadSeekCloser is what is needed to decode with seeking.
type ReadSeekCloser interface {
	io.ReadSeeker
	io.Closer
}

// OpenReader decodes from an already open ReadSeekCloser. On error
// rc is closed.
func OpenReader(rc ReadSeekCloser, format Format, outRate int) (Source, error) {
	dec, bf, err := openDecoder(rc, format)
	if err != nil {
		_ = rc.Close()
		return nil, err
	}
	if outRate <= 0 { // file sample rate, without resampling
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

// openDecoder creates the beep decoder; a panic (corrupted header)
// becomes ErrCorrupt.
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
		if empty >= maxEmptyReads { // no frames, no error, no end: stuck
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
	s.resetStream() // the resampler has internal state: it must be recreated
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
