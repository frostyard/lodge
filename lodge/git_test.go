package lodge_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

func ptr[T any](v T) *T { return &v }

// asPerson runs a program as the person does in their home directory, with
// the given PATH, and returns what it printed on each stream.
func (h *home) asPerson(path, stdin string, program string, args ...string) (stdout, stderr string, err error) {
	h.t.Helper()
	cmd := exec.CommandContext(h.t.Context(), program, args...)
	cmd.Dir = h.dir
	// No system configuration and no prompt: only the home's files decide.
	cmd.Env = []string{"HOME=" + h.dir, "PATH=" + path, "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "PAGER=cat"}
	cmd.Stdin = strings.NewReader(stdin)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

// gitSays returns what Git reads for key in the person's configuration.
func (h *home) gitSays(key string) string {
	h.t.Helper()
	out, _, err := h.asPerson("/usr/bin:/bin", "", "git", "config", "--get", key)
	if err != nil {
		h.t.Fatalf("git config --get %s: %v", key, err)
	}
	return strings.TrimSuffix(out, "\n")
}

func TestSetGitChangesTheGitSettingsInOneCommit(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat")
	const header = "# Lodge wrote this file from .lodge.toml."
	if got := h.read(".config/lodge/gitconfig"); strings.Count(got, "\n") != 2 || !strings.HasPrefix(got, header) {
		t.Fatalf("the Git file of a new setup is\n%s", got)
	}

	res, err := h.SetGit(ctx, lodge.GitOptions{
		Name: ptr("  A Name "), Email: ptr("a@example.org"), Aliases: ptr(true), Defaults: ptr(true),
	})
	if err != nil {
		t.Fatalf("SetGit: %v", err)
	}
	if want := "Set the Git settings: name, email, aliases on, defaults on"; res.Subject != want || res.Commit != h.head() {
		t.Fatalf("SetGit made %q (%s), want %q at the head", res.Subject, res.Commit, want)
	}
	if got := h.git("log", "-1", "--format=%s|%(trailers:key=Lodge-Change,valueonly)"); got != res.Subject+"|git" {
		t.Fatalf("the commit is %q, want the subject and the trailer git", got)
	}
	if g := res.Git; g == nil || g.Name != "A Name" || g.Email != "a@example.org" || !g.Aliases || !g.Defaults {
		t.Fatalf("Result.Git = %+v, want the four values", g)
	}
	mustContain(t, ".lodge.toml", h.read(".local/share/chezmoi/.lodge.toml"),
		"\n[git]\naliases = true\ndefaults = true\nemail = \"a@example.org\"\nname = \"A Name\"\n")
	for key, want := range map[string]string{
		"user.name": "A Name", "user.email": "a@example.org", "alias.st": "status", "alias.lg": "log --oneline --graph --decorate -20",
		"init.defaultBranch": "main", "pull.rebase": "true", "merge.conflictStyle": "zdiff3",
	} {
		if got := h.gitSays(key); got != want {
			t.Errorf("Git reads %s = %q, want %q", key, got, want)
		}
	}
	h.mustBeClean()

	// One switch off, and a name cleared with an empty string.
	res, err = h.SetGit(ctx, lodge.GitOptions{Name: ptr(""), Aliases: ptr(false), Defaults: ptr(true), Email: ptr("a@example.org")})
	if err != nil || res.Subject != "Set the Git settings: name, aliases off" {
		t.Fatalf("SetGit: %+v, %v, want only the name and the aliases in the subject", res, err)
	}
	choices := h.read(".local/share/chezmoi/.lodge.toml")
	mustContain(t, ".lodge.toml", choices, "\n[git]\ndefaults = true\nemail = \"a@example.org\"\n")
	mustNotContain(t, ".lodge.toml", choices, "aliases")
	mustNotContain(t, ".lodge.toml", choices, "name =")
	file := h.read(".config/lodge/gitconfig")
	mustNotContain(t, "the Git file", file, "[alias]")
	mustNotContain(t, "the Git file", file, "name =")
	mustContain(t, "the Git file", file, "[user]\n\temail = \"a@example.org\"\n\n# Git defaults\n[init]\n")
	h.mustBeClean()

	// Undo takes the last change back, like any other.
	undo, err := h.Undo(ctx)
	if err != nil || undo.Subject != "Undo: Set the Git settings: name, aliases off" {
		t.Fatalf("Undo: %+v, %v", undo, err)
	}
	if got := h.gitSays("alias.st") + "|" + h.gitSays("user.name"); got != "status|A Name" {
		t.Fatalf("after the Undo Git reads %q, want the alias and the name back", got)
	}
	h.mustBeClean()
}

func TestSetGitRefusesWhatChangesNothingOrIsNotAValue(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	if _, err := h.SetGit(ctx, lodge.GitOptions{Email: ptr("a@example.org"), Defaults: ptr(true)}); err != nil {
		t.Fatalf("SetGit: %v", err)
	}
	before := h.everything()
	for name, tc := range map[string]struct {
		opts     lodge.GitOptions
		noChange bool
		want     string
	}{
		"no setting":                  {lodge.GitOptions{}, true, "no Git setting was named"},
		"the values the setup has":    {lodge.GitOptions{Email: ptr(" a@example.org"), Defaults: ptr(true), Aliases: ptr(false), Name: ptr("")}, true, "your setup has those Git settings already"},
		"a name with a line break":    {lodge.GitOptions{Name: ptr("A\nName")}, false, "must not hold control characters"},
		"an email address with a tab": {lodge.GitOptions{Email: ptr("a\t@example.org")}, false, "must not hold control characters"},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := h.SetGit(ctx, tc.opts)
			if err == nil || errors.Is(err, lodge.ErrNoChange) != tc.noChange || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("SetGit: %+v, %v, want an error with %q", res, err, tc.want)
			}
			if h.everything() != before {
				t.Fatal("the refused SetGit changed something")
			}
		})
	}
}

