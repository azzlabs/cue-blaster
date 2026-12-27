// Package i18n fornisce i testi dell'app nelle lingue disponibili (italiano e
// inglese). Tutti i testi visibili passano da T; aggiungere una lingua
// significa aggiungere un file JSON in translations/ e una voce in Languages.
//
// La lingua si sceglie all'avvio (Resolve): quella delle impostazioni, o in
// automatico quella del sistema se disponibile, altrimenti l'inglese. Cambia
// al riavvio: i testi si leggono quando si costruisce l'interfaccia.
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

// Language è una lingua disponibile.
type Language struct {
	Code string // "it", "en"
	Name string // nome nella lingua stessa (per il selettore)
}

// Languages sono le lingue disponibili, nell'ordine del selettore.
var Languages = []Language{
	{Code: "it", Name: "Italiano"},
	{Code: "en", Name: "English"},
}

// DefaultLanguage è la lingua di riserva: quella del sistema se non è tra le
// disponibili, e quella di una chiave che manca nella lingua scelta.
const DefaultLanguage = "en"

// PrefLanguage è la preferenza della lingua: "" = automatica (del sistema).
const PrefLanguage = "ui.language"

var (
	mu       sync.RWMutex
	current  string
	table    map[string]string
	fallback map[string]string // DefaultLanguage, per le chiavi mancanti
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

// SetLanguage carica i testi della lingua code.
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

// Current restituisce il codice della lingua attiva.
func Current() string {
	ensureLoaded()
	mu.RLock()
	defer mu.RUnlock()
	return current
}

// Supported dice se code è una lingua disponibile.
func Supported(code string) bool {
	for _, l := range Languages {
		if l.Code == code {
			return true
		}
	}
	return false
}

// SystemLanguage è la lingua del sistema ("it", "en", …), senza regione. La
// variabile d'ambiente CUEBLASTER_LANG la sostituisce (prove, test).
func SystemLanguage() string {
	if l := os.Getenv("CUEBLASTER_LANG"); l != "" {
		return strings.ToLower(l)
	}
	loc := strings.ToLower(lang.SystemLocale().LanguageString())
	code, _, _ := strings.Cut(strings.ReplaceAll(loc, "_", "-"), "-")
	return code
}

// Resolve sceglie la lingua da usare: pref se è una lingua disponibile,
// altrimenti (automatica) system se disponibile, altrimenti DefaultLanguage.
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

// T restituisce il testo per key nella lingua attiva. Con args il testo viene
// formattato con fmt.Sprintf. Una chiave che manca nella lingua attiva usa
// quella di riserva; se manca anche lì restituisce la chiave stessa (e lo
// segnala una volta nel log), così l'errore si vede subito.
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

// Error è un errore il cui testo si traduce quando lo si legge: si può
// creare all'avvio del programma (errori sentinella, var ErrX = ...), prima
// che la lingua sia scelta, e funziona con errors.Is.
type Error struct {
	key     string
	wrapped error // per Wrap
}

// NewError crea un errore con il testo della chiave key.
func NewError(key string) *Error { return &Error{key: key} }

// Wrap è come NewError ma avvolge wrapped (errors.Is la trova): il testo di
// key contiene un %v per il testo di wrapped.
func Wrap(key string, wrapped error) *Error { return &Error{key: key, wrapped: wrapped} }

func (e *Error) Error() string {
	if e.wrapped != nil {
		return T(e.key, e.wrapped)
	}
	return T(e.key)
}

func (e *Error) Unwrap() error { return e.wrapped }

// Errorf è come fmt.Errorf con il formato preso dalla chiave key (anche con
// %w). Il testo si traduce subito: da usare a programma avviato.
func Errorf(key string, args ...any) error { return fmt.Errorf(T(key), args...) }

// Decimal restituisce il separatore decimale della lingua attiva.
func Decimal() string { return T("format.decimal") }

// Keys restituisce tutte le chiavi della lingua attiva (per i test).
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

// KeysOf restituisce le chiavi e i testi della lingua code (per i test).
func KeysOf(code string) (map[string]string, error) { return load(code) }
