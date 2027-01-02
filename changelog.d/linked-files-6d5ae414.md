### Fixed
- With a setup, keeping a file under a linked folder stops before leaving a stray entry, unless the setup repo already has that folder as a directory (as it does for `~/.config`). If you try to keep a file under a linked folder before setting up, `lodge add` still points you to `lodge setup`.
- Backing up a file link before replacing it preserves the link, not the contents it points to.
- Status reports commented-out startup entries as inactive, and `lodge status --json` now lists those files in `not_loaded`. Startup files linked to `/dev/null` are still reported as inactive. Applying the setup does not re-enable a commented-out entry.
