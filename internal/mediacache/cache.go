// Package mediacache gestisce la cache dei media derivati, cioè l'audio
// estratto dai video (vedi specs/08-video.md#audio-dei-video): un WAV per
// file sorgente, identificato da percorso assoluto, dimensione e data, con un
// limite di spazio oltre il quale si eliminano i file usati meno di recente.
package mediacache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// DefaultLimit è il limite di default della cache (5 GB).
const DefaultLimit int64 = 5 << 30

// Entry descrive l'audio estratto da un file.
type Entry struct {
	// Audio è il WAV estratto; "" se il file non ha audio.
	Audio string `json:"-"`
	// Duration è la durata del media sorgente (secondi; 0 se sconosciuta).
	Duration float64 `json:"duration"`
	HasAudio bool    `json:"has_audio"`
	Source   string  `json:"source"`
}

// Cache è una cartella di media derivati.
type Cache struct {
	dir string

	mu    sync.Mutex
	limit int64
}

// DefaultDir restituisce la cartella della cache nella cache dell'utente.
func DefaultDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "cue-blaster", "media"), nil
}

// Open apre (creandola se serve) una cache in dir con il limite indicato
// (byte; ≤ 0 = DefaultLimit).
func Open(dir string, limit int64) (*Cache, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = DefaultLimit
	}
	return &Cache{dir: dir, limit: limit}, nil
}

// Dir restituisce la cartella della cache.
func (c *Cache) Dir() string { return c.dir }

// SetLimit cambia il limite e libera spazio se serve.
func (c *Cache) SetLimit(limit int64) {
	c.mu.Lock()
	if limit <= 0 {
		limit = DefaultLimit
	}
	c.limit = limit
	c.mu.Unlock()
	c.Trim("")
}

// Limit restituisce il limite.
func (c *Cache) Limit() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.limit
}

// Key calcola la chiave di un file sorgente (percorso assoluto, dimensione e
// data di modifica). ok è false se il file non esiste.
func Key(src string) (string, bool) {
	abs, err := filepath.Abs(src)
	if err != nil {
		return "", false
	}
	fi, err := os.Stat(abs)
	if err != nil || fi.IsDir() {
		return "", false
	}
	h := sha256.Sum256(fmt.Appendf(nil, "%s\x00%d\x00%d", abs, fi.Size(), fi.ModTime().UnixNano()))
	return hex.EncodeToString(h[:16]), true
}

// AudioPath restituisce dove va il WAV per la chiave.
func (c *Cache) AudioPath(key string) string { return filepath.Join(c.dir, key+".wav") }

func (c *Cache) metaPath(key string) string { return filepath.Join(c.dir, key+".json") }

// Lookup cerca l'audio estratto di src. Segna la voce come usata adesso.
func (c *Cache) Lookup(src string) (Entry, bool) {
	key, ok := Key(src)
	if !ok {
		return Entry{}, false
	}
	b, err := os.ReadFile(c.metaPath(key))
	if err != nil {
		return Entry{}, false
	}
	var e Entry
	if json.Unmarshal(b, &e) != nil {
		return Entry{}, false
	}
	now := time.Now()
	_ = os.Chtimes(c.metaPath(key), now, now)
	if e.HasAudio {
		e.Audio = c.AudioPath(key)
		if _, err := os.Stat(e.Audio); err != nil {
			return Entry{}, false // WAV eliminato a mano
		}
		_ = os.Chtimes(e.Audio, now, now)
	}
	return e, true
}

// Extractor estrae l'audio di src in dst (WAV) e restituisce durata e
// presenza dell'audio; senza audio non scrive dst.
type Extractor func(src, dst string, progress func(float64)) (duration float64, hasAudio bool, err error)

// Fill estrae l'audio di src con x e registra il risultato. Il WAV viene
// scritto in un file temporaneo e rinominato alla fine, così un'estrazione
// interrotta non lascia voci a metà.
func (c *Cache) Fill(src string, x Extractor, progress func(float64)) (Entry, error) {
	key, ok := Key(src)
	if !ok {
		return Entry{}, fmt.Errorf("%s: %w", src, os.ErrNotExist)
	}
	abs, _ := filepath.Abs(src)
	final := c.AudioPath(key)
	tmp := filepath.Join(c.dir, key+".part.wav")
	_ = os.Remove(tmp)
	dur, hasAudio, err := x(src, tmp, progress)
	if err != nil {
		_ = os.Remove(tmp)
		return Entry{}, err
	}
	e := Entry{Duration: dur, HasAudio: hasAudio, Source: abs}
	if hasAudio {
		if err := os.Rename(tmp, final); err != nil {
			_ = os.Remove(tmp)
			return Entry{}, err
		}
		e.Audio = final
	}
	b, _ := json.Marshal(e)
	if err := os.WriteFile(c.metaPath(key), b, 0o644); err != nil {
		return Entry{}, err
	}
	c.Trim(key)
	return e, nil
}

type file struct {
	key   string
	size  int64
	mtime time.Time
}

// files raggruppa i file della cache per chiave.
func (c *Cache) files() ([]file, error) {
	ents, err := os.ReadDir(c.dir)
	if err != nil {
		return nil, err
	}
	byKey := map[string]*file{}
	for _, de := range ents {
		name := de.Name()
		key, _, ok := strings.Cut(name, ".")
		if !ok || strings.Contains(name, ".part.") {
			continue
		}
		fi, err := de.Info()
		if err != nil {
			continue
		}
		f := byKey[key]
		if f == nil {
			f = &file{key: key}
			byKey[key] = f
		}
		f.size += fi.Size()
		if fi.ModTime().After(f.mtime) {
			f.mtime = fi.ModTime()
		}
	}
	out := make([]file, 0, len(byKey))
	for _, f := range byKey {
		out = append(out, *f)
	}
	return out, nil
}

// Size restituisce lo spazio occupato (byte).
func (c *Cache) Size() int64 {
	fs, _ := c.files()
	var n int64
	for _, f := range fs {
		n += f.size
	}
	return n
}

// Trim elimina le voci usate meno di recente finché la cache sta nel limite.
// keep non viene mai eliminata (l'ultima estratta).
func (c *Cache) Trim(keep string) {
	limit := c.Limit()
	fs, err := c.files()
	if err != nil {
		return
	}
	var total int64
	for _, f := range fs {
		total += f.size
	}
	slices.SortFunc(fs, func(a, b file) int { return a.mtime.Compare(b.mtime) })
	for _, f := range fs {
		if total <= limit {
			return
		}
		if f.key == keep {
			continue
		}
		c.remove(f.key)
		total -= f.size
	}
}

func (c *Cache) remove(key string) {
	_ = os.Remove(c.AudioPath(key))
	_ = os.Remove(c.metaPath(key))
}

// Clear svuota la cache. keep sono le chiavi da conservare (audio in uso).
func (c *Cache) Clear(keep ...string) error {
	fs, err := c.files()
	if err != nil {
		return err
	}
	var errs []error
	for _, f := range fs {
		if slices.Contains(keep, f.key) {
			continue
		}
		c.remove(f.key)
		if _, err := os.Stat(c.AudioPath(f.key)); err == nil {
			errs = append(errs, i18n.Errorf("err.cache_not_deleted", f.key))
		}
	}
	return errors.Join(errs...)
}
