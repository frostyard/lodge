package lodge_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

func TestInstallChoosesTheInstallerAndTheVersion(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	choices := func() string { return h.git("show", "HEAD:.lodge.toml") }
	install := func(tool string, opts lodge.InstallOptions, subject string) *lodge.Result {
		t.Helper()
		res, err := h.Install(ctx, tool, opts)
		if err != nil {
			t.Fatalf("Install %s %+v: %v", tool, opts, err)
		}
		if res.Subject != subject || h.git("log", "-1", "--format=%s") != subject {
			t.Fatalf("Install %s %+v made the commit %q, want %q", tool, opts, res.Subject, subject)
		}
		return res
	}

	// The catalog's installer, when the person names none.
	res := install("bat", lodge.InstallOptions{}, "Install bat")
	if res.Tool == nil || res.Tool.Name != "bat" || res.Tool.Installer != lodge.Brew || res.Tool.Version != "" {
		t.Fatalf("Tool = %+v, want bat from Homebrew without a version", res.Tool)
	}
	mustNotContain(t, ".lodge.toml", choices(), "[installer]")
	mustContain(t, "the Brewfile", h.read(".config/lodge/Brewfile"), `brew "bat"`)

	// The person's installer wins over the catalog's (ADR-0005, step 1).
	res = install("bat", lodge.InstallOptions{With: lodge.Mise}, "Install bat latest with mise")
	if res.Tool.Installer != lodge.Mise || res.Tool.Version != "latest" {
		t.Fatalf("Tool = %+v, want bat from mise at latest", res.Tool)
	}
	mustContain(t, ".lodge.toml", choices(), "[installer]\nbat = \"mise\"")
	mustContain(t, "mise's list", h.read(".config/mise/conf.d/lodge.toml"), `bat = "latest"`)
	mustNotContain(t, "the Brewfile", h.read(".config/lodge/Brewfile"), `brew "bat"`)

	// Asking for what the setup has changes nothing.
	head := h.head()
	if _, err := h.Install(ctx, "bat", lodge.InstallOptions{With: lodge.Mise}); !errors.Is(err, lodge.ErrNoChange) {
		t.Fatalf("Install of the same choice: %v, want ErrNoChange", err)
	}
	if _, err := h.Install(ctx, "bat", lodge.InstallOptions{}); !errors.Is(err, lodge.ErrNoChange) {
		t.Fatalf("Install without options of a tool in the setup: %v, want ErrNoChange", err)
	}

	// What Lodge refuses, before it changes anything.
	for name, opts := range map[string]lodge.InstallOptions{
		"only mise takes a version": {With: lodge.Brew, Version: "1"},
		"is not an installer":       {With: "apt"},
	} {
		if _, err := h.Install(ctx, "bat", opts); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("Install bat %+v: %v, want an error that says %q", opts, err, name)
		}
	}
	if h.head() != head {
		t.Fatal("a refused or unchanged Install made a commit")
	}

	// A version, for a tool that mise installs.
	install("node", lodge.InstallOptions{Version: "22"}, "Install node 22 with mise")
	mustContain(t, ".lodge.toml", choices(), "[versions]\nnode = \"22\"")
	mustContain(t, "mise's list", h.read(".config/mise/conf.d/lodge.toml"), `node = "22"`)

	// Back to the catalog's choices: the file holds only what differs.
	install("bat", lodge.InstallOptions{With: lodge.Brew}, "Install bat with brew")
	install("node", lodge.InstallOptions{Version: "lts"}, "Install node lts with mise")
	mustNotContain(t, ".lodge.toml", choices(), "[installer]")
	mustNotContain(t, ".lodge.toml", choices(), "[versions]")

	// Undo takes back a change of installer like any other change.
	install("bat", lodge.InstallOptions{With: lodge.Mise}, "Install bat latest with mise")
	if _, err := h.Undo(ctx); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	mustContain(t, "the Brewfile", h.read(".config/lodge/Brewfile"), `brew "bat"`)
	h.mustBeClean()
}

func TestRemoveSaysWhichInstallerHoldsTheTool(t *testing.T) {
	h := setUp(t, "node")
	res, err := h.Remove(t.Context(), "node")
	if err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if res.Tool == nil || res.Tool.Installer != lodge.Mise || res.Tool.Package != "node" || res.Tool.Version != "lts" {
		t.Fatalf("Tool = %+v, want node as mise held it", res.Tool)
	}
}

func TestStatusListsEachToolWithItsInstaller(t *testing.T) {
	h := setUp(t, "node", "bat")
	st, err := h.Status(t.Context())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	var got []string
	for _, tool := range st.Tools {
		if tool.About == "" || tool.Package == "" {
			t.Fatalf("%+v has no description or no package name", tool)
		}
		got = append(got, tool.Name+" "+tool.Installer+" "+tool.Version)
	}
	if want := []string{"bat brew ", "node mise lts"}; !slices.Equal(got, want) {
		t.Fatalf("Tools = %q, want %q", got, want)
	}
}

// TestTheInstallScriptsOutputReachesThePerson: a line that an installer
// prints, on either stream, goes to Options.Output while the script runs
// and is in the result.
func TestTheInstallScriptsOutputReachesThePerson(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	var out bytes.Buffer
	withOutput := func(o *lodge.Options) { o.Output = &out }

	res, err := h.clientWith(withOutput).Install(ctx, "bat", lodge.InstallOptions{})
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	for _, line := range []string{"brew stand-in: on standard output\n", "brew stand-in: on standard error\n"} {
		mustContain(t, "Options.Output", out.String(), line)
		mustContain(t, "Result.ScriptOutput", res.ScriptOutput, line)
	}

	out.Reset()
	if _, err := h.clientWith(withOutput, "LODGE_TEST_FAIL=1").Install(ctx, "zoxide", lodge.InstallOptions{}); err == nil {
		t.Fatal("Install with a failing Homebrew returned no error")
	}
	mustContain(t, "Options.Output of a failed install", out.String(), "brew: stand-in failure\n")
}

func TestEntryIsTheLineThatSetupWrites(t *testing.T) {
	h := setUp(t)
	for _, rel := range []string{".bashrc", ".gitconfig"} {
		if entry := lodge.Entry(rel); entry == "" || h.read(rel) != entry {
			t.Fatalf("Entry(%q) = %q, and Setup wrote %q", rel, entry, h.read(rel))
		}
	}
	if entry := lodge.Entry(".zshrc"); entry != "" {
		t.Fatalf("Entry(.zshrc) = %q, want nothing: Lodge has no entry there", entry)
	}
}
