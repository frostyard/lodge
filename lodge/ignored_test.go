package lodge_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

func checked(t *testing.T) func(*lodge.Result, error) {
	return func(res *lodge.Result, err error) {
		t.Helper()
		mustDo(t, res, err)
	}
}

const backupContents = "a person's backup\n"

func (h *home) ignore(pattern string) {
	h.t.Helper()
	h.repoWrite(".git/info/exclude", pattern+"\n")
}

func (h *home) refusesIgnored(path string, change func(*lodge.Client) (*lodge.Result, error)) {
	h.t.Helper()
	before, refs := h.everything(), h.refs()
	for _, c := range []*lodge.Client{h.dry(), h.Client} {
		if _, err := change(c); err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "move it out of the setup repo and try again") {
			h.t.Errorf("change with %q in the way: %v, want refusal and advice", path, err)
		}
		if h.everything() != before || h.refs() != refs || h.repoRead(path) != backupContents {
			h.t.Fatal("the refused change changed the home or repo")
		}
	}
}

func (h *home) moveIgnored(path string) {
	h.t.Helper()
	if err := os.Rename(filepath.Join(h.source, path), h.path("moved-backup")); err != nil {
		h.t.Fatal(err)
	}
}

func TestApplyLeavesAnIgnoredBackupInTheRepo(t *testing.T) {
	h := setUp(t)
	h.ignore("*.bak")
	path := repoLodgeDir + "/shell.bash.bak"
	h.repoWrite(path, backupContents)
	h.repoWrite("notes.bak", backupContents)
	h.refusesIgnored(path, func(c *lodge.Client) (*lodge.Result, error) { return c.Apply(t.Context()) })
	h.moveIgnored(path)
	checked(t)(h.Apply(t.Context()))
	if h.repoRead("notes.bak") != backupContents || h.read("moved-backup") != backupContents {
		t.Fatal("apply lost a backup after moving the one in its way")
	}
	h.mustBeClean()
}

func TestSyncLeavesAnIgnoredFileInTheRepo(t *testing.T) {
	for _, diverged := range []bool{false, true} {
		name := "fast-forward"
		if diverged {
			name = "merge"
		}
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			a, b, remote := twoComputers(t)
			const file = ".new-config"
			a.write(file, "kept on the other computer\n")
			checked(t)(a.AddFile(ctx, file))
			path := a.git("diff", "--name-only", "HEAD^", "HEAD")
			a.mustSync()
			if diverged {
				checked(t)(b.Install(ctx, "bat", lodge.InstallOptions{}))
			}
			b.ignore("/" + path)
			b.repoWrite(path, backupContents)
			before := gitIn(t, remote, "show-ref")
			b.refusesIgnored(path, func(c *lodge.Client) (*lodge.Result, error) { return c.Sync(ctx, lodge.SyncOptions{}) })
			if gitIn(t, remote, "show-ref") != before {
				t.Fatal("the refused sync changed the remote")
			}
			b.moveIgnored(path)
			b.mustSync()
			if b.read(file) != a.read(file) || b.read("moved-backup") != backupContents {
				t.Fatal("sync did not receive the file safely after the move")
			}
		})
	}
}

func TestSyncWithAnIgnoredFileStillRecognizesUnrelatedHistory(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	other := setUp(t, "bat")
	remote := emptyRepo(t)
	checked(t)(other.Sync(ctx, lodge.SyncOptions{To: remote}))

	const path = ".notes.swp"
	h.ignore("/" + path)
	h.repoWrite(path, backupContents)
	before, refs := h.everything(), h.refs()
	there := gitIn(t, remote, "show-ref")
	opts := lodge.SyncOptions{To: remote}
	res, err := h.dry().Sync(ctx, opts)
	if err != nil || res == nil || !res.DryRun || res.Sync == nil || !res.Sync.Behind {
		t.Errorf("dry run of Sync to an unrelated repo: %+v, %v", res, err)
	}
	if _, err := h.Sync(ctx, opts); err == nil || err.Error() != "the repo at "+remote+" holds something other than this setup" {
		t.Errorf("Sync to an unrelated repo: %v, want the unrelated setup refusal", err)
	}
	if h.everything() != before || h.refs() != refs || h.repoRead(path) != backupContents || gitIn(t, remote, "show-ref") != there {
		t.Fatal("Sync to an unrelated repo changed a home, ignored file or ref")
	}
}

