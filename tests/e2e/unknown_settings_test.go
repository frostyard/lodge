package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const setupChoices = ".local/share/chezmoi/.lodge.toml"

func TestUnknownSetupSettingsGiveUpdateAdviceWithoutChangingFiles(t *testing.T) {
	p := newPerson(t)
	p.ok("setup")
	p.write(setupChoices, p.read(setupChoices)+"future_shell_option = true\n")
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

func TestUnrecognizedSetupChoicesGiveUpdateAdvice(t *testing.T) {
	for _, tc := range []struct{ name, contents, detail string }{
		{"higher version", "version = 2\ntools = []\n", "version 2"},
		{"unknown catalog tool", "version = 1\ntools = ['future-tool']\n", "future-tool is not in the catalog"},
		{"unknown installer", "version = 1\ntools = ['bat']\n[installer]\nbat = 'nix'\n", `bat = "nix"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPerson(t)
			p.ok("setup")
			p.write(setupChoices, tc.contents)
			before := p.snapshot()
			for _, command := range []string{"status", "apply"} {
				_, stderr := p.fails(command)
				mustSay(t, command, stderr, tc.detail, "Update Lodge", "check for a typo")
			}
			if p.snapshot() != before {
				t.Fatal("the refusals changed the home or setup repo")
			}
		})
	}
}

func TestSaveRefusesAnUnknownKeyAlongsideATypeError(t *testing.T) {
	p := newPerson(t)
	p.ok("setup")
	p.write(setupChoices, p.read(setupChoices)+"\n[git]\ndefaults = 'all'\nsigning = true\n")
	p.git("-c", "user.name=Your Name", "-c", "user.email=you@example.com", "commit", "-am", "A setting with the wrong type and a new key")
	p.write(".bashrc", p.read(".bashrc")+"\n# An edit to save\n")
	before, head := p.snapshot(), p.git("rev-parse", "HEAD")
	for _, args := range [][]string{{"save"}, {"save", "--dry-run"}, {"status"}} {
		_, stderr := p.fails(args...)
		mustSay(t, strings.Join(args, " "), stderr, "git.signing", "Update Lodge", "check for a typo")
		if p.snapshot() != before || p.git("rev-parse", "HEAD") != head {
			t.Fatalf("%v changed the home or setup repo", args)
		}
	}
}

func TestBashAdditionsRefuseAnUnknownSetupKey(t *testing.T) {
	p := newPerson(t)
	p.ok("setup")
	p.write(setupChoices, p.read(setupChoices)+"future = 1\n")
	before := p.snapshot()
	_, stderr := p.fails("apply", "--bash-additions", "--dry-run")
	mustSay(t, "Bash additions preview", stderr, "future", "Update Lodge", "check for a typo")
	if p.snapshot() != before {
		t.Fatal("the refusal changed the home or setup repo")
	}
}
