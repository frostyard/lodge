package window

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/frostyard/lodge/lodge"
)

// count writes n with its noun, in the singular for 1.
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// inHome writes a path relative to the home directory as a person reads
// it.
func inHome(rel string) string { return "~/" + rel }

// tilde writes p with ~ for the home directory.
func tilde(home, p string) string {
	if p == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(p, home+string(filepath.Separator)); ok {
		return "~/" + rest
	}
	return p
}

// installerName is the name a person knows an installer by.
func installerName(installer string) string {
	switch installer {
	case lodge.Brew:
		return "Homebrew"
	case lodge.Mise:
		return "mise"
	}
	return installer
}

// itOrThem is the pronoun for n things.
func itOrThem(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}
