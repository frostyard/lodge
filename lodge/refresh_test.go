package lodge_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

const (
	repoLodgeDir = "dot_config/exact_lodge"
	repoShell    = repoLodgeDir + "/shell.bash"
	otherLines   = "# Lodge wrote this file from .lodge.toml, in another release.\n"
)

// repoWrite writes a file of the setup repo.
func (h *home) repoWrite(rel, content string) {
	h.t.Helper()
	path := filepath.Join(h.source, filepath.FromSlash(rel))
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

func (h *home) repoRead(rel string) string {
	h.t.Helper()
	data, err := os.ReadFile(filepath.Join(h.source, filepath.FromSlash(rel)))
	if err != nil {
		h.t.Fatal(err)
	}
	return string(data)
}

// asAnotherReleaseLeftIt makes the home what a release of Lodge with other
// lines for the shell leaves behind: the setup repo holds those lines in a
// commit, and the home directory has them.
func (h *home) asAnotherReleaseLeftIt() {
	h.t.Helper()
	h.repoWrite(repoShell, otherLines)
	h.git("commit", "--quiet", "-a", "-m", "Install bat", "-m", "Lodge-Change: install bat")
	if err := h.ApplyAsAnotherReleaseForTest(h.t.Context()); err != nil {
		h.t.Fatalf("applying the other release's files: %v", err)
	}
	if got := h.read(".config/lodge/shell.bash"); got != otherLines {
		h.t.Fatalf("the home has the shell lines %q", got)
	}
}

func (h *home) commits() string {
	h.t.Helper()
	return h.git("rev-list", "--count", "HEAD")
}

func TestApplyWritesLodgesFilesAgainAfterAnotherRelease(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat")
	current := h.repoRead(repoShell)
	h.asAnotherReleaseLeftIt()

	// The home matches the repo, and the repo does not match this Lodge.
	st, err := h.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !slices.Equal(st.Outdated, []string{repoShell}) || st.Clean() || len(st.Pending)+len(st.Edited)+len(st.Uncommitted) != 0 {
		t.Fatalf("Status = %+v, want only the shell lines as outdated", st)
	}

	before := h.everything()
	res, err := h.dry().Apply(ctx)
	mustBeDry(t, "a dry run of Apply", res, err, "Write Lodge's files again", ".config/lodge/shell.bash")
	if h.everything() != before {
		t.Fatal("a dry run of Apply changed something")
	}

	commits := h.commits()
	res, err = h.Apply(ctx)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if res.Commit == "" || res.Commit != h.head() || res.Subject != "Write Lodge's files again" {
		t.Fatalf("Apply returned %+v, want the commit that wrote the files again", res)
	}
	if got := h.git("log", "-1", "--format=%s|%(trailers:key=Lodge-Change,valueonly)"); got != "Write Lodge's files again|refresh" {
		t.Fatalf("the commit is %q", got)
	}
	if h.repoRead(repoShell) != current || h.read(".config/lodge/shell.bash") != current {
		t.Fatal("the shell lines are not the ones this Lodge writes")
	}
	h.mustBeClean()

	// The choices did not change, so there is nothing to take back.
	_, err = h.Undo(ctx)
	if !errors.Is(err, lodge.ErrCannotUndo) {
		t.Fatalf("Undo after the files were written again: %v, want ErrCannotUndo", err)
	}
	mustContain(t, "the error", err.Error(), "wrote Lodge's own files again")

	// A second apply has nothing to write.
	before = h.everything()
	res, err = h.Apply(ctx)
	if err != nil || res.Commit != "" || res.Subject != "" {
		t.Fatalf("a second Apply returned %+v (%v), want no change", res, err)
	}
	if h.everything() != before || h.commits() == commits {
		t.Fatalf("a second Apply changed something, or the first made no commit (%s commits before, %s now)", commits, h.commits())
	}
}

func TestSetupWritesLodgesFilesAgainToo(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat")
	current := h.repoRead(repoShell)
	h.asAnotherReleaseLeftIt()
	res, err := h.Setup(ctx, lodge.SetupOptions{})
	if err != nil || res.Commit != h.head() || res.Subject != "Write Lodge's files again" {
		t.Fatalf("Setup returned %+v (%v)", res, err)
	}
	if h.read(".config/lodge/shell.bash") != current {
		t.Fatal("the shell lines are not the ones this Lodge writes")
	}
	h.mustBeClean()

	// A second computer gets the setup of another release through a repo.
	h.asAnotherReleaseLeftIt()
	other := newHome(t)
	res, err = other.Setup(ctx, lodge.SetupOptions{From: h.source})
	if err != nil || res.Subject != "Write Lodge's files again" {
		t.Fatalf("Setup from a repo returned %+v (%v)", res, err)
	}
	if other.read(".config/lodge/shell.bash") != current {
		t.Fatal("the second computer has the other release's shell lines")
	}
	other.mustBeClean()
}

// TestWritingAgainTakesAwayWhatTheChoicesDoNotGive: a file in Lodge's
// folder of the repo that this Lodge does not write goes away, and a
// changed install list runs the install script.
func TestWritingAgainTakesAwayWhatTheChoicesDoNotGive(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat")
	h.repoWrite(repoLodgeDir+"/old.conf", "a = 1\n")
	h.repoWrite(repoLodgeDir+"/Brewfile", "# Lodge wrote this file from .lodge.toml.\nbrew \"bat\"\nbrew \"gone\"\n")
	h.git("add", "-A")
	h.git("commit", "--quiet", "-m", "Install gone", "-m", "Lodge-Change: install gone")
	if err := h.ApplyAsAnotherReleaseForTest(ctx); err != nil {
		t.Fatal(err)
	}
	if !h.exists(".config/lodge/old.conf") {
		t.Fatal("the other release's file did not reach the home")
	}
	h.installs()

	st, err := h.Status(ctx)
	if err != nil || !slices.Equal(st.Outdated, []string{repoLodgeDir + "/Brewfile", repoLodgeDir + "/old.conf"}) {
		t.Fatalf("Status = %+v (%v), want the Brewfile and the other file as outdated", st, err)
	}
	res, err := h.dry().Apply(ctx)
	mustBeDry(t, "a dry run of Apply", res, err, "Write Lodge's files again",
		".config/lodge/Brewfile", ".config/lodge/old.conf", lodge.InstallScript)

	if _, err := h.Apply(ctx); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if h.exists(".config/lodge/old.conf") || h.exists(".local/share/chezmoi/"+repoLodgeDir+"/old.conf") {
		t.Fatal("the file that the choices do not give is still there")
	}
	mustContain(t, "the install record", h.installs(), `brew "bat"`)
	mustNotContain(t, "the Brewfile", h.read(".config/lodge/Brewfile"), "gone")
	h.mustBeClean()
}

// TestWritingAgainStopsBeforeTheRepoChanges: a change in the repo that is
// not committed, and a file that is in the way, each stop the call before
// it commits.
func TestWritingAgainStopsBeforeTheRepoChanges(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat")
	current := h.repoRead(repoShell)
	h.asAnotherReleaseLeftIt()
	head := h.head()

	// A file whose name in the repo does not follow from the umask, as the
	// name of ~/.bashrc does.
	h.repoWrite("dot_vimrc", "set number\n")
	_, err := h.Apply(ctx)
	if err == nil {
		t.Fatal("Apply with a change that is not committed: no error")
	}
	mustContain(t, "the error", err.Error(), "changes that are not committed: dot_vimrc")
	if h.head() != head || h.repoRead(repoShell) != otherLines {
		t.Fatal("the refused Apply changed the repo")
	}
	if err := os.Remove(filepath.Join(h.source, "dot_vimrc")); err != nil {
		t.Fatal(err)
	}

	// A file that chezmoi never wrote, in the folder that it keeps exact.
	h.write(".config/lodge/mine.conf", "a = 1\n")
	_, err = h.Apply(ctx)
	var conflict *lodge.ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("Apply with a file in the way: %v, want a *ConflictError", err)
	}
	if h.head() != head || h.repoRead(repoShell) != otherLines || h.read(".config/lodge/shell.bash") != otherLines {
		t.Fatal("the refused Apply changed something")
	}

	// A setup that may replace files writes Lodge's files again, and keeps
	// a copy of the file that was in the way.
	res, err := h.Setup(ctx, lodge.SetupOptions{ReplaceExisting: true})
	if err != nil || res.Subject != "Write Lodge's files again" || len(res.Backups) != 1 {
		t.Fatalf("Setup with ReplaceExisting returned %+v (%v)", res, err)
	}
	if h.read(".config/lodge/shell.bash") != current || h.exists(".config/lodge/mine.conf") {
		t.Fatal("the home is not in line with the setup")
	}
	h.mustBeClean()
}

