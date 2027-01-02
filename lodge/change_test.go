package lodge_test

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

// setUp returns a home with a new setup that holds tools.
func setUp(t *testing.T, tools ...string) *home {
	t.Helper()
	h := newHome(t)
	if _, err := h.Setup(t.Context(), lodge.SetupOptions{Tools: tools}); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	h.installs()
	return h
}

func (h *home) head() string {
	h.t.Helper()
	return h.git("rev-parse", "HEAD")
}

func (h *home) remove(rel string) {
	h.t.Helper()
	if err := os.Remove(h.path(rel)); err != nil {
		h.t.Fatal(err)
	}
}

func TestSetupOnAnEmptyHomeWritesLodgesEntries(t *testing.T) {
	h := newHome(t)
	res, err := h.Setup(t.Context(), lodge.SetupOptions{})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if len(res.Backups) != 0 {
		t.Fatalf("Backups = %+v on an empty home", res.Backups)
	}
	if got := h.read(".bashrc"); got != entryLine {
		t.Fatalf(".bashrc = %q, want only Lodge's line", got)
	}
	if got := h.read(".gitconfig"); got != "[include]\n\tpath = ~/.config/lodge/gitconfig\n" {
		t.Fatalf(".gitconfig = %q, want only Lodge's include", got)
	}
	if got := h.installs(); got != "" {
		t.Fatalf("a setup with no tools ran an installer:\n%s", got)
	}
	h.mustBeClean()

	// A second Setup finds the setup and changes nothing.
	head := h.head()
	if res, err = h.Setup(t.Context(), lodge.SetupOptions{}); err != nil {
		t.Fatalf("second Setup: %v", err)
	}
	if res.Created || h.head() != head {
		t.Fatal("a second Setup changed the setup that was there")
	}
	// It does not start another setup, and does not add tools to this one.
	for name, opts := range map[string]lodge.SetupOptions{
		"tools":  {Tools: []string{"bat"}},
		"a repo": {From: "/no/such/repo"},
	} {
		if _, err := h.Setup(t.Context(), opts); !errors.Is(err, lodge.ErrHasSetup) {
			t.Fatalf("Setup with %s on a computer that has a setup: %v, want ErrHasSetup", name, err)
		}
	}
	if h.head() != head || strings.Contains(h.read(".config/lodge/Brewfile"), "bat") {
		t.Fatal("a refused Setup changed the setup that was there")
	}
	if _, err := newHome(t).Setup(t.Context(), lodge.SetupOptions{From: "/no/such/repo", Tools: []string{"bat"}}); err == nil || !strings.Contains(err.Error(), "or leave out the repo") {
		t.Fatalf("Setup with a repo and tools: %v, want a refusal", err)
	}
}

func TestInstallStopsWhenALodgeFileWasEditedByHand(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	head := h.head()
	h.appendTo(".config/lodge/shell.bash", "export EDITED_BY_HAND=1\n")

	_, err := h.Install(ctx, "bat", lodge.InstallOptions{})
	var conflict *lodge.ConflictError
	if !errors.As(err, &conflict) || !slices.Equal(conflict.Edited, []string{".config/lodge/shell.bash"}) {
		t.Fatalf("Install: %v, want a conflict on Lodge's shell.bash", err)
	}
	if h.head() != head || h.git("status", "--porcelain") != "" {
		t.Fatal("Install changed the setup repo although it reported a conflict")
	}
	st, err := h.Status(ctx)
	if err != nil || !slices.Equal(st.Edited, []string{".config/lodge/shell.bash"}) {
		t.Fatalf("Status = %+v (%v), want shell.bash under Edited", st, err)
	}

	// Setup with ReplaceExisting keeps a copy and puts Lodge's file back.
	res, err := h.Setup(ctx, lodge.SetupOptions{ReplaceExisting: true})
	if err != nil {
		t.Fatalf("Setup with ReplaceExisting: %v", err)
	}
	if len(res.Backups) != 1 {
		t.Fatalf("Backups = %+v, want one copy", res.Backups)
	}
	copied, err := os.ReadFile(res.Backups[0].Copy)
	if err != nil || !strings.Contains(string(copied), "EDITED_BY_HAND") {
		t.Fatalf("the copy holds %q (%v), want the hand edit", copied, err)
	}
	mustNotContain(t, "shell.bash", h.read(".config/lodge/shell.bash"), "EDITED_BY_HAND")
	h.mustBeClean()
}

