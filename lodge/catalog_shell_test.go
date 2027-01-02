package lodge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// The tests in this file start a real Bash with the real programs of the
// catalog's tools: Starship, fzf, direnv, Atuin and zoxide. They hold what
// a stand-in cannot: which keys a tool binds, that no tool takes another's
// alias, function or key by accident, and that the terminal still gets its
// window title and the last exit status.
//
// They run on a computer that has the programs on its PATH, as one with a
// Lodge setup has. On any other they skip. A shim of mise does not count as
// the program (realPath). With LODGE_TEST_REAL_TOOLS set
// to "require" they fail instead, so that a run that is meant to cover
// them cannot pass without them:
//
//	LODGE_TEST_REAL_TOOLS=require go test -run 'TestCatalogTools|TestTerminal' ./lodge/
const realToolsEnv = "LODGE_TEST_REAL_TOOLS"

// cannotRun skips the test, or fails it when the run requires the real
// tools.
func cannotRun(t *testing.T, why string) {
	t.Helper()
	if os.Getenv(realToolsEnv) == "require" {
		t.Fatalf("%s, and %s is \"require\"", why, realToolsEnv)
	}
	t.Skipf("%s: this test did not run", why)
}

// realPath returns this process's PATH without the folders that hold mise's
// shims. A shim is a link to mise, which looks in the working directory and
// the home directory for the tool to start. In the empty home of a test it
// finds none and fails, so a program that only a shim provides counts as
// missing here.
func realPath() string {
	var dirs []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" || holdsShims(dir) {
			continue
		}
		dirs = append(dirs, dir)
	}
	return strings.Join(dirs, string(os.PathListSeparator))
}

// holdsShims reports whether dir holds a link to a program named mise under
// another name, as the folder of mise's shims does.
func holdsShims(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink == 0 || entry.Name() == Mise {
			continue
		}
		target, err := os.Readlink(filepath.Join(dir, entry.Name()))
		if err == nil && filepath.Base(target) == Mise {
			return true
		}
	}
	return false
}

// realProgram returns the first program of that name on realPath.
func realProgram(name string) (string, error) {
	for _, dir := range filepath.SplitList(realPath()) {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			return path, nil
		}
	}
	return "", fmt.Errorf("%s: %w", name, exec.ErrNotFound)
}

