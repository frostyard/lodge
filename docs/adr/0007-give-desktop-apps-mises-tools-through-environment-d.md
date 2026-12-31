# 0007 — Give desktop apps mise's tools through environment.d

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

- Lodge installs languages with mise
  ([ADR-0005](0005-install-with-homebrew-first-and-mise-for-languages.md)).
  In a terminal, `mise activate bash` in Lodge's `shell.bash` puts them on
  `PATH`.
- An app that starts from the desktop, such as an editor, loads no shell
  file. It does not find those tools.
- mise keeps one small program per tool, a shim, in
  `~/.local/share/mise/shims`. `mise activate --help` (mise 2026.12.22, read
  on 2026-12-31) gives `PATH="$HOME/.local/share/mise/shims:$PATH"` as what
  `--shims` roughly does, and says that shims do not support every feature
  of `mise activate`.
- systemd reads `~/.config/environment.d/*.conf` for a person's session.
  Observed on Snow forky on 2026-12-31: systemd's reader
  (`30-systemd-environment-d-generator`), run against a throwaway home with
  that line in a `.conf` file, printed `PATH` with the shims directory first.
  A file with only a comment added nothing.
- Not known: on the owner's machine the session's `PATH` already held the
  shims directory on 2026-12-31. No file in `/etc/profile.d`,
  `/etc/environment.d`, `/usr/lib/environment.d`, `~/.profile` or
  `~/.bash_profile` names mise, so where it came from was not found.

## Decision

Lodge generates `~/.config/environment.d/lodge.conf`. While a chosen tool is
installed by mise, the file holds
`PATH=$HOME/.local/share/mise/shims:$PATH`. Otherwise it holds only a
comment.

## Consequences

- An editor started from the desktop finds the languages after the next
  login, not at once.
- The file has an effect only where the session reads `environment.d`: a
  systemd user session. Elsewhere it does nothing.
- The shims come first, so mise's copy of a language runs before a copy the
  system has.
- Lodge owns one more file, in a directory it shares with the person
  (`~/.config/environment.d`). It does not change the directory.
- Not checked: a real login, and a terminal that has both the shims
  directory on `PATH` and `mise activate`.

## Alternatives considered

- **A line in `~/.profile` or `~/.bash_profile`:** those are the person's
  files, so Lodge would need a third entry in them, and whether a desktop
  session reads them depends on how the session starts.
- **`mise activate --shims` in `shell.bash`:** an app from the desktop never
  loads that file.
- **Nothing:** every editor started from the desktop would miss the
  languages.

## References

- Shapes: [design overview](../design/overview.md#apps-outside-the-terminal),
  [setup repo spec](../specs/setup-repo.md),
  [roadmap](../plans/roadmap.md#phase-1--the-engine-medium)
- Builds on: [ADR-0005](0005-install-with-homebrew-first-and-mise-for-languages.md),
  [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md)
