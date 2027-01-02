package window

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

// subjectsShown returns the subjects of the changes that the snapshot
// holds, the newest first.
func (p *person) subjectsShown() []string {
	var out []string
	if h := p.m.snap.History; h != nil {
		for _, ch := range h.Changes {
			out = append(out, ch.Subject)
		}
	}
	return out
}

// TestHistoryListsTheChanges opens the page after an install and a sync
// that nobody sent yet.
func TestHistoryListsTheChanges(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	ctx := context.Background()
	if _, err := p.client(false).Sync(ctx, lodge.SyncOptions{To: emptyRepo(t)}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.client(false).Install(ctx, "fzf", lodge.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	p.look()
	tt := p.window()
	p.open(tt, "history")
	hasAll(t, tt, "Install fzf", "Start the setup", "Newest", "Not sent", "Undo the newest change")
	if got := p.subjectsShown(); !slices.Equal(got, []string{"Install fzf", "Start the setup"}) {
		t.Errorf("the page has the changes %q", got)
	}
	// One change is not sent: the install. The start of the setup is.
	pills := 0
	for _, text := range tt.Texts() {
		if text == "Not sent" {
			pills++
		}
	}
	if pills != 1 {
		t.Errorf("%d changes are marked as not sent, want 1", pills)
	}
	hasNone(t, tt, "Not made by Lodge", "Lodge does not undo this")
}

// TestUndoReversesTheNewestChange presses Undo twice: the tool goes and
// comes back, as with `lodge undo`.
func TestUndoReversesTheNewestChange(t *testing.T) {
	p, q := newPerson(t), newPerson(t)
	ctx := context.Background()
	for _, x := range []*person{p, q} {
		x.setup("bat")
		if _, err := x.client(false).Install(ctx, "fzf", lodge.InstallOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	p.look()
	tt := p.window()
	p.open(tt, "history")
	click(t, tt, "Undo the newest change")
	p.done(tt)
	hasAll(t, tt, "Reversed the newest change.", "Undo: Install fzf")
	if _, ok := p.tool("fzf"); ok {
		t.Fatal("the setup still has fzf after the undo")
	}
	if _, err := q.client(false).Undo(ctx); err != nil {
		t.Fatal(err)
	}
	sameSetup(t, p, q)

	click(t, tt, "Undo the newest change")
	p.done(tt)
	hasAll(t, tt, "Redo: Install fzf")
	if _, ok := p.tool("fzf"); !ok {
		t.Fatal("the second undo did not bring fzf back")
	}
}

func TestUndoRefusesANewerChangeThanHistoryShows(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	ctx := t.Context()
	if _, err := p.client(false).Install(ctx, "fzf", lodge.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	p.look()
	tt := p.window()
	p.open(tt, "history")
	hasAll(t, tt, "Install fzf", "Undo the newest change")
	if _, err := p.client(false).Install(ctx, "ripgrep", lodge.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	hasNone(t, tt, "Install ripgrep")
	before := p.snapshot()
	click(t, tt, "Undo the newest change")
	p.done(tt)
	hasAll(t, tt, "The newest change is different now; Lodge did not undo it.", "Install ripgrep")
	if after := p.snapshot(); after != before {
		t.Fatalf("stale undo changed the home:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	click(t, tt, "Undo the newest change")
	p.done(tt)
	hasAll(t, tt, "Undo: Install ripgrep")
}

// TestHistorySaysWhyThereIsNoUndo shows the page for a newest change that
// Undo does not reverse: the button is not there, and the page says why.
func TestHistorySaysWhyThereIsNoUndo(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	p.look()
	tt := p.window()
	p.open(tt, "history")
	hasAll(t, tt, "Lodge does not undo this: the setup has no change yet.")
	if _, ok := tt.Find("Undo the newest change"); ok {
		t.Error("the page offers to undo the start of the setup")
	}

	p.write(".bashrc", p.read(".bashrc")+"\nalias ll='ls -l'\n")
	if _, err := p.client(false).Save(context.Background()); err != nil {
		t.Fatal(err)
	}
	p.look()
	tt.Frame()
	hasAll(t, tt, "Lodge does not undo this: the last change saved your own edits")
	if _, ok := tt.Find("Undo the newest change"); ok {
		t.Error("the page offers to undo a save")
	}
}

// TestHistoryShowsTheOlderChangesOnRequest makes more changes than the
// page asks for at first.
func TestHistoryShowsTheOlderChangesOnRequest(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	ctx := context.Background()
	for _, tool := range []string{"fzf", "ripgrep", "fd"} {
		if _, err := p.client(false).Install(ctx, tool, lodge.InstallOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	p.m.changes = 2
	p.look()
	tt := p.window()
	p.open(tt, "history")
	if got := p.subjectsShown(); len(got) != 2 {
		t.Fatalf("the page has %q, want the 2 newest changes", got)
	}
	hasNone(t, tt, "Start the setup")
	click(t, tt, "Show the older changes")
	p.done(tt)
	hasAll(t, tt, "Start the setup", "Install fzf")
	if _, ok := tt.Find("Show the older changes"); ok {
		t.Error("the button is still there when every change shows")
	}
	if got := p.subjectsShown(); len(got) != 4 {
		t.Fatalf("the page has %q, want all 4 changes", got)
	}
}

// TestHistoryNamesACommitMadeByHand commits in the setup repo without
// Lodge.
func TestHistoryNamesACommitMadeByHand(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	repo := filepath.Join(p.home, ".local/share/chezmoi")
	// chezmoi ignores a file in the repo whose name starts with a dot.
	if err := os.WriteFile(filepath.Join(repo, ".notes.md"), []byte("my notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "add", ".notes.md")
	gitIn(t, repo, "-c", "user.name=Your Name", "-c", "user.email=you@example.com", "commit", "--quiet", "-m", "Add my notes")
	p.look()
	tt := p.window()
	p.open(tt, "history")
	hasAll(t, tt, "Add my notes", "Not made by Lodge", "Lodge does not undo this: Lodge did not make the last commit in your setup repo")
}

// TestADryRunOfHistoryChangesNothing presses Undo in a window that was
// started with --dry-run.
func TestADryRunOfHistoryChangesNothing(t *testing.T) {
	p := newPersonWith(t, Options{DryRun: true})
	p.setup("bat")
	if _, err := p.client(false).Install(context.Background(), "fzf", lodge.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	p.look()
	tt := p.window()
	p.open(tt, "history")
	before := p.snapshot()
	click(t, tt, "Undo the newest change")
	p.done(tt)
	if o := p.m.outcome; o == nil || o.Failed || !strings.HasPrefix(o.Headline, "Dry run: nothing was changed.") {
		t.Errorf("the outcome is %+v, want a dry run", o)
	}
	if after := p.snapshot(); after != before {
		t.Errorf("a dry run changed the home:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if _, ok := p.tool("fzf"); !ok {
		t.Error("the dry run of an undo took fzf out of the setup")
	}
}
