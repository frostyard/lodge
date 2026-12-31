package repocheck

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repoRoot returns the directory that holds go.mod, found by walking up from
// the test's working directory.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the test directory")
		}
		dir = parent
	}
}

// The module path is the one the archived Lodge used, so the two share one
// version history on Go's module index (ADR-0006).
func TestModulePathIsFrostyardLodge(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(string(data), "\n")
	if want := "module github.com/frostyard/lodge"; strings.TrimSpace(first) != want {
		t.Fatalf("go.mod starts with %q, want %q", first, want)
	}
}

// The archived Lodge published github.com/frostyard/lodge/kit as a module of
// its own, up to v0.6.0, and Go's module index keeps those versions. A
// top-level kit directory here would make that import path mean two things
// (ADR-0006).
func TestNoTopLevelKitPackage(t *testing.T) {
	_, err := os.Lstat(filepath.Join(repoRoot(t), "kit"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a top-level kit entry exists (err=%v): pick another name", err)
	}
}
