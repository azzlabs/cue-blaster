package ui

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"github.com/azzlabs/cue-blaster/internal/i18n"
)

// errBadNumber is the error of numeric fields that cannot be parsed.
var errBadNumber = errors.New("numero non valido")

// parseSeconds reads a number of seconds; it accepts comma or dot.
func parseSeconds(s string) (float64, error) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	s = strings.TrimSuffix(strings.TrimSpace(strings.TrimSuffix(s, "s")), " ")
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, errBadNumber
	}
	return v, nil
}

// parseDB reads a value in dB; "-inf", "−∞" and similar = −∞ (−120).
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

// parsePercent reads a percentage ("50", "50 %", "-12,5") as a fraction.
func parsePercent(s string) (float64, error) {
	t := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%"))
	v, err := parseSeconds(strings.ReplaceAll(t, "−", "-"))
	return v / 100, err
}

// formatPercent writes a fraction as a percentage (without the symbol).
func formatPercent(v float64) string { return formatNumber(v*100, 1) }

// parseTime reads a time: "83.5", "1:23,5", "1:23.500", "1:02:03.5".
// Empty = 0.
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
			return 0, errBadNumber // whole hours and minutes, minutes < 60 if there are hours
		}
		if i == len(parts)-1 && len(parts) > 1 && v >= 60 {
			return 0, errBadNumber
		}
		total = total*60 + v
	}
	return total, nil
}

// formatTimeMS writes a time as m:ss.mmm (h:mm:ss.mmm beyond one hour).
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

// formatNumber writes a number with the language's decimal separator
// (comma in Italian, dot in English), without useless zeros. Fields
// accept both anyway (parseSeconds).
func formatNumber(v float64, decimals int) string {
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return strings.ReplaceAll(s, ".", i18n.Decimal())
}

// ---------------------------------------------------------------- field

// fieldEntry is an inspector field that applies the value on Enter or
// when leaving the field, on the cues that were selected when it was
// edited. Esc leaves the field and sends stop all anyway
// (specs/05-interface.md: Esc always works).
type fieldEntry struct {
	widget.Entry
	ids      []string // cues to apply the edit to
	dirty    bool
	syncing  bool
	focused  bool
	onCommit func(ids []string, text string) bool // false = value rejected
	onEscape func()
	revert   string
	self     fyne.CanvasObject // the outer widget (fieldEntry or wheelEntry)
}

func newFieldEntry(multiLine bool, onCommit func(ids []string, text string) bool) *fieldEntry {
	e := &fieldEntry{}
	e.setup(e, multiLine, onCommit)
	return e
}

func (e *fieldEntry) setup(self fyne.Widget, multiLine bool, onCommit func(ids []string, text string) bool) {
	e.onCommit, e.self = onCommit, self
	e.MultiLine = multiLine
	if multiLine {
		e.Wrapping = fyne.TextWrapWord
	}
	e.ExtendBaseWidget(self)
	e.OnChanged = func(string) {
		if !e.syncing {
			e.dirty = true
		}
	}
	e.OnSubmitted = func(string) { e.commit() }
}

// bind shows the value of cues ids. If the field is being edited on the
// same cues it leaves it alone; if the cues changed, it applies first.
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
		if c := fyne.CurrentApp().Driver().CanvasForObject(e.self); c != nil {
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

// ---------------------------------------------------------------- wheel field

// wheelNotch is the scroll of one wheel notch in Fyne
// events (the trackpad sends fractions of it).
var wheelNotch = map[bool]float32{true: 10, false: 25}[runtime.GOOS == "darwin"]

// wheelEntry is a numeric field that can also be adjusted with the wheel (or the
// trackpad) while hovering over it: step per notch, ten times as much with
// Shift; the value is applied immediately. Only these fields intercept the
// wheel: on the others the inspector keeps scrolling.
type wheelEntry struct {
	fieldEntry
	step, lo, hi float64 // in the units shown
	decimals     int     // decimal digits of the written value
	acc          float32
}

func newWheelEntry(step, lo, hi float64, onCommit func(ids []string, text string) bool) *wheelEntry {
	w := &wheelEntry{step: step, lo: lo, hi: hi, decimals: 1}
	// Without the Entry's internal scroll, which would otherwise receive the
	// wheel itself (Fyne gives it to the innermost scrollable object).
	w.Scroll = fyne.ScrollNone
	w.setup(w, false, onCommit)
	return w
}

// Scrolled implements fyne.Scrollable.
func (w *wheelEntry) Scrolled(ev *fyne.ScrollEvent) {
	if w.Disabled() || strings.TrimSpace(w.Text) == "" { // different values: nothing to increment
		w.acc = 0
		return
	}
	d := ev.Scrolled.DY
	if d == 0 {
		d = ev.Scrolled.DX // Shift + wheel scrolls horizontally
	}
	w.acc += d
	n := int(w.acc / wheelNotch)
	if n == 0 {
		return
	}
	w.acc -= float32(n) * wheelNotch
	v, err := parseDB(strings.TrimSuffix(strings.TrimSpace(w.Text), "%")) // also accepts "dB" and "−"
	if err != nil {
		return
	}
	step := w.step
	if drv, ok := fyne.CurrentApp().Driver().(desktop.Driver); ok && drv.CurrentKeyModifiers()&fyne.KeyModifierShift != 0 {
		step *= 10
	}
	v = math.Round((v+float64(n)*step)/w.step) * w.step
	w.syncing = true
	w.SetText(formatNumber(min(max(v, w.lo), w.hi), w.decimals))
	w.syncing = false
	w.dirty = true
	w.commit()
}
