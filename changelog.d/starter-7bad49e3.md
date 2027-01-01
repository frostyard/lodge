### Added
- `lodge setup --starter` starts a new setup with 10 tools (Starship, zoxide, fzf, Atuin, bat, eza, fd, ripgrep, delta and gh), the 16 Git aliases and the 7 Git defaults; `--tools` adds more.
- `lodge catalog` lists the tools that Lodge knows by group, marks the ones in your setup, and says what comes with each: shell lines, the keys it binds, Git settings or a settings file.
- Starship now comes with a prompt of one line that needs no special font. Your own `~/.config/starship.toml` wins over it, and `lodge add` keeps that file.
- `lodge status` lists the files of your setup repo that another release of Lodge wrote differently.
- A new setup names the tools it has, and a dry run of `lodge remove` lists a settings file that would go away.

### Changed
- `lodge apply`, and `lodge setup` on a computer that has a setup, first write Lodge's own files again when this release writes them differently, as one change in your setup repo that `lodge undo` does not take back.
- **Run `lodge apply` once after you update Lodge.**
- A setup that holds Starship gets Lodge's prompt at that `lodge apply`, unless you have your own `~/.config/starship.toml`.
