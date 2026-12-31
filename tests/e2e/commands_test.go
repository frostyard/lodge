package e2e

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
	chezmoi, err := testhome.Chezmoi()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	p := &person{t: t, home: filepath.Join(root, "home"), log: filepath.Join(root, "installs.log")}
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
	stdout, _ = p.ok("setup", "some/repo", "-n")
	mustSay(t, "a dry run of setup from a repo", stdout, "Would bring the setup at some/repo", "does not fetch it")
	if after := p.snapshot(); after != before {
		t.Fatalf("a dry run of setup changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}

	p.ok("setup", "--tools", "bat")
	p.write(".config/kept.toml", "a = 1\n")
	p.write(".config/starship.toml", "format = \"$all\"\n")
	p.ok("add", ".config/kept.toml")
	p.ok("install", "zoxide")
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
		{[]string{"remove", "bat", "--dry-run"}, []string{"Would take bat out of your setup. It would stay installed.", "  ~/.config/lodge/Brewfile\n"}},
		{[]string{"add", ".config/starship.toml", "--dry-run"}, []string{"Would keep ~/.config/starship.toml in your setup.", "Would make this change in your setup repo: Keep ~/.config/starship.toml"}},
		{[]string{"remove", ".config/kept.toml", "-n"}, []string{"Would take ~/.config/kept.toml out of your setup. The file would stay on this computer."}},
		{[]string{"save", "--dry-run"}, []string{"Would save your edits to ~/.bashrc."}},
		{[]string{"undo", "--dry-run"}, []string{"Would reverse the last change.", "Undo: Install zoxide"}},
		{[]string{"apply", "--dry-run"}, []string{"This computer is already in line with your setup."}},
		{[]string{"setup", "--replace", "--dry-run"}, []string{"This computer is already in line with your setup."}},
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
		"`lodge apply` tries again, and `lodge undo` takes the change back")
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
	for _, args := range [][]string{{"status"}, {"install", "bat"}, {"save"}, {"undo"}, {"apply"}, {"setup"}} {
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
	p.ok("setup", "--tools", "bat,go")
	if st := p.status(); !st.Clean || !slices.Equal(st.tools(), []string{"bat brew", "go mise latest"}) {
		t.Fatalf("status after setup = %+v, want bat from Homebrew and go from mise", st)
	}

	before := p.snapshot()
	stdout, _ := p.ok("install", "rg", "--dry-run")
	mustSay(t, "a dry run", stdout, "Would put ripgrep (Homebrew's name for rg) in your setup. Homebrew would install it.")
	if after := p.snapshot(); after != before {
		t.Fatalf("a dry run that asked Homebrew changed something:\n%s\nwant\n%s", after, before)
	}

	stdout, _ = p.ok("install", "rg")
	mustSay(t, "install by an alias", stdout, "ripgrep (Homebrew's name for rg) is in your setup. Homebrew installs it.", "Install ripgrep")
	stdout, _ = p.ok("install", "usage")
	mustSay(t, "install of a tool that only mise has", stdout, "usage is in your setup. mise installs it, at version latest.")
	stdout, _ = p.ok("status")
	mustSay(t, "status", stdout, "It has 4 tools:", "  bat      Homebrew      Show a file", "  ripgrep  Homebrew\n", "  usage    mise, latest\n")
	if st := p.status(); !st.Clean || !slices.Equal(st.tools(), []string{"bat brew", "go mise latest", "ripgrep brew", "usage mise latest"}) {
		t.Fatalf("status = %+v, want the four tools", st)
	}

	_, stderr := p.fails("install", "no-such-tool")
	mustSay(t, "a tool nobody has", stderr, "no-such-tool is not in the catalog, and neither Homebrew nor mise has a tool of that name",
		"`brew search <word>` and `mise registry` show the names they know")
	stdout, _ = p.fails("install", "jq", "--with", "mise", "--json")
	var doc struct {
		Error   bool   `json:"error"`
		Message string `json:"message"`
		Details string `json:"details"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.Error || !strings.Contains(doc.Message+doc.Details, "mise has no tool named jq") {
		t.Fatalf("install --json of a tool mise does not have printed %q (%v), want one error document", stdout, err)
	}

	stdout, _ = p.ok("remove", "ripgrep")
	mustSay(t, "remove", stdout, "Removed ripgrep from your setup. It is still installed: `brew uninstall ripgrep` uninstalls it.")
}

// TestWithoutChezmoiLodgeSaysWhatToInstall: Lodge needs chezmoi, and says
// so before it does anything.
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
	_, stderr = p.fails("add", "bat")
	mustSay(t, "add of a tool", stderr, "bat is not a file here", "`lodge install bat` puts a tool in your setup")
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
	_, stderr = p.fails("add", "notes.txt")
	mustSay(t, "add", stderr, "~/notes.txt seems to hold a secret", advice)

	stdout, _ = p.ok("save", "--no-scan")
	mustSay(t, "save --no-scan", stdout, "~/.bashrc")
	if st := p.status(); !st.Clean {
		t.Fatalf("status at the end = %+v, want a clean setup", st)
	}
}
