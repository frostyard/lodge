package lodge

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// ownChoices is a setup that has a tool from each installer, a catalog tool
// with the installer that is not the catalog's, and a tool outside the
// catalog.
func ownChoices() Choices {
	return Choices{
		Version:   choicesVersion,
		Tools:     []string{"bat", "htop", "node", "python@3.13", "shellcheck"},
		Installer: map[string]string{"htop": Brew, "python@3.13": Brew, "shellcheck": Mise},
	}
}

// listOf returns the tools of one list of Lodge's own lines.
func listOf(t *testing.T, lines, variable string) []string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^` + variable + `=' (.*) '$`).FindStringSubmatch(lines)
	if m == nil {
		t.Fatalf("Lodge's own lines do not set %s:\n%s", variable, lines)
	}
	return strings.Fields(m[1])
}

// TestLodgesOwnLinesKnowEachToolsInstaller reads the three lists that the
// lines hold.
func TestLodgesOwnLinesKnowEachToolsInstaller(t *testing.T) {
	cat := mustCatalog(t)
	step := installerStep(ownChoices(), cat)
	if step.name != OwnLines || len(step.keys) != 0 {
		t.Fatalf("the step is %q with the keys %v, want %q and no key", step.name, step.keys, OwnLines)
	}
	for _, mark := range []string{"@BREW@", "@MISE@", "@SETUP@"} {
		if strings.Contains(step.lines, mark) {
			t.Fatalf("the lines still hold the mark %s", mark)
		}
	}
	brews, mises := listOf(t, step.lines, "__lodge_with_brew"), listOf(t, step.lines, "__lodge_with_mise")
	kept := listOf(t, step.lines, "__lodge_mise_setup")

	if want := []string{"go", "node", "python", "shellcheck"}; !slices.Equal(mises, want) {
		t.Errorf("mise's tools are %v, want %v: the catalog's languages, and the tool that the setup gives to mise", mises, want)
	}
	if want := []string{"node", "shellcheck"}; !slices.Equal(kept, want) {
		t.Errorf("the setup's tools from mise are %v, want %v", kept, want)
	}
	// Homebrew has every other catalog tool, and the setup's own two.
	want := []string{"htop", "python@3.13"}
	for name, tool := range cat {
		if tool.Installer == Brew && name != "shellcheck" {
			want = append(want, name)
		}
	}
	slices.Sort(want)
	if !slices.Equal(brews, want) {
		t.Errorf("Homebrew's tools are %v, want %v", brews, want)
	}
	for _, name := range append(slices.Clone(brews), mises...) {
		if !toolName.MatchString(name) {
			t.Errorf("the lines hold %q, which is not a tool's name", name)
		}
	}

	// A setup without a tool still knows the catalog.
	empty := installerStep(Choices{Version: choicesVersion}, cat)
	if got := listOf(t, empty.lines, "__lodge_with_mise"); !slices.Equal(got, []string{"go", "node", "python"}) {
		t.Errorf("mise's tools for a setup without a tool are %v", got)
	}
	if got := listOf(t, empty.lines, "__lodge_mise_setup"); len(got) != 0 {
		t.Errorf("the setup's tools from mise for a setup without a tool are %v", got)
	}
}

// TestLodgesOwnLinesAreTheLastPartOfTheShellFile: every setup has them,
// after mise's and the tools' lines.
func TestLodgesOwnLinesAreTheLastPartOfTheShellFile(t *testing.T) {
	cat := mustCatalog(t)
	for name, choices := range map[string]Choices{
		"no tool":          {Version: choicesVersion},
		"tools":            {Version: choicesVersion, Tools: []string{"node", "starship", "zoxide"}},
		"a tool from mise": ownChoices(),
	} {
		steps := shellSteps(choices, cat)
		if len(steps) == 0 || steps[len(steps)-1].name != OwnLines {
			t.Errorf("%s: the last part is not Lodge's own lines: %d parts", name, len(steps))
			continue
		}
		shell := render(choices, cat)[srcLodgeDir+"/shell.bash"]
		if !strings.HasSuffix(shell, "\n# "+OwnLines+"\n"+steps[len(steps)-1].lines) || !strings.HasSuffix(shell, "\n}\n") {
			t.Errorf("%s: shell.bash does not end with Lodge's own lines and a newline", name)
		}
	}
}

// ownShell is a home with stand-ins for brew and mise, each of which
// prints how it was called and ends with status 7 for `fail`.
type ownShell struct {
	t         *testing.T
	home, bin string
	lines     string
}

func newOwnShell(t *testing.T) *ownShell {
	t.Helper()
	root := t.TempDir()
	s := &ownShell{t: t, home: filepath.Join(root, "home"), bin: filepath.Join(root, "bin")}
	for _, dir := range []string{filepath.Join(s.home, "project"), s.bin} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"brew", "mise"} {
		script := "#!/bin/sh\necho \"REAL " + name + ": $*\"\n[ \"$1\" != fail ] || exit 7\n"
		if err := os.WriteFile(filepath.Join(s.bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s.lines = installerStep(ownChoices(), mustCatalog(t)).lines
	return s
}

// run runs a script in a Bash that has nothing but the stand-ins, in the
// project folder of the home, and returns what it printed on each stream
// and its status.
func (s *ownShell) run(script string) (stdout, stderr string, status int) {
	s.t.Helper()
	ctx, cancel := context.WithTimeout(s.t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "--noprofile", "--norc", "-c", script)
	cmd.Dir = filepath.Join(s.home, "project")
	cmd.Env = []string{"HOME=" + s.home, "PATH=" + s.bin + ":/usr/bin:/bin", "PWD=" + cmd.Dir}
	var out, errs strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errs
	err := cmd.Run()
	if ctx.Err() != nil {
		s.t.Fatalf("the shell did not end in 20 seconds:\n%s", script)
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return out.String(), errs.String(), exit.ExitCode()
	} else if err != nil {
		s.t.Fatalf("bash: %v", err)
	}
	return out.String(), errs.String(), 0
}

// TestBrewAndMiseStopForAToolThatLodgeInstallsAnotherWay runs Lodge's own
// lines in a real Bash and calls `brew` and `mise` as a person does.
func TestBrewAndMiseStopForAToolThatLodgeInstallsAnotherWay(t *testing.T) {
	s := newOwnShell(t)
	const (
		toMise = "lodge: Lodge installs %s with mise, so that one installer holds each tool. To install it:\n  lodge install %s\nTo go on with Homebrew:\n  command %s\n"
		toBrew = "lodge: Lodge installs %s with Homebrew, so that one installer holds each tool. To install it:\n  lodge install %s\nTo go on with mise:\n  command %s\n"
		kept   = "lodge: %s is in your setup, and Lodge writes the version that mise installs. To change it:\n  lodge install %s\nTo go on with mise:\n  command %s\n"
	)
	say := func(format, tool, install, typed string) string {
		return fmt.Sprintf(format, tool, install, typed)
	}
	for _, tc := range []struct {
		// call is what the person types; in is "~" for the home directory.
		call, in string
		// stop is what Lodge says when it stops the call. A call that goes
		// on reaches the program with the same words.
		stop string
	}{
		// Homebrew asked for a tool that mise installs.
		{call: "brew install node", stop: say(toMise, "node", "node", "brew install node")},
		{call: "brew install node@22 jq", stop: say(toMise, "node", "node --version 22", "brew install node@22 jq")},
		{call: "brew install jq go", stop: say(toMise, "go", "go", "brew install jq go")},
		{call: "brew install homebrew/core/python", stop: say(toMise, "python", "python", "brew install homebrew/core/python")},
		{call: "brew install -q shellcheck", stop: say(toMise, "shellcheck", "shellcheck", "brew install -q shellcheck")},
		// Homebrew asked for what it installs, or for something else.
		{call: "brew install bat"},
		{call: "brew install htop jq"},
		{call: "brew install python@3.13"},
		{call: "brew install unknown-tool"},
		{call: "brew install --cask node"},
		{call: "brew install node --cask"},
		{call: "brew install"},
		{call: "brew upgrade node"},
		{call: "brew uninstall node"},
		{call: "brew info node"},
		{call: "brew reinstall node"},
		{call: "brew"},
		// mise asked to keep a tool for the whole computer that Homebrew
		// installs.
		{call: "mise use -g bat", stop: say(toBrew, "bat", "bat", "mise use -g bat")},
		{call: "mise use --global bat@latest", stop: say(toBrew, "bat", "bat", "mise use --global bat@latest")},
		{call: "mise u -g htop", stop: say(toBrew, "htop", "htop", "mise u -g htop")},
		{call: "mise use -gy ripgrep", stop: say(toBrew, "ripgrep", "ripgrep", "mise use -gy ripgrep")},
		{call: "mise use -fg deno jq", stop: say(toBrew, "jq", "jq", "mise use -fg deno jq")},
		{call: "mise use --override bat", stop: say(toBrew, "bat", "bat", "mise use --override bat")},
		{call: "mise use --override --env staging bat", stop: say(toBrew, "bat", "bat", "mise use --override --env staging bat")},
		// Of --global, --path and --env, mise follows the last one.
		{call: "mise use -p mise.toml -g bat", stop: say(toBrew, "bat", "bat", "mise use -p mise.toml -g bat")},
		{call: "mise use --env staging --global bat", stop: say(toBrew, "bat", "bat", "mise use --env staging --global bat")},
		{call: "mise use --path=mise.toml -gy bat", stop: say(toBrew, "bat", "bat", "mise use --path=mise.toml -gy bat")},
		{call: "mise use -g 'bat[a=b]'", stop: say(toBrew, "bat", "bat", `mise use -g bat\[a=b\]`)},
		{call: "mise use bat", in: "~", stop: say(toBrew, "bat", "bat", "mise use bat")},
		// mise asked for a tool of the setup that it installs.
		{call: "mise use -g node@22", stop: say(kept, "node", "node --version 22", "mise use -g node@22")},
		{call: "mise use -g node", stop: say(kept, "node", "node --version <version>", "mise use -g node")},
		{call: "mise use -g -j 4 shellcheck@0.10", stop: say(kept, "shellcheck", "shellcheck --version 0.10", "mise use -g -j 4 shellcheck@0.10")},
		// mise asked for what it installs and the setup does not hold, for
		// a folder's tools, or for something else.
		{call: "mise use -g go"},
		{call: "mise use -g python@3.12"},
		{call: "mise use -g deno"},
		{call: "mise use bat"},
		{call: "mise use node@22"},
		{call: "mise use -y bat"},
		{call: "mise use -p mise.toml bat", in: "~"},
		{call: "mise use --path=mise.toml bat", in: "~"},
		{call: "mise use -e staging bat", in: "~"},
		{call: "mise use -C /tmp bat", in: "~"},
		{call: "mise use --path mise.toml bat", in: "~"},
		{call: "mise use --env staging bat", in: "~"},
		{call: "mise use --env=staging bat", in: "~"},
		{call: "mise use --cd /tmp bat", in: "~"},
		{call: "mise use --cd=/tmp bat", in: "~"},
		{call: "mise use -g aqua:sharkdp/bat"},
		{call: "mise use -g cargo:bat@latest"},
		{call: "mise use -g -p mise.toml bat"},
		{call: "mise use --global --path mise.toml bat"},
		{call: "mise use -g --path=mise.toml bat"},
		{call: "mise use -g -e staging bat"},
		{call: "mise use --global --env staging bat"},
		{call: "mise use -g --env=staging bat"},
		{call: "mise use -C /tmp bat"},
		{call: "mise use -g -n", in: "~"},
		{call: "mise use -g --remove bat"},
		{call: "mise use -g"},
		{call: "mise install bat"},
		{call: "mise install bat", in: "~"},
		{call: "mise exec bat -- bat"},
		{call: "mise ls -g bat"},
		{call: "mise unuse -g node"},
		{call: "mise"},
	} {
		t.Run(tc.call, func(t *testing.T) {
			script := s.lines + "\n"
			if tc.in == "~" {
				script += "cd ~\n"
			}
			stdout, stderr, status := s.run(script + tc.call)
			program, words, _ := strings.Cut(tc.call, " ")
			// What reaches the program has the shell's quotes removed.
			reached := "REAL " + program + ": " + strings.ReplaceAll(words, "'", "") + "\n"
			if tc.stop == "" {
				if stdout != reached || stderr != "" || status != 0 {
					t.Fatalf("the call printed %q and %q with status %d, want it to reach the program: %q", stdout, stderr, status, reached)
				}
				return
			}
			if stdout != "" || status != 1 {
				t.Fatalf("the call printed %q with status %d, want nothing from the program and status 1", stdout, status)
			}
			if stderr != tc.stop {
				t.Fatalf("Lodge said\n%s\nwant\n%s", stderr, tc.stop)
			}
		})
	}
}

// TestMiseUseTakesAFlagsValueForNoTool: the word after a flag that takes a
// value is not a tool, also when it is a tool's name.
func TestMiseUseTakesAFlagsValueForNoTool(t *testing.T) {
	s := newOwnShell(t)
	for _, flag := range []string{
		"-e", "--env", "-E", "-j", "--jobs", "-p", "--path", "-C", "--cd",
		"--postinstall", "--tool-option", "--minimum-release-age", "--remove",
	} {
		call := "use " + flag + " bat -g deno"
		if stdout, stderr, status := s.run(s.lines + "\nmise " + call); stdout != "REAL mise: "+call+"\n" || stderr != "" || status != 0 {
			t.Errorf("mise %s: %q and %q with status %d, want it to reach the program", call, stdout, stderr, status)
		}
		// The word after the value is a tool again.
		call = "use " + flag + " deno -g bat"
		if stdout, stderr, status := s.run(s.lines + "\nmise " + call); stdout != "" || status != 1 || !strings.Contains(stderr, "lodge install bat\n") {
			t.Errorf("mise %s: %q and %q with status %d, want Lodge's stop for bat", call, stdout, stderr, status)
		}
	}
}

// TestBrewAndMiseGoOnAsBefore: the status of the program is the status of
// the call, `command` goes past Lodge's lines, and the lines work in a
// shell that stops on an unset variable.
func TestBrewAndMiseGoOnAsBefore(t *testing.T) {
	s := newOwnShell(t)
	for _, program := range []string{"brew", "mise"} {
		if stdout, _, status := s.run(s.lines + "\n" + program + " fail now"); stdout != "REAL "+program+": fail now\n" || status != 7 {
			t.Errorf("%s fail: %q with status %d, want the program's own status 7", program, stdout, status)
		}
	}
	stdout, stderr, status := s.run(s.lines + "\ncommand brew install node && command mise use -g bat")
	if stdout != "REAL brew: install node\nREAL mise: use -g bat\n" || stderr != "" || status != 0 {
		t.Errorf("with `command`: %q and %q with status %d, want both programs", stdout, stderr, status)
	}
	stdout, stderr, status = s.run("set -u\n" + s.lines + "\nbrew; mise; brew install jq; mise use -g deno; mise use; cd ~; mise use deno")
	if want := "REAL brew: \nREAL mise: \nREAL brew: install jq\nREAL mise: use -g deno\nREAL mise: use\nREAL mise: use deno\n"; stdout != want || stderr != "" || status != 0 {
		t.Errorf("with `set -u`: %q and %q with status %d, want %q", stdout, stderr, status, want)
	}
	// Each of the two stops under `set -u` too.
	for _, call := range []string{"brew install node", "mise use -g bat", "mise use -g node"} {
		if stdout, stderr, status := s.run("set -u\n" + s.lines + "\n" + call); stdout != "" || status != 1 || !strings.HasPrefix(stderr, "lodge: ") || strings.Contains(stderr, "unbound") {
			t.Errorf("%s with `set -u`: %q and %q with status %d, want Lodge's stop", call, stdout, stderr, status)
		}
	}
}

// TestLodgesOwnLinesKeepWhatBrewAndMiseWere: a function that was there
// before the lines, as the one of `mise activate`, still runs in this
// shell, and the lines can load a second time.
func TestLodgesOwnLinesKeepWhatBrewAndMiseWere(t *testing.T) {
	s := newOwnShell(t)
	// The earlier function changes the shell itself, as `mise shell` does.
	earlier := "mise() { MISE_SAW=\"$*\"; }\nbrew() { BREW_SAW=\"$*\"; }\n"
	show := "\nprintf '%s|%s|' \"${MISE_SAW-}\" \"${BREW_SAW-}\"\n"

	stdout, _, _ := s.run(earlier + s.lines + "\nmise shell node@22; brew list" + show)
	if stdout != "shell node@22|list|" {
		t.Errorf("after the lines, the earlier functions saw %q, want both calls", stdout)
	}
	stdout, stderr, status := s.run(earlier + s.lines + "\nmise use -g bat; first=$?; brew install node; echo \"$first $?\"" + show)
	if stdout != "1 1\n||" || strings.Count(stderr, "lodge: ") != 2 || status != 0 {
		t.Errorf("a call that Lodge stops gave %q and %q, want two stops and no call of the earlier functions", stdout, stderr)
	}

	// Twice, with the program and with an earlier function.
	twice := s.lines + "\n" + s.lines + "\n"
	if stdout, stderr, status := s.run(twice + "mise ls; brew list; mise use -g bat"); stdout != "REAL mise: ls\nREAL brew: list\n" || !strings.HasPrefix(stderr, "lodge: ") || status != 1 {
		t.Errorf("after the lines loaded twice: %q and %q with status %d", stdout, stderr, status)
	}
	if stdout, _, _ := s.run(earlier + twice + "mise ls; brew list" + show); stdout != "ls|list|" {
		t.Errorf("after the lines loaded twice over earlier functions, they saw %q", stdout)
	}
	// As a new `mise activate` does between two loads.
	if stdout, _, _ := s.run(s.lines + "\n" + earlier + s.lines + "\nmise ls; brew list; mise use -g bat 2>/dev/null; echo $?" + show); stdout != "1\nls|list|" {
		t.Errorf("after an activation between two loads: %q", stdout)
	}
}

// TestLodgesOwnLinesAddFiveFunctionsAndExportNothing holds what the lines
// leave in a shell.
func TestLodgesOwnLinesAddFiveFunctionsAndExportNothing(t *testing.T) {
	s := newOwnShell(t)
	stdout, stderr, status := s.run("before=$(declare -F; alias; export -p)\n" + s.lines + "\ndeclare -F | sed 's/^declare -f //'\necho --\n" +
		"export -p | grep -c lodge\nalias | grep -c .\ntrap -p | grep -c .\necho \"${PROMPT_COMMAND-none}\"")
	want := "__lodge_brew\n__lodge_mise\n__lodge_stop\nbrew\nmise\n--\n0\n0\n0\nnone\n"
	if stdout != want || stderr != "" || status != 0 {
		t.Fatalf("the lines left %q (and printed %q), want %q", stdout, stderr, want)
	}
}

// TestAShellThatIsNotInteractiveHasNoFunctionOfLodges: a script calls the
// programs themselves.
func TestAShellThatIsNotInteractiveHasNoFunctionOfLodges(t *testing.T) {
	s := newOwnShell(t)
	file := filepath.Join(s.home, "shell.bash")
	if err := os.WriteFile(file, []byte(render(ownChoices(), mustCatalog(t))[srcLodgeDir+"/shell.bash"]), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, status := s.run(". " + file + "\ntype -t brew mise; brew install node; mise use -g bat")
	if want := "file\nfile\nREAL brew: install node\nREAL mise: use -g bat\n"; stdout != want || stderr != "" || status != 0 {
		t.Fatalf("a script that loads shell.bash got %q and %q with status %d, want %q", stdout, stderr, status, want)
	}
	// A function of a shell does not reach the programs it starts.
	stdout, _, _ = s.run(s.lines + "\nbash --noprofile --norc -c 'type -t brew; mise use -g bat'")
	if want := "file\nREAL mise: use -g bat\n"; stdout != want {
		t.Fatalf("a Bash that the shell started got %q, want %q", stdout, want)
	}
}
