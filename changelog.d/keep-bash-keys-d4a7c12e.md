### Added
- Choose Keep Bash keys in the command or window to leave the usual editing keys alone in a new Bash. In Bash 5.2 or newer, Ctrl+X h searches history and Ctrl+X f picks a file with fzf when the keys are free and the tools are available. Lodge does not load fzf completion with this choice on. Setups that leave the choice off keep today's keys.
- Run a recalled Atuin command at the Bash prompt, so declarations, assignments and exit status work as if you typed it. Shift+Delete in the fzf history picker removes the entry from Bash history.
- Older versions of Lodge do not recognize this setting. **Update Lodge on every computer before turning on Keep Bash keys.**

### Fixed
- The Atuin guide starts with a search of recorded commands that needs no shortcut.
- Refuse file changes and Bash additions when the setup has choices this version cannot read. The command and window suggest updating Lodge for unsupported settings.

### Changed
- If an upgrade changes the files generated for your saved choices, `lodge apply` records the rewrite in a commit that `lodge undo` does not reverse. Changing Keep Bash keys itself can be undone.
