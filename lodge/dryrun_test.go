package lodge_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

// mustBeDry fails the test unless res is a dry run's report of want.
func mustBeDry(t *testing.T, call string, res *lodge.Result, err error, subject string, want ...string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", call, err)
	}
	if !res.DryRun || res.Commit != "" {
		t.Fatalf("%s returned %+v, want a dry run without a commit", call, *res)
	}
	if res.Subject != subject {
		t.Fatalf("%s: Subject = %q, want %q", call, res.Subject, subject)
	}
	if !slices.Equal(res.Would, want) {
		t.Fatalf("%s: Would = %q, want %q", call, res.Would, want)
	}
}

// TestADryRunChangesNothing runs every call that changes something as a
// dry run, and compares the whole home directory, the setup repo and the
// installers' record before and after.
func TestADryRunChangesNothing(t *testing.T) {
	ctx := t.Context()
	const (
		brewfile = ".config/lodge/Brewfile"
		shell    = ".config/lodge/shell.bash"
		gitcfg   = ".config/lodge/gitconfig"
		miseList = ".config/mise/conf.d/lodge.toml"
		session  = ".config/environment.d/lodge.conf"
	)

	t.Run("a new setup", func(t *testing.T) {
		h := newHome(t)
		h.write(".bashrc", stockBashrc)
		before := h.everything()

		res, err := h.dry().Setup(ctx, lodge.SetupOptions{Tools: []string{"bat", "node"}})
		mustBeDry(t, "Setup", res, err, "Start the setup",
			".bashrc", session, brewfile, gitcfg, shell, miseList, ".gitconfig", lodge.InstallScript)
		if !res.Created {
			t.Fatal("Setup did not report that it would start a new setup")
		}
		if _, err := h.dry().Setup(ctx, lodge.SetupOptions{Tools: []string{"no-such-tool"}}); err == nil {
			t.Fatal("a dry run accepted a tool that is not in the catalog")
		}
		if after := h.everything(); after != before {
			t.Fatalf("a dry run of a new setup changed the home directory:\nbefore:\n%s\nafter:\n%s", before, after)
		}
	})

	t.Run("a new setup with a file in the way", func(t *testing.T) {
		h := newHome(t)
		h.write(shell, "# mine\n")
		before := h.everything()

		var conflict *lodge.ConflictError
		_, err := h.dry().Setup(ctx, lodge.SetupOptions{})
		if !errors.As(err, &conflict) || !slices.Equal(conflict.Existing, []string{shell}) {
			t.Fatalf("Setup: %v, want a conflict that names %s", err, shell)
		}
		res, err := h.dry().Setup(ctx, lodge.SetupOptions{ReplaceExisting: true})
		mustBeDry(t, "Setup with ReplaceExisting", res, err, "Start the setup",
			".bashrc", session, brewfile, gitcfg, shell, miseList, ".gitconfig")
		if after := h.everything(); after != before {
			t.Fatalf("a dry run changed the home directory:\nbefore:\n%s\nafter:\n%s", before, after)
		}
	})

	t.Run("a setup from a repo", func(t *testing.T) {
		a, h := setUp(t), newHome(t)
		before := h.everything()
		res, err := h.dry().Setup(ctx, lodge.SetupOptions{From: a.source})
		mustBeDry(t, "Setup", res, err, "")
		if after := h.everything(); after != before {
			t.Fatalf("a dry run changed the home directory:\nbefore:\n%s\nafter:\n%s", before, after)
		}
	})

	t.Run("each change to a setup", func(t *testing.T) {
		h := setUp(t, "bat")
		h.appendTo(".bashrc", "alias gs='git status'\n")
		dry := h.dry()
		before := h.everything()

		res, err := dry.Install(ctx, "node", lodge.InstallOptions{})
		mustBeDry(t, "Install", res, err, "Install node", session, shell, miseList, lodge.InstallScript)
		if res.Tool == nil || res.Tool.Installer != lodge.Mise {
			t.Fatalf("Install: Tool = %+v, want node from mise", res.Tool)
		}
		res, err = dry.Install(ctx, "bat", lodge.InstallOptions{With: lodge.Mise})
		mustBeDry(t, "Install with another installer", res, err, "Install bat latest with mise",
			session, brewfile, shell, miseList, lodge.InstallScript)
		res, err = dry.Remove(ctx, "bat")
		mustBeDry(t, "Remove", res, err, "Remove bat", brewfile, lodge.InstallScript)
		res, err = dry.Save(ctx)
		mustBeDry(t, "Save", res, err, "Save your edits to .bashrc")
		if !slices.Equal(res.Saved, []string{".bashrc"}) {
			t.Fatalf("Save: Saved = %q, want .bashrc", res.Saved)
		}
		res, err = dry.SetKeepBashKeys(ctx, true)
		mustBeDry(t, "SetKeepBashKeys", res, err, "Turn Keep Bash keys on")
		res, err = dry.Apply(ctx)
		mustBeDry(t, "Apply", res, err, "")
		res, err = dry.Setup(ctx, lodge.SetupOptions{})
		mustBeDry(t, "Setup", res, err, "")
		if !slices.Equal(res.Unsaved, []string{".bashrc"}) {
			t.Fatalf("Setup: Unsaved = %q, want .bashrc", res.Unsaved)
		}

		res, err = dry.AddBashAdditions(ctx, bashOffer(t, h))
		mustBeDry(t, "AddBashAdditions", res, err, "", ".bashrc", aliasesBash, envBash, functionsBash)

		// A dry run refuses what the real call refuses.
		if _, err := dry.Undo(ctx); !errors.Is(err, lodge.ErrCannotUndo) {
			t.Fatalf("Undo of a setup without a change: %v, want ErrCannotUndo", err)
		}
		if _, err := dry.Install(ctx, "bat", lodge.InstallOptions{}); !errors.Is(err, lodge.ErrNoChange) {
			t.Fatalf("Install of a tool in the setup: %v, want ErrNoChange", err)
		}
		if after := h.everything(); after != before {
			t.Fatalf("a dry run changed something:\nbefore:\n%s\nafter:\n%s", before, after)
		}
	})

	t.Run("an undo", func(t *testing.T) {
		h := setUp(t)
		if _, err := h.Install(ctx, "bat", lodge.InstallOptions{}); err != nil {
			t.Fatalf("Install: %v", err)
		}
		h.installs()
		hist, err := h.History(ctx, 2)
		if err != nil {
			t.Fatal(err)
		}
		before := h.everything()
		res, err := h.dry().Undo(ctx)
		mustBeDry(t, "Undo", res, err, "Undo: Install bat", brewfile, lodge.InstallScript)
		res, err = h.dry().UndoAt(ctx, hist.Changes[0].Commit)
		mustBeDry(t, "UndoAt", res, err, "Undo: Install bat", brewfile, lodge.InstallScript)
		if _, err := h.dry().UndoAt(ctx, hist.Changes[1].Commit); !errors.Is(err, lodge.ErrHistoryChanged) {
			t.Fatalf("UndoAt of an older commit: %v, want ErrHistoryChanged", err)
		}
		if after := h.everything(); after != before {
			t.Fatalf("a dry run changed something:\nbefore:\n%s\nafter:\n%s", before, after)
		}
	})

	t.Run("an install that is not finished", func(t *testing.T) {
		h := setUp(t)
		if _, err := h.client("LODGE_TEST_FAIL=1").Install(ctx, "bat", lodge.InstallOptions{}); err == nil {
			t.Fatal("Install with a failing Homebrew returned no error")
		}
		h.installs()
		before := h.everything()
		res, err := h.dry().Apply(ctx)
		mustBeDry(t, "Apply", res, err, "", lodge.InstallScript)
		if after := h.everything(); after != before {
			t.Fatalf("a dry run changed something:\nbefore:\n%s\nafter:\n%s", before, after)
		}
	})

	t.Run("files in the way of a setup that exists", func(t *testing.T) {
		h := setUp(t, "bat")
		h.write(brewfile, "# changed by hand\n")
		h.remove(".gitconfig")
		before := h.everything()

		var conflict *lodge.ConflictError
		if _, err := h.dry().Apply(ctx); !errors.As(err, &conflict) || !slices.Equal(conflict.Edited, []string{brewfile}) {
			t.Fatalf("Apply: %v, want a conflict that names %s", err, brewfile)
		}
		res, err := h.dry().Setup(ctx, lodge.SetupOptions{ReplaceExisting: true})
		mustBeDry(t, "Setup with ReplaceExisting", res, err, "", brewfile, ".gitconfig")
		st, err := h.StatusForReplace(ctx)
		if err != nil {
			t.Fatal(err)
		}
		opts := lodge.SetupOptions{ReplaceExisting: true, Replacement: st.Replacement}
		res, err = h.dry().Setup(ctx, opts)
		mustBeDry(t, "Setup with a replacement approval", res, err, "", brewfile, ".gitconfig")
		if after := h.everything(); after != before {
			t.Fatalf("a dry run changed something:\nbefore:\n%s\nafter:\n%s", before, after)
		}
		h.write(brewfile, "# newer edit\n")
		before = h.everything()
		if _, err := h.dry().Setup(ctx, opts); !errors.Is(err, lodge.ErrReplacementChanged) {
			t.Fatalf("Setup with stale approval: %v, want ErrReplacementChanged", err)
		}
		if after := h.everything(); after != before {
			t.Fatalf("stale approval changed the home:\nbefore:\n%s\nafter:\n%s", before, after)
		}
	})

	t.Run("while another Lodge holds the lock", func(t *testing.T) {
		h := setUp(t)
		unlock, err := h.LockForTest()
		if err != nil {
			t.Fatal(err)
		}
		defer unlock()
		res, err := h.dry().Install(ctx, "bat", lodge.InstallOptions{})
		mustBeDry(t, "Install", res, err, "Install bat", brewfile, lodge.InstallScript)
	})
}
