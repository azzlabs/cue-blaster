// Package docs incorpora le guide utente nel binario: l'app le mostra nella
// finestra Guida (menu Aiuto), nella lingua dell'interfaccia. Ogni lingua ha
// la sua cartella (it/, en/). La guida alla compilazione è per chi sviluppa e
// non compare nell'app.
package docs

import (
	"embed"
	"io/fs"
)

// Files sono le guide in Markdown, una cartella per lingua.
//
//go:embed it/*.md en/*.md
var Files embed.FS

// Excluded sono le guide che l'app non mostra (in tutte le lingue).
var Excluded = []string{"compilazione.md", "building.md"}

// FallbackLanguage è la lingua delle guide se quella richiesta non c'è.
const FallbackLanguage = "en"

// ForLanguage restituisce le guide nella lingua code (la cartella code/), o in
// FallbackLanguage se non ci sono.
func ForLanguage(code string) fs.FS {
	if sub, err := fs.Sub(Files, code); err == nil {
		if entries, err := fs.ReadDir(sub, "."); err == nil && len(entries) > 0 {
			return sub
		}
	}
	sub, _ := fs.Sub(Files, FallbackLanguage)
	return sub
}
