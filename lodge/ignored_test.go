package lodge_test

import (
	"errors"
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
			b.ignore("/" + path + "\n*.bak")
			b.repoWrite(path, backupContents)
			b.repoWrite(".notes.bak", backupContents)
			before := gitIn(t, remote, "show-ref")
			sync := func(c *lodge.Client) (*lodge.Result, error) { return c.Sync(ctx, lodge.SyncOptions{}) }
			b.refusesIgnored(path, sync)
			if gitIn(t, remote, "show-ref") != before {
				t.Fatal("the refused sync changed the remote")
			}
			b.moveIgnored(path)
			const backup = repoLodgeDir + "/shell.bash.bak"
			b.repoWrite(backup, backupContents)
			if diverged {
				b.refusesIgnored(backup, sync)
				if err := os.Remove(filepath.Join(b.source, backup)); err != nil {
					t.Fatal(err)
				}
			} else {
				checked(t)(sync(b.dry()))
			}
			b.mustSync()
			if !diverged && b.repoRead(backup) != backupContents {
				t.Fatal("a fast-forward lost an ignored file it did not replace")
			}
			if b.read(file) != a.read(file) || b.read("moved-backup") != backupContents || b.repoRead(".notes.bak") != backupContents {
				t.Fatal("sync did not receive the file and keep the backups")
			}
		})
	}
}

func TestSyncReceivesIntoAShallowClone(t *testing.T) {
	ctx := t.Context()
	a := setUp(t)
	checked(t)(a.Install(ctx, "jq", lodge.InstallOptions{}))
	remote := emptyRepo(t)
	checked(t)(a.Sync(ctx, lodge.SyncOptions{To: remote}))
	b := newHome(t)
	checked(t)(b.Setup(ctx, lodge.SetupOptions{From: remote}))
	if err := os.RemoveAll(b.source); err != nil {
		t.Fatal(err)
	}
	gitIn(t, b.dir, "clone", "--quiet", "--depth=1", "file://"+remote, b.source)
	if got := b.git("rev-parse", "--is-shallow-repository"); got != "true" {
		t.Fatalf("the receiving setup is not shallow: %q", got)
	}

	const file = ".new-config"
	a.write(file, "kept after the shallow clone\n")
	checked(t)(a.AddFile(ctx, file))
	path := a.git("diff", "--name-only", "HEAD^", "HEAD")
	a.mustSync()
	before, refs := b.everything(), b.refs()
	res, err := b.dry().Sync(ctx, lodge.SyncOptions{})
	if err != nil || !res.DryRun || !res.Sync.Behind {
		t.Fatalf("dry run of Sync into a shallow clone: %+v, %v", res, err)
	}
	if b.everything() != before || b.refs() != refs {
		t.Fatal("the dry run changed the shallow clone or home")
	}
	b.ignore("/" + path)
	b.repoWrite(path, backupContents)
	b.refusesIgnored(path, func(c *lodge.Client) (*lodge.Result, error) { return c.Sync(ctx, lodge.SyncOptions{}) })
	b.moveIgnored(path)
	b.mustSync()
	if b.read(file) != a.read(file) {
		t.Fatal("Sync did not apply the change to the home of the shallow clone")
	}
}

func TestTrackedGeneratedFilesThatMatchIgnoreRulesDoNotBlockChanges(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "starship")
	h.write(".config/git/ignore", "Brewfile\nlodge.toml\n*.conf\nstarship.toml\n")
	for _, change := range []func(*lodge.Client) (*lodge.Result, error){
		func(c *lodge.Client) (*lodge.Result, error) { return c.Install(ctx, "jq", lodge.InstallOptions{}) },
		func(c *lodge.Client) (*lodge.Result, error) { return c.Undo(ctx) },
	} {
		before := h.everything()
		checked(t)(change(h.dry()))
		if h.everything() != before {
			t.Fatal("the dry run with ignored generated files changed something")
		}
		checked(t)(change(h.Client))
	}
	if !h.exists(".config/lodge/starship.toml") || strings.Contains(h.read(".config/lodge/Brewfile"), `brew "jq"`) {
		t.Fatal("Undo did not restore Lodge's generated files from before installing jq")
	}
	path := repoLodgeDir + "/starship.toml"
	h.repoWrite(path, "# outdated starship settings\n")
	h.git("commit", "-am", "Record outdated settings")
	before := h.everything()
	checked(t)(h.dry().Apply(ctx))
	if h.everything() != before {
		t.Fatal("the dry run refreshed an ignored generated file")
	}
	checked(t)(h.Apply(ctx))
	if strings.Contains(h.repoRead(path), "outdated starship settings") || h.repoRead(path) != h.read(".config/lodge/starship.toml") {
		t.Fatal("Apply did not refresh the ignored starship settings")
	}
}

