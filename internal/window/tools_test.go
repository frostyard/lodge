package window

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/frostyard/lodge/internal/testhome"
	"github.com/frostyard/lodge/lodge"
)

// open shows the page with the ID id, as a click in the rail does.
func (p *person) open(tt *ui.Tester, id string) {
	p.t.Helper()
	p.m.shell.Select(id)
	tt.Frame()
}

// tool returns the tool named name as the setup holds it.
func (p *person) tool(name string) (lodge.SetupTool, bool) {
	p.t.Helper()
	for _, t := range p.status().Tools {
		if t.Name == name {
			return t, true
		}
	}
	return lodge.SetupTool{}, false
}

// TestToolsShowsTheCatalogByGroup opens Tools: every group and every tool
// of the catalog is there, and a switch is on for a tool of the setup.
func TestToolsShowsTheCatalogByGroup(t *testing.T) {
	p := newPerson(t)
	p.setup("bat", "node")
	p.look()
	tt := p.window()
	p.open(tt, "tools")
	hasAll(t, tt, "2 tools in your setup", "Any other tool", "Use a Homebrew core formula or a name from the mise registry")
	for _, g := range lodge.Groups() {
		hasAll(t, tt, g.Title)
	}
	tools, err := p.client(false).CatalogTools(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) == 0 {
		t.Fatal("the catalog is empty")
	}
	for _, tool := range tools {
		if !tt.HasExactText(tool.Name) || !tt.HasText(tool.About) {
			t.Errorf("the page does not show %s with %q", tool.Name, tool.About)
		}
		if got, want := tt.Checked(switchLabel(tool.Name)), tool.Name == "bat" || tool.Name == "node"; got != want {
			t.Errorf("the switch of %s is on: %v, want %v", tool.Name, got, want)
		}
	}
}

