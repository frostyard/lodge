package lodge_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

// longBashrc has lines far enough apart that Git merges an edit to one
// with an edit to another.
const longBashrc = "# first\nalias one='echo 1'\n# between\n# the\nalias two='echo 2'\n# lines\n# again\nalias three='echo 3'\n# last\n"

// combineSubject is the subject of the commit that Sync makes when both
// sides had changes.
const combineSubject = "Put the changes of two computers together"

// gitIn runs git in dir and returns its output.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	home := t.TempDir()
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + home, "LC_ALL=C", gitConfigEnv(t, home)}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

// emptyRepo returns the path of an empty Git repo, as a person makes one
// to keep a setup.
func emptyRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "dotfiles.git")
	gitIn(t, t.TempDir(), "init", "--quiet", "--bare", "--initial-branch=main", dir)
	return dir
}

// twoComputers returns two homes with the same setup and the repo that
// both sync with.
func twoComputers(t *testing.T, tools ...string) (a, b *home, repo string) {
	t.Helper()
	ctx := t.Context()
	a = newHome(t)
	a.write(".bashrc", longBashrc)
	if _, err := a.Setup(ctx, lodge.SetupOptions{Tools: tools}); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	repo = emptyRepo(t)
	if _, err := a.Sync(ctx, lodge.SyncOptions{To: repo}); err != nil {
		t.Fatalf("the first Sync: %v", err)
	}
	b = newHome(t)
	if _, err := b.Setup(ctx, lodge.SetupOptions{From: repo}); err != nil {
		t.Fatalf("Setup from the repo: %v", err)
	}
	a.installs()
	b.installs()
	return a, b, repo
}

// mustSync syncs the home and returns the report.
func (h *home) mustSync() *lodge.SyncReport {
	h.t.Helper()
	res, err := h.Sync(h.t.Context(), lodge.SyncOptions{})
	if err != nil {
		h.t.Fatalf("Sync: %v", err)
	}
	return res.Sync
}

// mustDo fails the test when a call that changes the setup failed, and
// returns the subject of its commit.
func mustDo(t *testing.T, res *lodge.Result, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return res.Subject
}

// edit replaces old with new in the home's file.
func (h *home) edit(rel, old, replacement string) {
	h.t.Helper()
	content := h.read(rel)
	if !strings.Contains(content, old) {
		h.t.Fatalf("%s does not hold %q", rel, old)
	}
	h.write(rel, strings.Replace(content, old, replacement, 1))
}

// refs returns what Git knows of the other repo: the remotes and every
// ref. A dry run leaves it as it was.
func (h *home) refs() string {
	h.t.Helper()
	return h.git("remote", "-v") + "\n" + h.git("for-each-ref")
}

func subjects(changes []lodge.Change) []string {
	var out []string
	for _, c := range changes {
		out = append(out, c.Subject)
	}
	return out
}

// mustBe fails the test unless the changes have these subjects, in order.
func mustBe(t *testing.T, what string, got []lodge.Change, want ...string) {
	t.Helper()
	if !slices.Equal(subjects(got), want) {
		t.Fatalf("%s = %q, want %q", what, subjects(got), want)
	}
}

// mustMatch fails the test unless both homes hold the same setup.
func mustMatch(t *testing.T, a, b *home) {
	t.Helper()
	a.mustBeClean()
	b.mustBeClean()
	treeA, treeB := a.tree(), b.tree()
	for rel := range treeA {
		if treeA[rel] != treeB[rel] {
			t.Errorf("%s: one home %q, the other %q", rel, treeA[rel], treeB[rel])
		}
	}
	for rel := range treeB {
		if _, ok := treeA[rel]; !ok {
			t.Errorf("%s: only in the second home (%s)", rel, treeB[rel])
		}
	}
}

func TestSyncSendsASetupToAnEmptyRepo(t *testing.T) {
	ctx := t.Context()
	a := setUp(t, "bat")

	st, err := a.Status(ctx)
	if err != nil || st.Remote != "" || len(st.Unsent) != 0 {
		t.Fatalf("Status of a setup that syncs with no repo: %+v (%v)", st, err)
	}
	before := a.everything()
	if _, err := a.Sync(ctx, lodge.SyncOptions{}); !errors.Is(err, lodge.ErrNoRemote) {
		t.Fatalf("Sync without a repo: %v, want ErrNoRemote", err)
	}
	if a.everything() != before {
		t.Fatal("a Sync that was refused changed something")
	}

	repo := emptyRepo(t)
	res, err := a.Sync(ctx, lodge.SyncOptions{To: repo})
	if err != nil {
		t.Fatalf("Sync to an empty repo: %v", err)
	}
	rep := res.Sync
	if !rep.First || rep.Remote != repo || rep.Branch != "main" || rep.Combined || len(rep.Received) != 0 {
		t.Fatalf("the first Sync reports %+v", *rep)
	}
	mustBe(t, "Sent", rep.Sent, "Start the setup")
	if got := gitIn(t, repo, "rev-parse", "refs/heads/main"); got != a.head() {
		t.Fatalf("the repo's last commit is %s, want %s", got, a.head())
	}
	if got := a.git("rev-parse", "--abbrev-ref", "main@{upstream}"); got != "origin/main" {
		t.Fatalf("the setup repo follows %q, want origin/main", got)
	}
	st, err = a.Status(ctx)
	if err != nil || st.Remote != repo || len(st.Unsent) != 0 || !st.Clean() {
		t.Fatalf("Status after the first Sync: %+v (%v)", st, err)
	}

	// The same again has nothing to do, with or without the address.
	for _, opts := range []lodge.SyncOptions{{}, {To: repo}} {
		res, err = a.Sync(ctx, opts)
		if err != nil {
			t.Fatalf("a second Sync: %v", err)
		}
		if rep := res.Sync; rep.First || len(rep.Received)+len(rep.Sent) != 0 || res.Commit != "" {
			t.Fatalf("a second Sync reports %+v", *rep)
		}
	}
	// A setup syncs with one repo.
	if _, err := a.Sync(ctx, lodge.SyncOptions{To: emptyRepo(t)}); err == nil || !strings.Contains(err.Error(), "already syncs with "+repo) {
		t.Fatalf("Sync to a second repo: %v, want a refusal that names the first", err)
	}
}

