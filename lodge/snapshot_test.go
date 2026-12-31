package lodge

import (
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestKeyNamesGoBothWays(t *testing.T) {
	for seq, name := range map[string]string{
		`\C-r`:     "Ctrl+R",
		`\C-t`:     "Ctrl+T",
		`\ec`:      "Alt+C",
		`\eC`:      "Alt+Shift+C",
		`\e.`:      "Alt+.",
		`\e\C-e`:   "Ctrl+Alt+E",
		`\C-_`:     "Ctrl+_",
		`\e1`:      "Alt+1",
		`\C-x\C-r`: `\C-x\C-r`,
	} {
		if got := KeyName(seq); got != name {
			t.Errorf("KeyName(%s) = %q, want %q", seq, got, name)
		}
		back, ok := keySequence(name)
		if named := name != seq; ok != named || (named && back != seq) {
			t.Errorf("keySequence(%q) = %s, %v, want %s for a key with a name", name, back, ok, seq)
		}
	}
	// Bash writes these as well, and they are no single key with Ctrl or
	// Alt, or are one that has a name already.
	for seq, name := range map[string]string{
		`\M-c`:           "Alt+C",
		`\C-R`:           "Ctrl+R",
		`a`:              `a`,
		`\e`:             `\e`,
		`\e[A`:           `\e[A`,
		`\C-x\C-_A1\C-g`: `\C-x\C-_A1\C-g`,
		`\C-\\`:          `\C-\\`,
		`\e"`:            `\e"`,
	} {
		if got := KeyName(seq); got != name {
			t.Errorf("KeyName(%s) = %q, want %q", seq, got, name)
		}
	}
	for _, name := range []string{"", "R", "Ctrl+", "Ctrl+RR", "Shift+R", "ctrl+r", "Alt+Ctrl+R", "Ctrl+Shift+R", "Ctrl+r", `\C-r`} {
		if seq, ok := keySequence(name); ok {
			t.Errorf("keySequence(%q) = %s, want no key", name, seq)
		}
	}
}

func TestParseBindingReadsEachFormBashPrints(t *testing.T) {
	for line, want := range map[string][2]string{
		`"\C-t": transpose-chars`:   {`\C-t`, "transpose-chars"},
		`"\ec": "cd \n"`:            {`\ec`, `"cd \n"`},
		`"\C-t" "fzf-file-widget"`:  {`\C-t`, `"fzf-file-widget"`}, // bind -X of Bash 5.3
		`"\C-t": "fzf-file-widget"`: {`\C-t`, `"fzf-file-widget"`}, // bind -X before it
		`"\C-x\"": "say \"hi\""`:    {`\C-x\"`, `"say \"hi\""`},
		`"\\": self-insert`:         {`\\`, "self-insert"},
		`# vi-yank-pop (not bound)`: {},
		`"\C-t":`:                   {},
		`"unfinished`:               {},
		``:                          {},
	} {
		seq, value, ok := parseBinding(line)
		if ok != (want[0] != "") || seq != want[0] || value != want[1] {
			t.Errorf("parseBinding(%s) = %s, %s, %v, want %s, %s", line, seq, value, ok, want[0], want[1])
		}
	}
}

func TestParseShellNeedsTheEndOfEachSnapshot(t *testing.T) {
	const m = "mark"
	whole := "noise of a startup file\n" +
		m + " snapshot one\n" + m + " alias ll\nls -l\n" + m + " end one\n" +
		"more noise\n" + m + " not a line of Lodge's\n" +
		m + " snapshot two\n" + m + " function f\nf () \n{ \n    :\n}\n" + m + " hooks PROMPT_COMMAND\na; b\n\nc\n" + m + " end two\n"
	states, complete := parseShell(whole, m)
	if !complete || len(states) != 2 {
		t.Fatalf("parseShell: %d snapshots, complete %v, want 2 and true", len(states), complete)
	}
	if got := states["one"].aliases; !maps.Equal(got, map[string]string{"ll": "ls -l"}) {
		t.Errorf("the aliases of one are %v", got)
	}
	if got := states["two"].functions["f"]; got != "f () \n{ \n    :\n}" {
		t.Errorf("the function f of two is %q", got)
	}
	if got := states["two"].hooks["PROMPT_COMMAND"]; !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("the prompt commands of two are %q", got)
	}

	for name, out := range map[string]string{
		"nothing":                     "",
		"no line of Lodge's":          "hello\n",
		"a snapshot without its end":  m + " snapshot one\n" + m + " alias ll\nls\n",
		"the end of another snapshot": m + " snapshot one\n" + m + " end two\n",
		"a second without its end":    m + " snapshot one\n" + m + " end one\n" + m + " snapshot two\n",
		"one inside another":          m + " snapshot one\n" + m + " snapshot two\n" + m + " end two\n",
		"another mark":                "other snapshot one\nother end one\n",
	} {
		if _, complete := parseShell(out, m); complete {
			t.Errorf("parseShell says that the output with %s is complete", name)
		}
	}
}

