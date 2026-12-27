package decode

import (
	"bufio"
	"io"
	"os"
)

// fileBufferSize is the read buffer for audio files.
const fileBufferSize = 64 << 10

// bufferedFile is a file with a read buffer that is still an io.Seeker. It is needed
// because decoders read in small pieces: go-mp3 reads 4 bytes per
// header and, when it loses sync on a corrupted stretch, looks for the
// next frame one byte at a time. Without a buffer every read is a
// system call: on a damaged file opening or measuring can take
// minutes.
type bufferedFile struct {
	f   *os.File
	r   *bufio.Reader
	pos int64 // logical position (read by the caller)
}

func newBufferedFile(f *os.File) *bufferedFile {
	return &bufferedFile{f: f, r: bufio.NewReaderSize(f, fileBufferSize)}
}

// Read fills p entirely, like a file on disk, until the end arrives:
// beep's WAV decoder does a single Read and mistakes a short read for the
// end of the file (or splits a frame in half).
func (b *bufferedFile) Read(p []byte) (int, error) {
	n, err := io.ReadFull(b.r, p)
	b.pos += int64(n)
	if err == io.ErrUnexpectedEOF { // final piece: the end comes with the next Read
		err = nil
	}
	return n, err
}

func (b *bufferedFile) Seek(offset int64, whence int) (int64, error) {
	var target int64
	switch whence {
	case io.SeekStart:
		target = offset
	case io.SeekCurrent:
		target = b.pos + offset
	default: // SeekEnd: the file resolves it
		n, err := b.f.Seek(offset, whence)
		if err != nil {
			return b.pos, err
		}
		b.pos = n
		b.r.Reset(b.f)
		return n, nil
	}
	// Inside the buffer we skip forward without touching the file.
	if d := target - b.pos; d >= 0 && d <= int64(b.r.Buffered()) {
		_, _ = b.r.Discard(int(d))
		b.pos = target
		return target, nil
	}
	n, err := b.f.Seek(target, io.SeekStart)
	if err != nil {
		return b.pos, err
	}
	b.pos = n
	b.r.Reset(b.f)
	return n, nil
}

func (b *bufferedFile) Close() error { return b.f.Close() }
