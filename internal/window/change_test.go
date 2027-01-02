package window

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/frostyard/lodge/internal/testhome"
	"github.com/frostyard/lodge/lodge"
)

// click presses the button named label and fails the test when the window
// has none.
//
// A button below the window's lower edge takes no click, so click scrolls
// the page to it first, as a person does.
func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	err := tt.Click(label)
	for range 4 {
		if err == nil {
			return
		}
		at, ok := tt.Find(label)
		if !ok {
			break
		}
		const x, y = 760, 300
		tt.Scroll(ui.Point{X: x, Y: y}, 0, at.Y+at.H/2-y)
		tt.Frame()
		err = tt.Click(label)
	}
	if err != nil {
		t.Fatalf("click %q: %v; the window shows:\n%s", label, err, strings.Join(tt.Texts(), "\n"))
	}
}

// typeInto types text into the field named label.
func typeInto(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	if err := tt.Focus(label); err != nil {
		t.Fatalf("focus %q: %v", label, err)
	}
	tt.Type(text)
}

// done waits for the window's jobs and draws the window again.
func (p *person) done(tt *ui.Tester) {
	p.t.Helper()
	p.settle()
	tt.Frame()
}

// status asks the engine how the home compares with its setup.
func (p *person) status() *lodge.Status {
	p.t.Helper()
	st, err := p.client(false).Status(context.Background())
	if err != nil {
		p.t.Fatalf("Status: %v", err)
	}
	return st
}

// snapshot returns the home as testhome.Snapshot reads it.
func (p *person) snapshot() string {
	p.t.Helper()
	snap, err := testhome.Snapshot(p.home, p.log)
	if err != nil {
		p.t.Fatal(err)
	}
	return snap
}

// installs returns what the stand-ins for Homebrew and mise recorded.
func (p *person) installs() string {
	p.t.Helper()
	data, err := os.ReadFile(p.log)
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	if err != nil {
		p.t.Fatal(err)
	}
	return string(data)
}

// setupFiles returns the files of the setup repo and Lodge's files in the
// home, each with its content: what two people who made the same choices
// must have in common. It leaves out Git's own files, and writes the home
// directory as ~.
func (p *person) setupFiles() map[string]string {
	p.t.Helper()
	out := map[string]string{}
	for _, root := range []string{".local/share/chezmoi", ".config/lodge", ".config/mise", ".config/environment.d", ".config/lodge-user"} {
		dir := filepath.Join(p.home, root)
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == ".git" {
					return fs.SkipDir
				}
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(p.home, path)
			if err != nil {
				return err
			}
			out[rel] = strings.ReplaceAll(string(data), p.home, "~")
			return nil
		})
		if err != nil {
			p.t.Fatal(err)
		}
	}
	return out
}

// sameSetup fails t unless the two people have the same setup: the rule of
// the roadmap's Phase 3 that the same choices in the window and in the
// command produce the same files.
func sameSetup(t *testing.T, window, command *person) {
	t.Helper()
	a, b := window.setupFiles(), command.setupFiles()
	if len(a) == 0 {
		t.Fatal("the window's home has no setup files, so the comparison covers nothing")
	}
	for rel, content := range a {
		other, ok := b[rel]
		switch {
		case !ok:
			t.Errorf("the window wrote %s, and the command's call did not", rel)
		case other != content:
			t.Errorf("%s differs.\nthe window:\n%s\nthe command's call:\n%s", rel, content, other)
		}
	}
	for rel := range b {
		if _, ok := a[rel]; !ok {
			t.Errorf("the command's call wrote %s, and the window did not", rel)
		}
	}
}

// gitIn runs git in dir.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + t.TempDir(), "LC_ALL=C"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
}

// emptyRepo returns the path of an empty Git repo, as a person makes one
// to keep a setup.
func emptyRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "dotfiles.git")
	gitIn(t, t.TempDir(), "init", "--quiet", "--bare", "--initial-branch=main", dir)
	return dir
}

