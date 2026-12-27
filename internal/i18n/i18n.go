// Package i18n provides the app's texts in the available languages (Italian and
// English). All visible texts go through T; adding a language
// means adding a JSON file in translations/ and an entry in Languages.
//
// The language is chosen at startup (Resolve): the one from the settings, or
// automatically the system one if available, otherwise English. It changes
// on restart: texts are read when the interface is built.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"

	"fyne.io/fyne/v2/lang"
)

//go:embed translations/*.json
var files embed.FS

// Language is an available language.
type Language struct {
	Code string // "it", "en"
	Name string // name in the language itself (for the selector)
}

// Languages are the available languages, in selector order.
var Languages = []Language{
	{Code: "it", Name: "Italiano"},
	{Code: "en", Name: "English"},
}

// DefaultLanguage is the fallback language: used when the system one is not among the
// available ones, and for a key missing in the chosen language.
const DefaultLanguage = "en"

// PrefLanguage is the language preference: "" = automatic (the system's).
const PrefLanguage = "ui.language"

var (
	mu       sync.RWMutex
	current  string
	table    map[string]string
	fallback map[string]string // DefaultLanguage, for missing keys
	missing  = map[string]bool{}
	loadOnce sync.Once
)

func load(code string) (map[string]string, error) {
	data, err := files.ReadFile("translations/" + code + ".json")
	if err != nil {
		return nil, fmt.Errorf("lingua %q non disponibile: %w", code, err)
	}
	m := map[string]string{}
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("traduzioni %q non valide: %w", code, err)
	}
	return m, nil
}

// SetLanguage loads the texts of language code.
func SetLanguage(code string) error {
	m, err := load(code)
	if err != nil {
		return err
	}
	fb := m
	if code != DefaultLanguage {
		if fb, err = load(DefaultLanguage); err != nil {
			return err
		}
	}
	mu.Lock()
	current, table, fallback = code, m, fb
	mu.Unlock()
	return nil
}

// Current returns the code of the active language.
func Current() string {
	ensureLoaded()
	mu.RLock()
	defer mu.RUnlock()
	return current
}

// Supported reports whether code is an available language.
func Supported(code string) bool {
	for _, l := range Languages {
		if l.Code == code {
			return true
		}
	}
	return false
}

// SystemLanguage is the system language ("it", "en", …), without region. The
// CUEBLASTER_LANG environment variable overrides it (testing).
func SystemLanguage() string {
	if l := os.Getenv("CUEBLASTER_LANG"); l != "" {
		return strings.ToLower(l)
	}
	loc := strings.ToLower(lang.SystemLocale().LanguageString())
	code, _, _ := strings.Cut(strings.ReplaceAll(loc, "_", "-"), "-")
	return code
}

// Resolve picks the language to use: pref if it is an available language,
// otherwise (automatic) system if available, otherwise DefaultLanguage.
func Resolve(pref, system string) string {
	if Supported(pref) {
		return pref
	}
	if Supported(system) {
		return system
	}
	return DefaultLanguage
}

func ensureLoaded() {
	loadOnce.Do(func() {
		mu.RLock()
		loaded := table != nil
		mu.RUnlock()
		if !loaded {
			if err := SetLanguage(Resolve("", SystemLanguage())); err != nil {
				slog.Error("caricamento traduzioni", "err", err)
			}
		}
	})
}

// T returns the text for key in the active language. With args the text is
// formatted with fmt.Sprintf. A key missing in the active language uses
// the fallback one; if it is missing there too it returns the key itself (and
// reports it once in the log), so the mistake shows up immediately.
func T(key string, args ...any) string {
	ensureLoaded()
	mu.RLock()
	s, ok := table[key]
	if !ok {
		s, ok = fallback[key]
	}
	mu.RUnlock()
	if !ok {
		mu.Lock()
		if !missing[key] {
			missing[key] = true
			slog.Warn("traduzione mancante", "key", key)
		}
		mu.Unlock()
		s = key
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// Error is an error whose text is translated when it is read: it can be
// created at program startup (sentinel errors, var ErrX = ...), before
// the language is chosen, and it works with errors.Is.
type Error struct {
	key     string
	wrapped error // for Wrap
}

// NewError creates an error with the text of key key.
func NewError(key string) *Error { return &Error{key: key} }

// Wrap is like NewError but wraps wrapped (errors.Is finds it): the text of
// key contains a %v for the text of wrapped.
func Wrap(key string, wrapped error) *Error { return &Error{key: key, wrapped: wrapped} }

func (e *Error) Error() string {
	if e.wrapped != nil {
		return T(e.key, e.wrapped)
	}
	return T(e.key)
}

func (e *Error) Unwrap() error { return e.wrapped }

// Errorf is like fmt.Errorf with the format taken from key key (%w
// too). The text is translated immediately: to be used once the program is running.
func Errorf(key string, args ...any) error { return fmt.Errorf(T(key), args...) }

// Decimal returns the decimal separator of the active language.
func Decimal() string { return T("format.decimal") }

// Keys returns all the keys of the active language (for tests).
func Keys() []string {
	ensureLoaded()
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(table))
	for k := range table {
		out = append(out, k)
	}
	return out
}

// KeysOf returns the keys and texts of language code (for tests).
func KeysOf(code string) (map[string]string, error) { return load(code) }
