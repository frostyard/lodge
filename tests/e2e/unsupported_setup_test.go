package e2e

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUnsupportedSetupGivesUpdateAdviceWithoutWrites(t *testing.T) {
	for _, tc := range []struct{ name, choices, detail string }{
		{"unknown key", "version = 1\ntools = []\nfuture = 1\n", "future"},
		{"new catalog tool", "version = 1\ntools = ['new-tool']\n", "new-tool"},
		{"new version", "version = 2\ntools = []\n", "version 2"},
		{"new installer", "version = 1\ntools = ['fzf']\n[installer]\nfzf = 'nix'\n", "nix"},
		{"new value type", "version = 1\ntools = []\n[git]\ndefaults = 'all'\n", "Defaults"},
		{"type and key", "version = 1\ntools = []\n[git]\ndefaults = 'all'\nsigning = true\n", "git.signing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPerson(t)
			p.ok("setup")
			p.write(".kept", "a file to forget\n")
			p.ok("add", "./.kept")
			p.write(".local/share/chezmoi/.lodge.toml", tc.choices)
			p.git("-c", "user.name=Your Name", "-c", "user.email=you@example.com", "commit", "-am", "Choices from another Lodge")
			p.write(".bashrc", p.read(".bashrc")+"\n# An edit to save\n")
			p.write(".new-file", "a file to keep\n")
			if err := os.Remove(filepath.Join(p.home, ".local/state/lodge/lock")); err != nil {
				t.Fatal(err)
			}
			before := p.snapshot()
			for _, args := range [][]string{
				{"status"}, {"guide"}, {"shell", "--keep-bash-keys", "on"}, {"save"},
				{"add", "./.new-file"}, {"remove", "./.kept"}, {"apply", "--bash-additions"},
			} {
				_, stderr := p.fails(args...)
				mustSay(t, args[0], stderr, ".lodge.toml", tc.detail, "Update Lodge")
				if p.snapshot() != before {
					t.Fatalf("%v changed the home or setup", args)
				}
			}
			out, _ := p.fails("apply", "--bash-additions", "--json", "--dry-run")
			mustSay(t, "dry run JSON", out, `"message"`, tc.detail, "Update Lodge")
			if p.snapshot() != before {
				t.Fatal("the dry-run refusal changed the home or setup")
			}
		})
	}
}
