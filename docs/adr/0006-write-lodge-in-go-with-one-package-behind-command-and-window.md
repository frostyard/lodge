# 0006 — Write Lodge in Go, with one package behind the command and the window

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

- Lodge ships as a command and as a window. Both must make the same change
  for the same choice.
- frostui, the kit behind Snow Manager's window, is a Go module and supports
  Linux only.
- Frostyard's Go repositories share 1 layout and toolchain: a public package
  with the logic, a thin Cobra command over it, `clix` for the entry point,
  Go 1.27 pinned in `go.mod`, and golangci-lint pinned in `mise.toml`.
- This repository replaces an archived one of the same name, now
  `frostyard/lodge-archive`. Go's public module index holds
  `github.com/frostyard/lodge` v0.1.0 to v0.7.2 and
  `github.com/frostyard/lodge/kit` v0.1.0 to v0.6.0 from that repository, and
  it never removes a version.
- The command and the window can run at the same time on 1 machine.

## Decision

Lodge is written in Go, as the module `github.com/frostyard/lodge`.

- The package `lodge/` holds all the logic: reading choices, writing files,
  applying, status, undo and the lock. Its methods take a `context.Context`
  and an options struct, and return result structs and an error.
- `cmd/lodge/` holds Cobra handlers that parse flags, call `lodge/` and
  format the result. `cmd/lodge-cli/main.go` is the entry point, through
  `clix`.
- The window is a second entry point on frostui that calls the same package.
  It can do nothing the command cannot.
- A lock in `lodge/` lets 1 process change the repo at a time.
- Release versions start at v0.8.0.
- No top-level package is named `kit`.

## Consequences

- A fix to the logic reaches the command and the window together.
- The window runs on Linux only. The command has no such limit in its own
  code.
- A version below v0.8.0 would serve the archived code from the module index,
  or fail its checksum. A version rule that starts from no tags must be given
  that floor.
- The archived repositories that import `github.com/frostyard/lodge/kit`
  (Porter, Frostread and Frostnotes) keep resolving it from the index. If one
  is revived, its import path points at code that this repository does not
  hold.
- `internal/repocheck` tests the module path and the absence of `kit`.

## Alternatives considered

- **Shell scripts and chezmoi templates only:** no window could share them,
  and the clash checks and the lock need a real program.
- **Separate code for the command and the window:** the two would drift, and
  each rule would need 2 tests.
- **A different module path:** the repository name is the owner's choice, and
  the module path follows the repository.

## References

- Shapes: [design overview](../design/overview.md),
  [product vision](../design/vision.md), [roadmap](../plans/roadmap.md),
  [agent-ready repository](../design/agent-ready-repository.md),
  [setup repo spec](../specs/setup-repo.md),
  [command spec](../specs/lodge-command.md)
- Builds on: [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
  [ADR-0002](0002-agent-portable-instruction-surface.md)