// TestRealProgramIsNotAShimOfMise holds the rule of realPath with folders
// of its own: the folder with links to mise under other names is left out,
// so a program that a later folder holds is found there, and one that only
// a shim provides is missing. mise's own folder stays.
func TestRealProgramIsNotAShimOfMise(t *testing.T) {
	dir := t.TempDir()
	shims, bin, tools := filepath.Join(dir, "shims"), filepath.Join(dir, "bin"), filepath.Join(dir, "tools")
	for _, d := range []string{shims, bin, tools} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	program := func(path string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	mise := filepath.Join(bin, Mise)
	program(mise, 0o755)
	for _, name := range []string{"starship", "onlyshim"} {
		if err := os.Symlink(mise, filepath.Join(shims, name)); err != nil {
			t.Fatal(err)
		}
	}
	// A link that is named mise is the program, as Homebrew's is: its
	// folder holds no shim.
	if err := os.Symlink(mise, filepath.Join(tools, Mise)); err != nil {
		t.Fatal(err)
	}
	program(filepath.Join(tools, "starship"), 0o755)
	program(filepath.Join(tools, "notes"), 0o644)
	t.Setenv("PATH", strings.Join([]string{shims, "", bin, tools, filepath.Join(dir, "none")}, string(os.PathListSeparator)))

	want := strings.Join([]string{bin, tools, filepath.Join(dir, "none")}, string(os.PathListSeparator))
	if got := realPath(); got != want {
		t.Errorf("realPath is %q, want %q", got, want)
	}
	for name, want := range map[string]string{"starship": filepath.Join(tools, "starship"), Mise: mise} {
		if got, err := realProgram(name); err != nil || got != want {
			t.Errorf("realProgram(%q) = %q, %v; want %q", name, got, err, want)
		}
	}
	// A shim alone is not the program, and neither is a file that cannot
	// run.
	for _, name := range []string{"onlyshim", "notes", "absent"} {
		if got, err := realProgram(name); err == nil {
			t.Errorf("realProgram(%q) = %q, want an error", name, got)
		}
	}
}

// ownUseKeys are keys that a tool binds for its own lines to press: no
// person presses them, so the catalog does not state them.
var ownUseKeys = map[string][]string{
	// fzf's Alt+C types Ctrl+Z to change the editing mode and back, and
	// its lines redraw the prompt with Alt+(.
	"fzf": {"Ctrl+Z", "Alt+("},
}

// sharedKeys are the keys that two tools bind on purpose, by keymap, with
// the tools in the order they load: the last one has the key. A new one
// goes here, and into the design's section on clash checks.
var sharedKeys = map[string][]string{
	// Atuin's search takes the place of fzf's.
	`emacs \C-r`:     {"fzf", "atuin"},
	`vi-insert \C-r`: {"fzf", "atuin"},
}

// realTools returns a client with an empty home directory and realPath,
// the catalog, and the catalog's shell lines in the order they load. It
// skips the test when a tool's program is missing.
func realTools(t *testing.T) (*Client, catalog, []shellStep) {
	t.Helper()
	cat, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	var choices Choices
	var missing []string
	for _, name := range slices.Sorted(maps.Keys(cat)) {
		if cat[name].Shell == "" {
			continue
		}
		choices.Tools = append(choices.Tools, name)
		if _, err := realProgram(name); err != nil {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		cannotRun(t, "not on PATH: "+strings.Join(missing, ", "))
	}
	for _, name := range choices.Tools {
		path, _ := realProgram(name)
		t.Logf("%s is %s", name, path)
	}
	home := t.TempDir()
	c := &Client{
		home:       home,
		env:        []string{"PATH=" + realPath(), "LC_ALL=C.UTF-8", "USER=lodge", "HOME=" + home},
		shellLimit: time.Minute,
	}
	return c, cat, shellSteps(choices, cat)
}

// snapshots runs the steps in one Bash and returns its state before the
// first and after each.
func snapshots(t *testing.T, c *Client, steps []shellStep) []*shellState {
	t.Helper()
	bash, ok := c.find("bash")
	if !ok {
		t.Fatal("bash is not on PATH")
	}
	const mark = "lodge-catalog-test"
	var script strings.Builder
	script.WriteString(dumpFunction(mark) + dumpCall(snapshotBase))
	names := []string{snapshotBase}
	for _, step := range steps {
		script.WriteString(step.lines)
		if step.name == BashKeysLines {
			script.WriteString(finishBashKeys)
		}
		script.WriteString(dumpCall(step.name))
		names = append(names, step.name)
	}
	read, err := c.readShell(t.Context(), bash, script.String(), mark, false, names)
	if err != nil {
		t.Fatalf("a Bash with the lines of %d tools: %v", len(steps), err)
	}
	states := make([]*shellState, len(names))
	for i, name := range names {
		states[i] = read[name]
	}
	return states
}

// changed returns the things whose value in after is not the one in
// before: "alias NAME", "function NAME", "key KEYMAP SEQUENCE" and
// "hook VARIABLE COMMAND".
func changed(before, after *shellState) []string {
	var things []string
	for name, value := range after.aliases {
		if had, ok := before.aliases[name]; !ok || had != value {
			things = append(things, "alias "+name)
		}
	}
	for name, value := range after.functions {
		if had, ok := before.functions[name]; !ok || had != value {
			things = append(things, "function "+name)
		}
	}
	for key, value := range after.keys {
		if had, ok := before.keys[key]; !ok || had != value {
			things = append(things, "key "+key)
		}
	}
	for variable, commands := range after.hooks {
		for _, command := range commands {
			if !slices.Contains(before.hooks[variable], command) {
				things = append(things, "hook "+variable+" "+command)
			}
		}
	}
	slices.Sort(things)
	return things
}

// TestCatalogToolsBindTheKeysTheyState loads each tool's lines alone and
// compares the keys they bind in Bash's default keymap with the entry's
// `keys`.
// arrowKeys are the sequences that a terminal sends for Up, Down, Right and
// Left, in its two modes. No catalog tool takes one: Atuin loads with
// --disable-up-arrow.
var arrowKeys = []string{`\e[A`, `\eOA`, `\e[B`, `\eOB`, `\e[C`, `\eOC`, `\e[D`, `\eOD`}

func TestCatalogToolsBindTheKeysTheyState(t *testing.T) {
	c, _, steps := realTools(t)
	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			states := snapshots(t, c, []shellStep{step})
			things := changed(states[0], states[1])
			if len(things) == 0 {
				t.Fatalf("the lines of %s set nothing up in a Bash:\n%s", step.name, step.lines)
			}
			var bound []string
			for _, thing := range things {
				seq, ok := strings.CutPrefix(thing, "key emacs ")
				if !ok {
					continue
				}
				// The catalog says that these stay Bash's.
				if slices.Contains(arrowKeys, seq) {
					t.Errorf("the lines of %s change the arrow key %s", step.name, seq)
				}
				// Any other sequence of several keys is the tool's own
				// business.
				if name := KeyName(seq); name != seq && !slices.Contains(ownUseKeys[step.name], name) {
					bound = append(bound, name)
				}
			}
			slices.Sort(bound)
			want := slices.Sorted(slices.Values(step.keys))
			if !slices.Equal(bound, want) {
				t.Errorf("the lines of %s bind %v, and catalog/%s.toml states %v", step.name, bound, step.name, want)
			}
		})
	}
}

