# 0024 — Install mise separately from the Lodge cask

- **Status:** Accepted
- **Date:** 2027-01-01

## Context

[ADR-0018](0018-release-the-command-from-v0-8-0-as-a-cask.md) made mise a
Homebrew dependency of the Lodge command. The owner asked on January 1, 2027
for Lodge to show how to install mise without recommending the Homebrew formula.

## Decision

The Lodge cask depends on `chezmoi`, not `mise`. This supersedes only the mise
dependency in ADR-0018, decision 6. The choice of installer for tools in
[ADR-0005](0005-install-with-homebrew-first-and-mise-for-languages.md) stays.

When Lodge needs mise and cannot find it, the command and the window show
this advice, including in a dry run:

> Lodge uses mise to install language tools. To install mise, run this in a terminal: `curl -fsSL https://mise.run | sh` (it installs ~/.local/bin/mise).

Lodge shows the command and never runs it. A setup can be saved without mise;
its mise tools are not installed. Lodge uses mise on `PATH` or falls back to
`~/.local/bin/mise` when it is executable.

## Consequences

A person who already has mise on `PATH`, including from Homebrew, can keep
using it. A person without it installs mise separately, then retries the
setup's tool installation. If the earlier cask was the only reason Homebrew
installed mise, Homebrew may remove it as an unused dependency after you
upgrade Lodge, and Lodge will show how to install mise if your setup needs
it and no copy is found.

## Alternatives considered

- **Keep the Homebrew dependency:** rejected because it makes the Homebrew
  formula the default way to get mise with Lodge.
- **Run mise's installer from Lodge:** rejected; the person runs the command.

## References

- Extends: [ADR-0019](0019-ask-the-installers-whether-they-hold-the-setups-tools.md)
  for finding and reporting mise, and [ADR-0020](0020-build-the-window-on-frostui-and-run-every-call-as-a-job.md)
  for how the window finds it.
- Shapes: [design overview](../design/overview.md), [setup repo](../specs/setup-repo.md),
  [command](../specs/lodge-command.md), [window](../specs/lodge-window.md),
  [roadmap, Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium).
