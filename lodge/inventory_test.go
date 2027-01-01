package lodge_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

// misesOwn is mise's own config in a home: the file that `mise use -g`
// writes, and that Lodge only reads.
const misesOwn = ".config/mise/config.toml"

// brewInstalled returns the variable that tells the stand-in for Homebrew
// which formulae it installed.
func brewInstalled(formulae ...string) string {
	return "LODGE_TEST_BREW_INSTALLED=" + strings.Join(formulae, " ")
}

// TestStatusListsTheToolsThatAreNotInTheSetup checks the inventory: what
// Homebrew installed on request and what mise's own config asks for,
// against a setup with bat from Homebrew and node and deno from mise.
func TestStatusListsTheToolsThatAreNotInTheSetup(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat", "node", "deno")
	h.write(misesOwn, `[settings]
experimental = true

[tools]
svu = "3.4.4"
node = "22"
"aqua:openai/codex" = "0.150.1"
python = ["3.12", "3.13"]

[tools.usage]
version = "2"
os = ["linux"]
`)
	c := h.client(brewInstalled("bat", "sk", "htop", "owner/tap/thing", "deno"))
	before := h.everything()

	st, err := c.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	wantOutside := []lodge.InstalledTool{
		{Name: "aqua:openai/codex", Installer: lodge.Mise, Version: "0.150.1"},
		{Name: "htop", Installer: lodge.Brew, Keepable: true},
		{Name: "owner/tap/thing", Installer: lodge.Brew},
		{Name: "python", Installer: lodge.Mise, Keepable: true},
		{Name: "sk", Installer: lodge.Brew, Keepable: true},
		{Name: "svu", Installer: lodge.Mise, Version: "3.4.4", Keepable: true},
		{Name: "usage", Installer: lodge.Mise, Version: "2", Keepable: true},
	}
	if !slices.Equal(st.NotInSetup, wantOutside) {
		t.Fatalf("NotInSetup =\n%+v\nwant\n%+v", st.NotInSetup, wantOutside)
	}
	wantCopies := []lodge.SecondCopy{
		{Tool: "deno", Installer: lodge.Brew, Name: "deno"},
		{Tool: "node", Installer: lodge.Mise, Name: "node", Version: "22"},
	}
	if !slices.Equal(st.Copies, wantCopies) {
		t.Fatalf("Copies =\n%+v\nwant\n%+v", st.Copies, wantCopies)
	}
	if !st.Clean() {
		t.Fatalf("tools outside the setup made the status unclean: %+v", *st)
	}
	if after := h.everything(); after != before {
		t.Fatalf("Status changed the home directory:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if asked := h.asked(); !strings.Contains(asked, "brew list --formula --installed-on-request --full-name -1") {
		t.Fatalf("Status did not ask Homebrew for the formulae installed on request:\n%s", asked)
	}
}

// TestStatusHasNoInventoryWithoutInstallers checks a computer without
// Homebrew and without a config of mise's.
func TestStatusHasNoInventoryWithoutInstallers(t *testing.T) {
	h := setUp(t, "bat")
	h.without("brew")
	st, err := h.client(brewInstalled("sk")).Status(t.Context())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(st.NotInSetup) != 0 || len(st.Copies) != 0 {
		t.Fatalf("Status found %+v and %+v on a computer without Homebrew and without mise's config", st.NotInSetup, st.Copies)
	}
}

// TestStatusFailsWhenTheInventoryCannotBeRead checks that an answer Lodge
// did not get is an error, and not an empty list.
func TestStatusFailsWhenTheInventoryCannotBeRead(t *testing.T) {
	ctx := t.Context()
	// A setup without a tool from Homebrew: the question about the
	// formulae that someone asked for is then the only one to Homebrew.
	h := setUp(t, "node")
	if _, err := h.client("LODGE_TEST_LIST_FAIL=1").Status(ctx); err == nil || !strings.Contains(err.Error(), "ask Homebrew what it installed") {
		t.Fatalf("Status with a Homebrew that fails: %v, want an error that names the question", err)
	}
	h.write(misesOwn, "[tools\nsvu = 3\n")
	if _, err := h.Status(ctx); err == nil || !strings.Contains(err.Error(), "~/"+misesOwn) {
		t.Fatalf("Status with a config of mise's that is not TOML: %v, want an error that names the file", err)
	}
}

// TestAddToolKeepsAToolWithTheInstallerThatHoldsIt checks ADR-0011: the
// installer that holds a tool keeps it, and the order of ADR-0005 decides
// when both do. The setup starts with zoxide.
func TestAddToolKeepsAToolWithTheInstallerThatHoldsIt(t *testing.T) {
	ctx := t.Context()
	const bat = "Show a file with colours and line numbers"
	for name, tc := range map[string]struct {
		installed []string
		config    string
		ask       string
		opts      lodge.AddOptions
		want      lodge.SetupTool
		subject   string
		copies    []lodge.SecondCopy
		inChoices string
		// notInChoices is what .lodge.toml must not hold.
		notInChoices string
		notAsked     string
	}{
		"Homebrew installed it": {
			installed: []string{"sk"}, ask: "sk",
			want:    lodge.SetupTool{Name: "sk", Package: "sk", Installer: lodge.Brew},
			subject: "Keep sk with brew", inChoices: "[installer]\nsk = \"brew\"", notAsked: "mise registry",
		},
		"a Homebrew alias becomes the formula's name": {
			installed: []string{"sk"}, ask: "skim",
			want:    lodge.SetupTool{Name: "sk", Package: "sk", Installer: lodge.Brew},
			subject: "Keep sk with brew", inChoices: `tools = ["sk", "zoxide"]`,
		},
		"mise's own config asks for it, and Homebrew only knows it": {
			config: "svu = \"3.4.4\"\n", ask: "svu",
			want:    lodge.SetupTool{Name: "svu", Package: "svu", Installer: lodge.Mise, Version: "3.4.4"},
			subject: "Keep svu 3.4.4 with mise", inChoices: "[versions]\nsvu = \"3.4.4\"", notAsked: "mise registry",
			copies: []lodge.SecondCopy{{Tool: "svu", Installer: lodge.Mise, Name: "svu", Version: "3.4.4"}},
		},
		"a tool that mise's registry does not know": {
			config: "[tools.mytool]\nversion = \"1\"\n", ask: "mytool",
			want:    lodge.SetupTool{Name: "mytool", Package: "mytool", Installer: lodge.Mise, Version: "1"},
			subject: "Keep mytool 1 with mise", inChoices: "[installer]\nmytool = \"mise\"", notAsked: "mise registry",
			copies: []lodge.SecondCopy{{Tool: "mytool", Installer: lodge.Mise, Name: "mytool", Version: "1"}},
		},
		"the newest version is not written down": {
			config: "usage = \"latest\"\n", ask: "usage",
			want:    lodge.SetupTool{Name: "usage", Package: "usage", Installer: lodge.Mise, Version: "latest"},
			subject: "Keep usage latest with mise", inChoices: "[installer]\nusage = \"mise\"", notInChoices: "[versions]",
			copies: []lodge.SecondCopy{{Tool: "usage", Installer: lodge.Mise, Name: "usage", Version: "latest"}},
		},
		"both hold an everyday tool, so Homebrew keeps it": {
			installed: []string{"sk"}, config: "sk = \"14\"\n", ask: "sk",
			want:    lodge.SetupTool{Name: "sk", Package: "sk", Installer: lodge.Brew},
			subject: "Keep sk with brew", inChoices: "[installer]\nsk = \"brew\"",
			copies: []lodge.SecondCopy{{Tool: "sk", Installer: lodge.Mise, Name: "sk", Version: "14"}},
		},
		"both hold a language, so mise keeps it": {
			installed: []string{"deno"}, config: "deno = \"1.27\"\n", ask: "deno",
			want:    lodge.SetupTool{Name: "deno", Package: "deno", Installer: lodge.Mise, Version: "1.27"},
			subject: "Keep deno 1.27 with mise", inChoices: "[versions]\ndeno = \"1.27\"",
			copies: []lodge.SecondCopy{
				{Tool: "deno", Installer: lodge.Mise, Name: "deno", Version: "1.27"},
				{Tool: "deno", Installer: lodge.Brew, Name: "deno"},
			},
		},
		"the person's installer wins when both hold it": {
			installed: []string{"sk"}, config: "sk = \"14\"\n", ask: "skim", opts: lodge.AddOptions{With: lodge.Mise},
			want:    lodge.SetupTool{Name: "sk", Package: "sk", Installer: lodge.Mise, Version: "14"},
			subject: "Keep sk 14 with mise", inChoices: "[installer]\nsk = \"mise\"",
			copies: []lodge.SecondCopy{
				{Tool: "sk", Installer: lodge.Mise, Name: "sk", Version: "14"},
				{Tool: "sk", Installer: lodge.Brew, Name: "sk"},
			},
		},
		"a catalog tool that Homebrew installed": {
			installed: []string{"bat"}, ask: "bat",
			want:    lodge.SetupTool{Name: "bat", About: bat, Package: "bat", Installer: lodge.Brew},
			subject: "Keep bat with brew", inChoices: `tools = ["bat", "zoxide"]`,
		},
		"a catalog tool that only mise holds stays with mise": {
			config: "bat = \"0.27\"\n", ask: "bat",
			want:    lodge.SetupTool{Name: "bat", About: bat, Package: "bat", Installer: lodge.Mise, Version: "0.27"},
			subject: "Keep bat 0.27 with mise", inChoices: "[installer]\nbat = \"mise\"",
			copies: []lodge.SecondCopy{{Tool: "bat", Installer: lodge.Mise, Name: "bat", Version: "0.27"}},
		},
		"a catalog tool that both hold follows the catalog": {
			installed: []string{"bat"}, config: "bat = \"0.27\"\n", ask: "bat",
			want:    lodge.SetupTool{Name: "bat", About: bat, Package: "bat", Installer: lodge.Brew},
			subject: "Keep bat with brew", inChoices: `tools = ["bat", "zoxide"]`,
			copies: []lodge.SecondCopy{{Tool: "bat", Installer: lodge.Mise, Name: "bat", Version: "0.27"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := setUp(t, "zoxide")
			if tc.config != "" {
				h.write(misesOwn, "[tools]\n"+tc.config)
			}
			config := tc.config
			c := h.client(brewInstalled(tc.installed...))
			h.asked()

			res, err := c.AddTool(ctx, tc.ask, tc.opts)
			if err != nil {
				t.Fatalf("AddTool %s: %v", tc.ask, err)
			}
			if res.Tool == nil || *res.Tool != tc.want {
				t.Fatalf("Tool = %+v, want %+v", res.Tool, tc.want)
			}
			if !slices.Equal(res.Copies, tc.copies) {
				t.Fatalf("Copies = %+v, want %+v", res.Copies, tc.copies)
			}
			if res.Subject != tc.subject || h.git("log", "-1", "--format=%s") != tc.subject {
				t.Fatalf("the commit is %q, want %q", res.Subject, tc.subject)
			}
			if got, want := h.git("log", "-1", "--format=%(trailers:key=Lodge-Change,valueonly)"), "install "+tc.want.Name; got != want {
				t.Fatalf("the commit's trailer is %q, want %q", got, want)
			}
			mustContain(t, ".lodge.toml", h.git("show", "HEAD:.lodge.toml"), tc.inChoices)
			if tc.notInChoices != "" {
				mustNotContain(t, ".lodge.toml", h.git("show", "HEAD:.lodge.toml"), tc.notInChoices)
			}
			if asked := h.asked(); tc.notAsked != "" && strings.Contains(asked, tc.notAsked) {
				t.Fatalf("%q was asked:\n%s", tc.notAsked, asked)
			}
			brewfile, mise := h.read(".config/lodge/Brewfile"), h.read(".config/mise/conf.d/lodge.toml")
			if tc.want.Installer == lodge.Brew {
				mustContain(t, "the Brewfile", brewfile, `brew "`+tc.want.Package+`"`)
				mustNotContain(t, "mise's list", mise, tc.want.Package)
			} else {
				mustContain(t, "mise's list", mise, tc.want.Package+` = "`+tc.want.Version+`"`)
				mustNotContain(t, "the Brewfile", brewfile, `"`+tc.want.Package+`"`)
			}
			if config != "" && h.read(misesOwn) != "[tools]\n"+config {
				t.Fatalf("AddTool changed mise's own config:\n%s", h.read(misesOwn))
			}

			// The kept tool is in the setup now: the status has it as a
			// tool, lists its copies, and no longer lists it as outside.
			st, err := c.Status(ctx)
			if err != nil {
				t.Fatalf("Status: %v", err)
			}
			if !st.Clean() {
				t.Fatalf("the home does not match its setup: %+v", *st)
			}
			if !slices.Contains(st.Tools, tc.want) {
				t.Fatalf("Status has the tools %+v, want %+v among them", st.Tools, tc.want)
			}
			if len(st.NotInSetup) != 0 {
				t.Fatalf("Status still lists %+v as not in the setup", st.NotInSetup)
			}
			if !sameCopies(st.Copies, tc.copies) {
				t.Fatalf("Status lists the copies %+v, want %+v", st.Copies, tc.copies)
			}

			// Undo takes the tool out of the setup again.
			if _, err := c.Undo(ctx); err != nil {
				t.Fatalf("Undo: %v", err)
			}
			mustNotContain(t, ".lodge.toml", h.git("show", "HEAD:.lodge.toml"), `"`+tc.want.Name+`"`)
		})
	}
}

// sameCopies compares two lists of copies without their order.
func sameCopies(a, b []lodge.SecondCopy) bool {
	if len(a) != len(b) {
		return false
	}
	for _, c := range a {
		if !slices.Contains(b, c) {
			return false
		}
	}
	return true
}

// TestAddToolRefusesWhatItCannotKeep checks that a tool nobody holds, or
// one that Lodge cannot write down, changes nothing.
func TestAddToolRefusesWhatItCannotKeep(t *testing.T) {
	ctx := t.Context()
	for name, tc := range map[string]struct {
		installed []string
		config    string
		ask       string
		opts      lodge.AddOptions
		notHere   *lodge.NotInstalledError
		noChange  bool
		want      string
	}{
		"nobody holds it": {
			ask: "htop", notHere: &lodge.NotInstalledError{Tool: "htop"},
			want: "htop is not on this computer: Homebrew has not installed it, and ~/.config/mise/config.toml does not ask for it",
		},
		"Homebrew knows it and has not installed it": {
			installed: []string{"htop"}, ask: "sk", notHere: &lodge.NotInstalledError{Tool: "sk"},
			want: "sk is not on this computer",
		},
		"the installer the person named does not hold it": {
			config: "svu = \"3\"\n", ask: "svu", opts: lodge.AddOptions{With: lodge.Brew},
			notHere: &lodge.NotInstalledError{Tool: "svu", With: lodge.Brew}, want: "Homebrew has not installed svu on this computer",
		},
		"mise's config does not ask for it": {
			installed: []string{"sk"}, ask: "sk", opts: lodge.AddOptions{With: lodge.Mise},
			notHere: &lodge.NotInstalledError{Tool: "sk", With: lodge.Mise}, want: "~/.config/mise/config.toml does not ask for sk",
		},
		"the setup has it": {
			installed: []string{"zoxide"}, ask: "zoxide", noChange: true, want: "zoxide is already in your setup",
		},
		"the setup has it from the other installer": {
			config: "zoxide = \"0.9\"\n", ask: "zoxide", opts: lodge.AddOptions{With: lodge.Mise}, noChange: true,
			want: "zoxide is already in your setup",
		},
		"a mise tool that is named by its backend": {
			config: "\"aqua:openai/codex\" = \"1\"\n", ask: "aqua:openai/codex", want: "Lodge does not take names written that way",
		},
		"a formula name written with a tap": {
			installed: []string{"owner/tap/thing"}, ask: "owner/tap/thing", want: "Lodge does not take names written that way",
		},
		"not a name": {
			ask: "Two Words", want: `"Two Words" is not a tool name`,
		},
		"more than one version": {
			config: "python = [\"3.12\", \"3.13\"]\n", ask: "python", want: "in a way that is not one version",
		},
		"not an installer": {
			installed: []string{"sk"}, ask: "sk", opts: lodge.AddOptions{With: "apt"}, want: `"apt" is not an installer`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := setUp(t, "zoxide")
			if tc.config != "" {
				h.write(misesOwn, "[tools]\n"+tc.config)
			}
			before := h.everything()
			for _, c := range []*lodge.Client{
				h.client(brewInstalled(tc.installed...)),
				h.clientWith(func(o *lodge.Options) { o.DryRun = true }, brewInstalled(tc.installed...)),
			} {
				_, err := c.AddTool(ctx, tc.ask, tc.opts)
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("AddTool %s: %v, want an error with %q", tc.ask, err, tc.want)
				}
				var notHere *lodge.NotInstalledError
				if got := errors.As(err, &notHere); got != (tc.notHere != nil) || (got && *notHere != *tc.notHere) {
					t.Fatalf("AddTool %s: %#v, want %#v", tc.ask, err, tc.notHere)
				}
				if errors.Is(err, lodge.ErrNoChange) != tc.noChange {
					t.Fatalf("AddTool %s: %v, want ErrNoChange: %v", tc.ask, err, tc.noChange)
				}
			}
			if after := h.everything(); after != before {
				t.Fatalf("a refused AddTool changed the home directory:\nbefore:\n%s\nafter:\n%s", before, after)
			}
		})
	}
}

