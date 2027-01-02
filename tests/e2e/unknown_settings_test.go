package e2e

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUnknownSetupSettingsGiveUpdateAdviceWithoutChangingFiles(t *testing.T) {
	p := newPerson(t)
	p.ok("setup")
	const choices = ".local/share/chezmoi/.lodge.toml"
	p.write(choices, p.read(choices)+"future_shell_option = true\n")
	p.git("-c", "user.name=Your Name", "-c", "user.email=you@example.com", "commit", "-am", "A choice from another Lodge")
	p.write(".bashrc", p.read(".bashrc")+"\n# An edit to save\n")
	if err := os.Remove(filepath.Join(p.home, ".local/state/lodge/lock")); err != nil {
		t.Fatal(err)
	}
	before := p.snapshot()
	for _, command := range []string{"status", "apply", "setup", "save"} {
		_, stderr := p.fails(command)
		mustSay(t, command, stderr, ".lodge.toml", "future_shell_option", "Update Lodge", "if a newer Lodge", "check for a typo")
		if p.snapshot() != before {
			t.Fatalf("%s changed the home or setup repo", command)
		}
	}
	out, _ := p.fails("apply", "--json", "--dry-run")
	mustSay(t, "JSON error", out, `"message"`, "future_shell_option", "Update Lodge", "check for a typo")
	if p.snapshot() != before {
		t.Fatal("dry run changed the home or setup repo")
	}
}