// TestCatalogToolsTakeNothingFromEachOther loads every tool's lines in the
// order of the catalog. A thing that two tools set is a clash, unless it is
// a key in sharedKeys.
func TestCatalogToolsTakeNothingFromEachOther(t *testing.T) {
	c, _, steps := realTools(t)
	states := snapshots(t, c, steps)
	setBy := map[string][]string{}
	for i, step := range steps {
		things := changed(states[i], states[i+1])
		if len(things) == 0 {
			t.Errorf("the lines of %s set nothing up after the tools before it", step.name)
		}
		for _, thing := range things {
			setBy[thing] = append(setBy[thing], step.name)
		}
	}
	shared := map[string][]string{}
	for thing, tools := range setBy {
		if len(tools) < 2 {
			continue
		}
		key, isKey := strings.CutPrefix(thing, "key ")
		if !isKey {
			t.Errorf("%s set the %s, each in turn: the last one wins, and the others lose it", strings.Join(tools, " and "), thing)
			continue
		}
		shared[key] = tools
	}
	if !maps.EqualFunc(shared, sharedKeys, slices.Equal[[]string]) {
		t.Errorf("the tools share the keys %v, want %v", shared, sharedKeys)
	}
	// What Check tells a person about a shared key is what Bash does.
	for _, key := range boundKeys(steps) {
		seq, _ := keySequence(key.Key)
		want := sharedKeys["emacs "+seq]
		if got := append(slices.Clone(key.Also), key.Tool); len(want) > 0 && !slices.Equal(got, want) || len(want) == 0 && len(key.Also) > 0 {
			t.Errorf("the catalog gives %s to %v in turn, and Bash to %v", key.Key, got, want)
		}
		if final := states[len(states)-1].keys["emacs "+seq]; final == states[0].keys["emacs "+seq] {
			t.Errorf("%s is %q with every tool loaded, as without any", key.Key, final)
		}
	}
}

var (
	oscTitle    = regexp.MustCompile(`\x1b\]0;[^\x07\x1b]*(\x07|\x1b\\)`)
	oscPostexec = regexp.MustCompile(`\x1b\]666;vte\.shell\.postexec=(\d+)`)
	oscPrompt   = regexp.MustCompile(`\x1b\]133;[AB]`)
)

// terminalRun starts an interactive Bash on a pseudo-terminal, as a
// terminal window does, with the startup file rc. It types words and
// returns what the terminal got.
func terminalRun(t *testing.T, c *Client, script, rc, words string) []byte {
	t.Helper()
	bash, _ := c.find("bash")
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	// util-linux's script gives the shell a terminal, and passes it what
	// this test writes.
	cmd := exec.CommandContext(ctx, script, "-qec", shellQuote(bash)+" --noprofile --rcfile "+shellQuote(rc)+" -i", "/dev/null")
	cmd.Dir = c.home
	// A terminal that loads its script names itself this way.
	cmd.Env = append(slices.Clone(c.env), "TERM=xterm-256color", "VTE_VERSION=8200")
	cmd.Stdin = strings.NewReader(words)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("a Bash on a pseudo-terminal with %s: %v\n%q", rc, err, out.String())
	}
	return out.Bytes()
}