// TestAddToolInstallsNothingNew checks what the install script gets: the
// kept tool joins the list, and the script runs once.
func TestAddToolInstallsNothingNew(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "zoxide")
	h.write(misesOwn, "[tools]\nsvu = \"3.4.4\"\n")
	c := h.client(brewInstalled("sk"))

	if _, err := c.AddTool(ctx, "sk", lodge.AddOptions{}); err != nil {
		t.Fatalf("AddTool sk: %v", err)
	}
	installs := h.installs()
	mustContain(t, "the installers' record", installs, `brew "sk"`)
	mustContain(t, "the installers' record", installs, "--no-upgrade")
	if n := strings.Count(installs, "brew bundle"); n != 1 {
		t.Fatalf("the install script called Homebrew %d times, want 1:\n%s", n, installs)
	}
	if _, err := c.AddTool(ctx, "svu", lodge.AddOptions{}); err != nil {
		t.Fatalf("AddTool svu: %v", err)
	}
	mustContain(t, "the installers' record", h.installs(), `svu = "3.4.4"`)
}

// TestADryRunOfAToolKeptChangesNothing checks that a dry run of AddTool
// reports the change and the copies, and writes nothing.
func TestADryRunOfAToolKeptChangesNothing(t *testing.T) {
	h := setUp(t, "zoxide")
	h.write(misesOwn, "[tools]\nsk = \"14\"\n")
	before := h.everything()
	dry := h.clientWith(func(o *lodge.Options) { o.DryRun = true }, brewInstalled("sk"))

	res, err := dry.AddTool(t.Context(), "skim", lodge.AddOptions{})
	mustBeDry(t, "AddTool", res, err, "Keep sk with brew", ".config/lodge/Brewfile", ".config/lodge/shell.bash", lodge.InstallScript)
	if want := (lodge.SetupTool{Name: "sk", Package: "sk", Installer: lodge.Brew}); res.Tool == nil || *res.Tool != want {
		t.Fatalf("Tool = %+v, want %+v", res.Tool, want)
	}
	if want := []lodge.SecondCopy{{Tool: "sk", Installer: lodge.Mise, Name: "sk", Version: "14"}}; !slices.Equal(res.Copies, want) {
		t.Fatalf("Copies = %+v, want %+v", res.Copies, want)
	}
	if after := h.everything(); after != before {
		t.Fatalf("a dry run of AddTool changed the home directory:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// TestAKeptToolReachesTheSecondComputer checks that a tool kept on one
// computer is installed on the next, by the installer that kept it.
func TestAKeptToolReachesTheSecondComputer(t *testing.T) {
	ctx := t.Context()
	a := setUp(t, "zoxide")
	a.write(misesOwn, "[tools]\nsvu = \"3.4.4\"\n")
	c := a.client(brewInstalled("sk"))
	for _, tool := range []string{"sk", "svu"} {
		if _, err := c.AddTool(ctx, tool, lodge.AddOptions{}); err != nil {
			t.Fatalf("AddTool %s: %v", tool, err)
		}
	}

	b := newHome(t)
	if _, err := b.Setup(ctx, lodge.SetupOptions{From: a.source}); err != nil {
		t.Fatalf("Setup on the second computer: %v", err)
	}
	installs := b.installs()
	mustContain(t, "the second computer's installs", installs, `brew "sk"`)
	mustContain(t, "the second computer's installs", installs, `svu = "3.4.4"`)
	if b.exists(misesOwn) {
		t.Fatal("the second computer got mise's own config, which is not in the setup")
	}
	b.mustBeClean()
}
