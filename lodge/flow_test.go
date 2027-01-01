package lodge_test

import (
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

const (
	stockBashrc = "# a stock .bashrc\nalias ll='ls -l'\n"
	entryLine   = "[ ! -r ~/.config/lodge/shell.bash ] || . ~/.config/lodge/shell.bash # Lodge\n"
)

func mustContain(t *testing.T, what, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Fatalf("%s does not hold %q:\n%s", what, want, got)
	}
}

func mustNotContain(t *testing.T, what, got, unwanted string) {
	t.Helper()
	if strings.Contains(got, unwanted) {
		t.Fatalf("%s holds %q:\n%s", what, unwanted, got)
	}
}

// TestSetupChangeSaveUndoAndSecondHome is the Phase 1 outcome of the
// roadmap: create a setup, add a tool, save a hand edit to ~/.bashrc, undo
// a tool, set up a second home from the same repo, and find both homes the
// same with a clean status.
func TestSetupChangeSaveUndoAndSecondHome(t *testing.T) {
	ctx := t.Context()
	a := newHome(t)
	a.write(".bashrc", stockBashrc)
	a.privateConfig()

	// Create the setup.
	res, err := a.Setup(ctx, lodge.SetupOptions{Tools: []string{"node"}})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if !res.Created || res.Commit == "" {
		t.Fatalf("Setup did not report a new setup: %+v", *res)
	}
	if got, want := a.read(".bashrc"), entryLine+stockBashrc; got != want {
		t.Fatalf(".bashrc = %q, want Lodge's line and then the old content %q", got, want)
	}
	if len(res.Backups) != 1 || res.Backups[0].Path != ".bashrc" {
		t.Fatalf("Backups = %+v, want one copy of .bashrc", res.Backups)
	}
	if copied, err := os.ReadFile(res.Backups[0].Copy); err != nil || string(copied) != stockBashrc {
		t.Fatalf("the copy of .bashrc holds %q (%v), want the old content", copied, err)
	}
	mustContain(t, ".gitconfig", a.read(".gitconfig"), "path = ~/.config/lodge/gitconfig")
	if got := a.mode(".config"); got != 0o700 {
		t.Fatalf("~/.config has mode %04o after Setup, want it left at 0700", got)
	}
	installs := a.installs()
	mustContain(t, "the install record", installs, "mise install\n")
	mustContain(t, "the install record", installs, `node = "lts"`)
	mustNotContain(t, "the install record", installs, "brew ")
	mustContain(t, "the session file", a.read(".config/environment.d/lodge.conf"), "/.local/share/mise/shims:")
	a.mustBeClean()

	// Install a tool.
	res, err = a.Install(ctx, "bat", lodge.InstallOptions{})
	if err != nil {
		t.Fatalf("Install bat: %v", err)
	}
	if res.Subject != "Install bat" || a.git("log", "-1", "--format=%s") != "Install bat" {
		t.Fatalf("Install made the commit %q (repo: %q), want \"Install bat\"", res.Subject, a.git("log", "-1", "--format=%s"))
	}
	installs = a.installs()
	mustContain(t, "the install record", installs, "brew bundle --no-upgrade --file="+a.path(".config/lodge/Brewfile")+"\n")
	mustContain(t, "the install record", installs, `brew "bat"`)
	a.mustBeClean()

	// Save a hand edit to ~/.bashrc.
	const handEdit = "alias gs='git status'\n"
	a.appendTo(".bashrc", handEdit)
	st, err := a.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !slices.Equal(st.Unsaved, []string{".bashrc"}) || st.Clean() {
		t.Fatalf("Status after a hand edit = %+v, want .bashrc unsaved", *st)
	}
	res, err = a.Save(ctx)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if res.Subject != "Save your edits to .bashrc" {
		t.Fatalf("Save made the commit %q", res.Subject)
	}
	mustContain(t, "the repo's .bashrc", a.git("show", "HEAD"), "+"+strings.TrimSpace(handEdit))
	a.mustBeClean()

	// Add a second tool, and undo it.
	if _, err := a.Install(ctx, "zoxide", lodge.InstallOptions{}); err != nil {
		t.Fatalf("Install zoxide: %v", err)
	}
	mustContain(t, "shell.bash", a.read(".config/lodge/shell.bash"), "zoxide init bash")
	mustContain(t, "the install record", a.installs(), `brew "zoxide"`)
	if !strings.HasSuffix(a.read(".bashrc"), handEdit) {
		t.Fatalf("Install lost the hand edit to .bashrc:\n%s", a.read(".bashrc"))
	}

	res, err = a.Undo(ctx)
	if err != nil {
		t.Fatalf("Undo: %v", err)
	}
	if res.Subject != "Undo: Install zoxide" {
		t.Fatalf("Undo made the commit %q", res.Subject)
	}
	mustNotContain(t, "shell.bash", a.read(".config/lodge/shell.bash"), "zoxide init")
	mustNotContain(t, "the Brewfile", a.read(".config/lodge/Brewfile"), "zoxide")
	mustContain(t, ".lodge.toml", a.read(".local/share/chezmoi/.lodge.toml"), `tools = ["bat", "node"]`)
	installs = a.installs()
	mustContain(t, "the install record", installs, `brew "bat"`)
	mustNotContain(t, "the install record", installs, "zoxide")
	a.mustBeClean()

	// Set up a second home from the same repo.
	b := newHome(t)
	const otherBashrc = "# the second computer's .bashrc\n"
	b.write(".bashrc", otherBashrc)
	b.privateConfig()

	_, err = b.Setup(ctx, lodge.SetupOptions{From: a.source})
	var conflict *lodge.ConflictError
	if !errors.As(err, &conflict) || !slices.Equal(conflict.Existing, []string{".bashrc"}) {
		t.Fatalf("Setup on a home with its own .bashrc: %v, want a conflict on .bashrc", err)
	}
	if b.read(".bashrc") != otherBashrc || b.exists(".config/lodge") || b.exists(".gitconfig") || b.installs() != "" {
		t.Fatal("Setup changed the home although it reported a conflict")
	}

	res, err = b.Setup(ctx, lodge.SetupOptions{From: a.source, ReplaceExisting: true})
	if err != nil {
		t.Fatalf("Setup with ReplaceExisting: %v", err)
	}
	if len(res.Backups) != 1 || res.Backups[0].Path != ".bashrc" {
		t.Fatalf("Backups = %+v, want one copy of .bashrc", res.Backups)
	}
	if copied, err := os.ReadFile(res.Backups[0].Copy); err != nil || string(copied) != otherBashrc {
		t.Fatalf("the copy of .bashrc holds %q (%v), want the second computer's content", copied, err)
	}
	if got := b.mode(".config"); got != 0o700 {
		t.Fatalf("~/.config has mode %04o after Setup, want it left at 0700", got)
	}
	installs = b.installs()
	mustContain(t, "the second home's install record", installs, `brew "bat"`)
	mustContain(t, "the second home's install record", installs, `node = "lts"`)
	mustNotContain(t, "the second home's install record", installs, "zoxide")

	// Both homes match, with a clean status.
	a.mustBeClean()
	b.mustBeClean()
	treeA, treeB := a.tree(), b.tree()
	for _, rel := range slices.Sorted(maps.Keys(treeA)) {
		if treeB[rel] != treeA[rel] {
			t.Errorf("%s: first home %q, second home %q", rel, treeA[rel], treeB[rel])
		}
	}
	for _, rel := range slices.Sorted(maps.Keys(treeB)) {
		if _, ok := treeA[rel]; !ok {
			t.Errorf("%s: only in the second home (%s)", rel, treeB[rel])
		}
	}
	for _, rel := range []string{".bashrc", ".gitconfig", ".config/lodge/shell.bash", ".config/lodge/gitconfig",
		".config/lodge/Brewfile", ".config/mise/conf.d/lodge.toml", ".config/environment.d/lodge.conf",
		".local/share/chezmoi/.lodge.toml"} {
		if _, ok := treeA[rel]; !ok {
			t.Errorf("%s is not in the first home, so the comparison did not cover it", rel)
		}
	}
}

// TestSetupFromARepoOnAHomeWithoutAConfigFolder is the first login of a new
// account: nothing has created ~/.config yet. chezmoi creates it for its
// own record while it applies, so Lodge creates it first.
func TestSetupFromARepoOnAHomeWithoutAConfigFolder(t *testing.T) {
	ctx := t.Context()
	a := setUp(t, "bat", "node")
	b := newHome(t)
	if b.exists(".config") {
		t.Fatal("the new home has a ~/.config already, so this test checks nothing")
	}
	if _, err := b.Setup(ctx, lodge.SetupOptions{From: a.source}); err != nil {
		t.Fatalf("Setup from a repo on a home without ~/.config: %v", err)
	}
	if mode := b.mode(".config"); mode != 0o700 {
		t.Fatalf("~/.config has mode %04o, want 0700", mode)
	}
	for _, rel := range []string{".config/lodge/Brewfile", ".config/mise/conf.d/lodge.toml", ".config/lodge/shell.bash", ".bashrc", ".gitconfig"} {
		if a.read(rel) != b.read(rel) {
			t.Fatalf("%s differs on the second computer:\n%s\nwant\n%s", rel, b.read(rel), a.read(rel))
		}
	}
	b.mustBeClean()
}
