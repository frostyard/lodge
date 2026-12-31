package repocheck

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var makeTarget = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9_.-]*):([^=]|$)`)

// Every Makefile target is a command, not a file. The repository has a test/
// directory, so a `test` target that is not .PHONY prints "'test' is up to
// date" and runs nothing.
func TestEveryMakeTargetIsPhony(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	var phony, targets []string
	for line := range strings.SplitSeq(string(data), "\n") {
		if rest, ok := strings.CutPrefix(line, ".PHONY:"); ok {
			phony = append(phony, strings.Fields(rest)...)
			continue
		}
		if m := makeTarget.FindStringSubmatch(line); m != nil {
			targets = append(targets, m[1])
		}
	}
	if len(targets) == 0 {
		t.Fatal("found no target in the Makefile")
	}
	for _, target := range targets {
		if !slices.Contains(phony, target) {
			t.Errorf("target %q is not in .PHONY", target)
		}
	}
	for _, name := range phony {
		if !slices.Contains(targets, name) {
			t.Errorf(".PHONY names %q, which is not a target", name)
		}
	}
}
