package lodge

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	sdk "github.com/frostyard/lodge/lodge"
)

// TestCheckTextNamesEachKindOfFinding writes a report with one of each
// finding, which no single shell gives.
func TestCheckTextNamesEachKindOfFinding(t *testing.T) {
	rep := &sdk.ShellReport{
		Compared: true,
		Tools:    []string{"mise", "starship", "fzf", "atuin", "zoxide"},
		Keys: []sdk.BoundKey{
			{Key: "Ctrl+R", Tool: "atuin", Also: []string{"fzf"}},
			{Key: "Ctrl+T", Tool: "fzf"},
		},
		Inactive: []string{"mise"},
		Dropped:  []string{"starship", "zoxide"},
		Clashes: []sdk.Clash{
			{Tool: "fzf", Kind: sdk.KindKey, Name: `\C-t`, Key: "Ctrl+T", Keymap: "emacs", Lodge: `command "fzf-file-widget"`},
			{Tool: "atuin", Kind: sdk.KindKey, Name: `\C-r`, Key: "Ctrl+R", Keymap: "vi-insert", Lodge: `macro "x"`, YoursKind: sdk.KindKey, Yours: `command "mine"`},
			{Tool: "atuin", Kind: sdk.KindKey, Name: `\C-x\C-a`, Key: `\C-x\C-a`, Keymap: "emacs", Lodge: `macro "x"`, YoursKind: sdk.KindKey, Yours: `macro "abc"`},
			{Tool: "zoxide", Kind: sdk.KindAlias, Name: "zz", Lodge: "z -"},
			{Tool: "zoxide", Kind: sdk.KindFunction, Name: "z", Lodge: "z () { }", YoursKind: sdk.KindFunction, Yours: "z () { mine }"},
			{Tool: "zoxide", Kind: sdk.KindAlias, Name: "zi", Lodge: "x", YoursKind: sdk.KindFunction, Yours: "zi () { }"},
		},
		LostHooks: []sdk.LostHook{{Tool: "atuin", Variable: "precmd_functions", Command: "__atuin_precmd"}},
	}
	var out bytes.Buffer
	if err := writeCheck(&out, rep); err != nil {
		t.Fatal(err)
	}
	const want = "Lodge compared a Bash that has only the lines of your setup's tools with one that reads your startup files.\n" +
		"\n" +
		"Your shell does not have these as the tool set them up:\n" +
		"  Ctrl+T              not bound, where fzf bound it\n" +
		"  Ctrl+R (vi-insert)  the command mine, not atuin's binding\n" +
		"  \\C-x\\C-a            the keys \"abc\", not atuin's binding\n" +
		"  zz                  nothing, where zoxide set up an alias\n" +
		"  z                   your function, not zoxide's function\n" +
		"  zi                  your function, not zoxide's alias\n" +
		"Your lines come after Lodge's, so yours is the one in use. Change your line if you want the tool's.\n" +
		"\n" +
		"These tools run a command at every prompt, and your shell does not run it:\n" +
		"  atuin  __atuin_precmd (precmd_functions)\n" +
		"A line that sets PROMPT_COMMAND drops what was in it, and the tool stops working.\n" +
		"`PROMPT_COMMAND+=('your command')` adds to it.\n" +
		"\n" +
		"Your shell has nothing of starship and zoxide.\n" +
		"A line of yours takes away what Lodge's lines set up, or your startup files do not get to Lodge's line.\n" +
		"\n" +
		"The lines of mise add nothing to a new shell.\n" +
		"Either the shell does not find the program, or something before Lodge's lines sets the tool up already.\n" +
		"`lodge status` shows whether an install is waiting.\n" +
		"\n" +
		"Keys that the tools of your setup bind:\n" +
		"  Ctrl+R  atuin (fzf binds it too, and atuin loads later)\n" +
		"  Ctrl+T  fzf; your shell has it another way\n\nAlt+H  Not bound by Lodge.\n"
	if got := out.String(); got != want {
		t.Fatalf("the text is\n%s\nwant\n%s", got, want)
	}

	// Every list of the JSON document is there, also when it is empty.
	doc := checkDocument(&sdk.ShellReport{Tools: []string{"fzf"}, Keys: []sdk.BoundKey{{Key: "Ctrl+T", Tool: "fzf"}}})
	if doc.Tools == nil || doc.Inactive == nil || doc.Dropped == nil || doc.Clashes == nil || doc.LostHooks == nil || doc.Keys[0].Also == nil {
		t.Errorf("the document has a list that is null: %+v", doc)
	}
	if !doc.Clean || doc.Compared {
		t.Errorf("the document of a report without a comparison is %+v", doc)
	}
}

func TestCheckErrorsSayWhatToDo(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"your shell took too long": {
			&sdk.ShellError{Yours: true, TimedOut: true, Limit: 10 * time.Second},
			"within 10s, so Lodge stopped it\nA line of your startup files waits for something. Open a new terminal: it takes that long to show its prompt",
		},
		"your shell ended early": {
			&sdk.ShellError{Yours: true, Err: errors.New("exit status 3"), Output: "bye"},
			"stopped before Lodge could read it (exit status 3): bye\nA line of your startup files ends the shell, or hands it to another program",
		},
		"this computer is behind": {
			fmt.Errorf("%w: ~/.config/lodge/shell.bash is not the one that your setup writes", sdk.ErrNotApplied),
			"is not the one that your setup writes\n`lodge status` shows what differs, and `lodge apply` brings this computer in line",
		},
		"no Bash": {
			&sdk.MissingProgramError{Program: "bash"},
			"\ninstall bash, then run this again",
		},
	} {
		if got := explain(tc.err, nil).Error(); !strings.Contains(got, tc.want) {
			t.Errorf("%s: the error is\n%s\nwant it to hold\n%s", name, got, tc.want)
		}
	}
	// The shell with only the tools' lines is not the person's to fix.
	tools := &sdk.ShellError{Err: errors.New("exit status 1")}
	if got := explain(tools, nil).Error(); strings.Contains(got, "\n") || !strings.Contains(got, "a Bash with only the lines of your setup's tools") {
		t.Errorf("the error for the tools' own shell is %q, want no advice", got)
	}
}

