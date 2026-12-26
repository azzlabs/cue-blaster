package show

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Extension è l'estensione dei file di show.
const Extension = ".cueshow"

// ErrTooNew indica un file scritto da una versione più recente dell'app.
var ErrTooNew = errors.New("file creato da una versione più recente di Cue Blaster")

// migrations[v] porta un documento dalla versione v alla v+1. Lavora sul JSON
// generico, così le vecchie strutture non servono più nel codice.
var migrations = map[int]func(doc map[string]any) error{}

// Load legge uno show da file, applicando le migrazioni del formato.
func Load(path string) (*Show, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Parse decodifica uno show.
func Parse(data []byte) (*Show, error) {
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("file di show non valido: %w", err)
	}
	if head.Version > FormatVersion {
		return nil, fmt.Errorf("%w (formato %d, supportato fino a %d)", ErrTooNew, head.Version, FormatVersion)
	}
	if head.Version < 1 {
		return nil, fmt.Errorf("file di show non valido: versione %d", head.Version)
	}
	if head.Version < FormatVersion {
		var doc map[string]any
		if err := json.Unmarshal(data, &doc); err != nil {
			return nil, err
		}
		for v := head.Version; v < FormatVersion; v++ {
			m, ok := migrations[v]
			if !ok {
				return nil, fmt.Errorf("migrazione dal formato %d mancante", v)
			}
			if err := m(doc); err != nil {
				return nil, fmt.Errorf("migrazione dal formato %d: %w", v, err)
			}
		}
		doc["version"] = FormatVersion
		migrated, err := json.Marshal(doc)
		if err != nil {
			return nil, err
		}
		data = migrated
	}
	var s Show
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("file di show non valido: %w", err)
	}
	s.normalize()
	return &s, nil
}

// normalize completa i campi mancanti, così il resto del codice non deve
// controllare i nil.
func (s *Show) normalize() {
	if s.ID == "" {
		s.ID = NewID()
	}
	if s.Settings.VideoOutputs == nil {
		s.Settings.VideoOutputs = []VideoOutput{}
	}
	for i := range s.Settings.VideoOutputs {
		o := &s.Settings.VideoOutputs[i]
		if o.ID == "" {
			o.ID = NewID()
		}
		if o.Fit == "" {
			o.Fit = FitContain
		}
		o.Framing = o.Framing.normalized()
	}
	s.normalizeMirrors()
	for _, c := range s.Collections {
		if c.ID == "" {
			c.ID = NewID()
		}
		if c.Cues == nil {
			c.Cues = []*Cue{}
		}
		for _, q := range c.Cues {
			if q.ID == "" {
				q.ID = NewID()
			}
			if q.Follow == "" {
				q.Follow = FollowNone
			}
			if q.FadeCurve == "" {
				q.FadeCurve = "equal_power"
			}
			if q.MIDIOut != nil {
				q.MIDIOut.Normalize()
			}
			if v := q.Visual; v != nil {
				if v.Kind == "" {
					v.Kind = VisualKindOf(v.File)
				}
				v.Framing = v.Framing.normalized()
				if b := v.Brightness; b != nil {
					x := ClampBrightness(*b)
					v.Brightness = &x
				}
			}
		}
	}
}

// Save scrive lo show in modo atomico (file temporaneo + rinomina). I
// percorsi dei media dentro la cartella dello show diventano relativi.
func Save(s *Show, path string) error {
	out := s.Clone()
	out.Version = FormatVersion
	out.relativize(filepath.Dir(path))
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// ---------------------------------------------------------------- percorsi

// Nel file i percorsi usano sempre "/" e sono relativi alla cartella dello
// show quando il media è al suo interno, altrimenti assoluti.

// ResolvePath trasforma un percorso del file in un percorso assoluto del
// sistema. showDir vuoto (show mai salvato) lascia i percorsi invariati.
func ResolvePath(showDir, p string) string {
	if p == "" {
		return ""
	}
	native := filepath.FromSlash(p)
	if filepath.IsAbs(native) || isWindowsAbs(p) || showDir == "" {
		return native
	}
	return filepath.Join(showDir, native)
}

// StorePath trasforma un percorso assoluto nella forma da salvare.
func StorePath(showDir, abs string) string {
	if showDir != "" {
		if rel, err := filepath.Rel(showDir, abs); err == nil && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel) {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(abs)
}

func isWindowsAbs(p string) bool {
	return len(p) >= 3 && p[1] == ':' && (p[2] == '/' || p[2] == '\\')
}

// MakeAbsolute risolve tutti i percorsi rispetto a showDir, nella forma
// nativa del sistema: in memoria un percorso aperto da file deve essere
// uguale a quello aggiunto dal dialog (su Windows con "\", non "/").
func (s *Show) MakeAbsolute(showDir string) {
	s.eachPath(func(p string) string { return ResolvePath(showDir, p) })
}

func (s *Show) relativize(showDir string) {
	s.eachPath(func(p string) string {
		native := filepath.FromSlash(p)
		if !filepath.IsAbs(native) {
			return p
		}
		return StorePath(showDir, native)
	})
}

func (s *Show) eachPath(f func(string) string) {
	for _, c := range s.Collections {
		if c.Background != nil && c.Background.File != "" {
			c.Background.File = f(c.Background.File)
		}
		for _, q := range c.Cues {
			if q.AudioFile != nil && *q.AudioFile != "" {
				v := f(*q.AudioFile)
				q.AudioFile = &v
			}
			if q.Visual != nil && q.Visual.File != "" {
				q.Visual.File = f(q.Visual.File)
			}
		}
	}
	for i := range s.Settings.VideoOutputs {
		if b := s.Settings.VideoOutputs[i].Background; b != nil && *b != "" {
			v := f(*b)
			s.Settings.VideoOutputs[i].Background = &v
		}
	}
}
