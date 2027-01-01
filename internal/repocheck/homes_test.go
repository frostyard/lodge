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

// TestCommandTestsSetTheirEnvironment guards the same rule for the tests
// that run the real binary: the handlers work on the home directory that
// HOME names, so every function in tests/e2e that starts the binary, or the
// window's, sets the program's environment, and none passes on the
// developer's.
func TestCommandTestsSetTheirEnvironment(t *testing.T) {
	dir := filepath.Join(repoRoot(t), "tests", "e2e")
	fset := token.NewFileSet()
	pkgs, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, path := range pkgs {
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			runsBinary, setsEnv := false, false
			var environ []token.Pos
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CallExpr:
					if isCall(n, "os", "Environ") {
						environ = append(environ, n.Pos())
					}
					if isCall(n, "exec", "Command") && len(n.Args) > 0 {
						if first, ok := n.Args[0].(*ast.CallExpr); ok {
							if name, ok := first.Fun.(*ast.Ident); ok && (name.Name == "lodgeBinary" || name.Name == "windowBinary") {
								runsBinary = true
							}
						}
					}
				case *ast.AssignStmt:
					for _, lhs := range n.Lhs {
						if sel, ok := lhs.(*ast.SelectorExpr); ok && sel.Sel.Name == "Env" {
							setsEnv = true
						}
					}
				}
				return true
			})
			if !runsBinary {
				continue
			}
			checked++
			for _, pos := range environ {
				t.Errorf("%s: os.Environ passes the developer's HOME to the binary", fset.Position(pos))
			}
			if !setsEnv {
				t.Errorf("%s: %s runs the lodge binary without setting its environment, so it works on the real home directory",
					fset.Position(fn.Pos()), fn.Name.Name)
			}
		}
	}
	if checked == 0 {
		t.Fatal("found no function in tests/e2e that runs the binary, so this check covers nothing")
	}
}

// isCall reports whether call is pkg.name(...).
func isCall(call *ast.CallExpr, pkg, name string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name == pkg
}