// TestSaveKeepsAnEdit presses Home's button for an edit that is not saved:
// the window makes the call that `lodge save` makes.
func TestSaveKeepsAnEdit(t *testing.T) {
	p, q := newPerson(t), newPerson(t)
	for _, x := range []*person{p, q} {
		x.setup("bat")
		x.write(".bashrc", x.read(".bashrc")+"\nalias ll='ls -l'\n")
	}
	p.look()
	tt := p.window()
	click(t, tt, "Save your edits")
	p.done(tt)
	hasAll(t, tt, "Saved your edits to ~/.bashrc.", "This computer matches your setup")
	hasNone(t, tt, "You edited these files")
	if st := p.status(); len(st.Unsaved) != 0 {
		t.Errorf("after Save the status lists %v as not saved", st.Unsaved)
	}
	if _, err := q.client(false).Save(context.Background()); err != nil {
		t.Fatal(err)
	}
	sameSetup(t, p, q)
}

// TestBringInLineInstallsAToolThatWasLost presses the button of a tool
// that its installer lost: the install script runs again.
func TestBringInLineInstallsAToolThatWasLost(t *testing.T) {
	p := newPerson(t)
	p.setup("bat", "ripgrep")
	if err := testhome.Lose(p.log, "brew", "bat"); err != nil {
		t.Fatal(err)
	}
	p.look()
	tt := p.window()
	hasAll(t, tt, "These tools of your setup are not installed on this computer")
	before := strings.Count(p.installs(), "brew bundle")
	click(t, tt, "Bring in line")
	if p.m.CanClose() {
		t.Error("the window can close while a change runs")
	}
	p.done(tt)
	hasAll(t, tt, "This computer is in line with your setup.", "This computer matches your setup")
	if after := strings.Count(p.installs(), "brew bundle"); after != before+1 {
		t.Errorf("Homebrew's bundle ran %d times after the button, want %d:\n%s", after, before+1, p.installs())
	}
	if st := p.status(); !st.Clean() {
		t.Errorf("the status is not clean after the button: %+v", st)
	}
	if !p.m.CanClose() {
		t.Error("the window cannot close after the change ended")
	}
}

// TestWritingOverAFileAsksFirst changes a file of Lodge's by hand. The
// button asks, and only the answer writes Lodge's version back, after the
// engine kept a copy.
func TestWritingOverAFileAsksFirst(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	const rel = ".config/lodge/shell.bash"
	lodges := p.read(rel)
	p.write(rel, "# changed by hand\n")
	p.look()
	tt := p.window()
	click(t, tt, "Write Lodge's version")
	p.done(tt)
	hasAll(t, tt, "Write the files of your setup again?", "~/"+rel, "Changed by hand")
	if got := p.read(rel); got != "# changed by hand\n" {
		t.Fatalf("the question alone changed the file:\n%s", got)
	}
	click(t, tt, "Write them again")
	p.done(tt)
	if got := p.read(rel); got != lodges {
		t.Errorf("the file is not Lodge's version again:\n%s", got)
	}
	hasAll(t, tt, "Kept a copy of ~/"+rel)
	if o := p.m.outcome; o == nil || o.Failed {
		t.Fatalf("the outcome is %+v, want a change that worked", o)
	}
	var copyPath string
	for _, line := range p.m.outcome.Lines {
		if rest, ok := strings.CutPrefix(line, "Kept a copy of ~/"+rel+" at ~/"); ok {
			copyPath = rest
		}
	}
	if got := p.read(copyPath); got != "# changed by hand\n" {
		t.Errorf("the copy at ~/%s is not the hand-changed file:\n%s", copyPath, got)
	}
}

func TestReplacementRefusesFilesChangedAfterTheQuestion(t *testing.T) {
	const shell = ".config/lodge/shell.bash"
	const git = ".config/lodge/gitconfig"
	for _, change := range []struct {
		name string
		path string
	}{
		{"a listed file changes again", shell},
		{"another file is now in the way", git},
	} {
		t.Run(change.name, func(t *testing.T) {
			p := newPerson(t)
			p.setup("bat")
			p.write(shell, "# first edit\n")
			p.look()
			tt := p.window()
			click(t, tt, "Write Lodge's version")
			hasAll(t, tt, "Write the files of your setup again?", "~/"+shell)
			hasNone(t, tt, "~/"+git)

			p.write(change.path, "# newer edit\n")
			before := p.snapshot()
			click(t, tt, "Write them again")
			p.done(tt)
			hasAll(t, tt, "The files to write again have changed; Lodge did not replace them.", "~/"+change.path)
			if after := p.snapshot(); after != before {
				t.Fatalf("stale approval changed the home:\nbefore:\n%s\nafter:\n%s", before, after)
			}
			click(t, tt, "Write Lodge's version")
			click(t, tt, "Write them again")
			p.done(tt)
			hasAll(t, tt, "Kept a copy of ~/"+change.path)
		})
	}
}

