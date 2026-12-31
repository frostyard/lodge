# 0011 — Keep an installed tool with the installer that holds it, and only report the rest

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

- A computer that gets its first Lodge setup has tools already. The
  [design](../design/overview.md#which-installer) says that `lodge add`
  keeps something that is already here, and that Lodge lists the tools of
  `~/.config/mise/config.toml` as "not in your setup".
- [ADR-0005](0005-install-with-homebrew-first-and-mise-for-languages.md)
  orders the installers for a tool that Lodge installs.
  [ADR-0009](0009-ask-the-installers-about-a-tool-outside-the-catalog.md)
  applies that order to a name outside the catalog. Neither says what
  happens to a tool that one installer holds already.
- `lodge remove` does not uninstall a tool: it prints the command that does
  ([command spec](../specs/lodge-command.md#subcommands)).
- Observed on 2026-12-31, on the owner's machine, with Homebrew 7.0.25 and
  mise 2026.12.22, 1 run each unless a count is given:
  - `brew list --formula --installed-on-request --full-name -1` printed 35
    formulae in 0.5 seconds and exited 0. `brew list --formula -1` printed
    136, so 101 were not installed on request. `brew leaves
    --installed-on-request` printed 34: it left out `shellcheck`, which
    `brew info` reports as installed on request. Its help says that it
    lists formulae "that are not dependencies of another installed formula".
  - None of the 35 names had a `/`, so the full name of a formula from a tap
    was not observed. `brew list --help` says that `--full-name` prints
    "formulae with fully-qualified names".
  - `brew info --json=v2 --formula <name>` printed an `installed` list with
    1 entry for an installed formula, and an empty list for `cowsay`, which
    is not installed.
  - `~/.config/mise/config.toml` asked for 12 tools. 2 had a name with a
    backend: `aqua:openai/codex` and `github:github/copilot-cli`. 8 of the
    12 names were also among Homebrew's 35.
  - In a throwaway home, with `MISE_OFFLINE=1`: `config.toml` asked for
    `node = "22.1.0"` and Lodge's `conf.d/lodge.toml` for `node = "lts"`.
    `mise ls --json` reported `node` at `22.1.0`, from `config.toml`.
  - In the same home, `mise unuse -g node` took `node` out of both files,
    and `mise unuse -g usage` took `usage` out of `conf.d/lodge.toml`, the
    only file that had it. `mise unuse --path <config.toml> node` changed
    that file only.
  - In an empty throwaway home with the two files, `mise ls --json` created
    `~/.local/state/mise/`, with 2 files under `tracked-configs/`.
  - mise accepted `node = ["20", "22"]` and a `[tools.python]` table with a
    `version` key, and listed each version.
  - `lodge status` in a throwaway home took 0.61 seconds with the real
    Homebrew on the `PATH` and 0.05 seconds without it, on the second run of
    each. It left all 994 files and folders of that home with the same
    permissions, sizes and times.

## Decision

1. **What is here.** Lodge reads 2 lists: the formulae that Homebrew
   installed on request (`brew list --formula --installed-on-request
   --full-name -1`), and the `[tools]` table of
   `~/.config/mise/config.toml`. It reads that file itself and runs no mise
   command for it.
2. **`lodge status` reports, and that is all.** It lists each entry of the 2
   lists that the setup does not have, and each copy of a tool of the setup
   that the setup does not install: the copy of the other installer, and an
   entry in mise's own config for a tool that the setup takes from mise.
   Neither list makes the status unclean.
3. **`lodge add <tool>` keeps the tool where it is.** The installer that
   holds the tool keeps it: Homebrew when the formula is installed, mise when
   its own config asks for the tool, at the version that config asks for.
   When both hold it, ADR-0005's order decides, and `--with` chooses between
   the two. Lodge refuses a tool that neither holds, and installs nothing
   new.
4. **Lodge changes neither Homebrew's formulae nor mise's own config.** It
   names the copy that the setup does not use, and says what removes it:
   `brew uninstall`, or deleting the tool's line in
   `~/.config/mise/config.toml`.

## Consequences

- `lodge status` asks Homebrew one question, which took 0.5 seconds here. A
  question that fails, and a `config.toml` that is not TOML, make `status`
  fail: Lodge does not show an empty list for an answer it did not get.
- A computer may have tools of its own for good. `lodge status` lists them
  each time, under a heading that does not say the computer differs.
- A tool is matched by the name its installer knows it by. A tool with one
  name in Homebrew and another in mise is not matched, and shows as 2 tools.
- A tool that both installers hold and that the setup does not have is
  listed twice, once for each.
- After `lodge add` of a tool from mise, mise's own config still asks for
  it, and mise follows that file before Lodge's. `lodge status` lists that
  copy until the person deletes the line.
- `lodge add` takes a formula that Homebrew installed as a dependency, and
  `lodge status` does not list such a formula.
- A catalog tool that is kept gets the catalog's settings, such as its
  shell lines, as with `lodge install`.
- Lodge reads no other mise file: not `config.local.toml`, not
  `~/.tool-versions`, not another file in `conf.d/`.
- `lodge install` does not look for a copy that is here. It can install a
  second one, which `lodge status` then lists.
- An entry of mise's config that is a list of versions, or a table without
  a `version`, is listed without a version, and `lodge add` refuses it.
- Lodge still takes no formula of another tap, no cask and no mise tool
  that is named by its backend (ADR-0009). `lodge status` lists those apart.
- `TestStatusListsTheToolsThatAreNotInTheSetup`,
  `TestStatusHasNoInventoryWithoutInstallers`,
  `TestStatusFailsWhenTheInventoryCannotBeRead`,
  `TestAddToolKeepsAToolWithTheInstallerThatHoldsIt`,
  `TestAddToolRefusesWhatItCannotKeep`, `TestAddToolInstallsNothingNew`,
  `TestADryRunOfAToolKeptChangesNothing` and
  `TestAKeptToolReachesTheSecondComputer` in `lodge/inventory_test.go` check
  the rules with stand-ins for both installers;
  `TestAPersonKeepsAToolThatIsAlreadyHere` in `tests/e2e` checks them for
  the command.

## Alternatives considered

- **Ask mise for its tools (`mise ls --global --json`).** Rejected: the
  answer mixes Lodge's own `conf.d/lodge.toml` with the person's file, and
  the command wrote mise's state in a home that had none. `lodge status`
  changes nothing.
- **`brew leaves --installed-on-request`.** Rejected: it left out a formula
  that the person asked for, because another formula depends on it.
- **Count a tool outside the setup as a difference.** Rejected: a computer
  with one tool of its own would never match its setup.
- **Let `lodge add` follow ADR-0005's order for every tool.** Rejected: for a
  tool that only mise holds and that Homebrew also has, Lodge would install
  a second copy. That is `lodge install`, not keeping.
- **Remove the other copy, or the line in mise's config, for the person.**
  Rejected: Lodge does not uninstall (`lodge remove`), the file is the
  person's, and `mise unuse -g` also changed Lodge's own file.
- **Print `mise unuse --path ~/.config/mise/config.toml <tool>` as the next
  step.** Rejected for now: whether it removes the installed version that
  Lodge's file still needs was not checked. Deleting the line changes the
  file and nothing else.

## References

- Builds on: [ADR-0005](0005-install-with-homebrew-first-and-mise-for-languages.md),
  [ADR-0009](0009-ask-the-installers-about-a-tool-outside-the-catalog.md)
- Shapes: [setup repo spec](../specs/setup-repo.md#rules), rules 34 to 36;
  [command spec](../specs/lodge-command.md), rules 11 and 12;
  [design overview](../design/overview.md#which-installer)
- Plan: [roadmap, Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
