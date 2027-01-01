# 0022 — Check folder types before applying a setup

- **Status:** Accepted
- **Date:** 2027-01-01

## Context

The readiness review found that a folder at a file target, and an extra
folder under `~/.config/lodge`, could be mistaken for Lodge's own folder.
The resulting forced apply removed the folder and its contents. It also
found that Sync could report success without sending anything after the
remote branch had been deleted.

## Decision

Check target types before applying a setup. A folder in place of a file
or link, a file in place of a needed folder, and a folder in the way of
an exact-directory removal all stop the change. Backups copy files, not
folders; `--replace` does not override this refusal. The exception for
repairing the permissions of `~/.config/lodge` is unchanged.

Check the paths of a new import and of incoming Sync changes in a
checkout outside the home before accepting them into the setup repo.
Use the same check in dry runs. This replaces point 10 of ADR-0012: a dry
run may get a temporary checkout, but does not fetch into the person's
setup repo or try the merge.

When a known remote has no branches, count all commits of the setup branch as outgoing.
Scan the current files before sending, as on the first Sync. This
replaces the timing in point 4 of ADR-0012: ask for the branch before
counting and scanning what is outgoing. A remote with a different branch
and no branch of this setup is still refused. Push is still non-forced.

## Consequences

- Move a blocking path out of the way before trying again, even when its
  folder is empty.
- A dry run of an import needs access to the repo it checks. A dry run of
  Sync with incoming changes may download the branch to check paths.
- The scan still reads current files, not historical blobs.

## Alternatives considered

- **Back up folders:** copying files does not establish how to preserve a
  folder tree. Lodge does not attempt it.
- **Keep an empty remote empty:** the first Sync already sends a setup to
  a repo without branches. Apply the same rule to a remote with that state
  again, and report the resend separately.

## References

- Shapes: [design overview](../design/overview.md), [setup repo spec](../specs/setup-repo.md), [command spec](../specs/lodge-command.md), [window spec](../specs/lodge-window.md).
- Builds on: [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md), [ADR-0012](0012-sync-through-the-setups-git-repo.md).
