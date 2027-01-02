package e2e

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGuideReadsOnlyTheChosenTools(t *testing.T) {
	p := newPerson(t)
	_, stderr := p.fails("guide")
	mustSay(t, "guide without a setup", stderr, "`lodge setup` starts one")
	p.tool("zoxide", "exit 9") // A guide does not call the tool.
	p.tool("rg", "exit 9")
	p.tool("delta", "exit 9")
	p.ok("setup", "--tools", "zoxide,ripgrep,git-delta,micro,htop")
	p.write(".bashrc", "touch ~/a-shell-ran\n")
	before := p.snapshot()
	out, _ := p.ok("guide")
	mustSay(t, "guide", out, "htop\n", "Not installed or not on your PATH", "Jump to the folders you use most", "zoxide query proj", "rg word")
	mustNotSay(t, "guide", out, "fzf", "micro notes.txt", "When:")
	out, _ = p.ok("guide", "ripgrep")
	mustSay(t, "guide ripgrep", out, "When:", "rg word:", "rg -i word:")
	for command, name := range map[string]string{"rg": "ripgrep", "delta": "git-delta"} {
		byCommand, _ := p.ok("guide", command)
		byName, _ := p.ok("guide", name)
		if byCommand != byName || !strings.HasPrefix(byCommand, name+"\nWhen:") {
			t.Errorf("guide %s = %q, want the guide for %s: %q", command, byCommand, name, byName)
		}
	}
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
		Tools  []struct {
			Name string
			Try  []struct{ Input string }
		}
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || stderr != "" || !doc.DryRun || !doc.Detail ||
		len(doc.Tools) != 1 || doc.Tools[0].Name != "zoxide" || len(doc.Tools[0].Try) != 2 {
		t.Fatalf("guide JSON = %+v, error %v\n%s\n%s", doc, err, out, stderr)
	}
	if after := p.snapshot(); before != after || p.exists("a-shell-ran") {
		t.Fatal("guide changed the home or setup, asked an installer, or ran startup files")
	}
}

func TestGuideDoesNotAdvertisePickerKeysWithKeepBashKeys(t *testing.T) {
	p := newPerson(t)
	p.tool("fzf", "exit 9")
	p.tool("atuin", "exit 9")
	p.ok("setup", "--tools", "fzf,atuin")
	fzf, _ := p.ok("guide", "fzf")
	atuin, _ := p.ok("guide", "atuin")
	p.ok("shell", "--keep-bash-keys", "on")
	for tool, before := range map[string]string{"fzf": fzf, "atuin": atuin} {
		out, _ := p.ok("guide", tool)
		if before != out {
			t.Fatalf("guide %s changed with the Bash key choice: %q vs %q", tool, before, out)
		}
		mustNotSay(t, "guide "+tool, out, "Ctrl+", "Alt+")
	}
	mustSay(t, "guide fzf", fzf, "fzf: Open a picker")
	mustSay(t, "guide atuin", atuin, "atuin search --limit 5 git:")
}

// Choosing vi mode after Lodge's loader must still let Readline read the
// $if mode=vi section at the first prompt.
func TestGuideDoesNotInitializeReadlineAtStartup(t *testing.T) {
	script, err := exec.LookPath("script")
	if err != nil {
		t.Skip("util-linux script is not on PATH")
	}
	p := newPerson(t)
	bin := filepath.Join(filepath.Dir(p.log), "bin")
	if err := os.Symlink(lodgeBinary(t), filepath.Join(bin, "lodge")); err != nil {
		t.Fatal(err)
	}
	p.ok("setup")
	p.write(".bashrc", p.read(".bashrc")+"set -o vi\nPS1='test> '\n")
	p.write(".inputrc", `$if mode=vi
"\C-g": "echo mode-vi-loaded\C-m"
$endif
`)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, script, "-qec", "/bin/bash --noprofile -i", "/dev/null")
	cmd.Dir, cmd.Env = p.home, append(p.env, "TERM=dumb", "INPUTRC="+filepath.Join(p.home, ".inputrc"))
	cmd.Stdin = strings.NewReader("\x07echo hello\x1bhhx\nlodge guide\nexit\n")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Bash on a terminal: %v\n%q", err, out)
	}
	mustSay(t, "Bash with vi after Lodge's loader", string(out), "\r\nmode-vi-loaded\r\n", "\r\nhelo\r\n", "There are no tools in your setup.")
}
