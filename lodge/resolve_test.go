package lodge_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/frostyard/lodge/internal/testhome"
	"github.com/frostyard/lodge/lodge"
)

// asked returns the questions the stand-ins were asked since the last
// call, and forgets them.
func (h *home) asked() string {
	h.t.Helper()
	path := h.log + ".asked"
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		h.t.Fatal(err)
	}
	return string(data)
}

// without takes an installer's stand-in off the PATH: the computer does
// not have that installer.
func (h *home) without(installer string) {
	h.t.Helper()
	if err := os.Remove(filepath.Join(filepath.Dir(h.log), "bin", installer)); err != nil {
		h.t.Fatal(err)
	}
}

// TestInstallAsksTheInstallersForAToolOutsideTheCatalog checks the order
// of ADR-0005 for a tool that the catalog does not have. The stand-ins
// know sk (alias skim), svu and deno in both installers, htop and
// python@3.13 in Homebrew only, and usage in mise only; deno is a language.
func TestInstallAsksTheInstallersForAToolOutsideTheCatalog(t *testing.T) {
	ctx := t.Context()
	for name, tc := range map[string]struct {
		ask       string
		opts      lodge.InstallOptions
		want      lodge.SetupTool
		subject   string
		notAsked  string
		inChoices string
	}{
		"an everyday tool that both have comes from Homebrew": {
			ask: "sk", want: lodge.SetupTool{Name: "sk", Package: "sk", Installer: lodge.Brew},
			subject: "Install sk", inChoices: "[installer]\nsk = \"brew\"",
		},
		"a Homebrew alias becomes the formula's name": {
			ask: "skim", want: lodge.SetupTool{Name: "sk", Package: "sk", Installer: lodge.Brew},
			subject: "Install sk", inChoices: `tools = ["sk"]`,
		},
		"a formula with a version in its name": {
			ask: "python@3.13", want: lodge.SetupTool{Name: "python@3.13", Package: "python@3.13", Installer: lodge.Brew},
			subject: "Install python@3.13", inChoices: "[installer]\n\"python@3.13\" = \"brew\"",
		},
		"a language comes from mise, and Homebrew is not asked": {
			ask: "deno", want: lodge.SetupTool{Name: "deno", Package: "deno", Installer: lodge.Mise, Version: "latest"},
			subject: "Install deno", notAsked: "brew", inChoices: "[installer]\ndeno = \"mise\"",
		},
		"a tool that only mise has comes from mise": {
			ask: "usage", want: lodge.SetupTool{Name: "usage", Package: "usage", Installer: lodge.Mise, Version: "latest"},
			subject: "Install usage", inChoices: "[installer]\nusage = \"mise\"",
		},
		"the person's installer wins, and only it is asked": {
			ask: "svu", opts: lodge.InstallOptions{With: lodge.Mise, Version: "3"},
			want:    lodge.SetupTool{Name: "svu", Package: "svu", Installer: lodge.Mise, Version: "3"},
			subject: "Install svu 3 with mise", notAsked: "brew", inChoices: "[versions]\nsvu = \"3\"",
		},
		"the person's installer is Homebrew": {
			ask: "deno", opts: lodge.InstallOptions{With: lodge.Brew},
			want:    lodge.SetupTool{Name: "deno", Package: "deno", Installer: lodge.Brew},
			subject: "Install deno with brew", notAsked: "mise", inChoices: "[installer]\ndeno = \"brew\"",
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := setUp(t)
			h.asked()
			res, err := h.Install(ctx, tc.ask, tc.opts)
			if err != nil {
				t.Fatalf("Install %s: %v", tc.ask, err)
			}
			if res.Tool == nil || *res.Tool != tc.want {
				t.Fatalf("Tool = %+v, want %+v", res.Tool, tc.want)
			}
			if res.Subject != tc.subject || h.git("log", "-1", "--format=%s") != tc.subject {
				t.Fatalf("the commit is %q, want %q", res.Subject, tc.subject)
			}
			if got, want := h.git("log", "-1", "--format=%(trailers:key=Lodge-Change,valueonly)"), "install "+tc.want.Name; got != want {
				t.Fatalf("the commit's trailer is %q, want %q", got, want)
			}
			mustContain(t, ".lodge.toml", h.git("show", "HEAD:.lodge.toml"), tc.inChoices)
			if asked := h.asked(); tc.notAsked != "" && strings.Contains(asked, tc.notAsked+" ") {
				t.Fatalf("%s was asked:\n%s", tc.notAsked, asked)
			}
			brewfile, mise := h.read(".config/lodge/Brewfile"), h.read(".config/mise/conf.d/lodge.toml")
			if tc.want.Installer == lodge.Brew {
				mustContain(t, "the Brewfile", brewfile, `brew "`+tc.want.Package+`"`)
				mustNotContain(t, "mise's list", mise, tc.want.Package)
			} else {
				mustContain(t, "mise's list", mise, tc.want.Package+` = "`+tc.want.Version+`"`)
				mustNotContain(t, "the Brewfile", brewfile, tc.want.Package)
			}
			h.mustBeClean()
		})
	}
}

