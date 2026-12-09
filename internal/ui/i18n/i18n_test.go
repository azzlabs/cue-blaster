package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestTranslate(t *testing.T) {
	if got := T("transport.go"); got != "GO" {
		t.Fatalf("T(transport.go) = %q", got)
	}
	if got := T("transport.next", "2 · Ingresso"); got != "prossima: 2 · Ingresso" {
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
			if !ok || sel.Sel.Name != "T" {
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
				t.Errorf("%s: chiave %q assente in it.json", fset.Position(lit.Pos()), key)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
