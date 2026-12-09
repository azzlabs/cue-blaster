package ui

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
)

// errBadNumber è l'errore dei campi numerici non interpretabili.
var errBadNumber = errors.New("numero non valido")

// parseSeconds legge un numero di secondi; accetta virgola o punto.
func parseSeconds(s string) (float64, error) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	s = strings.TrimSuffix(strings.TrimSpace(strings.TrimSuffix(s, "s")), " ")
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, errBadNumber
	}
	return v, nil
}

// parseDB legge un valore in dB; "-inf", "−∞" e simili = −∞ (−120).
func parseDB(s string) (float64, error) {
	t := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "dB")))
	t = strings.TrimSpace(strings.TrimSuffix(t, "db"))
	t = strings.ReplaceAll(t, "−", "-")
	switch t {
	case "-inf", "-∞", "∞", "inf", "-":
		return -120, nil
	}
	return parseSeconds(t)
}

// parseTime legge un tempo: "83.5", "1:23,5", "1:23.500", "1:02:03.5".
// Vuoto = 0.
func parseTime(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	parts := strings.Split(s, ":")
	if len(parts) > 3 {
		return 0, errBadNumber
	}
	total := 0.0
	for i, p := range parts {
		v, err := parseSeconds(p)
		if err != nil || v < 0 {
			return 0, errBadNumber
		}
		if i < len(parts)-1 && (v != math.Trunc(v) || (i > 0 && v >= 60)) {
			return 0, errBadNumber // ore e minuti interi, minuti < 60 se ci sono le ore
		}
		if i == len(parts)-1 && len(parts) > 1 && v >= 60 {
			return 0, errBadNumber
		}
		total = total*60 + v
	}
	return total, nil
}

// formatTimeMS scrive un tempo come m:ss.mmm (h:mm:ss.mmm oltre l'ora).
func formatTimeMS(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	ms := int64(math.Round(sec * 1000))
	h, m, s, f := ms/3600000, ms/60000%60, ms/1000%60, ms%1000
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d.%03d", h, m, s, f)
	}
	return fmt.Sprintf("%d:%02d.%03d", m, s, f)
}

// formatNumber scrive un numero con la virgola decimale, senza zeri inutili.
func formatNumber(v float64, decimals int) string {
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return strings.ReplaceAll(s, ".", ",")
}

// ---------------------------------------------------------------- campo

// fieldEntry è un campo dell'inspector che applica il valore con Invio o
// uscendo dal campo, sulle cue che erano selezionate quando lo si è
// modificato. Esc lascia il campo e manda comunque lo stop di tutto
// (specs/05-interfaccia.md: Esc funziona sempre).
type fieldEntry struct {
	widget.Entry
	ids      []string // cue a cui applicare la modifica
	dirty    bool
	syncing  bool
	focused  bool
	onCommit func(ids []string, text string) bool // false = valore rifiutato
	onEscape func()
	revert   string
}

func newFieldEntry(multiLine bool, onCommit func(ids []string, text string) bool) *fieldEntry {
	e := &fieldEntry{onCommit: onCommit}
	e.MultiLine = multiLine
	if multiLine {
		e.Wrapping = fyne.TextWrapWord
	}
	e.ExtendBaseWidget(e)
	e.OnChanged = func(string) {
		if !e.syncing {
			e.dirty = true
		}
	}
	e.OnSubmitted = func(string) { e.commit() }
	return e
}

// bind mostra il valore delle cue ids. Se il campo è in modifica sulle
// stesse cue non lo tocca; se le cue sono cambiate, prima applica.
func (e *fieldEntry) bind(ids []string, text, placeholder string) {
	if e.dirty {
		if equalIDs(e.ids, ids) && e.focused {
			return
		}
		e.commit()
	}
	e.ids = ids
	e.revert = text
	e.syncing = true
	e.PlaceHolder = placeholder
	if e.Text != text {
		e.SetText(text)
	} else {
		e.Refresh()
	}
	e.syncing = false
	e.dirty = false
}

func (e *fieldEntry) commit() {
	if !e.dirty {
		return
	}
	e.dirty = false
	if e.onCommit != nil && !e.onCommit(e.ids, e.Text) {
		e.syncing = true
		e.SetText(e.revert)
		e.syncing = false
		return
	}
	e.revert = e.Text
}

func (e *fieldEntry) FocusGained() {
	e.focused = true
	e.Entry.FocusGained()
}

func (e *fieldEntry) FocusLost() {
	e.focused = false
	e.commit()
	e.Entry.FocusLost()
}

func (e *fieldEntry) TypedKey(k *fyne.KeyEvent) {
	if k.Name == fyne.KeyEscape {
		e.commit()
		if c := fyne.CurrentApp().Driver().CanvasForObject(e); c != nil {
			c.Unfocus()
		}
		if e.onEscape != nil {
			e.onEscape()
		}
		return
	}
	e.Entry.TypedKey(k)
}

func equalIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
