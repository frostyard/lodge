### Added
- `lodge add <file>` keeps a settings file of yours in your setup, such as `~/.config/starship.toml`; `lodge save` then records your edits to it, and `lodge status` lists your files.
- `lodge remove <file>` takes a file of yours out of your setup and leaves the file where it is.
- Lodge keeps secrets out of your setup repo: `lodge add` refuses files that usually hold one, such as SSH private keys and saved logins, and `add`, `save` and a new `setup` stop when a file holds something that looks like a key or a token. `--no-scan` skips that check.

### Fixed
- `lodge save` and a new `lodge setup` no longer record an access token that is in your `~/.bashrc` or `~/.gitconfig`.
- `lodge status` no longer writes into your setup repo's `.git` folder.
