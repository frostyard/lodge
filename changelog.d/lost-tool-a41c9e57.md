### Fixed
- `lodge status` now says when a tool of your setup is not installed on this computer, for example after `brew uninstall`. It used to say that the computer matches your setup.
- `lodge apply` installs such a tool again, and says which tools are still not installed when it could not.

### Changed
- `lodge status --json` has a list `not_installed`, and `clean` is `false` while it has an entry.
