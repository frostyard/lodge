# 0029 — Guide from the setup

- **Status:** Accepted
- **Date:** 2027-01-02

## Context

A person who has just set up their tools needs a first thing to try, not a
second catalog. The tools they chose are in their setup repo. They may not
be on the current path.

## Decision

Keep a short guide in each catalog entry. Read the choices and look for
programs on the current path, without asking installers or running shell
startup files. List a tool outside the catalog by name. Make the guide a
command, with no additions to the generated shell lines or the window.

## Consequences

The text needs checking with the tool it describes. A program not on the
path does not get an example to type. Lodge cannot see the caller's shell
keys or functions, so the guide does not suggest using them.

## Alternatives considered

- **Start another Bash as `check` does:** its startup can have side effects,
  and it cannot see what changed in the current shell since startup.
- **Use the catalog's order to say who has a key:** it describes Lodge's
  order, not a missing binary or a key the person changed.

## References

- Shapes: [overview](../design/overview.md#the-catalog), [command spec](../specs/lodge-command.md#the-guide-document), [setup repo spec](../specs/setup-repo.md#rules), [Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
- Builds on: [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md), [ADR-0013](0013-compare-two-real-shells-to-find-clashes.md)