// TestInstallRefusesAToolThatNoInstallerHas checks that a name nobody
// knows changes nothing, and that the error says who was asked.
func TestInstallRefusesAToolThatNoInstallerHas(t *testing.T) {
	ctx := t.Context()
	for name, tc := range map[string]struct {
		ask     string
		opts    lodge.InstallOptions
		without []string
		want    string
		asked   []string
	}{
		"nobody has it": {
			ask: "no-such-tool", want: "no-such-tool is not in the catalog, and neither Homebrew nor mise has a tool of that name",
			asked: []string{lodge.Brew, lodge.Mise},
		},
		"the chosen installer does not have it": {
			ask: "htop", opts: lodge.InstallOptions{With: lodge.Mise}, want: "mise has no tool named htop", asked: []string{lodge.Mise},
		},
		"Homebrew does not have it, and it was chosen": {
			ask: "usage", opts: lodge.InstallOptions{With: lodge.Brew}, want: "Homebrew has no formula named usage", asked: []string{lodge.Brew},
		},
		"the chosen installer is not on this computer": {
			ask: "htop", opts: lodge.InstallOptions{With: lodge.Brew}, without: []string{lodge.Brew},
			want: "Homebrew is not on this computer, so Lodge cannot ask it for htop",
		},
		"only mise is here, and it does not have it": {
			ask: "htop", without: []string{lodge.Brew}, want: "htop is not in the catalog, and mise has no tool of that name",
			asked: []string{lodge.Mise},
		},
		"no installer is on this computer": {
			ask: "htop", without: []string{lodge.Brew, lodge.Mise},
			want: "htop is not in the catalog, and neither Homebrew nor mise is on this computer to ask",
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := setUp(t)
			for _, installer := range tc.without {
				h.without(installer)
			}
			before := h.everything()
			_, err := h.Install(ctx, tc.ask, tc.opts)
			var unknown *lodge.UnknownToolError
			if !errors.As(err, &unknown) || err.Error() != tc.want {
				t.Fatalf("Install %s: %v, want an UnknownToolError that says %q", tc.ask, err, tc.want)
			}
			if unknown.Tool != tc.ask || !slices.Equal(unknown.Asked, tc.asked) {
				t.Fatalf("the error names %q and %v, want %q and %v", unknown.Tool, unknown.Asked, tc.ask, tc.asked)
			}
			if after := h.everything(); after != before {
				t.Fatalf("a refused Install changed something:\n%s\nwant\n%s", after, before)
			}
		})
	}

	// A name that is not a tool's name reaches no installer.
	h := setUp(t)
	h.asked()
	if _, err := h.Install(ctx, "Not/A Tool", lodge.InstallOptions{}); err == nil || !strings.Contains(err.Error(), "is not a tool name") {
		t.Fatalf("Install of a bad name: %v, want an error that says so", err)
	}
	if asked := h.asked(); asked != "" {
		t.Fatalf("a bad name was passed to an installer:\n%s", asked)
	}
}

// TestOnlyMiseIsHere checks step 5 of the order on a computer without
// Homebrew: mise installs the everyday tool.
func TestOnlyMiseIsHere(t *testing.T) {
	h := setUp(t)
	h.without(lodge.Brew)
	res, err := h.Install(t.Context(), "sk", lodge.InstallOptions{})
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if res.Tool.Installer != lodge.Mise {
		t.Fatalf("Tool = %+v, want sk from mise", res.Tool)
	}
}