func TestAFileInLodgesFolderStopsAChange(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	h.write(".config/lodge/notes.txt", "mine\n")

	st, err := h.Status(ctx)
	if err != nil || !slices.Equal(st.Existing, []string{".config/lodge/notes.txt"}) {
		t.Fatalf("Status = %+v (%v), want notes.txt under Existing", st, err)
	}
	var conflict *lodge.ConflictError
	if _, err := h.Install(ctx, "bat", lodge.InstallOptions{}); !errors.As(err, &conflict) {
		t.Fatalf("Install: %v, want a conflict", err)
	}
	if h.read(".config/lodge/notes.txt") != "mine\n" {
		t.Fatal("the file was changed although Install reported a conflict")
	}

	res, err := h.Setup(ctx, lodge.SetupOptions{ReplaceExisting: true})
	if err != nil {
		t.Fatalf("Setup with ReplaceExisting: %v", err)
	}
	if len(res.Backups) != 1 || h.exists(".config/lodge/notes.txt") {
		t.Fatalf("Backups = %+v; notes.txt still there: %v", res.Backups, h.exists(".config/lodge/notes.txt"))
	}
	if copied, err := os.ReadFile(res.Backups[0].Copy); err != nil || string(copied) != "mine\n" {
		t.Fatalf("the copy holds %q (%v)", copied, err)
	}
	h.mustBeClean()
}

func TestSetupReplaceBacksUpALinkAsALink(t *testing.T) {
	for _, target := range []string{"hand-managed", "missing"} {
		t.Run(target, func(t *testing.T) {
			ctx := t.Context()
			from := setUp(t)
			from.write(".aliasrc", "# from the setup\n")
			mustAddFile(t, from, ".aliasrc")
			h := newHome(t)
			h.write("hand-managed", "# mine\n")
			if err := os.Symlink(target, h.path(".aliasrc")); err != nil {
				t.Fatal(err)
			}
			opts := lodge.SetupOptions{From: from.source, ReplaceExisting: true}
			before := fullHome(t, h.dir, nil)
			if res, err := h.dry().Setup(ctx, opts); err != nil || !res.DryRun || len(res.Backups) != 0 {
				t.Fatalf("dry run of Setup: %+v, %v", res, err)
			}
			if fullHome(t, h.dir, nil) != before {
				t.Fatal("dry run changed the home")
			}
			res, err := h.Setup(ctx, opts)
			if err != nil || len(res.Backups) != 1 || res.Backups[0].Path != ".aliasrc" {
				t.Fatalf("Setup with ReplaceExisting: %+v, %v, want one backup of .aliasrc", res, err)
			}
			copy := res.Backups[0].Copy
			if got, err := os.Readlink(copy); err != nil || got != target {
				t.Fatalf("backup link = %q, %v, want %q", got, err, target)
			}
			if got := h.read(".aliasrc"); got != "# from the setup\n" {
				t.Fatalf("replacement = %q", got)
			}
			if got := h.read("hand-managed"); got != "# mine\n" {
				t.Fatalf("the link's old target file changed to %q", got)
			}
			if err := os.Rename(copy, h.path(".aliasrc")); err != nil {
				t.Fatal(err)
			}
			if got, err := os.Readlink(h.path(".aliasrc")); err != nil || got != target {
				t.Fatalf("restored link = %q, %v, want %q", got, err, target)
			}
		})
	}
}

func TestUndoRefusesWhatItCannotReverse(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)

	if _, err := h.Undo(ctx); !errors.Is(err, lodge.ErrCannotUndo) {
		t.Fatalf("Undo on a new setup: %v, want ErrCannotUndo", err)
	}

	if _, err := h.Install(ctx, "bat", lodge.InstallOptions{}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	h.appendTo(".bashrc", "alias gs='git status'\n")
	if _, err := h.Save(ctx); err != nil {
		t.Fatalf("Save: %v", err)
	}
	head := h.head()
	if _, err := h.Undo(ctx); !errors.Is(err, lodge.ErrCannotUndo) {
		t.Fatalf("Undo after Save: %v, want ErrCannotUndo", err)
	}
	if h.head() != head || !strings.Contains(h.read(".bashrc"), "alias gs=") {
		t.Fatal("the refused Undo changed the repo or the saved file")
	}

	// chezmoi ignores a file in the repo whose name starts with a dot.
	h.write(".local/share/chezmoi/.notes.md", "my notes\n")
	h.git("add", ".notes.md")
	h.git("commit", "--quiet", "-m", "Add my notes")
	_, err := h.Undo(ctx)
	if !errors.Is(err, lodge.ErrCannotUndo) || !strings.Contains(err.Error(), "Add my notes") {
		t.Fatalf("Undo after a commit by hand: %v, want ErrCannotUndo that names the commit", err)
	}
	h.mustBeClean()
}

