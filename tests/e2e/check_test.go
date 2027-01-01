package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// tool puts a stand-in for a catalog tool on the person's PATH: a program
// that prints lines for Bash, as the tool's own `init` command does.
func (p *person) tool(name, lines string) {
	p.t.Helper()
	script := "#!/bin/sh\ncat <<'LODGE_TEST_END'\n" + lines + "\nLODGE_TEST_END\n"
	if err := os.WriteFile(filepath.Join(filepath.Dir(p.log), "bin", name), []byte(script), 0o755); err != nil {
		p.t.Fatal(err)
	}
}

func (p *person) exists(rel string) bool {
	p.t.Helper()
	_, err := os.Stat(filepath.Join(p.home, filepath.FromSlash(rel)))
	return err == nil
}

func TestAPersonChecksTheirShell(t *testing.T) {
	p := newPerson(t)
	_, stderr := p.fails("check")
	mustSay(t, "check without a setup", stderr, "`lodge setup` starts one")

	p.tool("zoxide", `z() { echo "zoxide goes to $1"; }
__zoxide_hook() { :; }
PROMPT_COMMAND="${PROMPT_COMMAND:+$PROMPT_COMMAND;}__zoxide_hook"`)
	p.tool("fzf", `fzf-file-widget() { :; }
bind -m emacs -x '"\C-t": fzf-file-widget'`)
	p.ok("setup", "--tools", "zoxide,fzf,bat")
	entry := p.read(".bashrc")

	stdout, _ := p.ok("check")
	mustSay(t, "check of a shell that only loads Lodge", stdout,
		"Your shell has everything that the tools of your setup set up: fzf and zoxide.\n",
		"Keys that the tools of your setup bind:\n  Ctrl+R  fzf\n  Ctrl+T  fzf\n  Alt+C   fzf\n")
	mustNotSay(t, "check of a shell that only loads Lodge", stdout, "another way", "every prompt", "nothing of", "add nothing")
	// Every list is there, also when it is empty.
	stdout, _ = p.ok("check", "--json")
	mustSay(t, "check --json of a shell that only loads Lodge", stdout,
		`"compared": true`, `"clean": true`, `"clashes": []`, `"lost_hooks": []`, `"inactive": []`, `"dropped": []`)
	// check takes no argument.
	p.fails("check", "zoxide")

	// Lines of the person's own that replace what the tools set up. A
	// clash is not a failure.
	p.write(".bashrc", entry+"alias z='echo mine'\nbind '\"\\C-t\": transpose-chars'\nPROMPT_COMMAND='history -a'\nalias gs='git status'\n")
	before := p.snapshot()
	stdout, _ = p.ok("check")
	mustSay(t, "check", stdout,
		"Lodge compared a Bash that has only the lines of your setup's tools with one that reads your startup files.\n",
		"  Ctrl+T  Bash's transpose-chars, not fzf's binding\n",
		"  z       your alias, not zoxide's function\n",
		"Your lines come after Lodge's, so yours is the one in use.",
		"  zoxide  __zoxide_hook (PROMPT_COMMAND)\n",
		"`PROMPT_COMMAND+=('your command')` adds to it.\n",
		"  Ctrl+T  fzf; your shell has it another way\n")
	mustNotSay(t, "check", stdout, "gs", "Your shell has everything")

	stdout, _ = p.ok("check", "--json")
	var doc struct {
		DryRun    bool     `json:"dry_run"`
		Compared  bool     `json:"compared"`
		Clean     bool     `json:"clean"`
		Tools     []string `json:"tools"`
		NotLoaded bool     `json:"not_loaded"`
		Keys      []struct {
			Key  string   `json:"key"`
			Tool string   `json:"tool"`
			Also []string `json:"also"`
		} `json:"keys"`
		Clashes []struct {
			Tool      string `json:"tool"`
			Kind      string `json:"kind"`
			Name      string `json:"name"`
			Key       string `json:"key"`
			Keymap    string `json:"keymap"`
			Lodge     string `json:"lodge"`
			YoursKind string `json:"yours_kind"`
			Yours     string `json:"yours"`
		} `json:"clashes"`
		LostHooks []struct {
			Tool     string `json:"tool"`
			Variable string `json:"variable"`
			Command  string `json:"command"`
		} `json:"lost_hooks"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("check --json printed something that is not one JSON document: %v\n%s", err, stdout)
	}
	if doc.DryRun || !doc.Compared || doc.Clean || doc.NotLoaded || !slices.Equal(doc.Tools, []string{"fzf", "zoxide", "lodge"}) ||
		len(doc.Keys) != 3 || len(doc.Clashes) != 2 || len(doc.LostHooks) != 1 {
		t.Fatalf("check --json = %+v, want two clashes and one lost hook\n%s", doc, stdout)
	}
	if c := doc.Clashes[0]; c.Tool != "fzf" || c.Kind != "key" || c.Name != `\C-t` || c.Key != "Ctrl+T" || c.Keymap != "emacs" ||
		c.Lodge != `command "fzf-file-widget"` || c.YoursKind != "key" || c.Yours != "readline transpose-chars" {
		t.Errorf("the first clash is %+v", c)
	}
	if c := doc.Clashes[1]; c.Tool != "zoxide" || c.Kind != "function" || c.Name != "z" || c.Key != "" || c.Keymap != "" ||
		!strings.Contains(c.Lodge, "zoxide goes to") || c.YoursKind != "alias" || c.Yours != "echo mine" {
		t.Errorf("the second clash is %+v", c)
	}
	if h := doc.LostHooks[0]; h.Tool != "zoxide" || h.Variable != "PROMPT_COMMAND" || h.Command != "__zoxide_hook" {
		t.Errorf("the lost hook is %+v", h)
	}
	mustSay(t, "the lists of check --json", stdout, `"inactive": []`, `"dropped": []`, `"also": []`)
	if after := p.snapshot(); after != before {
		t.Fatalf("lodge check changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}

	// A dry run starts no shell, so it runs no startup file.
	p.write(".bashrc", p.read(".bashrc")+"touch ~/a-shell-ran\n")
	before = p.snapshot()
	stdout, _ = p.ok("check", "--dry-run")
	mustSay(t, "a dry run of check", stdout, "Dry run: no shell was started.\n", "Would start Bash twice", "fzf and zoxide.\n", "  Ctrl+T  fzf\n")
	stdout, _ = p.ok("check", "-n", "--json")
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.DryRun || doc.Compared || len(doc.Clashes) != 0 {
		t.Fatalf("check --dry-run --json = %+v (%v), want a dry run that compared nothing\n%s", doc, err, stdout)
	}
	if after := p.snapshot(); after != before || p.exists("a-shell-ran") {
		t.Fatalf("a dry run of check started a shell or changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	p.ok("check")
	if !p.exists("a-shell-ran") {
		t.Fatal("lodge check did not run the person's startup file")
	}

	// A startup file that ends the shell.
	p.write(".bashrc", entry+"exit 3\n")
	_, stderr = p.fails("check")
	mustSay(t, "check of a shell that ends early", stderr,
		"a Bash with your startup files stopped before Lodge could read it (exit status 3)",
		"A line of your startup files ends the shell")
	stdout, _ = p.fails("check", "--json")
	var failure struct {
		Error   bool   `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(stdout), &failure); err != nil || !failure.Error || !strings.Contains(failure.Message, "stopped before Lodge could read it") {
		t.Fatalf("a failed check --json = %+v (%v), want an error document\n%s", failure, err, stdout)
	}

	// A ~/.bashrc that does not load Lodge's lines.
	p.write(".bashrc", "# only my own lines\n")
	stdout, _ = p.ok("check")
	mustSay(t, "check without Lodge's line", stdout,
		"~/.bashrc does not load Lodge's part, so your shell has nothing of your setup's tools.\n",
		"    "+strings.TrimSpace(entry)+"\n", "Put the line back, then run `lodge save`.\n")

	// Lodge's lines on this computer are not the setup's.
	p.write(".bashrc", entry)
	p.write(".config/lodge/shell.bash", "# edited by hand\n")
	_, stderr = p.fails("check")
	mustSay(t, "check with an edited shell.bash", stderr,
		"this computer is not in line with your setup", "`lodge apply` brings this computer in line")
}
