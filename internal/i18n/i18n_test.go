package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// I test girano in italiano, qualunque sia la lingua del sistema.
func TestMain(m *testing.M) {
	if err := SetLanguage("it"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func TestTranslate(t *testing.T) {
	if got := T("transport.go"); got != "GO" {
		t.Fatalf("T(transport.go) = %q", got)
	}
	if got := T("transport.next", "2 · Ingresso"); got != "Prossima: 2 · Ingresso" {
		t.Fatalf("formattazione: %q", got)
	}
	if got := T("chiave.inesistente"); got != "chiave.inesistente" {
		t.Fatalf("chiave mancante deve restituire la chiave, ho %q", got)
	}
}

// TestAllUsedKeysExist controlla che ogni chiamata i18n.T("…") nel codice
// dell'interfaccia usi una chiave presente in it.json.
func TestAllUsedKeysExist(t *testing.T) {
	known := map[string]bool{}
	for _, k := range Keys() {
		known[k] = true
	}
	root := ".." // internal/ui
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "T" && sel.Sel.Name != "Errorf" && sel.Sel.Name != "NewError" && sel.Sel.Name != "Wrap") {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "i18n" {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			key, _ := strconv.Unquote(lit.Value)
			if !known[key] {
				t.Errorf("%s: chiave %q assente nelle traduzioni", fset.Position(lit.Pos()), key)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// verbs sono i verbi di formato di un testo (%s, %d, %.1f, %%…), in ordine.
var verbRe = regexp.MustCompile(`%[-+# 0]*[0-9]*(\.[0-9]+)?[a-zA-Z%]`)

// Tutte le lingue hanno le stesse chiavi, con gli stessi verbi di formato
// nello stesso ordine (un %d al posto di un %s rompe il testo a runtime).
func TestLanguagesMatch(t *testing.T) {
	base, err := KeysOf("it")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range Languages {
		m, err := KeysOf(l.Code)
		if err != nil {
			t.Fatal(err)
		}
		for k, v := range base {
			w, ok := m[k]
			if !ok {
				t.Errorf("%s: manca %q", l.Code, k)
				continue
			}
			if a, b := verbRe.FindAllString(v, -1), verbRe.FindAllString(w, -1); !slices.Equal(a, b) {
				t.Errorf("%s: %q ha i verbi %v invece di %v", l.Code, k, b, a)
			}
		}
		for k := range m {
			if _, ok := base[k]; !ok {
				t.Errorf("%s: chiave in più %q", l.Code, k)
			}
		}
	}
}

// Scelta della lingua: preferenza, poi sistema, poi inglese.
func TestResolve(t *testing.T) {
	for _, c := range []struct{ pref, sys, want string }{
		{"", "it", "it"}, {"", "en", "en"}, {"", "de", "en"}, {"", "", "en"},
		{"it", "en", "it"}, {"en", "it", "en"}, {"xx", "it", "it"},
	} {
		if got := Resolve(c.pref, c.sys); got != c.want {
			t.Errorf("Resolve(%q, %q) = %q, atteso %q", c.pref, c.sys, got, c.want)
		}
	}
}

// Gli errori sentinella si traducono quando si leggono.
func TestErrorFollowsLanguage(t *testing.T) {
	e := NewError("dialog.cancel")
	defer SetLanguage("it")
	if e.Error() != "Annulla" {
		t.Fatalf("it: %q", e.Error())
	}
	if err := SetLanguage("en"); err != nil {
		t.Fatal(err)
	}
	if e.Error() != "Cancel" {
		t.Fatalf("en: %q", e.Error())
	}
}
