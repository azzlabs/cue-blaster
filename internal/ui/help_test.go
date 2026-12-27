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
		t.Fatalf("guides: %d, first %q", len(docs), docs[0].file)
	}
	for _, d := range docs {
		if d.file == "building.md" {
			t.Fatal("the build guide does not go in the app")
		}
		if d.title == "" || strings.HasSuffix(d.title, ".md") {
			t.Fatalf("%s without a title", d.file)
		}
		for _, s := range d.sections {
			if strings.Contains(s.text, "building.md") {
				t.Fatalf("%s still points to the build guide", d.file)
			}
		}
	}
	if docs[1].file != "installation.md" {
		t.Fatalf("index order: %s", docs[1].file)
	}
	if helpSlug("Headphone preview") != "headphone-preview" || helpSlug("The cue's EQ") != "the-cues-eq" {
		t.Fatal("anchors")
	}
}

// TestHelpLinks checks that the internal links of the guides lead to a guide
// and a section that exist.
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
					t.Errorf("%s: link to %q, nonexistent guide", d.file, target)
					continue
				}
				if slug != "" {
					if _, sec := h.node(file + "#" + slug); sec == nil {
						t.Errorf("%s: link to %q, nonexistent section", d.file, target)
					}
				}
			}
		}
	}
}

func TestHelpFixLinks(t *testing.T) {
	h := &helpWindow{docs: loadHelp()}
	rt := widget.NewRichTextFromMarkdown("See [stage](on-stage.md#headphone-preview), the [specifications](../specs/README.md) and [Fyne](https://fyne.io).\n\n- [Settings](settings.md)")
	segs := h.fixLinks("README.md", rt.Segments)
	var links, texts []string
	var walk func([]widget.RichTextSegment)
	walk = func(ss []widget.RichTextSegment) {
		for _, s := range ss {
			switch x := s.(type) {
			case *widget.HyperlinkSegment:
				if x.OnTapped != nil {
					links = append(links, "internal:"+x.Text)
				} else {
					links = append(links, "external:"+x.Text)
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
	if got != "internal:stage,external:Fyne,internal:Settings" {
		t.Fatalf("link: %s", got)
	}
	if !strings.Contains(strings.Join(texts, "|"), "specifications") {
		t.Fatal("the link to the specifications becomes text")
	}
}

// The guides exist in every app language, with the index first, without the
// build guide and with internal links leading to existing guides and
// sections (anchors depend on the headings, which differ per language).
func TestHelpAllLanguages(t *testing.T) {
	defer func() { _ = i18n.SetLanguage("en") }()
	for _, l := range i18n.Languages {
		if err := i18n.SetLanguage(l.Code); err != nil {
			t.Fatal(err)
		}
		h := &helpWindow{docs: loadHelp()}
		if len(h.docs) < 7 || h.docs[0].file != "README.md" {
			t.Fatalf("%s: %d guides, first %q", l.Code, len(h.docs), h.docs[0].file)
		}
		for _, d := range h.docs {
			if slices.Contains(docs.Excluded, d.file) {
				t.Errorf("%s: %s must not be in the app", l.Code, d.file)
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
						t.Errorf("%s/%s: link to %q, nonexistent guide", l.Code, d.file, target)
						continue
					}
					if slug != "" {
						if _, sec := h.node(file + "#" + slug); sec == nil {
							t.Errorf("%s/%s: link to %q, nonexistent section", l.Code, d.file, target)
						}
					}
				}
			}
		}
	}
}