func requireIgnoredWrite(t *testing.T, res *lodge.Result, err error, paths ...string) {
	t.Helper()
	var ignored *lodge.IgnoredWriteError
	if !errors.As(err, &ignored) || !strings.Contains(err.Error(), "adjust your Git ignore rules") {
		t.Fatalf("change: %+v, %v; want a Git ignore refusal with advice", res, err)
	}
	if res != nil && (res.Commit != "" || res.Created || res.File != nil || len(res.Saved) > 0) {
		t.Fatalf("refused change reported success: %+v", res)
	}
	for _, path := range paths {
		if !strings.Contains(err.Error(), path) {
			t.Errorf("refusal did not name %q: %v", path, err)
		}
	}
}

func TestKeepChecksGitIgnoreBeforeWritingTheSourceCopy(t *testing.T) {
	for _, kind := range []string{"global", "repo"} {
		t.Run(kind, func(t *testing.T) {
			h := setUp(t)
			if kind == "repo" {
				// These settings are for a person's diff, not Lodge's source check.
				h.write(".config/chezmoi/chezmoi.toml", `[diff]
reverse = true
exclude = ["files"]
[[textConv]]
pattern = "**"
command = "/bin/false"
`)
			}
			setIgnore := func(pattern string) {
				if kind == "global" {
					h.write(".config/git/ignore", pattern)
				} else {
					h.repoWrite(".gitignore", pattern)
					h.git("add", "--", ".gitignore")
					h.git("commit", "-m", "Change ignore rules")
				}
			}
			const target = "settings dir/.prefs.local"
			setIgnore("*.local\n")
			h.write(target, "settings\n")
			before := h.everything()
			for _, c := range []*lodge.Client{h.dry(), h.Client} {
				res, err := c.AddFile(t.Context(), target)
				requireIgnoredWrite(t, res, err, "dot_prefs.local")
				if h.everything() != before {
					t.Fatal("refused Keep changed the home or source")
				}
			}
			setIgnore("*.local\n!*dot_prefs.local\n")
			checked(t)(h.AddFile(t.Context(), target))
			path := h.git("diff", "--name-only", "HEAD^", "HEAD")
			if got := h.git("show", "HEAD:"+path); got != "settings" {
				t.Fatalf("Keep committed %q, want settings", got)
			}
		})
	}
}

func TestSaveChecksGitIgnoreWhenTheSourceNameChanges(t *testing.T) {
	h := setUp(t)
	const target = ".prefs.local"
	h.write(target, "settings\n")
	checked(t)(h.AddFile(t.Context(), target))
	// Saving empty contents gives the source file an empty_ prefix.
	h.ignore("*empty_dot_prefs.local")
	h.write(target, "")
	before := h.everything()
	for _, c := range []*lodge.Client{h.dry(), h.Client} {
		res, err := c.Save(t.Context())
		requireIgnoredWrite(t, res, err, "empty_dot_prefs.local")
		if h.everything() != before {
			t.Fatal("refused Save changed the home or source")
		}
	}
	h.ignore("*.local\n!*empty_dot_prefs.local")
	checked(t)(h.Save(t.Context()))
	if got := h.git("ls-tree", "-r", "--name-only", "HEAD"); !strings.Contains(got, "empty_dot_prefs.local") {
		t.Fatalf("Save did not commit the new source copy: %s", got)
	}
}

func TestSetupChecksGitIgnoreForTheFirstCommit(t *testing.T) {
	h := newHome(t)
	h.write(".bashrc", "# keep this line\n")
	h.write(".config/git/ignore", "*dot_bashrc\nBrewfile\n")
	before := h.everything()
	res, err := h.dry().Setup(t.Context(), lodge.SetupOptions{})
	requireIgnoredWrite(t, res, err, "dot_bashrc", "Brewfile")
	if h.everything() != before {
		t.Fatal("refused preview changed the home")
	}
	res, err = h.Setup(t.Context(), lodge.SetupOptions{})
	requireIgnoredWrite(t, res, err, "dot_bashrc", "Brewfile")
	if h.read(".bashrc") != "# keep this line\n" || h.exists(".gitconfig") || h.exists(".local/share/lodge/backups") || h.exists(".local/share/chezmoi") {
		t.Fatal("refused Setup wrote an entry, backup or source repo")
	}
}

