### Added
- `lodge status` lists Homebrew formulae installed on request and tools requested by mise's own config that are outside your setup, and the second copies of your setup's tools.
- `lodge add <tool>` keeps in your setup an installed Homebrew formula or a tool requested by mise's own config, with that installer; `--with` chooses when both installers hold it.

### Changed
- `lodge add` takes a bare name as a tool, as `lodge remove` does.
- **Write `./name` to add a file in the current folder.**
