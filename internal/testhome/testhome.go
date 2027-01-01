// Package testhome holds what the tests of the engine and of the command
// share: the real chezmoi, stand-ins for Homebrew and mise, and a snapshot
// of a temporary home directory. No test touches the developer's home.
package testhome

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// Chezmoi finds the real chezmoi program.
//
// LODGE_TEST_CHEZMOI names another chezmoi to test against.
var Chezmoi = sync.OnceValues(func() (string, error) {
	if path := os.Getenv("LODGE_TEST_CHEZMOI"); path != "" {
		return exec.LookPath(path)
	}
	path, err := exec.LookPath("chezmoi")
	if err != nil {
		return "", errors.New("chezmoi is not on PATH: run `mise install` in the repository")
	}
	// A mise shim picks its tool from the working directory and the home
	// directory, and the tests change both. Ask mise for the program.
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if filepath.Base(real) == "mise" || filepath.Base(filepath.Dir(path)) == "shims" {
		out, err := exec.Command("mise", "which", "chezmoi").CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("mise which chezmoi: %w\n%s", err, out)
		}
		return strings.TrimSpace(string(out)), nil
	}
	return real, nil
})

// The stand-ins for Homebrew and mise record each install call and the list
// they were asked to install, in the file that LODGE_TEST_LOG names.
// LODGE_TEST_FAIL makes brew fail. brew prints one line on each of its
// streams.
//
// They also answer the questions Lodge asks about a tool outside its
// catalog, and record each question in "$LODGE_TEST_LOG.asked":
//
//   - "brew info --json=v2 --formula NAME" knows the formulae in
//     LODGE_TEST_FORMULAE, a list of "name" and "alias=name".
//   - "mise registry NAME" knows the tools in LODGE_TEST_REGISTRY, a list
//     of "name=backend,backend".
//
// brew also says what it installed: "brew list --formula
// --installed-on-request" prints the formulae in LODGE_TEST_BREW_INSTALLED,
// and "brew info" knows each of them and reports it as installed. No
// formula is installed when the variable is unset. LODGE_TEST_LIST_FAIL
// makes "brew list" fail.
//
// "mise activate bash" prints a prompt hook and a function `mise` for Bash,
// as the real one does, and records nothing.
//
// Formulae and Registry are the lists they know when a variable is unset.
const (
	Formulae = "sk skim=sk htop svu deno python@3.13"
	Registry = "node=core:node deno=core:deno svu=aqua:caarlos0/svu sk=aqua:skim-rs/skim,cargo:skim usage=aqua:jdx/usage"

	brewStandIn = `#!/bin/sh
if [ "$1" = info ]; then
  for name in "$@"; do :; done
  printf 'brew %s\n' "$*" >> "$LODGE_TEST_LOG.asked"
  for formula in ${LODGE_TEST_FORMULAE-` + Formulae + `} ${LODGE_TEST_BREW_INSTALLED-}; do
    case $formula in
      "$name") ;;
      "$name"=*) formula=${formula#*=} ;;
      *) continue ;;
    esac
    installed=
    for have in ${LODGE_TEST_BREW_INSTALLED-}; do
      [ "$have" != "$formula" ] || installed='{"version":"1.0","installed_on_request":true}'
    done
    printf '{"formulae":[{"name":"%s","desc":"A stand-in","installed":[%s]}],"casks":[]}\n' "$formula" "$installed"
    exit 0
  done
  echo "Error: No available formula with the name \"$name\"." >&2
  exit 1
fi
if [ "$1" = list ]; then
  printf 'brew %s\n' "$*" >> "$LODGE_TEST_LOG.asked"
  if [ -n "${LODGE_TEST_LIST_FAIL:-}" ]; then
    echo "Error: stand-in failure of brew list" >&2
    exit 1
  fi
  for have in ${LODGE_TEST_BREW_INSTALLED-}; do printf '%s\n' "$have"; done
  exit 0
fi
{
  printf 'brew %s\n' "$*"
  for arg in "$@"; do
    case $arg in --file=*) sed 's/^/  /' "${arg#--file=}" ;; esac
  done
} >> "$LODGE_TEST_LOG"
if [ -n "${LODGE_TEST_FAIL:-}" ]; then
  echo "brew: stand-in failure" >&2
  exit 1
fi
echo "brew stand-in: on standard output"
echo "brew stand-in: on standard error" >&2
`
	miseStandIn = `#!/bin/sh
if [ "$1" = activate ]; then
  echo '_mise_hook() { :; }'
  echo 'mise() { command mise "$@"; }'
  echo 'PROMPT_COMMAND="_mise_hook${PROMPT_COMMAND:+;$PROMPT_COMMAND}"'
  exit 0
fi
if [ "$1" = registry ]; then
  printf 'mise %s\n' "$*" >> "$LODGE_TEST_LOG.asked"
  for tool in ${LODGE_TEST_REGISTRY-` + Registry + `}; do
    case $tool in
      "$2"=*) echo "${tool#*=}" | tr ',' ' '; exit 0 ;;
    esac
  done
  echo "mise ERROR tool not found in registry: $2" >&2
  exit 1
fi
{
  printf 'mise %s\n' "$*"
  sed 's/^/  /' "$HOME/.config/mise/conf.d/lodge.toml"
} >> "$LODGE_TEST_LOG"
`
)

// WriteStandIns writes the stand-ins for Homebrew and mise into dir.
func WriteStandIns(dir string) error {
	for name, script := range map[string]string{"brew": brewStandIn, "mise": miseStandIn} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			return err
		}
	}
	return nil
}

// Snapshot returns each file and directory of home with its permissions
// and content, the setup repo's last commit and its uncommitted paths, and
// the installers' record in the file log. It leaves out what a read may
// touch: chezmoi's state and Git's own files.
func Snapshot(home, log string) (string, error) {
	const source = ".local/share/chezmoi"
	var b strings.Builder
	err := filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(home, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == source+"/.git" || strings.HasPrefix(rel, ".config/chezmoi/chezmoistate.") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			fmt.Fprintf(&b, "%s dir %04o\n", rel, info.Mode().Perm())
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s file %04o %x\n", rel, info.Mode().Perm(), sha256.Sum256(data))
		return nil
	})
	if err != nil {
		return "", err
	}
	repo := filepath.Join(home, filepath.FromSlash(source))
	if _, err := os.Stat(filepath.Join(repo, ".git")); err == nil {
		for _, args := range [][]string{{"rev-parse", "HEAD"}, {"status", "--porcelain"}} {
			out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput()
			if err != nil {
				return "", fmt.Errorf("git %s: %w\n%s", args[0], err, out)
			}
			fmt.Fprintf(&b, "git %s: %q\n", args[0], out)
		}
	}
	record, err := os.ReadFile(log)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	fmt.Fprintf(&b, "installs %q\n", record)
	return b.String(), nil
}