// stockBashrc is the ~/.bashrc of a new account on Debian.
const stockBashrc = "/etc/skel/.bashrc"

// TestTerminalStillGetsItsTitleAndTheExitStatus loads the terminal's own
// startup script, as every Bash in a terminal does on Debian forky, and
// then Lodge's lines for every tool of the catalog. The terminal must get
// the window title at each prompt and the exit status of each command, as
// it does without Lodge. It must also get no fewer prompt marks than from
// a new account's Bash (ADR-0017).
func TestTerminalStillGetsItsTitleAndTheExitStatus(t *testing.T) {
	c, cat, steps := realTools(t)
	// The script that /etc/bash.bashrc loads for a terminal.
	scripts, _ := filepath.Glob("/etc/profile.d/vte*.sh")
	if len(scripts) == 0 {
		cannotRun(t, "this computer has no terminal script (/etc/profile.d/vte*.sh)")
	}
	terminalScript := scripts[len(scripts)-1]
	script, err := exec.LookPath("script")
	if err != nil {
		cannotRun(t, "script, of util-linux, is not on PATH")
	}

	var choices Choices
	for _, step := range steps {
		choices.Tools = append(choices.Tools, step.name)
	}
	files := map[string]string{
		lodgeDir + "/shell.bash": render(choices, cat)[srcLodgeDir+"/shell.bash"],
		".bashrc":                bashEntry,
		// What Bash reads for a terminal window, in its order.
		"rc-without-lodge": ". " + shellQuote(terminalScript) + "\n",
		"rc-with-lodge":    ". " + shellQuote(terminalScript) + "\n. ~/.bashrc\n",
		"rc-stock":         ". " + shellQuote(terminalScript) + "\n. " + stockBashrc + "\n",
	}
	for rel, content := range files {
		if err := os.MkdirAll(filepath.Dir(c.abs(rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(c.abs(rel), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	read := func(out []byte) (titles int, statuses []string) {
		for _, m := range oscPostexec.FindAllSubmatch(out, -1) {
			statuses = append(statuses, string(m[1]))
		}
		return len(oscTitle.FindAll(out, -1)), statuses
	}
	const commands = "(exit 7)\ntrue\nexit\n"
	without := terminalRun(t, c, script, c.abs("rc-without-lodge"), commands)
	wantTitles, wantStatuses := read(without)
	// One prompt before each of the three commands.
	if wantTitles < 3 || !slices.Equal(wantStatuses, []string{"0", "7", "0"}) {
		cannotRun(t, fmt.Sprintf("%s sends %d window titles and the exit statuses %v without Lodge, not 3 titles and 0, 7, 0",
			terminalScript, wantTitles, wantStatuses))
	}

	with := terminalRun(t, c, script, c.abs("rc-with-lodge"), commands)
	titles, statuses := read(with)
	if titles != wantTitles {
		t.Errorf("with Lodge's lines the terminal got %d window titles, want %d as without", titles, wantTitles)
	}
	if !slices.Equal(statuses, wantStatuses) {
		t.Errorf("with Lodge's lines the terminal got the exit statuses %v, want %v as without", statuses, wantStatuses)
	}
	// Lodge's lines did load: Starship's prompt came in place of Bash's.
	if !bytes.Contains(with, []byte("❯")) {
		t.Errorf("the terminal did not get Starship's prompt, so Lodge's lines did not load:\n%q", with)
	}
	// The prompt marks. Lodge does not put them back after Starship
	// (ADR-0017), because a new account has none either: its ~/.bashrc
	// sets the prompt after the terminal's script marked it.
	marks := len(oscPrompt.FindAll(with, -1))
	if _, err := os.Stat(stockBashrc); err != nil {
		t.Logf("prompt marks (OSC 133 A and B): %d with the terminal's script only, %d with Lodge; this computer has no %s to compare with",
			len(oscPrompt.FindAll(without, -1)), marks, stockBashrc)
		return
	}
	stock := len(oscPrompt.FindAll(terminalRun(t, c, script, c.abs("rc-stock"), commands), -1))
	t.Logf("prompt marks (OSC 133 A and B): %d with the terminal's script only, %d in a new account, %d with Lodge",
		len(oscPrompt.FindAll(without, -1)), stock, marks)
	if marks < stock {
		t.Errorf("with Lodge's lines the terminal got %d prompt marks, and %d from a new account's Bash: a person would lose them (ADR-0017)", marks, stock)
	}
}

// TestCatalogToolsHaveTheInstallersOwnNames asks the real Homebrew and the
// real mise for every catalog entry. Homebrew must know each of its
// entries under the entry's name, not as an alias, and mise must build in
// each language (ADR-0005, ADR-0014). Homebrew answers from the list of
// formulae it has on this computer.
func TestCatalogToolsHaveTheInstallersOwnNames(t *testing.T) {
	brew, errBrew := exec.LookPath(Brew)
	mise, errMise := exec.LookPath(Mise)
	if errBrew != nil || errMise != nil {
		cannotRun(t, "Homebrew or mise is not on the PATH")
	}
	cat, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	var formulae []string
	for _, name := range slices.Sorted(maps.Keys(cat)) {
		tool := cat[name]
		if tool.Installer == Brew {
			formulae = append(formulae, tool.Package)
			continue
		}
		out, err := exec.CommandContext(ctx, mise, "registry", tool.Package).Output()
		if err != nil {
			t.Errorf("mise registry %s: %v", tool.Package, err)
			continue
		}
		if core := strings.HasPrefix(string(out), "core:"); core != tool.Language {
			t.Errorf("mise's backends for %s are %q, and the catalog says language = %v", name, strings.TrimSpace(string(out)), tool.Language)
		}
	}
	cmd := exec.CommandContext(ctx, brew, append([]string{"info", "--json=v2", "--formula"}, formulae...)...)
	cmd.Env = append(os.Environ(), brewQuestion...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("brew info: %v\n%s", err, stderr.String())
	}
	var info struct {
		Formulae []struct {
			Name string `json:"name"`
		} `json:"formulae"`
	}
	if err := json.Unmarshal(out, &info); err != nil {
		t.Fatalf("brew info: %v", err)
	}
	var got []string
	for _, formula := range info.Formulae {
		got = append(got, formula.Name)
	}
	if !slices.Equal(got, formulae) {
		t.Fatalf("Homebrew knows the catalog's entries as\n%q, want their own names\n%q", got, formulae)
	}
}

// TestStarshipTakesLodgesPromptSettings gives the real Starship the
// settings file that ships, and requires a prompt without a warning: a
// setting that Starship does not know makes it print one at every prompt.
func TestStarshipTakesLodgesPromptSettings(t *testing.T) {
	starship, err := realProgram("starship")
	if err != nil {
		cannotRun(t, "not on PATH: starship")
	}
	t.Logf("starship is %s", starship)
	home := t.TempDir()
	settings := filepath.Join(home, "starship.toml")
	if err := os.WriteFile(settings, []byte(mustCatalog(t)["starship"].SettingsText), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"0", "1"} {
		cmd := exec.Command(starship, "prompt", "--status", status)
		cmd.Dir = home
		cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "LC_ALL=C.UTF-8", "USER=lodge", "TERM=xterm-256color", "STARSHIP_CONFIG=" + settings}
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil || stderr.Len() > 0 {
			t.Fatalf("starship prompt --status %s: %v\n%s", status, err, stderr.String())
		}
		// One line that ends with the mark: green after a command that
		// worked, red after one that failed.
		colour := map[string]string{"0": "32", "1": "31"}[status]
		if got := stdout.String(); strings.Contains(got, "\n") || !strings.Contains(got, "\x1b["+colour+"m>") {
			t.Fatalf("after status %s the prompt is %q", status, got)
		}
	}
}

// TestLodgesOwnLinesWrapTheRealMise loads the lines of a setup whose tool
// mise installs: `mise activate`, then Lodge's own lines. The function that
// mise set up still runs in this shell, and `mise use -g` stops for a tool
// that Homebrew installs.
func TestLodgesOwnLinesWrapTheRealMise(t *testing.T) {
	mise, err := realProgram("mise")
	if err != nil {
		cannotRun(t, "not on PATH: mise")
	}
	t.Logf("mise is %s", mise)
	cat := mustCatalog(t)
	steps := shellSteps(Choices{Version: choicesVersion, Tools: []string{"node"}}, cat)
	if len(steps) != 2 || steps[0].name != "mise" || steps[1].name != OwnLines {
		t.Fatalf("the setup has %d parts, want mise's lines and Lodge's own", len(steps))
	}
	home := t.TempDir()
	script := steps[0].lines + `
declare -f mise | grep -c 'deactivate | shell | sh'
` + steps[1].lines + `
declare -f __lodge_mise | grep -c 'deactivate | shell | sh'
declare -f mise | grep -c '__lodge_mise "\$@"'
mise use -g bat; echo "bat $?"
mise use -g node@22 2>/dev/null; echo "node $?"
echo "hook ${PROMPT_COMMAND-none}"
# mise's own function runs what the program prints in this shell.
mise deactivate; echo "deactivate $?"
echo "hook ${PROMPT_COMMAND-none} $(type -t _mise_hook_prompt_command)"
# The deactivation takes the function mise away, and with it Lodge's.
echo "mise is a $(type -t mise)"
`
	cmd := exec.CommandContext(t.Context(), "bash", "--noprofile", "--norc", "-c", script)
	cmd.Dir = home
	cmd.Env = []string{"HOME=" + home, "PATH=" + realPath(), "LC_ALL=C.UTF-8", "USER=lodge"}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("bash: %v\n%s", err, stderr.String())
	}
	const want = "1\n1\n1\nbat 1\nnode 1\nhook _mise_hook_prompt_command\ndeactivate 0\nhook  \nmise is a file\n"
	if stdout.String() != want {
		t.Errorf("the shell printed\n%s\nwant\n%s", stdout.String(), want)
	}
	const stop = "lodge: Lodge installs bat with Homebrew, so that one installer holds each tool. To install it:\n  lodge install bat\nTo go on with mise:\n  command mise use -g bat\n"
	if stderr.String() != stop {
		t.Errorf("the shell said\n%s\nwant\n%s", stderr.String(), stop)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "mise")); err == nil {
		t.Error("mise wrote its global config: a call that Lodge stops reached the program")
	}
}

func TestCatalogToolsKeepBashKeys(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tools []string
		want  []BoundKey
	}{
		{"both", []string{"fzf", "atuin"}, []BoundKey{
			{Key: "Ctrl+X h", Tool: "atuin", Keymaps: []string{"emacs", "vi-insert"}},
			{Key: "Ctrl+X f", Tool: "fzf", Keymaps: []string{"emacs", "vi-insert"}},
		}},
		{"fzf only", []string{"fzf"}, []BoundKey{
			{Key: "Ctrl+X h", Tool: "fzf", Keymaps: []string{"emacs", "vi-insert"}},
			{Key: "Ctrl+X f", Tool: "fzf", Keymaps: []string{"emacs", "vi-insert"}},
		}},
		{"atuin only", []string{"atuin"}, []BoundKey{{Key: "Ctrl+X h", Tool: "atuin", Keymaps: []string{"emacs", "vi-insert"}}}},
		{"neither", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, cat, _ := realTools(t)
			c.env = append(c.env, "INPUTRC=/dev/null", "ATUIN_AUTO_SYNC=false", "ATUIN_UPDATE_CHECK=false", "ATUIN_DAEMON__ENABLED=false")
			steps := shellSteps(Choices{Tools: tc.tools, KeepBashKeys: true}, cat)
			states := snapshots(t, c, steps)
			last := states[len(states)-1]
			if got := observedBashKeys(last); !slices.EqualFunc(got, tc.want, func(a, b BoundKey) bool {
				return a.Tool == b.Tool && a.Key == b.Key && slices.Equal(a.Keymaps, b.Keymaps)
			}) {
				t.Errorf("observed shortcuts = %+v, want %+v", got, tc.want)
			}
			for _, mode := range keymaps {
				for _, seq := range append(slices.Clone(arrowKeys), `\C-r`, `\C-t`, `\C-z`, `\ec`, `/`) {
					id := mode + " " + seq
					if last.keys[id] != states[0].keys[id] {
						t.Errorf("%s: %q became %q", id, states[0].keys[id], last.keys[id])
					}
				}
			}
		})
	}
}

