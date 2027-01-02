package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/frostyard/lodge/internal/testhome"
)

// lose makes the stand-in for installer forget a tool, as an uninstall
// with that installer does.
func (p *person) lose(installer, tool string) {
	p.t.Helper()
	if err := testhome.Lose(p.log, installer, tool); err != nil {
		p.t.Fatal(err)
	}
}

// notInstalled returns what `lodge status --json` lists under
// not_installed, as "name installer version", and whether it says clean.
func (p *person) notInstalled() (tools []string, clean bool) {
	p.t.Helper()
	stdout, _ := p.ok("status", "--json")
	var st struct {
		Clean        bool `json:"clean"`
		NotInstalled []struct {
			Name      string `json:"name"`
			Installer string `json:"installer"`
			Version   string `json:"version"`
		} `json:"not_installed"`
	}
	if err := json.Unmarshal([]byte(stdout), &st); err != nil {
		p.t.Fatalf("lodge status --json: %v\n%s", err, stdout)
	}
	if st.NotInstalled == nil {
		p.t.Fatalf("lodge status --json has no list not_installed:\n%s", stdout)
	}
	tools = []string{}
	for _, t := range st.NotInstalled {
		tools = append(tools, strings.TrimSpace(t.Name+" "+t.Installer+" "+t.Version))
	}
	return tools, st.Clean
}

// TestAPersonUninstallsAToolOfTheirSetup: a tool of the setup is
// uninstalled with its installer, behind Lodge's back. `lodge status` says
// so, and `lodge apply` installs the tool again.
func TestAPersonUninstallsAToolOfTheirSetup(t *testing.T) {
	p := newPerson(t)
	p.ok("setup", "--tools", "bat,ripgrep,node")
	if tools, clean := p.notInstalled(); len(tools) != 0 || !clean {
		t.Fatalf("after the setup, not_installed = %v and clean = %v", tools, clean)
	}

	p.lose("brew", "bat")
	p.lose("mise", "node")
	stdout, _ := p.ok("status")
	mustSay(t, "status", stdout,
		"These tools of your setup are not installed on this computer:\n  bat (Homebrew)\n  node lts (mise)\n`lodge apply` installs them.\n")
	mustNotSay(t, "status", stdout, "This computer matches your setup.", "install script")
	if tools, clean := p.notInstalled(); !slices.Equal(tools, []string{"bat brew", "node mise lts"}) || clean {
		t.Fatalf("not_installed = %v and clean = %v, want bat and node, and not clean", tools, clean)
	}

	before := p.snapshot()
	stdout, _ = p.ok("apply", "--dry-run")
	mustSay(t, "apply --dry-run", stdout, "Dry run: nothing was changed.",
		"Would bring this computer in line with your setup.",
		"Would run the install script, which calls Homebrew and mise.")
	if p.snapshot() != before {
		t.Fatal("apply --dry-run changed something")
	}

	p.installs()
	stdout, _ = p.ok("apply")
	mustSay(t, "apply", stdout, "This computer is in line with your setup.")
	mustNotSay(t, "apply", stdout, "Still not installed")
	if calls := p.installs(); !strings.Contains(calls, "brew bundle") || !strings.Contains(calls, "mise install") {
		t.Fatalf("apply called %q, want both installers", calls)
	}
	stdout, _ = p.ok("status")
	mustSay(t, "status after the apply", stdout, "This computer matches your setup.")

	// One tool, and a computer that has no Homebrew any more: the install
	// script skips Homebrew's tools, and apply says what is still missing.
	p.lose("brew", "ripgrep")
	stdout, _ = p.ok("status")
	mustSay(t, "status", stdout, "  ripgrep (Homebrew)\n`lodge apply` installs it.\n")
	for _, kv := range p.env {
		if path, ok := strings.CutPrefix(kv, "PATH="); ok {
			bin, _, _ := strings.Cut(path, ":")
			if err := os.Remove(filepath.Join(bin, "brew")); err != nil {
				t.Fatal(err)
			}
		}
	}
	stdout, _ = p.ok("apply")
	mustSay(t, "apply without Homebrew", stdout,
		"This computer still differs from your setup.",
		"Still not installed: bat (Homebrew), ripgrep (Homebrew). The install script ran and did not install them; what it printed says why. `lodge apply` tries again.")
	mustNotSay(t, "apply without Homebrew", stdout, "is in line with your setup")
	stdout, _ = p.ok("apply", "--json")
	var res struct {
		NotInstalled []struct {
			Name      string `json:"name"`
			Installer string `json:"installer"`
		} `json:"not_installed"`
	}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil || len(res.NotInstalled) != 2 ||
		res.NotInstalled[0].Name != "bat" || res.NotInstalled[1].Name != "ripgrep" || res.NotInstalled[1].Installer != "brew" {
		t.Fatalf("apply --json = %+v (%v), want bat and ripgrep under not_installed\n%s", res, err, stdout)
	}
}