// TestCancelingTheQuestionChangesNothing answers Cancel.
func TestCancelingTheQuestionChangesNothing(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	p.write(".config/lodge/shell.bash", "# changed by hand\n")
	p.look()
	tt := p.window()
	before := p.snapshot()
	click(t, tt, "Write Lodge's version")
	p.done(tt)
	click(t, tt, "Cancel")
	p.done(tt)
	if after := p.snapshot(); after != before {
		t.Errorf("Cancel changed the home:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if len(p.m.jobs.History()) != 1 {
		t.Errorf("%d jobs ran, want only the look", len(p.m.jobs.History()))
	}
}

// TestStartingASetupFromTheWindow starts a setup on a computer without
// one, with the starter tools, as `lodge setup --starter` does.
func TestStartingASetupFromTheWindow(t *testing.T) {
	p, q := newPerson(t), newPerson(t)
	p.look()
	tt := p.window()
	hasAll(t, tt, "There is no setup here yet", "Start a new setup", "Bring your setup here",
		"When you start a new setup, Lodge stops without changing anything if ~/.bashrc or ~/.gitconfig is a link.",
		"removes the line in ~/.bashrc that loads Snow's terminal tools", "A tool switched on only in Snow Manager no longer gets set up when Bash starts.", "The backup still has the line.")
	hasNone(t, tt, "Everything else in those files stays yours.")
	click(t, tt, "Start a setup")
	p.done(tt)
	hasAll(t, tt, "Started your setup in ~/.local/share/chezmoi.", "This computer matches your setup")
	if !p.m.snap.HasSetup {
		t.Fatal("the window still says that there is no setup")
	}
	if _, err := q.client(false).Setup(context.Background(), lodge.SetupOptions{Starter: true}); err != nil {
		t.Fatal(err)
	}
	sameSetup(t, p, q)
	if _, ok := p.setupFiles()[".config/lodge-user/bash/functions.bash"]; !ok {
		t.Error("the window did not create the personal Bash files")
	}
	if len(p.status().Tools) == 0 {
		t.Error("the starter setup has no tools")
	}
}

func TestStartingASetupShowsTheUnusableEntryRefusal(t *testing.T) {
	for _, dry := range []bool{false, true} {
		name := "start"
		if dry {
			name = "dry run"
		}
		t.Run(name, func(t *testing.T) {
			p := newPersonWith(t, Options{DryRun: dry})
			path := filepath.Join(p.home, ".gitconfig")
			if err := os.Symlink("dotfiles/gitconfig", path); err != nil {
				t.Fatal(err)
			}
			p.look()
			tt := p.window()
			click(t, tt, "Start a setup")
			p.done(tt)
			want := fmt.Sprintf("%q cannot be used for a new Lodge setup: it is a symbolic link to %q. Nothing was changed. Move the link aside and put a regular file there, or leave the path unused, then try again.", path, "dotfiles/gitconfig")
			if !tt.HasExactText(want) {
				t.Errorf("the refusal is not shown as its own text: %q", tt.Texts())
			}
			if p.m.snap.HasSetup {
				t.Error("a refused start left a setup")
			}
		})
	}
}

// TestAnEmptySetupWhenTheStarterIsOff turns the starter switch off.
func TestAnEmptySetupWhenTheStarterIsOff(t *testing.T) {
	p := newPerson(t)
	p.look()
	tt := p.window()
	click(t, tt, "Start with Lodge's starter tools")
	click(t, tt, "Start a setup")
	p.done(tt)
	if _, err := os.Lstat(filepath.Join(p.home, ".config/lodge-user")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the setup without starter should not have personal Bash files: %v", err)
	}
	if n := len(p.status().Tools); n != 0 {
		t.Errorf("the setup has %d tools, want none", n)
	}
}

// TestAFileInTheWayStopsTheSetupUntilThePersonAllowsIt starts a setup on a
// computer whose ~/.config/lodge holds a file already. The engine starts
// the setup and leaves the file; Home lists it, and its button asks.
func TestAFileInTheWayStopsTheSetupUntilThePersonAllowsIt(t *testing.T) {
	p := newPerson(t)
	const rel = ".config/lodge/shell.bash"
	p.write(rel, "# mine\n")
	p.look()
	tt := p.window()
	click(t, tt, "Start a setup")
	p.done(tt)
	if o := p.m.outcome; o == nil || !o.Failed {
		t.Fatalf("the outcome is %+v, want a failure", o)
	}
	if got := p.read(rel); got != "# mine\n" {
		t.Fatalf("a setup that stopped wrote over the file:\n%s", got)
	}
	hasAll(t, tt, "These files are as they were.", "These files are in the way. Lodge did not write them", "~/"+rel)
	if !p.m.shell.Console.IsOpen() {
		t.Error("a change that failed did not open the console")
	}
	click(t, tt, "Write over them")
	p.done(tt)
	hasAll(t, tt, "Write the files of your setup again?", "In the way")
	if got := p.read(rel); got != "# mine\n" {
		t.Fatalf("the question alone wrote over the file:\n%s", got)
	}
	click(t, tt, "Write them again")
	p.done(tt)
	if o := p.m.outcome; o == nil || o.Failed {
		t.Fatalf("the outcome is %+v, want a change that worked", o)
	}
	hasAll(t, tt, "Kept a copy of ~/"+rel, "This computer matches your setup")
	if got := p.read(rel); got == "# mine\n" {
		t.Error("the file is still the person's after they allowed Lodge to write over it")
	}
}

// TestSyncSendsASetupAndASecondComputerBringsIt gives a setup its Git
// repo from the first window, and brings it to a second computer from
// another.
func TestSyncSendsASetupAndASecondComputerBringsIt(t *testing.T) {
	repo := emptyRepo(t)
	a := newPerson(t)
	a.setup("bat", "fzf")
	a.look()
	ta := a.window()
	hasAll(t, ta, "Your setup is only on this computer")
	typeInto(t, ta, "The address of the Git repo for your setup", "  "+repo+" ")
	click(t, ta, "Send it there")
	a.done(ta)
	hasAll(t, ta, "Your setup is now at "+repo)
	hasNone(t, ta, "Your setup is only on this computer")
	if st := a.status(); st.Remote != repo || len(st.Unsent) != 0 {
		t.Errorf("after the first sync: remote %q, %d changes not sent", st.Remote, len(st.Unsent))
	}

	b := newPerson(t)
	b.look()
	tb := b.window()
	typeInto(t, tb, "The address of your setup's Git repo", repo)
	click(t, tb, "Bring it here")
	b.done(tb)
	hasAll(t, tb, "Brought the setup at "+repo+" to this computer.")
	sameSetup(t, b, a)

	// A change on the second computer reaches the first with Sync.
	b.write(".bashrc", b.read(".bashrc")+"\nalias ll='ls -l'\n")
	b.look()
	tb.Frame()
	click(t, tb, "Save your edits")
	b.done(tb)
	hasAll(t, tb, "These changes are not at "+repo+" yet")
	click(t, tb, "Sync")
	b.done(tb)
	hasAll(t, tb, "Sent 1 change to "+repo)
	a.look()
	ta.Frame()
	click(t, ta, "Sync")
	a.done(ta)
	hasAll(t, ta, "Received 1 change from "+repo)
	if !strings.Contains(a.read(".bashrc"), "alias ll='ls -l'") {
		t.Error("the first computer did not get the second one's edit")
	}
}

// TestAFailureSaysTheNextStep syncs while an edit is not saved: the
// engine refuses, and the window says what to do.
func TestAFailureSaysTheNextStep(t *testing.T) {
	repo := emptyRepo(t)
	p := newPerson(t)
	p.setup("bat")
	if _, err := p.client(false).Sync(context.Background(), lodge.SyncOptions{To: repo}); err != nil {
		t.Fatal(err)
	}
	p.write(".bashrc", p.read(".bashrc")+"\nalias ll='ls -l'\n")
	p.look()
	tt := p.window()
	click(t, tt, "Sync")
	p.done(tt)
	o := p.m.outcome
	if o == nil || !o.Failed {
		t.Fatalf("the outcome is %+v, want a failure", o)
	}
	hasAll(t, tt, "Save your edits first, then sync again.", "~/.bashrc")
	if !p.m.shell.Console.IsOpen() {
		t.Error("a change that failed did not open the console")
	}
	// The message goes when the person closes it.
	click(t, tt, "Close this message")
	tt.Frame()
	hasNone(t, tt, "Save your edits first, then sync again.")
}

// TestADryRunFromTheWindowChangesNothing presses every button that
// changes a setup in a window that was started with --dry-run, and
// compares the home before and after.
func TestADryRunFromTheWindowChangesNothing(t *testing.T) {
	t.Run("without a setup", func(t *testing.T) {
		p := newPersonWith(t, Options{DryRun: true})
		p.look()
		tt := p.window()
		before := p.snapshot()
		click(t, tt, "Start a setup")
		p.done(tt)
		hasAll(t, tt, "Dry run: nothing was changed. Would start a new setup")
		other := newPerson(t)
		other.setup()
		typeInto(t, tt, "The address of your setup's Git repo", other.eng.Source())
		click(t, tt, "Bring it here")
		p.done(tt)
		hasAll(t, tt, "Dry run: nothing was changed. Would bring the setup at")
		if after := p.snapshot(); after != before {
			t.Errorf("a dry run changed the home:\nbefore:\n%s\nafter:\n%s", before, after)
		}
	})
	t.Run("with a setup", func(t *testing.T) {
		p := newPersonWith(t, Options{DryRun: true})
		p.setup("bat", "ripgrep")
		p.write(".bashrc", p.read(".bashrc")+"\nalias ll='ls -l'\n")
		if err := testhome.Lose(p.log, "brew", "bat"); err != nil {
			t.Fatal(err)
		}
		p.look()
		tt := p.window()
		before := p.snapshot()
		for _, label := range []string{"Save your edits", "Bring in line"} {
			click(t, tt, label)
			p.done(tt)
			if o := p.m.outcome; o == nil || o.Failed || !strings.HasPrefix(o.Headline, "Dry run: nothing was changed.") {
				t.Errorf("after %q the outcome is %+v, want a dry run", label, o)
			}
		}
		if after := p.snapshot(); after != before {
			t.Errorf("a dry run changed the home:\nbefore:\n%s\nafter:\n%s", before, after)
		}
	})
	t.Run("with a setup that no repo keeps", func(t *testing.T) {
		p := newPersonWith(t, Options{DryRun: true})
		p.setup("bat")
		repo := emptyRepo(t)
		p.look()
		tt := p.window()
		before := p.snapshot()
		typeInto(t, tt, "The address of the Git repo for your setup", repo)
		click(t, tt, "Send it there")
		p.done(tt)
		if o := p.m.outcome; o == nil || o.Failed || !strings.Contains(o.Headline, "Would send your setup to "+repo) {
			t.Errorf("after the first sync the outcome is %+v, want a dry run", o)
		}
		if after := p.snapshot(); after != before {
			t.Errorf("a dry run changed the home:\nbefore:\n%s\nafter:\n%s", before, after)
		}
		entries, err := os.ReadDir(filepath.Join(repo, "refs", "heads"))
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Errorf("a dry run sent %d branches to the repo", len(entries))
		}
	})
	t.Run("with a file of Lodge's that was changed", func(t *testing.T) {
		p := newPersonWith(t, Options{DryRun: true})
		p.setup("bat")
		p.write(".config/lodge/shell.bash", "# changed by hand\n")
		p.look()
		tt := p.window()
		before := p.snapshot()
		click(t, tt, "Write Lodge's version")
		p.done(tt)
		click(t, tt, "Write them again")
		p.done(tt)
		if o := p.m.outcome; o == nil || o.Failed || !strings.HasPrefix(o.Headline, "Dry run: nothing was changed.") {
			t.Errorf("the outcome is %+v, want a dry run", o)
		}
		if after := p.snapshot(); after != before {
			t.Errorf("a dry run changed the home:\nbefore:\n%s\nafter:\n%s", before, after)
		}
	})
}

