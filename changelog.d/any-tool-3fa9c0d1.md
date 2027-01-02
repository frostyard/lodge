### Added
- `lodge install <tool>` and `lodge setup --tools` take Homebrew core formulae and names from the mise registry, not only the catalog's: `lodge install ripgrep`.
- The catalog now has Starship, fzf, direnv and Atuin, each with its shell lines; by default, Ctrl+R opens Atuin and Ctrl+T opens fzf.
- When chezmoi or Git is missing, Lodge says so, and says how to install chezmoi.

### Fixed
- `lodge setup <repo>` no longer fails on a home directory that has no `~/.config` folder yet.
