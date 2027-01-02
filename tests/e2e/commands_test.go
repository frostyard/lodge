package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/frostyard/lodge/internal/testhome"
)

// person is one temporary home directory in which a test runs the real
// lodge binary. Its PATH holds the real chezmoi, and stand-ins in place of
// Homebrew and mise.
type person struct {
	t    *testing.T
	home string
	log  string
	env  []string
}

func newPerson(t *testing.T) *person {
	t.Helper()
	return newPersonWithHomeName(t, "home")
}

func newPersonWithHomeName(t *testing.T, name string) *person {
	t.Helper()
	chezmoi, err := testhome.Chezmoi()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	p := &person{t: t, home: filepath.Join(root, name), log: filepath.Join(root, "installs.log")}
	bin := filepath.Join(root, "bin")
	for _, dir := range []string{p.home, bin} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := testhome.WriteStandIns(bin); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(chezmoi, filepath.Join(bin, "chezmoi")); err != nil {
		t.Fatal(err)
	}
	p.env = []string{"HOME=" + p.home, "PATH=" + bin + ":/usr/bin:/bin", "LC_ALL=C", "LODGE_TEST_LOG=" + p.log}
	return p
}

// lodge runs the binary in the person's home.
func (p *person) lodge(args ...string) (stdout, stderr string, err error) {
	p.t.Helper()
	return p.lodgeWith(nil, args...)
}

// lodgeWith runs the binary with extra environment variables.
func (p *person) lodgeWith(extraEnv []string, args ...string) (stdout, stderr string, err error) {
	p.t.Helper()
	cmd := exec.Command(lodgeBinary(p.t), args...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	cmd.Dir = p.home
	cmd.Env = append(slices.Clone(p.env), extraEnv...)
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

// ok runs a command that must succeed.
func (p *person) ok(args ...string) (stdout, stderr string) {
	p.t.Helper()
	stdout, stderr, err := p.lodge(args...)
	if err != nil {
		p.t.Fatalf("lodge %s: %v\nstdout:\n%s\nstderr:\n%s", strings.Join(args, " "), err, stdout, stderr)
	}
	return stdout, stderr
}

// fails runs a command that must fail.
func (p *person) fails(args ...string) (stdout, stderr string) {
	p.t.Helper()
	stdout, stderr, err := p.lodge(args...)
	if err == nil {
		p.t.Fatalf("lodge %s: want a failure, got none\nstdout:\n%s\nstderr:\n%s", strings.Join(args, " "), stdout, stderr)
	}
	return stdout, stderr
}

func (p *person) snapshot() string {
	p.t.Helper()
	snapshot, err := testhome.Snapshot(p.home, p.log)
	if err != nil {
		p.t.Fatal(err)
	}
	return snapshot
}

func (p *person) write(rel, content string) {
	p.t.Helper()
	path := filepath.Join(p.home, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

func (p *person) read(rel string) string {
	p.t.Helper()
	data, err := os.ReadFile(filepath.Join(p.home, filepath.FromSlash(rel)))
	if err != nil {
		p.t.Fatal(err)
	}
	return string(data)
}

// status is the document of `lodge status --json`.
// gitIn runs git in dir and returns its output.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + t.TempDir(), "LC_ALL=C"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

// git runs git in the person's setup repo.
func (p *person) git(args ...string) string {
	p.t.Helper()
	return gitIn(p.t, filepath.Join(p.home, ".local", "share", "chezmoi"), args...)
}

// emptyRepo returns the path of an empty Git repo, as a person makes one
// to keep a setup.
func emptyRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "dotfiles.git")
	gitIn(t, t.TempDir(), "init", "--quiet", "--bare", "--initial-branch=main", dir)
	return dir
}

type status struct {
	Clean bool `json:"clean"`
	Tools []struct {
		Name      string `json:"name"`
		Installer string `json:"installer"`
		Version   string `json:"version"`
	} `json:"tools"`
	Unsaved []string `json:"unsaved"`
	Pending []string `json:"pending"`
}

func (p *person) status() status {
	p.t.Helper()
	stdout, _ := p.ok("status", "--json")
	var st status
	if err := json.Unmarshal([]byte(stdout), &st); err != nil {
		p.t.Fatalf("lodge status --json printed something that is not one JSON document: %v\n%s", err, stdout)
	}
	return st
}

// tools returns the setup's tools as "name installer version".
func (st status) tools() []string {
	var out []string
	for _, t := range st.Tools {
		out = append(out, strings.TrimSpace(t.Name+" "+t.Installer+" "+t.Version))
	}
	return out
}

func mustSay(t *testing.T, what, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Fatalf("%s does not say %q:\n%s", what, w, got)
		}
	}
}

func mustNotSay(t *testing.T, what, got string, unwanted ...string) {
	t.Helper()
	for _, u := range unwanted {
		if strings.Contains(got, u) {
			t.Fatalf("%s says %q:\n%s", what, u, got)
		}
	}
}

// TestAPersonSetsUpInstallsSavesAndUndoes runs the commands in the order a
// person would, and reads what each one prints.
func TestAPersonSetsUpInstallsSavesAndUndoes(t *testing.T) {
	p := newPerson(t)
	p.write(".bashrc", "# my own .bashrc\n")

	_, stderr := p.fails("status")
	mustSay(t, "status without a setup", stderr, "there is no setup here yet", "`lodge setup` starts one")

	stdout, stderr := p.ok("setup", "--tools", "bat")
	mustSay(t, "setup", stdout, "Started your setup in ~/.local/share/chezmoi.", "Start the setup",
		"Kept a copy of ~/.bashrc at ~/.local/share/lodge/backups/")
	mustSay(t, "setup's progress", stderr, "brew stand-in: on standard output", "brew stand-in: on standard error")
	mustNotSay(t, "setup's result", stdout, "brew stand-in")
	if st := p.status(); !st.Clean || !slices.Equal(st.tools(), []string{"bat brew"}) {
		t.Fatalf("status after setup = %+v, want a clean setup with bat from Homebrew", st)
	}

	stdout, _ = p.ok("install", "node", "--version", "22")
	mustSay(t, "install", stdout, "node is in your setup. mise installs it, at version 22.", "Install node 22 with mise",
		"`lodge undo` takes this back.")
	stdout, _ = p.ok("install", "node", "--version", "22")
	mustSay(t, "a second install of the same choice", stdout, "Nothing to change: node is already in your setup.")
	_, stderr = p.fails("install", "no-such-tool")
	mustSay(t, "install of an unknown tool", stderr, "no-such-tool is not in the catalog")
	_, stderr = p.fails("install", "bat", "--with", "apt")
	mustSay(t, "install with an unknown installer", stderr, "is not an installer")

	p.write(".bashrc", p.read(".bashrc")+"alias gs='git status'\n")
	stdout, _ = p.ok("status")
	mustSay(t, "status with an edit", stdout, "~/.bashrc", "`lodge save` keeps them in your setup.",
		"bat", "Homebrew", "node", "mise, 22")
	stdout, _ = p.ok("save")
	mustSay(t, "save", stdout, "Saved your edits to ~/.bashrc.")
	stdout, _ = p.ok("save")
	mustSay(t, "a second save", stdout, "Nothing to change")
	_, stderr = p.fails("undo")
	mustSay(t, "undo after a save", stderr, "Lodge does not take those back")

	stdout, _ = p.ok("remove", "bat")
	mustSay(t, "remove", stdout, "Removed bat from your setup.", "`brew uninstall bat` uninstalls it.")
	if st := p.status(); !slices.Equal(st.tools(), []string{"node mise 22"}) {
		t.Fatalf("tools after remove = %q, want only node", st.tools())
	}
	stdout, _ = p.ok("undo")
	mustSay(t, "undo", stdout, "Reversed the last change.", "Undo: Remove bat")
	stdout, _ = p.ok("apply")
	mustSay(t, "apply", stdout, "This computer is in line with your setup.")

	st := p.status()
	if !st.Clean || !slices.Equal(st.tools(), []string{"bat brew", "node mise 22"}) {
		t.Fatalf("status at the end = %+v, want a clean setup with bat and node", st)
	}
	mustSay(t, ".bashrc", p.read(".bashrc"), "# my own .bashrc\n", "alias gs='git status'\n", "# Lodge\n")
}

