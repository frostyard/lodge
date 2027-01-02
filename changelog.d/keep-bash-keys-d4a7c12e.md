### Added
- Choose Keep Bash keys in the command or window to leave the usual editing keys alone in a new Bash. When available and unoccupied, Ctrl+X h searches history and Ctrl+X f picks a file with fzf. Setups that leave the choice off keep today's keys.

### Changed
- If an upgrade changes the files generated for your saved choices, `lodge apply` records the rewrite in a commit that `lodge undo` does not reverse. Changing Keep Bash keys itself can be undone.
