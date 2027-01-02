# 0025 — Scan unsent setup history before pushing

- **Status:** Accepted
- **Date:** 2027-01-02

## Context

Sync scans the files on this computer before sending. A commit can still
hold a secret after a later commit changes, renames or removes the file.
Git may also have a different address for pushing to `origin` than for
fetching from it.

## Decision

Sync uses the branch at `origin`'s push destination as its partner. Before
sending, it scans the blob versions added or changed by commits this branch
does not have, as well as the present files it already scans. It uses
chezmoi's existing detector, with temporary copies of the blobs. In a merge,
check the staged result against the incoming tree before committing it.
`--no-scan` still skips the scans. Lodge does not rewrite history or force
a push.

This replaces the scan boundary and updates the choice of transport address
in [ADR-0012](0012-sync-through-the-setups-git-repo.md). It also replaces the
current-files-only limit in [ADR-0023](0023-check-folder-types-before-applying-a-setup.md).

## Consequences

A clean checkout no longer hides a secret from the scan of an outgoing
commit. The scan costs more for a long unsent history. A finding in an
existing commit needs a history repair, not just a new commit removing the
secret. Sync needs to be able to read the push destination; it refuses
multiple push destinations rather than sending to an unchecked one.

## Alternatives considered

- **Scan only the final checkout or the net diff:** neither sees a secret
  added and removed in the unsent history.
- **Install a pre-push hook:** rejected because it would also run when
  the person pushes without Lodge. Without a hook, the destination branch
  can be rewound between Lodge's query and Git's push, as the spec notes.

## References

- Shapes: [design overview](../design/overview.md#commands),
  [setup repo spec](../specs/setup-repo.md#rules),
  [command spec](../specs/lodge-command.md#rules),
  [window spec](../specs/lodge-window.md#rules)
- Plan: [roadmap, Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
- Builds on: [ADR-0010](0010-keep-secrets-out-of-the-setup-repo.md),
  [ADR-0012](0012-sync-through-the-setups-git-repo.md),
  [ADR-0023](0023-check-folder-types-before-applying-a-setup.md)
