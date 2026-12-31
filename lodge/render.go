package lodge

import (
	"cmp"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

//go:embed files/install.sh.tmpl
var installScript string

// The entries that load Lodge's files from the person's own. Each sits at
// the top of its file, so every later line of the person's wins (ADR-0004).
const (
	bashEntry = "[ ! -r ~/.config/lodge/shell.bash ] || . ~/.config/lodge/shell.bash # Lodge\n"
	gitEntry  = "[include]\n\tpath = ~/.config/lodge/gitconfig\n"
	// gitEntryMark is what a ~/.gitconfig holds when it has the entry.
	gitEntryMark = "path = ~/.config/lodge/gitconfig"
	// bashEntryMark is what a ~/.bashrc holds when it has the entry.
	bashEntryMark = ". ~/.config/lodge/shell.bash"
)

// render returns Lodge's files for choices, keyed by their path in the
// source directory. The output depends only on choices and the catalog.
func render(choices Choices, cat catalog) map[string]string {
	var brews, mises []Tool
	for _, name := range choices.Tools {
		t := choices.tool(cat, name)
		if choices.installerFor(t) == Mise {
			mises = append(mises, t)
		} else {
			brews = append(brews, t)
		}
	}

	var shell strings.Builder
	shell.WriteString("# Lodge wrote this file from .lodge.toml. Your own lines go in ~/.bashrc,\n")
	shell.WriteString("# after the line that loads this file, so they win.\n")
	shell.WriteString("case $- in *i*) ;; *) return ;; esac\n")
	for _, step := range shellSteps(choices, cat) {
		fmt.Fprintf(&shell, "\n# %s\n%s", step.name, step.lines)
	}

	var git strings.Builder
	git.WriteString("# Lodge wrote this file from .lodge.toml. Your own settings go in\n")
	git.WriteString("# ~/.gitconfig, after the line that includes this file, so they win.\n")
	if choices.Git.Name != "" || choices.Git.Email != "" {
		git.WriteString("[user]\n")
		if choices.Git.Name != "" {
			fmt.Fprintf(&git, "\tname = %s\n", gitValue(choices.Git.Name))
		}
		if choices.Git.Email != "" {
			fmt.Fprintf(&git, "\temail = %s\n", gitValue(choices.Git.Email))
		}
	}

	var brewfile strings.Builder
	brewfile.WriteString("# Lodge wrote this file from .lodge.toml.\n")
	for _, t := range brews {
		fmt.Fprintf(&brewfile, "brew %s\n", strconv.Quote(t.Package))
	}

	var mise strings.Builder
	mise.WriteString("# Lodge wrote this file from .lodge.toml.\n[tools]\n")
	for _, t := range mises {
		fmt.Fprintf(&mise, "%s = %s\n", tomlKey(t.Package), strconv.Quote(choices.versionFor(t)))
	}

	// systemd reads this file when the person logs in, so apps that do not
	// start from a terminal, such as an editor, find the tools that mise
	// installs. A terminal gets them from `mise activate` in shell.bash.
	var session strings.Builder
	session.WriteString("# Lodge wrote this file from .lodge.toml. It takes effect when you next log in.\n")
	if len(mises) > 0 {
		session.WriteString("PATH=$HOME/.local/share/mise/shims:$PATH\n")
	}

	return map[string]string{
		choicesFile:                 string(choices.encode()),
		srcLodgeDir + "/shell.bash": shell.String(),
		srcLodgeDir + "/gitconfig":  git.String(),
		srcBrewfile:                 brewfile.String(),
		srcMiseFile:                 mise.String(),
		srcSessionFile:              session.String(),
		srcScript:                   installScript,
	}
}

// shellStep is one part of shell.bash: the lines that set up one tool.
type shellStep struct {
	// name is the tool's name, or "mise" for the lines that activate mise.
	name  string
	lines string
	// keys are the keys that the catalog says the lines bind.
	keys []string
}

// miseStep is the name of the step that activates mise.
const miseStep = "mise"

// shellSteps returns the parts of shell.bash for choices, in the order
// they load: mise first, when it installs a chosen tool, then each chosen
// tool that has shell lines.
func shellSteps(choices Choices, cat catalog) []shellStep {
	var steps []shellStep
	var shells []Tool
	mise := false
	for _, name := range choices.Tools {
		t := choices.tool(cat, name)
		mise = mise || choices.installerFor(t) == Mise
		if t.Shell != "" {
			shells = append(shells, t)
		}
	}
	if mise {
		steps = append(steps, shellStep{name: miseStep, lines: "if command -v mise >/dev/null 2>&1; then\n  eval \"$(mise activate bash)\"\nfi\n"})
	}
	// The order of the shell lines decides who gets a key that two tools
	// bind, and whose prompt hook runs last. The catalog sets it.
	slices.SortStableFunc(shells, func(a, b Tool) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.Name, b.Name))
	})
	for _, t := range shells {
		steps = append(steps, shellStep{name: t.Name, lines: ensureNewline(t.Shell), keys: t.Keys})
	}
	return steps
}

// srcBrewfile is the Brewfile's path in the source directory.
const srcBrewfile = srcLodgeDir + "/Brewfile"

// homePath returns where chezmoi writes the generated file at src, a path
// in the source directory, as a path relative to the home directory. The
// choices file and the install script have no place in the home directory.
func homePath(src string) (string, bool) {
	switch {
	case src == srcMiseFile:
		return miseFile, true
	case src == srcSessionFile:
		return sessionFile, true
	case strings.HasPrefix(src, srcLodgeDir+"/"):
		return lodgeDir + strings.TrimPrefix(src, srcLodgeDir), true
	}
	return "", false
}

func ensureNewline(s string) string {
	if strings.HasSuffix(s, "\n") {
		return s
	}
	return s + "\n"
}

// gitValue quotes a value for a Git configuration file.
func gitValue(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

// writeGenerated writes Lodge's files for choices into the source
// directory, and removes any other file from Lodge's own source directory.
func (c *Client) writeGenerated(choices Choices, cat catalog) error {
	// Files in the setup repo get the permissions that Git gives them on a
	// checkout: whatever the umask leaves.
	files := render(choices, cat)
	for rel, content := range files {
		path := filepath.Join(c.source, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), 0o666); err != nil {
			return err
		}
	}
	dir := filepath.Join(c.source, filepath.FromSlash(srcLodgeDir))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var errs []error
	for _, entry := range entries {
		if _, ok := files[srcLodgeDir+"/"+entry.Name()]; ok {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
