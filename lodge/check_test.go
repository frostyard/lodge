package lodge_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/frostyard/lodge/lodge"
)

// What the stand-ins for the catalog's tools print for Bash, as each
// tool's own `init` command does. The real tools set up more; these set up
// one of each kind of thing that Check compares.
const (
	fzfLines = `__fzf_history__() { :; }
fzf-file-widget() { :; }
bind -m emacs -x '"\C-r": __fzf_history__'
bind -m emacs -x '"\C-t": fzf-file-widget'
bind -m emacs '"\ec": "cd \n"'`
	atuinLines = `__atuin_search() { :; }
__atuin_precmd() { :; }
bind -m emacs -x '"\C-r": __atuin_search'
precmd_functions+=(__atuin_precmd)`
	zoxideLines = `z() { echo "zoxide goes to $1"; }
zi() { echo "zoxide asks"; }
alias zz='z -'
__zoxide_hook() { :; }
PROMPT_COMMAND="${PROMPT_COMMAND:+$PROMPT_COMMAND;}__zoxide_hook"`
	starshipLines = `starship_precmd() { :; }
PROMPT_COMMAND="starship_precmd${PROMPT_COMMAND:+;$PROMPT_COMMAND}"`
)

// tool puts a stand-in for a catalog tool on the home's PATH: a program
// that prints lines for Bash.
func (h *home) tool(name, lines string) {
	h.t.Helper()
	bin := strings.TrimSuffix(strings.TrimPrefix(h.env[0], "PATH="), ":/usr/bin:/bin")
	script := "#!/bin/sh\ncat <<'LODGE_TEST_END'\n" + lines + "\nLODGE_TEST_END\n"
	if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
		h.t.Fatal(err)
	}
}

// shellHome returns a home whose setup has the tools, each with a stand-in
// on the PATH, and whose Check reads no file of the computer's own.
func shellHome(t *testing.T, tools ...string) *home {
	t.Helper()
	h := newHome(t)
	for name, lines := range map[string]string{"fzf": fzfLines, "atuin": atuinLines, "zoxide": zoxideLines, "starship": starshipLines} {
		h.tool(name, lines)
	}
	if _, err := h.Setup(t.Context(), lodge.SetupOptions{Tools: tools}); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	h.SetShellForTest("", 30*time.Second)
	return h
}

func (h *home) check() *lodge.ShellReport {
	h.t.Helper()
	rep, err := h.Check(h.t.Context())
	if err != nil {
		h.t.Fatalf("Check: %v", err)
	}
	return rep
}

// clash finds the clash of a kind and a name in the report.
func clash(t *testing.T, rep *lodge.ShellReport, kind, name string) lodge.Clash {
	t.Helper()
	for _, c := range rep.Clashes {
		if c.Kind == kind && c.Name == name {
			return c
		}
	}
	t.Fatalf("the report has no clash for the %s %s: %+v", kind, name, rep.Clashes)
	return lodge.Clash{}
}

func TestCheckFindsNothingInAShellThatOnlyLoadsLodge(t *testing.T) {
	h := shellHome(t, "zoxide", "atuin", "fzf", "bat")
	before := h.everything()
	rep := h.check()

	// The tools with shell lines, in the order they load, then Lodge's
	// own lines.
	if want := []string{"fzf", "atuin", "zoxide", lodge.OwnLines}; !slices.Equal(rep.Tools, want) {
		t.Fatalf("Tools = %v, want %v", rep.Tools, want)
	}
	if !rep.Clean() || !rep.Compared || rep.NotLoaded || rep.DryRun ||
		len(rep.Inactive)+len(rep.Dropped)+len(rep.Clashes)+len(rep.LostHooks) != 0 {
		t.Fatalf("the report is %+v, want a comparison that found nothing", *rep)
	}
	// Both tools state Ctrl+R, and Atuin loads later.
	wantKeys := []lodge.BoundKey{
		{Key: "Ctrl+R", Tool: "atuin", Also: []string{"fzf"}},
		{Key: "Ctrl+T", Tool: "fzf"},
		{Key: "Alt+C", Tool: "fzf"},
	}
	if !slices.EqualFunc(rep.Keys, wantKeys, func(a, b lodge.BoundKey) bool {
		return a.Key == b.Key && a.Tool == b.Tool && slices.Equal(a.Also, b.Also)
	}) {
		t.Fatalf("Keys = %+v, want %+v", rep.Keys, wantKeys)
	}
	if after := h.everything(); after != before {
		t.Fatalf("Check changed the home or the setup:\n%s\nwant\n%s", after, before)
	}
}

