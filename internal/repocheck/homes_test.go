package repocheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestEngineTestsNameTheirHome guards the rule that no test touches the
// developer's home directory: a lodge.Options without Home means the real
// one, so every Options value in a test file sets Home.
func TestEngineTestsNameTheirHome(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()
	checked := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); path != root && (strings.HasPrefix(name, ".") || name == "testdata" || name == "build") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok || !isLodgeOptions(lit.Type, file.Name.Name) {
				return true
			}
			checked++
			for _, elt := range lit.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					if key, ok := kv.Key.(*ast.Ident); ok && key.Name == "Home" {
						return true
					}
				}
			}
			t.Errorf("%s: a lodge.Options without Home works on the real home directory", fset.Position(lit.Pos()))
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("found no lodge.Options in a test file, so this check covers nothing")
	}
}

// isLodgeOptions reports whether expr is the type lodge.Options, or Options
// inside package lodge.
func isLodgeOptions(expr ast.Expr, pkg string) bool {
	switch e := expr.(type) {
	case *ast.SelectorExpr:
		x, ok := e.X.(*ast.Ident)
		return ok && x.Name == "lodge" && e.Sel.Name == "Options"
	case *ast.Ident:
		return pkg == "lodge" && e.Name == "Options"
	}
	return false
}