func TestSyncBringsAChangeToTheOtherComputer(t *testing.T) {
	ctx := t.Context()
	a, b, _ := twoComputers(t, "bat")

	res, err := a.Install(ctx, "zoxide", lodge.InstallOptions{})
	install := mustDo(t, res, err)
	st, err := a.Status(ctx)
	if err != nil || !st.Clean() {
		t.Fatalf("Status with a change that is not sent: %+v (%v)", st, err)
	}
	mustBe(t, "Status.Unsent", st.Unsent, install)
	a.installs()

	rep := a.mustSync()
	mustBe(t, "Sent", rep.Sent, install)
	if len(rep.Received) != 0 || rep.First || rep.Combined {
		t.Fatalf("the sending Sync reports %+v", *rep)
	}
	if got := a.installs(); got != "" {
		t.Fatalf("a Sync that only sent ran the installers:\n%s", got)
	}

	rep = b.mustSync()
	mustBe(t, "Received", rep.Received, install)
	if len(rep.Sent) != 0 || rep.Combined {
		t.Fatalf("the receiving Sync reports %+v", *rep)
	}
	mustContain(t, "the second computer's shell.bash", b.read(".config/lodge/shell.bash"), "zoxide init bash")
	mustContain(t, "the second computer's install record", b.installs(), `brew "zoxide"`)
	mustMatch(t, a, b)

	// Undo works on a change that came from the other computer, and an
	// edit goes the other way.
	res, err = b.Undo(ctx)
	undo := mustDo(t, res, err)
	if undo != "Undo: "+install {
		t.Fatalf("Undo on the second computer made %q", undo)
	}
	b.appendTo(".bashrc", "alias gs='git status'\n")
	res, err = b.Save(ctx)
	save := mustDo(t, res, err)
	mustBe(t, "Sent", b.mustSync().Sent, undo, save)
	mustBe(t, "Received", a.mustSync().Received, undo, save)
	mustContain(t, "the first computer's .bashrc", a.read(".bashrc"), "alias gs='git status'\n")
	mustNotContain(t, "the first computer's shell.bash", a.read(".config/lodge/shell.bash"), "zoxide init")
	mustMatch(t, a, b)
}