func TestCheckReportsWhatYourLinesReplace(t *testing.T) {
	h := shellHome(t, "fzf", "atuin", "zoxide")
	h.appendTo(".bashrc", `alias z='echo mine'
zi() { echo mine; }
unalias zz
bind '"\C-r": reverse-search-history'
bind -r '\C-t'
alias gs='git status'
mine() { :; }
bind '"\C-g": abort'
`)
	rep := h.check()
	if rep.Clean() || len(rep.LostHooks) != 0 || len(rep.Dropped) != 0 || len(rep.Inactive) != 0 {
		t.Fatalf("the report is %+v, want clashes only", *rep)
	}
	// What the person added and no tool sets up is not in the report.
	if len(rep.Clashes) != 5 {
		t.Fatalf("the report has %d clashes, want 5: %+v", len(rep.Clashes), rep.Clashes)
	}

	// An alias of the person's hides a function of the tool's.
	z := clash(t, rep, lodge.KindFunction, "z")
	if z.Tool != "zoxide" || z.YoursKind != lodge.KindAlias || z.Yours != "echo mine" || !strings.Contains(z.Lodge, "zoxide goes to") {
		t.Errorf("the clash for z is %+v", z)
	}
	zi := clash(t, rep, lodge.KindFunction, "zi")
	if zi.Tool != "zoxide" || zi.YoursKind != lodge.KindFunction || !strings.Contains(zi.Yours, "echo mine") {
		t.Errorf("the clash for zi is %+v", zi)
	}
	// The person's shell has nothing under a name they took away.
	zz := clash(t, rep, lodge.KindAlias, "zz")
	if zz.Tool != "zoxide" || zz.Lodge != "z -" || zz.YoursKind != "" || zz.Yours != "" {
		t.Errorf("the clash for zz is %+v", zz)
	}
	// Atuin has Ctrl+R in the setup, so the clash is with Atuin, not fzf.
	r := clash(t, rep, lodge.KindKey, `\C-r`)
	if r.Tool != "atuin" || r.Key != "Ctrl+R" || r.Keymap != "emacs" || r.Lodge != `command "__atuin_search"` ||
		r.YoursKind != lodge.KindKey || r.Yours != "readline reverse-search-history" {
		t.Errorf("the clash for Ctrl+R is %+v", r)
	}
	ctrlT := clash(t, rep, lodge.KindKey, `\C-t`)
	if ctrlT.Tool != "fzf" || ctrlT.Key != "Ctrl+T" || ctrlT.YoursKind != "" {
		t.Errorf("the clash for Ctrl+T is %+v", ctrlT)
	}
	// In the order the tools load.
	var tools []string
	for _, c := range rep.Clashes {
		tools = append(tools, c.Tool)
	}
	if want := []string{"fzf", "atuin", "zoxide", "zoxide", "zoxide"}; !slices.Equal(tools, want) {
		t.Errorf("the clashes name %v, want %v", tools, want)
	}

	// The tool's alias with another value of the person's.
	h.write(".bashrc", h.entry()+"alias zz='echo mine'\n")
	rep = h.check()
	if zz := clash(t, rep, lodge.KindAlias, "zz"); len(rep.Clashes) != 1 || zz.YoursKind != lodge.KindAlias || zz.Yours != "echo mine" {
		t.Errorf("the report is %+v, want the clash of zz with the person's alias only", *rep)
	}
	// A function of the person's in the alias's place.
	h.write(".bashrc", h.entry()+"unalias zz\nzz() { echo mine; }\n")
	rep = h.check()
	if zz := clash(t, rep, lodge.KindAlias, "zz"); len(rep.Clashes) != 1 || zz.YoursKind != lodge.KindFunction || !strings.Contains(zz.Yours, "echo mine") {
		t.Errorf("the report is %+v, want the clash of zz with the person's function only", *rep)
	}
}

