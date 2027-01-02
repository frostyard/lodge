# 0028 — Ask before loading personal Bash files

- **Status:** Accepted
- **Date:** 2027-01-02

## Context

Existing setups need the same places for Bash additions as new starters.
Loading them after distribution defaults means editing the person's
`~/.bashrc`.

## Decision

For an existing setup, show the proposed block before asking. Only on yes,
seed the unused files and append that block. Check that Git would allow the
files if kept later. Declining writes nothing, including no record of the
answer. Leave new starter setup as in [ADR-0027](0027-seed-personal-bash-files-with-the-starter.md).

## Consequences

The files and startup edit remain local unless the person keeps the files
and saves the edit. An ordinary apply does not set up Bash additions.

## Alternatives considered

- **Seed before asking.** Rejected: then declining still leaves new files.
- **Put the additions in the setup repo.** Rejected for existing setups:
  the optional change would become a change to the shared setup.

## References

- Shapes: [the design](../design/overview.md#the-catalog), the
  [setup repo](../specs/setup-repo.md#rules),
  [command](../specs/lodge-command.md#rules) and
  [window](../specs/lodge-window.md#rules) specs, and the roadmap in
  [Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
  and [Phase 3](../plans/roadmap.md#phase-3--the-window-medium).
- Builds on: [ADR-0027](0027-seed-personal-bash-files-with-the-starter.md).
