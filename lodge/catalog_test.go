package lodge

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// mustParse fails the test unless the shell accepts the script's syntax.
func mustParse(t *testing.T, shell, what, script string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "script")
	if err := os.WriteFile(path, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(shell, "-n", path).CombinedOutput(); err != nil {
		t.Fatalf("%s is not valid for %s: %v\n%s\n%s", what, shell, err, out, script)
	}
}

func TestEveryCatalogEntryIsValid(t *testing.T) {
	tools, err := Catalog()
	if err != nil {
		t.Fatalf("Catalog: %v", err)
	}
	var names []string
	for _, tool := range tools {
		names = append(names, tool.Name)
		if tool.Shell != "" {
			mustParse(t, "bash", "catalog/"+tool.Name+".bash", tool.Shell)
		}
	}
	// A new entry goes into this list and the design's catalog table.
	want := []string{
		"atuin", "bat", "btop", "direnv", "dust", "dysk", "eza", "fd", "fzf", "gh", "git-delta", "glab", "go",
		"jq", "just", "lazygit", "micro", "node", "python", "ripgrep", "sd", "shellcheck", "shfmt", "starship", "tealdeer",
		"tmux", "xh", "yq", "zoxide",
	}
	if !slices.Equal(names, want) {
		t.Fatalf("the catalog holds %v, want %v", names, want)
	}
	// Two entries with one order would load in the order of their names,
	// which is the accident the order exists to prevent.
	orders := map[int]string{}
	for _, tool := range tools {
		if tool.Shell == "" {
			continue
		}
		if other, taken := orders[tool.Order]; taken {
			t.Fatalf("%s and %s both have the order %d", other, tool.Name, tool.Order)
		}
		orders[tool.Order] = tool.Name
	}
}

const exampleGuide = `
[guide]
program = "bat"
summary = "Read a file"
when = "You need to read a file."
try = [{input = "bat notes.txt", does = "Read this file."}, {input = "bat -n notes.txt", does = "Number the lines."}]
`