func TestCheckReportsAPromptCommandThatYourLinesDrop(t *testing.T) {
	h := shellHome(t, "starship", "atuin", "zoxide")
	// The line replaces what Starship and zoxide put there. Atuin's hook
	// is in another variable and stays.
	h.appendTo(".bashrc", "PROMPT_COMMAND='history -a'\n")
	rep := h.check()
	want := []lodge.LostHook{
		{Tool: "starship", Variable: "PROMPT_COMMAND", Command: "starship_precmd"},
		{Tool: "zoxide", Variable: "PROMPT_COMMAND", Command: "__zoxide_hook"},
	}
	if !slices.Equal(rep.LostHooks, want) || len(rep.Clashes) != 0 || len(rep.Dropped) != 0 || rep.Clean() {
		t.Fatalf("the report is %+v, want the lost hooks %+v", *rep, want)
	}

	// A line that adds to the variable drops nothing.
	h.write(".bashrc", h.entry()+"PROMPT_COMMAND+=('history -a')\nPROMPT_COMMAND=\"date;$PROMPT_COMMAND\"\n")
	if rep := h.check(); !rep.Clean() {
		t.Fatalf("the report is %+v, want nothing found", *rep)
	}
}

// entry is the line of ~/.bashrc that loads Lodge's lines.
func (h *home) entry() string {
	h.t.Helper()
	return lodge.Entry(".bashrc")
}

