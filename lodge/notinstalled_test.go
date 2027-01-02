package lodge_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/frostyard/lodge/internal/testhome"
	"github.com/frostyard/lodge/lodge"
)

// lose makes the stand-in for installer forget a tool, as an uninstall
// with that installer does.
func (h *home) lose(installer, tool string) {
	h.t.Helper()
	if err := testhome.Lose(h.log, installer, tool); err != nil {
		h.t.Fatal(err)
	}
}

// notInstalled returns the names of the tools that Status lists as not
// installed.
func (h *home) notInstalled(c *lodge.Client) []string {
	h.t.Helper()
	st, err := c.Status(h.t.Context())
	if err != nil {
		h.t.Fatalf("Status: %v", err)
	}
	if st.Clean() != (len(st.NotInstalled) == 0) {
		h.t.Fatalf("Clean() = %v with NotInstalled = %+v", st.Clean(), st.NotInstalled)
	}
	return names(st.NotInstalled)
}

func names(tools []lodge.SetupTool) []string {
	out := []string{}
	for _, t := range tools {
		out = append(out, t.Name)
	}
	return out
}

// TestStatusListsAToolThatItsInstallerLost uninstalls a tool of the setup
// behind Lodge's back, once with each installer. Status then lists the
// tool and the computer does not match its setup; a dry run of Apply says
// that the install script would run and Bash files would be prepared, but
// changes nothing; Apply runs the
// script although the two lists did not change, and the computer matches
// again.
func TestStatusListsAToolThatItsInstallerLost(t *testing.T) {
	for _, tc := range []struct {
		installer, tool, call string
	}{
		{lodge.Brew, "bat", "brew bundle --no-upgrade"},
		{lodge.Mise, "node", "mise install"},
	} {
		t.Run(tc.installer, func(t *testing.T) {
			ctx := t.Context()
			h := setUp(t, "bat", "ripgrep", "node", "deno")
			if got := h.notInstalled(h.Client); len(got) != 0 {
				t.Fatalf("after the setup, NotInstalled = %v", got)
			}
			h.installs()

			h.lose(tc.installer, tc.tool)
			if got := h.notInstalled(h.Client); !slices.Equal(got, []string{tc.tool}) {
				t.Fatalf("NotInstalled = %v, want %s", got, tc.tool)
			}

			before := h.everything()
			dry, err := h.dry().Apply(ctx)
			if err != nil {
				t.Fatalf("dry run of Apply: %v", err)
			}
			want := []string{aliasesBash, envBash, functionsBash, lodge.InstallScript}
			if !slices.Equal(dry.Would, want) {
				t.Errorf("the dry run would write %q, want %q", dry.Would, want)
			}
			if h.everything() != before {
				t.Fatal("the dry run changed something")
			}

			head := h.head()
			res, err := h.Apply(ctx)
			if err != nil {
				t.Fatalf("Apply: %v", err)
			}
			if len(res.NotInstalled) != 0 {
				t.Errorf("after Apply, Result.NotInstalled = %+v", res.NotInstalled)
			}
			if got := h.installs(); !strings.Contains(got, tc.call) {
				t.Errorf("Apply did not call the installer again; the stand-ins recorded:\n%s", got)
			}
			if h.head() != head {
				t.Error("Apply made a commit in the setup repo")
			}
			h.mustBeClean()

			// With nothing lost, Apply does not run the script again.
			if _, err := h.Apply(ctx); err != nil {
				t.Fatalf("second Apply: %v", err)
			}
			if got := h.installs(); got != "" {
				t.Errorf("an Apply with every tool installed called an installer:\n%s", got)
			}
		})
	}
}

// TestAFormulaInstalledForAnotherCountsAsInstalled holds that Status asks
// Homebrew for every formula, not only the ones someone asked for:
// `brew bundle` installs nothing for a formula that is there as a
// dependency.
func TestAFormulaInstalledForAnotherCountsAsInstalled(t *testing.T) {
	h := setUp(t, "bat", "ripgrep")
	h.lose(lodge.Brew, "bat")
	if got := h.notInstalled(h.client("LODGE_TEST_BREW_DEPENDENCIES=bat")); len(got) != 0 {
		t.Errorf("NotInstalled = %v for a formula that is installed as a dependency", got)
	}
	// The formula that someone asked for is not enough for the other.
	if got := h.notInstalled(h.client("LODGE_TEST_BREW_DEPENDENCIES=fd")); !slices.Equal(got, []string{"bat"}) {
		t.Errorf("NotInstalled = %v, want bat", got)
	}
}

// TestStatusAsksOnlyTheInstallersOfTheSetup checks the questions: one to
// Homebrew about every formula when the setup takes a tool from Homebrew,
// and one to mise when it takes a tool from mise. mise is asked without
// the network, in the home directory: a config of another folder must not
// change its answer.
func TestStatusAsksOnlyTheInstallersOfTheSetup(t *testing.T) {
	const (
		allFormulae = "brew list --formula --full-name -1\n"
		misesTools  = "mise ls --current --json (MISE_OFFLINE=1, in home)\n"
	)
	for _, tc := range []struct {
		name  string
		tools []string
		want  []string
		not   []string
	}{
		{"a tool from each", []string{"bat", "node"}, []string{allFormulae, misesTools}, nil},
		{"Homebrew only", []string{"bat"}, []string{allFormulae}, []string{"mise ls"}},
		{"mise only", []string{"node"}, []string{misesTools}, []string{allFormulae}},
		{"no tool", nil, nil, []string{allFormulae, "mise ls"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := setUp(t, tc.tools...)
			h.asked()
			h.mustBeClean()
			asked := h.asked()
			for _, want := range tc.want {
				if strings.Count(asked, want) != 1 {
					t.Errorf("Status asked %q %d times, want once; it asked:\n%s", want, strings.Count(asked, want), asked)
				}
			}
			for _, not := range tc.not {
				mustNotContain(t, "the questions", asked, not)
			}
		})
	}
}

