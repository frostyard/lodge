# 0021 — Package the window alone, as a Debian package that a release builds

- **Status:** Accepted; point 8 superseded by [0022](0022-request-apt-publication-for-the-window.md)
- **Date:** 2027-01-01

## Context

- Phase 3 of the [roadmap](../plans/roadmap.md) asks for the window as a
  `.deb`, published like Snow Manager's.
- The command reaches people as a cask in the Homebrew tap, and has no
  Debian package: a new section of the release configuration needs a
  decision first
  ([ADR-0018](0018-release-the-command-from-v0-8-0-as-a-cask.md)).
- The window is one program, `lodge-window`. It builds without CGO as
  MyGo's production build and loads GTK 4 and Pango with cairo at run time
  ([ADR-0020](0020-build-the-window-on-frostui-and-run-every-call-as-a-job.md)).
  It calls the package `lodge/` itself, so it does not need the command
  ([ADR-0006](0006-write-lodge-in-go-with-one-package-behind-command-and-window.md)).
- The built window names three libraries of the C library and no other
  (`ldd build/lodge-window`, observed on 2027-01-01, 1 run on amd64).
  `lodge-window --version` printed the version in a root directory that
  held only those libraries (observed on 2027-01-01, 1 run).
- The built window, started under Xvfb in a dry run on an empty home,
  opened one window of 1200 by 800 with the title `Lodge` and the class
  `org.frostyard.Lodge`, and ended with status 0 on a request to stop
  (observed with `xwininfo` on 2027-01-01, 1 run on amd64, X11). No
  picture was taken in that run, so its pages were not looked at.
- Snow Manager's package requires `libgtk-4-1 (>= 4.14)` and
  `libpangocairo-1.0-0` for the same MyGo, and starts the program through
  a wrapper script that puts Homebrew on the `PATH` (read on 2027-01-01 in
  `frostyard/chairlift`: `.goreleaser.yaml` and
  `data/chairlift-wrapper.sh`).
- Lodge's window puts Homebrew's folders on the `PATH` itself
  (`window.Environment`, ADR-0020).
- The engine runs chezmoi and Git, and the install script runs Homebrew
  and mise. The window names a program that is missing (`explain.go`).
- Frostyard's Debian packages are published by `frostyard/apt-publisher`.
  It takes a request only from a repository that its
  `config/producers.tsv` lists, and only for a package that carries build
  provenance from that repository's release workflow. On 2027-01-01 the
  file listed 9 repositories, and Lodge was not one (read with
  `gh api`). Snow Manager's release workflow asks for the publication with
  a repository dispatch and the secret `APT_PUBLISH_TOKEN` (read on
  2027-01-01 in chairlift's `release.yml`).
- This repository holds no person's name or email address, and a test
  refuses an address in `.goreleaser.yaml`.
- Not checked: whether Debian has a package of chezmoi. The computer this
  was written on has no package lists (`apt-cache policy chezmoi` printed
  nothing, and listed the other packages from dpkg's own status only).

## Decision

1. **A release builds the window** for linux amd64 and arm64, as
   `make build` does: without CGO, with the tag `mygo_noinspector` and
   MyGo's production switch, and with the four version variables of
   `cmd/lodge-window/main.go`.
2. **A release makes one Debian package, `frostyard-lodge-window`, for
   each of the two architectures.** It holds `/usr/bin/lodge-window`, the
   desktop entry `org.frostyard.Lodge.desktop`, and the icon
   `org.frostyard.Lodge` in two forms: scalable and symbolic. It runs no
   script at install time and writes nothing outside `/usr`.
3. **The package holds the window only.** The command stays a cask
   (ADR-0018), and the release's archives hold the command only.
4. **The package depends on `libc6`, `libgtk-4-1 (>= 4.14)`,
   `libpangocairo-1.0-0` and `git`.** It names no package for chezmoi,
   Homebrew or mise.
5. **The desktop entry starts `lodge-window` directly.** There is no
   wrapper script. Its `Icon` and `StartupWMClass` are the app ID that the
   window sets.
6. **The symbolic icon is the picture that the window draws in its top
   bar**: one file's content, in two places.
7. **The release attests the packages' build provenance**, as it does the
   archives'.
8. **The release does not ask `frostyard/apt-publisher` to publish the
   package.** The package is an asset of the GitHub release. Publication
   in APT is a later change: a row for Lodge in apt-publisher's list, the
   token, and the request in the release workflow.
9. **The package's maintainer is `Frostyard`**, without a person's name
   or address.

## Consequences

- A person with the package and without chezmoi gets a window that says
  that chezmoi is missing. The package does not bring it.
- A person who wants the command and the window installs two things: the
  cask and the package. Each has its own version; nothing checks that the
  two are the same release.
- `apt` does not offer the package until the later change. Until then a
  person downloads it from the release, which only a person with access
  can do while the repository is private.
- The release configuration has a second build and a new section, and the
  workflow `release-config.yml` checks the built package: its name, its
  dependencies, its files, and that the program in it says that GoReleaser
  built it.
- `data/` is a new directory of files that a release installs on a
  person's computer. A desktop entry names the program that a click
  starts, so `data/**` is a risk path.
- A `Maintainer` without an address is not what Debian's policy asks for.
  Not checked: whether apt-publisher takes such a package.
- Not checked: an install of the built package with `apt`, and the icon in
  a desktop's launcher. No release exists.

## Alternatives considered

- **One package with the command and the window.** Not done: ADR-0018
  keeps the command out of a Debian package, and the window does not need
  it.
- **The name `frostyard-lodge-gui`**, as `frostyard/firn` names its
  second package. Not done: this repository's word for the program is the
  window, and the program is `lodge-window`.
- **A dependency on a chezmoi package.** Not done: Lodge's own installer
  is Homebrew, the cask already depends on the formula, and a Debian
  package of chezmoi is not known to exist.
- **A wrapper script as Snow Manager has.** Not needed: the window adds
  Homebrew's folders to its own `PATH`, and a test holds that.
- **Ask apt-publisher to publish now.** Not done: it needs a change in
  another repository and a secret that this repository is not known to
  have, and a release whose last step fails has already published its
  GitHub release.
- **The maintainer's own name and address**, as Snow Manager's
  configuration has. Rejected: this repository holds no one's address.

## References

- Shapes: [design: releases](../design/overview.md#releases),
  [window spec](../specs/lodge-window.md),
  [roadmap, Phase 3](../plans/roadmap.md#phase-3--the-window-medium)
- Builds on: [ADR-0006](0006-write-lodge-in-go-with-one-package-behind-command-and-window.md),
  [ADR-0018](0018-release-the-command-from-v0-8-0-as-a-cask.md),
  [ADR-0020](0020-build-the-window-on-frostui-and-run-every-call-as-a-job.md)
- [`.goreleaser.yaml`](../../.goreleaser.yaml),
  [`release.yml`](../../.github/workflows/release.yml),
  [`release-config.yml`](../../.github/workflows/release-config.yml),
  [`data/`](../../data/org.frostyard.Lodge.desktop)
- `internal/repocheck/package_test.go`,
  `internal/repocheck/release_test.go`