func TestSetupChecksGitIgnoreForStarterBash(t *testing.T) {
	const src = "dot_config/lodge-user/bash/"
	for _, test := range []struct {
		name, pattern string
		paths         []string
	}{
		{"one starter file", "/" + src + "env.bash", []string{src + "env.bash"}},
		{"all Bash files", "*.bash", []string{src + "env.bash", src + "functions.bash", src + "aliases.bash", repoLodgeDir + "/shell.bash"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			h := newHome(t)
			const bashrc = "# keep this line\n"
			const ignoreFile = ".config/git/ignore"
			h.write(".bashrc", bashrc)
			h.write(ignoreFile, test.pattern+"\n")
			opts := lodge.SetupOptions{Starter: true, ReplaceExisting: true}
			before := h.everything()
			res, err := h.dry().Setup(t.Context(), opts)
			requireIgnoredWrite(t, res, err, test.paths...)
			if h.everything() != before {
				t.Fatal("refused preview changed the home")
			}
			res, err = h.Setup(t.Context(), opts)
			requireIgnoredWrite(t, res, err, test.paths...)
			if h.read(".bashrc") != bashrc || h.exists(".gitconfig") || h.exists(starterDir) ||
				h.exists(".local/share/lodge/backups") || h.exists(".local/share/chezmoi") {
				t.Fatal("refused setup wrote a startup file, starter file, backup or source repo")
			}

			rules := test.pattern + "\n"
			for _, path := range test.paths {
				rules += "!/" + path + "\n"
			}
			h.write(ignoreFile, rules)
			checked(t)(h.Setup(t.Context(), opts))
			committed := "\n" + h.git("ls-tree", "-r", "--name-only", "HEAD") + "\n"
			for _, file := range []string{"env.bash", "functions.bash", "aliases.bash"} {
				if !strings.Contains(committed, "\n"+src+file+"\n") || !h.exists(starterDir+"/"+file) {
					t.Errorf("setup did not commit and apply %s after the rule was adjusted", file)
				}
			}
		})
	}
}

func TestSetupFromRepoChecksGitIgnoreBeforeRegenerating(t *testing.T) {
	a := setUp(t)
	path := repoLodgeDir + "/Brewfile"
	a.repoWrite(".gitignore", "Brewfile\n")
	a.git("rm", "--", path)
	a.git("add", "--", ".gitignore")
	a.git("commit", "-m", "Remove the generated file and ignore it")
	b := newHome(t)
	before := b.everything()
	for _, c := range []*lodge.Client{b.dry(), b.Client} {
		res, err := c.Setup(t.Context(), lodge.SetupOptions{From: a.source, ReplaceExisting: true})
		requireIgnoredWrite(t, res, err, path)
		if b.everything() != before {
			t.Fatal("refused import changed the home or installed the clone")
		}
	}
}

func TestInstallChecksGitIgnoreForNewGeneratedFile(t *testing.T) {
	h := setUp(t)
	h.ignore("starship.toml")
	before := h.everything()
	for _, c := range []*lodge.Client{h.dry(), h.Client} {
		res, err := c.Install(t.Context(), "starship", lodge.InstallOptions{})
		requireIgnoredWrite(t, res, err, "starship.toml")
		if h.everything() != before {
			t.Fatal("refused Install changed the home or source")
		}
	}
}

func TestSyncReplacesAnIgnoredGeneratedFile(t *testing.T) {
	ctx := t.Context()
	a, b, _ := twoComputers(t)
	const path = repoLodgeDir + "/starship.toml"
	b.write(".config/git/ignore", "starship.toml\n")
	b.repoWrite(path, "# outdated starship settings\n")
	checked(t)(a.Install(ctx, "starship", lodge.InstallOptions{}))
	a.mustSync()
	before, refs := b.everything(), b.refs()
	checked(t)(b.dry().Sync(ctx, lodge.SyncOptions{}))
	if b.everything() != before || b.refs() != refs {
		t.Fatal("the dry run with an ignored generated file changed something")
	}
	b.mustSync()
	if b.repoRead(path) != a.repoRead(path) || b.read(".config/lodge/starship.toml") != a.read(".config/lodge/starship.toml") {
		t.Fatal("Sync did not replace the ignored generated file")
	}
}

func TestSyncWithAnIgnoredFileStillRecognizesUnrelatedHistory(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	other := setUp(t, "bat")
	const target = ".other-config"
	other.write(target, "a file of the other setup\n")
	checked(t)(other.AddFile(ctx, target))
	collision := other.git("diff", "--name-only", "HEAD^", "HEAD")
	remote := emptyRepo(t)
	checked(t)(other.Sync(ctx, lodge.SyncOptions{To: remote}))

	const path = ".notes.swp"
	h.ignore("/" + path + "\n/" + collision)
	h.repoWrite(path, backupContents)
	h.repoWrite(collision, backupContents)
	checked(t)(h.Apply(ctx))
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
	if h.everything() != before || h.refs() != refs || h.repoRead(path) != backupContents || h.repoRead(collision) != backupContents || gitIn(t, remote, "show-ref") != there {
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