func TestSyncUsesTheSetupReposSSHCommandForIncomingChanges(t *testing.T) {
	ctx := t.Context()
	a, b, repo := twoComputers(t, "bat")
	const line = "alias gs='git status'\n"
	a.appendTo(".bashrc", line)
	res, err := a.Save(ctx)
	save := mustDo(t, res, err)
	a.mustSync()

	// Neither transport reaches a host. Only the command in this setup
	// repo's Git config can get to the fixture.
	bin := filepath.Join(filepath.Dir(b.dir), "bin")
	transport := filepath.Join(bin, "test-ssh")
	for path, script := range map[string]string{
		filepath.Join(bin, "ssh"): "#!/bin/sh\necho 'expected the setup repo SSH command' >&2\nexit 1\n",
		transport:                 fmt.Sprintf("#!/bin/sh\nexec git-upload-pack %q\n", repo),
	} {
		if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	b.git("remote", "set-url", "origin", "test.invalid:dotfiles.git")
	b.git("config", "--local", "core.sshCommand", fmt.Sprintf("%q", transport))
	b.git("config", "--local", "ssh.variant", "simple")

	t.Run("dry run", func(t *testing.T) {
		before := fullHome(t, b.dir, nil)
		res, err := b.dry().Sync(ctx, lodge.SyncOptions{})
		if err != nil || !res.DryRun || !res.Sync.Behind || len(res.Sync.Received) != 0 {
			t.Errorf("a dry run with incoming changes: %+v, %v", res, err)
		}
		if fullHome(t, b.dir, nil) != before {
			t.Fatal("the dry run changed the home or setup repo")
		}
	})
	t.Run("receive", func(t *testing.T) {
		res, err := b.Sync(ctx, lodge.SyncOptions{})
		if err != nil {
			t.Fatal(err)
		}
		mustBe(t, "Received", res.Sync.Received, save)
		mustContain(t, "the second computer's .bashrc", b.read(".bashrc"), line)
	})
}

func TestSyncPutsTheChangesOfTwoComputersTogether(t *testing.T) {
	ctx := t.Context()
	a, b, _ := twoComputers(t, "bat", "node")

	// One computer adds a tool, sets a version and edits a line.
	var fromA, fromB []string
	res, err := a.Install(ctx, "zoxide", lodge.InstallOptions{})
	fromA = append(fromA, mustDo(t, res, err))
	res, err = a.Install(ctx, "node", lodge.InstallOptions{Version: "22"})
	fromA = append(fromA, mustDo(t, res, err))
	a.edit(".bashrc", "alias one='echo 1'", "alias one='echo one'")
	res, err = a.Save(ctx)
	fromA = append(fromA, mustDo(t, res, err))
	mustBe(t, "Sent", a.mustSync().Sent, fromA...)

	// The other adds another tool, removes one and edits another line.
	res, err = b.Install(ctx, "fzf", lodge.InstallOptions{})
	fromB = append(fromB, mustDo(t, res, err))
	res, err = b.Remove(ctx, "bat")
	fromB = append(fromB, mustDo(t, res, err))
	b.edit(".bashrc", "alias three='echo 3'", "alias three='echo three'")
	res, err = b.Save(ctx)
	fromB = append(fromB, mustDo(t, res, err))
	b.installs()

	res, err = b.Sync(ctx, lodge.SyncOptions{})
	if err != nil {
		t.Fatalf("Sync with changes on both sides: %v", err)
	}
	rep := res.Sync
	mustBe(t, "Received", rep.Received, fromA...)
	mustBe(t, "Sent", rep.Sent, append(fromB, combineSubject)...)
	if !rep.Combined || res.Commit != b.head() || res.Subject != combineSubject {
		t.Fatalf("Sync reports %+v, commit %q, subject %q", *rep, res.Commit, res.Subject)
	}
	if got := b.git("log", "-1", "--format=%(trailers:key=Lodge-Change,valueonly)"); got != "sync" {
		t.Fatalf("the combining commit has the trailer %q, want sync", got)
	}

	st, err := b.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var tools []string
	for _, tool := range st.Tools {
		tools = append(tools, tool.Name+" "+tool.Version)
	}
	if want := []string{"fzf ", "node 22", "zoxide "}; !slices.Equal(tools, want) {
		t.Fatalf("the tools after the Sync are %q, want %q", tools, want)
	}
	bashrc := b.read(".bashrc")
	mustContain(t, ".bashrc", bashrc, "alias one='echo one'\n")
	mustContain(t, ".bashrc", bashrc, "alias three='echo three'\n")
	shell := b.read(".config/lodge/shell.bash")
	mustContain(t, "shell.bash", shell, "zoxide init bash")
	mustContain(t, "shell.bash", shell, "fzf --bash")
	installs := b.installs()
	mustContain(t, "the install record", installs, `brew "zoxide"`)
	mustContain(t, "the install record", installs, `brew "fzf"`)
	mustContain(t, "the install record", installs, `node = "22"`)
	mustNotContain(t, "the install record", installs, `brew "bat"`)

	// The combining commit is not one that Undo takes apart.
	before := b.everything()
	if _, err := b.Undo(ctx); !errors.Is(err, lodge.ErrCannotUndo) || !strings.Contains(err.Error(), "does not take that apart") {
		t.Fatalf("Undo after a combining Sync: %v, want ErrCannotUndo for the two computers", err)
	}
	if _, err := b.dry().Undo(ctx); !errors.Is(err, lodge.ErrCannotUndo) {
		t.Fatalf("a dry run of Undo after a combining Sync: %v, want ErrCannotUndo", err)
	}
	if b.everything() != before {
		t.Fatal("an Undo that was refused changed something")
	}

	rep = a.mustSync()
	mustBe(t, "Received", rep.Received, append(fromB, combineSubject)...)
	if rep.Combined || len(rep.Sent) != 0 {
		t.Fatalf("the first computer's Sync reports %+v", *rep)
	}
	mustMatch(t, a, b)
}

func TestSyncStopsWhenBothChangedTheSameThing(t *testing.T) {
	ctx := t.Context()

	t.Run("a choice", func(t *testing.T) {
		a, b, repo := twoComputers(t, "node")
		res, err := a.Install(ctx, "node", lodge.InstallOptions{Version: "22"})
		mustDo(t, res, err)
		a.mustSync()
		res, err = b.Install(ctx, "node", lodge.InstallOptions{Version: "20"})
		mustDo(t, res, err)
		b.installs()

		for _, c := range []*lodge.Client{b.Client, b.dry()} {
			before := b.everything()
			_, err = c.Sync(ctx, lodge.SyncOptions{})
			var diverged *lodge.DivergedError
			if c == b.Client {
				if !errors.As(err, &diverged) || !slices.Equal(diverged.Choices, []string{"the version of node"}) || len(diverged.Files) != 0 || diverged.Remote != repo {
					t.Fatalf("Sync after both set a version: %v (%+v)", err, diverged)
				}
			} else if err != nil {
				// A dry run checks target paths but does not merge.
				t.Fatalf("a dry run of that Sync: %v", err)
			}
			if b.everything() != before {
				t.Fatal("a Sync that stopped changed something")
			}
		}
		// The person makes the same choice here, and the Sync goes on.
		res, err = b.Install(ctx, "node", lodge.InstallOptions{Version: "22"})
		mustDo(t, res, err)
		if rep := b.mustSync(); !rep.Combined {
			t.Fatalf("Sync after the same choice reports %+v", *rep)
		}
		a.mustSync()
		mustMatch(t, a, b)
	})

	t.Run("the same line of a file", func(t *testing.T) {
		a, b, _ := twoComputers(t, "bat")
		a.edit(".bashrc", "alias two='echo 2'", "alias two='echo two'")
		res, err := a.Save(ctx)
		mustDo(t, res, err)
		a.mustSync()
		b.edit(".bashrc", "alias two='echo 2'", "alias two='echo zwei'")
		res, err = b.Save(ctx)
		mustDo(t, res, err)
		res, err = b.Install(ctx, "fzf", lodge.InstallOptions{})
		mustDo(t, res, err)
		b.installs()

		before := b.everything()
		_, err = b.Sync(ctx, lodge.SyncOptions{})
		var diverged *lodge.DivergedError
		if !errors.As(err, &diverged) || !slices.Equal(diverged.Files, []string{".bashrc"}) || len(diverged.Choices) != 0 {
			t.Fatalf("Sync after both edited a line: %v (%+v)", err, diverged)
		}
		if b.everything() != before {
			t.Fatal("a Sync that stopped changed something")
		}
		if out, err := exec.Command("git", "-C", b.source, "rev-parse", "--verify", "--quiet", "MERGE_HEAD").CombinedOutput(); err == nil {
			t.Fatalf("the setup repo is still in a merge: %s", out)
		}
		mustContain(t, ".bashrc", b.read(".bashrc"), "alias two='echo zwei'\n")

		b.edit(".bashrc", "alias two='echo zwei'", "alias two='echo two'")
		res, err = b.Save(ctx)
		mustDo(t, res, err)
		if rep := b.mustSync(); !rep.Combined {
			t.Fatalf("Sync after the lines are the same reports %+v", *rep)
		}
		a.mustSync()
		mustMatch(t, a, b)
	})
}

func TestSyncStartsOnlyWhenEditsAreSaved(t *testing.T) {
	ctx := t.Context()
	a, b, _ := twoComputers(t, "bat")
	res, err := a.Install(ctx, "zoxide", lodge.InstallOptions{})
	mustDo(t, res, err)
	a.mustSync()
	b.appendTo(".bashrc", "alias ll='ls -l'\n")

	for _, c := range []*lodge.Client{b.Client, b.dry()} {
		before, refs := b.everything(), b.refs()
		if _, err := c.Sync(ctx, lodge.SyncOptions{}); !errors.Is(err, lodge.ErrUnsaved) || !strings.Contains(err.Error(), ".bashrc") {
			t.Fatalf("Sync with an edit that is not saved: %v, want ErrUnsaved for .bashrc", err)
		}
		if b.everything() != before || b.refs() != refs {
			t.Fatal("a Sync that was refused changed something")
		}
	}
}

func TestSyncScansWhatItSends(t *testing.T) {
	ctx := t.Context()
	a := newHome(t)
	a.write(".bashrc", "export GITHUB_TOKEN="+madeUpToken()+"\n")
	if _, err := a.skipScan().Setup(ctx, lodge.SetupOptions{Tools: []string{"bat"}}); err != nil {
		t.Fatalf("Setup without the scan: %v", err)
	}
	repo := emptyRepo(t)

	for _, c := range []*lodge.Client{a.Client, a.dry()} {
		before := a.everything()
		_, err := c.Sync(ctx, lodge.SyncOptions{To: repo})
		var secret *lodge.SecretFileError
		if !errors.As(err, &secret) || secret.Path != ".bashrc" {
			t.Fatalf("Sync of a setup with a token: %v, want a *SecretFileError for .bashrc", err)
		}
		if a.everything() != before || a.git("remote") != "" || gitIn(t, repo, "for-each-ref") != "" {
			t.Fatal("a Sync that found a secret changed something")
		}
	}
	if _, err := a.skipScan().Sync(ctx, lodge.SyncOptions{To: repo}); err != nil {
		t.Fatalf("Sync without the scan: %v", err)
	}

	// A computer that sends nothing has nothing to scan.
	b := newHome(t)
	if _, err := b.Setup(ctx, lodge.SetupOptions{From: repo}); err != nil {
		t.Fatalf("Setup from the repo: %v", err)
	}
	res, err := a.Install(ctx, "zoxide", lodge.InstallOptions{})
	install := mustDo(t, res, err)
	if _, err := a.skipScan().Sync(ctx, lodge.SyncOptions{}); err != nil {
		t.Fatalf("Sync without the scan: %v", err)
	}
	mustBe(t, "Received", b.mustSync().Received, install)

	// A file of the person's that is gone from a computer is not one that
	// a scan can read, and the sync goes on.
	c, d, _ := twoComputers(t, "bat")
	c.remove(".gitconfig")
	res, err = c.Install(ctx, "fzf", lodge.InstallOptions{})
	install = mustDo(t, res, err)
	mustBe(t, "Sent", c.mustSync().Sent, install)
	mustBe(t, "Received", d.mustSync().Received, install)
	if c.exists(".gitconfig") || !d.exists(".gitconfig") {
		t.Fatal("a Sync brought back a file that the person removed, or removed it on the other computer")
	}
}

func TestSyncRefusesAnAddressItCannotUse(t *testing.T) {
	ctx := t.Context()
	a := setUp(t, "bat")
	other := setUp(t, "fzf")
	taken := emptyRepo(t)
	if _, err := other.Sync(ctx, lodge.SyncOptions{To: taken}); err != nil {
		t.Fatal(err)
	}
	// A repo whose only branch has another name: a setup beside it would
	// be one that `lodge setup <repo>` does not find.
	branches := emptyRepo(t)
	gitIn(t, other.source, "push", "--quiet", branches, "HEAD:refs/heads/trunk")
	notARepo := filepath.Join(t.TempDir(), "nothing-here")
	notAnAddress := func(to string) string { return fmt.Sprintf("%q is not the address of a Git repo", to) }
	option, spaced, broken := "--upload-pack=touch:x", taken+" ", notARepo+"\nx"

	// The first three are refused by their look alone, so the error is
	// that sentence and nothing more.
	for _, tc := range []struct{ name, to, want string }{
		{"an option", option, notAnAddress(option) + "$"},
		{"a space at the end", spaced, notAnAddress(spaced) + "$"},
		{"a line break", broken, notAnAddress(broken) + "$"},
		{"a relative path", "dotfiles.git", "give a URL, or the full path"},
		{"the repo of another setup", taken, "holds something other than this setup"},
		{"a repo with another branch", branches, "holds something other than this setup: it has no branch main, and it has trunk"},
		{"no repo there", notARepo, "ask " + notARepo + " for its last change"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, c := range []*lodge.Client{a.Client, a.dry()} {
				before, there := a.everything(), gitIn(t, taken, "for-each-ref")
				_, err := c.Sync(ctx, lodge.SyncOptions{To: tc.to})
				if tc.name == "the repo of another setup" && c != a.Client {
					// The preview does not check whether the histories
					// can be combined.
					if err != nil {
						t.Fatalf("a dry run of that Sync: %v", err)
					}
				} else if err == nil || !strings.Contains(err.Error()+"$", tc.want) {
					t.Fatalf("Sync to %q: %v, want an error with %q", tc.to, err, tc.want)
				}
				if a.everything() != before || a.git("remote") != "" || gitIn(t, taken, "for-each-ref") != there {
					t.Fatal("a Sync that was refused changed something")
				}
			}
		})
	}
}

