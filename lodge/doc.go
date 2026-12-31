// Package lodge is Lodge's engine: the one package behind both the lodge
// command and the window (ADR-0006).
//
// A Client works on one home directory and its chezmoi source directory. It
// reads the person's choices from .lodge.toml, writes Lodge's own files into
// the source directory from those choices and the built-in catalog, commits
// each change, and applies it with chezmoi. The contract for every file and
// command is docs/specs/setup-repo.md.
package lodge