// TestDryRunFlagChangesNothing runs every command that changes something
// with --dry-run, and compares the home directory, the setup repo and the
// installers' record before and after.
func TestDryRunFlagChangesNothing(t *testing.T) {
	p := newPerson(t)
	p.write(".bashrc", "# my own .bashrc\n")

	before := p.snapshot()
	stdout, stderr := p.ok("setup", "--tools", "bat", "--dry-run")
	mustSay(t, "a dry run of setup", stdout, "Dry run: nothing was changed.", "Would start a new setup",
		"  ~/.config/lodge/shell.bash\n", "Would run the install script")
	mustNotSay(t, "a dry run's progress", stderr, "brew stand-in")
	other := newPerson(t)
	other.ok("setup")
	stdout, _ = p.ok("setup", filepath.Join(other.home, ".local/share/chezmoi"), "-n")
	mustSay(t, "a dry run of setup from a repo", stdout, "Would bring the setup at "+filepath.Join(other.home, ".local/share/chezmoi"))
	stdout, _ = p.ok("setup", "--starter", "--dry-run")
	mustSay(t, "a dry run of a starter setup", stdout, "Dry run: nothing was changed.", "Would start a new setup",
		"It would have 10 tools: atuin, bat, eza, fd, fzf, gh, git-delta, ripgrep,\n                        starship, zoxide\n", "  ~/.config/lodge/starship.toml\n")
	if after := p.snapshot(); after != before {
		t.Fatalf("a dry run of setup changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}

	p.ok("setup", "--tools", "bat")
	p.write(".config/kept.toml", "a = 1\n")
	p.write(".config/starship.toml", "format = \"$all\"\n")
	p.write(".config/mise/config.toml", "[tools]\nsvu = \"3.4.4\"\n")
	p.ok("add", ".config/kept.toml")
	p.ok("install", "zoxide")

	// A sync starts only when every edit is saved, so its dry run comes
	// before the edit below.
	repo := emptyRepo(t)
	before = p.snapshot()
	stdout, _ = p.ok("sync", "--to", repo, "--dry-run")
	mustSay(t, "a dry run of sync", stdout, "Dry run: nothing was changed.",
		"Would send your setup to "+repo+", which holds none yet: 3 changes.")
	if after := p.snapshot(); after != before || p.git("remote") != "" || gitIn(t, repo, "for-each-ref") != "" {
		t.Fatalf("a dry run of sync changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}

	p.write(".bashrc", p.read(".bashrc")+"alias gs='git status'\n")
	if err := os.WriteFile(p.log, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	before = p.snapshot()
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"install", "node", "--dry-run"}, []string{"Would put node in your setup. mise would install it, at version lts.", "  ~/.config/mise/conf.d/lodge.toml\n"}},
		{[]string{"install", "bat", "--with", "mise", "-n"}, []string{"Would make this change in your setup repo: Install bat latest with mise"}},
		{[]string{"remove", "bat", "--dry-run"}, []string{"Would take bat out of your setup without uninstalling it.", "  ~/.config/lodge/Brewfile\n"}},
		{[]string{"add", ".config/starship.toml", "--dry-run"}, []string{"Would keep ~/.config/starship.toml in your setup.", "Would make this change in your setup repo: Keep ~/.config/starship.toml"}},
		{[]string{"add", "svu", "--dry-run"}, []string{"Would keep svu in your setup, with mise, at version 3.4.4.", "Would make this change in your setup repo: Keep svu 3.4.4 with mise", "  ~/.config/mise/conf.d/lodge.toml\n"}},
		{[]string{"remove", ".config/kept.toml", "-n"}, []string{"Would take ~/.config/kept.toml out of your setup. The file would stay on this computer."}},
		{[]string{"save", "--dry-run"}, []string{"Would save your edits to ~/.bashrc."}},
		{[]string{"undo", "--dry-run"}, []string{"Would reverse the last change.", "Undo: Install zoxide"}},
		{[]string{"shell", "--keep-bash-keys", "on", "--dry-run"}, []string{"Keep Bash keys would be on.", "Would make this change in your setup repo: Turn Keep Bash keys on"}},
		{[]string{"git", "--aliases", "on", "--name", "A Name", "--dry-run"}, []string{"Git in your setup would be: name A Name, no email, aliases on, defaults off.", "Would make this change in your setup repo: Set the Git settings: name, aliases on", "  ~/.config/lodge/gitconfig\n"}},
		{[]string{"apply", "--bash-additions", "--dry-run"}, []string{"Would add Bash files and startup lines.", "  ~/.config/lodge-user/bash/aliases.bash\n"}},
		{[]string{"apply", "--dry-run"}, []string{"This computer would still differ from your setup."}},
		{[]string{"setup", "--replace", "--dry-run"}, []string{"This computer would still differ from your setup."}},
	} {
		stdout, _ := p.ok(tc.args...)
		what := "lodge " + strings.Join(tc.args, " ")
		mustSay(t, what, stdout, append([]string{"Dry run: nothing was changed."}, tc.want...)...)
		mustNotSay(t, what, stdout, "Change ", "`lodge undo` takes this back")
	}
	stdout, _ = p.ok("install", "node", "--dry-run", "--json")
	var doc struct {
		DryRun bool     `json:"dry_run"`
		Commit string   `json:"commit"`
		Would  []string `json:"would"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.DryRun || doc.Commit != "" || len(doc.Would) == 0 {
		t.Fatalf("install --dry-run --json = %+v (%v), want a dry run that lists what it would write\n%s", doc, err, stdout)
	}
	if after := p.snapshot(); after != before {
		t.Fatalf("a dry run changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestSilentKeepsTheInstallersOutputOffTheTerminal(t *testing.T) {
	p := newPerson(t)
	stdout, stderr := p.ok("setup", "--tools", "bat", "--silent")
	mustNotSay(t, "a silent setup", stdout+stderr, "brew stand-in")
	mustSay(t, "a silent setup's result", stdout, "Started your setup")
	_, stderr = p.ok("install", "zoxide")
	mustSay(t, "an install's progress", stderr, "brew stand-in: on standard output")
}

// TestJSONOutputIsOneDocument: with --json, standard output holds one JSON
// document, for a result and for an error, and the installers' output goes
// to standard error.
func TestJSONOutputIsOneDocument(t *testing.T) {
	p := newPerson(t)
	p.ok("setup")

	stdout, stderr := p.ok("install", "bat", "--json")
	var res struct {
		DryRun  bool   `json:"dry_run"`
		Commit  string `json:"commit"`
		Subject string `json:"subject"`
		Tool    struct {
			Name      string `json:"name"`
			Installer string `json:"installer"`
		} `json:"tool"`
		ScriptOutput string `json:"script_output"`
	}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("install --json printed something that is not one JSON document: %v\n%s", err, stdout)
	}
	if res.DryRun || len(res.Commit) != 40 || res.Subject != "Install bat" || res.Tool.Name != "bat" || res.Tool.Installer != "brew" {
		t.Fatalf("install --json = %+v, want the commit and the tool", res)
	}
	mustSay(t, "script_output", res.ScriptOutput, "brew stand-in: on standard error")
	mustSay(t, "standard error", stderr, "brew stand-in: on standard output")

	stdout, _ = p.ok("install", "bat", "--json")
	var same struct {
		NothingToChange string `json:"nothing_to_change"`
	}
	if err := json.Unmarshal([]byte(stdout), &same); err != nil || same.NothingToChange != "bat is already in your setup" {
		t.Fatalf("a second install --json = %+v (%v)\n%s", same, err, stdout)
	}

	stdout, stderr = p.fails("install", "no-such-tool", "--json")
	var failure struct {
		Error   bool   `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(stdout), &failure); err != nil || !failure.Error || !strings.Contains(failure.Message, "not in the catalog") {
		t.Fatalf("a failed install --json = %+v (%v), want an error document\n%s", failure, err, stdout)
	}
	mustSay(t, "standard error of a failed install", stderr, "not in the catalog")
}

func TestAFileInTheWaySaysWhatToDo(t *testing.T) {
	p := newPerson(t)
	const mine = "# written by hand\n"
	p.write(".config/lodge/shell.bash", mine)

	_, stderr := p.fails("setup")
	mustSay(t, "setup with a file in the way", stderr, ".config/lodge/shell.bash", "`lodge setup --replace` writes over them")
	if got := p.read(".config/lodge/shell.bash"); got != mine {
		t.Fatalf("a refused setup changed the file that was in the way:\n%s", got)
	}

	stdout, _ := p.ok("setup", "--replace")
	mustSay(t, "setup --replace", stdout, "Kept a copy of ~/.config/lodge/shell.bash at ~/.local/share/lodge/backups/")
	mustSay(t, "Lodge's file", p.read(".config/lodge/shell.bash"), "Lodge wrote this file")
	if st := p.status(); !st.Clean {
		t.Fatalf("status after setup --replace = %+v, want a clean setup", st)
	}
}

func TestAFailedInstallSaysHowToFinish(t *testing.T) {
	p := newPerson(t)
	p.ok("setup")

	_, stderr, err := p.lodgeWith([]string{"LODGE_TEST_FAIL=1"}, "install", "bat")
	if err == nil {
		t.Fatal("install with a failing Homebrew succeeded")
	}
	mustSay(t, "a failed install", stderr, "the change is saved in your setup repo", "brew: stand-in failure",
		"`lodge apply` tries again. `lodge history` says whether `lodge undo` can reverse the newest change")
	if st := p.status(); st.Clean || !slices.Equal(st.Pending, []string{"install script"}) {
		t.Fatalf("status after a failed install = %+v, want the install script pending", st)
	}
	stdout, _ := p.ok("status")
	mustSay(t, "status after a failed install", stdout, "the install script, which calls Homebrew and mise", "`lodge apply` brings this computer in line.")

	p.ok("apply")
	if st := p.status(); !st.Clean {
		t.Fatalf("status after apply = %+v, want a clean setup", st)
	}
}

// TestAChezmoiSettingThatDoesNotFitStopsEveryCommand: ADR-0008.
func TestAChezmoiSettingThatDoesNotFitStopsEveryCommand(t *testing.T) {
	p := newPerson(t)
	p.ok("setup")
	p.write(".config/chezmoi/chezmoi.toml", "[git]\nautoCommit = true\n")
	before := p.snapshot()
	for _, args := range [][]string{{"status"}, {"install", "bat"}, {"save"}, {"undo"}, {"apply"}, {"setup"}, {"git"}, {"git", "--aliases", "on"}, {"check"}, {"catalog"}, {"history"}} {
		_, stderr := p.fails(args...)
		mustSay(t, "lodge "+strings.Join(args, " "), stderr, "git.autoCommit is on", "Lodge changes no setting of yours")
	}
	if after := p.snapshot(); after != before {
		t.Fatalf("a refused command changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// TestAToolOutsideTheCatalog: Lodge asks Homebrew and mise for a name that
// its catalog does not have, and says which name it kept.
func TestAToolOutsideTheCatalog(t *testing.T) {
	p := newPerson(t)
	p.ok("setup", "--tools", "bat,deno")
	if st := p.status(); !st.Clean || !slices.Equal(st.tools(), []string{"bat brew", "deno mise latest"}) {
		t.Fatalf("status after setup = %+v, want bat from Homebrew and deno from mise", st)
	}

	before := p.snapshot()
	stdout, _ := p.ok("install", "skim", "--dry-run")
	mustSay(t, "a dry run", stdout, "Would put sk (Homebrew's name for skim) in your setup. Homebrew would install it.")
	if after := p.snapshot(); after != before {
		t.Fatalf("a dry run that asked Homebrew changed something:\n%s\nwant\n%s", after, before)
	}

	stdout, _ = p.ok("install", "skim")
	mustSay(t, "install by an alias", stdout, "sk (Homebrew's name for skim) is in your setup. Homebrew installs it.", "Install sk")
	stdout, _ = p.ok("install", "usage")
	mustSay(t, "install of a tool that only mise has", stdout, "usage is in your setup. mise installs it, at version latest.")
	stdout, _ = p.ok("status")
	mustSay(t, "status", stdout, "It has 4 tools:", "  bat    Homebrew      Show a file", "  sk     Homebrew\n", "  usage  mise, latest\n")
	if st := p.status(); !st.Clean || !slices.Equal(st.tools(), []string{"bat brew", "deno mise latest", "sk brew", "usage mise latest"}) {
		t.Fatalf("status = %+v, want the four tools", st)
	}

	_, stderr := p.fails("install", "no-such-tool")
	mustSay(t, "a tool nobody has", stderr, "no-such-tool is not in the catalog, and neither Homebrew nor mise has a tool of that name",
		"`brew search <word>` and `mise registry` show the names they know")
	stdout, _ = p.fails("install", "htop", "--with", "mise", "--json")
	var doc struct {
		Error   bool   `json:"error"`
		Message string `json:"message"`
		Details string `json:"details"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.Error || !strings.Contains(doc.Message+doc.Details, "mise has no tool named htop") {
		t.Fatalf("install --json of a tool mise does not have printed %q (%v), want one error document", stdout, err)
	}

	stdout, _ = p.ok("remove", "sk")
	mustSay(t, "remove", stdout, "Removed sk from your setup. If it is installed, `brew uninstall sk` uninstalls it.")
}

// TestWithoutChezmoiLodgeSaysWhatToInstall checks that commands that use
// chezmoi name it when it is missing, before changing anything.
func TestWithoutChezmoiLodgeSaysWhatToInstall(t *testing.T) {
	p := newPerson(t)
	if err := os.Remove(filepath.Join(filepath.Dir(p.log), "bin", "chezmoi")); err != nil {
		t.Fatal(err)
	}
	before := p.snapshot()
	for _, args := range [][]string{{"status"}, {"setup"}, {"install", "bat"}} {
		_, stderr := p.fails(args...)
		mustSay(t, "lodge "+strings.Join(args, " "), stderr, "Lodge needs chezmoi, and it is not on your PATH", "`brew install chezmoi` installs it")
	}
	if after := p.snapshot(); after != before {
		t.Fatalf("a command without chezmoi changed something:\n%s\nwant\n%s", after, before)
	}
}

func TestAddBelowLinkedConfigWithoutSetup(t *testing.T) {
	for _, mode := range []string{"text", "json"} {
		t.Run(mode, func(t *testing.T) {
			p := newPerson(t)
			p.write("actual-config/app/f", "sample\n")
			if err := os.Symlink("actual-config", filepath.Join(p.home, ".config")); err != nil {
				t.Fatal(err)
			}
			args := []string{"add", filepath.Join(p.home, ".config/app/f")}
			if mode == "json" {
				args = append(args, "--json")
			}
			stdout, stderr, err := p.lodge(args...)
			if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
				t.Errorf("lodge add: %v, want exit status 1", err)
			}
			want := "there is no setup here yet: " + filepath.Join(p.home, ".local/share/chezmoi") + " has no .lodge.toml\n" +
				"`lodge setup` starts one, and `lodge setup <repo>` brings yours to this computer"
			if stderr != want+"\n" {
				t.Errorf("lodge add stderr = %q, want %q", stderr, want+"\n")
			}
			if mode == "text" {
				if stdout != "" {
					t.Errorf("lodge add stdout = %q, want empty", stdout)
				}
				return
			}
			var doc struct {
				Error   bool   `json:"error"`
				Message string `json:"message"`
				Details string `json:"details"`
			}
			if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.Error || doc.Message != want || doc.Details != want {
				t.Errorf("lodge add --json stdout = %q (%v), want one JSON error with %q", stdout, err, want)
			}
		})
	}
}

// TestAPersonKeepsAFileOfTheirs: `lodge add` and `lodge remove` for a file.
func TestAPersonKeepsAFileOfTheirs(t *testing.T) {
	p := newPerson(t)
	p.ok("setup", "--tools", "bat")
	p.write(".config/starship.toml", "format = \"$all\"\n")
	p.write(".ssh/work", "not a key, but the name says otherwise\n")

	// The command runs in the home directory, so the path is relative to
	// it. A path with ~ names the same file.
	stdout, _ := p.ok("add", ".config/starship.toml")
	mustSay(t, "add", stdout, "~/.config/starship.toml is in your setup. `lodge save` records the edits you make to it.",
		"in your setup repo: Keep ~/.config/starship.toml", "`lodge undo` takes this back.")
	stdout, _ = p.ok("add", "~/.config/starship.toml")
	mustSay(t, "a second add", stdout, "Nothing to change: ~/.config/starship.toml is already in your setup.")

	stdout, _ = p.ok("status")
	mustSay(t, "status", stdout, "It keeps 3 files of yours:\n  ~/.bashrc\n  ~/.config/starship.toml\n  ~/.gitconfig\n",
		"This computer matches your setup.")
	stdout, _ = p.ok("status", "--json")
	var st struct {
		Clean bool     `json:"clean"`
		Files []string `json:"files"`
	}
	if err := json.Unmarshal([]byte(stdout), &st); err != nil || !st.Clean ||
		!slices.Equal(st.Files, []string{".bashrc", ".config/starship.toml", ".gitconfig"}) {
		t.Fatalf("status --json = %+v (%v), want a clean setup with three files\n%s", st, err, stdout)
	}

	_, stderr := p.fails("add", ".ssh/work")
	mustSay(t, "add of a file that holds a secret", stderr, "~/.ssh/work usually holds an SSH private key, so Lodge does not keep it",
		"A setup repo can be public: keep a secret in a password manager")
	// A bare name is a tool, also when a file of that name is here.
	p.write("htop", "not the tool\n")
	_, stderr = p.fails("add", "htop")
	mustSay(t, "add of a tool that is not here", stderr, "htop is not on this computer",
		"for the file of that name here, run `lodge add ./htop`", "`lodge install htop` installs it and puts it in your setup")
	_, stderr = p.fails("add", "./htop", "--with", "brew")
	mustSay(t, "add of a file with an installer", stderr, "--with names the installer of a tool, and ./htop is a file")
	_, stderr = p.fails("add", "/etc/hostname")
	mustSay(t, "add of a file outside the home", stderr, "/etc/hostname is not a file in your home directory")

	p.write(".config/odd.toml", "a = 1\n")
	if err := os.Chmod(filepath.Join(p.home, ".config", "odd.toml"), 0o604); err != nil {
		t.Fatal(err)
	}
	stdout, _ = p.ok("add", "./.config/odd.toml", "--json")
	var doc struct {
		Commit string `json:"commit"`
		File   struct {
			Path   string `json:"path"`
			Before string `json:"permissions_before"`
			After  string `json:"permissions_after"`
		} `json:"file"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || doc.Commit == "" || doc.File.Path != ".config/odd.toml" ||
		doc.File.Before != "0604" || doc.File.After == "0604" || len(doc.File.After) != 4 {
		t.Fatalf("add --json = %+v (%v), want the file and its permissions before and after\n%s", doc, err, stdout)
	}

	stdout, _ = p.ok("remove", ".config/starship.toml")
	mustSay(t, "remove of a file", stdout, "Took ~/.config/starship.toml out of your setup. The file stays on this computer.",
		"`lodge undo` takes this back.")
	if got := p.read(".config/starship.toml"); got != "format = \"$all\"\n" {
		t.Fatalf("remove changed the file: %q", got)
	}
	stdout, _ = p.ok("undo")
	mustSay(t, "undo", stdout, "Reversed the last change.", "a file of yours stays as it is", "Undo: Stop keeping ~/.config/starship.toml")
	_, stderr = p.fails("remove", ".bashrc")
	mustSay(t, "remove of ~/.bashrc", stderr, "~/.bashrc loads Lodge's file, so it stays in your setup")
	if st := p.status(); !st.Clean {
		t.Fatalf("status at the end = %+v, want a clean setup", st)
	}
}

// TestASecretStaysOutOfTheSetup: setup, save and add refuse a file in
// which chezmoi's scan finds a secret, and --no-scan lets it past.
func TestASecretStaysOutOfTheSetup(t *testing.T) {
	// The token is put together here, and opens nothing.
	sum := sha256.Sum256([]byte("a token that Lodge's tests made up"))
	body := strings.NewReplacer("+", "a", "/", "b", "=", "c").Replace(base64.StdEncoding.EncodeToString(sum[:]))
	token := "export GITHUB_TOKEN=ghp" + "_" + body[:36] + "\n"
	const refused = "~/.bashrc seems to hold a secret, so Lodge does not put it in your setup repo: line 2: "
	const advice = "run the command again with --no-scan when that is not a secret"

	p := newPerson(t)
	p.write(".bashrc", "# my own .bashrc\n"+token)
	before := p.snapshot()
	_, stderr := p.fails("setup", "--tools", "bat", "--dry-run")
	mustSay(t, "a dry run of setup", stderr, refused, advice)
	if after := p.snapshot(); after != before {
		t.Fatalf("a refused dry run of setup changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	_, stderr = p.fails("setup", "--tools", "bat")
	mustSay(t, "setup", stderr, refused, advice)
	mustNotSay(t, "setup", stderr, "ghp_")
	if got := p.read(".bashrc"); got != "# my own .bashrc\n"+token {
		t.Fatalf("a refused setup changed ~/.bashrc:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(p.home, ".local", "share")); err == nil {
		t.Fatal("a refused setup created ~/.local/share")
	}

	p.write(".bashrc", "# my own .bashrc\n")
	p.ok("setup", "--tools", "bat")
	bashrc := p.read(".bashrc")
	p.write(".bashrc", strings.Replace(bashrc, "\n", "\n"+token, 1))
	_, stderr = p.fails("save")
	mustSay(t, "save", stderr, refused, advice)
	stdout, _ := p.fails("save", "--json")
	var doc struct {
		Error   bool   `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.Error || !strings.Contains(doc.Message, "seems to hold a secret") {
		t.Fatalf("save --json = %+v (%v), want the error document\n%s", doc, err, stdout)
	}
	if st := p.status(); !slices.Equal(st.Unsaved, []string{".bashrc"}) {
		t.Fatalf("after a refused save, status = %+v, want .bashrc unsaved", st)
	}

	p.write("notes.txt", token)
	_, stderr = p.fails("add", "./notes.txt")
	mustSay(t, "add", stderr, "~/notes.txt seems to hold a secret", advice)

	stdout, _ = p.ok("save", "--no-scan")
	mustSay(t, "save --no-scan", stdout, "~/.bashrc")
	if st := p.status(); !st.Clean {
		t.Fatalf("status at the end = %+v, want a clean setup", st)
	}
}

// TestAPersonKeepsAToolThatIsAlreadyHere: status lists what Homebrew and
// mise hold outside the setup, and add keeps a tool with the installer
// that holds it.
func TestAPersonKeepsAToolThatIsAlreadyHere(t *testing.T) {
	p := newPerson(t)
	p.env = append(p.env, "LODGE_TEST_BREW_INSTALLED=bat sk htop deno owner/tap/thing")
	const config = "[tools]\nsvu = \"3.4.4\"\nsk = \"14\"\ndeno = \"1.27\"\n\"aqua:openai/codex\" = \"0.150.1\"\n"
	p.write(".config/mise/config.toml", config)
	p.ok("setup", "--tools", "bat")

	stdout, _ := p.ok("status")
	mustSay(t, "status", stdout, "This computer matches your setup.",
		"On this computer and not in your setup:\n  Homebrew: deno, htop, sk\n  mise: deno 1.27, sk 14, svu 3.4.4\n`lodge add <tool>` keeps one in your setup.",
		"Lodge does not take these yet, so they stay outside your setup:\n  owner/tap/thing (Homebrew)\n  aqua:openai/codex (mise)\n")
	mustNotSay(t, "status", stdout, "second copy")

	stdout, _ = p.ok("add", "skim")
	mustSay(t, "add of a tool that both hold", stdout,
		"sk (Homebrew's name for skim) is in your setup. Homebrew keeps installing it.",
		"mise's own config asks for sk too. Delete its line in ~/.config/mise/config.toml to leave it to your setup.",
		"in your setup repo: Keep sk with brew", "`lodge undo` takes this back.")
	stdout, _ = p.ok("add", "svu", "--dry-run", "--json")
	var kept struct {
		DryRun bool `json:"dry_run"`
		Tool   struct {
			Name      string `json:"name"`
			Installer string `json:"installer"`
			Version   string `json:"version"`
		} `json:"tool"`
		Copies []struct {
			Tool      string `json:"tool"`
			Installer string `json:"installer"`
			Name      string `json:"name"`
			Version   string `json:"version"`
		} `json:"copies"`
	}
	if err := json.Unmarshal([]byte(stdout), &kept); err != nil || !kept.DryRun || kept.Tool.Name != "svu" || kept.Tool.Installer != "mise" ||
		kept.Tool.Version != "3.4.4" || len(kept.Copies) != 1 || kept.Copies[0].Tool != "svu" || kept.Copies[0].Installer != "mise" ||
		kept.Copies[0].Name != "svu" || kept.Copies[0].Version != "3.4.4" {
		t.Fatalf("add --dry-run --json = %+v (%v), want svu from mise and the copy in mise's own config\n%s", kept, err, stdout)
	}
	stdout, _ = p.ok("add", "svu")
	mustSay(t, "add of a tool that mise holds", stdout, "svu is in your setup. mise keeps installing it, at version 3.4.4.",
		"mise's own config asks for svu 3.4.4 too, and mise follows that file first. Delete its line in ~/.config/mise/config.toml")
	stdout, _ = p.ok("add", "deno")
	mustSay(t, "add of a language that both hold", stdout, "deno is in your setup. mise keeps installing it, at version 1.27.",
		"mise's own config asks for deno 1.27 too, and mise follows that file first.",
		"Homebrew installed deno too. `brew uninstall deno` removes that copy.")
	stdout, _ = p.ok("add", "deno")
	mustSay(t, "a second add", stdout, "Nothing to change: deno is already in your setup.")
	_, stderr := p.fails("add", "htop", "--with", "mise")
	mustSay(t, "add with an installer that does not hold the tool", stderr, "~/.config/mise/config.toml does not ask for htop",
		"`lodge add htop` keeps the copy that is here")
	_, stderr = p.fails("add", "aqua:openai/codex")
	mustSay(t, "add of a mise tool named by its backend", stderr,
		"there is no file at aqua:openai/codex, and Lodge does not take formula names written with a tap or tool names written with a mise backend")
	if got := p.read(".config/mise/config.toml"); got != config {
		t.Fatalf("lodge add changed mise's own config:\n%s", got)
	}

	stdout, _ = p.ok("status")
	mustSay(t, "status after the adds", stdout, "It has 4 tools:", "This computer matches your setup.",
		"These tools of your setup have a second copy on this computer:\n"+
			"  deno, which your setup takes from mise: Homebrew installed deno too.\n"+
			"  deno, which your setup takes from mise: mise's own config asks for deno 1.27 too, and mise follows that file first.\n"+
			"  sk, which your setup takes from Homebrew: mise's own config asks for sk too.\n"+
			"  svu, which your setup takes from mise: mise's own config asks for svu 3.4.4 too, and mise follows that file first.\n"+
			"`brew uninstall <tool>` removes Homebrew's copy.\n"+
			"Delete a tool's line in ~/.config/mise/config.toml to leave it to your setup.\n",
		"On this computer and not in your setup:\n  Homebrew: htop\n")

	stdout, _ = p.ok("status", "--json")
	var st struct {
		Clean      bool `json:"clean"`
		NotInSetup []struct {
			Name      string `json:"name"`
			Installer string `json:"installer"`
			Version   string `json:"version"`
			Keepable  bool   `json:"keepable"`
		} `json:"not_in_setup"`
		Copies []struct {
			Tool      string `json:"tool"`
			Installer string `json:"installer"`
			Name      string `json:"name"`
			Version   string `json:"version"`
		} `json:"copies"`
	}
	if err := json.Unmarshal([]byte(stdout), &st); err != nil || !st.Clean || len(st.NotInSetup) != 3 || len(st.Copies) != 4 {
		t.Fatalf("status --json = %+v (%v), want a clean setup with 3 tools outside it and 4 copies\n%s", st, err, stdout)
	}
	if got := st.NotInSetup[0]; got.Name != "aqua:openai/codex" || got.Installer != "mise" || got.Version != "0.150.1" || got.Keepable {
		t.Fatalf("status --json: the first tool outside the setup is %+v", got)
	}
	if got := st.NotInSetup[1]; got.Name != "htop" || got.Installer != "brew" || !got.Keepable {
		t.Fatalf("status --json: the second tool outside the setup is %+v", got)
	}
	if got := st.Copies[0]; got.Tool != "deno" || got.Installer != "brew" || got.Name != "deno" || got.Version != "" {
		t.Fatalf("status --json: the first copy is %+v", got)
	}
	if got := st.Copies[3]; got.Tool != "svu" || got.Installer != "mise" || got.Name != "svu" || got.Version != "3.4.4" {
		t.Fatalf("status --json: the last copy is %+v", got)
	}

	stdout, _ = p.ok("undo", "--dry-run")
	mustSay(t, "a dry run of undo", stdout, "Undo: Keep deno 1.27 with mise")
	stdout, _ = p.ok("add", "htop", "--with", "brew", "--json")
	var doc struct {
		Commit string `json:"commit"`
		Tool   struct {
			Name      string `json:"name"`
			Installer string `json:"installer"`
		} `json:"tool"`
		Copies []struct{} `json:"copies"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || doc.Commit == "" || doc.Tool.Name != "htop" || doc.Tool.Installer != "brew" || doc.Copies != nil {
		t.Fatalf("add --json = %+v (%v), want htop from brew and no copies\n%s", doc, err, stdout)
	}
}

func TestSetupReportsAnUnusableEntryInARealAndDryRun(t *testing.T) {
	p := newPerson(t)
	const target = "dotfiles/gitconfig"
	p.write(target, "# mine\n")
	if err := os.Symlink(target, filepath.Join(p.home, ".gitconfig")); err != nil {
		t.Fatal(err)
	}
	_, dry := p.fails("setup", "--dry-run")
	_, live := p.fails("setup")
	if dry != live {
		t.Errorf("dry-run refusal %q differs from setup refusal %q", dry, live)
	}
	for _, text := range []string{".gitconfig", "symbolic link to", target, "Nothing was changed.", "try again"} {
		if !strings.Contains(live, text) {
			t.Errorf("the refusal %q does not contain %q", live, text)
		}
	}
}

func TestAPersonSyncsTwoComputers(t *testing.T) {
	a := newPerson(t)
	a.ok("setup", "--tools", "bat")
	_, stderr := a.fails("sync")
	mustSay(t, "sync without a repo", stderr, "your setup is only on this computer",
		"`lodge sync --to <address>` keeps it in a Git repo that you made for it")

	repo := emptyRepo(t)
	gitIn(t, repo, "symbolic-ref", "HEAD", "refs/heads/master")
	stdout, _ := a.ok("sync", "--to", repo)
	mustSay(t, "the first sync", stdout, "Your setup is now at "+repo+", with 1 change.\n",
		"Anyone who can read that Git repo can read the files in your setup.\n")
	mustNotSay(t, "the first sync", stdout, "Change ", "`lodge undo` takes this back")

	b := newPerson(t)
	b.ok("setup", repo)
	a.ok("install", "zoxide")
	stdout, _ = a.ok("status")
	mustSay(t, "status with a change that is not sent", stdout, "This computer matches your setup.",
		"These changes are not at "+repo+" yet:\n  Install zoxide\n`lodge sync` sends them.\n")
	stdout, _ = a.ok("sync")
	mustSay(t, "a sync that sends", stdout, "Sent 1 change to "+repo+":\n  Install zoxide\n")
	stdout, _ = a.ok("status")
	mustNotSay(t, "status after the sync", stdout, "These changes are not at")

	// An edit that is not saved stops the sync on the other computer.
	b.write(".bashrc", b.read(".bashrc")+"alias gs='git status'\n")
	before := b.snapshot()
	_, stderr = b.fails("sync")
	mustSay(t, "sync with an edit that is not saved", stderr, "files of yours have edits that are not saved: .bashrc",
		"Run `lodge save` to record them, then run this again")
	if b.snapshot() != before {
		t.Fatal("a sync that was refused changed something")
	}
	b.ok("save")
	b.ok("install", "fzf")

	stdout, _ = b.ok("sync", "--silent")
	mustSay(t, "a sync with changes on both sides", stdout,
		"Received 1 change from "+repo+":\n  Install zoxide\n",
		"This computer had changes too, so Lodge put both together.\n",
		"Sent 3 changes to "+repo+":\n  Save your edits to .bashrc\n  Install fzf\n  Put the changes of two computers together\n",
		"in your setup repo: Put the changes of two computers together\n")
	mustNotSay(t, "a sync with changes on both sides", stdout, "`lodge undo` takes this back")
	if got := b.status().tools(); !slices.Equal(got, []string{"bat brew", "fzf brew", "zoxide brew"}) {
		t.Fatalf("the tools after the sync are %q", got)
	}
	_, stderr = b.fails("undo")
	mustSay(t, "undo after a sync that put two together", stderr, "Lodge does not take that apart")

	stdout, _ = a.ok("sync", "--json", "--silent")
	var doc struct {
		DryRun bool `json:"dry_run"`
		Sync   struct {
			Remote   string `json:"remote"`
			Branch   string `json:"branch"`
			First    bool   `json:"first"`
			Combined bool   `json:"combined"`
			Behind   bool   `json:"behind"`
			Received []struct {
				Commit  string `json:"commit"`
				Subject string `json:"subject"`
			} `json:"received"`
			Sent []struct{} `json:"sent"`
		} `json:"sync"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("sync --json: %v\n%s", err, stdout)
	}
	if rep := doc.Sync; rep.Remote != repo || rep.Branch != "main" || rep.First || rep.Combined || rep.Behind ||
		len(rep.Received) != 3 || rep.Received[2].Subject != "Put the changes of two computers together" ||
		len(rep.Received[2].Commit) != 40 || len(rep.Sent) != 0 || !strings.Contains(stdout, `"sent": []`) {
		t.Fatalf("sync --json = %+v\n%s", doc, stdout)
	}
	stdout, _ = a.ok("sync")
	mustSay(t, "a sync with nothing to do", stdout, "Nothing is new here or at "+repo+".\n")
	stdout, _ = a.ok("status", "--json")
	var st struct {
		Clean  bool       `json:"clean"`
		Remote string     `json:"remote"`
		Unsent []struct{} `json:"unsent"`
	}
	if err := json.Unmarshal([]byte(stdout), &st); err != nil || !st.Clean || st.Remote != repo || !strings.Contains(stdout, `"unsent": []`) {
		t.Fatalf("status --json = %+v (%v)\n%s", st, err, stdout)
	}

	// The same choice, made in two ways, stops the sync.
	a.ok("install", "node", "--version", "22")
	a.ok("sync")
	b.ok("install", "node", "--version", "20")
	stdout, _ = b.ok("sync", "--dry-run")
	mustSay(t, "a dry run with changes on both sides", stdout, "Dry run: nothing was changed.",
		repo+" holds changes that this computer does not have. A dry run does not bring them into your setup",
		"Would then send 1 change of this computer:\n  Install node 20 with mise\n")
	before = b.snapshot()
	_, stderr = b.fails("sync")
	mustSay(t, "a sync after both set a version", stderr,
		"this computer and "+repo+" both changed the version of node, in two ways",
		"Make the same choice here that the other computer made")
	stdout, _ = b.fails("sync", "--json")
	var failed struct {
		Error   bool   `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(stdout), &failed); err != nil || !failed.Error || !strings.Contains(failed.Message, "both changed the version of node") {
		t.Fatalf("sync --json after both set a version = %+v (%v)\n%s", failed, err, stdout)
	}
	if b.snapshot() != before {
		t.Fatal("a sync that stopped changed something")
	}

	// A file in the way stops the sync after the repo has the change.
	a.write(".config/starship.toml", "# the first computer's prompt\n")
	a.ok("add", ".config/starship.toml")
	a.ok("sync")
	b.ok("install", "node", "--version", "22")
	b.write(".config/starship.toml", "# the second computer's prompt\n")
	_, stderr = b.fails("sync", "--silent")
	mustSay(t, "a sync with a file in the way", stderr,
		"the changes from "+repo+" are in your setup repo, but this computer is not in line with them yet",
		"these files already exist and would be replaced: .config/starship.toml",
		"`lodge setup --replace` writes over them")
	b.ok("setup", "--replace", "--silent")

	// A repo that takes nothing: the changes stay here.
	hook := filepath.Join(repo, "hooks", "pre-receive")
	a.ok("install", "direnv")
	a.ok("sync")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho 'this repo takes nothing' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// The second computer receives a change, puts it together with its
	// own, and cannot send: that is a failed send, not a failed apply.
	_, stderr = b.fails("sync", "--silent")
	mustSay(t, "a sync that the repo refuses", stderr, "send the changes to "+repo,
		"Your changes are still in your setup repo: `lodge sync` tries again")
	mustNotSay(t, "a sync that the repo refuses", stderr, "not in line with")
	if got := b.status().tools(); !slices.Contains(got, "direnv brew") {
		t.Fatalf("the second computer has the tools %q after a sync that could not send", got)
	}
	a.ok("install", "atuin")
	_, stderr = a.fails("sync")
	mustSay(t, "a sync that the repo refuses", stderr, "send the changes to "+repo, "this repo takes nothing",
		"Your changes are still in your setup repo: `lodge sync` tries again")
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	b.ok("sync", "--silent")
	a.ok("sync", "--silent")
	b.ok("sync", "--silent")
	if got, want := a.status().tools(), b.status().tools(); !slices.Equal(got, want) || len(got) != 6 {
		t.Fatalf("the two computers have the tools %q and %q", got, want)
	}

	// A setup with a token is not sent, unless the person says that it is
	// no secret.
	d := newPerson(t)
	sum := sha256.Sum256([]byte("a token that Lodge's tests made up"))
	body := strings.NewReplacer("+", "a", "/", "b", "=", "c").Replace(base64.StdEncoding.EncodeToString(sum[:]))
	d.write(".bashrc", "export GITHUB_TOKEN=ghp"+"_"+body[:36]+"\n")
	d.ok("setup", "--no-scan")
	closed := emptyRepo(t)
	_, stderr = d.fails("sync", "--to", closed)
	mustSay(t, "a sync of a setup with a token", stderr, "~/.bashrc", "A setup repo can be public")
	mustNotSay(t, "a sync of a setup with a token", stderr, "ghp_")
	if gitIn(t, closed, "for-each-ref") != "" || d.git("remote") != "" {
		t.Fatal("a sync that found a secret sent something")
	}
	d.ok("sync", "--to", closed, "--no-scan")

	// The same line of a file, changed in two ways, stops the sync too.
	e := newPerson(t)
	e.write(".bashrc", "# mine\nalias one=1\n")
	e.ok("setup")
	shared := emptyRepo(t)
	e.ok("sync", "--to", shared)
	f := newPerson(t)
	f.ok("setup", shared)
	e.write(".bashrc", strings.Replace(e.read(".bashrc"), "one=1", "one=eins", 1))
	e.ok("save")
	e.ok("sync")
	f.write(".bashrc", strings.Replace(f.read(".bashrc"), "one=1", "one=un", 1))
	f.ok("save")
	_, stderr = f.fails("sync")
	mustSay(t, "a sync after both changed a line", stderr,
		"this computer and "+shared+" both changed the same lines of .bashrc, in two ways",
		"`lodge save`, and run this again. In your setup repo, `git diff HEAD origin/main` shows both versions")
	if f.git("status", "--porcelain") != "" || !strings.Contains(f.read(".bashrc"), "one=un") || strings.Contains(f.read(".bashrc"), "<<<<") {
		t.Fatal("a sync that stopped at a file left something behind")
	}
	// The same line here as there, and the sync goes on.
	f.write(".bashrc", strings.Replace(f.read(".bashrc"), "one=un", "one=eins", 1))
	f.ok("save")
	f.ok("sync")
	e.ok("sync")
	if e.read(".bashrc") != f.read(".bashrc") {
		t.Fatal("the two computers have another .bashrc after the sync")
	}

	// A relative path names a repo from where the person is.
	c := newPerson(t)
	c.ok("setup")
	gitIn(t, c.home, "init", "--quiet", "--bare", "--initial-branch=main", "kept.git")
	stdout, _ = c.ok("sync", "--to", "kept.git")
	mustSay(t, "a sync to a relative path", stdout, "Your setup is now at "+filepath.Join(c.home, "kept.git")+", with 1 change.")
	_, stderr = c.fails("sync", "--to", "no-such-folder")
	mustSay(t, "a sync to another address", stderr, "your setup already syncs with "+filepath.Join(c.home, "kept.git"))
}

func TestApplyAndSetupReportFilesStillDifferent(t *testing.T) {
	for _, tc := range []struct {
		file, applied, preview string
		change                 func(*person)
	}{
		{".bashrc", "Left unchanged", "Would leave unchanged", func(p *person) {
			p.write(".bashrc", p.read(".bashrc")+"\n# my edit\n")
		}},
		{".gitconfig", "and not brought back", "and would not be brought back", func(p *person) {
			if err := os.Remove(filepath.Join(p.home, ".gitconfig")); err != nil {
				p.t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.file, func(t *testing.T) {
			p := newPerson(t)
			p.ok("setup")
			tc.change(p)
			for _, command := range []string{"apply", "setup"} {
				stdout, _ := p.ok(command, "--dry-run")
				mustSay(t, command, stdout, "This computer would still differ from your setup.", tc.preview, "~/"+tc.file)
				stdout, _ = p.ok(command)
				mustSay(t, command, stdout, "This computer still differs from your setup.", tc.applied, "~/"+tc.file)
			}
		})
	}
}

func TestRemovalDoesNotClaimAnAbsentToolIsInstalled(t *testing.T) {
	p := newPerson(t)
	p.ok("setup", "--tools", "bat")
	if err := testhome.Lose(p.log, "brew", "bat"); err != nil {
		t.Fatal(err)
	}
	stdout, _ := p.ok("remove", "bat", "--dry-run")
	mustSay(t, "remove dry run", stdout, "Would take bat out of your setup without uninstalling it.")
	stdout, _ = p.ok("remove", "bat")
	mustSay(t, "remove", stdout, "Removed bat from your setup. If it is installed, `brew uninstall bat` uninstalls it.")
}

func TestAFailedFirstSetupDoesNotPromiseUndo(t *testing.T) {
	p := newPerson(t)
	_, stderr, err := p.lodgeWith([]string{"LODGE_TEST_FAIL=1"}, "setup", "--tools", "bat")
	if err == nil {
		t.Fatal("setup with a failing Homebrew succeeded")
	}
	mustSay(t, "failed setup", stderr, "the change is saved in your setup repo", "`lodge history` says whether")
	mustNotSay(t, "failed setup", stderr, "`lodge undo` takes the change back")
	stdout, _ := p.ok("history")
	mustSay(t, "history", stdout, "`lodge undo` does not reverse the newest: the setup has no change yet.")
}

func TestBringingATrustedSetupRunsItsChezmoiScript(t *testing.T) {
	a, b := newPerson(t), newPerson(t)
	a.ok("setup")
	a.write(".local/share/chezmoi/run_once_lodge-test-marker.sh", "#!/bin/sh\nprintf 'from my setup\\n' > \"$HOME/.lodge-test-marker\"\n")
	a.git("add", "run_once_lodge-test-marker.sh")
	a.git("-c", "user.name=Your Name", "-c", "user.email=you@example.com", "commit", "-m", "Add a marker script")

	b.ok("setup", filepath.Join(a.home, ".local/share/chezmoi"))
	if got := b.read(".lodge-test-marker"); got != "from my setup\n" {
		t.Fatalf("marker = %q, want 'from my setup'", got)
	}
}

func TestReportsAFolderInTheWayAndResendsAMissingBranch(t *testing.T) {
	a := newPerson(t)
	a.ok("setup")
	a.write("note", "setup version\n")
	a.ok("add", "./note")
	repo := emptyRepo(t)
	a.ok("sync", "--to", repo)

	b := newPerson(t)
	b.write("note/keep", "only copy\n")
	before := b.snapshot()
	for _, args := range [][]string{{"setup", repo, "--replace", "-n"}, {"setup", repo, "--replace"}} {
		_, err := b.fails(args...)
		mustSay(t, "blocked import", err, "hasn't been brought to this computer", "Lodge doesn't replace a folder", "~/note", "same repo address")
		if b.snapshot() != before {
			t.Fatal("the blocked import changed the home")
		}
	}

	gitIn(t, repo, "update-ref", "-d", "refs/heads/main")
	out, _ := a.ok("sync", "-n")
	mustSay(t, "dry run of sending again", out, "Would send your whole setup again", "2 changes")
	out, _ = a.ok("sync", "-n", "--json")
	mustSay(t, "JSON dry run of sending again", out, `"first": true`, `"restored": true`)
	if got := gitIn(t, repo, "for-each-ref"); got != "" {
		t.Fatalf("the dry run changed the remote: %s", got)
	}
	out, _ = a.ok("sync")
	mustSay(t, "sending again", out, "Sent your whole setup again", "2 changes")
	if got := gitIn(t, repo, "rev-parse", "main"); got != a.git("rev-parse", "HEAD") {
		t.Fatalf("the actual sync did not restore the branch: %s", got)
	}
}

func TestKeepBashKeysFromTheCommand(t *testing.T) {
	p := newPerson(t)
	p.ok("setup", "--tools", "atuin,fzf,zoxide", "--keep-bash-keys")
	current, _ := p.ok("shell", "--json")
	mustSay(t, "saved choice", current, `"keep_bash_keys": true`)
	catalog, _ := p.ok("catalog")
	mustSay(t, "catalog of the setup", catalog, "can bind Ctrl+X h", "can bind Ctrl+X f and Ctrl+X h")
	p.ok("setup", "--keep-bash-keys")
	p.ok("shell", "--keep-bash-keys", "off")
	catalog, _ = p.ok("catalog")
	mustSay(t, "catalog with the choice off", catalog, "binds Ctrl+R", "binds Ctrl+R, Ctrl+T and Alt+C")
	p.ok("undo")
	current, _ = p.ok("shell", "--json")
	mustSay(t, "undo restores the choice", current, `"keep_bash_keys": true`)
}

func TestSyncPrintsACleanHistoryRecipeOnlyWhenItKeepsTheRemoteChanges(t *testing.T) {
	for _, state := range []string{"empty", "ancestor", "diverged"} {
		t.Run(state, func(t *testing.T) {
			p := newPersonWithHomeName(t, "René's $home")
			p.env = append(p.env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
			p.ok("setup", "--tools", "bat")
			// Do not let Git infer an identity from the test runner's account.
			p.git("config", "user.useConfigOnly", "true")
			repo := emptyRepo(t)
			syncArgs := []string{"sync"}
			if state == "empty" {
				syncArgs = append(syncArgs, "--to", repo)
			} else {
				p.ok("sync", "--to", repo)
				q := newPerson(t)
				q.ok("setup", repo)
				q.write("remote-note", "keep what the other computer sent\n")
				q.ok("add", "./remote-note")
				q.ok("sync")
				if state == "ancestor" {
					p.ok("sync")
				}
			}
			before := gitIn(t, repo, "for-each-ref")
			base := p.git("rev-parse", "HEAD")
			p.git("branch", "lodge-secret-backup", base)
			p.git("branch", "lodge-secret-backup-1/keep", base)
			sum := sha256.Sum256([]byte("a fake token for the Sync history recipe"))
			body := strings.NewReplacer("+", "a", "/", "b", "=", "c").Replace(base64.StdEncoding.EncodeToString(sum[:]))
			token := "ghp" + "_" + body[:36]
			p.write("example", "export GITHUB_TOKEN="+token+"\n")
			p.ok("add", "./example", "--no-scan")
			leaked := p.git("rev-parse", "HEAD")
			sourcePath := p.git("diff", "--name-only", "HEAD^", "HEAD")
			blob := p.git("rev-parse", "HEAD:"+sourcePath)
			p.write("example", "now clean\n")
			p.ok("save")
			old := p.git("rev-parse", "HEAD")
			tree := p.git("rev-parse", "HEAD^{tree}")

			for _, dry := range []bool{true, false} {
				args := slices.Clone(syncArgs)
				if dry {
					args = append(args, "--dry-run")
				}
				_, stderr := p.fails(args...)
				mustSay(t, "sync of a removed secret", stderr, fmt.Sprintf("setup repo file %q", sourcePath), "nothing was sent")
				mustNotSay(t, "sync of a removed secret", stderr, token)
				if got := gitIn(t, repo, "for-each-ref"); got != before || p.git("rev-parse", "HEAD") != old {
					t.Fatal("a refusal changed a branch")
				}
				if state == "diverged" {
					mustSay(t, "sync with a remote change", stderr, "Fetch the destination branch with Git without pushing")
					mustNotSay(t, "sync with a remote change", stderr, "commit-tree", "update-ref")
					continue
				}
				mustSay(t, "sync history recipe", stderr, "The backup branch still holds the secret", "keep it on this computer and delete it when done")
				if dry {
					continue
				}
				terminal := syncRecipeTerminal(p, args)
				mustSay(t, "terminal refusal", strings.Join(strings.Fields(terminal), " "), "nothing was sent")
				mustNotSay(t, "terminal refusal", terminal, token)
				recipe := copyBashBlock(t, terminal)
				if recipe != copyBashBlock(t, stderr) {
					t.Fatalf("the terminal changed the Bash block:\n%s", recipe)
				}
				stdout, jsonErr := p.fails(append(slices.Clone(args), "--json")...)
				var doc struct {
					Error   bool
					Message string
					Details string
				}
				if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.Error || doc.Message != doc.Details || !strings.HasSuffix(doc.Message, recipe) {
					t.Fatalf("no intact recipe in the JSON error: %v\n%s", err, stdout)
				}
				mustNotSay(t, "JSON stderr", jsonErr, "commit-tree", token)
				beforeRefs := p.git("for-each-ref")
				beforeConfig := p.git("config", "--local", "--list")
				hook := ".local/share/chezmoi/.git/hooks/reference-transaction"
				p.write(hook, "#!/bin/sh\nif [ \"$1\" = prepared ]; then\n  echo 'test rejected the ref transaction' >&2\n  exit 1\nfi\n")
				if err := os.Chmod(filepath.Join(p.home, hook), 0o755); err != nil {
					t.Fatal(err)
				}
				for range 2 {
					out, err := runSyncRecipe(p, recipe)
					if err == nil || !strings.Contains(out, "test rejected the ref transaction") {
						t.Fatalf("recipe did not reach the rejected ref transaction: %v\n%s", err, out)
					}
					if got := p.git("for-each-ref"); got != beforeRefs {
						t.Fatalf("the failed recipe changed refs:\nbefore: %s\nafter: %s", beforeRefs, got)
					}
				}
				if err := os.Remove(filepath.Join(p.home, hook)); err != nil {
					t.Fatal(err)
				}
				if out, err := runSyncRecipe(p, recipe); err != nil {
					t.Fatalf("the printed recipe failed: %v\n%s", err, out)
				}
				if got := p.git("config", "--local", "--list"); got != beforeConfig {
					t.Fatalf("the recipe changed Git config:\nbefore: %s\nafter: %s", beforeConfig, got)
				}
				if got := p.git("show", "-s", "--format=%an <%ae>; %cn <%ce>"); got != "Lodge <lodge@localhost>; Lodge <lodge@localhost>" {
					t.Fatalf("the recipe did not use Lodge's fallback identity: %s", got)
				}
				if p.git("rev-parse", "HEAD^{tree}") != tree || p.git("rev-parse", "lodge-secret-backup") != base ||
					p.git("rev-parse", "lodge-secret-backup-1/keep") != base || p.git("rev-parse", "lodge-secret-backup-2") != old {
					t.Fatal("the recipe changed the tree or lost a backup")
				}
				if state == "ancestor" && p.git("rev-parse", "HEAD^") != base {
					t.Fatal("the new commit does not keep the remote tip as its parent")
				}
				p.ok(syncArgs...)
				sent := gitIn(t, repo, "rev-list", "--objects", "--all")
				mustNotSay(t, "remote objects", sent, blob, leaked)
				mustSay(t, "remote objects", sent, p.git("rev-parse", "HEAD"))
				stored := gitIn(t, repo, "cat-file", "--batch-check", "--batch-all-objects")
				mustNotSay(t, "objects actually stored by the remote", stored, blob, leaked)
			}
		})
	}
}

// syncRecipeTerminal runs the real CLI with stdout and stderr on a narrow
// pseudo-terminal. util-linux script supplies the PTY; stty sets its size.
func syncRecipeTerminal(p *person, args []string) string {
	p.t.Helper()
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
	command := "stty rows 24 cols 80 && exec " + quote(lodgeBinary(p.t))
	for _, arg := range args {
		command += " " + quote(arg)
	}
	ctx, cancel := context.WithTimeout(p.t.Context(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "script", "-qec", command, "/dev/null")
	cmd.Dir = p.home
	cmd.Env = append(slices.Clone(p.env), "TERM=xterm-256color", "NO_COLOR=1", "SHELL=/bin/sh")
	out, err := cmd.CombinedOutput()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
		p.t.Fatalf("lodge sync on the terminal: want refusal (exit 1), got %v\n%s", err, out)
	}
	return strings.ReplaceAll(string(out), "\r\n", "\n")
}

func copyBashBlock(t *testing.T, text string) string {
	t.Helper()
	start := strings.Index(text, "\n(\n")
	if start < 0 {
		t.Fatalf("no start of a Bash block:\n%s", text)
	}
	// Copy through the following blank line, not through a search for ')':
	// trailing spaces or punctuation on that line belong to the selection.
	block, _, _ := strings.Cut(text[start+1:], "\n\n")
	return block
}

func runSyncRecipe(p *person, recipe string) (string, error) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(p.t.Context(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", recipe)
	cmd.Dir = p.home // the printed cd, not the test, must enter the setup repo
	cmd.Env = p.env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestBashAdditionsAskOnlyAtATerminalAndWriteOnlyOnYes(t *testing.T) {
	p := newPerson(t)
	p.ok("setup")
	before := p.snapshot()
	old := p.read(".bashrc")
	const prompt = "Add these files and lines? [y/N]"
	const begin = "# Begin Lodge Bash additions\n"
	const end = "# End Lodge Bash additions\n"
	apply := func(keys string, tty bool, flags ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		args := append([]string{"apply"}, flags...)
		cmd := exec.CommandContext(ctx, lodgeBinary(t), args...)
		if tty {
			quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
			command := "exec " + quote(lodgeBinary(t))
			for _, arg := range args {
				command += " " + quote(arg)
			}
			cmd = exec.CommandContext(ctx, "script", "-qec", command, "/dev/null")
		}
		cmd.Dir, cmd.Env, cmd.Stdin = p.home, append(slices.Clone(p.env), "TERM=xterm", "SHELL=/bin/sh"), strings.NewReader(keys)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("apply %q: %v\n%s", args, err, out)
		}
		return strings.ReplaceAll(string(out), "\r\n", "\n")
	}
	flag := "--bash-additions"
	mustNotSay(t, "plain apply", apply("yes\n", true), prompt)
	mustNotSay(t, "piped answer", apply("yes\n", false, flag), prompt)
	for _, mode := range []string{"--dry-run", "--json", "--silent"} {
		mustNotSay(t, mode, apply("yes\n", true, flag, mode), prompt)
	}
	no := apply("no\n", true, flag)
	mustSay(t, "declining Bash lines", no, begin, end, prompt, "Left your files unchanged.")
	if p.snapshot() != before {
		t.Fatal("preview or decline changed the home")
	}
	head := p.git("rev-parse", "HEAD")
	yes := apply("yes\n", true, flag)
	from, to := strings.Index(yes, begin), strings.Index(yes, end)
	if from < 0 || to < from || old+"\n"+yes[from:to+len(end)] != p.read(".bashrc") {
		t.Fatalf("offer and append differ: %q; .bashrc: %q", yes, p.read(".bashrc"))
	}
	for _, f := range []string{"env.bash", "functions.bash", "aliases.bash"} {
		mustSay(t, f, p.read(".config/lodge-user/bash/"+f), "Do not put secrets here")
	}
	if p.git("rev-parse", "HEAD") != head || p.git("status", "--porcelain") != "" {
		t.Fatal("the setup repo changed")
	}
	mustNotSay(t, "already enabled", apply("yes\n", true, flag), prompt)
}
