package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestGuideReadsOnlyTheChosenTools(t *testing.T) {
	p := newPerson(t)
	_, stderr := p.fails("guide")
	mustSay(t, "guide without a setup", stderr, "`lodge setup` starts one")
	p.tool("zoxide", "exit 9") // A guide does not call the tool.
	p.tool("rg", "exit 9")
	p.ok("setup", "--tools", "zoxide,ripgrep,micro,htop")
	p.write(".bashrc", "touch ~/a-shell-ran\n")
	before := p.snapshot()
	out, _ := p.ok("guide")
	mustSay(t, "guide", out, "htop\n", "Not installed or not on your PATH", "Jump to the folders you use most", "zoxide query proj", "rg word")
	mustNotSay(t, "guide", out, "Alt+H", "fzf", "micro notes.txt", "When:")
	out, _ = p.ok("guide", "ripgrep")
	mustSay(t, "guide ripgrep", out, "When:", "rg word:", "rg -i word:")
	out, _ = p.ok("guide", "micro")
	mustSay(t, "guide micro", out, "Not installed or not on your PATH")
	mustNotSay(t, "guide micro", out, "micro notes.txt")
	out, _ = p.ok("guide", "htop")
	if out != "htop\n" {
		t.Fatalf("guide htop invented advice: %s", out)
	}
	_, stderr = p.fails("guide", "xz")
	mustSay(t, "guide for a tool outside the setup", stderr, "not a tool in your setup")
	out, stderr = p.ok("guide", "zoxide", "--json", "--dry-run", "--silent")
	var doc struct {
		DryRun bool `json:"dry_run"`
		Detail bool `json:"detail"`
		AltH   bool `json:"alt_h"`
		Tools  []struct {
			Name string
			Try  []struct{ Input string }
		}
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || stderr != "" || !doc.DryRun || !doc.Detail || doc.AltH ||
		len(doc.Tools) != 1 || doc.Tools[0].Name != "zoxide" || len(doc.Tools[0].Try) != 2 {
		t.Fatalf("guide JSON = %+v, error %v\n%s\n%s", doc, err, out, stderr)
	}
	if after := p.snapshot(); before != after || p.exists("a-shell-ran") {
		t.Fatal("guide changed the home or setup, asked an installer, or ran startup files")
	}
}

func TestGuideUsesTheCurrentBashAndKeepsAPersonalKey(t *testing.T) {
	p := newPerson(t)
	bin := filepath.Join(filepath.Dir(p.log), "bin")
	if err := os.Symlink(lodgeBinary(t), filepath.Join(bin, "lodge")); err != nil {
		t.Fatal(err)
	}
	p.tool("fzf", `fzf-file-widget() { :; }
__fzf_history__() { :; }
bind -m emacs -x '"\C-t": fzf-file-widget'
bind -m emacs -x '"\C-r": __fzf_history__'`)
	p.tool("zoxide", `__zoxide_z() { :; }
__zoxide_zi() { :; }
z() { __zoxide_z "$@"; }
zi() { __zoxide_zi "$@"; }`)
	p.ok("setup", "--tools", "fzf,zoxide")
	entry := p.read(".bashrc")
	p.write(".inputrc", `set keymap vi-insert
"\eh": "mine"
set keymap emacs
`)
	out, _ := p.ok("check", "--json")
	mustSay(t, "check sees only free Alt+H", out, "\"guide_keymaps\": [\n    \"emacs\"\n  ]")

	bash := func(script string) string {
		t.Helper()
		cmd := exec.Command("/bin/bash", "--noprofile", "--norc", "-ic", script)
		cmd.Dir, cmd.Env = p.home, p.env
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("bash: %v\n%s", err, out)
		}
		return string(out)
	}
	out = bash(entry + `lodge guide fzf
lodge guide zoxide`)
	mustSay(t, "guide in Bash", out, "Ctrl+T:", "Ctrl+R:", "z proj:", "zi:", "Press Alt+H")
	out = bash(entry + `bind -m emacs '"\C-r": reverse-search-history'
bind -m emacs '"\C-t": transpose-chars'
bind -m emacs '"\eh": "mine too"'
alias z='cd /'
lodge guide fzf
lodge guide zoxide`)
	mustNotSay(t, "guide after live changes", out, "Ctrl+T:", "Ctrl+R:", "z proj:", "Press Alt+H")
	p.write(".inputrc", "set editing-mode vi\n"+p.read(".inputrc"))
	out = bash(entry + `
lodge guide
bind -m vi-insert -s`)
	mustSay(t, "personal Alt+H in vi insert", out, `"\eh": "mine"`)
	mustNotSay(t, "personal Alt+H in vi insert", out, "Press Alt+H")
}
