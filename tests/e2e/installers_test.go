package e2e

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// shell runs a script in a Bash that reads the person's ~/.bashrc, in a
// folder of theirs that is not the home directory. An interactive one is
// what a terminal window starts.
func (p *person) shell(interactive bool, script string) (stdout, stderr string) {
	p.t.Helper()
	dir := filepath.Join(p.home, "work")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		p.t.Fatal(err)
	}
	args := []string{"--noprofile", "--norc", "-c", ". ~/.bashrc\n" + script}
	if interactive {
		args = slices.Insert(args, 2, "-i")
	}
	cmd := exec.Command("bash", args...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	cmd.Dir = dir
	cmd.Env = append(slices.Clone(p.env), "PWD="+dir)
	if err := cmd.Run(); err != nil {
		p.t.Fatalf("bash: %v\n%s", err, errOut.String())
	}
	return out.String(), errOut.String()
}

// installs returns the calls that reached the stand-ins for Homebrew and
// mise, and forgets them.
func (p *person) installs() string {
	p.t.Helper()
	data, err := os.ReadFile(p.log)
	if err != nil && !os.IsNotExist(err) {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(p.log, nil, 0o644); err != nil {
		p.t.Fatal(err)
	}
	var calls []string
	for line := range strings.Lines(string(data)) {
		if !strings.HasPrefix(line, " ") {
			calls = append(calls, strings.TrimSpace(line))
		}
	}
	return strings.Join(calls, "; ")
}

// TestBrewAndMiseSayWhichInstallerHoldsATool: in a person's terminal,
// `brew install` and `mise use -g` stop for a tool that Lodge installs with
// the other installer, and say what to run.
func TestBrewAndMiseSayWhichInstallerHoldsATool(t *testing.T) {
	p := newPerson(t)
	p.ok("setup", "--tools", "bat,node")
	p.installs()

	for _, tc := range []struct{ call, says string }{
		{"brew install node", "lodge: Lodge installs node with mise, so that one installer holds each tool. To install it:\n" +
			"  lodge install node\nTo go on with Homebrew:\n  command brew install node\n"},
		{"brew install jq node@22", "  lodge install node --version 22\nTo go on with Homebrew:\n  command brew install jq node@22\n"},
		{"mise use -g bat@1", "lodge: Lodge installs bat with Homebrew, so that one installer holds each tool. To install it:\n" +
			"  lodge install bat\nTo go on with mise:\n  command mise use -g bat@1\n"},
		{"mise use --global ripgrep", "  lodge install ripgrep\n"},
		{"cd ~ && mise use jq", "  lodge install jq\nTo go on with mise:\n  command mise use jq\n"},
		{"mise use -g node@20", "lodge: node is in your setup, and Lodge writes the version that mise installs. To change it:\n" +
			"  lodge install node --version 20\nTo go on with mise:\n  command mise use -g node@20\n"},
	} {
		stdout, stderr := p.shell(true, tc.call+"; echo \"status $?\"")
		if stdout != "status 1\n" {
			t.Errorf("`%s` printed %q, want nothing of the program and status 1", tc.call, stdout)
		}
		mustSay(t, "`"+tc.call+"`", stderr, tc.says)
		if calls := p.installs(); calls != "" {
			t.Errorf("`%s` reached an installer: %s", tc.call, calls)
		}
	}

	// Everything else goes on, and `command` goes past Lodge.
	for _, call := range []string{
		"brew install jq", "brew install bat", "brew install --cask node", "brew upgrade node",
		"mise use -g go", "mise use bat", "mise use -g aqua:sharkdp/bat", "mise install bat",
		"command brew install node", "command mise use -g bat",
	} {
		stdout, stderr := p.shell(true, call+"; echo \"status $?\"")
		if !strings.HasSuffix(stdout, "status 0\n") || strings.Contains(stderr, "lodge:") {
			t.Errorf("`%s` printed %q and %q, want it to go on", call, stdout, stderr)
		}
		if calls, want := p.installs(), strings.TrimPrefix(call, "command "); calls != want {
			t.Errorf("`%s` reached the installers as %q, want %q", call, calls, want)
		}
	}

	// A script calls the programs themselves.
	if stdout, stderr := p.shell(false, "brew install node; mise use -g bat; type -t brew mise"); !strings.HasSuffix(stdout, "file\nfile\n") || strings.Contains(stderr, "lodge:") {
		t.Errorf("a script printed %q and %q, want both programs", stdout, stderr)
	}
	if calls := p.installs(); calls != "brew install node; mise use -g bat" {
		t.Errorf("a script reached the installers as %q", calls)
	}

	// What the message names works.
	p.ok("install", "node", "--version", "20")
	p.installs()

	// A tool outside the catalog that Lodge gives to mise.
	if _, stderr := p.shell(true, "brew install deno"); strings.Contains(stderr, "lodge:") {
		t.Errorf("`brew install deno` stopped before deno was in the setup: %s", stderr)
	}
	p.ok("install", "deno")
	p.installs()
	_, stderr := p.shell(true, "brew install deno; mise use -g deno@2; true")
	mustSay(t, "the two installers for a tool outside the catalog", stderr,
		"lodge: Lodge installs deno with mise, so that one installer holds each tool.",
		"lodge: deno is in your setup, and Lodge writes the version that mise installs. To change it:\n  lodge install deno --version 2\n")
	if calls := p.installs(); calls != "" {
		t.Errorf("a stopped call reached an installer: %s", calls)
	}

	// A tool that left the setup: mise may keep it again, and Homebrew
	// still is not its installer.
	p.ok("remove", "node")
	p.installs()
	_, stderr = p.shell(true, "mise use -g node@20; brew install node; true")
	mustSay(t, "`brew install node` after the removal", stderr, "lodge: Lodge installs node with mise")
	mustNotSay(t, "`mise use -g node@20` after the removal", stderr, "is in your setup")
	if calls := p.installs(); calls != "mise use -g node@20" {
		t.Errorf("after the removal the installers got %q, want mise's call only", calls)
	}

	// The shell check counts Lodge's lines as a part of the shell file.
	stdout, _ := p.ok("check")
	mustSay(t, "check", stdout, "It has Lodge's `brew` and `mise`, which stop an install that belongs to the other installer.\n")
	stdout, _ = p.ok("check", "--json")
	var doc struct {
		Clean bool     `json:"clean"`
		Tools []string `json:"tools"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.Clean || !slices.Equal(doc.Tools, []string{"mise", "lodge"}) {
		t.Fatalf("check --json = %+v (%v), want a clean report of mise's lines and Lodge's own\n%s", doc, err, stdout)
	}

	// A line of the person's after Lodge's wins, and check says so.
	p.write(".bashrc", p.read(".bashrc")+"unset -f brew\n")
	if _, stderr := p.shell(true, "brew install deno"); strings.Contains(stderr, "lodge:") {
		t.Errorf("`brew install deno` stopped although the person took the function away: %s", stderr)
	}
	stdout, _ = p.ok("check")
	mustSay(t, "check after the person's line", stdout, "  brew  nothing, where Lodge set up a function\n")
}

func TestNewBashFindsLocalMiseWithoutALogin(t *testing.T) {
	p := newPerson(t)
	bin := filepath.Join(filepath.Dir(p.home), "bin")
	p.ok("setup", "--tools", "node")
	local := filepath.Join(p.home, ".local", "bin")
	if err := os.MkdirAll(local, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(bin, "mise"), filepath.Join(local, "mise")); err != nil {
		t.Fatal(err)
	}
	out, _ := p.shell(true, `set -eu
[ "$(type -P mise)" = "$HOME/.local/bin/mise" ]
[ "$(type -t mise)" = function ]
[ -n "$PROMPT_COMMAND" ]
path=$PATH
. ~/.bashrc
[ "$path" = "$PATH" ]
declare -F __lodge_mise
`)
	mustSay(t, "a new terminal with Lodge's lines", out, "__lodge_mise")
	// If mise is already on PATH, do not change its precedence.
	if err := os.Symlink(filepath.Join(local, "mise"), filepath.Join(bin, "mise")); err != nil {
		t.Fatal(err)
	}
	out, _ = p.shell(true, "type -P mise")
	mustSay(t, "a terminal with mise on PATH", out, filepath.Join(bin, "mise"))
}
