### Added
- `lodge setup` starts a setup on this computer, or brings yours from a repo, and `lodge status` shows what is different here.
- `lodge install <tool>` and `lodge remove <tool>` change your setup, for the tools `bat`, `zoxide` and `node`; `--with` and `--version` choose the installer and the version.
- `lodge save` keeps the edits you made to your own files, `lodge undo` reverses the newest change when Lodge can undo it, and `lodge apply` finishes an install that failed.
- Every command takes `--dry-run`, which shows what it would do and changes nothing, and `--json`.
- Lodge stops with a message when your chezmoi configuration makes chezmoi commit or push by itself, write symlinks, or use another folder.
