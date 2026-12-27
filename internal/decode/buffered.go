package decode

import (
	"bufio"
	"io"
	"os"
)

// fileBufferSize è il buffer di lettura dei file audio.
const fileBufferSize = 64 << 10

// bufferedFile è un file con buffer di lettura che resta un io.Seeker. Serve
// perché i decoder leggono a pezzi piccoli: go-mp3 legge 4 byte per
// intestazione e, quando perde la sincronia su un tratto rovinato, cerca il
// frame successivo un byte alla volta. Senza buffer ogni lettura è una
// chiamata al sistema: su un file danneggiato aprire o misurare può durare
// minuti.
type bufferedFile struct {
	f   *os.File
	r   *bufio.Reader
	pos int64 // posizione logica (letta dal chiamante)
}

func newBufferedFile(f *os.File) *bufferedFile {
	return &bufferedFile{f: f, r: bufio.NewReaderSize(f, fileBufferSize)}
}

// Read riempie p per intero, come un file su disco, finché non arriva la fine:
// il decoder WAV di beep fa una sola Read e scambia una lettura corta per la
// fine del file (o spezza un frame a metà).
func (b *bufferedFile) Read(p []byte) (int, error) {
	n, err := io.ReadFull(b.r, p)
	b.pos += int64(n)
	if err == io.ErrUnexpectedEOF { // pezzo finale: la fine arriva alla prossima Read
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
	default: // SeekEnd: lo risolve il file
		n, err := b.f.Seek(offset, whence)
		if err != nil {
			return b.pos, err
		}
		b.pos = n
		b.r.Reset(b.f)
		return n, nil
	}
	// Dentro il buffer si salta in avanti senza toccare il file.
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
