# 0028 — Ask before loading personal Bash files

- **Status:** Accepted
- **Date:** 2027-01-02

## Context

Existing setups need the same places for Bash additions as new starters.
Bash needs to load those additions after the distribution defaults, but
`~/.bashrc` belongs to the person.

## Decision

Seed unused places once on each computer, outside Lodge's exact directory.
Show the Bash lines and append them only on an affirmative answer. Record
seeding and the answer outside the setup repository. A decline can be
reconsidered explicitly; deleting the block is not a request to add it back.

## Consequences

Preparation doesn't change the setup format or commit edits to `~/.bashrc`.
Use the ordinary keep and save actions to share additions. Appending leaves
the original bytes intact and doesn't follow a linked Bash startup file.

## Alternatives considered

- **Load from the top of `~/.bashrc`.** Debian's defaults can override the
  person's additions.
- **Seed and activate in the setup repo.** This makes the optional change
  travel to another computer without a separate decision there.

## References

- Shapes: [the design](../design/overview.md#the-catalog), the
  [setup repo](../specs/setup-repo.md#rules),
  [command](../specs/lodge-command.md#rules) and
  [window](../specs/lodge-window.md#rules) specs.
- Supersedes [ADR-0027](0027-seed-personal-bash-files-with-the-starter.md).
