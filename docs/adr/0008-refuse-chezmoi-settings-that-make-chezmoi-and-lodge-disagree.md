# 0008 — Refuse chezmoi settings that make chezmoi and Lodge disagree

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

- Lodge runs chezmoi for every change to the home directory. It makes its
  own commits in the setup repo, each with a `Lodge-Change` trailer, and
  `Undo` reads that trailer
  ([spec](../specs/setup-repo.md#rules), rules 8 and 9). Only a later
  `lodge sync` is meant to push
  ([design](../design/overview.md#commands)).
- A person can have a chezmoi configuration file, such as
  `~/.config/chezmoi/chezmoi.toml`. Lodge passes `--source` and
  `--destination` to chezmoi on every call; a `chezmoi` command that the
  person types uses the file's values.
- Observed with chezmoi 2.75.1 in throwaway homes on 2026-12-31:
  - `chezmoi dump-config --format=json` printed the configuration with the
    defaults filled in. It reported `mode`, `sourceDir`, `destDir`,
    `git.autoadd`, `git.autocommit` and `git.autopush` as a TOML file and a
    YAML file set them. With `--source`, it reported the directory of the
    flag instead of the file's.
  - With `git.autoCommit = true`, `chezmoi add` ran `git commit` itself.
  - With `mode = "symlink"`, `chezmoi apply` wrote `~/.plain` as a symbolic
    link to `dot_plain` in the source directory, not as a file.
  - With `XDG_DATA_HOME` set and no configuration file, `sourceDir` was
    `$XDG_DATA_HOME/chezmoi`.
  - A file that chezmoi could not parse made `chezmoi status` fail with
    `invalid config: <path>`.
  - With `--config` naming a file in another directory, `chezmoi apply`
    created `chezmoistate.boltdb`, its record of what it wrote, in that
    directory.
- Not observed: `git.autoAdd` and `git.autoPush` in action. Their names say
  that chezmoi stages or pushes by itself.

## Decision

Before every call, Lodge asks chezmoi for the configuration it would use
(`chezmoi dump-config --format=json`, without `--source` and
`--destination`). The call stops with a `*ConfigError`, before it takes the
lock or writes anything, when:

- `git.autoAdd`, `git.autoCommit` or `git.autoPush` is on;
- `mode` is not `file`;
- `sourceDir` is not the directory Lodge works in, unless the caller of the
  Go package named that directory;
- `destDir` is not the home directory.

Lodge changes no setting of the person's, writes no chezmoi configuration
file and passes no `--config`. Every other setting applies to Lodge's calls
as it applies to the person's own.

## Consequences

- A person with one of these settings changes it before Lodge works. The
  error names each setting that does not fit.
- A `chezmoi` command that the person types and a Lodge call work on the
  same repo, the same home directory and the same record of what was
  written.
- A custom `XDG_DATA_HOME` is refused, because chezmoi then keeps its repo
  in another directory than Lodge.
- Each call starts one more chezmoi process.
- Other settings can still change what a call does, and are not checked:
  hooks, `umask`, `scriptEnv`, `interpreters`, `encryption` and a custom
  `persistentState`.
- `TestChezmoiSettingsThatDoNotFitStopLodge`,
  `TestOtherChezmoiSettingsStayThePersons` and
  `TestASourceTheCallerNamedIsNotCompared` in `lodge/config_test.go` check
  the rule; `TestAChezmoiSettingThatDoesNotFitStopsEveryCommand` in
  `tests/e2e` checks it for the command.

## Alternatives considered

- **Run chezmoi with a configuration file of Lodge's own.** Rejected:
  chezmoi keeps its record beside the configuration file, so Lodge and the
  person's own `chezmoi` commands would keep two records, and the person's
  template data and editor settings would not apply to Lodge's calls.
- **Change the person's settings.** Rejected: Lodge writes its own files
  only ([ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md)).
- **Leave the settings unchecked.** Rejected: with `git.autoCommit` on,
  chezmoi made a commit without the trailer that `Undo` needs.

## References

- [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md): the
  layout this protects
- [Setup repo spec](../specs/setup-repo.md#rules), rule 19
- [Command spec](../specs/lodge-command.md)
- [Design overview](../design/overview.md#configuration)
- [Roadmap, Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
