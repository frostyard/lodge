### Added
- `lodge guide` gives a first thing to try with each tool in your setup. Name a tool or its command (such as `rg` or `delta`) for more examples. Alt+H opens the guide in Bash’s emacs mode when the key is free and Lodge is on the path when its lines load. Vi keeps Escape then `h` for editing; type `lodge guide` instead.

### Changed
- For an existing setup, `lodge apply` updates the generated shell lines. The “Write Lodge's files again” commit leaves your tool choices alone and cannot be undone with `lodge undo`.