func TestADryRunOfSetGitChangesNothing(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat")
	before := h.everything()
	res, err := h.dry().SetGit(ctx, lodge.GitOptions{Aliases: ptr(true), Name: ptr("A Name")})
	if err != nil {
		t.Fatalf("a dry run of SetGit: %v", err)
	}
	if !res.DryRun || res.Commit != "" || res.Subject != "Set the Git settings: name, aliases on" ||
		!slices.Equal(res.Would, []string{".config/lodge/gitconfig"}) || res.Git == nil || !res.Git.Aliases || res.Git.Name != "A Name" {
		t.Fatalf("a dry run of SetGit reports %+v (Git %+v)", res, res.Git)
	}
	if h.everything() != before {
		t.Fatal("a dry run of SetGit changed something")
	}
}

func TestGitShowsBothSetsAndTheToolsSettings(t *testing.T) {
	ctx := t.Context()
	h := newHome(t)
	if _, err := h.Git(ctx); !errors.Is(err, lodge.ErrNoSetup) {
		t.Fatalf("Git on a home without a setup: %v, want ErrNoSetup", err)
	}
	if _, err := h.Setup(ctx, lodge.SetupOptions{Tools: []string{"bat", "git-delta", "gh"}}); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if _, err := h.SetGit(ctx, lodge.GitOptions{Aliases: ptr(true), Email: ptr("a@example.org")}); err != nil {
		t.Fatalf("SetGit: %v", err)
	}
	before := h.everything()
	g, err := h.Git(ctx)
	if err != nil {
		t.Fatalf("Git: %v", err)
	}
	if g.Name != "" || g.Email != "a@example.org" || !g.Aliases || g.Defaults {
		t.Fatalf("Git = %+v, want the email address and the aliases", g)
	}
	// A set is listed whether it is on or off.
	if len(g.AliasSet) != 16 || g.AliasSet[1] != (lodge.GitSetting{Key: "alias.st", Value: "status"}) {
		t.Fatalf("AliasSet = %q, want the 16 aliases", g.AliasSet)
	}
	if len(g.DefaultSet) != 7 || g.DefaultSet[0] != (lodge.GitSetting{Key: "init.defaultBranch", Value: "main"}) {
		t.Fatalf("DefaultSet = %q, want the 7 defaults", g.DefaultSet)
	}
	var tools []string
	for _, tool := range g.Tools {
		keys := make([]string, len(tool.Settings))
		for i, s := range tool.Settings {
			keys[i] = s.Key
		}
		tools = append(tools, tool.Tool+": "+strings.Join(keys, " "))
	}
	want := []string{
		"gh: credential.https://github.com.helper credential.https://gist.github.com.helper",
		"git-delta: core.pager interactive.diffFilter delta.navigate",
	}
	if !slices.Equal(tools, want) {
		t.Fatalf("Tools = %q, want %q", tools, want)
	}
	if h.everything() != before {
		t.Fatal("Git changed something")
	}
}