func TestInactiveStartupEntriesAndMissingMiseAreReportedTogether(t *testing.T) {
	p := newPerson(t)
	p.ok("setup", "--tools", "node")
	commented := "# " + p.read(".bashrc")
	p.write(".bashrc", commented)
	p.ok("save")
	gitconfig := filepath.Join(p.home, ".gitconfig")
	if err := os.Remove(gitconfig); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/dev/null", gitconfig); err != nil {
		t.Fatal(err)
	}
	mise := filepath.Join(filepath.Dir(p.home), "bin", "mise")
	if err := os.Remove(mise); err != nil {
		t.Fatal(err)
	}

	out, _ := p.ok("status", "--json")
	var st struct {
		Clean     bool     `json:"clean"`
		NotLoaded []string `json:"not_loaded"`
		Advice    string   `json:"mise_install_advice"`
	}
	if err := json.Unmarshal([]byte(out), &st); err != nil || st.Clean ||
		!slices.Equal(st.NotLoaded, []string{".bashrc", ".gitconfig"}) || st.Advice == "" {
		t.Fatalf("status should report both inactive entries and mise advice: %s (%v)", out, err)
	}
	out, _ = p.ok("status")
	mustSay(t, "status", out, "These Lodge startup entries are inactive:", "mise is not installed.")

	before := p.snapshot()
	out, _ = p.ok("apply", "--dry-run")
	mustSay(t, "apply preview", out, "startup entries are inactive", "mise is not installed.")
	if p.snapshot() != before {
		t.Fatal("apply preview changed the setup")
	}
	out, _ = p.ok("apply")
	mustSay(t, "apply", out, "startup entries are inactive", "mise is not installed.")
	if got := p.read(".bashrc"); got != commented {
		t.Fatalf("apply changed .bashrc to %q", got)
	}
	if got, err := os.Readlink(gitconfig); err != nil || got != "/dev/null" {
		t.Fatalf("apply changed the link at .gitconfig: %q (%v)", got, err)
	}
}

func TestMiseAdviceAndRetryWithoutChangingPath(t *testing.T) {
	p := newPerson(t)
	bin := filepath.Join(filepath.Dir(p.home), "bin")
	mise := filepath.Join(bin, "mise")
	temp := filepath.Join(filepath.Dir(p.home), "mise-stand-in")
	if err := os.Rename(mise, temp); err != nil {
		t.Fatal(err)
	}
	// An unexpected bootstrap attempt writes a marker even in a dry run.
	if err := os.WriteFile(filepath.Join(bin, "curl"), []byte("#!/bin/sh\ntouch \"$HOME/curl-ran\"\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	const advice = "Lodge uses mise to install language tools. To install mise, run this in a terminal: `curl -fsSL https://mise.run | sh` (it installs ~/.local/bin/mise)."
	before := p.snapshot()
	out, stderr := p.ok("setup", "--tools", "node", "--dry-run")
	mustSay(t, "setup preview", out, advice, "would skip tools from mise")
	if p.snapshot() != before || stderr != "" {
		t.Fatal("setup preview applied changes or ran the script")
	}
	out, stderr = p.ok("setup", "--tools", "node")
	mustSay(t, "setup", out, advice, "Still not installed: node lts (mise)")
	mustSay(t, "install script", stderr, "mise is not installed", "were skipped")

	before = p.snapshot()
	out, _ = p.ok("install", "python", "--dry-run")
	mustSay(t, "install preview", out, advice, "Would put python in your setup but skip its installation.")
	if p.snapshot() != before {
		t.Fatal("install preview changed something")
	}
	out, _ = p.ok("install", "python")
	mustSay(t, "install", out, advice, "python is in your setup but is not installed.")
	out, _ = p.ok("install", "python")
	mustSay(t, "install again", out, advice, "already in your setup")
	out, _ = p.ok("status", "--dry-run")
	mustSay(t, "status", out, advice, "These tools of your setup are not installed")
	mustNotSay(t, "status", out, "This computer matches your setup.")
	out, _ = p.ok("status", "--json")
	var reported struct {
		Advice string `json:"mise_install_advice"`
	}
	if err := json.Unmarshal([]byte(out), &reported); err != nil || reported.Advice != advice {
		t.Fatalf("status JSON did not report the advice: %s (%v)", out, err)
	}
	if tools, clean := p.notInstalled(); clean || !slices.Equal(tools, []string{"node mise lts", "python mise latest"}) {
		t.Fatalf("without mise, not_installed = %v, clean = %v", tools, clean)
	}

	local := filepath.Join(p.home, ".local", "bin")
	if err := os.MkdirAll(local, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(temp, filepath.Join(local, "mise")); err != nil {
		t.Fatal(err)
	}
	out, _ = p.ok("apply", "--dry-run")
	mustNotSay(t, "apply preview with local mise", out, advice)
	p.ok("apply")
	if tools, clean := p.notInstalled(); !clean || len(tools) != 0 {
		t.Fatalf("with local mise, not_installed = %v, clean = %v", tools, clean)
	}
	mustSay(t, "the installers' log", p.installs(), "mise install")
	if _, err := os.Stat(filepath.Join(p.home, "curl-ran")); !os.IsNotExist(err) {
		t.Fatalf("bootstrap marker: %v, want no file", err)
	}
}