func TestUndoTwiceBringsTheToolBack(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	if _, err := h.Install(ctx, "bat", lodge.InstallOptions{}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	for _, step := range []struct {
		subject string
		hasBat  bool
	}{
		{"Undo: Install bat", false},
		{"Redo: Install bat", true},
		{"Undo: Install bat", false},
	} {
		res, err := h.Undo(ctx)
		if err != nil {
			t.Fatalf("Undo: %v", err)
		}
		if res.Subject != step.subject {
			t.Fatalf("Undo made the commit %q, want %q", res.Subject, step.subject)
		}
		if got := strings.Contains(h.read(".config/lodge/Brewfile"), `brew "bat"`); got != step.hasBat {
			t.Fatalf("after %q the Brewfile lists bat: %v, want %v", step.subject, got, step.hasBat)
		}
		h.mustBeClean()
	}
}

func TestRemoveTakesAToolOutOfTheSetup(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat", "zoxide")

	res, err := h.Remove(ctx, "zoxide")
	if err != nil || res.Subject != "Remove zoxide" {
		t.Fatalf("Remove: %+v, %v", res, err)
	}
	mustNotContain(t, "the Brewfile", h.read(".config/lodge/Brewfile"), "zoxide")
	mustNotContain(t, "shell.bash", h.read(".config/lodge/shell.bash"), "zoxide init")
	h.mustBeClean()

	head := h.head()
	if _, err := h.Remove(ctx, "zoxide"); !errors.Is(err, lodge.ErrNoChange) {
		t.Fatalf("Remove of a tool that is not in the setup: %v, want ErrNoChange", err)
	}
	if _, err := h.Install(ctx, "bat", lodge.InstallOptions{}); !errors.Is(err, lodge.ErrNoChange) {
		t.Fatalf("Install of a tool that is in the setup: %v, want ErrNoChange", err)
	}
	if _, err := h.Install(ctx, "no-such-tool", lodge.InstallOptions{}); err == nil || errors.Is(err, lodge.ErrNoChange) {
		t.Fatalf("Install of a tool that is not in the catalog: %v, want an error that names the catalog", err)
	}
	if h.head() != head || h.git("status", "--porcelain") != "" {
		t.Fatal("a refused change left something in the setup repo")
	}
}

func TestAChangeStopsWhenTheRepoHasUncommittedChanges(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	head := h.head()
	h.write(".local/share/chezmoi/dot_vimrc", "set number\n")

	_, err := h.Install(ctx, "bat", lodge.InstallOptions{})
	if err == nil || !strings.Contains(err.Error(), "dot_vimrc") {
		t.Fatalf("Install: %v, want an error that names dot_vimrc", err)
	}
	if h.head() != head || h.read(".local/share/chezmoi/dot_vimrc") != "set number\n" {
		t.Fatal("Install committed or changed the half-finished work")
	}
	st, err := h.Status(ctx)
	if err != nil || !slices.Equal(st.Uncommitted, []string{"dot_vimrc"}) {
		t.Fatalf("Status = %+v (%v), want dot_vimrc under Uncommitted", st, err)
	}
}

func TestASecondLodgeIsRefusedWhileOneChangesTheSetup(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	unlock, err := h.LockForTest()
	if err != nil {
		t.Fatalf("lock: %v", err)
	}

	other := h.client()
	head := h.head()
	for name, change := range map[string]func() (*lodge.Result, error){
		"Install": func() (*lodge.Result, error) { return other.Install(ctx, "bat", lodge.InstallOptions{}) },
		"Save":    func() (*lodge.Result, error) { return other.Save(ctx) },
		"Undo":    func() (*lodge.Result, error) { return other.Undo(ctx) },
		"Apply":   func() (*lodge.Result, error) { return other.Apply(ctx) },
		"Setup":   func() (*lodge.Result, error) { return other.Setup(ctx, lodge.SetupOptions{}) },
	} {
		if _, err := change(); !errors.Is(err, lodge.ErrLocked) {
			t.Errorf("%s while the setup is locked: %v, want ErrLocked", name, err)
		}
	}
	if h.head() != head {
		t.Fatal("a refused change reached the setup repo")
	}
	if _, err := other.Status(ctx); err != nil {
		t.Fatalf("Status while the setup is locked: %v", err)
	}

	unlock()
	if _, err := other.Install(ctx, "bat", lodge.InstallOptions{}); err != nil {
		t.Fatalf("Install after the lock was released: %v", err)
	}
}

func TestSetupRefusesARepoThatLodgeDidNotCreate(t *testing.T) {
	ctx := t.Context()

	// A chezmoi repo that is already on this computer.
	h := newHome(t)
	h.write(".local/share/chezmoi/dot_vimrc", "set number\n")
	if _, err := h.Setup(ctx, lodge.SetupOptions{}); err == nil || !strings.Contains(err.Error(), "did not create") {
		t.Fatalf("Setup over a chezmoi repo: %v, want a refusal", err)
	}
	if h.exists(".bashrc") || h.exists(".config") || h.exists(".local/share/chezmoi/.git") {
		t.Fatal("the refused Setup wrote to the home")
	}

	// A repo from somewhere else that has no .lodge.toml.
	other := newHome(t)
	other.write("repo/dot_vimrc", "set number\n")
	repo := other.path("repo")
	for _, args := range [][]string{{"init", "--quiet"}, {"add", "-A"},
		{"-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "--quiet", "-m", "Mine"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	h = newHome(t)
	if _, err := h.Setup(ctx, lodge.SetupOptions{From: repo}); err == nil || !strings.Contains(err.Error(), ".lodge.toml") {
		t.Fatalf("Setup from a repo without .lodge.toml: %v, want a refusal", err)
	}
	if h.exists(".local/share/chezmoi") || h.exists(".bashrc") {
		t.Fatal("the refused Setup left the clone or wrote to the home")
	}
	if _, err := h.Status(ctx); !errors.Is(err, lodge.ErrNoSetup) {
		t.Fatalf("Status without a setup: %v, want ErrNoSetup", err)
	}
}

func TestStatusNamesAFileThatNoLongerLoadsLodge(t *testing.T) {
	h := setUp(t)
	h.write(".bashrc", "# rewritten without Lodge's line\n")
	st, err := h.Status(t.Context())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !slices.Equal(st.NotLoaded, []string{".bashrc"}) || !slices.Equal(st.Unsaved, []string{".bashrc"}) {
		t.Fatalf("Status = %+v, want .bashrc under NotLoaded and Unsaved", *st)
	}
}

func TestStatusNamesAStartupFileLinkedToDevNull(t *testing.T) {
	for _, rel := range []string{".bashrc", ".gitconfig"} {
		t.Run(rel, func(t *testing.T) {
			h := setUp(t)
			h.remove(rel)
			if err := os.Symlink("/dev/null", h.path(rel)); err != nil {
				t.Fatal(err)
			}
			before := fullHome(t, h.dir, nil)
			for _, c := range []*lodge.Client{h.dry(), h.Client} {
				st, err := c.Status(t.Context())
				if err != nil || st.Clean() || !slices.Equal(st.NotLoaded, []string{rel}) {
					t.Errorf("Status: %+v, %v, want only %s under NotLoaded", st, err, rel)
				}
				if fullHome(t, h.dir, nil) != before {
					t.Fatal("Status changed the home or setup repo")
				}
			}
		})
	}
}

func TestStatusNamesACommentedOutBashEntry(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	commented := " \t# " + lodge.Entry(".bashrc")
	h.write(".bashrc", commented)
	before := fullHome(t, h.dir, nil)
	for _, c := range []*lodge.Client{h.dry(), h.Client} {
		st, err := c.Status(ctx)
		if err != nil || st.Clean() || !slices.Equal(st.NotLoaded, []string{".bashrc"}) {
			t.Errorf("Status: %+v, %v, want only .bashrc under NotLoaded", st, err)
		}
	}
	if fullHome(t, h.dir, nil) != before {
		t.Fatal("Status changed the home or the setup repo")
	}
	for _, saved := range []bool{false, true} {
		if saved {
			if _, err := h.Save(ctx); err != nil {
				t.Fatalf("Save the comment: %v", err)
			}
			if st, err := h.Status(ctx); err != nil || st.Clean() || len(st.Unsaved) != 0 || !slices.Equal(st.NotLoaded, []string{".bashrc"}) {
				t.Fatalf("Status after Save: %+v, %v, want only .bashrc under NotLoaded and no unsaved edits", st, err)
			}
		}
		for _, c := range []*lodge.Client{h.dry(), h.Client} {
			res, err := c.Apply(ctx)
			if err != nil || !slices.Equal(res.NotLoaded, []string{".bashrc"}) {
				t.Fatalf("Apply: %+v, %v, want .bashrc still inactive", res, err)
			}
		}
		if got := h.read(".bashrc"); got != commented {
			t.Fatalf("Apply changed .bashrc to %q", got)
		}
	}
	h.appendTo(".bashrc", lodge.Entry(".bashrc"))
	if st, err := h.Status(ctx); err != nil || len(st.NotLoaded) != 0 {
		t.Fatalf("Status with a second, active entry: %+v, %v", st, err)
	}
}

func TestAFailedInstallLeavesAChangeThatApplyFinishes(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)

	res, err := h.client("LODGE_TEST_FAIL=1").Install(ctx, "bat", lodge.InstallOptions{})
	var failed *lodge.CommandError
	if !errors.As(err, &failed) || !strings.Contains(err.Error(), "stand-in failure") {
		t.Fatalf("Install with a failing Homebrew: %v, want the installer's error", err)
	}
	if res == nil || res.Commit == "" || res.Commit != h.head() {
		t.Fatalf("Install returned %+v, want the commit it made", res)
	}
	mustContain(t, "the Brewfile", h.read(".config/lodge/Brewfile"), `brew "bat"`)
	st, err := h.Status(ctx)
	if err != nil || !slices.Equal(st.Pending, []string{lodge.InstallScript}) {
		t.Fatalf("Status = %+v (%v), want only the install script pending", st, err)
	}
	h.installs()

	if _, err := h.Apply(ctx); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	mustContain(t, "the install record", h.installs(), `brew "bat"`)
	h.mustBeClean()
}

func TestDeletedFilesComeBack(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)

	// Lodge's own file: Apply writes it again without a question.
	h.remove(".config/lodge/gitconfig")
	st, err := h.Status(ctx)
	if err != nil || !slices.Equal(st.Pending, []string{".config/lodge/gitconfig"}) {
		t.Fatalf("Status = %+v (%v), want Lodge's gitconfig pending", st, err)
	}
	if _, err := h.Apply(ctx); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	h.mustBeClean()

	// The person's own file: Apply leaves it, Setup with ReplaceExisting
	// brings it back.
	h.remove(".gitconfig")
	res, err := h.Apply(ctx)
	if err != nil || !slices.Equal(res.Missing, []string{".gitconfig"}) || h.exists(".gitconfig") {
		t.Fatalf("Apply: %+v, %v; want .gitconfig reported missing and left alone", res, err)
	}
	if _, err := h.Setup(ctx, lodge.SetupOptions{ReplaceExisting: true}); err != nil {
		t.Fatalf("Setup with ReplaceExisting: %v", err)
	}
	h.mustBeClean()
}

// TestYourOwnLinesWinOverLodges starts a real interactive Bash in the
// home: Lodge's file loads first, so a later line of the person's own
// replaces what a tool set up.
func TestYourOwnLinesWinOverLodges(t *testing.T) {
	ctx := t.Context()
	h := newHome(t)
	bin := strings.TrimSuffix(strings.TrimPrefix(h.env[0], "PATH="), ":/usr/bin:/bin")
	standIn := "#!/bin/sh\necho \"alias z='echo from-lodge'; alias zi='echo from-lodge'\"\n"
	if err := os.WriteFile(bin+"/zoxide", []byte(standIn), 0o755); err != nil {
		t.Fatal(err)
	}
	h.write(".bashrc", "alias z='echo mine'\n")
	if _, err := h.Setup(ctx, lodge.SetupOptions{Tools: []string{"zoxide"}}); err != nil {
		t.Fatalf("Setup: %v", err)
	}

	bash := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(ctx, "bash", args...)
		cmd.Env = append(h.env[:len(h.env):len(h.env)], "HOME="+h.dir)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("bash %v: %v", args, err)
		}
		return string(out)
	}
	got := bash("--rcfile", h.path(".bashrc"), "-i", "-c", "alias z zi")
	if want := "alias z='echo mine'\nalias zi='echo from-lodge'\n"; got != want {
		t.Fatalf("an interactive shell has %q, want %q", got, want)
	}
	// A shell that is not interactive gets nothing from Lodge.
	got = bash("-c", ". ~/.bashrc; alias zi 2>/dev/null; echo done")
	if got != "done\n" {
		t.Fatalf("a shell that is not interactive has %q, want only \"done\"", got)
	}
}
