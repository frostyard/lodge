# 0009 — Ask the installers about a tool outside the catalog, and keep the answer

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

- [ADR-0005](0005-install-with-homebrew-first-and-mise-for-languages.md)
  orders the installers: the person's choice, the catalog, mise for a
  language, Homebrew if it has the tool, mise for anything else. It says
  that the catalog has to say which names are languages. That covers the
  names in the catalog.
- A person can install a tool that the catalog does not have
  ([design](../design/overview.md#the-catalog)). For such a name, Lodge has
  no entry that says whether it is a language, or which installer has it.
- The generated files follow from `.lodge.toml` and the catalog only
  ([ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md)), so two
  computers with one setup get the same files.
- Observed on 2026-12-31, on the owner's machine, 1 run each:
  - mise 2026.12.22: `mise registry <name>` printed the tool's backends in
    order, such as `core:node` and `aqua:sharkdp/bat cargo:bat`, in 0.01
    seconds. For an unknown name it exited 1 with
    `tool not found in registry`. `mise registry` listed 1,108 lines, and
    14 names had `core:` as the first backend: `bun`, `deno`, `dotnet`,
    `dotnet-core`, `elixir`, `erlang`, `go`, `java`, `node`, `python`,
    `ruby`, `rust`, `swift` and `zig`.
  - Homebrew 7.0.25: `brew info --json=v2 --formula <name>` printed the
    formula in 0.4 seconds. For an alias it printed the formula's own
    name: `rg` gave `ripgrep`, and `delta` gave `git-delta`. For an unknown
    name it exited 1 with `No available formula`.
- Homebrew has formulae named `go`, `node`, `rust` and `python@3.13`.

## Decision

For a name that the catalog does not have, Lodge asks the installers on
this computer when the tool is added, in ADR-0005's order:

1. The installer the person chose, and only that one.
2. mise, when `mise registry <name>` lists a first backend that starts
   with `core:`. That is what makes a name a language.
3. Homebrew, when `brew info --json=v2 --formula <name>` knows a formula.
4. mise, when its registry has the name.

Lodge keeps the tool under the formula's own name when Homebrew installs
it, and writes the answer into `[installer]` of `.lodge.toml`. A later
call, and every other computer, reads `[installer]` and asks nobody.

## Consequences

- Lodge holds no list of languages and no list of tools beyond its catalog.
- The answer is the one of the day the tool was added, from the versions
  of mise and Homebrew on that computer. A name that mise makes a core
  tool later stays with Homebrew until the person changes it with
  `--with`.
- Adding a tool outside the catalog needs the installer on that computer.
  With neither installer, Lodge refuses the name.
- A second computer needs neither a question nor the same versions: its
  files follow from `.lodge.toml`.
- A question to Homebrew adds 0.4 seconds for each name.
- `lodge install rg` puts `ripgrep` in the setup. Later commands take the
  kept name: `lodge remove rg` finds nothing.
- Lodge takes a formula of `homebrew/core` and a short name of mise's
  registry. It takes no formula of another tap, no cask, and no mise tool
  named by its backend.
- `TestInstallAsksTheInstallersForAToolOutsideTheCatalog`,
  `TestInstallRefusesAToolThatNoInstallerHas`, `TestOnlyMiseIsHere`,
  `TestAToolOutsideTheCatalogLivesInTheSetup` and
  `TestSetupTakesToolsOutsideTheCatalog` in `lodge/resolve_test.go` check
  the rule with stand-ins for both installers;
  `TestAToolOutsideTheCatalog` in `tests/e2e` checks it for the command.

## Alternatives considered

- **A list of languages inside Lodge.** Rejected: mise's own list is on
  the computer already, and a new core tool of mise would need a Lodge
  release.
- **Ask on every computer, and keep no answer.** Rejected: two computers
  with other versions, or with one installer missing, could pick
  different installers for one setup, and the generated files would
  differ (ADR-0004).
- **Keep the name the person typed.** Rejected: `rg` and `ripgrep` would be
  two tools of one setup.
- **Homebrew first for every name outside the catalog.** Rejected: Homebrew
  has formulae for languages, and ADR-0005 gives languages to mise.

## References

- Builds on: [ADR-0005](0005-install-with-homebrew-first-and-mise-for-languages.md),
  [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md)
- Shapes: [setup repo spec](../specs/setup-repo.md#rules), rules 23 and 24;
  [command spec](../specs/lodge-command.md);
  [design overview](../design/overview.md#which-installer)
- Plan: [roadmap, Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
