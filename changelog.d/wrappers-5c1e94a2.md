### Added
- In a terminal, `brew install <tool>` now stops when Lodge installs that tool with mise, and `mise use -g <tool>` stops when Lodge installs it with Homebrew; each prints the `lodge install` command to run and the `command …` line that goes on anyway.
- `mise use -g <tool>` also stops for a tool of your setup that mise installs, and names `lodge install <tool> --version <version>`, which records the version in your setup.
- `lodge check` compares Lodge's own `brew` and `mise` with your shell, and lists one that a line of yours replaced or took away.

### Changed
- Every setup gets the new shell lines: the next `lodge apply` writes Lodge's files again, as one change in your setup repo that `lodge undo` does not take back.
- **Run `lodge apply` once after you update Lodge, then open a new terminal.**
- `lodge check` now starts its two shells for every setup, also one whose tools have no shell lines.
- A dry run of `lodge install`, `lodge add <tool>` or `lodge remove <tool>` lists `shell.bash` among the files it would write for a tool outside the catalog and for a tool that mise installs.
- To turn the two functions off, put `unset -f brew mise` after Lodge's line in `~/.bashrc`.
