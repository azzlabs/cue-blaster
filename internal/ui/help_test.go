package ui

import (
	"slices"
	"strings"
	"testing"

	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/docs"
	"github.com/azzlabs/cue-blaster/internal/i18n"
)

func TestHelpDocs(t *testing.T) {
	docs := loadHelp()
	if len(docs) < 6 || docs[0].file != "README.md" {
		t.Fatalf("guide: %d, prima %q", len(docs), docs[0].file)
	}
	for _, d := range docs {
		if d.file == "compilazione.md" {
			t.Fatal("la guida alla compilazione non va nell'app")
		}
		if d.title == "" || strings.HasSuffix(d.title, ".md") {
			t.Fatalf("%s senza titolo", d.file)
		}
		for _, s := range d.sections {
			if strings.Contains(s.text, "compilazione.md") {
				t.Fatalf("%s rimanda ancora alla compilazione", d.file)
			}
		}
	}
	if docs[1].file != "installazione.md" {
		t.Fatalf("ordine dell'indice: %s", docs[1].file)
	}
	if helpSlug("Preascolto in cuffia") != "preascolto-in-cuffia" || helpSlug("L'EQ grafico") != "leq-grafico" {
		t.Fatal("ancore")
	}
}

// TestHelpLinks controlla che i link interni delle guide portino a una guida
// e a un paragrafo che esistono.
func TestHelpLinks(t *testing.T) {
	h := &helpWindow{docs: loadHelp()}
	for _, d := range h.docs {
		for _, s := range d.sections {
			for _, m := range helpLinkRe.FindAllStringSubmatch(s.text, -1) {
				target := m[2]
				if strings.Contains(target, "://") || strings.HasPrefix(target, "../") {
					continue
				}
				file, slug, _ := strings.Cut(target, "#")
				if file == "" {
					file = d.file
				}
				if !h.has(file) {
					t.Errorf("%s: link a %q, guida inesistente", d.file, target)
					continue
				}
				if slug != "" {
					if _, sec := h.node(file + "#" + slug); sec == nil {
						t.Errorf("%s: link a %q, paragrafo inesistente", d.file, target)
					}
				}
			}
		}
	}
}

func TestHelpFixLinks(t *testing.T) {
	h := &helpWindow{docs: loadHelp()}
	rt := widget.NewRichTextFromMarkdown("Vedi [uso](uso-in-scena.md#preascolto-in-cuffia), le [specifiche](../specs/README.md) e [Fyne](https://fyne.io).\n\n- [Impostazioni](impostazioni.md)")
	segs := h.fixLinks("README.md", rt.Segments)
	var links, texts []string
	var walk func([]widget.RichTextSegment)
	walk = func(ss []widget.RichTextSegment) {
		for _, s := range ss {
			switch x := s.(type) {
			case *widget.HyperlinkSegment:
				if x.OnTapped != nil {
					links = append(links, "interno:"+x.Text)
				} else {
					links = append(links, "esterno:"+x.Text)
				}
			case *widget.TextSegment:
				texts = append(texts, x.Text)
			case *widget.ParagraphSegment:
				walk(x.Texts)
			case *widget.ListSegment:
				walk(x.Items)
			}
		}
	}
	walk(segs)
	got := strings.Join(links, ",")
	if got != "interno:uso,esterno:Fyne,interno:Impostazioni" {
		t.Fatalf("link: %s", got)
	}
	if !strings.Contains(strings.Join(texts, "|"), "specifiche") {
		t.Fatal("il link alle specifiche diventa testo")
	}
}

// Le guide esistono in ogni lingua dell'app, con l'indice per primo, senza la
// guida alla compilazione e con i link interni che portano a guide e
// paragrafi esistenti (le ancore dipendono dai titoli, diversi per lingua).
func TestHelpAllLanguages(t *testing.T) {
	defer i18n.SetLanguage("it")
	for _, l := range i18n.Languages {
		if err := i18n.SetLanguage(l.Code); err != nil {
			t.Fatal(err)
		}
		h := &helpWindow{docs: loadHelp()}
		if len(h.docs) < 7 || h.docs[0].file != "README.md" {
			t.Fatalf("%s: %d guide, prima %q", l.Code, len(h.docs), h.docs[0].file)
		}
		for _, d := range h.docs {
			if slices.Contains(docs.Excluded, d.file) {
				t.Errorf("%s: %s non va nell'app", l.Code, d.file)
			}
			for _, s := range d.sections {
				for _, m := range helpLinkRe.FindAllStringSubmatch(s.text, -1) {
					target := m[2]
					if strings.Contains(target, "://") || strings.HasPrefix(target, "../") {
						continue
					}
					file, slug, _ := strings.Cut(target, "#")
					if file == "" {
						file = d.file
					}
					if !h.has(file) {
						t.Errorf("%s/%s: link a %q, guida inesistente", l.Code, d.file, target)
						continue
					}
					if slug != "" {
						if _, sec := h.node(file + "#" + slug); sec == nil {
							t.Errorf("%s/%s: link a %q, paragrafo inesistente", l.Code, d.file, target)
						}
					}
				}
			}
		}
	}
}
