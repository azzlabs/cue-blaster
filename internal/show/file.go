package show

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Extension is the extension of show files.
const Extension = ".cueshow"

// ErrTooNew reports a file written by a newer version of the app.
var ErrTooNew = i18n.NewError("err.show_too_new")

// migrations[v] brings a document from version v to v+1. It works on generic
// JSON, so the old structures are no longer needed in the code.
var migrations = map[int]func(doc map[string]any) error{}

// Load reads a show from a file, applying the format migrations.
func Load(path string) (*Show, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Parse decodes a show.
func Parse(data []byte) (*Show, error) {
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, i18n.Errorf("err.show_invalid", err)
	}
	if head.Version > FormatVersion {
		return nil, i18n.Errorf("err.show_format", ErrTooNew, head.Version, FormatVersion)
	}
	if head.Version < 1 {
		return nil, i18n.Errorf("err.show_version", head.Version)
	}
	if head.Version < FormatVersion {
		var doc map[string]any
		if err := json.Unmarshal(data, &doc); err != nil {
			return nil, err
		}
		for v := head.Version; v < FormatVersion; v++ {
			m, ok := migrations[v]
			if !ok {
				return nil, i18n.Errorf("err.show_migration_missing", v)
			}
			if err := m(doc); err != nil {
				return nil, i18n.Errorf("err.show_migration", v, err)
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
		return nil, i18n.Errorf("err.show_invalid", err)
	}
	s.normalize()
	return &s, nil
}

// normalize fills in the missing fields, so the rest of the code does not have to
// check for nil.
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

// Save writes the show atomically (temporary file + rename). Media
// paths inside the show folder become relative.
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

// ---------------------------------------------------------------- paths

// In the file, paths always use "/" and are relative to the show folder
// when the media is inside it, otherwise absolute.

// ResolvePath turns a path from the file into an absolute system
// path. An empty showDir (show never saved) leaves paths unchanged.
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

// StorePath turns an absolute path into the form to save.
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

// MakeAbsolute resolves all paths against showDir, in the system's native
// form: in memory a path opened from a file must be
// equal to one added from the dialog (on Windows with "\", not "/").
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
