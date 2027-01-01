### Fixed
- Starting a setup stops before changing anything if an existing `~/.bashrc` or `~/.gitconfig` is a link or is not a regular file Lodge can read and write. The dry run reports the same problem.
- Starting a setup keeps any UTF-8 byte order mark first in `~/.bashrc` and `~/.gitconfig`.
- A second computer can bring a setup sent to a bare Git repo whose default branch was never created. It checks out `main` without changing the remote.
- A failed or interrupted start or clone no longer leaves a half-made repo in the setup's place. Run the same setup again.
