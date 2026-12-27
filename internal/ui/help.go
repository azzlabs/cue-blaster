package ui

import (
	"bufio"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/docs"
	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// Finestra Guida (menu Aiuto): le guide di docs/, incorporate nel binario,
// con indice, ricerca e link interni (vedi specs/05-interfaccia.md#guida).

// helpDoc è una guida divisa in paragrafi (uno per titolo "##").
type helpDoc struct {
	file     string
	title    string
	sections []helpSection
}

type helpSection struct {
	title string // "" = l'introduzione, prima del primo "##"
	slug  string
	text  string   // Markdown
	inner []string // ancore dei titoli "###" del paragrafo (portano qui)
}

var helpLinkRe = regexp.MustCompile(`\[([^\]]*)\]\(([^)]*)\)`)

// loadHelp legge le guide nell'ordine dell'indice (README per primo).
func loadHelp() []*helpDoc {
	files := docs.ForLanguage(i18n.Current()) // le guide nella lingua dell'interfaccia
	var docsList []*helpDoc
	byFile := map[string]*helpDoc{}
	entries, _ := fs.ReadDir(files, ".")
	for _, e := range entries {
		name := e.Name()
		if slices.Contains(docs.Excluded, name) {
			continue
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			continue
		}
		d := parseHelpDoc(name, string(data))
		byFile[name] = d
		docsList = append(docsList, d)
	}
	// Ordine: README, poi le guide nell'ordine in cui il README le elenca,
	// poi le altre in ordine alfabetico.
	var order []string
	if r := byFile["README.md"]; r != nil {
		order = append(order, "README.md")
		for _, s := range r.sections {
			for _, m := range helpLinkRe.FindAllStringSubmatch(s.text, -1) {
				f := strings.SplitN(m[2], "#", 2)[0]
				if byFile[f] != nil && !slices.Contains(order, f) {
					order = append(order, f)
				}
			}
		}
	}
	slices.SortStableFunc(docsList, func(a, b *helpDoc) int {
		ia, ib := slices.Index(order, a.file), slices.Index(order, b.file)
		switch {
		case ia >= 0 && ib >= 0:
			return ia - ib
		case ia >= 0:
			return -1
		case ib >= 0:
			return 1
		}
		return strings.Compare(a.file, b.file)
	})
	return docsList
}

// parseHelpDoc divide una guida in paragrafi. Le righe che rimandano a
// guide escluse (es. la compilazione) si tolgono.
func parseHelpDoc(file, text string) *helpDoc {
	d := &helpDoc{file: file, title: strings.TrimSuffix(file, ".md")}
	cur := helpSection{}
	var b strings.Builder
	flush := func() {
		cur.text = strings.TrimSpace(b.String())
		if cur.title != "" || cur.text != "" {
			d.sections = append(d.sections, cur)
		}
		b.Reset()
	}
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "# ") && d.title == strings.TrimSuffix(file, ".md"):
			d.title = strings.TrimSpace(line[2:])
			continue
		case strings.HasPrefix(line, "## "):
			flush()
			t := strings.TrimSpace(line[3:])
			cur = helpSection{title: t, slug: helpSlug(t)}
			continue
		case strings.HasPrefix(line, "### "):
			cur.inner = append(cur.inner, helpSlug(strings.TrimSpace(line[4:])))
		}
		if slices.ContainsFunc(docs.Excluded, func(x string) bool { return strings.Contains(line, "("+x) }) {
			continue
		}
		// I rimandi alla guida nell'altra lingua (../it/, ../en/): nell'app la
		// guida è quella della lingua dell'interfaccia.
		if slices.ContainsFunc(i18n.Languages, func(l i18n.Language) bool { return strings.Contains(line, "](../"+l.Code+"/") }) {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	flush()
	return d
}

// helpSlug è l'ancora di un titolo come la calcola GitHub: minuscolo, spazi
// in trattini, punteggiatura tolta.
func helpSlug(title string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(title) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}

// ---------------------------------------------------------------- finestra

