package lodge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

// UnknownToolError means that the catalog has no tool of that name, and
// neither has an installer that Lodge could ask.
type UnknownToolError struct {
	// Tool is the name that was asked for.
	Tool string
	// With is the installer the person chose, or empty.
	With string
	// Asked names the installers that were asked and have no such tool:
	// Brew, Mise or both. An installer that is not on this computer is not
	// in it.
	Asked []string
	// MiseMissing is true when Lodge could not ask mise because it is absent.
	MiseMissing bool
}

func (e *UnknownToolError) Error() string {
	brew, mise := slices.Contains(e.Asked, Brew), slices.Contains(e.Asked, Mise)
	switch {
	case e.With == Brew && brew:
		return fmt.Sprintf("Homebrew has no formula named %s", e.Tool)
	case e.With == Mise && mise:
		return fmt.Sprintf("mise has no tool named %s", e.Tool)
	case e.With != "":
		return fmt.Sprintf("%s is not on this computer, so Lodge cannot ask it for %s", installerProgram(e.With), e.Tool)
	case brew && mise:
		return fmt.Sprintf("%s is not in the catalog, and neither Homebrew nor mise has a tool of that name", e.Tool)
	case brew:
		return fmt.Sprintf("%s is not in the catalog, and Homebrew has no formula of that name", e.Tool)
	case mise:
		return fmt.Sprintf("%s is not in the catalog, and mise has no tool of that name", e.Tool)
	}
	return fmt.Sprintf("%s is not in the catalog, and neither Homebrew nor mise is on this computer to ask", e.Tool)
}

func installerProgram(installer string) string {
	if installer == Brew {
		return "Homebrew"
	}
	return installer
}

// MissingProgramError means that a program Lodge cannot work without is
// not on the PATH.
type MissingProgramError struct {
	// Program is the program's name: "chezmoi" or "git".
	Program string
}

func (e *MissingProgramError) Error() string {
	return fmt.Sprintf("Lodge needs %s, and it is not on your PATH", e.Program)
}

// find returns where program is on the PATH of the client's environment.
// exec.LookPath reads this process's PATH, which is not the one that the
// programs Lodge runs get.
func (c *Client) find(program string) (string, bool) {
	if strings.ContainsRune(program, filepath.Separator) {
		return program, isExecutable(program)
	}
	var path string
	for _, kv := range c.env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
		}
	}
	for _, dir := range filepath.SplitList(path) {
		if !filepath.IsAbs(dir) {
			continue
		}
		if p := filepath.Join(dir, program); isExecutable(p) {
			return p, true
		}
	}
	if program == Mise {
		p := c.abs(".local/bin/mise")
		return p, isExecutable(p)
	}
	return "", false
}

// MiseInstallAdvice is shown when Lodge needs mise but cannot find it.
const MiseInstallAdvice = "Lodge uses mise to install language tools. To install mise, run this in a terminal: `curl -fsSL https://mise.run | sh` (it installs ~/.local/bin/mise)."

func (c *Client) miseMissingFor(tools []SetupTool) bool {
	return slices.ContainsFunc(tools, func(t SetupTool) bool { return t.Installer == Mise }) && !c.hasMise()
}

