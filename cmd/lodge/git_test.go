package lodge

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	sdk "github.com/frostyard/lodge/lodge"
)

func testGitSettings() *sdk.GitSettings {
	return &sdk.GitSettings{
		Name:    "A Name",
		Aliases: true,
		AliasSet: []sdk.GitSetting{
			{Key: "alias.st", Value: "status"},
			{Key: "alias.branches", Value: "branch -vv"},
		},
		DefaultSet: []sdk.GitSetting{{Key: "init.defaultBranch", Value: "main"}},
		Tools: []sdk.ToolGitSettings{
			{Tool: "gh", Settings: []sdk.GitSetting{{Key: "credential.https://github.com.helper", Value: "x"}}},
			{Tool: "git-delta", Settings: []sdk.GitSetting{{Key: "core.pager", Value: "y"}, {Key: "delta.navigate", Value: "true"}}},
		},
	}
}

// TestGitTextShowsEachSetOnAndOff writes the settings with one set on, one
// off and two tools, and then the other way round without a tool.
func TestGitTextShowsEachSetOnAndOff(t *testing.T) {
	var out bytes.Buffer
	if err := writeGit(&out, testGitSettings()); err != nil {
		t.Fatal(err)
	}
	const want = "Git in your setup:\n" +
		"  Name      A Name\n" +
		"  Email     not set\n" +
		"  Aliases   on\n" +
		"  Defaults  off\n" +
		"\n" +
		"The aliases are on: 2 short names for Git commands.\n" +
		"  git st        status\n" +
		"  git branches  branch -vv\n" +
		"\n" +
		"The defaults are off. `lodge git --defaults on` adds these 1 setting:\n" +
		"  init.defaultBranch = main\n" +
		"\n" +
		"Your tools add:\n" +
		"  gh         credential.https://github.com.helper\n" +
		"  git-delta  core.pager, delta.navigate\n" +
		"\n" +
		"A line of your own in ~/.gitconfig wins over any of these.\n"
	if got := out.String(); got != want {
		t.Fatalf("writeGit wrote\n%s\nwant\n%s", got, want)
	}

	g := testGitSettings()
	g.Name, g.Email, g.Aliases, g.Defaults, g.Tools = "", "a@example.org", false, true, nil
	out.Reset()
	if err := writeGit(&out, g); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, part := range []string{
		"  Name      not set\n  Email     a@example.org\n  Aliases   off\n  Defaults  on\n",
		"The aliases are off. `lodge git --aliases on` adds these 2 short names for Git commands:\n  git st ",
		"The defaults are on: 1 setting.\n  init.defaultBranch = main\n",
	} {
		if !strings.Contains(got, part) {
			t.Errorf("writeGit did not write %q:\n%s", part, got)
		}
	}
	if strings.Contains(got, "Your tools add") {
		t.Errorf("writeGit names tools for a setup whose tools bring no Git settings:\n%s", got)
	}
}

func TestGitHeadlineSaysWhatTheSetupHolds(t *testing.T) {
	res := &sdk.Result{Git: &sdk.GitSettings{Name: "A Name", Aliases: true}}
	if got, want := gitHeadline(res), "Git in your setup: name A Name, no email, aliases on, defaults off."; got != want {
		t.Fatalf("gitHeadline = %q, want %q", got, want)
	}
	res = &sdk.Result{DryRun: true, Git: &sdk.GitSettings{Email: "a@example.org", Defaults: true}}
	if got, want := gitHeadline(res), "Git in your setup would be: no name, email a@example.org, aliases off, defaults on."; got != want {
		t.Fatalf("gitHeadline of a dry run = %q, want %q", got, want)
	}
}

func TestOnOrOffTakesTwoWords(t *testing.T) {
	for value, want := range map[string]bool{"on": true, "off": false} {
		if got, err := onOrOff("aliases", value); err != nil || got != want {
			t.Errorf("onOrOff(%q) = %v, %v", value, got, err)
		}
	}
	for _, value := range []string{"", "true", "On", "yes"} {
		_, err := onOrOff("aliases", value)
		if err == nil || !strings.Contains(err.Error(), `--aliases takes "on" or "off"`) {
			t.Errorf("onOrOff(%q): %v, want an error that names the flag and the two words", value, err)
		}
	}
}

// TestGitDocumentHasEveryList: a list is empty, not null, when it has no
// entry.
func TestGitDocumentHasEveryList(t *testing.T) {
	got, err := json.Marshal(newGitDocument(&sdk.GitSettings{}))
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"name":"","email":"","aliases":{"on":false,"settings":[]},"defaults":{"on":false,"settings":[]},"tools":[]}`
	if string(got) != want {
		t.Fatalf("the document of empty settings is\n%s\nwant\n%s", got, want)
	}
	got, err = json.Marshal(newGitDocument(testGitSettings()))
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		`"name":"A Name"`, `"aliases":{"on":true,"settings":[{"key":"alias.st","value":"status"},`,
		`"defaults":{"on":false,"settings":[{"key":"init.defaultBranch","value":"main"}]}`,
		`"tools":[{"tool":"gh","settings":[{"key":"credential.https://github.com.helper","value":"x"}]},{"tool":"git-delta",`,
	} {
		if !strings.Contains(string(got), part) {
			t.Errorf("the document does not hold %s:\n%s", part, got)
		}
	}
}