func TestADryRunOfRemoveListsTheSettingsFileThatGoesAway(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat", "starship")
	res, err := h.dry().Remove(ctx, "starship")
	if err != nil || !slices.Equal(res.Would, []string{".config/lodge/Brewfile", ".config/lodge/shell.bash", ".config/lodge/starship.toml", lodge.InstallScript}) {
		t.Fatalf("a dry run of Remove would write %q (%v)", res.Would, err)
	}
}

// TestAFileThatGitIgnoresIsWrittenAwayWithoutACommit: chezmoi applies a
// file of Lodge's folder whether Git tracks it or not, so Lodge takes it
// away, and has nothing to commit.
func TestAFileThatGitIgnoresIsWrittenAwayWithoutACommit(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat")
	exclude := filepath.Join(h.source, ".git", "info", "exclude")
	if err := os.MkdirAll(filepath.Dir(exclude), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exclude, []byte("*.bak\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.repoWrite(repoLodgeDir+"/shell.bash.bak", "an editor's copy\n")
	head := h.head()
	st, err := h.Status(ctx)
	if err != nil || !slices.Equal(st.Outdated, []string{repoLodgeDir + "/shell.bash.bak"}) || len(st.Uncommitted) != 0 {
		t.Fatalf("Status = %+v (%v), want the ignored file as outdated", st, err)
	}
	res, err := h.Apply(ctx)
	if err != nil || res.Commit != "" || h.head() != head {
		t.Fatalf("Apply returned %+v (%v), want no commit", res, err)
	}
	if h.exists(".local/share/chezmoi/"+repoLodgeDir+"/shell.bash.bak") || h.exists(".config/lodge/shell.bash.bak") {
		t.Fatal("the ignored file is still there")
	}
	h.mustBeClean()
}