func TestCatalogToolsKeepPersonalBindingsOnSource(t *testing.T) {
	c, cat, _ := realTools(t)
	c.env = append(c.env, "INPUTRC=/dev/null", "ATUIN_AUTO_SYNC=false", "ATUIN_UPDATE_CHECK=false", "ATUIN_DAEMON__ENABLED=false")
	personal := shellStep{name: "personal", lines: `
for m in emacs vi-insert vi-command; do
  bind -m "$m" '"\C-z": "PERSONAL-Z"'
  bind -m "$m" '"\C-t": "PERSONAL-T"'
  bind -m "$m" '"/": "PERSONAL-SLASH"'
  bind -m "$m" -x '"\C-r": : my-r'
  bind -m "$m" -x '"\ec": : my-alt-c'
  bind -m "$m" -x '"\e[A": : my-up'
done
bind -m emacs -x '"\C-xh": : my-h'
bind -m emacs '"\C-xfg": "LONGER"'
bind -m vi-insert -x '"\C-x": : my-prefix'
`}
	steps := shellSteps(Choices{Tools: []string{"fzf", "atuin", "zoxide"}, KeepBashKeys: true}, cat)
	var script strings.Builder
	for _, step := range steps {
		script.WriteString(step.lines)
	}
	before := snapshots(t, c, []shellStep{personal})[1]
	states := snapshots(t, c, []shellStep{
		{name: "first", lines: script.String() + personal.lines + finishBashKeys},
		{name: "second", lines: script.String() + finishBashKeys},
	})
	for _, after := range states[1:] {
		if !maps.Equal(before.keys, after.keys) {
			t.Errorf("personal bindings changed: %v", changed(before, after))
		}
	}
}

