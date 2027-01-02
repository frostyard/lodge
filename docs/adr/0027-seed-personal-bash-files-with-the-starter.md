# 0027 — Seed personal Bash files with the starter

- **Status:** Superseded by [0028](0028-ask-before-loading-personal-bash-files.md)
- **Date:** 2027-01-01

## Context

The starter sets up tools and Git, but a person has to find where to put
Bash functions, aliases and environment settings. `shell.bash` is generated
from the setup's choices. Its parent, `~/.config/lodge`, is exact: chezmoi
removes files there that the setup does not hold. Debian's default
`~/.bashrc` already loads `~/.bash_aliases`.

## Decision

When starting a new starter setup, seed comment-only `env.bash`,
`functions.bash` and `aliases.bash` in `~/.config/lodge-user/bash/` as
ordinary personal files in the first commit. In `~/.bashrc`, add an
interactive Bash loader for each file the starter seeds, in that order. Do
not seed or add a loader for an occupied path, and leave `~/.bash_aliases`
and its loading to the person's existing startup files.

## Consequences

The files and their loaders travel with the setup. `save` records edits;
regeneration of Lodge's own files does not touch them. The starter does
not add them to a setup that already exists. A separate `bash/` directory
leaves room for other shells without being inside Lodge's exact directory.

## Alternatives considered

- **Use `~/.bash_aliases`.** Leave that convention alone rather than add a
  second loader on Debian or depend on it being loaded elsewhere.
- **Put the loader and placeholders in `~/.config/lodge`.** Rejected:
  the starter is a way to start, not a persisted choice for regeneration,
  and a person's files do not belong in Lodge's exact directory.

## References

- Shapes: [the design](../design/overview.md#the-catalog),
  [the setup repo spec](../specs/setup-repo.md#rules),
  [the command spec](../specs/lodge-command.md#rules) and
  [the window spec](../specs/lodge-window.md#rules).
- Builds on: [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md)
  and [ADR-0015](0015-start-from-a-starter-and-ship-a-tools-settings-file.md).
