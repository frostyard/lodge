package lodge

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// TestCommandsAreTheOnesTheTestsKnow lists the commands. A command that
// changes something honors --dry-run: when you add one, add it to
// TestDryRunFlagChangesNothing in tests/e2e, and then to this list.
func TestCommandsAreTheOnesTheTestsKnow(t *testing.T) {
	var got []string
	for _, cmd := range NewRootCmd().Commands() {
		got = append(got, cmd.Name())
		if cmd.Short == "" || cmd.Long == "" {
			t.Errorf("lodge %s has no help text", cmd.Name())
		}
	}
	slices.Sort(got)
	want := []string{"add", "apply", "catalog", "check", "git", "guide", "history", "install", "remove", "save", "setup", "shell", "status", "sync", "undo"}
	if !slices.Equal(got, want) {
		t.Fatalf("commands = %q, want %q", got, want)
	}
}

func TestRootCommandPrintsHelp(t *testing.T) {
	cmd := NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(nil)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("lodge with no arguments: %v", err)
	}
	if !strings.Contains(out.String(), "Lodge sets up your terminal") {
		t.Fatalf("help does not say what Lodge is:\n%s", out.String())
	}
}

func TestRootCommandRejectsUnknownArguments(t *testing.T) {
	cmd := NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"no-such-command"})
	if err := cmd.Execute(); err == nil {
		t.Fatalf("lodge no-such-command: want an error, got none; output:\n%s", out.String())
	}
}
