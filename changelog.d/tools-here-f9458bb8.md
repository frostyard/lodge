### Added
- `lodge status` lists the tools that Homebrew and mise hold on this computer and that your setup does not have, and the second copies of your setup's tools.
- `lodge add <tool>` keeps in your setup a tool that is installed already, with the installer that holds it and without installing anything; `--with` chooses when both installers hold it.

### Changed
- `lodge add` takes a bare name as a tool, as `lodge remove` does.
- **Write `./name` to add a file in the current folder.**