// TestExplainNamesTheNextStep checks the advice for the errors that a
// temporary home does not make.
func TestExplainNamesTheNextStep(t *testing.T) {
	saved := &lodge.Result{Commit: "0123456789abcdef", Subject: "Install bat"}
	for _, tc := range []struct {
		name string
		err  error
		res  *lodge.Result
		text string
		want string
	}{
		{"another Lodge holds the lock", lodge.ErrLocked, nil, "Another Lodge is changing your setup.", "Try again when it is done."},
		{"no chezmoi", &lodge.MissingProgramError{Program: "chezmoi"}, nil, "Lodge needs chezmoi", "brew install chezmoi"},
		{"a setting of chezmoi's", &lodge.ConfigError{Problems: []string{"autoCommit is on"}}, nil, "autoCommit is on", "Lodge changes no setting of yours"},
		{"both computers changed a file", &lodge.DivergedError{Remote: "the repo", Files: []string{".bashrc"}}, nil, "the same lines of .bashrc", "save your edits, and sync again"},
		{"both computers changed a choice", &lodge.DivergedError{Remote: "the repo", Choices: []string{"the version of node"}}, nil, "the version of node", "Make the same choice here"},
		{"the repo did not take the changes", &lodge.SendError{Remote: "the repo", Err: errors.New("rejected")}, nil, "rejected", "Sync tries again"},
		{"a secret in a file", &lodge.SecretFileError{Path: ".bashrc", Found: "line 3: a token"}, nil, "line 3: a token", "Take the secret out"},
		{"a secret in an unsent commit", &lodge.HistorySecretError{Path: "dot_example", Found: "line 3: a token"}, nil,
			`Setup repo file "dot_example"`, "remove the secret from every affected local commit"},
		{"a secret made by a sync merge", &lodge.HistorySecretError{Path: "dot_example", Found: "line 3: a token", Merging: true}, nil,
			"nothing was sent", "Lodge took the merge back"},
		{"a change that was saved and not applied", &lodge.CommandError{Program: "chezmoi", Args: []string{"apply"}, Err: errors.New("exit status 1")}, saved,
			"The change is saved in your setup repo (0123456)", "Try again with Bring in line."},
		{"a sync that received and did not apply", errors.New("the script failed"),
			&lodge.Result{Sync: &lodge.SyncReport{Remote: "the repo", Received: []lodge.Change{{Subject: "Install fzf"}}}},
			"The changes from the repo are in your setup repo", "Sync then sends your changes"},
		{"anything else", errors.New("disk full"), nil, "Disk full.", "The console has what Lodge ran."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := Main{}
			text, advice := m.explain(tc.err, tc.res)
			if !strings.Contains(text, tc.text) {
				t.Errorf("the text %q does not hold %q", text, tc.text)
			}
			if !strings.Contains(advice, tc.want) {
				t.Errorf("the advice %q does not hold %q", advice, tc.want)
			}
		})
	}
}

