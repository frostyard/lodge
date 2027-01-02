# Plan: Roadmap

This plan takes Lodge from an empty repository to a tool that sets up a fresh
Snow install, then adds Zsh and brings the command to macOS. It implements
the [design overview](../design/overview.md) for
the [product vision](../design/vision.md). Each phase ends with something
that can be seen working. Sizes are relative.

## Phase 0 — Name and repository (small)

- [x] The archived repository is renamed to `frostyard/lodge-archive`
  (checked with `gh api repos/frostyard/lodge` on 2026-12-31).
- [x] `frostyard/lodge` is created from `bketelsen/agentic-template`, with the
  5 triage labels and the ruleset `main: require verify`.
- [x] The Go layout and tools of the
  [design overview](../design/overview.md#architecture):
  [ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md).
- [x] The vision, the design, this roadmap and
  [ADR-0004](../adr/0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
  [ADR-0005](../adr/0005-install-with-homebrew-first-and-mise-for-languages.md)
  and ADR-0006.
- Not done: private vulnerability reporting. GitHub answered 404 for a
  private repository on 2026-12-31; turn it on when the repository becomes
  public (Phase 2).
- **Done when:** `make ci` passes in the new repository and its docs index
  lists the vision, the design, the roadmap and the three ADRs.
- **Status:** done on 2026-12-31.
  [Pull request 2](https://github.com/frostyard/lodge/pull/2) merged as
  `fc5354a` with the `verify` check green (read with `gh pr view 2` on
  2026-12-31).

## Phase 1 — The engine (medium)

- [x] Write the spec for `.lodge.toml` and the repo layout
  ([design: the repo](../design/overview.md#the-repo)), with the code:
  the [setup repo spec](../specs/setup-repo.md).
- [x] Build the `lodge/` package: read choices, write files, apply, undo,
  status and the lock
  ([design: changing files safely](../design/overview.md#changing-files-safely)).
- [x] Support three tools only: `bat` and `zoxide` (Homebrew) and `node`
  (mise).
- [x] Test against real chezmoi in temporary homes, with stand-ins for `brew`
  and `mise`. No test touches the developer's home
  (`TestEngineTestsNameTheirHome`). `mise.toml` pins the chezmoi.
- [x] Add the files that write to a home directory to
  `.github/risk-paths.json`: `lodge/**`, at L2.
- [x] Settle how apps that do not start from a terminal, such as editors,
  find mise's languages:
  [ADR-0007](../adr/0007-give-desktop-apps-mises-tools-through-environment-d.md).
  Not checked on a real login.
- **Done when:** one automated test creates a setup, adds a tool, saves a hand
  edit to `~/.bashrc`, undoes the tool and sets up a second home from the same
  repo, and both homes match with a clean status.
- **Status: done on 2026-12-31.** The test is
  `TestSetupChangeSaveUndoAndSecondHome` in `lodge/flow_test.go`. It passed
  on the owner's machine on 2026-12-31, under umask 0002, 0022 and 0077, and
  in the `verify` check of
  [pull request 4](https://github.com/frostyard/lodge/pull/4) on GitHub's
  runner at `86c5570` (read with `gh pr view 4` on 2026-12-31). The pull
  request merged as `ee019ea` on 2026-12-31.

## Phase 2 — The command, on the owner's machine (medium)

- [x] Give `install` a way to choose the installer and the version
  ([spec](../specs/setup-repo.md#rules), rule 17), and decide what the engine
  does with a chezmoi configuration file of the person's:
  [ADR-0008](../adr/0008-refuse-chezmoi-settings-that-make-chezmoi-and-lodge-disagree.md).
- [x] Add the commands `setup`, `status`, `install`, `remove`, `save`, `undo`
  and `apply`, each with `--dry-run` and `--json`: the
  [command spec](../specs/lodge-command.md). Checked with the real binary in
  temporary homes on 2026-12-31 (`go test ./tests/e2e/`), not in a real
  terminal and not on a real home.
- [x] Add `lodge add`, `lodge check` and `lodge sync`
  ([design: commands](../design/overview.md#commands)). Built: `lodge add
  <file>` and `lodge remove <file>`, with the scan for secrets in `add`,
  `save` and a new `setup`
  ([ADR-0010](../adr/0010-keep-secrets-out-of-the-setup-repo.md);
  [spec](../specs/setup-repo.md#rules), rules 28 to 33). Built: `lodge add
  <tool>` for a tool that is installed already, and the lists of
  `lodge status` that show what is here and not in the setup
  ([ADR-0011](../adr/0011-keep-an-installed-tool-with-the-installer-that-holds-it.md);
  spec rules 34 to 36), checked with stand-ins for the installers on
  2026-12-31, not with the real ones. Built: `lodge sync`, and the list of
  changes that are not sent in `lodge status`
  ([ADR-0012](../adr/0012-sync-through-the-setups-git-repo.md); spec rules
  37 to 44), checked on 2026-12-31 with repos in a directory of the same
  computer, not with a repo at a Git host. Its scan of outgoing history
  is covered by rule 41 of the [setup repo spec](../specs/setup-repo.md#rules)
  ([ADR-0025](../adr/0025-scan-unsent-setup-history.md)). Built: `lodge check`
  ([ADR-0013](../adr/0013-compare-two-real-shells-to-find-clashes.md); spec
  rules 45 to 48), checked on 2026-12-31 in temporary homes with stand-ins
  for the tools' lines, and once with the 5 real programs in a throwaway
  home; not on the owner's real home.
- [x] Install tools outside the catalog (steps 3 to 5 of ADR-0005;
  [ADR-0009](../adr/0009-ask-the-installers-about-a-tool-outside-the-catalog.md);
  [spec](../specs/setup-repo.md#rules), rules 23 and 24).
- [x] Add the [catalog](../design/overview.md#the-catalog). Built: the tools of
  the design's table. On 2026-12-31 the 5 with shell lines were checked
  together in a real Bash, and the initial 26 names against the real
  Homebrew and mise
  ([design](../design/overview.md#what-the-prototypes-showed)). Built:
  `keys` (spec rule 49). Built: the Git settings, which are the two sets
  `aliases` and `defaults`, the settings that `git-delta` and `gh` bring,
  and `lodge git`
  ([ADR-0014](../adr/0014-write-git-settings-from-two-switches-and-the-catalog.md);
  spec rules 51 to 56), checked on 2026-12-31 with the real Git in
  temporary homes, and with a stand-in for `gh`. Built: the five groups,
  the starter (`lodge setup --starter`), a tool's settings file with
  Starship's as the first, `lodge catalog`, and `lodge apply` writing
  Lodge's files again after a new release
  ([ADR-0015](../adr/0015-start-from-a-starter-and-ship-a-tools-settings-file.md);
  spec rules 57 to 62), checked on 2026-12-31 in temporary homes, and once
  with the real Homebrew and Starship 1.28.1 in a throwaway home; not in a
  terminal window and not on the owner's real home. The global ignore file
  needs no entry: `lodge add ~/.config/git/ignore` keeps it. Not built: a
  settings file for another tool than Starship, and a way to add the
  starter to a setup that exists.
- [x] Offer the personal Bash files on existing setups without adding the
  starter's tools ([design](../design/overview.md#the-catalog),
  [command spec](../specs/lodge-command.md#rules), rule 21;
  [ADR-0028](../adr/0028-ask-before-loading-personal-bash-files.md)).
- [ ] Add the [clash test](../design/overview.md#clash-checks). On Snow forky
  it loads the terminal's own script and requires the window title and the
  exit status. Built (spec rule 50): it passed on the owner's machine on
  2026-12-31 with the 5 programs from Homebrew. Decided: `shell.bash` does
  not restore the terminal's prompt marks after Starship, because a new
  account's Bash sends none either
  ([ADR-0017](../adr/0017-leave-the-terminals-prompt-marks-as-a-new-account-has-them.md));
  the test requires no fewer marks than a new account has. Open, and the
  owner's choice: GitHub's CI has none of the programs and skips the tests
  with the real programs, so decide how CI gets them (a Homebrew step in
  the workflow, or pins in `mise.toml`).
- [x] Add the
  [`brew` and `mise` wrappers](../design/overview.md#pointing-brew-and-mise-the-right-way).
  Built: `shell.bash` ends with two functions that stop `brew install` and
  `mise use -g` for a tool that Lodge installs with the other installer,
  and `lodge check` compares them
  ([ADR-0016](../adr/0016-stop-the-other-installer-in-the-shell.md);
  [spec](../specs/setup-repo.md#rules), rules 63 to 69), checked on
  2026-12-31 in a real Bash with stand-ins for both installers, and once
  over the real `mise activate`; not in a terminal window and not on the
  owner's real home. Not built: a stop for Homebrew's other names of a
  formula, and a note that names `lodge add` after the right installer.
- [ ] Add the release tooling: `.svu.yml`, a `bump` target that refuses a version
  below v0.8.0, GoReleaser, and an entry in `frostyard/homebrew-tap` with
  chezmoi as a dependency ([ADR-0024](../adr/0024-install-mise-separately.md) drops the original mise dependency).
  Make the repository public and turn on private vulnerability reporting. Built
  ([ADR-0018](../adr/0018-release-the-command-from-v0-8-0-as-a-cask.md);
  [design](../design/overview.md#releases)): `.svu.yml`; `make bump`, which
  tags v0.8.0 first and refuses a lower version; `.goreleaser.yaml` with
  the cask dependency; the release workflow; and a workflow
  that checks the release configuration. Checked on 2027-01-01 (UTC): that
  workflow passed `goreleaser check` and built a snapshot with both
  archives and the cask, in the run of pull request 15 at `c53b1bc`; no tag
  was made in that run. `mise.toml` has pinned svu 3.4.1
  since 2026-12-31, so `make svu-version-check` passes. The maintainer
  pushes release tags; the tag workflow opens a pull request into the tap.
  Not built: the rolling `dev` prerelease and release notes from
  `changelog.d/`.
- [ ] Move the owner's machine over: a new dotfiles repo, the table below, one
  installer for each of the 10 tools that Homebrew and mise both hold, and a
  choice for each of the 25 Homebrew tools that the old repo does not list.
  `lodge status` now lists both kinds, and `lodge add <tool>` keeps one. On
  2026-12-31, against a setup of `bat`, `zoxide` and `node`, it listed 33
  formulae and 8 mise tools, with 7 names in both lists, and 2 mise tools
  that Lodge does not take yet
  ([design](../design/overview.md#what-the-prototypes-showed)). Later that
  day, against the owner's setup of 7 catalog tools, `lodge status` at
  `49591c7` listed 29 formulae and 5 mise tools, with 4 names in both lists;
  5 tools of the setup with a second copy in mise's own config; the same 2
  mise tools that Lodge does not take; 2 files that the newer Lodge writes
  differently; and 1 change in the setup repo that is not committed, which
  stops every change of Lodge's until the owner commits or reverts it.
  By the end of that day the computer was moved
  ([design](../design/overview.md#what-the-prototypes-showed)): the setup
  has 24 tools and 3 files of the owner's, mise's 8 leftover copies are
  uninstalled, the shortcuts of the table below are in `~/.bashrc`, and
  `lodge status` says that the computer matches the setup. Left: the new
  dotfiles repo at a Git host and the first `lodge sync --to`, which wait
  for the owner's choice of address.
- [x] Take Snow Manager's shell line out of `~/.bashrc` in a new setup,
  so that nothing loads twice
  ([spec](../specs/setup-repo.md#rules), rule 2). The owner reported on
  2026-12-31 that `lodge setup` left it.
- [x] Say in `lodge status` when an installer does not hold a tool of the
  setup, and install it again with `lodge apply`
  ([ADR-0019](../adr/0019-ask-the-installers-whether-they-hold-the-setups-tools.md);
  [spec](../specs/setup-repo.md#rules), rules 70 and 71). The owner
  reported on 2026-12-31 that `lodge status` said "matches" after Homebrew
  lost a tool. Checked with stand-ins; not with a real uninstall.
- [ ] Say in `lodge status` when mise still holds a copy of a tool that the
  setup takes from Homebrew, after its line left mise's config. Where the
  shims come before Homebrew on the `PATH`, that copy is the one that
  starts. On the owner's computer 8 such copies stayed, and `lodge status`
  listed none.
- **Done when:** the owner's machine is moved over and `lodge status` comes
  back clean.

The owner's old dotfiles (`bketelsen/dotfiles`, read at commit `1e745f4` on
2026-12-31) are a reference, not the goal:

| Bring over | Leave behind |
| --- | --- |
| Git defaults, and the aliases still in use | The drift warning (`lodge status` replaces it) |
| `gh` as the Git login helper, and the global ignore file | Alias suggestions and the tool list at login |
| The Starship prompt, without its drift marker | `find` as `fd`: the options differ, so pasted commands break |
| `mkcd`, `extract`, `gcom`, and `..` style shortcuts | One-character aliases such as `c`, `d` and `1` |
| `rm -i`, `cp -i` and `mv -i`, if still wanted | The age key and Bitwarden setup: the repo has no encrypted files |
| | Zsh and macOS branches, and `.planning/` |

- [x] Give the command a short guide to the setup’s tools
  ([design](../design/overview.md#the-catalog),
  [command spec](../specs/lodge-command.md#the-guide-document),
  [ADR-0029](../adr/0029-guide-from-the-setup.md)).

## Phase 3 — The window (medium)

- Build the five pages of [the window](../design/overview.md#the-window) on
  frostui, starting with Home
  ([ADR-0020](../adr/0020-build-the-window-on-frostui-and-run-every-call-as-a-job.md);
  [window spec](../specs/lodge-window.md)).
- Package the window as a `.deb`, published like Snow Manager's
  ([ADR-0021](../adr/0021-package-the-window-alone-as-a-debian-package.md)).
- **State on 2027-01-01:** the program `lodge-window`, the shell and the
  five pages are built: Home starts or brings a setup,
  saves, applies and syncs; Tools installs, removes and keeps a tool;
  Shell and Git changes Git settings and the Bash key choice
  ([ADR-0030](../adr/0030-offer-a-choice-to-keep-bash-keys.md)) and checks
  the shell; Your files keeps a file and takes one out; History lists changes and offers undo
  when the newest can be undone. A release builds `frostyard-lodge-window`
  and attaches it to the GitHub release
  ([window package spec](../specs/lodge-window.md#the-package)). After
  attestation it asks `frostyard/apt-publisher` to publish the package
  ([ADR-0022](../adr/0022-request-apt-publication-for-the-window.md)).
- Home includes the Bash additions offer for existing setups
  ([window spec](../specs/lodge-window.md#rules), rule 41;
  [ADR-0028](../adr/0028-ask-before-loading-personal-bash-files.md)).
- **Done when:** everything in Phase 2 except the terminal guide can be done
  without a terminal, and the same choices made in the window and the command
  produce the same files.

## Phase 4 — Everyone else (medium)

- First run for someone with no repo: pick a starter setup, sign in to GitHub,
  done. The words "chezmoi" and "dotfiles" should not be needed.
- Link to Lodge from Snow Manager
  ([design: working with Snow Manager](../design/overview.md#working-with-snow-manager)),
  and write a docs site.
- **Done when:** someone on a fresh Snow install gets a working setup, and
  brings it to a second machine, without typing a `git` or `chezmoi` command.

## Phase 5 — Zsh and the macOS command (large)

**Planned, not built.** Start with Zsh on Linux, then bring the command to
macOS, where Zsh is the default. Whether to bring the window to macOS is
open. See the [vision](../design/vision.md#scope), the
[design overview](../design/overview.md#the-rules-that-keep-it-simple) and
[ADR-0026](../adr/0026-plan-zsh-and-the-macos-command.md).

### Zsh first

- Design how to add Zsh startup and generated files to new and existing
  setups without losing the person's lines or breaking Bash. The current
  [layout](../../lodge/render.go) loads only `shell.bash` from `~/.bashrc`;
  test migration and sync with older Lodge releases that rewrite generated
  files.
- Add Zsh versions of the [catalog's shell lines](../../lodge/catalog/),
  `mise activate` and the [`brew`/`mise` wrappers](../../lodge/files/installers.bash).
  Check that the wrappers still preserve the function from `mise activate`
  and pass through calls they don't stop.
- Extend [`lodge check`](../../lodge/check.go) and the Shell and Git page.
  Today the comparison reads two Bash sessions, including Readline bindings
  and Bash prompt hooks. Add Zsh keymaps and hooks, and shell-specific
  catalog keys. Exercise real Zsh startup, keys and prompt behavior in Linux
  test sessions without dropping the Bash checks.
- **Done when:** a new or existing setup loads its tools in Zsh on Linux,
  the wrappers and clash checks work in a real Zsh session, and an existing
  Bash setup still works.

### macOS command

- Make the command and [chezmoi install script](../../lodge/files/install.sh.tmpl)
  agree on finding Homebrew (`/opt/homebrew/bin` on Apple Silicon,
  `/usr/local/bin` on Intel). Today [command lookup](../../lodge/resolve.go)
  and the script look for `brew` on `PATH`. Check setup and apply with a
  login shell and a minimal `PATH`.
- Decide whether to support macOS's stock Bash 3.2 or require a newer Bash
  for Bash setups: the clash reader uses `BASH_ALIASES` and `bind -X`.
  Keep the systemd `environment.d` file Linux-specific, decide what to
  promise for apps launched outside the terminal on a Mac, and audit the
  catalog and starter for tools unavailable on a supported Mac. The
  [catalog](../../lodge/catalog.go) has no OS availability field and the
  renderer writes every selected Homebrew tool into one Brewfile.
- Add Darwin command archives to the [release builds](../../.goreleaser.yaml)
  and check the generated cask for the chosen architectures. In Linux CI,
  cross-build and test rendered files and installer lookup with stand-ins.
  Use native macOS runners or a Mac for Homebrew and cask installation, real
  startup and setup transfer. A Linux cross-build cannot verify those.
- **Done when:** on the supported Macs, a person installs the command, brings
  a setup from Linux, and can check and apply it in the default shell. Apply
  the same setup with chezmoi alone on a Mac without Lodge and verify the
  supported tools, shell lines and Git settings. The repo has a standalone
  install script today; that is not proof the whole setup works on macOS.

## Later / ideas

Fish. Differences between machines, such as work and home. SSH hosts.
tmux and Neovim settings. Fonts. Secrets. Taking over an existing chezmoi repo.

## Open questions

- **A new dotfiles repo, or replace `bketelsen/dotfiles`?** Suggested: a new
  one, and archive the old one. The owner decides, by Phase 2.
- **Is the dotfiles repo public or private?** Suggested: private; it can be
  opened later. The owner decides, by Phase 2.
- **Is the starter set right?** Try it during Phase 2, then cut. The owner
  decides, by the end of Phase 2.
- **Are the command and the window one install or two?** Suggested: two,
  because the window needs GTK and the command does not. The owner decides,
  by Phase 3.
- **Which shell and startup files does Lodge manage?** Decide how a person
  selects or detects a shell, whether one setup loads in both shells, and
  which login files, custom Zsh startup directories and keymaps to support.
  Decide how an existing setup moves forward, and whether older Lodge versions
  can keep sharing it or must be upgraded first.
- **Which Macs and shells do we support?** Decide the minimum macOS version,
  whether to ship for Intel as well as Apple Silicon, whether Bash 3.2 is
  supported, and whether Lodge finds Homebrew outside `PATH` or documents a
  required setup step.
- **What varies by platform?** Decide what to do when a chosen or starter
  tool is unavailable (skip and report, refuse, or offer a substitute), and
  whether to support mise tools in apps launched outside a terminal on macOS.
- **What is required for a Mac release?** Decide whether to sign and notarize
  the command for macOS, how CI gets the real shell tools, which macOS runners
  or Macs are available, and who checks setup transfer (including chezmoi
  alone) and the cask before release.
- **Does the window come to macOS?** If so, decide separately what to do about
  the UI stack and packaging. It is not required for Phase 5.

## References

- Implements: [design overview](../design/overview.md),
  [product vision](../design/vision.md)
- Decisions: [ADR-0004](../adr/0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
  [ADR-0005](../adr/0005-install-with-homebrew-first-and-mise-for-languages.md),
  [ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md),
  [ADR-0007](../adr/0007-give-desktop-apps-mises-tools-through-environment-d.md),
  [ADR-0020](../adr/0020-build-the-window-on-frostui-and-run-every-call-as-a-job.md)
- Contracts: [setup repo spec](../specs/setup-repo.md),
  [window spec](../specs/lodge-window.md)
