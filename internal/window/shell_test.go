package window

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/frostyard/lodge/lodge"
)

// cannedCheck is the real engine with a Check that starts no shell: it
// counts the calls and returns what the test gave it. The engine's own
// tests cover Check; a real one here would run the startup files of the
// computer the test runs on.
type cannedCheck struct {
	*lodge.Client
	report *lodge.ShellReport
	err    error
	calls  int
}

func (c *cannedCheck) Check(context.Context) (*lodge.ShellReport, error) {
	c.calls++
	return c.report, c.err
}

// canned gives the person's window an engine whose Check returns report.
func (p *person) canned(report *lodge.ShellReport, err error) *cannedCheck {
	c := &cannedCheck{Client: p.eng, report: report, err: err}
	p.m.eng = c
	return c
}

// git asks the engine what the setup says about Git.
func (p *person) git() *lodge.GitSettings {
	p.t.Helper()
	g, err := p.client(false).Git(context.Background())
	if err != nil {
		p.t.Fatal(err)
	}
	return g
}

func ptr[T any](v T) *T { return &v }

// isOn reports whether the switch named label is on. The row's title is a
// text of the same name, so Tester.Checked, which takes the first element
// of a name, does not find the switch.
func isOn(tt *ui.Tester, label string) bool {
	for _, a := range tt.AccessAll() {
		if a.Name == label && a.Checked {
			return true
		}
	}
	return false
}

