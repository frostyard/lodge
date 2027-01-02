# 0018 — Release the command from v0.8.0, as a cask in the Homebrew tap

- **Status:** Accepted; the mise dependency in decision 6 is superseded by [ADR-0024](0024-install-mise-separately.md)
- **Date:** 2026-12-31

## Context

- Frostyard Go tools take their versions from svu over Conventional
  Commits, and `make bump` is the only way to a tag (core
  [ADR-0012](https://github.com/frostyard/core/blob/main/docs/adr/0012-svu-versioning-and-rolling-dev-prerelease.md)).
  svu reads only `.svu.yml` (core
  [ADR-0053](https://github.com/frostyard/core/blob/main/docs/adr/0053-name-the-svu-config-svu-yml.md)).
- Go's module index holds `github.com/frostyard/lodge` v0.1.0 to v0.7.2 from
  the archived repository, so the first tag is v0.8.0 or later
  ([ADR-0006](0006-write-lodge-in-go-with-one-package-behind-command-and-window.md)).
  This repository has no tag (`git tag --list`, 2026-12-31, commit
  `7394404`). With the fleet's `.svu.yml`, svu 3.4.1 printed `v0.1.0` for
  `svu next` there (observed on 2026-12-31, 1 run).
- Until this decision the repository had no `.svu.yml`, no `bump` target and
  no release workflow.
- Lodge needs chezmoi and Git at run time, and its install script runs
  Homebrew and mise
  ([ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
  [ADR-0005](0005-install-with-homebrew-first-and-mise-for-languages.md)).
  Homebrew is Lodge's first installer for command-line tools.
- `frostyard/homebrew-tap` holds casks that install binary releases. Its
  `main` branch takes changes only through a pull request, and GoReleaser in
  `frostyard/nsl` proposes `Casks/nsl.rb` that way on each release (read on
  2026-12-31: the tap's `AGENTS.md`, and nsl's `.goreleaser.yaml` and
  `release.yml` on their default branches).
- GoReleaser's `homebrew_casks` section takes `dependencies` as a list of
  `formula:` and `cask:` entries (read on 2026-12-31 in GoReleaser's
  documentation of the section).
- The window is not built. Its Debian package belongs to Phase 3 of the
  [roadmap](../plans/roadmap.md).
- The repository is private (read with `gh api repos/frostyard/lodge` on
  2026-12-31). A cask names the release's archives by their GitHub address,
  which only a person with access can download while it is private.
- `mise.toml` pins no svu. The fleet's Go repositories pin svu 3.4.1 there
  (read on 2026-12-31 in `frostyard/updex`).
- GNU make 4.4.1 expands a variable that is given as an argument
  (`make target NAME=value`) before a recipe runs, `$(shell ...)` included.
  It does not expand a variable from the environment (observed on
  2026-12-31, 1 run each, in a scratch directory).

## Decision

1. **Versions come from svu**, with the fleet's `.svu.yml`.
2. **`make bump` is the only way to a tag, and the maintainer runs it.** It
   requires the svu that `mise.toml` pins, the branch `main` at the commit
   that `origin/main` has, a passing `make verify` and a clean tree. It
   checks the branch again just before the tag. It makes 1 annotated tag
   and pushes that tag only.
3. **The first version is v0.8.0.** While the repository has no
   `vMAJOR.MINOR.PATCH` tag, `make bump` tags v0.8.0, whatever svu derives.
   After that it tags what `svu next` prints.
4. **No tag is below v0.8.0.** `make tag-check` fails for a name that is not
   `vMAJOR.MINOR.PATCH` or is below v0.8.0. `make bump` runs it on its
   version, and the release workflow runs it on the pushed tag before it
   builds anything. The name reaches `tag-check` through the environment.
5. **A pushed `v*` tag runs GoReleaser Pro** after `make ci` on the tagged
   source. It builds the command for linux amd64 and arm64, publishes the
   archives and `checksums.txt` as a GitHub release, and attests their build
   provenance. GoReleaser has 1 exact version pin.
6. **The command reaches people as a cask in `frostyard/homebrew-tap`.**
   GoReleaser proposes `Casks/lodge.rb` as a pull request into the tap's
   `main`. The cask depends on the formulae `chezmoi` and `mise`.
7. **The command has no Debian package.** The release configuration
   publishes the archives and the cask only; another section needs a
   decision first.
8. **A workflow checks the release configuration** when a change touches
   `.goreleaser.yaml` or one of the two release workflows. It runs
   `goreleaser check` and builds a snapshot, publishes nothing, is not a
   required status, and does nothing in a run without the GoReleaser key.

Not part of this decision, and not built: the rolling `dev` prerelease of
core ADR-0012, release notes from `changelog.d/`, and the svu pin in
`mise.toml`.

## Consequences

- `make bump` refuses until `mise.toml` pins svu.
- A release needs 2 secrets in this repository: `GORELEASER_KEY` and
  `HOMEBREW_TAP_TOKEN`, the second with Contents and Pull requests write
  access to the tap. The workflow fails before it builds when the second is
  missing.
- The repository must be public before the first release: else the cask in
  the public tap names archives that its readers cannot download.
- A tag pushed by hand gets the same version check as `make bump`, but not
  its branch check or its gate on the maintainer's computer. The workflow's
  `make ci` covers the gate.
- The first release's notes are GoReleaser's commit list.
- A person installs Lodge with Homebrew and gets chezmoi and mise with it.
  A computer without Homebrew builds from source.
- The tap's own documents name who writes each cask. They do not name
  `Casks/lodge.rb` until the tap's maintainer adds it.
- A version that is not a release, such as a release candidate, cannot be
  tagged: `tag-check` refuses the name.

## Alternatives considered

- **Refuse in `make bump` when svu's version is below v0.8.0, and tag the
  first version by hand.** Rejected: a tag made by hand skips every check of
  `make bump`.
- **A tag `v0.7.2` as svu's starting point.** Rejected: it would be a tag of
  this repository for a version that the module index holds with other
  code.
- **A Debian package for the command now.** Not done: Lodge's own first
  installer is Homebrew, and the package is the window's.
- **A Homebrew formula that builds from source.** Not done: the tap holds
  casks of binary releases, and GoReleaser writes one from the release's
  own archives.
- **Pass the tag to `make tag-check` as an argument.** Rejected: make
  expands an argument before the recipe runs.
- **Check the release configuration in every CI run.** Not done: it
  downloads GoReleaser in each run, for files that change seldom.

## References

- [Roadmap, Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
- [Design: releases](../design/overview.md#releases)
- [ADR-0006](0006-write-lodge-in-go-with-one-package-behind-command-and-window.md)
- [`.goreleaser.yaml`](../../.goreleaser.yaml),
  [`release.yml`](../../.github/workflows/release.yml),
  [`release-config.yml`](../../.github/workflows/release-config.yml) and the
  `bump` targets of the [`Makefile`](../../Makefile)
- `internal/repocheck/release_test.go`
