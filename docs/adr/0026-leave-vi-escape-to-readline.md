# 0026 — Leave vi's Escape key to Readline

- **Status:** Accepted
- **Date:** 2027-01-02

## Context

The shortcut in [ADR-0025](0025-guide-from-the-setup-and-the-current-shell.md)
used Alt+H in both emacs and vi insert mode. Bash receives Alt+H as the
same bytes as Escape followed by `h`. In vi insert mode this can open the
guide instead of leaving insert mode and moving left.

## Decision

Bind Alt+H only in the emacs keymap, when Bash is in emacs mode as it
loads Lodge's lines. Do not attempt to bind it in vi mode or without line
editing. Report the shortcut separately from differences in `lodge check`,
so a personal binding is not reported as something to fix.

## Consequences

Vi users keep their normal editing keys and can type `lodge guide`. This
replaces only the shortcut policy of ADR-0025.

## Alternatives considered

- **Keep checking only whether Alt+H is free in vi insert mode:** the key
  can look free while Escape and `h` already do useful work separately.

## References

- Shapes: [overview](../design/overview.md#the-catalog), [command spec](../specs/lodge-command.md#the-guide-document), [setup repo spec](../specs/setup-repo.md#rules), [window spec](../specs/lodge-window.md#the-pages), [Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
- Builds on: [ADR-0013](0013-compare-two-real-shells-to-find-clashes.md), [ADR-0025](0025-guide-from-the-setup-and-the-current-shell.md)