// TestYourOwnGitLinesWinOverLodges asks Git, in a home where a line of the
// person's sets what a set of Lodge's sets too (ADR-0004).
func TestYourOwnGitLinesWinOverLodges(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	if _, err := h.SetGit(ctx, lodge.GitOptions{Aliases: ptr(true), Defaults: ptr(true)}); err != nil {
		t.Fatalf("SetGit: %v", err)
	}
	h.appendTo(".gitconfig", "[alias]\n\tst = status --short\n[init]\n\tdefaultBranch = trunk\n")
	for key, want := range map[string]string{
		"alias.st": "status --short", "init.defaultBranch": "trunk",
		// Lodge's other lines stay.
		"alias.co": "checkout", "fetch.prune": "true",
	} {
		if got := h.gitSays(key); got != want {
			t.Errorf("Git reads %s = %q, want %q", key, got, want)
		}
	}
	// The alias works as a command.
	if out, stderr, err := h.asPerson("/usr/bin:/bin", "", "git", "-C", h.source, "last"); err != nil || !strings.Contains(out, "Set the Git settings") {
		t.Fatalf("git last: %q, %q, %v, want the last commit of the setup repo", out, stderr, err)
	}
}

// onlyPath returns a directory to use as the PATH, with cat in it and the
// stand-ins that scripts names, and nothing else: no gh and no delta, also
// on a computer that has them.
func onlyPath(t *testing.T, scripts map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	cat, err := exec.LookPath("cat")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(cat, filepath.Join(dir, "cat")); err != nil {
		t.Fatal(err)
	}
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestAToolsGitSettingsDoNothingWithoutTheTool holds decision 4 of
// ADR-0014 with the real Git: the setup is on the computer before its
// tools are, and Git must keep working then.
func TestAToolsGitSettingsDoNothingWithoutTheTool(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	h := setUp(t, "gh", "git-delta")
	secret := "made-" + "up"
	with := onlyPath(t, map[string]string{
		"gh":    "[ \"$1 $2 $3\" = \"auth git-credential get\" ] || exit 0\necho username=someone\necho password=" + secret + "\n",
		"delta": "while IFS= read -r line; do echo \"delta[$*]: $line\"; done\n",
	})
	without := onlyPath(t, nil)
	ask := func(path, host string) (string, string, error) {
		return h.asPerson(path, "protocol=https\nhost="+host+"\n\n", git, "credential", "fill")
	}

	for _, host := range []string{"github.com", "gist.github.com"} {
		out, stderr, err := ask(with, host)
		if err != nil || !strings.Contains(out, "username=someone\npassword="+secret+"\n") {
			t.Fatalf("with gh, Git gets %q for %s (%q, %v), want gh's answer", out, host, stderr, err)
		}
		out, stderr, err = ask(without, host)
		if err == nil || !strings.Contains(stderr, "terminal prompts disabled") {
			t.Fatalf("without gh, Git gets %q for %s (%q, %v), want it to go on and ask the person", out, host, stderr, err)
		}
		if strings.Contains(stderr, "not found") || strings.Contains(stderr, "gh:") {
			t.Fatalf("without gh, Git prints %q for %s, want no line about gh", stderr, host)
		}
	}
	// gh answers for GitHub only.
	if out, _, err := ask(with, "example.org"); err == nil {
		t.Fatalf("with gh, Git gets %q for example.org, want no answer", out)
	}

	// Git hands the pager and the filter to the shell.
	for _, tc := range []struct {
		key, path, want string
	}{
		{"core.pager", with, "delta[]: a line\n"},
		{"core.pager", without, "a line\n"},
		{"interactive.diffFilter", with, "delta[--color-only]: a line\n"},
		{"interactive.diffFilter", without, "a line\n"},
	} {
		out, stderr, err := h.asPerson(tc.path, "a line\n", "/bin/sh", "-c", h.gitSays(tc.key))
		if err != nil || out != tc.want || stderr != "" {
			t.Errorf("%s prints %q (%q, %v), want %q and nothing else", tc.key, out, stderr, err, tc.want)
		}
	}
}

// TestInstallOfAnAliasFindsTheCatalogEntry: Homebrew knows git-delta as
// delta too, and the catalog's entry has the formula's name.
func TestInstallOfAnAliasFindsTheCatalogEntry(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	c := h.client("LODGE_TEST_FORMULAE=git-delta delta=git-delta")
	res, err := c.Install(ctx, "delta", lodge.InstallOptions{})
	if err != nil {
		t.Fatalf("Install delta: %v", err)
	}
	want := lodge.SetupTool{Name: "git-delta", About: "Show Git diffs with colours and line numbers", Package: "git-delta", Installer: lodge.Brew}
	if res.Tool == nil || *res.Tool != want || res.Subject != "Install git-delta" {
		t.Fatalf("Install delta: %+v, %q, want the catalog's git-delta", res.Tool, res.Subject)
	}
	// The catalog says who installs it, so the choices do not.
	mustNotContain(t, ".lodge.toml", h.read(".local/share/chezmoi/.lodge.toml"), "[installer]")
	mustContain(t, "the Git file", h.read(".config/lodge/gitconfig"), "\n# git-delta\n[core]\n\tpager = ")
	h.mustBeClean()
}

// TestSyncCarriesTheGitSettingsAndRunsWithThem: the two switches travel
// like every other choice, and the Git that Lodge runs in the setup repo
// reads the person's configuration, with Lodge's defaults in it.
func TestSyncCarriesTheGitSettingsAndRunsWithThem(t *testing.T) {
	ctx := t.Context()
	a, b, _ := twoComputers(t, "bat", "node")
	res, err := a.SetGit(ctx, lodge.GitOptions{Aliases: ptr(true), Defaults: ptr(true), Name: ptr("A Name")})
	sent := mustDo(t, res, err)
	mustBe(t, "Sent", a.mustSync().Sent, sent)
	mustBe(t, "Received", b.mustSync().Received, sent)
	if got := b.gitSays("pull.rebase") + "|" + b.gitSays("alias.co") + "|" + b.gitSays("user.name"); got != "true|checkout|A Name" {
		t.Fatalf("on the second computer Git reads %q, want the defaults, the aliases and the name", got)
	}

	// Both computers change something, one of them a switch.
	res, err = a.Install(ctx, "zoxide", lodge.InstallOptions{})
	mustDo(t, res, err)
	a.mustSync()
	res, err = b.SetGit(ctx, lodge.GitOptions{Aliases: ptr(false)})
	mustDo(t, res, err)
	res, err = b.Sync(ctx, lodge.SyncOptions{})
	if err != nil || !res.Sync.Combined {
		t.Fatalf("Sync with changes on both sides: %+v, %v, want one combining commit", res, err)
	}
	a.mustSync()
	for _, h := range []*home{a, b} {
		choices := h.read(".local/share/chezmoi/.lodge.toml")
		mustContain(t, ".lodge.toml", choices, `tools = ["bat", "node", "zoxide"]`)
		mustContain(t, ".lodge.toml", choices, "\n[git]\ndefaults = true\nname = \"A Name\"\n")
		mustNotContain(t, "the Git file", h.read(".config/lodge/gitconfig"), "[alias]")
		h.mustBeClean()
	}
	mustMatch(t, a, b)
}

// TestTheDefaultsLeaveYourIgnoreFileInUse: the defaults do not set
// core.excludesFile, so Git reads ~/.config/git/ignore, and AddFile keeps
// that file in the setup (decision 6 of ADR-0014).
func TestTheDefaultsLeaveYourIgnoreFileInUse(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	if _, err := h.SetGit(ctx, lodge.GitOptions{Defaults: ptr(true), Aliases: ptr(true)}); err != nil {
		t.Fatalf("SetGit: %v", err)
	}
	h.write(".config/git/ignore", "*.scratch\n")
	res, err := h.AddFile(ctx, ".config/git/ignore")
	if err != nil || res.Subject != "Keep ~/.config/git/ignore" {
		t.Fatalf("AddFile: %+v, %v", res, err)
	}
	h.mustBeClean()

	h.write("work/kept.txt", "x\n")
	h.write("work/left.scratch", "x\n")
	work := h.path("work")
	if _, stderr, err := h.asPerson("/usr/bin:/bin", "", "git", "-C", work, "init", "--quiet"); err != nil {
		t.Fatalf("git init: %v\n%s", err, stderr)
	}
	out, stderr, err := h.asPerson("/usr/bin:/bin", "", "git", "-C", work, "status", "--porcelain")
	if err != nil || out != "?? kept.txt\n" {
		t.Fatalf("git status lists %q (%q, %v), want kept.txt only: the ignore file is not in use", out, stderr, err)
	}
	// The defaults are in use there too.
	if out, _, _ := h.asPerson("/usr/bin:/bin", "", "git", "-C", work, "branch", "--show-current"); out != "main\n" {
		t.Fatalf("the new repo's branch is %q, want main, from the defaults", out)
	}
}