// TestAToolOutsideTheCatalogLivesInTheSetup checks that the answer is kept
// in .lodge.toml: a second computer installs the tool the same way without
// asking, and the tool can change, go and come back like any other.
func TestAToolOutsideTheCatalogLivesInTheSetup(t *testing.T) {
	ctx := t.Context()
	a := setUp(t, "bat")
	for _, tool := range []string{"skim", "usage"} {
		if _, err := a.Install(ctx, tool, lodge.InstallOptions{}); err != nil {
			t.Fatalf("Install %s: %v", tool, err)
		}
	}
	st, err := a.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	want := []lodge.SetupTool{
		{Name: "bat", About: "Show a file with colours and line numbers", Package: "bat", Installer: lodge.Brew},
		{Name: "sk", Package: "sk", Installer: lodge.Brew},
		{Name: "usage", Package: "usage", Installer: lodge.Mise, Version: "latest"},
	}
	if !slices.Equal(st.Tools, want) || !st.Clean() {
		t.Fatalf("Status = %+v, want the tools %+v and a clean status", st, want)
	}

	// A second computer whose installers know nothing: Lodge must not ask
	// who has a tool. It does ask what they hold, before and after the
	// install script (rule 71).
	b := newHome(t)
	nothing := []string{"LODGE_TEST_FORMULAE=", "LODGE_TEST_REGISTRY="}
	if _, err := b.client(nothing...).Setup(ctx, lodge.SetupOptions{From: a.source}); err != nil {
		t.Fatalf("Setup on the second computer: %v", err)
	}
	asked := b.asked()
	for _, question := range []string{"brew info", "mise registry"} {
		mustNotContain(t, "the second computer's questions", asked, question)
	}
	for _, question := range []string{"brew list --formula --full-name -1\n", "mise ls --current --json (MISE_OFFLINE=1, in home)\n"} {
		if got := strings.Count(asked, question); got != 2 {
			t.Fatalf("the second computer asked %q %d times, want before and after the install script; it asked:\n%s", question, got, asked)
		}
	}
	for _, rel := range []string{".config/lodge/Brewfile", ".config/mise/conf.d/lodge.toml"} {
		if a.read(rel) != b.read(rel) {
			t.Fatalf("%s differs on the second computer:\n%s\nwant\n%s", rel, b.read(rel), a.read(rel))
		}
	}

	// A version, for the tool from mise only. The setup says who installs
	// the tool, so Lodge asks nobody: this works on a computer whose
	// installers do not know the name.
	a.asked()
	if res, err := a.client(nothing...).Install(ctx, "usage", lodge.InstallOptions{Version: "2"}); err != nil || res.Tool.Version != "2" {
		t.Fatalf("Install usage at version 2: %+v, %v", res, err)
	}
	asked = a.asked()
	for _, question := range []string{"brew info", "mise registry"} {
		mustNotContain(t, "the questions for a new version of a tool in the setup", asked, question)
	}
	if _, err := a.Install(ctx, "sk", lodge.InstallOptions{Version: "14"}); err == nil || !strings.Contains(err.Error(), "only mise takes a version") {
		t.Fatalf("a version for a Homebrew tool: %v, want a refusal", err)
	}
	// The same again changes nothing, under either name.
	for _, tool := range []string{"sk", "skim"} {
		if _, err := a.Install(ctx, tool, lodge.InstallOptions{}); !errors.Is(err, lodge.ErrNoChange) {
			t.Fatalf("Install %s again: %v, want ErrNoChange", tool, err)
		}
	}

	// Remove takes the tool and its installer out; Undo brings both back.
	res, err := a.Remove(ctx, "sk")
	if err != nil || res.Tool == nil || res.Tool.Installer != lodge.Brew {
		t.Fatalf("Remove sk: %+v, %v", res, err)
	}
	mustNotContain(t, ".lodge.toml", a.git("show", "HEAD:.lodge.toml"), "sk")
	mustNotContain(t, "the Brewfile", a.read(".config/lodge/Brewfile"), "sk")
	if _, err := a.Undo(ctx); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	mustContain(t, ".lodge.toml", a.git("show", "HEAD:.lodge.toml"), `sk = "brew"`)
	mustContain(t, "the Brewfile", a.read(".config/lodge/Brewfile"), `brew "sk"`)
	a.mustBeClean()
}

// TestSetupTakesToolsOutsideTheCatalog checks that a new setup resolves
// its tools the way Install does.
func TestSetupTakesToolsOutsideTheCatalog(t *testing.T) {
	ctx := t.Context()
	h := newHome(t)
	dry := h.dry()
	before := h.everything()
	res, err := dry.Setup(ctx, lodge.SetupOptions{Tools: []string{"bat", "skim", "deno"}})
	if err != nil || !res.DryRun {
		t.Fatalf("a dry run of Setup: %+v, %v", res, err)
	}
	if after := h.everything(); after != before {
		t.Fatalf("a dry run that asked the installers changed something:\n%s\nwant\n%s", after, before)
	}

	if _, err := h.Setup(ctx, lodge.SetupOptions{Tools: []string{"bat", "skim", "deno"}}); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	choices := h.git("show", "HEAD:.lodge.toml")
	mustContain(t, ".lodge.toml", choices, `tools = ["bat", "deno", "sk"]`)
	mustContain(t, ".lodge.toml", choices, "[installer]\ndeno = \"mise\"\nsk = \"brew\"")
	mustContain(t, "the Brewfile", h.read(".config/lodge/Brewfile"), "brew \"bat\"\nbrew \"sk\"\n")
	mustContain(t, "mise's list", h.read(".config/mise/conf.d/lodge.toml"), `deno = "latest"`)
	h.mustBeClean()

	for name, tools := range map[string][]string{
		"a tool nobody has":            {"bat", "no-such-tool"},
		"one tool under two names":     {"skim", "sk"},
		"a name that is not a tool's":  {"../bat"},
		"a catalog tool named twice":   {"bat", "bat"},
		"an empty name among the rest": {"bat", ""},
	} {
		other := newHome(t)
		if _, err := other.Setup(ctx, lodge.SetupOptions{Tools: tools}); err == nil {
			t.Fatalf("Setup with %s (%v) succeeded", name, tools)
		}
		// A refused Setup may leave its empty lock file, and nothing else.
		if other.exists(".local/share/chezmoi") || other.exists(".bashrc") || other.exists(".config") || other.installs() != "" {
			t.Fatalf("a refused Setup with %s changed the home:\n%s", name, other.everything())
		}
	}
}