// Run on a PTY: the inputrc conditional and Atuin's preexec installer
// depend on the real first prompt, not the simulation used by Check.
func TestTerminalKeepBashKeysAfterPersonalStartup(t *testing.T) {
	c, cat, _ := realTools(t)
	script, err := realProgram("script")
	if err != nil {
		cannotRun(t, "script, of util-linux, is not on PATH")
	}
	c.env = append(c.env, "INPUTRC="+c.abs(".inputrc"), "ATUIN_AUTO_SYNC=false", "ATUIN_UPDATE_CHECK=false", "ATUIN_DAEMON__ENABLED=false")
	write := func(rel, text string) {
		t.Helper()
		path := c.abs(rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	choices := Choices{Tools: []string{"atuin", "fzf"}, KeepBashKeys: true}
	write(lodgeDir+"/shell.bash", render(choices, cat)[srcShellFile])
	write(".inputrc", `$if mode=vi
"\C-o": "echo INPUTRC-LOADED\n"
$endif
`)
	write("rc-vi", bashEntry+`set -o vi
PROMPT_COMMAND='echo PERSONAL-PROMPT'
`)
	out := terminalRun(t, c, script, c.abs("rc-vi"), "\x0fbind -m vi-insert -s\natuin history list --format '{command}'\nexit\n")
	for _, want := range []string{"\r\nPERSONAL-PROMPT\r\n", "\rINPUTRC-LOADED\r\n", `"\C-xh": "\C-x\C-_Lh1\C-x\C-_Lh0"`, "\recho INPUTRC-LOADED\r\n"} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("the first prompt did not leave %q in the terminal:\n%q", want, out)
		}
	}
	write("rc-atuin", bashEntry+`eval "$(atuin init bash)"
`)
	out = terminalRun(t, c, script, c.abs("rc-atuin"), "bind -m emacs -s; bind -m emacs -X\nexit\n")
	for _, want := range []string{`"\C-r": "`, `"\e[A": "`, `"\C-xh": "\C-x\C-_Lh1\C-x\C-_Lh0"`} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("personal Atuin startup did not leave %q in the terminal:\n%q", want, out)
		}
	}
}
