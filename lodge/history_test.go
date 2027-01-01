package lodge_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

// subjectsOf returns the first line of each change.
func subjectsOf(changes []lodge.PastChange) []string {
	out := make([]string, len(changes))
	for i, ch := range changes {
		out[i] = ch.Subject
	}
	return out
}

// TestHistoryListsTheChangesNewestFirst makes three changes and reads the
// history, whole and in part. The read changes nothing.
func TestHistoryListsTheChangesNewestFirst(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat")
	if _, err := h.Install(ctx, "fzf", lodge.InstallOptions{}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if _, err := h.Remove(ctx, "bat"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	before := h.everything()

	for _, c := range []*lodge.Client{h.Client, h.dry()} {
		hist, err := c.History(ctx, 0)
		if err != nil {
			t.Fatalf("History: %v", err)
		}
		want := []string{"Remove bat", "Install fzf", "Start the setup"}
		if got := subjectsOf(hist.Changes); !slices.Equal(got, want) {
			t.Fatalf("History lists %q, want %q", got, want)
		}
		if hist.More || hist.CannotUndo != "" {
			t.Fatalf("History of all: More %v, CannotUndo %q; want no more, and a removal that Undo reverses", hist.More, hist.CannotUndo)
		}
		if hist.Changes[0].Commit != h.head() {
			t.Fatalf("the newest change is %s, want the head %s", hist.Changes[0].Commit, h.head())
		}
		for i, ch := range hist.Changes {
			if !ch.ByLodge || ch.When.IsZero() {
				t.Fatalf("change %d: %+v, want one of Lodge's with a time", i, ch)
			}
			if i > 0 && ch.When.After(hist.Changes[i-1].When) {
				t.Fatalf("change %d is newer than the one before it", i)
			}
		}
	}

	part, err := h.History(ctx, 2)
	if err != nil {
		t.Fatalf("History of 2: %v", err)
	}
	if got := subjectsOf(part.Changes); !slices.Equal(got, []string{"Remove bat", "Install fzf"}) || !part.More {
		t.Fatalf("History of 2 lists %q, more: %v; want the two newest, and more", got, part.More)
	}
	exact, err := h.History(ctx, 3)
	if err != nil {
		t.Fatalf("History of 3: %v", err)
	}
	if len(exact.Changes) != 3 || exact.More {
		t.Fatalf("History of 3 lists %d changes, more: %v; want all 3 and no more", len(exact.Changes), exact.More)
	}
	if after := h.everything(); after != before {
		t.Fatalf("History changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// TestHistorySaysWhyUndoWouldRefuse compares History's reason with the
// error of Undo, for each kind of newest change.
func TestHistorySaysWhyUndoWouldRefuse(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	agree := func(when, want string) {
		t.Helper()
		hist, err := h.History(ctx, 1)
		if err != nil {
			t.Fatalf("History %s: %v", when, err)
		}
		if !strings.Contains(hist.CannotUndo, want) {
			t.Fatalf("%s, History says %q, want %q in it", when, hist.CannotUndo, want)
		}
		_, err = h.dry().Undo(ctx)
		switch {
		case hist.CannotUndo == "" && err != nil:
			t.Fatalf("%s, History says that Undo works, and Undo says: %v", when, err)
		case hist.CannotUndo != "" && (!errors.Is(err, lodge.ErrCannotUndo) || !strings.HasSuffix(err.Error(), hist.CannotUndo)):
			t.Fatalf("%s, History says %q, and Undo says: %v", when, hist.CannotUndo, err)
		}
	}
	agree("on a new setup", "the setup has no change yet")

	if _, err := h.Install(ctx, "bat", lodge.InstallOptions{}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	agree("after an install", "")

	h.appendTo(".bashrc", "alias gs='git status'\n")
	if _, err := h.Save(ctx); err != nil {
		t.Fatalf("Save: %v", err)
	}
	agree("after a save", "saved your own edits")

	// chezmoi ignores a file in the repo whose name starts with a dot.
	h.write(".local/share/chezmoi/.notes.md", "my notes\n")
	h.git("add", ".notes.md")
	h.git("commit", "--quiet", "-m", "Add my notes")
	agree("after a commit by hand", "Add my notes")
	hist, err := h.History(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if hist.Changes[0].ByLodge || !hist.Changes[1].ByLodge {
		t.Fatalf("ByLodge is %v for the commit by hand and %v for the save", hist.Changes[0].ByLodge, hist.Changes[1].ByLodge)
	}
}

// TestHistoryNeedsASetup asks on a computer without one.
func TestHistoryNeedsASetup(t *testing.T) {
	h := newHome(t)
	if _, err := h.History(t.Context(), 0); !errors.Is(err, lodge.ErrNoSetup) {
		t.Fatalf("History without a setup: %v, want ErrNoSetup", err)
	}
}

// TestHistoryHasTheChangesOfAnotherComputer syncs two computers: the
// changes of the first are in the history of the second.
func TestHistoryHasTheChangesOfAnotherComputer(t *testing.T) {
	ctx := t.Context()
	a, b, _ := twoComputers(t, "bat")
	if _, err := a.Install(ctx, "fzf", lodge.InstallOptions{}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	a.mustSync()
	b.mustSync()
	hist, err := b.History(ctx, 0)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if got := subjectsOf(hist.Changes); !slices.Contains(got, "Install fzf") {
		t.Fatalf("the second computer's history is %q, want the first one's install in it", got)
	}
}
