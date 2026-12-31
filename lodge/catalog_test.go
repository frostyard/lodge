package lodge

import (
	"os"
	"os/exec"
	"path/filepath"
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
	// A new entry goes into this list, and into the design's table of what
	// was observed in a real Bash.
	if want := []string{"atuin", "bat", "direnv", "fzf", "node", "starship", "zoxide"}; !slices.Equal(names, want) {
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

func TestReadCatalogRejectsABadEntry(t *testing.T) {
	const good = "name = \"bat\"\nabout = \"Show a file\"\npackage = \"bat\"\ninstaller = \"brew\"\n"
	for name, tc := range map[string]struct {
		files map[string]string
		want  string
	}{
		"a name that is not the file's name": {
			map[string]string{"cat.toml": good}, `want the file's name "cat"`},
		"no description": {
			map[string]string{"bat.toml": strings.Replace(good, "Show a file", "", 1)}, "about is empty"},
		"no package": {
			map[string]string{"bat.toml": strings.Replace(good, `package = "bat"`, `package = ""`, 1)}, "package is empty"},
		"an installer Lodge does not know": {
			map[string]string{"bat.toml": strings.Replace(good, `"brew"`, `"apt"`, 1)}, `installer is "apt"`},
		"a language that Homebrew installs": {
			map[string]string{"bat.toml": good + "language = true\n"}, "a language is installed by mise"},
		"a version for a tool that Homebrew installs": {
			map[string]string{"bat.toml": good + "version = \"1\"\n"}, "only a tool that mise installs has a version"},
		"a key Lodge does not know": {
			map[string]string{"bat.toml": good + "homepage = \"https://example.org\"\n"}, "homepage"},
		"a shell file without an entry": {
			map[string]string{"bat.toml": good, "fzf.bash": "true\n"}, "fzf.bash has no fzf.toml"},
		"shell lines without an order": {
			map[string]string{"bat.toml": good, "bat.bash": "true\n"}, "order is 0, want 1 to 99"},
		"an order without shell lines": {
			map[string]string{"bat.toml": good + "order = 5\n"}, "has an order and no bat.bash"},
		"keys without shell lines": {
			map[string]string{"bat.toml": good + "keys = [\"Ctrl+R\"]\n"}, "has keys and no bat.bash"},
		"a key that is not written as a person reads it": {
			map[string]string{"bat.toml": good + "order = 5\nkeys = [\"\\\\C-r\"]\n", "bat.bash": "true\n"}, "is not a key"},
		"a key in lower case": {
			map[string]string{"bat.toml": good + "order = 5\nkeys = [\"ctrl+r\"]\n", "bat.bash": "true\n"}, "is not a key"},
		"a key without Ctrl or Alt": {
			map[string]string{"bat.toml": good + "order = 5\nkeys = [\"R\"]\n", "bat.bash": "true\n"}, "is not a key"},
		"a key that is there twice": {
			map[string]string{"bat.toml": good + "order = 5\nkeys = [\"Ctrl+R\", \"Alt+C\", \"Ctrl+R\"]\n", "bat.bash": "true\n"}, "the key Ctrl+R is there twice"},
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
