# 0025 — Guide from the setup and the current shell

- **Status:** Accepted; shortcut policy superseded by [0026](0026-leave-vi-escape-to-readline.md)
- **Date:** 2027-01-02

## Context

A person who has just set up their tools needs a first thing to try, not a
second catalog. The tools they chose are in their setup repo. They may not
be on the current path, and the person's Bash can have different keys
from a new shell with only Lodge's lines.

## Decision

Keep a short guide in each catalog entry. Read the choices and look for
programs on the current path, without asking installers or running shell
startup files. List a tool outside the catalog by name. For shortcuts and
shell functions, show only examples supported by observations from the
running Bash; keep command-line examples for callers with no observations.

Use Alt+H in Bash's emacs and vi-insert maps when free and Lodge is on the
path when its shell lines load. Use a Readline command so showing the guide
does not submit or replace the line being edited. The guide is a command
first, not another window page.

## Consequences

The text needs checking with the tool it describes. A program present but
not on the path does not get an example to type. A bare Lodge process
cannot know the caller's keys. A setup picks up the shortcut when Lodge
next regenerates and applies its shell lines, and Bash loads them.

## Alternatives considered

- **Start another Bash as `check` does:** its startup can have side effects,
  and it cannot see what changed in the current shell since startup.
- **Use the catalog's order to say who has a key:** it describes Lodge's
  order, not a missing binary or a key the person changed.

## References

- Shapes: [overview](../design/overview.md), [command spec](../specs/lodge-command.md#the-guide-document), [setup repo spec](../specs/setup-repo.md#rules), [window spec](../specs/lodge-window.md), [Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
- Builds on: [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md), [ADR-0013](0013-compare-two-real-shells-to-find-clashes.md), [ADR-0015](0015-start-from-a-starter-and-ship-a-tools-settings-file.md)
