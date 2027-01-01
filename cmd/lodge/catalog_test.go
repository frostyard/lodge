package lodge

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	sdk "github.com/frostyard/lodge/lodge"
)

func testCatalogTools() []sdk.CatalogTool {
	return []sdk.CatalogTool{
		{Name: "fzf", About: "Find files", Group: "shell", Installer: sdk.Brew, Starter: true, InSetup: true, Keys: []string{"Ctrl+R", "Ctrl+T"}, Shell: true},
		{Name: "starship", About: "A prompt", Group: "shell", Installer: sdk.Brew, Starter: true, Shell: true, Settings: ".config/lodge/starship.toml"},
		{Name: "jq", About: "Read JSON", Group: "files", Installer: sdk.Brew},
		{Name: "gh", About: "Use GitHub", Group: "git", Installer: sdk.Brew, Starter: true, Git: true},
		{Name: "node", About: "The Node.js runtime", Group: "languages", Installer: sdk.Mise, InSetup: true},
	}
}

func TestCatalogTextListsEachGroupAndMarksTheSetup(t *testing.T) {
	var out bytes.Buffer
	if err := writeCatalog(&out, testCatalogTools(), true); err != nil {
		t.Fatal(err)
	}
	const want = `Lodge's catalog has 5 tools. Your setup has 2 of them, marked *.

Shell
  * fzf       Find files  starter, binds Ctrl+R and Ctrl+T
    starship  A prompt    starter, a settings file

Files and text
    jq  Read JSON

Git
    gh  Use GitHub  starter, Git settings

Languages
  * node  The Node.js runtime  from mise

` + "`lodge install <tool>` puts a tool in your setup, and `lodge remove <tool>` takes one out.\n" +
		"You can also install formulae from Homebrew core or tools from the mise registry without Lodge's settings.\n"
	if out.String() != want {
		t.Fatalf("the catalog prints\n%s\nwant\n%s", out.String(), want)
	}
}

func TestCatalogTextSaysHowToStartWithoutASetup(t *testing.T) {
	tools := testCatalogTools()
	for i := range tools {
		tools[i].InSetup = false
	}
	var out bytes.Buffer
	if err := writeCatalog(&out, tools, false); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Lodge's catalog has 5 tools. You have no setup yet.\n",
		"\n    fzf       Find files  starter, binds Ctrl+R and Ctrl+T\n",
		"`lodge setup --starter` starts a setup with the 3 tools marked starter and Lodge's Git settings.\n",
		"`lodge setup --tools <tool>,<tool>` starts one with the tools you name.\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the catalog does not print %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "*") || strings.Contains(out.String(), "lodge install") {
		t.Errorf("the catalog marks a tool, or names a command that needs a setup:\n%s", out.String())
	}

	// A setup that has none of the catalog's tools.
	out.Reset()
	if err := writeCatalog(&out, tools, true); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "Lodge's catalog has 5 tools. Your setup has none of them.\n") {
		t.Errorf("the catalog prints\n%s", out.String())
	}
}

// TestCatalogDocumentHasEveryGroupAndList: a group without a tool is there
// with an empty list, and a tool without keys has an empty list of them.
func TestCatalogDocumentHasEveryGroupAndList(t *testing.T) {
	got, err := json.Marshal(newCatalogDocument(nil, false))
	if err != nil {
		t.Fatal(err)
	}
	const empty = `{"has_setup":false,"groups":[{"id":"shell","title":"Shell","tools":[]},{"id":"files","title":"Files and text","tools":[]},` +
		`{"id":"git","title":"Git","tools":[]},{"id":"system","title":"System and scripts","tools":[]},{"id":"languages","title":"Languages","tools":[]}]}`
	if string(got) != empty {
		t.Fatalf("the document of an empty catalog is\n%s\nwant\n%s", got, empty)
	}
	got, err = json.Marshal(newCatalogDocument(testCatalogTools(), true))
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		`{"has_setup":true,"groups":[{"id":"shell","title":"Shell","tools":[{"name":"fzf","about":"Find files","installer":"brew","starter":true,"in_setup":true,"keys":["Ctrl+R","Ctrl+T"],"shell":true,"git":false},`,
		`{"name":"starship","about":"A prompt","installer":"brew","starter":true,"in_setup":false,"keys":[],"shell":true,"git":false,"settings":".config/lodge/starship.toml"}]}`,
		`{"id":"system","title":"System and scripts","tools":[]}`,
		`{"name":"node","about":"The Node.js runtime","installer":"mise","starter":false,"in_setup":true,"keys":[],"shell":false,"git":false}`,
	} {
		if !strings.Contains(string(got), part) {
			t.Errorf("the document does not hold %s:\n%s", part, got)
		}
	}
}