// TestASwitchInstallsAndRemovesATool flips a switch on and off, and
// compares the files with those of `lodge install` and `lodge remove`.
func TestASwitchInstallsAndRemovesATool(t *testing.T) {
	p, q := newPerson(t), newPerson(t)
	p.setup("bat")
	q.setup("bat")
	p.look()
	tt := p.window()
	p.open(tt, "tools")

	click(t, tt, switchLabel("fzf"))
	p.done(tt)
	hasAll(t, tt, "fzf is in your setup. Homebrew installs it.", "2 tools in your setup")
	if !tt.Checked(switchLabel("fzf")) {
		t.Error("the switch of fzf is off after the install")
	}
	if _, ok := p.tool("fzf"); !ok {
		t.Fatal("the setup does not have fzf after the switch")
	}
	if !strings.Contains(p.installs(), `brew "fzf"`) {
		t.Errorf("Homebrew was not asked for fzf:\n%s", p.installs())
	}
	if _, err := q.client(false).Install(context.Background(), "fzf", lodge.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	sameSetup(t, p, q)

	click(t, tt, switchLabel("fzf"))
	p.done(tt)
	hasAll(t, tt, "Removed fzf from your setup. If it is installed, `brew uninstall fzf` in a terminal uninstalls it.")
	if tt.Checked(switchLabel("fzf")) {
		t.Error("the switch of fzf is on after the removal")
	}
	if _, ok := p.tool("fzf"); ok {
		t.Fatal("the setup still has fzf")
	}
	if _, err := q.client(false).Remove(context.Background(), "fzf"); err != nil {
		t.Fatal(err)
	}
	sameSetup(t, p, q)
}

// TestInstallingAnyOtherTool types the name of a tool outside the catalog,
// once for Homebrew and once for mise at a version.
func TestInstallingAnyOtherTool(t *testing.T) {
	p, q := newPerson(t), newPerson(t)
	p.setup("bat")
	q.setup("bat")
	p.look()
	tt := p.window()
	p.open(tt, "tools")

	typeInto(t, tt, "The tool's name", " htop ")
	click(t, tt, "Install it")
	p.done(tt)
	hasAll(t, tt, "htop is in your setup. Homebrew installs it.", "Outside the catalog")
	if got, ok := p.tool("htop"); !ok || got.Installer != lodge.Brew {
		t.Fatalf("the setup has htop as %+v (%v), want Homebrew's", got, ok)
	}

	// Homebrew has svu too, and Lodge would choose it: the form's choice
	// of mise decides.
	p.m.forms.tool.Set("svu")
	p.m.forms.toolWith.Set(2)
	p.m.forms.toolVersion.Set("3")
	tt.Frame()
	click(t, tt, "Install it")
	p.done(tt)
	if got, ok := p.tool("svu"); !ok || got.Installer != lodge.Mise || got.Version != "3" {
		t.Fatalf("the setup has svu as %+v (%v), want mise's at version 3", got, ok)
	}
	hasAll(t, tt, "svu is in your setup. mise installs it, at version 3.")

	ctx := context.Background()
	if _, err := q.client(false).Install(ctx, "htop", lodge.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.client(false).Install(ctx, "svu", lodge.InstallOptions{With: lodge.Mise, Version: "3"}); err != nil {
		t.Fatal(err)
	}
	sameSetup(t, p, q)

	click(t, tt, "Remove htop from your setup")
	p.done(tt)
	if _, ok := p.tool("htop"); ok {
		t.Error("the setup still has htop")
	}
}

// TestAnUnknownToolSaysSo types a name that no installer has.
func TestAnUnknownToolSaysSo(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	p.look()
	tt := p.window()
	p.open(tt, "tools")
	before := p.snapshot()
	typeInto(t, tt, "The tool's name", "no-such-tool")
	click(t, tt, "Install it")
	p.done(tt)
	if o := p.m.outcome; o == nil || !o.Failed || !strings.Contains(o.Headline, "no-such-tool is not in the catalog") {
		t.Fatalf("the outcome is %+v, want a failure that names the tool", o)
	}
	if after := p.snapshot(); after != before {
		t.Errorf("an install that failed changed the home:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// TestKeepingAToolOfThisComputer opens the list of the tools that
// Homebrew holds outside the setup, and keeps one.
func TestKeepingAToolOfThisComputer(t *testing.T) {
	const installed = "LODGE_TEST_BREW_INSTALLED=htop owner/tap/thing"
	p, q := newPersonWith(t, Options{}, installed), newPersonWith(t, Options{}, installed)
	p.setup("bat")
	q.setup("bat")
	p.look()
	tt := p.window()
	p.open(tt, "tools")
	hasAll(t, tt, "2 more tools on this computer")
	hasNone(t, tt, "owner/tap/thing")
	click(t, tt, "2 more tools on this computer")
	tt.Frame()
	hasAll(t, tt, "owner/tap/thing", "Lodge does not keep a tool by this kind of name")
	before := strings.Count(p.installs(), "brew bundle")
	click(t, tt, "Keep htop in your setup")
	p.done(tt)
	hasAll(t, tt, "htop is in your setup. Homebrew keeps installing it.", "1 more tool on this computer")
	if got, ok := p.tool("htop"); !ok || got.Installer != lodge.Brew {
		t.Fatalf("the setup has htop as %+v (%v), want Homebrew's", got, ok)
	}
	if after := strings.Count(p.installs(), "brew bundle"); after != before+1 {
		t.Errorf("Homebrew's bundle ran %d times after the button, want %d", after, before+1)
	}
	if _, err := q.client(false).AddTool(context.Background(), "htop", lodge.AddOptions{}); err != nil {
		t.Fatal(err)
	}
	sameSetup(t, p, q)
}

// TestKeepingAToolStaysWithMise keeps a tool that mise's own config asks
// for. Homebrew has a formula of that name, and an install would take it:
// keeping stays with mise, at the version of mise's config.
func TestKeepingAToolStaysWithMise(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	p.write(".config/mise/config.toml", "[tools]\nsvu = \"3.4.4\"\n")
	p.look()
	tt := p.window()
	hasAll(t, tt, "Tools outside your setup", "svu 3.4.4 (mise)", "Lodge may install a tool when you keep it.")
	hasNone(t, tt, "Each is installed here")
	if strings.Contains(p.installs(), "mise install") {
		t.Fatal("the test home has already run a mise install")
	}
	p.open(tt, "tools")
	click(t, tt, "1 more tool on this computer")
	tt.Frame()
	hasAll(t, tt, "mise, version 3.4.4")
	click(t, tt, "Keep svu in your setup")
	p.done(tt)
	if !strings.Contains(p.installs(), "mise install\n") {
		t.Error("keeping svu did not run mise install")
	}
	for _, missing := range p.status().NotInstalled {
		if missing.Name == "svu" {
			t.Error("svu is still not installed after keeping it")
		}
	}
	if got, ok := p.tool("svu"); !ok || got.Installer != lodge.Mise || got.Version != "3.4.4" {
		t.Fatalf("the setup has svu as %+v (%v), want mise's at version 3.4.4", got, ok)
	}
	hasAll(t, tt, "svu is in your setup. mise keeps installing it, at version 3.4.4.", "mise's own config asks for svu 3.4.4 too")
}

// TestTheFilterNarrowsTheCatalog types into the search field.
func TestTheFilterNarrowsTheCatalog(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	p.look()
	tt := p.window()
	p.open(tt, "tools")
	typeInto(t, tt, "Find a tool", "STARSHIP")
	tt.Frame()
	if !tt.HasExactText("starship") || tt.HasExactText("fzf") {
		t.Errorf("the filter did not narrow the catalog to starship; the page shows:\n%s", strings.Join(tt.Texts(), "\n"))
	}
	p.m.forms.toolFilter.Set("no tool has these words")
	tt.Frame()
	hasAll(t, tt, "The catalog has no such tool")
}

// TestToolsNamesAToolThatIsNotInstalled loses a tool of the setup.
func TestToolsNamesAToolThatIsNotInstalled(t *testing.T) {
	p := newPerson(t)
	p.setup("bat", "fzf")
	if err := testhome.Lose(p.log, "brew", "bat"); err != nil {
		t.Fatal(err)
	}
	p.look()
	tt := p.window()
	p.open(tt, "tools")
	hasAll(t, tt, "Not installed on this computer. Home brings it in line.")
	if !tt.Checked(switchLabel("bat")) {
		t.Error("the switch of a tool that is not installed is off: it is in the setup")
	}
}

// TestToolsNeedsASetup opens Tools on a computer without a setup.
func TestToolsNeedsASetup(t *testing.T) {
	p := newPerson(t)
	p.look()
	tt := p.window()
	p.open(tt, "tools")
	hasAll(t, tt, "There is no setup here yet", "You choose tools in a setup.")
	hasNone(t, tt, "Any other tool")
	click(t, tt, "Go to Home")
	tt.Frame()
	hasAll(t, tt, "Start a new setup")
}

// TestADryRunOfToolsChangesNothing presses each control of Tools that
// changes a setup, in a window that was started with --dry-run.
func TestADryRunOfToolsChangesNothing(t *testing.T) {
	p := newPersonWith(t, Options{DryRun: true}, "LODGE_TEST_BREW_INSTALLED=htop")
	p.setup("bat", "sk")
	p.look()
	tt := p.window()
	p.open(tt, "tools")
	before := p.snapshot()
	dry := func(what string) {
		t.Helper()
		p.done(tt)
		if o := p.m.outcome; o == nil || o.Failed || !strings.HasPrefix(o.Headline, "Dry run: nothing was changed.") {
			t.Errorf("after %s the outcome is %+v, want a dry run", what, o)
		}
	}
	click(t, tt, switchLabel("fzf"))
	dry("the switch of fzf")
	click(t, tt, switchLabel("bat"))
	dry("the switch of bat")
	click(t, tt, "Remove sk from your setup")
	dry("Remove")
	typeInto(t, tt, "The tool's name", "deno")
	click(t, tt, "Install it")
	dry("Install it")
	click(t, tt, "1 more tool on this computer")
	tt.Frame()
	click(t, tt, "Keep htop in your setup")
	dry("Keep")
	if after := p.snapshot(); after != before {
		t.Errorf("a dry run changed the home:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	names := []string{}
	for _, tool := range p.status().Tools {
		names = append(names, tool.Name)
	}
	if !slices.Equal(names, []string{"bat", "sk"}) {
		t.Errorf("the setup has %v after a dry run, want bat and sk", names)
	}
}

func TestMissingMiseIsReportedAfterInstallAndOnHome(t *testing.T) {
	p := newPerson(t)
	p.setup()
	if err := os.Remove(filepath.Join(filepath.Dir(p.home), "bin", "mise")); err != nil {
		t.Fatal(err)
	}
	p.look()
	tt := p.window()
	p.open(tt, "tools")
	click(t, tt, switchLabel("node"))
	p.done(tt)
	hasAll(t, tt, "node is in your setup but is not installed.", "Not installed on this computer: mise is missing.", lodge.MiseInstallAdvice)
	p.open(tt, "home")
	hasAll(t, tt, "These tools of your setup are not installed on this computer", "node lts (mise)", lodge.MiseInstallAdvice)
	hasNone(t, tt, "This computer matches your setup")
}