func TestCheckLeavesOutWhatWasThereBeforeLodge(t *testing.T) {
	h := shellHome(t, "zoxide")
	system := filepath.Join(t.TempDir(), "bash.bashrc")
	// The computer's own file sets these up, before any line of Lodge's.
	// zoxide's lines then replace its z.
	if err := os.WriteFile(system, []byte("alias ll='ls -l'\nz() { echo system; }\nhello() { echo system; }\nbind '\"\\C-o\": \"hello\\n\"'\nPROMPT_COMMAND=hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.SetShellForTest(system, 30*time.Second)
	// The person changes each of them, and takes the computer's command out
	// of the prompt commands.
	h.appendTo(".bashrc", "alias ll='ls -la'\nhello() { echo mine; }\nbind -r '\\C-o'\nPROMPT_COMMAND=__zoxide_hook\n")
	if rep := h.check(); !rep.Clean() {
		t.Fatalf("the report is %+v, want nothing: no tool set these up", *rep)
	}

	// A thing that a tool changed is the tool's.
	h.appendTo(".bashrc", "z() { echo system; }\n")
	rep := h.check()
	z := clash(t, rep, lodge.KindFunction, "z")
	if len(rep.Clashes) != 1 || z.Tool != "zoxide" || !strings.Contains(z.Yours, "echo system") {
		t.Fatalf("the report is %+v, want the clash for z", *rep)
	}
}

func TestCheckReportsAToolWhoseLinesAddNothing(t *testing.T) {
	h := shellHome(t, "fzf", "zoxide", "node")
	// The program is not installed, so the tool's lines set nothing up.
	bin := strings.TrimSuffix(strings.TrimPrefix(h.env[0], "PATH="), ":/usr/bin:/bin")
	if err := os.Remove(filepath.Join(bin, "fzf")); err != nil {
		t.Fatal(err)
	}
	h.installs()
	rep := h.check()
	// mise loads first, because it installs a tool of the setup.
	if want := []string{"mise", "fzf", "zoxide", lodge.OwnLines}; !slices.Equal(rep.Tools, want) {
		t.Fatalf("Tools = %v, want %v", rep.Tools, want)
	}
	if !slices.Equal(rep.Inactive, []string{"fzf"}) || len(rep.Dropped)+len(rep.Clashes)+len(rep.LostHooks) != 0 || rep.Clean() {
		t.Fatalf("the report is %+v, want fzf under Inactive and nothing else", *rep)
	}
	// The shells ran `mise activate`, which installs nothing.
	if ran := h.installs(); ran != "" {
		t.Fatalf("Check ran an installer:\n%s", ran)
	}

	// The computer's own file sets the tool up before Lodge's lines do.
	h = shellHome(t, "zoxide")
	system := filepath.Join(t.TempDir(), "bash.bashrc")
	if err := os.WriteFile(system, []byte(zoxideLines+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.SetShellForTest(system, 30*time.Second)
	rep = h.check()
	if !slices.Equal(rep.Inactive, []string{"zoxide"}) || len(rep.Dropped)+len(rep.Clashes)+len(rep.LostHooks) != 0 {
		t.Fatalf("the report is %+v, want zoxide under Inactive and nothing else", *rep)
	}
}

func TestCheckReportsAToolThatYourShellDoesNotHave(t *testing.T) {
	h := shellHome(t, "fzf", "zoxide")
	// The line is there, so the file counts as loading Lodge's lines, and
	// Bash does not run it.
	h.write(".bashrc", "# "+h.entry())
	rep := h.check()
	if rep.NotLoaded || !slices.Equal(rep.Dropped, []string{"fzf", "zoxide", lodge.OwnLines}) || len(rep.Clashes)+len(rep.LostHooks) != 0 || rep.Clean() {
		t.Fatalf("the report is %+v, want both tools and Lodge's own lines under Dropped and no clash", *rep)
	}

	// One tool taken away whole, and the other as it was.
	h.write(".bashrc", h.entry()+"unset -f z zi __zoxide_hook\nunalias zz\nPROMPT_COMMAND=\n")
	rep = h.check()
	if !slices.Equal(rep.Dropped, []string{"zoxide"}) || len(rep.Clashes)+len(rep.LostHooks) != 0 {
		t.Fatalf("the report is %+v, want zoxide under Dropped", *rep)
	}

	// The computer's own file binds a key that the tool takes. A shell
	// without the tool has the key as that file left it: both shells read
	// the file, so the key is not a clash.
	h = shellHome(t, "fzf")
	system := filepath.Join(t.TempDir(), "bash.bashrc")
	if err := os.WriteFile(system, []byte("bind '\"\\C-t\": forward-word'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.SetShellForTest(system, 30*time.Second)
	h.write(".bashrc", "# "+h.entry())
	rep = h.check()
	if !slices.Equal(rep.Dropped, []string{"fzf", lodge.OwnLines}) || len(rep.Clashes)+len(rep.LostHooks) != 0 {
		t.Fatalf("the report is %+v, want fzf and Lodge's own lines under Dropped and no clash", *rep)
	}
}

func TestCheckStartsNoShellWithoutLodgesLine(t *testing.T) {
	h := shellHome(t, "zoxide")
	h.write(".bashrc", "touch ~/a-shell-ran\n")
	rep := h.check()
	if !rep.NotLoaded || rep.Compared || rep.Clean() || !slices.Equal(rep.Tools, []string{"zoxide", lodge.OwnLines}) {
		t.Fatalf("the report is %+v, want NotLoaded and no comparison", *rep)
	}
	if h.exists("a-shell-ran") {
		t.Fatal("Check started a shell for a ~/.bashrc that does not load Lodge's lines")
	}

	// A setup whose tools have no shell lines still has Lodge's own lines
	// to compare.
	h = shellHome(t, "bat")
	h.appendTo(".bashrc", "touch ~/a-shell-ran\n")
	rep = h.check()
	if !slices.Equal(rep.Tools, []string{lodge.OwnLines}) || !rep.Compared || !rep.Clean() || !h.exists("a-shell-ran") {
		t.Fatalf("the report is %+v (a shell ran: %v), want a comparison of Lodge's own lines that found nothing", *rep, h.exists("a-shell-ran"))
	}
}

func TestCheckDryRunStartsNoShell(t *testing.T) {
	h := shellHome(t, "fzf", "atuin")
	h.appendTo(".bashrc", "touch ~/a-shell-ran\n")
	before := h.everything()
	dry := h.dry()
	dry.SetShellForTest("", 30*time.Second)
	rep, err := dry.Check(t.Context())
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !rep.DryRun || rep.Compared || !slices.Equal(rep.Tools, []string{"fzf", "atuin", lodge.OwnLines}) || len(rep.Keys) != 3 {
		t.Fatalf("the report is %+v, want the tools and their keys from a dry run", *rep)
	}
	if h.exists("a-shell-ran") || h.everything() != before {
		t.Fatal("a dry run started a shell or changed something")
	}
	// The same refusals as a real run.
	h.write(".config/lodge/shell.bash", "# edited\n")
	if _, err := dry.Check(t.Context()); !errors.Is(err, lodge.ErrNotApplied) {
		t.Fatalf("Check: %v, want ErrNotApplied from a dry run too", err)
	}
}

func TestCheckRefusesWhenLodgesLinesAreNotTheSetups(t *testing.T) {
	for name, change := range map[string]func(h *home){
		"edited by hand": func(h *home) { h.appendTo(".config/lodge/shell.bash", "alias extra=true\n") },
		"gone": func(h *home) {
			if err := os.Remove(h.path(".config/lodge/shell.bash")); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := shellHome(t, "zoxide")
			h.appendTo(".bashrc", "touch ~/a-shell-ran\n")
			change(h)
			_, err := h.Check(t.Context())
			if !errors.Is(err, lodge.ErrNotApplied) {
				t.Fatalf("Check: %v, want ErrNotApplied", err)
			}
			if h.exists("a-shell-ran") {
				t.Fatal("Check started a shell")
			}
		})
	}

	// A computer without a setup has nothing to check.
	h := newHome(t)
	if _, err := h.Check(t.Context()); !errors.Is(err, lodge.ErrNoSetup) {
		t.Fatalf("Check: %v, want ErrNoSetup", err)
	}
}

func TestCheckStopsAShellThatDoesNotFinish(t *testing.T) {
	h := shellHome(t, "zoxide")
	// The startup file waits on a program that it started.
	h.appendTo(".bashrc", "sleep 300 &\necho $! > ~/sleep.pid\nwait\n")
	h.SetShellForTest("", 2*time.Second)
	start := time.Now()
	_, err := h.Check(t.Context())
	var shell *lodge.ShellError
	if !errors.As(err, &shell) || !shell.TimedOut || !shell.Yours || shell.Limit != 2*time.Second {
		t.Fatalf("Check: %v, want a ShellError for your shell that timed out", err)
	}
	if took := time.Since(start); took > 20*time.Second {
		t.Fatalf("Check took %s to stop a shell with a limit of 2s", took)
	}
	if !strings.Contains(err.Error(), "within 2s") || !strings.Contains(err.Error(), "your startup files") {
		t.Errorf("the error is %q", err)
	}
	// Check stops what the shell started, not only the shell.
	pid, err := strconv.Atoi(strings.TrimSpace(h.read("sleep.pid")))
	if err != nil {
		t.Fatal(err)
	}
	gone := false
	for range 50 {
		if gone = errors.Is(syscall.Kill(pid, 0), syscall.ESRCH); gone {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !gone {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Fatalf("the program that the startup file started (process %d) is still running", pid)
	}
}

func TestCheckReportsAShellThatStopsEarly(t *testing.T) {
	h := shellHome(t, "zoxide")
	h.appendTo(".bashrc", "echo 'a message of the startup file' >&2\nexit 3\n")
	_, err := h.Check(t.Context())
	var shell *lodge.ShellError
	if !errors.As(err, &shell) || shell.TimedOut || !shell.Yours {
		t.Fatalf("Check: %v, want a ShellError for your shell that did not time out", err)
	}
	// What the shell said, without the two lines that every Bash without a
	// terminal writes.
	if shell.Output != "a message of the startup file" {
		t.Errorf("Output = %q, want the startup file's message only", shell.Output)
	}
	if !strings.Contains(err.Error(), "exit status 3") {
		t.Errorf("the error is %q, want the exit status in it", err)
	}

	// A startup file that hands the shell to another program.
	h.write(".bashrc", h.entry()+"exec true\n")
	if _, err := h.Check(t.Context()); !errors.As(err, &shell) || !shell.Yours || shell.TimedOut {
		t.Fatalf("Check: %v, want a ShellError for your shell", err)
	}

	// A tool whose own lines end the shell: the shell with only the tools'
	// lines stops first, and the error does not blame the person's files.
	h.write(".bashrc", h.entry())
	h.tool("zoxide", "exit 4")
	if _, err := h.Check(t.Context()); !errors.As(err, &shell) || shell.Yours || shell.TimedOut ||
		!strings.Contains(err.Error(), "exit status 4") || strings.Contains(err.Error(), "your startup files") {
		t.Fatalf("Check: %v, want a ShellError for the shell with only the tools' lines", err)
	}
}

func TestCheckReadsAShellWhoseStartupFileRenamesBuiltins(t *testing.T) {
	h := shellHome(t, "fzf", "zoxide")
	// The computer's own file takes the names that Lodge reads a startup
	// file with.
	system := filepath.Join(t.TempDir(), "bash.bashrc")
	if err := os.WriteFile(system, []byte("test() { return 1; }\nsource() { :; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.SetShellForTest(system, 30*time.Second)
	// Names that Check's own lines use, taken by the startup file as an
	// alias and as a function, and options that would stop or change them.
	h.appendTo(".bashrc", `alias printf='echo no'
alias declare='echo no'
function printf { echo no; }
function declare { echo no; }
function local { echo no; }
bind() { echo no; }
compgen() { echo no; }
IFS=:
set -u
set -f
alias z='echo mine'
alias multi='echo one
echo two'
`)
	rep := h.check()
	z := clash(t, rep, lodge.KindFunction, "z")
	if len(rep.Clashes) != 1 || z.YoursKind != lodge.KindAlias || z.Yours != "echo mine" ||
		len(rep.Dropped)+len(rep.Inactive)+len(rep.LostHooks) != 0 {
		t.Fatalf("the report is %+v, want the clash for z only", *rep)
	}
}

// TestCheckComparesLodgesOwnLines: the functions that stop `brew install`
// and `mise use -g` are part of the comparison, under the name OwnLines.
func TestCheckComparesLodgesOwnLines(t *testing.T) {
	// mise installs a tool of this setup, so `mise activate` sets up a
	// function that Lodge's own lines then wrap.
	h := shellHome(t, "zoxide", "node")
	rep := h.check()
	if want := []string{"mise", "zoxide", lodge.OwnLines}; !slices.Equal(rep.Tools, want) || !rep.Clean() || !rep.Compared {
		t.Fatalf("the report is %+v, want the parts %v and nothing found", *rep, want)
	}

	// A second `mise activate` in the person's file puts mise's own
	// function back.
	h.appendTo(".bashrc", `eval "$(mise activate bash)"`+"\n")
	rep = h.check()
	mise := clash(t, rep, lodge.KindFunction, "mise")
	if len(rep.Clashes) != 1 || mise.Tool != lodge.OwnLines || mise.YoursKind != lodge.KindFunction ||
		!strings.Contains(mise.Lodge, "__lodge_mise") || strings.Contains(mise.Yours, "__lodge_mise") {
		t.Fatalf("the report is %+v, want one clash for the function mise, of Lodge's own lines", *rep)
	}
	if len(rep.Dropped)+len(rep.Inactive)+len(rep.LostHooks) != 0 {
		t.Fatalf("the report is %+v, want the clash only", *rep)
	}

	// The person takes Lodge's functions away.
	h.write(".bashrc", h.entry()+"unset -f brew mise __lodge_brew __lodge_mise __lodge_stop\n")
	rep = h.check()
	if !slices.Equal(rep.Dropped, []string{lodge.OwnLines}) || len(rep.Clashes)+len(rep.Inactive)+len(rep.LostHooks) != 0 {
		t.Fatalf("the report is %+v, want Lodge's own lines under Dropped and nothing else", *rep)
	}
	// One of them only.
	h.write(".bashrc", h.entry()+"unset -f brew\n")
	rep = h.check()
	if brew := clash(t, rep, lodge.KindFunction, "brew"); len(rep.Clashes) != 1 || brew.Tool != lodge.OwnLines || brew.YoursKind != "" || len(rep.Dropped) != 0 {
		t.Fatalf("the report is %+v, want one clash for the function brew", *rep)
	}
}

func TestCheckKeepBashKeysAfterPersonalLines(t *testing.T) {
	h := shellHome(t, "fzf")
	if _, err := h.SetKeepBashKeys(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, personal string
		want           []lodge.BoundKey
	}{
		{"scalar prompt and personal bindings", `PROMPT_COMMAND=':'
bind -m emacs '"\C-xh": "PERSONAL"'
bind -m vi-insert -x '"\C-x": : personal-prefix'
`, []lodge.BoundKey{{Key: "Ctrl+X f", Tool: "fzf", Keymaps: []string{"emacs"}}}},
		{"replaced array", "PROMPT_COMMAND=(':')\n", nil},
		{"unset", "unset PROMPT_COMMAND\n", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h.write(".bashrc", h.entry()+tc.personal)
			rep := h.check()
			if !rep.KeepBashKeys || !rep.Compared || !slices.EqualFunc(rep.Keys, tc.want, func(a, b lodge.BoundKey) bool {
				return a.Key == b.Key && a.Tool == b.Tool && slices.Equal(a.Keymaps, b.Keymaps)
			}) {
				t.Errorf("Check: %+v, want observed shortcuts %+v", *rep, tc.want)
			}
		})
	}
}