// TestAskingTwiceForAChangeQueuesOneJob asks for the same change while the
// first still waits.
func TestAskingTwiceForAChangeQueuesOneJob(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	p.write(".bashrc", p.read(".bashrc")+"\nalias ll='ls -l'\n")
	p.look()
	p.m.Save()
	p.m.Save()
	p.settle()
	saves := 0
	for _, job := range p.m.jobs.History() {
		if job.Title == "Save your edits" {
			saves++
		}
	}
	if saves != 1 {
		t.Errorf("%d jobs saved, want 1", saves)
	}
	if o := p.m.outcome; o == nil || o.Failed {
		t.Errorf("the outcome is %+v, want a save that worked", o)
	}
}

// TestNothingToChangeIsNotAFailure saves when no file has an edit: the
// engine returns ErrNoChange, and the window says so without an error.
func TestNothingToChangeIsNotAFailure(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	p.look()
	tt := p.window()
	p.m.Save()
	p.done(tt)
	if o := p.m.outcome; o == nil || o.Failed {
		t.Fatalf("the outcome is %+v, want no failure", o)
	}
	hasAll(t, tt, "Nothing to change: no file of yours has an edit to save.")
	if p.m.shell.Console.IsOpen() {
		t.Error("the console opened although nothing failed")
	}
}