// TestShellAndGitShowsWhatTheSetupSaysAboutGit opens the page on a starter
// setup with a name and an email address.
func TestShellAndGitShowsWhatTheSetupSaysAboutGit(t *testing.T) {
	p := newPerson(t)
	ctx := context.Background()
	if _, err := p.client(false).Setup(ctx, lodge.SetupOptions{Starter: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.client(false).SetGit(ctx, lodge.GitOptions{Name: ptr("Your Name"), Email: ptr("you@example.com")}); err != nil {
		t.Fatal(err)
	}
	p.look()
	tt := p.window()
	p.open(tt, "shell")
	if name, email := p.m.forms.gitName.Peek(), p.m.forms.gitEmail.Peek(); name != "Your Name" || email != "you@example.com" {
		t.Errorf("the fields hold %q and %q, want the setup's name and email", name, email)
	}
	hasAll(t, tt, "You, in Git", "Short Git commands", "Git defaults", "Keys that your tools bind")
	if !isOn(tt, "Short Git commands") || !isOn(tt, "Git defaults") {
		t.Error("a starter setup has both sets on, and a switch is off")
	}
	g := p.git()
	if len(g.AliasSet) == 0 || len(g.DefaultSet) == 0 || len(g.Tools) == 0 {
		t.Fatalf("the setup's Git has %d aliases, %d defaults and %d tools with settings", len(g.AliasSet), len(g.DefaultSet), len(g.Tools))
	}
	if first := "git " + aliasName(g.AliasSet[0]); tt.HasExactText(first) {
		t.Errorf("the page shows %q before its list was opened", first)
	}
	click(t, tt, "The short Git commands")
	click(t, tt, "The Git defaults")
	click(t, tt, "Git settings of your tools")
	tt.Frame()
	for _, a := range g.AliasSet {
		hasAll(t, tt, "git "+aliasName(a), a.Value)
	}
	for _, d := range g.DefaultSet {
		hasAll(t, tt, d.Key)
	}
	for _, tool := range g.Tools {
		for _, set := range tool.Settings {
			hasAll(t, tt, tool.Tool+": "+set.Key)
		}
	}
}

// TestChangingYourNameAndEmailForGit types both and saves, then clears
// the name: the calls of `lodge git --name` and `--email`.
func TestChangingYourNameAndEmailForGit(t *testing.T) {
	p, q := newPerson(t), newPerson(t)
	p.setup("bat")
	q.setup("bat")
	p.look()
	tt := p.window()
	p.open(tt, "shell")
	// Spaces alone are no name: nothing is asked of the engine.
	p.m.forms.gitName.Set("  ")
	p.m.SaveGitIdentity()
	p.done(tt)
	if p.m.outcome != nil {
		t.Fatalf("a name of spaces asked for a change: %+v", p.m.outcome)
	}
	p.m.forms.gitName.Set("")
	tt.Frame()
	typeInto(t, tt, "Your name for Git", " Your Name ")
	typeInto(t, tt, "Your email address for Git", "you@example.com")
	click(t, tt, "Save your name and email for Git")
	p.done(tt)
	if g := p.git(); g.Name != "Your Name" || g.Email != "you@example.com" {
		t.Fatalf("Git in the setup has %q and %q", g.Name, g.Email)
	}
	hasAll(t, tt, "Git in your setup: name Your Name, email you@example.com, short commands off, defaults off.")
	if !strings.Contains(p.read(".config/lodge/gitconfig"), "you@example.com") {
		t.Error("Lodge's Git file does not hold the email address")
	}
	ctx := context.Background()
	if _, err := q.client(false).SetGit(ctx, lodge.GitOptions{Name: ptr("Your Name"), Email: ptr("you@example.com")}); err != nil {
		t.Fatal(err)
	}
	sameSetup(t, p, q)

	p.m.forms.gitName.Set("")
	tt.Frame()
	click(t, tt, "Save your name and email for Git")
	p.done(tt)
	if g := p.git(); g.Name != "" || g.Email != "you@example.com" {
		t.Fatalf("after the name was cleared, Git in the setup has %q and %q", g.Name, g.Email)
	}
	if _, err := q.client(false).SetGit(ctx, lodge.GitOptions{Name: ptr("")}); err != nil {
		t.Fatal(err)
	}
	sameSetup(t, p, q)
}

// TestTheGitSwitchesTurnEachSetOnAndOff flips both switches.
func TestTheGitSwitchesTurnEachSetOnAndOff(t *testing.T) {
	p, q := newPerson(t), newPerson(t)
	p.setup("bat")
	q.setup("bat")
	p.look()
	tt := p.window()
	p.open(tt, "shell")
	click(t, tt, "Short Git commands")
	p.done(tt)
	if g := p.git(); !g.Aliases || g.Defaults {
		t.Fatalf("after the first switch: aliases %v, defaults %v", g.Aliases, g.Defaults)
	}
	if !isOn(tt, "Short Git commands") || isOn(tt, "Git defaults") {
		t.Error("after the change the switches do not show the setup: short commands on, defaults off")
	}
	click(t, tt, "Git defaults")
	p.done(tt)
	if g := p.git(); !g.Aliases || !g.Defaults {
		t.Fatalf("after the second switch: aliases %v, defaults %v", g.Aliases, g.Defaults)
	}
	ctx := context.Background()
	if _, err := q.client(false).SetGit(ctx, lodge.GitOptions{Aliases: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.client(false).SetGit(ctx, lodge.GitOptions{Defaults: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	sameSetup(t, p, q)

	click(t, tt, "Short Git commands")
	p.done(tt)
	if g := p.git(); g.Aliases || !g.Defaults {
		t.Fatalf("after the switch went off: aliases %v, defaults %v", g.Aliases, g.Defaults)
	}
}

// TestLookingAgainKeepsWhatYouTyped types a name and does not save it.
// The window looks again, as it does when it gets the focus back: the
// typed name stays, and the field that nobody touched follows the setup.
func TestLookingAgainKeepsWhatYouTyped(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	p.look()
	tt := p.window()
	p.open(tt, "shell")
	typeInto(t, tt, "Your name for Git", "Your Na")
	if _, err := p.client(false).SetGit(context.Background(), lodge.GitOptions{Email: ptr("you@example.com")}); err != nil {
		t.Fatal(err)
	}
	p.m.Refocused()
	p.done(tt)
	if got := p.m.forms.gitName.Peek(); got != "Your Na" {
		t.Errorf("the name field holds %q after a look, want what was typed", got)
	}
	if got := p.m.forms.gitEmail.Peek(); got != "you@example.com" {
		t.Errorf("the email field holds %q after a look, want the setup's", got)
	}
}

// TestTheShellIsCheckedOnlyOnRequest looks, opens the page and gets the
// focus back: no check. The button makes one, and a change of the setup
// takes its findings away.
func TestTheShellIsCheckedOnlyOnRequest(t *testing.T) {
	p := newPerson(t)
	p.setup("atuin", "fzf", "starship")
	p.write(".bashrc", p.read(".bashrc")+"\nalias ll='ls -l'\n")
	check := p.canned(&lodge.ShellReport{
		Tools:    []string{"atuin", "fzf", "starship", lodge.OwnLines},
		Keys:     []lodge.BoundKey{{Key: "Ctrl+R", Tool: "fzf", Also: []string{"atuin"}}, {Key: "Ctrl+T", Tool: "fzf"}},
		Compared: true,
		Clashes: []lodge.Clash{
			{Tool: "fzf", Kind: lodge.KindKey, Name: `\C-r`, Key: "Ctrl+R", Keymap: "emacs", YoursKind: lodge.KindKey, Yours: "readline reverse-search-history"},
			{Tool: lodge.OwnLines, Kind: lodge.KindFunction, Name: "brew", YoursKind: lodge.KindAlias, Yours: "brew --verbose"},
		},
		LostHooks: []lodge.LostHook{{Tool: "starship", Variable: "PROMPT_COMMAND", Command: "starship_precmd"}},
		Dropped:   []string{"atuin"},
		Inactive:  []string{lodge.OwnLines},
	}, nil)
	p.look()
	tt := p.window()
	p.open(tt, "shell")
	p.m.Refocused()
	p.done(tt)
	if check.calls != 0 {
		t.Fatalf("%d checks ran before anyone asked", check.calls)
	}
	hasAll(t, tt, "atuin and fzf: the one that loads later has it, and a check says which")

	click(t, tt, "Check your shell")
	p.done(tt)
	if check.calls != 1 {
		t.Fatalf("%d checks ran after the button, want 1", check.calls)
	}
	hasAll(t, tt,
		"fzf (atuin binds it too, and fzf loads later); your shell has it another way",
		"Your shell does not have these as the tool set them up",
		"Bash's reverse-search-history, not fzf's binding",
		"your alias, not Lodge's function",
		"starship_precmd (PROMPT_COMMAND)",
		"Your shell has nothing of atuin",
		"The lines of Lodge's own lines for brew and mise add nothing to a new shell",
	)

	// A look keeps the findings; a change of the setup takes them away.
	p.m.Refocused()
	p.done(tt)
	hasAll(t, tt, "Your shell has nothing of atuin")
	p.open(tt, "home")
	click(t, tt, "Save your edits")
	p.done(tt)
	p.open(tt, "shell")
	hasNone(t, tt, "Your shell has nothing of atuin")
	if check.calls != 1 {
		t.Errorf("%d checks ran, want 1", check.calls)
	}
}

// TestTheCheckSaysWhatItFound draws the other outcomes of a check.
func TestTheCheckSaysWhatItFound(t *testing.T) {
	for _, tc := range []struct {
		name   string
		report *lodge.ShellReport
		err    error
		want   []string
	}{
		{"a shell that has everything", &lodge.ShellReport{Tools: []string{"fzf", "starship", lodge.OwnLines}, Compared: true},
			nil, []string{"Your shell has everything that the tools of your setup set up: fzf and starship."}},
		{"a setup without shell lines", &lodge.ShellReport{Tools: []string{lodge.OwnLines}, Compared: true},
			nil, []string{"No tool of your setup adds lines to your shell"}},
		{"a ~/.bashrc without Lodge's line", &lodge.ShellReport{Tools: []string{"fzf", lodge.OwnLines}, NotLoaded: true},
			nil, []string{"~/.bashrc does not load Lodge's part", strings.TrimRight(lodge.Entry(".bashrc"), "\n")}},
		{"a shell that did not finish", nil, &lodge.ShellError{Yours: true, TimedOut: true},
			[]string{"A Bash with your startup files did not finish starting"}},
		{"another error", nil, errors.New("no bash"), []string{"No bash.", "The console has what Lodge ran."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPerson(t)
			p.setup("fzf", "starship")
			p.canned(tc.report, tc.err)
			p.look()
			tt := p.window()
			p.open(tt, "shell")
			click(t, tt, "Check your shell")
			p.done(tt)
			hasAll(t, tt, tc.want...)
		})
	}
}

// TestADryRunOfShellAndGitChangesNothing presses each control of the page
// in a window that was started with --dry-run. The check is the real
// engine's: a dry run starts no shell.
func TestADryRunOfShellAndGitChangesNothing(t *testing.T) {
	p := newPersonWith(t, Options{DryRun: true})
	p.setup("fzf")
	p.look()
	tt := p.window()
	p.open(tt, "shell")
	before := p.snapshot()
	dry := func(what string) {
		t.Helper()
		p.done(tt)
		if o := p.m.outcome; o == nil || o.Failed || !strings.HasPrefix(o.Headline, "Dry run: nothing was changed.") {
			t.Errorf("after %s the outcome is %+v, want a dry run", what, o)
		}
	}
	typeInto(t, tt, "Your name for Git", "Your Name")
	click(t, tt, "Save your name and email for Git")
	dry("the name")
	click(t, tt, "Short Git commands")
	dry("the short commands")
	click(t, tt, "Git defaults")
	dry("the defaults")
	click(t, tt, "Check your shell")
	p.done(tt)
	hasAll(t, tt, "Dry run: no shell was started.")
	if after := p.snapshot(); after != before {
		t.Errorf("a dry run changed the home:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if g := p.git(); g.Name != "" || g.Aliases || g.Defaults {
		t.Errorf("Git in the setup changed in a dry run: %+v", g)
	}
}

func TestKeepBashKeysFromTheWindow(t *testing.T) {
	ctx := t.Context()
	p, q := newPerson(t), newPerson(t)
	p.look()
	tt := p.window()
	if isOn(tt, "Keep Bash keys") {
		t.Fatal("the choice is on before starting a setup")
	}
	click(t, tt, "Keep Bash keys")
	click(t, tt, "Start a setup")
	p.done(tt)
	if _, err := q.client(false).Setup(ctx, lodge.SetupOptions{Starter: true, KeepBashKeys: ptr(true)}); err != nil {
		t.Fatal(err)
	}
	sameSetup(t, p, q)
	p.open(tt, "shell")
	scrollDown(t, tt, "Shell and Git")
	if !isOn(tt, "Keep Bash keys") {
		t.Fatal("the window did not show the setup's choice")
	}
	click(t, tt, "Keep Bash keys")
	p.done(tt)
	if isOn(tt, "Keep Bash keys") {
		t.Fatal("the window did not turn the choice off")
	}
	if _, err := q.client(false).SetKeepBashKeys(ctx, false); err != nil {
		t.Fatal(err)
	}
	sameSetup(t, p, q)
}

func TestADryRunOfKeepBashKeysFromTheWindowChangesNothing(t *testing.T) {
	p := newPersonWith(t, Options{DryRun: true})
	p.setup("fzf")
	before := p.setupFiles()
	p.look()
	tt := p.window()
	p.open(tt, "shell")
	click(t, tt, "Keep Bash keys")
	p.done(tt)
	hasAll(t, tt, "Turn Keep Bash keys on in your setup.")
	if !maps.Equal(before, p.setupFiles()) || p.status().KeepBashKeys {
		t.Fatal("a dry run changed the setup's choice or files")
	}
}

func TestARefocusHidesACheckMadeWithAnotherBashKeyChoice(t *testing.T) {
	p := newPerson(t)
	p.setup("atuin", "fzf")
	check := p.canned(&lodge.ShellReport{
		Compared: true,
		Tools:    []string{"fzf", "atuin"},
		Keys: []lodge.BoundKey{
			{Key: "Ctrl+R", Tool: "atuin"}, {Key: "Ctrl+T", Tool: "fzf"}, {Key: "Alt+C", Tool: "fzf"},
		},
	}, nil)
	p.look()
	tt := p.window()
	p.open(tt, "shell")
	click(t, tt, "Check your shell")
	p.done(tt)
	hasAll(t, tt, "Ctrl+R", "Ctrl+T", "Alt+C", "Your shell has everything")

	changeOutside := func(on bool) {
		t.Helper()
		if _, err := p.client(false).SetKeepBashKeys(t.Context(), on); err != nil {
			t.Fatal(err)
		}
		p.m.Refocused()
		p.done(tt)
		if isOn(tt, "Keep Bash keys") != on {
			t.Errorf("Keep Bash keys does not show %t", on)
		}
	}
	changeOutside(true)
	hasNone(t, tt, "Ctrl+R", "Ctrl+T", "Alt+C", "Your shell has everything")
	hasAll(t, tt, "Lodge shortcuts", "(if the key is free)")

	check.report = &lodge.ShellReport{Compared: true, KeepBashKeys: true, Tools: []string{lodge.BashKeysLines}}
	click(t, tt, "Check your shell")
	p.done(tt)
	hasNone(t, tt, "(if the key is free)")
	hasAll(t, tt, "No Lodge shortcuts to show.")
	changeOutside(false)
	hasNone(t, tt, "Lodge shortcuts", "No Lodge shortcuts to show.")
	hasAll(t, tt, "Keys that your tools bind", "Ctrl+R", "Ctrl+T", "Alt+C")
}
