### Fixed
- Lodge stops when a folder is in the way, even under `~/.config/lodge` or with `--replace`. Move it and try again.
- Sync sends the whole setup again if the remote has no branches, even if the branch was there before. The dry run reports that resend without sending anything.
