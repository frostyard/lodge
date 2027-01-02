package lodge

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"
)

// ErrNotApplied means the shell lines on this computer are not the ones of
// the setup, so a comparison with them would say nothing.
var ErrNotApplied = errors.New("this computer is not in line with your setup")

// The kinds of thing that a tool's shell lines set up, and that a line of
// the person's can replace.
const (
	KindAlias    = "alias"
	KindFunction = "function"
	KindKey      = "key"
)

// ShellReport is what Check found in the person's shell.
type ShellReport struct {
	// Tools are the parts of Lodge's shell lines, in the order they load:
	// "mise" when mise installs a tool of the setup, then each tool that
	// has shell lines (or BashKeysLines for the optional integration), then
	// OwnLines, Lodge's own lines for `brew` and
	// `mise`.
	Tools []string
	// Keys are the catalog keys, or the optional Lodge shortcuts that
	// Check observed when Keep Bash keys is on.
	Keys []BoundKey
	// KeepBashKeys says whether Keys reports observed optional shortcuts.
	KeepBashKeys bool
	// NotLoaded is true when ~/.bashrc does not hold the line that loads
	// Lodge's lines. Check then starts no shell.
	NotLoaded bool
	// Inactive are the entries of Tools whose lines add nothing to a
	// shell, as when the program is not installed.
	Inactive []string
	// Dropped are the entries of Tools of which the person's shell has
	// nothing, though their lines add something to a shell.
	Dropped []string
	// Clashes are the things that a tool sets up and that the person's
	// shell has another way.
	Clashes []Clash
	// LostHooks are the commands that a tool runs at each prompt and that
	// the person's shell does not run.
	LostHooks []LostHook
	// Compared is true when Check started the two shells and compared
	// them. It is false for a dry run and with NotLoaded.
	Compared bool
	// DryRun is true when Check was asked to start no shell.
	DryRun bool
}

// Clean reports whether the person's shell has everything that the
// setup's tools set up, as they set it up.
func (r *ShellReport) Clean() bool {
	return !r.NotLoaded && len(r.Inactive)+len(r.Dropped)+len(r.Clashes)+len(r.LostHooks) == 0
}

// BoundKey is a catalog key or an observed optional Lodge shortcut.
type BoundKey struct {
	// Key is the key as a person reads it, such as "Ctrl+R".
	Key string
	// Tool has the key: of the tools that bind it, the last to load.
	Tool string
	// Also are the other tools of the setup that bind it.
	Also []string
	// Keymaps lists the maps where Check observed an optional shortcut.
	Keymaps []string
}

// Clash is one alias, function or key that a tool of the setup sets up, and
// that the person's shell has another way. The person's lines come after
// Lodge's, so theirs is the one in use.
type Clash struct {
	// Tool is the entry of ShellReport.Tools whose lines set it up.
	Tool string
	// Kind is KindAlias, KindFunction or KindKey.
	Kind string
	// Name is the alias or function, or the key as Bash writes it, such as
	// `\C-r`.
	Name string
	// Key is how a person reads a key, such as "Ctrl+R". It is Name for a
	// sequence of several keys.
	Key string
	// Keymap is the Readline keymap of a key: emacs, vi-insert or
	// vi-command.
	Keymap string
	// Lodge is what the tool's lines set: the alias's text, the function's
	// definition, or what the key runs.
	Lodge string
	// YoursKind is what the person's shell has under the name: KindAlias,
	// KindFunction or KindKey, or "" when it has nothing.
	YoursKind string
	// Yours is that alias's text, function's definition or key's binding.
	Yours string
}

// LostHook is a command that a tool's lines run at each prompt, and that
// the person's shell does not have.
type LostHook struct {
	// Tool is the entry of ShellReport.Tools whose lines added the command.
	Tool string
	// Variable is where Bash keeps the command: PROMPT_COMMAND,
	// precmd_functions or preexec_functions.
	Variable string
	// Command is the command.
	Command string
}

// ShellError means a Bash that Check started did not get to the end of its
// startup files.
type ShellError struct {
	// Yours is true for the Bash that read the person's startup files, and
	// false for the one that read only Lodge's lines.
	Yours bool
	// TimedOut is true when Check stopped the shell after Limit.
	TimedOut bool
	Limit    time.Duration
	// Output is the end of what the shell wrote to standard error.
	Output string
	Err    error
}

