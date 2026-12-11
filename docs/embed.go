// Package docs incorpora le guide utente nel binario: l'app le mostra nella
// finestra Guida (menu Aiuto). La guida alla compilazione è per chi sviluppa
// e non compare nell'app.
package docs

import "embed"

// Files sono le guide in Markdown.
//
//go:embed *.md
var Files embed.FS

// Excluded sono le guide che l'app non mostra.
var Excluded = []string{"compilazione.md"}