// TestAnInstallerThatCannotAnswerStopsStatus holds that a failed question
// is an error, and never an empty list: an empty list would say that every
// tool is gone.
func TestAnInstallerThatCannotAnswerStopsStatus(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat", "node")
	for env, want := range map[string]string{
		"LODGE_TEST_LIST_FAIL=1": "ask Homebrew what it",
		"LODGE_TEST_LS_FAIL=1":   "ask mise what it holds",
	} {
		if _, err := h.client(env).Status(ctx); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Status with %s: %v, want an error with %q", env, err, want)
		}
		before := h.everything()
		if _, err := h.client(env).Apply(ctx); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Apply with %s: %v, want an error with %q", env, err, want)
		}
		if h.everything() != before {
			t.Errorf("Apply with %s changed something", env)
		}
	}
}

// TestApplySaysWhatIsStillNotInstalled takes Homebrew off the computer.
// The install script then skips Homebrew's tools, so Apply reports them,
// and the computer does not match its setup.
func TestApplySaysWhatIsStillNotInstalled(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat", "node")
	h.lose(lodge.Brew, "bat")
	h.without(lodge.Brew)
	h.installs()

	res, err := h.Apply(ctx)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := names(res.NotInstalled); !slices.Equal(got, []string{"bat"}) {
		t.Errorf("Result.NotInstalled = %v, want bat", got)
	}
	mustContain(t, "the script's output", res.ScriptOutput, "Homebrew is not installed")
	if got := h.notInstalled(h.Client); !slices.Equal(got, []string{"bat"}) {
		t.Errorf("Status.NotInstalled = %v, want bat", got)
	}
	// Each Apply tries again.
	if res, err = h.Apply(ctx); err != nil || len(res.NotInstalled) != 1 {
		t.Errorf("second Apply: %+v (%v), want bat still not installed", res, err)
	}
}

// TestAChangeInstallsWhatWasLostToo holds that every call that applies
// runs the script for a lost tool, not only Apply: here a call that
// changes neither list.
func TestAChangeInstallsWhatWasLostToo(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat", "node")
	h.lose(lodge.Mise, "node")
	h.installs()
	if _, err := h.SetGit(ctx, lodge.GitOptions{Name: ptr("Test Person")}); err != nil {
		t.Fatalf("SetGit: %v", err)
	}
	mustContain(t, "the installers' record", h.installs(), "mise install")
	h.mustBeClean()
}

// TestAnAnswerOfMisesThatIsNotJSONStopsStatus holds that Lodge does not
// read an answer it does not understand as "nothing is installed".
func TestAnAnswerOfMisesThatIsNotJSONStopsStatus(t *testing.T) {
	h := setUp(t, "node")
	_, err := h.client("LODGE_TEST_LS_ANSWER=mise 2099 prints a table").Status(t.Context())
	if err == nil || !strings.Contains(err.Error(), "read what mise holds") {
		t.Fatalf("Status: %v, want an error that says the answer could not be read", err)
	}
}

// TestAToolIsInstalledOnlyWhenItsOwnInstallerHoldsIt: the copy that the
// other installer holds does not make a tool installed. The install script
// installs with the setup's installer, and that one has nothing.
func TestAToolIsInstalledOnlyWhenItsOwnInstallerHoldsIt(t *testing.T) {
	h := setUp(t, "bat", "node")
	h.lose(lodge.Brew, "bat")
	const misesAnswer = `LODGE_TEST_LS_ANSWER={"bat":[{"installed":true}],"node":[{"installed":true}]}`
	if got := h.notInstalled(h.client(misesAnswer)); !slices.Equal(got, []string{"bat"}) {
		t.Errorf("NotInstalled = %v with mise holding bat, want bat: the setup takes it from Homebrew", got)
	}

	h = setUp(t, "bat", "node")
	h.lose(lodge.Mise, "node")
	if got := h.notInstalled(h.client(brewInstalled("node"))); !slices.Equal(got, []string{"node"}) {
		t.Errorf("NotInstalled = %v with Homebrew holding node, want node: the setup takes it from mise", got)
	}
}

// TestForgettingTheScriptKeepsTheRecordOfTheFiles: the apply for a lost
// tool takes only the install script out of chezmoi's record. With the
// record of the files gone, chezmoi could not tell a Lodge file that was
// changed by hand from a file that it never wrote.
func TestForgettingTheScriptKeepsTheRecordOfTheFiles(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat", "node")
	h.lose(lodge.Brew, "bat")
	if _, err := h.Apply(ctx); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	h.appendTo(".config/lodge/shell.bash", "export EDITED_BY_HAND=1\n")
	st, err := h.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !slices.Equal(st.Edited, []string{".config/lodge/shell.bash"}) || len(st.Existing) != 0 {
		t.Errorf("Status has Edited = %v and Existing = %v, want shell.bash under Edited only", st.Edited, st.Existing)
	}
}
