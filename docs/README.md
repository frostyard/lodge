# Documentation

Docs are split by the question they answer:

| Directory | Question | Contents |
| --- | --- | --- |
| [adr/](adr/) | **Why** did we choose this? | Architecture Decision Records — immutable once accepted; superseded, never edited |
| [design/](design/) | **How** does it fit together? | Living documents describing the current architecture |
| [specs/](specs/) | **What exactly** is the contract? | Precise, testable interface definitions |
| [plans/](plans/) | **When/in what order** do we build? | Roadmaps and phase plans; updated as work lands |

## Index

### Decisions (ADRs)

- [0001 — Record architecture decisions](adr/0001-record-architecture-decisions.md)
- [0002 — Agent-portable instruction surface](adr/0002-agent-portable-instruction-surface.md)
- [0003 — Verify gate, risk paths and corrections](adr/0003-verify-gate-risk-paths-and-corrections.md)
- [0004 — Keep the setup in one fixed chezmoi layout](adr/0004-keep-the-setup-in-one-fixed-chezmoi-layout.md)
- [0005 — Install everyday tools with Homebrew and languages with mise](adr/0005-install-with-homebrew-first-and-mise-for-languages.md)
- [0006 — Write Lodge in Go, with one package behind the command and the window](adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md)
- [0007 — Give desktop apps mise's tools through environment.d](adr/0007-give-desktop-apps-mises-tools-through-environment-d.md)
- [0008 — Refuse chezmoi settings that make chezmoi and Lodge disagree](adr/0008-refuse-chezmoi-settings-that-make-chezmoi-and-lodge-disagree.md)
- [0009 — Ask the installers about a tool outside the catalog, and keep the answer](adr/0009-ask-the-installers-about-a-tool-outside-the-catalog.md)
- [0010 — Keep secrets out of the setup repo: refuse by name, scan the content, let the person skip the scan](adr/0010-keep-secrets-out-of-the-setup-repo.md)
- [0011 — Keep an installed tool with the installer that holds it, and only report the rest](adr/0011-keep-an-installed-tool-with-the-installer-that-holds-it.md)
- [0012 — Sync through the setup's Git repo, and put two computers' changes together from the choices](adr/0012-sync-through-the-setups-git-repo.md)
- [0013 — Compare two real shells to find clashes, and state each tool's keys in the catalog](adr/0013-compare-two-real-shells-to-find-clashes.md)
- [0014 — Write Git settings from two switches and the catalog, and make a tool's settings do nothing without the tool](adr/0014-write-git-settings-from-two-switches-and-the-catalog.md)
- [0015 — Start a setup from a starter, ship a tool's settings file in Lodge's folder, and write Lodge's files again after a new release](adr/0015-start-from-a-starter-and-ship-a-tools-settings-file.md)
- [0016 — Stop `brew install` and `mise use -g` in the shell for a tool that Lodge installs with the other installer](adr/0016-stop-the-other-installer-in-the-shell.md)
- [0017 — Leave the terminal's prompt marks as a new account has them](adr/0017-leave-the-terminals-prompt-marks-as-a-new-account-has-them.md)
- [0018 — Release the command from v0.8.0, as a cask in the Homebrew tap](adr/0018-release-the-command-from-v0-8-0-as-a-cask.md)
- [0019 — Ask the installers whether they hold the setup's tools, and install a lost tool with apply](adr/0019-ask-the-installers-whether-they-hold-the-setups-tools.md)
- [0020 — Build the window in one package on frostui, and run every call of the engine as a job](adr/0020-build-the-window-on-frostui-and-run-every-call-as-a-job.md)
- [0021 — Package the window alone, as a Debian package that a release builds](adr/0021-package-the-window-alone-as-a-debian-package.md)
- [0022 — Request APT publication for the window](adr/0022-request-apt-publication-for-the-window.md)
- [0023 — Check folder types before applying a setup](adr/0023-check-folder-types-before-applying-a-setup.md)
- [0024 — Install mise separately from the Lodge cask](adr/0024-install-mise-separately.md)
- [0025 — Scan unsent setup history before pushing](adr/0025-scan-unsent-setup-history.md)
- [0026 — Plan Zsh and the macOS command](adr/0026-plan-zsh-and-the-macos-command.md)
- [0027 — Seed personal Bash files with the starter](adr/0027-seed-personal-bash-files-with-the-starter.md)
- [0028 — Ask before loading personal Bash files](adr/0028-ask-before-loading-personal-bash-files.md)
- [0029 — Guide from the setup](adr/0029-guide-from-the-setup.md)
- [0030 — Offer a choice to keep Bash keys](adr/0030-offer-a-choice-to-keep-bash-keys.md)

### Org-wide decisions

- [Org-wide decisions (frostyard/core ADRs)](org-adrs.md)

### Guides

- [After you create a repository from this template](new-repository.md) — the
  admin steps; the [roadmap](plans/roadmap.md) records which are done here
- [Stopping with Lodge](stopping-with-lodge.md) — disconnect Lodge from your shell and Git without losing your edits

### Design

- [Product vision](design/vision.md) — intended users, experience and scope
- [Lodge overview](design/overview.md) — the entry point: architecture, the
  repo layout, installers, clash checks and what the prototypes showed
- [Agent-ready repository](design/agent-ready-repository.md) — the structure
  that comes from the template

### Specs

- [The setup repo and the engine](specs/setup-repo.md) — `.lodge.toml`, the
  repo layout, the generated files, what each call does, and the test for
  each rule
- [The lodge command](specs/lodge-command.md) — the subcommands, their
  flags, the exit status and the JSON documents of `--json`
- [The Lodge window](specs/lodge-window.md) — the program's options, the
  pages, the call that each action makes, and the test for each rule

### Plans

- [Roadmap](plans/roadmap.md) — Phases 0 to 5, each with a "Done when"

## Conventions

- **New docs start from their category's `TEMPLATE.md`** (in each directory).
- New decision → new ADR with the next number; if it reverses an old one, mark
  the old one `Superseded by NNNN` rather than editing it.
- Design docs are updated in place to always reflect reality.
- Specs change only alongside the code that implements them.
- Cross-links between categories are mandatory in both directions — see the
  documentation rules in [AGENTS.md](../AGENTS.md) (CLAUDE.md/GEMINI.md are
  symlinks to it, ADR-0002).
- Adding a doc means adding it to the index above.
