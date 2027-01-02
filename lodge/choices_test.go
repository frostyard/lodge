package lodge

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func mustCatalog(t *testing.T) catalog {
	t.Helper()
	cat, err := loadCatalog()
	if err != nil {
		t.Fatalf("the catalog does not load: %v", err)
	}
	return cat
}

func TestParseChoicesRejectsAKeyItDoesNotKnow(t *testing.T) {
	_, err := parseChoices([]byte("version = 1\ntools = []\nfuture = 'some value'\n\n[git]\nsigning = true\n"))
	var unknown *UnknownSettingError
	if !errors.As(err, &unknown) || !reflect.DeepEqual(unknown.Keys, []string{"future", "git.signing"}) {
		t.Fatalf("parseChoices: %v, want an unknown setting error naming both keys", err)
	}
	if strings.Contains(err.Error(), "some value") {
		t.Fatalf("parseChoices included the setting's value: %v", err)
	}
	_, err = parseChoices([]byte("tools = [\n"))
	if err == nil || errors.As(err, &unknown) {
		t.Fatalf("parseChoices: %v, want a syntax error, not an unknown setting", err)
	}
}

func TestParseChoicesKeepsTypeErrorsWhenTheKeysAreKnown(t *testing.T) {
	for _, data := range []string{
		"version = 1\ntools = []\n[Git]\nDefaults = 'all'\n",
		"version = 1\ntools = ['bat']\n[installer]\nbat = true\n",
	} {
		_, err := parseChoices([]byte(data))
		if err == nil || errors.Is(err, ErrUnsupportedChoices) {
			t.Errorf("parseChoices: %v; want a type error without update advice", err)
		}
	}
}

func TestChoicesAreTheSameAfterWritingAndReading(t *testing.T) {
	want := Choices{
		Version:   choicesVersion,
		Tools:     []string{"bat", "node"},
		Installer: map[string]string{"bat": Mise},
		Versions:  map[string]string{"bat": "0.25", "node": "22"},
		Git:       GitChoices{Name: `Ada "Countess" Lovelace`, Email: "ada@example.com", Aliases: true, Defaults: true},
	}
	if err := want.validate(mustCatalog(t)); err != nil {
		t.Fatalf("validate: %v", err)
	}
	written := want.encode()
	got, err := parseChoices(written)
	if err != nil {
		t.Fatalf("parseChoices of what encode wrote: %v\n%s", err, written)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("read back %+v, want %+v\n%s", got, want, written)
	}
	if again := got.encode(); string(again) != string(written) {
		t.Fatalf("encode is not stable:\n%s\n---\n%s", written, again)
	}

	// The keys of [git] are in order, and a switch that is off is not
	// written.
	if !strings.HasSuffix(string(written), "\n[git]\naliases = true\ndefaults = true\nemail = \"ada@example.com\"\nname = \"Ada \\\"Countess\\\" Lovelace\"\n") {
		t.Fatalf("[git] is written as:\n%s", written)
	}
	one := Choices{Version: choicesVersion, Git: GitChoices{Defaults: true}}
	if got := string(one.encode()); !strings.HasSuffix(got, "tools = []\n\n[git]\ndefaults = true\n") {
		t.Fatalf("choices with one switch on are written as:\n%s", got)
	}
	off, err := parseChoices([]byte("version = 1\ntools = []\n\n[git]\naliases = false\ndefaults = true\n"))
	if err != nil || off.Git != one.Git {
		t.Fatalf("parseChoices of a switch that is off: %+v, %v", off.Git, err)
	}

	empty := Choices{Version: choicesVersion}
	if got := string(empty.encode()); !strings.HasSuffix(got, "version = 1\ntools = []\n") {
		t.Fatalf("empty choices are written as:\n%s", got)
	}
}

func TestValidateRejectsChoicesThatDoNotFitTheCatalog(t *testing.T) {
	cat := mustCatalog(t)
	for name, tc := range map[string]struct {
		choices Choices
		want    string
	}{
		"a version this Lodge does not read": {Choices{Version: 2}, "version 2"},
		"a tool that is not in the catalog":  {Choices{Version: 1, Tools: []string{"no-such-tool"}}, "not in the catalog"},
		"a tool listed twice":                {Choices{Version: 1, Tools: []string{"bat", "bat"}}, "twice"},
		"a name that is not a tool name":     {Choices{Version: 1, Tools: []string{"Bat!"}}, "not a tool name"},
		"an installer for a tool that is not in tools": {
			Choices{Version: 1, Installer: map[string]string{"bat": Mise}}, "not in tools"},
		"an installer Lodge does not know": {
			Choices{Version: 1, Tools: []string{"bat"}, Installer: map[string]string{"bat": "apt"}}, `"brew" or "mise"`},
		"a version for a tool that Homebrew installs": {
			Choices{Version: 1, Tools: []string{"bat"}, Versions: map[string]string{"bat": "1"}}, "only mise takes a version"},
		"a version for a tool that is not in tools": {
			Choices{Version: 1, Versions: map[string]string{"node": "22"}}, "not in tools"},
		"a Git name with a line break": {
			Choices{Version: 1, Git: GitChoices{Name: "Ada\n[core]"}}, "control characters"},
	} {
		t.Run(name, func(t *testing.T) {
			err := tc.choices.validate(cat)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("validate: %v, want an error with %q", err, tc.want)
			}
		})
	}
}

func TestValidateSortsTheTools(t *testing.T) {
	choices := Choices{Version: 1, Tools: []string{"zoxide", "bat", "node"}}
	if err := choices.validate(mustCatalog(t)); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if got := strings.Join(choices.Tools, " "); got != "bat node zoxide" {
		t.Fatalf("tools = %q, want them in order", got)
	}
}

func TestUndoSubjectNamesTheReversal(t *testing.T) {
	for last, want := range map[string]string{
		"Install bat":       "Undo: Install bat",
		"Undo: Install bat": "Redo: Install bat",
		"Redo: Install bat": "Undo: Install bat",
	} {
		if got := undoSubject(last); got != want {
			t.Errorf("undoSubject(%q) = %q, want %q", last, got, want)
		}
	}
}

func TestParseStatusReadsBothColumns(t *testing.T) {
	got, err := parseStatus("MM .bashrc\n A .config/mise/conf.d/lodge.toml\nDA .gitconfig\n R .chezmoiscripts/lodge-install.sh\n")
	if err != nil {
		t.Fatalf("parseStatus: %v", err)
	}
	want := []statusEntry{
		{'M', 'M', ".bashrc"},
		{' ', 'A', ".config/mise/conf.d/lodge.toml"},
		{'D', 'A', ".gitconfig"},
		{' ', 'R', ".chezmoiscripts/lodge-install.sh"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseStatus = %+v, want %+v", got, want)
	}
	if _, err := parseStatus("chezmoi: warning\n"); err == nil {
		t.Fatal("parseStatus accepted a line that is not a status line")
	}
}

func TestCommandErrorNamesTheSubcommand(t *testing.T) {
	err := &CommandError{
		Program: "/usr/bin/chezmoi",
		Args:    []string{"--source", "/src", "--destination", "/home/a", "--no-tty", "apply", "--force"},
		Output:  "boom",
		Err:     errTest,
	}
	if got, want := err.Error(), "chezmoi apply: test failure: boom"; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
}

var errTest = errString("test failure")

type errString string

func (e errString) Error() string { return string(e) }
