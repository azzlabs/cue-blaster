// Package docs embeds the user guides in the binary: the app shows them in the
// Guide window (Help menu), in the interface language. Each language has
// its own folder (it/, en/). The build guide is for developers and
// does not appear in the app.
package docs

import (
	"embed"
	"io/fs"
)

// Files are the Markdown guides, one folder per language.
//
//go:embed it/*.md en/*.md
var Files embed.FS

// Excluded are the guides the app does not show (in all languages).
var Excluded = []string{"compilazione.md", "building.md"}

// FallbackLanguage is the guide language if the requested one is not there.
const FallbackLanguage = "en"

// ForLanguage returns the guides in language code (the code/ folder), or in
// FallbackLanguage if there are none.
func ForLanguage(code string) fs.FS {
	if sub, err := fs.Sub(Files, code); err == nil {
		if entries, err := fs.ReadDir(sub, "."); err == nil && len(entries) > 0 {
			return sub
		}
	}
	sub, _ := fs.Sub(Files, FallbackLanguage)
	return sub
}
