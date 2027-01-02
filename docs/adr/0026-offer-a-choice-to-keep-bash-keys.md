# 0026 — Offer a choice to keep Bash keys

- **Status:** Accepted
- **Date:** 2027-01-02

## Context

Tool shortcuts are useful, but fzf and Atuin take keys for editing and
history that some people already use in Bash. Other people expect those
shortcuts to stay where they are.

## Decision

Keep today's keys by default. Offer **Keep Bash keys** when starting or
changing a setup. Save it with the setup's other choices. Leave the keys
that Bash and the person already have, and offer history on Ctrl+X h and
fzf's file picker on Ctrl+X f. An active Snow Manager shell snippet still
gets its own keys.

## Consequences

Readline does not say who set a binding. A binding identical to Bash's
default counts as the default, including Ctrl+X's `self-insert` when
adding those chords in vi insert. The choice takes effect in a new Bash.

## Alternatives considered

- **Move the default keys:** that would change existing setups without a choice.
- **Load tool keys and then unbind them:** that can lose a person's own binding.

## References

- Shapes: [overview](../design/overview.md#the-catalog), [setup repo](../specs/setup-repo.md), [command](../specs/lodge-command.md), [window](../specs/lodge-window.md), [roadmap](../plans/roadmap.md#phase-3--the-window-medium)
- Builds on: [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md), [ADR-0013](0013-compare-two-real-shells-to-find-clashes.md)
