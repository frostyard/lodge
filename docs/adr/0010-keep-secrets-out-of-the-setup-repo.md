# 0010 — Keep secrets out of the setup repo: refuse by name, scan the content, let the person skip the scan

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

- The setup repo is made to be pushed, and it may be public
  ([design](../design/overview.md#commands)). The design says that
  `lodge add` refuses files that usually hold secrets.
- The repo holds no encrypted file
  ([ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md)).
- Three calls put the content of a file of the person's into the repo:
  `AddFile` (a file they name), `Save` (their edits to files in the setup)
  and a new `Setup` (their `~/.bashrc` and `~/.gitconfig`).
- Observed on 2026-12-31 with chezmoi 2.75.1, in throwaway home
  directories, 1 run each. The token and the key were made up for the run:
  - `chezmoi add --secrets=error <file>` exited 1 and wrote nothing for a
    file with a private key
    (`chezmoi: <path>:1: Identified a Private Key, …`) and for an `.npmrc`
    with a made-up token (`Detected a Generic API Key, …`). It printed the
    path, the line number and the kind of secret, not the secret.
  - `chezmoi add` without the flag warns and adds: the default of
    `--secrets` is `warning` (read in `chezmoi add --help`).
  - `chezmoi re-add` has no `--secrets` flag (read in
    `chezmoi re-add --help`). For a `~/.bashrc` in the setup that got a
    line with a token of GitHub's shape, it printed the warning
    (`Uncovered a GitHub Personal Access Token, …`), exited 0 and wrote the
    token into the repo.
  - `chezmoi add --dry-run --secrets=error` ran the same scan and exited 1
    for a new file and for that `~/.bashrc`, and changed no file in a home
    with a setup. In a home without a source directory it created an empty
    `~/.local/share/chezmoi`.
- Read on 2026-12-31: `go version -m` of that chezmoi binary lists
  `github.com/betterleaks/betterleaks/v2 v2.0.3`. The scan works by rules
  on the text, so it can report text that is not a secret.
- Before this decision, a new `Setup` ran `chezmoi add` with the default,
  and `Save` ran `chezmoi re-add` (`lodge/setup.go` and `lodge/change.go` at
  commit `2cfb509`).

## Decision

Lodge puts no secret that it can find into the setup repo.

1. **By name.** `AddFile` refuses a file whose path says that it holds a
   secret: a fixed list in `lodge/files.go`, such as everything in `~/.ssh`
   except `config`, `known_hosts`, `authorized_keys`, `allowed_signers`,
   `*.pub` and `config.d/`, the files of saved logins, `.env` files, key
   files and shell history. Nothing overrides the list.
2. **By content.** `AddFile`, `Save` and a new `Setup` run chezmoi's scan
   on each file whose content they would put into the repo, before they
   change anything, and in a dry run as well. A file with a finding stops
   the call with a `*SecretFileError` that names the file, the line and
   what chezmoi found.
3. **The person can skip the scan.** `Options.SkipSecretScan`, which is
   `--no-scan` on `lodge add`, `lodge save` and `lodge setup`, skips step 2
   for that call. It does not skip step 1.
4. **The scan writes nothing.** It is `chezmoi add --dry-run
   --secrets=error` against an empty source directory in the temporary
   directory, which Lodge removes afterwards.

## Consequences

- A person whose `~/.bashrc` or `~/.gitconfig` holds a token cannot start a
  setup until they take it out, or pass `--no-scan`.
- A finding in one file stops `lodge save` for every file with an edit.
  `--no-scan` then skips the scan for all of them.
- A finding that is not a secret needs `--no-scan` each time that file is
  saved.
- The scan finds what its rules know. A secret that no rule matches goes
  into the repo.
- The scan adds one run of chezmoi to `AddFile`, `Save` and a new `Setup`.
- Lodge does not scan what is in the repo already: a setup from an earlier
  Lodge, a repo that `lodge setup <repo>` brings, or a file that the person
  added with chezmoi by hand.
- The list of names needs a change in Lodge for each new tool that keeps a
  login in the home directory.
- Lodge offers no way to keep a secret in the setup. A person who wants one
  there uses a password manager, or chezmoi by hand.
- `TestAddFileRefusesAFileThatHoldsASecret`,
  `TestSaveRefusesAFileThatHoldsASecret` and
  `TestSetupRefusesASecretInThePersonsFile` in `lodge/files_test.go` check
  the rule with the pinned chezmoi; `TestASecretStaysOutOfTheSetup` in
  `tests/e2e` checks it for the command.

## Alternatives considered

- **Warn and go on, as chezmoi does by default.** Rejected: the warning is
  one line among a command's output, and the repo's history keeps the
  secret after the person takes it out of the file.
- **Scan in `AddFile` only.** Rejected: `Save` would record a token that
  the person puts into a file after they added it (observed above), and a
  new `Setup` would record one that `~/.bashrc` already holds.
- **Encrypt such files with age.** Rejected for now: the layout has no
  encrypted file (ADR-0004), and a key would need a place on each
  computer.
- **A scanner of Lodge's own, or a second program.** Rejected: the pinned
  chezmoi has one built in.
- **No way to skip the scan.** Rejected: a finding that is not a secret in
  `~/.bashrc` would stop `lodge setup` and every `lodge save`.
- **A way to skip the names too.** Rejected: a private key or a file of
  saved logins has no case where the name is wrong often enough to pay for
  the risk.

## References

- Builds on: [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
  [ADR-0006](0006-write-lodge-in-go-with-one-package-behind-command-and-window.md)
- Shapes: [setup repo spec](../specs/setup-repo.md#rules), rules 28 and 29;
  [command spec](../specs/lodge-command.md), rule 10;
  [design overview](../design/overview.md#commands)
- Plan: [roadmap, Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