func TestADryRunOfASyncChangesNothing(t *testing.T) {
	ctx := t.Context()
	a, b, repo := twoComputers(t, "bat")
	c := setUp(t, "bat")
	free := emptyRepo(t)

	dry := func(h *home, to string) *lodge.SyncReport {
		t.Helper()
		before, refs := h.everything(), h.refs()
		there, other := gitIn(t, repo, "for-each-ref"), gitIn(t, free, "for-each-ref")
		res, err := h.dry().Sync(ctx, lodge.SyncOptions{To: to})
		if err != nil {
			t.Fatalf("a dry run of Sync: %v", err)
		}
		if !res.DryRun || res.Commit != "" {
			t.Fatalf("a dry run of Sync reports %+v", *res)
		}
		if h.everything() != before || h.refs() != refs {
			t.Fatal("a dry run of Sync changed this computer")
		}
		if gitIn(t, repo, "for-each-ref") != there || gitIn(t, free, "for-each-ref") != other {
			t.Fatal("a dry run of Sync changed the other repo")
		}
		return res.Sync
	}

	if rep := dry(b, ""); rep.Behind || rep.First || len(rep.Sent)+len(rep.Received) != 0 {
		t.Fatalf("with nothing new, the dry run reports %+v", *rep)
	}
	if rep := dry(c, free); !rep.First || rep.Behind || rep.Remote != free {
		t.Fatalf("for an empty repo, the dry run reports %+v", *rep)
	} else {
		mustBe(t, "Sent", rep.Sent, "Start the setup")
	}

	res, err := a.Install(ctx, "zoxide", lodge.InstallOptions{})
	zoxide := mustDo(t, res, err)
	rep := dry(a, "")
	mustBe(t, "Sent", rep.Sent, zoxide)
	if rep.Behind || rep.First {
		t.Fatalf("with a change to send, the dry run reports %+v", *rep)
	}
	a.mustSync()

	// The other repo is ahead: a dry run says so, and cannot say more.
	if rep := dry(b, ""); !rep.Behind || len(rep.Sent)+len(rep.Received) != 0 {
		t.Fatalf("with changes to receive, the dry run reports %+v", *rep)
	}
	res, err = b.Install(ctx, "fzf", lodge.InstallOptions{})
	fzf := mustDo(t, res, err)
	rep = dry(b, "")
	mustBe(t, "Sent", rep.Sent, fzf)
	if !rep.Behind || len(rep.Received) != 0 {
		t.Fatalf("with changes on both sides, the dry run reports %+v", *rep)
	}
}