// TestSnapshotReadsWhatBashHas asks a real Bash for a snapshot of things
// with awkward names and values.
// TestEachRunHasItsOwnMark checks the word that starts each line of Lodge's
// own output: a startup file cannot print it, because no run has the word
// of another.
func TestEachRunHasItsOwnMark(t *testing.T) {
	first, err := newMark()
	if err != nil {
		t.Fatalf("newMark: %v", err)
	}
	second, err := newMark()
	if err != nil {
		t.Fatalf("newMark: %v", err)
	}
	if first == second {
		t.Errorf("two runs have the mark %s", first)
	}
	for _, mark := range []string{first, second} {
		if hex, ok := strings.CutPrefix(mark, "lodge-"); !ok || len(hex) != 32 || strings.ContainsAny(mark, " \t\n'\"$`\\") {
			t.Errorf("the mark is %q, want lodge- and 32 hex digits", mark)
		}
	}
}

func TestSnapshotReadsWhatBashHas(t *testing.T) {
	home := t.TempDir()
	c := &Client{home: home, env: []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "HOME=" + home}, shellLimit: 30 * time.Second}
	bash, ok := c.find("bash")
	if !ok {
		t.Fatal("bash is not in /usr/bin or /bin")
	}
	// A file that the name of the function odd* matches as a pattern.
	if err := os.WriteFile(home+"/odd-x", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// The first line makes an alias when the lines that print a snapshot
	// left one of their own options on.
	const script = `case $- in *f*) alias left-noglob-on=yes;; esac
alias ll='ls -l'
alias two='echo one
echo two'
alias -- -='cd -'
alias __lodge_x='true'
plain() { echo plain; }
odd*() { echo star; }
odd-name.v2() { printf '%s\n' "a line"; cat <<EOF
mark snapshot inside
EOF
}
bind -m emacs '"\C-t": transpose-words'
bind -m emacs '"\ec": "cd \"x\"\n"'
bind -m emacs -x '"\C-g\C-t": plain'
bind -m vi-insert -x '"\C-r": plain'
bind -m emacs -r '\C-l'
PROMPT_COMMAND=('first; second' 'third || true')
precmd_functions=(before)
`
	const m = "lodge-test-mark"
	states, err := c.readShell(t.Context(), bash, dumpFunction(m)+dumpCall("before")+script+dumpCall("after"), m, false, []string{"before", "after"})
	if err != nil {
		t.Fatalf("readShell: %v", err)
	}
	before, after := states["before"], states["after"]

	// A shell that ends before a snapshot that Lodge asked for is an
	// error, also when it printed an earlier one whole.
	var early *ShellError
	_, err = c.readShell(t.Context(), bash, dumpFunction(m)+dumpCall("before")+"exit 5\n"+dumpCall("after"), m, false, []string{"before", "after"})
	if !errors.As(err, &early) || early.Yours || early.TimedOut || !strings.Contains(err.Error(), "exit status 5") {
		t.Errorf("readShell of a shell that ends between two snapshots: %v, want a ShellError with the exit status", err)
	}
	// Nothing of Lodge's own lines is in a snapshot.
	if len(before.aliases)+len(before.functions) != 0 {
		t.Errorf("an empty shell has the aliases %v and the functions %v", before.aliases, slices.Sorted(maps.Keys(before.functions)))
	}
	if before.keys[`emacs \C-t`] != "readline transpose-chars" || before.keys[`emacs \C-l`] != "readline clear-screen" {
		t.Errorf("an empty shell has Ctrl+T as %q and Ctrl+L as %q", before.keys[`emacs \C-t`], before.keys[`emacs \C-l`])
	}

	if want := map[string]string{"ll": "ls -l", "two": "echo one\necho two", "-": "cd -"}; !maps.Equal(after.aliases, want) {
		t.Errorf("the aliases are %q, want %q", after.aliases, want)
	}
	if got := slices.Sorted(maps.Keys(after.functions)); !slices.Equal(got, []string{"odd*", "odd-name.v2", "plain"}) {
		t.Errorf("the functions are %v", got)
	}
	if got := after.functions["odd-name.v2"]; !strings.Contains(got, "mark snapshot inside") || !strings.Contains(got, `"a line"`) {
		t.Errorf("the function odd-name.v2 is %q", got)
	}
	for key, want := range map[string]string{
		`emacs \C-t`:      "readline transpose-words",
		`emacs \ec`:       `macro "cd \"x\"\C-j"`, // Bash writes a newline as Ctrl+J
		`emacs \C-g\C-t`:  `command "plain"`,
		`vi-insert \C-r`:  `command "plain"`,
		`vi-command \C-r`: before.keys[`vi-command \C-r`],
	} {
		if got := after.keys[key]; got != want {
			t.Errorf("the key %s is %q, want %q", key, got, want)
		}
	}
	if _, bound := after.keys[`emacs \C-l`]; bound {
		t.Errorf("Ctrl+L is %q after bind -r, want no binding", after.keys[`emacs \C-l`])
	}
	if got := after.hooks["PROMPT_COMMAND"]; !slices.Equal(got, []string{"first", "second", "third || true"}) {
		t.Errorf("the prompt commands are %q", got)
	}
	if got := after.hooks["precmd_functions"]; !slices.Equal(got, []string{"before"}) {
		t.Errorf("precmd_functions is %q", got)
	}
	if len(after.hooks["preexec_functions"]) != 0 {
		t.Errorf("preexec_functions is %q, want nothing", after.hooks["preexec_functions"])
	}
	if after.equal(before) || !after.equal(after) {
		t.Error("equal does not tell the two snapshots apart")
	}
	if _, err := os.Stat(home + "/.bash_history"); err == nil {
		t.Error("the shell wrote a history file")
	}
}