type helpWindow struct {
	m      *MainWindow
	win    fyne.Window
	docs   []*helpDoc
	tree   *widget.Tree
	search *widget.Entry
	count  *widget.Label
	body   *fyne.Container
	scroll *container.Scroll
	shown  string                       // guida mostrata
	blocks map[string]fyne.CanvasObject // slug → paragrafo mostrato
	filter string
}

// openHelp apre (o porta davanti) la finestra Guida.
func (m *MainWindow) openHelp() {
	if m.helpWin != nil {
		m.helpWin.win.Show()
		m.helpWin.win.RequestFocus()
		return
	}
	h := &helpWindow{m: m, docs: loadHelp(), win: m.app.NewWindow(i18n.T("help.title"))}
	m.helpWin = h
	h.search = widget.NewEntry()
	h.search.SetPlaceHolder(i18n.T("help.search"))
	h.search.OnChanged = func(s string) {
		h.filter = strings.ToLower(strings.TrimSpace(s))
		h.tree.Refresh()
		h.tree.OpenAllBranches()
		h.updateCount()
	}
	h.count = widget.NewLabel("")
	h.count.Importance = widget.LowImportance
	h.tree = widget.NewTree(h.childIDs, h.isBranch,
		func(bool) fyne.CanvasObject {
			l := widget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(id widget.TreeNodeID, branch bool, o fyne.CanvasObject) {
			l := o.(*widget.Label)
			d, s := h.node(id)
			if s == nil {
				l.SetText(d.title)
				l.TextStyle = fyne.TextStyle{Bold: true}
			} else {
				l.SetText(s.title)
				l.TextStyle = fyne.TextStyle{}
			}
			l.Refresh()
		})
	h.tree.OnSelected = func(id widget.TreeNodeID) {
		d, s := h.node(id)
		slug := ""
		if s != nil {
			slug = s.slug
		}
		h.show(d.file, slug)
	}
	h.body = container.NewVBox()
	h.scroll = container.NewVScroll(container.New(insetLayout{left: 16, top: 8, right: 24, bottom: 24}, h.body))
	left := container.NewBorder(container.NewVBox(h.search, h.count), nil, nil, nil, h.tree)
	split := container.NewHSplit(left, h.scroll)
	split.Offset = 0.28
	h.win.SetContent(split)
	h.win.Resize(fyne.NewSize(1050, 720))
	h.win.SetCloseIntercept(func() {
		m.helpWin = nil
		h.win.Close()
	})
	if len(h.docs) > 0 {
		h.tree.OpenBranch(h.docs[0].file)
		h.tree.Select(h.docs[0].file)
	}
	h.updateCount()
	h.win.Show()
}

// Gli id dell'albero: "file" per una guida, "file#slug" per un paragrafo.
func (h *helpWindow) node(id string) (*helpDoc, *helpSection) {
	file, slug, isSec := strings.Cut(id, "#")
	for _, d := range h.docs {
		if d.file != file {
			continue
		}
		if !isSec {
			return d, nil
		}
		for i := range d.sections {
			if d.sections[i].slug == slug {
				return d, &d.sections[i]
			}
		}
		for i := range d.sections { // ancora di un titolo "###": il suo paragrafo
			if slices.Contains(d.sections[i].inner, slug) {
				return d, &d.sections[i]
			}
		}
		return d, nil
	}
	return nil, nil
}

func (h *helpWindow) matches(d *helpDoc, s *helpSection) bool {
	if h.filter == "" {
		return true
	}
	if s != nil {
		return strings.Contains(strings.ToLower(s.title+"\n"+s.text), h.filter)
	}
	if strings.Contains(strings.ToLower(d.title), h.filter) {
		return true
	}
	return slices.ContainsFunc(d.sections, func(s helpSection) bool { return h.matches(d, &s) })
}

func (h *helpWindow) childIDs(id widget.TreeNodeID) []widget.TreeNodeID {
	var out []string
	if id == "" {
		for _, d := range h.docs {
			if h.matches(d, nil) {
				out = append(out, d.file)
			}
		}
		return out
	}
	d, _ := h.node(id)
	if d == nil {
		return nil
	}
	for i := range d.sections {
		s := &d.sections[i]
		if s.title != "" && h.matches(d, s) {
			out = append(out, d.file+"#"+s.slug)
		}
	}
	return out
}

func (h *helpWindow) isBranch(id widget.TreeNodeID) bool {
	return id == "" || !strings.Contains(id, "#")
}

func (h *helpWindow) updateCount() {
	if h.filter == "" {
		h.count.Hide()
		return
	}
	n := 0
	for _, d := range h.docs {
		for i := range d.sections {
			if h.matches(d, &d.sections[i]) {
				n++
			}
		}
	}
	h.count.SetText(i18n.T("help.results", n))
	h.count.Show()
}

// show mostra la guida file e, se slug non è vuoto, scorre al paragrafo.
func (h *helpWindow) show(file, slug string) {
	if file != h.shown {
		d, _ := h.node(file)
		if d == nil {
			return
		}
		h.shown = file
		h.blocks = map[string]fyne.CanvasObject{}
		h.body.RemoveAll()
		title := widget.NewRichTextFromMarkdown("# " + d.title)
		h.body.Add(title)
		for _, s := range d.sections {
			md := s.text
			if s.title != "" {
				md = "## " + s.title + "\n\n" + md
			}
			rt := widget.NewRichTextFromMarkdown(md)
			rt.Wrapping = fyne.TextWrapWord
			rt.Segments = h.fixLinks(file, rt.Segments)
			rt.Refresh()
			h.blocks[s.slug] = rt
			h.body.Add(rt)
		}
		h.body.Refresh()
		h.scroll.ScrollToTop()
	}
	if slug == "" {
		h.scroll.ScrollToTop()
		return
	}
	if b := h.blocks[slug]; b != nil {
		h.scroll.Offset = fyne.NewPos(0, b.Position().Y)
		h.scroll.Refresh()
	}
}

// goTo segue un link interno (dalla guida from): seleziona guida e paragrafo
// nell'indice, che li mostra.
func (h *helpWindow) goTo(from, target string) {
	file, slug, _ := strings.Cut(target, "#")
	if file == "" {
		file = from
	}
	file = path.Clean(file)
	if d, _ := h.node(file); d == nil {
		return
	}
	h.search.SetText("") // il paragrafo potrebbe essere nascosto dalla ricerca
	h.tree.OpenBranch(file)
	id := file
	if slug != "" {
		if _, s := h.node(file + "#" + slug); s != nil {
			slug = s.slug
			id = file + "#" + slug
		} else {
			slug = ""
		}
	}
	h.tree.Select(id)
	h.tree.ScrollTo(id)
	h.show(file, slug) // anche se il nodo era già selezionato
}

// fixLinks fa restare dentro la Guida i link alle altre guide; i link a file
// che l'app non contiene (specifiche, guide escluse) diventano testo.
func (h *helpWindow) fixLinks(from string, segs []widget.RichTextSegment) []widget.RichTextSegment {
	out := make([]widget.RichTextSegment, 0, len(segs))
	for _, seg := range segs {
		switch s := seg.(type) {
		case *widget.HyperlinkSegment:
			if s.URL == nil || s.URL.Scheme != "" {
				break // link esterno: si apre nel browser
			}
			target := s.URL.Path
			if s.URL.Fragment != "" {
				target += "#" + s.URL.Fragment
			}
			file := strings.SplitN(target, "#", 2)[0]
			if file == "" || (strings.HasSuffix(file, ".md") && !strings.Contains(file, "/") && h.has(file)) {
				t := target
				s.OnTapped = func() { h.goTo(from, t) }
				break
			}
			seg = &widget.TextSegment{Text: s.Text, Style: widget.RichTextStyleInline}
		case *widget.ParagraphSegment:
			s.Texts = h.fixLinks(from, s.Texts)
		case *widget.ListSegment:
			s.Items = h.fixLinks(from, s.Items)
		case *widget.TableSegment:
			for i := range s.Headers {
				s.Headers[i] = h.fixLinks(from, s.Headers[i])
			}
			for _, row := range s.Rows {
				for i := range row {
					row[i] = h.fixLinks(from, row[i])
				}
			}
		}
		out = append(out, seg)
	}
	return out
}

func (h *helpWindow) has(file string) bool {
	d, _ := h.node(file)
	return d != nil
}