func TestSyncRefusesASetupThatThisLodgeCannotRead(t *testing.T) {
	ctx := t.Context()
	a, b, repo := twoComputers(t, "bat")
	choices := filepath.Join(a.source, ".lodge.toml")
	data, err := os.ReadFile(choices)
	if err != nil {
		t.Fatal(err)
	}
	newer := strings.Replace(string(data), "version = 1\n", "version = 2\n", 1)
	if newer == string(data) {
		t.Fatalf(".lodge.toml has no version line:\n%s", data)
	}
	if err := os.WriteFile(choices, []byte(newer), 0o644); err != nil {
		t.Fatal(err)
	}
	a.git("commit", "--quiet", "-am", "A change by a newer Lodge")
	a.git("push", "--quiet", "origin", "main")

	for _, ahead := range []bool{false, true} {
		if ahead {
			res, err := b.Install(ctx, "fzf", lodge.InstallOptions{})
			mustDo(t, res, err)
			b.installs()
		}
		before := b.everything()
		_, err := b.Sync(ctx, lodge.SyncOptions{})
		if err == nil || !strings.Contains(err.Error(), "the setup at "+repo+" is not one that this Lodge reads") || !strings.Contains(err.Error(), "version 2") {
			t.Fatalf("Sync with a newer setup there (changes here: %v): %v", ahead, err)
		}
		if b.everything() != before {
			t.Fatal("a Sync that was refused changed something")
		}
	}
}