func TestUndoLeavesAnIgnoredFileInTheRepo(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	const file = ".new-config"
	h.write(file, "the kept file\n")
	checked(t)(h.AddFile(ctx, file))
	path := h.git("diff", "--name-only", "HEAD^", "HEAD")
	checked(t)(h.RemoveFile(ctx, file))
	h.remove(file)
	h.ignore("/" + path)
	h.repoWrite(path, backupContents)
	h.refusesIgnored(path, func(c *lodge.Client) (*lodge.Result, error) { return c.Undo(ctx) })
	h.moveIgnored(path)
	checked(t)(h.Undo(ctx))
	if h.repoRead(path) != h.read(file) || h.read("moved-backup") != backupContents {
		t.Fatal("undo did not restore the repo file safely after the move")
	}
}

func TestChoiceChangesAndSetupLeaveAnIgnoredBackupInTheRepo(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat")
	path := repoLodgeDir + "/shell.bash.bak"
	h.ignore("*.bak")
	h.repoWrite(path, backupContents)
	for name, change := range map[string]func(*lodge.Client) (*lodge.Result, error){
		"setup": func(c *lodge.Client) (*lodge.Result, error) {
			return c.Setup(ctx, lodge.SetupOptions{ReplaceExisting: true})
		},
		"install": func(c *lodge.Client) (*lodge.Result, error) { return c.Install(ctx, "jq", lodge.InstallOptions{}) },
		"remove":  func(c *lodge.Client) (*lodge.Result, error) { return c.Remove(ctx, "bat") },
		"git": func(c *lodge.Client) (*lodge.Result, error) {
			return c.SetGit(ctx, lodge.GitOptions{Name: new("Your Name")})
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := *h
			h.t = t
			h.refusesIgnored(path, change)
		})
	}
}

func TestAddLeavesAnIgnoredRemoveEntryInTheRepo(t *testing.T) {
	for _, target := range []string{".new-config", ".new-config/file"} {
		t.Run(target, func(t *testing.T) {
			ctx := t.Context()
			h := setUp(t)
			const path = "remove_dot_new-config"
			h.ignore("/" + path + "\n/.notes.bak")
			h.repoWrite(path, backupContents)
			h.repoWrite(".notes.bak", backupContents)
			h.write(target, "the file to keep\n")
			h.refusesIgnored(path, func(c *lodge.Client) (*lodge.Result, error) { return c.AddFile(ctx, target) })
			h.moveIgnored(path)
			checked(t)(h.AddFile(ctx, target))
			if h.repoRead(".notes.bak") != backupContents || h.read("moved-backup") != backupContents {
				t.Fatal("add lost a backup after moving the entry in its way")
			}
		})
	}
}

func TestSaveAndRemoveLeaveAnIgnoredSourceCopyInTheRepo(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	const path, target = "dot_new-config", ".new-config"
	h.write(".another-config", "the saved file\n")
	checked(t)(h.AddFile(ctx, ".another-config"))
	h.write(".another-config", "an edit to a tracked file\n")
	h.ignore("/" + path)
	h.repoWrite(path, backupContents)
	checked(t)(h.Apply(ctx))
	h.write(target, "a different file\n")
	for _, change := range []func(*lodge.Client) (*lodge.Result, error){
		func(c *lodge.Client) (*lodge.Result, error) { return c.Save(ctx) },
		func(c *lodge.Client) (*lodge.Result, error) { return c.RemoveFile(ctx, target) },
	} {
		h.refusesIgnored(path, change)
	}
}
