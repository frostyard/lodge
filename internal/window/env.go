package window

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// brewPrefixes are the folders where Homebrew lives on Linux, in the order
// Lodge looks: the one every Linux install uses, then the one in a home
// directory.
var brewPrefixes = []string{"/home/linuxbrew/.linuxbrew", ".linuxbrew"}

// Environment returns the environment that the window gives the engine:
// environ, with the folders of Homebrew and of a person's own programs on
// PATH when they exist and PATH does not hold them.
//
// A window that starts from the desktop gets the session's PATH, and no
// shell file. Lodge finds Homebrew, mise and chezmoi on PATH, so without
// Homebrew's folder every tool of the setup counts as not installed and the
// install script skips them (ADR-0019, ADR-0020). Homebrew's folders go
// first, as `brew shellenv` puts them in a terminal; the person's
// ~/.local/bin, where mise's own installer puts mise, goes last.
func Environment(environ []string, home string, exists func(string) bool) []string {
	path, at := "", -1
	for i, kv := range environ {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path, at = v, i
		}
	}
	dirs := filepath.SplitList(path)
	var first, last []string
	add := func(list *[]string, dir string) {
		if dir == "" || !filepath.IsAbs(dir) || !exists(dir) {
			return
		}
		if slices.Contains(dirs, dir) || slices.Contains(first, dir) || slices.Contains(last, dir) {
			return
		}
		*list = append(*list, dir)
	}
	for _, prefix := range brewPrefixes {
		if !filepath.IsAbs(prefix) {
			if home == "" {
				continue
			}
			prefix = filepath.Join(home, prefix)
		}
		// Homebrew's folder counts only with brew in it: an empty folder
		// of that name is not an install.
		if !exists(filepath.Join(prefix, "bin", "brew")) {
			continue
		}
		add(&first, filepath.Join(prefix, "bin"))
		add(&first, filepath.Join(prefix, "sbin"))
	}
	if home != "" {
		add(&last, filepath.Join(home, ".local", "bin"))
	}
	if len(first) == 0 && len(last) == 0 {
		return slices.Clone(environ)
	}
	dirs = append(append(first, dirs...), last...)
	out := slices.Clone(environ)
	value := "PATH=" + strings.Join(dirs, string(filepath.ListSeparator))
	if at < 0 {
		return append(out, value)
	}
	out[at] = value
	return out
}

// exists reports whether path is on this computer.
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
