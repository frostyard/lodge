### Fixed
- Apply, Sync and Undo now stop for Git-ignored personal files in the way of setup repo changes, even in a dry run. Move the named file out of the repo and try again. Ignore rules that match Lodge's own generated files do not trigger this check.