func (e *ShellError) Error() string {
	whose := "a Bash with only the lines of your setup's tools"
	if e.Yours {
		whose = "a Bash with your startup files"
	}
	if e.TimedOut {
		return fmt.Sprintf("%s did not finish starting within %s, so Lodge stopped it", whose, e.Limit)
	}
	msg := fmt.Sprintf("%s stopped before Lodge could read it", whose)
	if e.Err != nil {
		msg += fmt.Sprintf(" (%v)", e.Err)
	}
	if e.Output != "" {
		msg += ": " + e.Output
	}
	return msg
}

func (e *ShellError) Unwrap() error { return e.Err }

// Check starts Bash twice: once with only the shell lines of the setup's
// tools, and once with the person's startup files, as a terminal does. It
// reports each alias, function and key that a tool sets up and that the
// person's shell has another way, each prompt command of a tool that the
// person's shell does not run, and each tool whose lines add nothing.
//
// A clash is not an error: the person's lines come after Lodge's and win.
// Check changes nothing itself. The shells run the person's startup files
// and the tools' own setup, which may write what they write in a terminal.
// A dry run starts no shell.
func (c *Client) Check(ctx context.Context) (*ShellReport, error) {
	if err := c.checkConfig(ctx); err != nil {
		return nil, err
	}
	if err := c.requireSetup(); err != nil {
		return nil, err
	}
	cat, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	choices, err := c.loadChoices(cat)
	if err != nil {
		return nil, err
	}
	steps := shellSteps(choices, cat)
	rep := &ShellReport{DryRun: c.dryRun, Keys: boundKeys(steps), KeepBashKeys: choices.KeepBashKeys}
	for _, step := range steps {
		rep.Tools = append(rep.Tools, step.name)
	}

	// The file on this computer is the one the person's shell loads. When
	// it is not the setup's, the two shells would differ for that reason.
	applied, err := os.ReadFile(c.abs(lodgeDir + "/shell.bash"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err != nil || string(applied) != render(choices, cat)[srcLodgeDir+"/shell.bash"] {
		return nil, fmt.Errorf("%w: ~/%s/shell.bash is not the one that your setup writes", ErrNotApplied, lodgeDir)
	}
	bashrc, err := os.ReadFile(c.abs(".bashrc"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if !strings.Contains(string(bashrc), bashEntryMark) {
		rep.NotLoaded = true
		return rep, nil
	}
	bash, ok := c.find("bash")
	if !ok {
		return nil, &MissingProgramError{Program: "bash"}
	}
	if c.dryRun {
		return rep, nil
	}

	mark, err := newMark()
	if err != nil {
		return nil, err
	}
	// The first shell: what is there before Lodge's lines, then each
	// tool's lines with the state after them.
	var script strings.Builder
	script.WriteString(dumpFunction(mark))
	script.WriteString(sourceLine(c.systemBashrc))
	script.WriteString(dumpCall(snapshotBase))
	names := []string{snapshotBase}
	finishKeys := ""
	if choices.KeepBashKeys {
		// A non-PTY check does not get to its first prompt. Run only the
		// waiting one-shot from Lodge, not the rest of PROMPT_COMMAND.
		finishKeys = `for __lodge_pc in "${PROMPT_COMMAND[@]}"; do
  if [[ $__lodge_pc == __lodge_keys_finish ]] && \builtin declare -F __lodge_keys_finish >/dev/null; then __lodge_keys_finish; fi
done` + "\n"
	}
	for _, step := range steps {
		script.WriteString(step.lines)
		if step.name == BashKeysLines {
			script.WriteString(finishKeys)
		}
		script.WriteString(dumpCall(step.name))
		names = append(names, step.name)
	}
	lodges, err := c.readShell(ctx, bash, script.String(), mark, false, names)
	if err != nil {
		return nil, err
	}
	// The second shell: the files that the Bash of a terminal window
	// reads.
	yours, err := c.readShell(ctx, bash,
		dumpFunction(mark)+sourceLine(c.systemBashrc)+sourceLine(c.abs(".bashrc"))+finishKeys+dumpCall(snapshotYours),
		mark, true, []string{snapshotYours})
	if err != nil {
		return nil, err
	}

	states := make([]*shellState, len(names))
	for i, name := range names {
		states[i] = lodges[name]
	}
	compareShells(rep, steps, states, yours[snapshotYours])
	if choices.KeepBashKeys {
		rep.Keys = append(rep.Keys, observedBashKeys(yours[snapshotYours])...)
	}
	rep.Compared = true
	return rep, nil
}

const (
	snapshotBase  = "base"
	snapshotYours = "yours"
	// shellOutputLimit is how much of a shell's output Check keeps.
	shellOutputLimit = 16 << 20
)

// hookVariables are the variables in which Bash, and the bash-preexec
// script that some tools bring, keep the commands to run at each prompt.
var hookVariables = []string{"PROMPT_COMMAND", "precmd_functions", "preexec_functions"}

// keymaps are the Readline keymaps that Check reads.
var keymaps = []string{"emacs", "vi-insert", "vi-command"}

// shellState is what one snapshot of a shell holds.
type shellState struct {
	aliases   map[string]string
	functions map[string]string
	// keys maps a keymap and a key sequence, joined by a space, to what
	// the key does: its kind and its value.
	keys map[string]string
	// hooks maps each of hookVariables to its commands.
	hooks map[string][]string
}

func newShellState() *shellState {
	return &shellState{
		aliases: map[string]string{}, functions: map[string]string{},
		keys: map[string]string{}, hooks: map[string][]string{},
	}
}

func (s *shellState) equal(o *shellState) bool {
	return maps.Equal(s.aliases, o.aliases) && maps.Equal(s.functions, o.functions) &&
		maps.Equal(s.keys, o.keys) && maps.EqualFunc(s.hooks, o.hooks, slices.Equal[[]string])
}

// newMark returns a word that no startup file prints: it starts each line
// that Lodge's own script writes.
func newMark() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "lodge-" + hex.EncodeToString(b[:]), nil
}

// shellQuote quotes s for Bash.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// sourceLine returns the Bash line that reads the file at path when it is
// there, as Bash does with a startup file.
func sourceLine(path string) string {
	if path == "" {
		return ""
	}
	q := shellQuote(path)
	return "if \\builtin test -r " + q + "; then \\builtin source " + q + "; fi\n"
}

// dumpFunction returns the Bash lines that define the function which
// prints the shell's aliases, functions, keys and prompt commands. Each
// line of its own that it prints starts with mark.
//
// A startup file may have given a builtin's name to an alias or a function,
// may have changed how Bash splits words, and may have asked Bash to stop
// at the first failure. The function names each builtin as one, and puts
// the shell's options back when it returns.
func dumpFunction(mark string) string {
	const say = `\builtin printf '%s\n'`
	var b strings.Builder
	b.WriteString("__lodge_dump() {\n")
	b.WriteString("  \\builtin local IFS=$' \\t\\n' __lodge_n __lodge_r\n")
	b.WriteString("  \\builtin local -\n")
	b.WriteString("  \\builtin set +e +u -f\n")
	fmt.Fprintf(&b, "  %s \"%s snapshot $1\"\n", say, mark)
	fmt.Fprintf(&b, "  for __lodge_n in \"${!BASH_ALIASES[@]}\"; do %s \"%s alias $__lodge_n\" \"${BASH_ALIASES[$__lodge_n]}\"; done\n", say, mark)
	fmt.Fprintf(&b, "  for __lodge_n in $(\\builtin compgen -A function); do %s \"%s function $__lodge_n\"; \\builtin declare -f -- \"$__lodge_n\"; done\n", say, mark)
	fmt.Fprintf(&b, "  for __lodge_n in %s; do\n", strings.Join(keymaps, " "))
	// A later list wins for a key that is in two of them.
	for _, list := range []struct{ name, flag string }{{"readline", "-p"}, {"macro", "-s"}, {"command", "-X"}} {
		fmt.Fprintf(&b, "    %s \"%s keys $__lodge_n %s\"; \\builtin bind -m \"$__lodge_n\" %s 2>/dev/null\n", say, mark, list.name, list.flag)
	}
	b.WriteString("  done\n")
	fmt.Fprintf(&b, "  for __lodge_n in %s; do\n", strings.Join(hookVariables, " "))
	fmt.Fprintf(&b, "    %s \"%s hooks $__lodge_n\"; __lodge_r=\"${__lodge_n}[@]\"; %s \"${!__lodge_r}\"\n", say, mark, say)
	b.WriteString("  done\n")
	fmt.Fprintf(&b, "  %s \"%s end $1\"\n", say, mark)
	b.WriteString("}\n")
	return b.String()
}

// dumpCall returns the Bash line that prints the snapshot name.
func dumpCall(name string) string {
	return "__lodge_dump " + shellQuote(name) + "\n"
}

// readShell starts an interactive Bash that runs script and returns the
// snapshots it printed, which are the ones in names: a shell that printed
// fewer ended before the last line of script. The shell reads no startup
// file by itself: script names the ones to read. It gets no terminal, so it
// cannot stop to ask, and a session of its own, so that Check can stop
// everything it started.
func (c *Client) readShell(ctx context.Context, bash, script, mark string, yours bool, names []string) (map[string]*shellState, error) {
	ctx, cancel := context.WithTimeout(ctx, c.shellLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, bash, "--noprofile", "--norc", "-i", "-c", script)
	cmd.Dir = c.home
	cmd.Env = shellEnv(c.env)
	stdout, stderr := &limitedBuffer{limit: shellOutputLimit}, &tailBuffer{limit: 2048}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	// A program that a startup file left running keeps the pipes open.
	cmd.WaitDelay = time.Second
	runErr := cmd.Run()
	fail := &ShellError{Yours: yours, Limit: c.shellLimit, Output: shellNoise(stderr.String())}
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			fail.TimedOut = true
			return nil, fail
		}
		return nil, ctx.Err()
	}
	states, complete := parseShell(stdout.String(), mark)
	for _, name := range names {
		complete = complete && states[name] != nil
	}
	if !complete {
		// The shell ended before the last line of the script.
		fail.Err = runErr
		return nil, fail
	}
	return states, nil
}

// shellEnv returns env with a terminal type for the tools that ask for
// one: a window that calls Check has none.
func shellEnv(env []string) []string {
	out := slices.Clone(env)
	term := ""
	for _, kv := range out {
		if v, ok := strings.CutPrefix(kv, "TERM="); ok {
			term = v
		}
	}
	if term == "" || term == "dumb" {
		out = append(out, "TERM=xterm-256color")
	}
	return out
}

// shellNoise returns what a shell wrote to standard error without the two
// lines that every interactive Bash without a terminal writes.
func shellNoise(stderr string) string {
	var kept []string
	for line := range strings.Lines(stderr) {
		line = strings.TrimRight(line, "\r\n")
		if strings.Contains(line, "cannot set terminal process group") || strings.Contains(line, "no job control in this shell") {
			continue
		}
		if strings.TrimSpace(line) != "" {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// limitedBuffer keeps the first limit bytes written to it.
type limitedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.limit - b.Len(); room > 0 {
		b.Buffer.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// tailBuffer keeps the last limit bytes written to it.
type tailBuffer struct {
	data  []byte
	limit int
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.data = append(b.data, p...)
	if over := len(b.data) - b.limit; over > 0 {
		b.data = b.data[over:]
	}
	return len(p), nil
}

func (b *tailBuffer) String() string { return string(b.data) }

// parseShell reads the snapshots that the function of dumpFunction printed. complete is false
// when a snapshot has no end, or when there is none.
func parseShell(out, mark string) (states map[string]*shellState, complete bool) {
	states = map[string]*shellState{}
	var (
		state   *shellState
		open    string
		section []string
		body    []string
	)
	// flush stores what the section that just ended collected.
	flush := func() {
		if state == nil || len(section) == 0 {
			return
		}
		text := strings.Join(body, "\n")
		switch section[0] {
		case KindAlias:
			if len(section) == 2 && !strings.HasPrefix(section[1], "__lodge_") {
				state.aliases[section[1]] = text
			}
		case KindFunction:
			if len(section) == 2 && !strings.HasPrefix(section[1], "__lodge_") {
				state.functions[section[1]] = text
			}
		case "keys":
			if len(section) == 3 {
				for _, line := range body {
					if seq, value, ok := parseBinding(line); ok {
						state.keys[section[1]+" "+seq] = section[2] + " " + value
					}
				}
			}
		case "hooks":
			if len(section) == 2 {
				state.hooks[section[1]] = hookCommands(body)
			}
		}
	}
	complete = true
	for line := range strings.Lines(out) {
		line = strings.TrimRight(line, "\r\n")
		rest, isMark := strings.CutPrefix(line, mark+" ")
		if !isMark {
			body = append(body, line)
			continue
		}
		flush()
		section, body = strings.Fields(rest), nil
		if len(section) != 2 {
			continue
		}
		switch section[0] {
		case "snapshot":
			if open != "" {
				complete = false
			}
			state, open = newShellState(), section[1]
			section = nil
		case "end":
			if state != nil && open == section[1] {
				states[open] = state
			}
			state, open, section = nil, "", nil
		}
	}
	return states, complete && open == "" && len(states) > 0
}

// parseBinding reads one line of `bind -p`, `bind -s` or `bind -X`: a key
// sequence in double quotes, then what it does. Bash 5.3 leaves out the
// colon in `bind -X`.
func parseBinding(line string) (seq, value string, ok bool) {
	if !strings.HasPrefix(line, `"`) {
		return "", "", false
	}
	end := -1
	for i := 1; i < len(line); i++ {
		if line[i] == '\\' {
			i++
			continue
		}
		if line[i] == '"' {
			end = i
			break
		}
	}
	if end < 1 {
		return "", "", false
	}
	value = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line[end+1:]), ":"))
	if value == "" {
		return "", "", false
	}
	return line[1:end], value, true
}

// hookCommands splits the elements of a prompt variable into commands.
func hookCommands(elements []string) []string {
	var commands []string
	for _, element := range elements {
		for _, command := range strings.Split(element, ";") {
			if command = strings.TrimSpace(command); command != "" && !slices.Contains(commands, command) {
				commands = append(commands, command)
			}
		}
	}
	return commands
}

// finding is one thing that a step of Lodge's lines sets up, with what the
// person's shell has of it.
type finding struct {
	// same is true when the person's shell has the thing as the step set
	// it, and absent when it has nothing of it.
	same, absent bool
	// One of the two is set.
	clash *Clash
	hook  *LostHook
}

// tool returns the step whose lines set the thing up.
func (f finding) tool() string {
	if f.clash != nil {
		return f.clash.Tool
	}
	return f.hook.Tool
}

// compareShells fills rep from the states of the first shell, one before
// Lodge's lines and one after each step, and the state of the person's.
func compareShells(rep *ShellReport, steps []shellStep, states []*shellState, yours *shellState) {
	base, final := states[0], states[len(states)-1]
	for i, step := range steps {
		if states[i+1].equal(states[i]) {
			rep.Inactive = append(rep.Inactive, step.name)
		}
	}
	// owner returns the step whose lines gave a thing the value it has at
	// the end: the first step from which the value no longer changes.
	owner := func(has func(*shellState) bool) string {
		i := len(steps)
		for i > 1 && has(states[i-1]) {
			i--
		}
		return steps[i-1].name
	}

	var found []finding
	for _, name := range slices.Sorted(maps.Keys(final.aliases)) {
		value := final.aliases[name]
		if had, ok := base.aliases[name]; ok && had == value {
			continue
		}
		f := finding{clash: &Clash{Kind: KindAlias, Name: name, Lodge: value,
			Tool: owner(func(s *shellState) bool { v, ok := s.aliases[name]; return ok && v == value })}}
		if theirs, ok := yours.aliases[name]; ok {
			f.same = theirs == value
			f.clash.YoursKind, f.clash.Yours = KindAlias, theirs
		} else if theirs, ok := yours.functions[name]; ok {
			f.clash.YoursKind, f.clash.Yours = KindFunction, theirs
		} else {
			f.absent = true
		}
		found = append(found, f)
	}
	for _, name := range slices.Sorted(maps.Keys(final.functions)) {
		value := final.functions[name]
		if had, ok := base.functions[name]; ok && had == value {
			continue
		}
		f := finding{clash: &Clash{Kind: KindFunction, Name: name, Lodge: value,
			Tool: owner(func(s *shellState) bool { return s.functions[name] == value })}}
		theirs, ok := yours.functions[name]
		// Bash looks for an alias before a function.
		if alias, aliased := yours.aliases[name]; aliased && final.aliases[name] != alias {
			f.clash.YoursKind, f.clash.Yours = KindAlias, alias
		} else if !ok {
			f.absent = true
		} else if f.same = theirs == value; !f.same {
			f.clash.YoursKind, f.clash.Yours = KindFunction, theirs
		}
		found = append(found, f)
	}
	for _, key := range slices.Sorted(maps.Keys(final.keys)) {
		value := final.keys[key]
		had, hadIt := base.keys[key]
		if hadIt && had == value {
			continue
		}
		keymap, seq, _ := strings.Cut(key, " ")
		f := finding{clash: &Clash{Kind: KindKey, Name: seq, Key: KeyName(seq), Keymap: keymap, Lodge: value,
			Tool: owner(func(s *shellState) bool { return s.keys[key] == value })}}
		theirs, ok := yours.keys[key]
		if ok {
			f.clash.YoursKind, f.clash.Yours = KindKey, theirs
		}
		f.same = ok && theirs == value
		// A shell that never loaded the step has the key as it was.
		f.absent = !f.same && (!ok || (hadIt && theirs == had))
		found = append(found, f)
	}
	for _, variable := range hookVariables {
		for _, command := range final.hooks[variable] {
			if slices.Contains(base.hooks[variable], command) {
				continue
			}
			f := finding{hook: &LostHook{Variable: variable, Command: command,
				Tool: owner(func(s *shellState) bool { return slices.Contains(s.hooks[variable], command) })}}
			f.same = slices.Contains(yours.hooks[variable], command)
			f.absent = !f.same
			found = append(found, f)
		}
	}

	// In the order the tools load, then as collected: aliases, functions,
	// keys, prompt commands.
	for _, step := range steps {
		var mine []finding
		absent := 0
		for _, f := range found {
			if f.tool() != step.name {
				continue
			}
			mine = append(mine, f)
			if f.absent {
				absent++
			}
		}
		if len(mine) > 0 && absent == len(mine) {
			rep.Dropped = append(rep.Dropped, step.name)
			continue
		}
		for _, f := range mine {
			switch {
			case f.same:
			case f.clash != nil:
				rep.Clashes = append(rep.Clashes, *f.clash)
			default:
				rep.LostHooks = append(rep.LostHooks, *f.hook)
			}
		}
	}
}

// boundKeys returns the keys that the catalog says the steps bind. A key
// that several steps bind belongs to the last of them to load.
func boundKeys(steps []shellStep) []BoundKey {
	var keys []BoundKey
	for _, step := range steps {
		for _, key := range step.keys {
			i := slices.IndexFunc(keys, func(k BoundKey) bool { return k.Key == key })
			if i < 0 {
				keys = append(keys, BoundKey{Key: key, Tool: step.name})
				continue
			}
			keys[i].Also = append(keys[i].Also, keys[i].Tool)
			keys[i].Tool = step.name
		}
	}
	return keys
}

// KeyName returns how a person reads the key sequence seq, as Bash writes
// it: "Ctrl+R" for `\C-r`, "Alt+C" for `\ec` and "Ctrl+Alt+E" for
// `\e\C-e`. It returns seq itself for a sequence of several keys, and for
// a key without Ctrl or Alt.
func KeyName(seq string) string {
	switch seq {
	case `\C-xh`:
		return "Ctrl+X h"
	case `\C-xf`:
		return "Ctrl+X f"
	}
	prefix, rest := "", seq
	if r, ok := strings.CutPrefix(rest, `\e`); ok && r != "" {
		prefix, rest = "Alt+", r
	} else if r, ok := strings.CutPrefix(rest, `\M-`); ok {
		prefix, rest = "Alt+", r
	}
	ctrl := false
	if r, ok := strings.CutPrefix(rest, `\C-`); ok {
		prefix, rest, ctrl = "Ctrl+"+prefix, r, true
	}
	if prefix == "" || len(rest) != 1 || rest[0] < '!' || rest[0] > '~' || rest[0] == '\\' || rest[0] == '"' {
		return seq
	}
	// Ctrl+R and Ctrl+Shift+R are one key to a terminal. Alt+C and
	// Alt+Shift+C are two.
	if !ctrl && rest[0] >= 'A' && rest[0] <= 'Z' {
		return prefix + "Shift+" + rest
	}
	return prefix + strings.ToUpper(rest)
}

// keySequence returns the key sequence, as Bash writes it, of a key that
// KeyName names, such as `\C-r` for "Ctrl+R".
func keySequence(name string) (string, bool) {
	rest, seq := name, ""
	ctrl, alt, shift := false, false, false
	if r, ok := strings.CutPrefix(rest, "Ctrl+"); ok {
		rest, ctrl = r, true
	}
	if r, ok := strings.CutPrefix(rest, "Alt+"); ok {
		rest, alt = r, true
	}
	if r, ok := strings.CutPrefix(rest, "Shift+"); ok {
		rest, shift = r, true
	}
	if len(rest) != 1 || (!ctrl && !alt) {
		return "", false
	}
	key := rest
	if !shift {
		key = strings.ToLower(rest)
	}
	if alt {
		seq = `\e`
	}
	if ctrl {
		seq += `\C-`
	}
	seq += key
	return seq, KeyName(seq) == name
}
