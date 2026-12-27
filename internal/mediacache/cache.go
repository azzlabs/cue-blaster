// Package mediacache manages the cache of derived media, i.e. the audio
// extracted from videos (see specs/08-video.md#video-audio): one WAV per
// source file, identified by absolute path, size and date, with a
// space limit beyond which the least recently used files are deleted.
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

// DefaultLimit is the default cache limit (5 GB).
const DefaultLimit int64 = 5 << 30

// Entry describes the audio extracted from a file.
type Entry struct {
	// Audio is the extracted WAV; "" if the file has no audio.
	Audio string `json:"-"`
	// Duration is the duration of the source media (seconds; 0 if unknown).
	Duration float64 `json:"duration"`
	HasAudio bool    `json:"has_audio"`
	Source   string  `json:"source"`
}

// Cache is a folder of derived media.
type Cache struct {
	dir string

	mu    sync.Mutex
	limit int64
}

// DefaultDir returns the cache folder inside the user cache.
func DefaultDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "cue-blaster", "media"), nil
}

// Open opens (creating it if needed) a cache in dir with the given limit
// (bytes; ≤ 0 = DefaultLimit).
func Open(dir string, limit int64) (*Cache, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = DefaultLimit
	}
	return &Cache{dir: dir, limit: limit}, nil
}

// Dir returns the cache folder.
func (c *Cache) Dir() string { return c.dir }

// SetLimit changes the limit and frees space if needed.
func (c *Cache) SetLimit(limit int64) {
	c.mu.Lock()
	if limit <= 0 {
		limit = DefaultLimit
	}
	c.limit = limit
	c.mu.Unlock()
	c.Trim("")
}

// Limit returns the limit.
func (c *Cache) Limit() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.limit
}

// Key computes the key of a source file (absolute path, size and
// modification date). ok is false if the file does not exist.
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

// AudioPath returns where the WAV for the key goes.
func (c *Cache) AudioPath(key string) string { return filepath.Join(c.dir, key+".wav") }

func (c *Cache) metaPath(key string) string { return filepath.Join(c.dir, key+".json") }

// Lookup looks for the extracted audio of src. It marks the entry as used now.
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
			return Entry{}, false // WAV deleted by hand
		}
		_ = os.Chtimes(e.Audio, now, now)
	}
	return e, true
}

// Extractor extracts the audio of src into dst (WAV) and returns duration and
// presence of audio; without audio it does not write dst.
type Extractor func(src, dst string, progress func(float64)) (duration float64, hasAudio bool, err error)

// Fill extracts the audio of src with x and records the result. The WAV is
// written to a temporary file and renamed at the end, so an interrupted
// extraction does not leave half-done entries.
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

// files groups the cache files by key.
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

// Size returns the space used (bytes).
func (c *Cache) Size() int64 {
	fs, _ := c.files()
	var n int64
	for _, f := range fs {
		n += f.size
	}
	return n
}

// Trim deletes the least recently used entries until the cache fits the limit.
// keep is never deleted (the last one extracted).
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

// Clear empties the cache. keep are the keys to preserve (audio in use).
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
