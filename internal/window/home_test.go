package window

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/frostyard/lodge/internal/testhome"
	"github.com/frostyard/lodge/lodge"
)

// TestHomeSaysThatThereIsNoSetup draws the window for a home without a
// setup: it asks the engine once and changes nothing.
func TestHomeSaysThatThereIsNoSetup(t *testing.T) {
	p := newPerson(t)
	tt := p.window()
	hasAll(t, tt, "Home", "Looking at this computer")
	before, err := testhome.Snapshot(p.home, p.log)
	if err != nil {
		t.Fatal(err)
	}
	p.look()
	tt.Frame()
	hasAll(t, tt, "There is no setup here yet", "No setup here yet")
	after, err := testhome.Snapshot(p.home, p.log)
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Errorf("looking changed the home:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// personWithBrewPrefix uses a PATH where chezmoi won't show up until the
// test installs it. The brew command and the prefix it names are separate.
func personWithBrewPrefix(t *testing.T, mode os.FileMode) (*person, string) {
	t.Helper()
	p := newPerson(t)
	bin, prefix := t.TempDir(), t.TempDir()
	if err := os.Chmod(prefix, mode); err != nil {
		t.Fatal(err)
	}
	brew := "#!/bin/sh\n[ \"$*\" = --prefix ] || exit 1\nprintf '%s\\n' \"$BREW_PREFIX\"\n"
	if err := os.WriteFile(filepath.Join(bin, "brew"), []byte(brew), 0o755); err != nil {
		t.Fatal(err)
	}
	eng, err := lodge.New(lodge.Options{Home: p.home, Env: []string{"PATH=" + bin, "BREW_PREFIX=" + prefix}})
	if err != nil {
		t.Fatal(err)
	}
	p.m.eng = eng
	return p, filepath.Join(bin, "chezmoi")
}

func TestLookingAgainClearsTheMissingChezmoiError(t *testing.T) {
	p, path := personWithBrewPrefix(t, 0o755)
	chezmoi, err := testhome.Chezmoi()
	if err != nil {
		t.Fatal(err)
	}
	install := func() {
		t.Helper()
		if err := os.Symlink(chezmoi, path); err != nil {
			t.Fatal(err)
		}
	}
	p.look()
	tt := p.window()
	hasAll(t, tt, "chezmoi is missing", "`brew install chezmoi` installs it")
	hasNone(t, tt, "Ask whoever manages Homebrew", "start without installing them")

	install()
	click(t, tt, "Look again")
	p.done(tt)
	hasAll(t, tt, "There is no setup here yet")
	hasNone(t, tt, "chezmoi is missing", "brew install chezmoi")

	// chezmoi disappears after the look, so Start produces a report too.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "Start a setup")
	p.done(tt)
	hasAll(t, tt, "Close this message", "Lodge needs chezmoi")
	click(t, tt, "Look again")
	p.done(tt)
	hasAll(t, tt, "Close this message", "Lodge needs chezmoi")
	install()
	click(t, tt, "Look again")
	p.done(tt)
	hasAll(t, tt, "There is no setup here yet")
	hasNone(t, tt, "Close this message", "chezmoi is missing", "brew install chezmoi")
}

func TestMissingChezmoiWithAnUnwritableHomebrewPrefix(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to a prefix of mode 0555")
	}
	p, _ := personWithBrewPrefix(t, 0o555)
	p.look()
	tt := p.window()
	hasAll(t, tt, "Ask whoever manages Homebrew to run `brew install chezmoi`",
		"After chezmoi is installed, turn off Start with Lodge's starter tools")
	hasNone(t, tt, "`brew install chezmoi` installs it")
}

// TestHomeShowsASetupThatMatches draws Home for a computer that is in line
// with its setup: the tools and the files as counts, and no difference.
func TestHomeShowsASetupThatMatches(t *testing.T) {
	p := newPerson(t)
	p.setup("bat", "ripgrep")
	p.look()
	tt := p.window()
	hasAll(t, tt, "This computer matches your setup", "Tools", "Your files", "~/.local/share/chezmoi")
	hasNone(t, tt, "You edited these files", "There is no setup here yet")
	if n := len(differences(p.m.snap.Status)); n != 0 {
		t.Errorf("a new setup has %d differences: %+v", n, differences(p.m.snap.Status))
	}
}

// TestHomeListsEachDifference makes one difference of each kind that a
// person can make from outside Lodge, and checks that Home names it: an
// edit that is not saved, a file of Lodge's changed by hand, and a tool
// that its installer lost.
func TestHomeListsEachDifference(t *testing.T) {
	p := newPerson(t)
	p.setup("bat", "ripgrep")
	p.write(".bashrc", p.read(".bashrc")+"\nalias ll='ls -l'\n")
	p.write(".config/lodge/shell.bash", "# changed by hand\n")
	if err := testhome.Lose(p.log, "brew", "bat"); err != nil {
		t.Fatal(err)
	}
	p.look()
	tt := p.window()
	hasAll(t, tt,
		"3 things to look at",
		"You edited these files, and the edits are not saved", "~/.bashrc",
		"These files are Lodge's, and someone changed them by hand", "~/.config/lodge/shell.bash",
		"These tools of your setup are not installed on this computer", "bat (Homebrew)",
	)
	hasNone(t, tt, "This computer matches your setup.")
	if got := p.m.nav()[0].Badge; got != "3" {
		t.Errorf("Home's badge = %q, want 3", got)
	}
}

// TestHomeSaysWhyItCouldNotRead shows the engine's error when it gave no
// answer: here, a setup repo whose choices nobody can read.
func TestHomeSaysWhyItCouldNotRead(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	choices := filepath.Join(p.home, ".local", "share", "chezmoi", ".lodge.toml")
	if err := os.WriteFile(choices, []byte("tools = [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p.look()
	tt := p.window()
	hasAll(t, tt, "Lodge could not read your setup")
	if p.m.snap.Err == nil {
		t.Fatal("the snapshot has no error")
	}
	// The console has the error too, inside its own line: the page shows
	// it as a text of its own.
	if !tt.HasExactText(p.m.snap.Err.Error()) {
		t.Errorf("Home does not show the error %q; it shows:\n%s", p.m.snap.Err, strings.Join(tt.Texts(), "\n"))
	}
	if !p.m.shell.Console.IsOpen() {
		t.Error("a read that failed did not open the console")
	}
}

func TestHomeGivesUpdateAdviceForAnUnknownSetting(t *testing.T) {
	p := newPerson(t)
	p.setup()
	const choices = ".local/share/chezmoi/.lodge.toml"
	p.write(choices, p.read(choices)+"\n[git]\nalaises = true\n")
	before, err := testhome.Snapshot(p.home, p.log)
	if err != nil {
		t.Fatal(err)
	}
	p.look()
	hasAll(t, p.window(), "git.alaises", ".lodge.toml", "Update Snow if a newer Lodge", "check for a typo")
	after, err := testhome.Snapshot(p.home, p.log)
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatal("looking changed the home or setup repo")
	}
}

func TestHomeGivesUpdateAdviceForASetupFromANewerLodge(t *testing.T) {
	p := newPerson(t)
	p.setup()
	const choices = ".local/share/chezmoi/.lodge.toml"
	for _, tc := range []struct{ contents, detail string }{
		{"version = 2\ntools = []\n", "version 2"},
		{"version = 1\ntools = ['future-tool']\n", "future-tool is not in the catalog"},
		{"version = 1\ntools = ['bat']\n[installer]\nbat = 'nix'\n", `bat = "nix"`},
	} {
		p.write(choices, tc.contents)
		p.look()
		hasAll(t, p.window(), tc.detail, "Update Snow if a newer Lodge", "check for a typo")
	}
}

// TestADryRunSaysSo shows the dry run in the status bar and the console.
func TestADryRunSaysSo(t *testing.T) {
	p := newPersonWith(t, Options{DryRun: true})
	p.look()
	tt := p.window()
	hasAll(t, tt, "Dry run")
}

// TestLookingTwiceQueuesOneJob checks that a second request while one
// waits does nothing: the window's focus and a button may both ask.
func TestLookingTwiceQueuesOneJob(t *testing.T) {
	p := newPerson(t)
	p.m.Refresh()
	p.m.Refresh()
	p.m.Refresh()
	p.settle()
	if n := len(p.m.jobs.History()); n > 2 {
		t.Errorf("three requests ran %d jobs, want at most 2: the one that ran and one that waited", n)
	}
}
