### Added
- `lodge git` shows the Git settings of your setup, and `--name`, `--email`, `--aliases on|off` and `--defaults on|off` change them.
- A set of 16 Git aliases, such as `git st` and `git lg`, and a set of 7 Git defaults, each turned on as a whole; a line of your own in `~/.gitconfig` still wins.
- `gh` and `git-delta` bring their Git settings: GitHub's login helper, and delta as the pager. Each does nothing on a computer where the tool is not installed yet.
- 19 more tools in the catalog: eza, fd, ripgrep, jq, yq, tealdeer, git-delta, gh, glab, lazygit, btop, dust, dysk, just, shellcheck, shfmt, tmux, python and go.

### Changed
- `lodge install delta` and `lodge install rg` now give the catalog's `git-delta` and `ripgrep`, with their descriptions.