func TestReadCatalogRejectsABadEntry(t *testing.T) {
	const noGuide = "name = \"bat\"\nabout = \"Show a file\"\npackage = \"bat\"\ninstaller = \"brew\"\ngroup = \"files\"\n"

	const good = noGuide + exampleGuide
	// An entry with a settings file, and the file.
	const (
		withSettings = noGuide + "order = 5\nsettings = \"bat.conf\"\n" + exampleGuide
		pointsAtIt   = "export BAT_CONFIG_PATH=\"$HOME/.config/lodge/bat.conf\"\n"
		settings     = "# Lodge wrote this file.\n--paging=auto\n"
	)
	for name, tc := range map[string]struct {
		files map[string]string
		want  string
	}{
		"a name that is not the file's name": {
			map[string]string{"cat.toml": good}, `want the file's name "cat"`},
		"no guide": {
			map[string]string{"bat.toml": noGuide}, "guide needs a program",
		},
		"only one thing to try": {
			map[string]string{"bat.toml": strings.Replace(good, `, {input = "bat -n notes.txt", does = "Number the lines."}`, "", 1)}, "guide needs at least two",
		},
		"no description": {
			map[string]string{"bat.toml": strings.Replace(good, "Show a file", "", 1)}, "about is empty"},
		"no package": {
			map[string]string{"bat.toml": strings.Replace(good, `package = "bat"`, `package = ""`, 1)}, "package is empty"},
		"a Homebrew entry under another name than the formula's": {
			map[string]string{"bat.toml": strings.Replace(good, `package = "bat"`, `package = "bat-cat"`, 1)}, `package is "bat-cat", want the entry's name`},
		"an installer Lodge does not know": {
			map[string]string{"bat.toml": strings.Replace(good, `"brew"`, `"apt"`, 1)}, `installer is "apt"`},
		"a language that Homebrew installs": {
			map[string]string{"bat.toml": noGuide + "language = true\n" + exampleGuide}, "a language is installed by mise"},
		"a version for a tool that Homebrew installs": {
			map[string]string{"bat.toml": noGuide + "version = \"1\"\n" + exampleGuide}, "only a tool that mise installs has a version"},
		"a key Lodge does not know": {
			map[string]string{"bat.toml": noGuide + "homepage = \"https://example.org\"\n" + exampleGuide}, "homepage"},
		"a shell file without an entry": {
			map[string]string{"bat.toml": good, "fzf.bash": "true\n"}, "fzf.bash has no fzf.toml"},
		"shell lines without an order": {
			map[string]string{"bat.toml": good, "bat.bash": "true\n"}, "order is 0, want 1 to 99"},
		"an order without shell lines": {
			map[string]string{"bat.toml": noGuide + "order = 5\n" + exampleGuide}, "has an order and no bat.bash"},
		"keys without shell lines": {
			map[string]string{"bat.toml": noGuide + "keys = [\"Ctrl+R\"]\n" + exampleGuide}, "has keys and no bat.bash"},
		"a key that is not written as a person reads it": {
			map[string]string{"bat.toml": noGuide + "order = 5\nkeys = [\"\\\\C-r\"]\n" + exampleGuide, "bat.bash": "true\n"}, "is not a key"},
		"a key in lower case": {
			map[string]string{"bat.toml": noGuide + "order = 5\nkeys = [\"ctrl+r\"]\n" + exampleGuide, "bat.bash": "true\n"}, "is not a key"},
		"a key without Ctrl or Alt": {
			map[string]string{"bat.toml": noGuide + "order = 5\nkeys = [\"R\"]\n" + exampleGuide, "bat.bash": "true\n"}, "is not a key"},
		"a key that is there twice": {
			map[string]string{"bat.toml": noGuide + "order = 5\nkeys = [\"Ctrl+R\", \"Alt+C\", \"Ctrl+R\"]\n" + exampleGuide, "bat.bash": "true\n"}, "the key Ctrl+R is there twice"},
		"a Git file without an entry": {
			map[string]string{"bat.toml": good, "fzf.gitconfig": "[core]\n\tpager = bat\n"}, "fzf.gitconfig has no fzf.toml"},
		"a Git file that Lodge does not read": {
			map[string]string{"bat.toml": good, "bat.gitconfig": "[core]\n\tpager = bat # mine\n"}, "catalog file bat.gitconfig: line 2: not a value that Lodge reads"},
		"a Git file without a setting": {
			map[string]string{"bat.toml": good, "bat.gitconfig": "# nothing\n[core]\n"}, "bat.gitconfig has no setting"},
		"a Git file that says who the person is": {
			map[string]string{"bat.toml": good, "bat.gitconfig": "[User]\n\tname = Bat\n"}, "bat.gitconfig sets User.name: a tool's file has no [user]"},
		"a Git file that includes another": {
			map[string]string{"bat.toml": good, "bat.gitconfig": "[include]\n\tpath = ~/elsewhere\n"}, "a tool's file has no [include]"},
		"a Git file that includes another on a condition": {
			map[string]string{"bat.toml": good, "bat.gitconfig": "[includeIf \"gitdir:~/work/\"]\n\tpath = ~/elsewhere\n"}, "a tool's file has no [includeif]"},
		"two Git files that set one key": {
			map[string]string{
				"bat.toml": good, "bat.gitconfig": "[core]\n\tpager = bat\n",
				"fzf.toml": strings.ReplaceAll(good, "bat", "fzf"), "fzf.gitconfig": "[Core]\n\tPager = fzf\n",
			}, "catalog files bat.gitconfig and fzf.gitconfig both set Core.Pager"},
		"a Git file that sets one key twice": {
			map[string]string{"bat.toml": good, "bat.gitconfig": "[core]\n\tpager = bat\n\tpager = cat\n"}, "bat.gitconfig and bat.gitconfig both set core.pager"},
		"no group": {
			map[string]string{"bat.toml": strings.Replace(good, "group = \"files\"\n", "", 1)}, `group is ""`},
		"a group that the catalog does not have": {
			map[string]string{"bat.toml": strings.Replace(good, `"files"`, `"toys"`, 1)}, `group is "toys"`},
		"a tool in the group of the languages": {
			map[string]string{"bat.toml": strings.Replace(good, `"files"`, `"languages"`, 1)}, "the group languages holds the languages, and only them"},
		"a language in another group": {
			map[string]string{"bat.toml": strings.Replace(noGuide, `"brew"`, `"mise"`, 1) + "language = true\n" + exampleGuide}, "the group languages holds the languages, and only them"},
		"a settings file without shell lines": {
			map[string]string{"bat.toml": noGuide + "settings = \"bat.conf\"\n" + exampleGuide, "settings/bat.conf": settings}, "has settings and no bat.bash"},
		"a settings file that the catalog does not hold": {
			map[string]string{"bat.toml": withSettings, "bat.bash": pointsAtIt}, "the catalog has no settings/bat.conf"},
		"a settings file in another folder": {
			map[string]string{"bat.toml": strings.Replace(withSettings, "bat.conf", "../bat.conf", 1), "bat.bash": pointsAtIt, "settings/bat.conf": settings}, "want a plain file name"},
		"a settings file with the name of a file of Lodge's": {
			map[string]string{"bat.toml": strings.Replace(withSettings, "bat.conf", "shell.bash", 1), "bat.bash": pointsAtIt, "settings/shell.bash": settings}, "that is a file of Lodge's own"},
		"a settings file that does not say who wrote it": {
			map[string]string{"bat.toml": withSettings, "bat.bash": pointsAtIt, "settings/bat.conf": "--paging=auto\n"}, `the file does not start with "# Lodge wrote this file"`},
		"shell lines that do not point the tool at its settings file": {
			map[string]string{"bat.toml": withSettings, "bat.bash": "true\n", "settings/bat.conf": settings}, "bat.bash does not point the tool at ~/.config/lodge/bat.conf"},
		"a TOML settings file that is not TOML": {
			map[string]string{
				"bat.toml": strings.Replace(withSettings, "bat.conf", "bat.toml", 1), "bat.bash": strings.Replace(pointsAtIt, "bat.conf", "bat.toml", 1),
				"settings/bat.toml": "# Lodge wrote this file.\n[unclosed\n",
			}, "the file is not valid TOML"},
		"two entries with one settings file": {
			map[string]string{
				"bat.toml": withSettings, "bat.bash": pointsAtIt, "settings/bat.conf": settings,
				"fzf.toml": strings.ReplaceAll(withSettings, "\"bat\"", "\"fzf\""), "fzf.bash": pointsAtIt,
			}, "bat.toml has that file too"},
		"a settings file of no entry": {
			map[string]string{"bat.toml": good, "settings/bat.conf": settings}, "catalog file settings/bat.conf belongs to no entry"},
	} {
		t.Run(name, func(t *testing.T) {
			fsys := fstest.MapFS{}
			for file, content := range tc.files {
				fsys["catalog/"+file] = &fstest.MapFile{Data: []byte(content)}
			}
			_, err := readCatalog(fsys, "catalog")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("readCatalog: %v, want an error with %q", err, tc.want)
			}
		})
	}
}

// TestLodgesShellLinesDoNotSetThePrompt: no lines of Lodge's name the
// prompt variables. Starship sets the prompt, and Lodge puts nothing around
// it (ADR-0017).
func TestLodgesShellLinesDoNotSetThePrompt(t *testing.T) {
	cat := mustCatalog(t)
	choices := Choices{Tools: slices.Sorted(maps.Keys(cat))}
	steps := shellSteps(choices, cat)
	if len(steps) < 3 {
		t.Fatalf("the catalog has %d parts with shell lines", len(steps))
	}
	prompt := regexp.MustCompile(`\bPS[0-4]\b`)
	for _, step := range steps {
		if found := prompt.FindString(step.lines); found != "" {
			t.Errorf("the lines of %s name %s", step.name, found)
		}
	}
}
