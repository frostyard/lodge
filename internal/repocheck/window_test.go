package repocheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// windowFiles parses the Go files of the window's two packages: the test
// files when tests is true, else the others.
func windowFiles(t *testing.T, tests bool) (*token.FileSet, []*ast.File) {
	t.Helper()
	root := repoRoot(t)
	fset := token.NewFileSet()
	var files []*ast.File
	for _, dir := range []string{"internal/window", "cmd/lodge-window"} {
		paths, err := filepath.Glob(filepath.Join(root, dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") != tests {
				continue
			}
			file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, file)
		}
	}
	if len(files) == 0 {
		t.Fatal("found no Go file of the window, so this check covers nothing")
	}
	return fset, files
}

// TestTheWindowRunsNoProgramItself guards ADR-0006 and ADR-0020: the
// window can do nothing the command cannot, so it calls the package lodge
// and starts no chezmoi, Git or installer of its own.
func TestTheWindowRunsNoProgramItself(t *testing.T) {
	fset, files := windowFiles(t, false)
	for _, file := range files {
		for _, imp := range file.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if path == "os/exec" || path == "syscall" {
				t.Errorf("%s: the window imports %s; a program that changes a setup runs in the package lodge",
					fset.Position(imp.Pos()), path)
			}
		}
	}
}

// TestWindowTestsNeverOpenTheRealHome guards the rule that no test touches
// the developer's home: Run and NewEngine work on the home directory of
// the person who runs the program, so no test calls them.
func TestWindowTestsNeverOpenTheRealHome(t *testing.T) {
	fset, files := windowFiles(t, true)
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			name := ""
			switch fn := call.Fun.(type) {
			case *ast.Ident:
				name = fn.Name
			case *ast.SelectorExpr:
				if pkg, ok := fn.X.(*ast.Ident); ok && pkg.Name == "window" {
					name = fn.Sel.Name
				}
			}
			if name == "Run" || name == "NewEngine" {
				t.Errorf("%s: %s works on the real home directory; a test gets its window from newPerson",
					fset.Position(call.Pos()), name)
			}
			return true
		})
	}
}

// TestMakeBuildsTheWindowAsTheReleaseDoes guards the window's build
// (ADR-0020): every line of the Makefile that builds it turns CGO off and
// makes MyGo's production build, without the inspector.
func TestMakeBuildsTheWindowAsTheReleaseDoes(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	makefile := string(data)
	for _, want := range []string{
		"WINDOW_TAGS := mygo_noinspector\n",
		"-X github.com/egoist/mygo.production=1\"\n",
	} {
		if !strings.Contains(makefile, want) {
			t.Errorf("the Makefile does not hold %q", want)
		}
	}
	builds := 0
	for line := range strings.Lines(makefile) {
		if !strings.Contains(line, "./cmd/lodge-window") {
			continue
		}
		builds++
		for _, want := range []string{"CGO_ENABLED=0 ", "-tags $(WINDOW_TAGS) ", "$(WINDOW_LDFLAGS) "} {
			if !strings.Contains(line, want) {
				t.Errorf("a line that builds the window has no %q:\n%s", strings.TrimSpace(want), line)
			}
		}
	}
	// make build, and make ci for linux amd64 and arm64.
	if builds != 3 {
		t.Errorf("the Makefile builds the window in %d lines, want 3", builds)
	}
}