func TestANewSetupNamesItsTools(t *testing.T) {
	res := &sdk.Result{Created: true, Commit: "0123456789abcdef", Subject: "Start the setup", Tools: []sdk.SetupTool{{Name: "bat"}, {Name: "node"}}}
	var out bytes.Buffer
	if err := writeResult(&out, "/home/you", res, "Started your setup in ~/.local/share/chezmoi."); err != nil {
		t.Fatal(err)
	}
	const want = "Started your setup in ~/.local/share/chezmoi.\nChange 0123456 in your setup repo: Start the setup\nIt has 2 tools: bat, node\n"
	if out.String() != want {
		t.Fatalf("the result prints\n%s\nwant\n%s", out.String(), want)
	}
	doc, err := json.Marshal(newResultDocument(res))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), `"tools":[{"name":"bat","package":"","installer":""},{"name":"node","package":"","installer":""}]`) {
		t.Errorf("the document does not list the tools:\n%s", doc)
	}

	// A dry run started nothing.
	out.Reset()
	if err := writeResult(&out, "/home/you", &sdk.Result{Created: true, DryRun: true, Tools: res.Tools}, "Would start a new setup."); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "Dry run: nothing was changed.\nWould start a new setup.\nIt would have 2 tools: bat, node\n" {
		t.Fatalf("the dry run prints\n%s", got)
	}

	// A setup without a tool, and a call that started no setup, name none.
	for _, res := range []*sdk.Result{
		{Created: true, Commit: "0123456789abcdef", Subject: "Start the setup"},
		{Commit: "0123456789abcdef", Subject: "Install bat", Tools: []sdk.SetupTool{{Name: "bat"}}},
	} {
		out.Reset()
		if err := writeResult(&out, "/home/you", res, "Done."); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "It has") {
			t.Errorf("the result names tools:\n%s", out.String())
		}
	}
}

func TestStatusNamesTheFilesOfAnotherRelease(t *testing.T) {
	st := &sdk.Status{Outdated: []string{"dot_config/exact_lodge/shell.bash"}}
	var out bytes.Buffer
	if err := writeStatus(&out, "/home/you", st, "/home/you/.local/share/chezmoi"); err != nil {
		t.Fatal(err)
	}
	const want = "\nAnother release of Lodge wrote these files of your setup repo, and this one writes them differently:\n" +
		"  dot_config/exact_lodge/shell.bash\n`lodge apply` writes them again from your choices.\n"
	if !strings.Contains(out.String(), want) || strings.Contains(out.String(), "This computer matches your setup") {
		t.Fatalf("status prints\n%s", out.String())
	}
	doc, err := json.Marshal(statusDocument(st, "/home/you/.local/share/chezmoi"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), `"clean":false`) || !strings.Contains(string(doc), `"outdated":["dot_config/exact_lodge/shell.bash"]`) {
		t.Errorf("the document is\n%s", doc)
	}
	doc, err = json.Marshal(statusDocument(&sdk.Status{}, ""))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), `"clean":true`) || !strings.Contains(string(doc), `"outdated":[]`) {
		t.Errorf("the document of a clean status is\n%s", doc)
	}
}