func TestTheWindowRefusesAFolderInTheWay(t *testing.T) {
	for _, dry := range []bool{false, true} {
		p := newPersonWith(t, Options{DryRun: dry})
		p.setup()
		p.look()
		tt := p.window()
		p.m.Apply()
		p.done(tt)
		// Keep the window's last look, as if the folder arrived while the
		// person was looking at Home.
		const rel = ".config/lodge/shell.bash"
		if err := os.Remove(filepath.Join(p.home, rel)); err != nil {
			t.Fatal(err)
		}
		p.write(rel+"/keep", "only copy\n")
		before := p.snapshot()
		p.m.Apply()
		p.done(tt)
		if o := p.m.outcome; o == nil || !o.Failed || !strings.Contains(o.Headline, "~/"+rel) || !strings.Contains(o.Headline, "move it away and try again") {
			t.Errorf("dry run %v: outcome = %+v, want the folder refusal", dry, o)
		}
		if p.snapshot() != before {
			t.Fatalf("dry run %v: the window changed the home", dry)
		}
	}
}

func TestBashAdditionsShowBeforeYesAndRememberNo(t *testing.T) {
	p, q := newPerson(t), newPerson(t)
	p.setup()
	q.setup()
	before := p.read(".bashrc")
	p.look()
	tt := p.window()
	click(t, tt, "Prepare Bash files")
	p.done(tt)
	if _, err := q.client(false).PrepareBashFiles(t.Context()); err != nil {
		t.Fatal(err)
	}
	sameSetup(t, p, q)
	click(t, tt, "Show Bash startup lines")
	tt.Frame()
	hasAll(t, tt, "# Begin Lodge Bash additions", "# End Lodge Bash additions")
	if p.read(".bashrc") != before {
		t.Fatal("showing the preview changed ~/.bashrc")
	}
	click(t, tt, "No, leave it alone")
	p.done(tt)
	if p.read(".bashrc") != before || !p.m.snap.Bash.Offer.Declined {
		t.Fatal("No changed the startup file or was not remembered")
	}
	hasNone(t, tt, "Yes, add these lines")
	click(t, tt, "Show Bash startup lines")
	tt.Frame()
	click(t, tt, "Yes, add these lines")
	p.done(tt)
	st, err := q.client(false).BashAdditions()
	if err != nil || st.Offer == nil {
		t.Fatalf("no offer for engine call: %+v, %v", st, err)
	}
	if _, err := q.client(false).AnswerBashAdditions(st.Offer, true); err != nil {
		t.Fatal(err)
	}
	if got, want := p.read(".bashrc"), q.read(".bashrc"); got != want || got != before+st.Offer.Text() {
		t.Fatalf("window wrote %q, want %q", got, want)
	}
	hasNone(t, tt, "Show Bash startup lines")
}

func TestBashAdditionsDryRunFromTheWindow(t *testing.T) {
	p := newPersonWith(t, Options{DryRun: true})
	p.setup()
	p.look()
	tt := p.window()
	before := p.snapshot()
	click(t, tt, "Prepare Bash files")
	p.done(tt)
	hasAll(t, tt, "Dry run: nothing was changed.")
	if p.snapshot() != before {
		t.Fatal("dry run prepared Bash files")
	}
	if _, err := p.client(false).PrepareBashFiles(t.Context()); err != nil {
		t.Fatal(err)
	}
	p.look()
	tt.Frame()
	before = p.snapshot()
	for _, answer := range []string{"No, leave it alone", "Yes, add these lines"} {
		click(t, tt, "Show Bash startup lines")
		tt.Frame()
		click(t, tt, answer)
		p.done(tt)
		hasAll(t, tt, "Dry run: nothing was changed.")
		if p.snapshot() != before {
			t.Fatalf("dry run of %s changed the home", answer)
		}
	}
}
