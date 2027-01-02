### Changed
- The Lodge cask no longer installs mise through Homebrew. If your setup needs mise and Lodge cannot find it, the command and the window show how to install it yourself and report the skipped tools. An existing mise still works, including one in `~/.local/bin` outside your `PATH`.

- On an existing setup, `lodge apply` writes the updated install script and shell lines in a “Write Lodge's files again” commit that `lodge undo` does not reverse.