func (c *Client) hasMise() bool {
	_, ok := c.find(Mise)
	return ok
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

// CheckChezmoi reports whether Lodge can find chezmoi, without running it.
func (c *Client) CheckChezmoi() error { return c.requireProgram(c.chezmoi) }

// requirePrograms fails when chezmoi or Git is missing, before a call runs
// either.
func (c *Client) requirePrograms() error {
	if err := c.CheckChezmoi(); err != nil {
		return err
	}
	return c.requireProgram(c.git)
}

func (c *Client) requireProgram(program string) error {
	if _, ok := c.find(program); !ok {
		return &MissingProgramError{Program: filepath.Base(program)}
	}
	return nil
}

// What an installer answered when Lodge asked it for a tool.
type answer int

const (
	// notHere: the installer is not on this computer.
	notHere answer = iota
	// hasNot: the installer has no tool of that name.
	hasNot
	// has: the installer has the tool.
	has
)

// brewQuestion is the environment of a question to Homebrew: a question
// must not start an update of Homebrew itself.
var brewQuestion = []string{"HOMEBREW_NO_AUTO_UPDATE=1", "HOMEBREW_NO_ENV_HINTS=1"}

// BrewPrefixUnwritable reports a known refusal to write to the active
// Homebrew prefix. It neither installs anything nor tries to write a file.
func (c *Client) BrewPrefixUnwritable(ctx context.Context) bool {
	out, err := c.run(ctx, c.home, brewQuestion, Brew, "--prefix")
	prefix := strings.TrimSpace(out)
	if err != nil || !filepath.IsAbs(prefix) {
		return false
	}
	info, err := os.Stat(prefix)
	if err != nil || !info.IsDir() {
		return false
	}
	err = unix.Faccessat(unix.AT_FDCWD, prefix, unix.W_OK, unix.AT_EACCESS)
	return errors.Is(err, unix.EACCES) || errors.Is(err, unix.EROFS)
}

// brewFormula asks Homebrew for the formula that name stands for. A
// formula's alias gives the formula's own name: "rg" gives "ripgrep".
func (c *Client) brewFormula(ctx context.Context, name string) (string, answer, error) {
	formula, answer, _, err := c.brewHas(ctx, name)
	return formula, answer, err
}

// brewHas asks Homebrew for the formula that name stands for, and whether
// that formula is installed on this computer, on request or as a
// dependency of another.
func (c *Client) brewHas(ctx context.Context, name string) (formula string, answer answer, installed bool, err error) {
	brew, ok := c.find(Brew)
	if !ok {
		return "", notHere, false, nil
	}
	out, err := c.run(ctx, c.home, brewQuestion, brew, "info", "--json=v2", "--formula", name)
	if err != nil {
		var failed *CommandError
		if errors.As(err, &failed) && strings.Contains(failed.Output, "No available formula") {
			return "", hasNot, false, nil
		}
		return "", hasNot, false, fmt.Errorf("ask Homebrew for %s: %w", name, err)
	}
	var info struct {
		Formulae []struct {
			Name      string            `json:"name"`
			Installed []json.RawMessage `json:"installed"`
		} `json:"formulae"`
	}
	if err := json.Unmarshal([]byte(out), &info); err != nil {
		return "", hasNot, false, fmt.Errorf("read Homebrew's answer for %s: %w", name, err)
	}
	if len(info.Formulae) == 0 || !toolName.MatchString(info.Formulae[0].Name) {
		return "", hasNot, false, nil
	}
	return info.Formulae[0].Name, has, len(info.Formulae[0].Installed) > 0, nil
}

// miseBackends asks mise's registry for the backends of the tool called
// name, in the order mise prefers them.
func (c *Client) miseBackends(ctx context.Context, name string) ([]string, answer, error) {
	mise, ok := c.find(Mise)
	if !ok {
		return nil, notHere, nil
	}
	out, err := c.run(ctx, c.home, nil, mise, "registry", name)
	if err != nil {
		var failed *CommandError
		if errors.As(err, &failed) && strings.Contains(failed.Output, "not found in registry") {
			return nil, hasNot, nil
		}
		return nil, hasNot, fmt.Errorf("ask mise for %s: %w", name, err)
	}
	backends := strings.Fields(out)
	if len(backends) == 0 {
		return nil, hasNot, nil
	}
	return backends, has, nil
}

// resolve decides who installs a tool that the catalog does not have
// (ADR-0005): the installer the person chose with, else mise for a
// language, else Homebrew when it has a formula of that name, else mise.
// A language is a tool that mise builds in: its first backend is "core".
//
// The returned tool has the name its installer knows it by.
func (c *Client) resolve(ctx context.Context, name, with string) (Tool, error) {
	if !toolName.MatchString(name) {
		return Tool{}, fmt.Errorf("%q is not a tool name", name)
	}
	var (
		backends       []string
		formula        string
		inMise, inBrew answer
		err            error
	)
	if with != Brew {
		if backends, inMise, err = c.miseBackends(ctx, name); err != nil {
			return Tool{}, err
		}
	}
	language := inMise == has && strings.HasPrefix(backends[0], "core:")
	if with == Brew || (with == "" && !language) {
		if formula, inBrew, err = c.brewFormula(ctx, name); err != nil {
			return Tool{}, err
		}
	}
	switch {
	case inBrew == has:
		return Tool{Name: formula, Package: formula, Installer: Brew}, nil
	case inMise == has:
		return Tool{Name: name, Package: name, Installer: Mise, Language: language}, nil
	}
	unknown := &UnknownToolError{Tool: name, With: with, MiseMissing: with != Brew && inMise == notHere}
	if inBrew == hasNot {
		unknown.Asked = append(unknown.Asked, Brew)
	}
	if inMise == hasNot {
		unknown.Asked = append(unknown.Asked, Mise)
	}
	return Tool{}, unknown
}

// pick returns the tool that name stands for: the catalog's entry, the
// tool as the setup holds it, or what an installer on this computer has
// under that name.
func (c *Client) pick(ctx context.Context, choices *Choices, cat catalog, name, with string) (Tool, error) {
	if t, ok := cat[name]; ok {
		return t, nil
	}
	if slices.Contains(choices.Tools, name) && (with == "" || with == choices.Installer[name]) {
		return choices.tool(cat, name), nil
	}
	t, err := c.resolve(ctx, name, with)
	if err != nil {
		return t, err
	}
	// An alias of Homebrew's can stand for a catalog entry: "delta" is
	// the formula "git-delta".
	if entry, ok := cat[t.Name]; ok {
		return entry, nil
	}
	return t, nil
}

// newChoices returns the choices of a new setup. With opts.Starter it
// holds the catalog's starter tools and both sets of Git settings
// (ADR-0015). opts.Tools adds tools: catalog names, or names that an
// installer on this computer has.
func (c *Client) newChoices(ctx context.Context, opts SetupOptions, cat catalog) (Choices, error) {
	choices := Choices{Version: choicesVersion}
	if opts.KeepBashKeys != nil {
		choices.KeepBashKeys = *opts.KeepBashKeys
	}
	if opts.Starter {
		for _, name := range slices.Sorted(maps.Keys(cat)) {
			if cat[name].Starter {
				choices.Tools = append(choices.Tools, name)
			}
		}
		choices.Git.Aliases, choices.Git.Defaults = true, true
	}
	starter := len(choices.Tools)
	for _, name := range opts.Tools {
		t, err := c.pick(ctx, &choices, cat, name, "")
		if err != nil {
			return choices, err
		}
		if at := slices.Index(choices.Tools, t.Name); at >= 0 && at < starter {
			// A tool of the starter setup, named as well.
			continue
		} else if at >= 0 {
			return choices, fmt.Errorf("%s is named twice", t.Name)
		}
		choices.Tools = append(choices.Tools, t.Name)
		if _, ok := cat[t.Name]; !ok {
			choices.setInstaller(t.Name, t.Installer)
		}
	}
	return choices, choices.validate(cat)
}
