# Stopping with Lodge

[Back to installation](../README.md#install). Removing the programs does not
remove the entries that [load Lodge's shell and Git settings](design/overview.md#the-repo).
To stop loading them, edit your current files, not Lodge's old backups.

1. Make fresh copies first. If either file is already gone, copy only the
   one that exists.

   ```sh
   backup=$(mktemp -d "$HOME/lodge-backup.XXXXXX")
   cp -p -- "$HOME/.bashrc" "$HOME/.gitconfig" "$backup/"
   ```

2. Open `~/.bashrc` in your editor. Remove only this line:

   ```sh
   [ ! -r ~/.config/lodge/shell.bash ] || . ~/.config/lodge/shell.bash # Lodge
   ```

3. Open `~/.gitconfig` in your editor. Remove the
   `path = ~/.config/lodge/gitconfig` line. If it was the only setting in
   that `[include]` section, remove that section header too. Leave any
   other Git settings in place.
4. Open a new terminal. Keep the setup repo if you want to use it again.
   Do not copy an old backup over a file with newer edits.