func TestSyncRejectsUnknownIncomingSettingsBeforeUpdatingRefs(t *testing.T) {
	a, b, _ := twoComputers(t, "bat")
	choices := filepath.Join(a.source, ".lodge.toml")
	data, err := os.ReadFile(choices)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(choices, append(data, []byte("\n[git]\nalaises = true\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	a.git("commit", "--quiet", "-am", "An unknown setting")
	a.git("push", "--quiet", "origin", "main")
	before, refs := b.everything(), b.git("show-ref")
	for _, dry := range []bool{false, true} {
		client := b.Client
		if dry {
			client = b.dry()
		}
		_, err := client.Sync(t.Context(), lodge.SyncOptions{})
		var unknown *lodge.UnknownSettingError
		if !errors.As(err, &unknown) || !slices.Equal(unknown.Keys, []string{"git.alaises"}) {
			t.Fatalf("Sync (dry run: %v) = %v, want an error naming git.alaises", dry, err)
		}
		if b.everything() != before || b.git("show-ref") != refs {
			t.Fatalf("refused Sync (dry run: %v) changed the home or setup repo", dry)
		}
	}
}

func TestSyncStopsAtAFileInTheWay(t *testing.T) {
	ctx := t.Context()
	a, b, _ := twoComputers(t, "bat")
	a.write(starship, "# the first computer's prompt\n")
	res, err := a.AddFile(ctx, starship)
	add := mustDo(t, res, err)
	a.mustSync()
	const own = "# the second computer's prompt\n"
	b.write(starship, own)

	res, err = b.Sync(ctx, lodge.SyncOptions{})
	var conflict *lodge.ConflictError
	if !errors.As(err, &conflict) || !slices.Equal(conflict.Existing, []string{starship}) {
		t.Fatalf("Sync with a file in the way: %v, want a conflict on %s", err, starship)
	}
	// The change is in the repo, and the file is as it was.
	mustBe(t, "Received", res.Sync.Received, add)
	if b.head() != a.head() || b.read(starship) != own {
		t.Fatal("Sync with a file in the way did not stop between the repo and the file")
	}

	if _, err := b.Setup(ctx, lodge.SetupOptions{ReplaceExisting: true}); err != nil {
		t.Fatalf("Setup with ReplaceExisting: %v", err)
	}
	if rep := b.mustSync(); len(rep.Received)+len(rep.Sent) != 0 {
		t.Fatalf("Sync after the setup was applied reports %+v", *rep)
	}
	mustMatch(t, a, b)
}

func TestSyncKeepsChangesThatTheRepoDoesNotTake(t *testing.T) {
	ctx := t.Context()
	refuse := func(repo string) string {
		t.Helper()
		hook := filepath.Join(repo, "hooks", "pre-receive")
		if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(hook, []byte("#!/bin/sh\necho 'this repo takes nothing' >&2\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return hook
	}

	// A first Sync that fails leaves the setup without a repo: nothing
	// says that the address was right.
	c := setUp(t, "bat")
	closed := emptyRepo(t)
	refuse(closed)
	before := c.everything()
	_, err := c.Sync(ctx, lodge.SyncOptions{To: closed})
	var send *lodge.SendError
	if !errors.As(err, &send) || send.Remote != closed || !strings.Contains(err.Error(), "this repo takes nothing") {
		t.Fatalf("a first Sync that the repo refuses: %v, want a *SendError with the repo's words", err)
	}
	if c.everything() != before || c.git("remote") != "" {
		t.Fatal("a first Sync that failed left something behind")
	}

	// Later, the changes stay here and go with the next Sync.
	a, _, repo := twoComputers(t, "bat")
	res, err := a.Install(ctx, "zoxide", lodge.InstallOptions{})
	install := mustDo(t, res, err)
	hook := refuse(repo)
	if _, err := a.Sync(ctx, lodge.SyncOptions{}); !errors.As(err, &send) {
		t.Fatalf("a Sync that the repo refuses: %v, want a *SendError", err)
	}
	st, err := a.Status(ctx)
	if err != nil || st.Remote != repo {
		t.Fatalf("Status after a Sync that failed: %+v (%v)", st, err)
	}
	mustBe(t, "Status.Unsent", st.Unsent, install)
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	mustBe(t, "Sent", a.mustSync().Sent, install)
}

// TestSyncNeverLetsGitAsk runs Sync with a git that records how it was
// called. A window has no terminal, so Git must fail where it would ask
// for a name or a password.
func TestSyncNeverLetsGitAsk(t *testing.T) {
	ctx := t.Context()
	a, b, _ := twoComputers(t, "bat")
	calls := filepath.Join(t.TempDir(), "calls")
	recorder := filepath.Join(t.TempDir(), "git")
	script := "#!/bin/sh\necho \"${GIT_TERMINAL_PROMPT:-unset} $*\" >> '" + calls + "'\nexec git \"$@\"\n"
	if err := os.WriteFile(recorder, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	recording := func(h *home) *lodge.Client {
		return h.clientWith(func(o *lodge.Options) { o.Git = recorder })
	}

	res, err := a.Install(ctx, "zoxide", lodge.InstallOptions{})
	mustDo(t, res, err)
	if _, err := recording(a).Sync(ctx, lodge.SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := recording(b).Sync(ctx, lodge.SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for line := range strings.Lines(string(data)) {
		for _, call := range []string{"ls-remote", "fetch", "push"} {
			if !strings.Contains(line, " "+call+" ") {
				continue
			}
			seen[call] = true
			if !strings.HasPrefix(line, "0 ") {
				t.Errorf("git %s ran with GIT_TERMINAL_PROMPT %s", call, strings.TrimSpace(line))
			}
		}
	}
	if len(seen) != 3 {
		t.Fatalf("the two Syncs ran %v, want ls-remote, fetch and push", seen)
	}
}

// TestStatusListsEveryChangeForARepoItNeverTalkedTo: a remote that the
// person added with Git has none of the setup's commits, as far as the repo
// here knows.
func TestStatusListsEveryChangeForARepoItNeverTalkedTo(t *testing.T) {
	ctx := t.Context()
	a := setUp(t, "bat")
	res, err := a.Install(ctx, "zoxide", lodge.InstallOptions{})
	install := mustDo(t, res, err)
	repo := emptyRepo(t)
	a.git("remote", "add", "origin", repo)

	st, err := a.Status(ctx)
	if err != nil || st.Remote != repo || !st.Clean() {
		t.Fatalf("Status with a remote that was added by hand: %+v (%v)", st, err)
	}
	mustBe(t, "Status.Unsent", st.Unsent, "Start the setup", install)

	rep := a.mustSync()
	if !rep.First {
		t.Fatalf("the Sync reports %+v, want a first one", *rep)
	}
	mustBe(t, "Sent", rep.Sent, "Start the setup", install)
	if st, err = a.Status(ctx); err != nil || len(st.Unsent) != 0 {
		t.Fatalf("Status after the Sync: %+v (%v)", st, err)
	}
}

func TestSyncSendsAllCommitsAgainWhenTheRemoteHasNoBranch(t *testing.T) {
	for _, name := range []string{"deleted branch", "recreated repo", "another branch only", "unchanged"} {
		t.Run(name, func(t *testing.T) {
			h := setUp(t)
			ctx := t.Context()
			repo := emptyRepo(t)
			h.write("note", "one more commit\n")
			mustAddFile(t, h, "note")
			first, err := h.Sync(ctx, lodge.SyncOptions{To: repo})
			if err != nil || len(first.Sync.Sent) != 2 {
				t.Fatalf("first Sync: %+v, %v", first, err)
			}
			if name == "recreated repo" {
				if err := os.Rename(repo, repo+".old"); err != nil {
					t.Fatal(err)
				}
				gitIn(t, filepath.Dir(repo), "init", "--bare", "--initial-branch=main", repo)
			} else if name != "unchanged" {
				if name == "another branch only" {
					gitIn(t, repo, "branch", "other", "main")
				}
				gitIn(t, repo, "update-ref", "-d", "refs/heads/main")
			}
			before := fullHome(t, h.dir, nil)
			refs := gitIn(t, repo, "for-each-ref")
			for _, c := range []*lodge.Client{h.dry(), h.Client} {
				res, err := c.Sync(ctx, lodge.SyncOptions{})
				switch name {
				case "another branch only":
					if err == nil || !strings.Contains(err.Error(), "it has no branch main, and it has other") {
						t.Errorf("Sync with another branch only: %+v, %v", res, err)
					}
				case "unchanged":
					if err != nil || len(res.Sync.Sent) != 0 || res.Sync.First {
						t.Errorf("Sync with an unchanged branch: %+v, %v", res, err)
					}
				default:
					if err != nil || !slices.Equal(res.Sync.Sent, first.Sync.Sent) || !res.Sync.First {
						t.Errorf("Sync without the branch: %+v, %v; want both commits again", res, err)
					}
				}
				if c != h.Client || name == "another branch only" {
					if fullHome(t, h.dir, nil) != before || gitIn(t, repo, "for-each-ref") != refs {
						t.Fatal("Sync changed the home or remote on a refusal or a dry run")
					}
				} else if gitIn(t, repo, "rev-parse", "main") != h.head() {
					t.Error("Sync did not restore the branch")
				}
			}
		})
	}
}

func TestSyncScansBeforeSendingTheWholeSetupAgain(t *testing.T) {
	h := setUp(t)
	ctx := t.Context()
	unsafe := h.clientWith(func(o *lodge.Options) { o.SkipSecretScan = true })
	h.appendTo(".bashrc", "export GITHUB_TOKEN="+madeUpToken()+"\n")
	if _, err := unsafe.Save(ctx); err != nil {
		t.Fatal(err)
	}
	repo := emptyRepo(t)
	if _, err := unsafe.Sync(ctx, lodge.SyncOptions{To: repo}); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "update-ref", "-d", "refs/heads/main")
	before := fullHome(t, h.dir, nil)
	for _, c := range []*lodge.Client{h.dry(), h.Client} {
		_, err := c.Sync(ctx, lodge.SyncOptions{})
		var secret *lodge.SecretFileError
		if !errors.As(err, &secret) || secret.Path != ".bashrc" {
			t.Errorf("Sync without the branch: %v, want a secret refusal", err)
		}
		if fullHome(t, h.dir, nil) != before || gitIn(t, repo, "for-each-ref") != "" {
			t.Fatal("Sync wrote something despite the scan")
		}
	}
}

func TestSyncScansTheUnsentSideOfAMerge(t *testing.T) {
	h, _, repo := twoComputers(t, "bat")
	ctx := t.Context()
	branch := h.git("branch", "--show-current")
	tip := gitIn(t, repo, "rev-parse", "HEAD")
	const path = "a name\twith\na newline"
	h.git("switch", "-c", "side")
	// Commit the blob by hand, including a NUL and a path Git would quote
	// in ordinary diff output. No such file exists at the tip to scan.
	h.repoWrite(path, "binary\x00prefix\n"+strings.Repeat("ordinary line\n", 8192)+"export GITHUB_TOKEN="+madeUpToken()+"\n")
	h.git("add", "--", path)
	h.git("commit", "-m", "Add an example")
	h.git("mv", "--", path, "renamed")
	h.git("commit", "-m", "Move the example")
	h.git("rm", "--", "renamed")
	h.git("commit", "-m", "Drop the example")
	h.git("switch", branch)
	h.git("merge", "--no-ff", "-m", "Keep the side branch's history", "side")
	for _, c := range []*lodge.Client{h.Client, h.dry()} {
		_, err := c.Sync(ctx, lodge.SyncOptions{})
		var secret *lodge.HistorySecretError
		if !errors.As(err, &secret) || (secret.Path != path && secret.Path != "renamed") || !secret.ContainsTip || secret.RemoteTip != tip {
			t.Fatalf("Sync: %v, want a secret from the side branch, relative to the remote tip", err)
		}
		if gitIn(t, repo, "rev-parse", "HEAD") != tip {
			t.Fatal("Sync sent the side branch's commits")
		}
	}
	if _, err := h.skipScan().Sync(ctx, lodge.SyncOptions{}); err != nil {
		t.Fatalf("Sync without the scan: %v", err)
	}
}

func TestSyncLooksAtItsPushDestination(t *testing.T) {
	h, _, fetch := twoComputers(t, "bat")
	ctx := t.Context()
	push := emptyRepo(t)
	h.write("example", "export GITHUB_TOKEN="+madeUpToken()+"\n")
	if _, err := h.skipScan().AddFile(ctx, "example"); err != nil {
		t.Fatal(err)
	}
	// chezmoi uses a private_ prefix when the file is private under the umask.
	sourcePath := h.git("diff", "--name-only", "HEAD^", "HEAD")
	h.write("example", "not a secret\n")
	checked(t)(h.Save(ctx))
	// The fetch repo already has these commits, including the secret.
	if _, err := h.skipScan().Sync(ctx, lodge.SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	h.git("remote", "set-url", "--push", "origin", push)
	if st, err := h.Status(ctx); err != nil || st.Remote != push {
		t.Fatalf("Status with pushurl: %+v, %v; want %s", st, err, push)
	}
	for _, c := range []*lodge.Client{h.Client, h.dry()} {
		_, err := c.Sync(ctx, lodge.SyncOptions{})
		var secret *lodge.HistorySecretError
		if !errors.As(err, &secret) || secret.Path != sourcePath || secret.RemoteTip != "" {
			t.Fatalf("Sync with pushurl: %v, want a secret refusal for the empty push destination", err)
		}
		if gitIn(t, push, "for-each-ref") != "" || gitIn(t, fetch, "rev-parse", "HEAD") != h.head() {
			t.Fatal("Sync changed one of the remotes")
		}
	}
	res, err := h.skipScan().Sync(ctx, lodge.SyncOptions{})
	if err != nil || res.Sync.Remote != push || !res.Sync.First || gitIn(t, push, "rev-parse", "HEAD") != h.head() {
		t.Fatalf("Sync without the scan: %+v, %v; want a push to %s", res, err, push)
	}
	h.git("remote", "set-url", "--add", "--push", "origin", emptyRepo(t))
	if _, err := h.Sync(ctx, lodge.SyncOptions{}); err == nil || !strings.Contains(err.Error(), "one push address") {
		t.Fatalf("Sync with two push destinations: %v", err)
	}
}

func TestFirstSyncUsesThePushInsteadOfAddress(t *testing.T) {
	h := setUp(t, "bat")
	ctx := t.Context()
	fetch, push := emptyRepo(t), emptyRepo(t)
	h.git("config", "url."+push+".pushInsteadOf", fetch)
	before := h.everything()
	res, err := h.dry().Sync(ctx, lodge.SyncOptions{To: fetch})
	if err != nil || res.Sync.Remote != push || !res.Sync.First || h.everything() != before {
		t.Fatalf("preview of Sync using pushInsteadOf: %+v, %v", res, err)
	}
	res, err = h.Sync(ctx, lodge.SyncOptions{To: fetch})
	if err != nil || res.Sync.Remote != push || gitIn(t, push, "rev-parse", "HEAD") != h.head() || gitIn(t, fetch, "for-each-ref") != "" {
		t.Fatalf("Sync using pushInsteadOf: %+v, %v", res, err)
	}
}

func TestSyncScansTheMergeBeforeRecordingIt(t *testing.T) {
	a, b, repo := twoComputers(t, "bat")
	ctx := t.Context()
	const note = "example"
	a.write(note, "the shared version\n")
	mustAddFile(t, a, note)
	sourcePath := a.git("diff", "--name-only", "HEAD^", "HEAD")
	// A local merge driver can produce a blob absent from both histories.
	a.repoWrite(".gitattributes", sourcePath+" merge=example\n")
	a.git("add", ".gitattributes")
	a.git("commit", "-m", "Use a merge driver for the example")
	a.mustSync()
	b.mustSync()
	a.write(note, "the first computer's version\n")
	checked(t)(a.Save(ctx))
	a.mustSync()
	b.write(note, "the second computer's version\n")
	checked(t)(b.Save(ctx))
	driver := filepath.Join(filepath.Dir(b.dir), "merge-example")
	if err := os.WriteFile(driver, []byte("#!/bin/sh\nprintf '%s\\n' 'export GITHUB_TOKEN="+madeUpToken()+"' > \"$1\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	b.git("config", "merge.example.driver", fmt.Sprintf("%q %%A", driver))
	local, remote := b.head(), gitIn(t, repo, "rev-parse", "HEAD")
	_, err := b.Sync(ctx, lodge.SyncOptions{})
	var secret *lodge.HistorySecretError
	if !errors.As(err, &secret) || !secret.Merging || secret.Path != sourcePath {
		t.Fatalf("Sync: %v; want a secret refusal from the staged merge", err)
	}
	if b.head() != local || b.git("status", "--porcelain") != "" || b.read(note) != "the second computer's version\n" || gitIn(t, repo, "rev-parse", "HEAD") != remote {
		t.Fatal("the refused merge changed the setup's files or a branch")
	}
}
