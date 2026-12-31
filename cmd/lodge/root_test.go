package lodge

import (
	"bytes"
	"strings"
	"testing"
)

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
