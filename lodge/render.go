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

// installerLines are Lodge's own shell lines: functions that stop `brew
// install` and `mise use -g` for a tool that Lodge installs another way
// (ADR-0016). The three marks take the lists of tools.
//
//go:embed files/installers.bash
var installerLines string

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

	files := map[string]string{
		choicesFile:    string(choices.encode()),
		srcShellFile:   shell.String(),
		srcGitFile:     gitConfig(choices, cat),
		srcBrewfile:    brewfile.String(),
		srcMiseFile:    mise.String(),
		srcSessionFile: session.String(),
		srcScript:      installScript,
	}
	// A tool's settings file is there exactly while the tool is in the
	// setup: chezmoi removes what the repo's Lodge folder does not hold.
	for _, name := range choices.Tools {
		if t := choices.tool(cat, name); t.Settings != "" {
			files[srcLodgeDir+"/"+t.Settings] = t.SettingsText
		}
	}
	return files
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

// OwnLines is the name of the part of shell.bash that belongs to no tool:
// Lodge's own lines for `brew` and `mise`. It is in ShellReport.Tools, and
// it is the Tool of what Check finds about those lines.
const OwnLines = "lodge"

// installerStep returns Lodge's own lines for choices. They know each tool
// that Lodge installs one way: the catalog's tools, and the tools of the
// setup with the installer that the setup has for them.
func installerStep(choices Choices, cat catalog) shellStep {
	var brews, mises, kept []string
	add := func(name, installer string) {
		if installer == Mise {
			mises = append(mises, name)
		} else {
			brews = append(brews, name)
		}
	}
	for name, t := range cat {
		if !slices.Contains(choices.Tools, name) {
			add(name, t.Installer)
		}
	}
	for _, name := range choices.Tools {
		installer := choices.installerFor(choices.tool(cat, name))
		add(name, installer)
		if installer == Mise {
			kept = append(kept, name)
		}
	}
	slices.Sort(brews)
	slices.Sort(mises)
	slices.Sort(kept)
	lines := strings.NewReplacer(
		"@BREW@", strings.Join(brews, " "),
		"@MISE@", strings.Join(mises, " "),
		"@SETUP@", strings.Join(kept, " "),
	).Replace(installerLines)
	return shellStep{name: OwnLines, lines: lines}
}

// shellSteps returns the parts of shell.bash for choices, in the order
// they load: mise first, when it installs a chosen tool, then each chosen
// tool that has shell lines, then Lodge's own lines.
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
		steps = append(steps, shellStep{name: miseStep, lines: `if ! type -P mise >/dev/null 2>&1 && [ -f "$HOME/.local/bin/mise" ] && [ -x "$HOME/.local/bin/mise" ]; then
  export PATH=${PATH:+$PATH:}"$HOME/.local/bin"
fi
if command -v mise >/dev/null 2>&1; then
  eval "$(mise activate bash)"
fi
`})
	}
	// The order of the shell lines decides who gets a key that two tools
	// bind, and whose prompt hook runs last. The catalog sets it.
	slices.SortStableFunc(shells, func(a, b Tool) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.Name, b.Name))
	})
	fzf, atuin := "false", "false"
	for _, t := range shells {
		if choices.KeepBashKeys {
			switch t.Name {
			case "fzf":
				fzf = "true"
				continue
			case "atuin":
				atuin = "true"
				continue
			}
		}
		steps = append(steps, shellStep{name: t.Name, lines: ensureNewline(t.Shell), keys: t.Keys})
	}
	if fzf == "true" || atuin == "true" {
		steps = append(steps, shellStep{name: BashKeysLines,
			lines: strings.NewReplacer("@FZF@", fzf, "@ATUIN@", atuin).Replace(keepBashKeysLines)})
	}
	// Last, so that it wraps the `mise` that `mise activate` set up, and
	// so that no tool's lines run through it.
	return append(steps, installerStep(choices, cat))
}

const (
	srcBrewfile  = srcLodgeDir + "/Brewfile"
	srcShellFile = srcLodgeDir + "/shell.bash"
	srcGitFile   = srcLodgeDir + "/gitconfig"
)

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

// writeGenerated writes Lodge's files for choices into the source
// directory, and removes any other file from Lodge's own source directory.
func (c *Client) writeGenerated(choices Choices, cat catalog) error {
	files := render(choices, cat)
	for rel, content := range files {
		if err := c.writeGeneratedFile(rel, content); err != nil {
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

// A generated source file gets the permissions Git gives it on checkout:
// whatever the umask leaves.
func (c *Client) writeGeneratedFile(rel, content string) error {
	path := filepath.Join(c.source, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o666)
}