// TestShellLinesComeInCatalogOrder checks that the catalog, not the
// alphabet, orders the shell lines: Atuin's come after fzf's, so Ctrl+R is
// Atuin's, and zoxide's come last.
func TestShellLinesComeInCatalogOrder(t *testing.T) {
	h := setUp(t, "atuin", "direnv", "fzf", "node", "starship", "zoxide")
	shell := h.read(".config/lodge/shell.bash")
	last := -1
	for _, mark := range []string{"\n# mise\n", "\n# starship\n", "\n# fzf\n", "\n# direnv\n", "\n# atuin\n", "\n# zoxide\n"} {
		at := strings.Index(shell, mark)
		if at < 0 {
			t.Fatalf("shell.bash has no %q:\n%s", strings.TrimSpace(mark), shell)
		}
		if at < last {
			t.Fatalf("%q is out of order in shell.bash:\n%s", strings.TrimSpace(mark), shell)
		}
		last = at
	}
}

// TestLodgeSaysWhichProgramIsMissing checks that a computer without
// chezmoi or Git gets one clear error, before anything changes.
func TestLodgeSaysWhichProgramIsMissing(t *testing.T) {
	ctx := t.Context()
	for program, edit := range map[string]func(*lodge.Options){
		"no-such-chezmoi": func(o *lodge.Options) { o.Chezmoi = "no-such-chezmoi" },
		"no-such-git":     func(o *lodge.Options) { o.Git = "no-such-git" },
	} {
		h := newHome(t)
		c := h.clientWith(edit)
		before := h.everything()
		_, errSetup := c.Setup(ctx, lodge.SetupOptions{})
		_, errStatus := c.Status(ctx)
		for _, err := range []error{errSetup, errStatus} {
			var missing *lodge.MissingProgramError
			if !errors.As(err, &missing) || missing.Program != program {
				t.Fatalf("without %s: %v, want a MissingProgramError that names it", program, err)
			}
		}
		if after := h.everything(); after != before {
			t.Fatalf("a call without %s changed something:\n%s\nwant\n%s", program, after, before)
		}
	}
}

// TestLodgeFindsItsProgramsOnThePathItGivesThem checks that Lodge starts
// chezmoi and Git from the PATH of Options.Env, not from the PATH of its
// own process. The window adds Homebrew's folder to the first only: a
// window that the desktop started has a PATH without it.
func TestLodgeFindsItsProgramsOnThePathItGivesThem(t *testing.T) {
	ctx := t.Context()
	chezmoi, err := testhome.Chezmoi()
	if err != nil {
		t.Fatal(err)
	}
	h := newHome(t)
	bin := t.TempDir()
	if err := os.Symlink(chezmoi, filepath.Join(bin, "chezmoi")); err != nil {
		t.Fatal(err)
	}
	env := slices.Clone(h.env)
	env[0] = "PATH=" + bin + ":" + strings.TrimPrefix(env[0], "PATH=")
	c := h.clientWith(func(o *lodge.Options) { o.Chezmoi, o.Env = "", env })

	// This process finds no program at all.
	t.Setenv("PATH", t.TempDir())

	if _, err := c.Setup(ctx, lodge.SetupOptions{}); err != nil {
		t.Fatalf("Setup with the programs on the PATH of Options.Env only: %v", err)
	}
	status, err := c.Status(ctx)
	if err != nil {
		t.Fatalf("Status with the programs on the PATH of Options.Env only: %v", err)
	}
	if !status.Clean() {
		t.Fatalf("after Setup: %+v, want a computer that matches its setup", status)
	}
	if _, err := c.Apply(ctx); err != nil {
		t.Fatalf("Apply with the programs on the PATH of Options.Env only: %v", err)
	}
}
