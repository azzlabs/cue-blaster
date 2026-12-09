// Package i18n fornisce le stringhe dell'interfaccia. Tutti i testi visibili
// passano da T, così aggiungere una lingua significa aggiungere un file JSON in
// translations/. In v1 la lingua è fissa: italiano.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
)

//go:embed translations/*.json
var files embed.FS

// DefaultLanguage è la lingua usata in v1.
const DefaultLanguage = "it"

var (
	mu       sync.RWMutex
	table    map[string]string
	missing  = map[string]bool{}
	loadOnce sync.Once
)

// SetLanguage carica le stringhe della lingua indicata.
func SetLanguage(lang string) error {
	data, err := files.ReadFile("translations/" + lang + ".json")
	if err != nil {
		return fmt.Errorf("lingua %q non disponibile: %w", lang, err)
	}
	m := map[string]string{}
	if err := json.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("traduzioni %q non valide: %w", lang, err)
	}
	mu.Lock()
	table = m
	mu.Unlock()
	return nil
}

func ensureLoaded() {
	loadOnce.Do(func() {
		mu.RLock()
		loaded := table != nil
		mu.RUnlock()
		if !loaded {
			if err := SetLanguage(DefaultLanguage); err != nil {
				slog.Error("caricamento traduzioni", "err", err)
			}
		}
	})
}

// T restituisce la stringa per key. Con args la stringa viene formattata con
// fmt.Sprintf. Una chiave mancante restituisce la chiave stessa (e la segnala
// una volta nel log), così l'errore si vede subito nell'interfaccia.
func T(key string, args ...any) string {
	ensureLoaded()
	mu.RLock()
	s, ok := table[key]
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

// Keys restituisce tutte le chiavi della lingua caricata (per i test).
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