// TestCheckTextNamesLodgesOwnLines: the text names the part of the shell
// file that belongs to no tool as Lodge's.
func TestCheckTextNamesLodgesOwnLines(t *testing.T) {
	text := func(rep *sdk.ShellReport) string {
		t.Helper()
		var out bytes.Buffer
		if err := writeCheck(&out, rep); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	for name, tc := range map[string]struct {
		rep  *sdk.ShellReport
		want string
	}{
		"nothing found": {
			&sdk.ShellReport{Compared: true, Tools: []string{"fzf", "zoxide", sdk.OwnLines}},
			"Your shell has everything that the tools of your setup set up: fzf and zoxide.\n" +
				"It has Lodge's `brew` and `mise`, which stop an install that belongs to the other installer.\n\nAlt+H  Not bound by Lodge.\n",
		},
		"nothing found, and no tool with lines": {
			&sdk.ShellReport{Compared: true, Tools: []string{sdk.OwnLines}},
			"No tool of your setup adds lines to your shell.\n" +
				"It has Lodge's `brew` and `mise`, which stop an install that belongs to the other installer.\n\nAlt+H  Not bound by Lodge.\n",
		},
		"a dry run": {
			&sdk.ShellReport{DryRun: true, Tools: []string{"fzf", sdk.OwnLines}},
			"Dry run: no shell was started.\n" +
				"Would start Bash twice, once with only the lines of your setup's tools and once with your startup files, and compare the two.\n" +
				"The tools with lines for your shell: fzf.\n" +
				"Lodge's own lines for `brew` and `mise` are part of the comparison.\n\nAlt+H  Open the guide in emacs mode if the key is free and Bash finds Lodge when its lines load.\n",
		},
		"a dry run, and no tool with lines": {
			&sdk.ShellReport{DryRun: true, Tools: []string{sdk.OwnLines}},
			"Dry run: no shell was started.\n" +
				"Would start Bash twice, once with only the lines of your setup's tools and once with your startup files, and compare the two.\n" +
				"No tool of your setup adds lines to your shell.\n" +
				"Lodge's own lines for `brew` and `mise` are part of the comparison.\n\nAlt+H  Open the guide in emacs mode if the key is free and Bash finds Lodge when its lines load.\n",
		},
		"your own function, and one that is gone": {
			&sdk.ShellReport{Compared: true, Tools: []string{"fzf", sdk.OwnLines}, Clashes: []sdk.Clash{
				{Tool: sdk.OwnLines, Kind: sdk.KindFunction, Name: "mise", Lodge: "mise () { }", YoursKind: sdk.KindFunction, Yours: "mise () { mine }"},
				{Tool: sdk.OwnLines, Kind: sdk.KindFunction, Name: "brew", Lodge: "brew () { }"},
			}},
			"Lodge compared a Bash that has only the lines of your setup's tools with one that reads your startup files.\n" +
				"\n" +
				"Your shell does not have these as the tool set them up:\n" +
				"  mise  your function, not Lodge's function\n" +
				"  brew  nothing, where Lodge set up a function\n" +
				"Your lines come after Lodge's, so yours is the one in use. Change your line if you want the tool's.\n\nAlt+H  Not bound by Lodge.\n",
		},
		"nothing of Lodge's own lines": {
			&sdk.ShellReport{Compared: true, Tools: []string{"fzf", sdk.OwnLines}, Dropped: []string{"fzf", sdk.OwnLines}, Inactive: []string{sdk.OwnLines}},
			"Lodge compared a Bash that has only the lines of your setup's tools with one that reads your startup files.\n" +
				"\n" +
				"Your shell has nothing of fzf and Lodge's own shell lines.\n" +
				"A line of yours takes away what Lodge's lines set up, or your startup files do not get to Lodge's line.\n" +
				"\n" +
				"The lines of Lodge's own shell lines add nothing to a new shell.\n" +
				"Either the shell does not find the program, or something before Lodge's lines sets the tool up already.\n" +
				"`lodge status` shows whether an install is waiting.\n\nAlt+H  Not bound by Lodge.\n",
		},
	} {
		if got := text(tc.rep); got != tc.want {
			t.Errorf("%s: the text is\n%s\nwant\n%s", name, got, tc.want)
		}
	}
	// The document keeps the engine's name for the part.
	doc := checkDocument(&sdk.ShellReport{Tools: []string{"fzf", sdk.OwnLines}, Dropped: []string{sdk.OwnLines}})
	if doc.Tools[1] != "lodge" || doc.Dropped[0] != "lodge" {
		t.Errorf("the document names Lodge's own lines %q and %q, want lodge", doc.Tools[1], doc.Dropped[0])
	}
}
