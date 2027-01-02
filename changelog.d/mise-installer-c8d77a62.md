### Changed
- The Lodge cask no longer installs mise through Homebrew. If your setup needs mise and Lodge cannot find it, the command and the window show how to install it yourself and report the skipped tools. An existing mise still works, including one in `~/.local/bin` outside your `PATH`. If the earlier cask was the only reason Homebrew installed mise, Homebrew may remove it as an unused dependency after you upgrade Lodge, and Lodge will show how to install mise if your setup needs it and no copy is found.

- On an existing setup, `lodge apply` writes the updated install script and shell lines in a “Write Lodge's files again” commit that `lodge undo` does not reverse.
