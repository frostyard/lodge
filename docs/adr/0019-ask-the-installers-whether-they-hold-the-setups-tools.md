# 0019 — Ask the installers whether they hold the setup's tools, and install a lost tool with apply

- **Status:** Accepted; the lookup and reporting of missing mise are superseded by [ADR-0024](0024-install-mise-separately.md)
- **Date:** 2027-01-01

## Context

- Reported by the owner on 2026-12-31: `lodge status` says that the computer
  matches the setup when Homebrew no longer has a tool of the setup.
- Read at `0dec548`: the install script is a chezmoi `run_onchange` script.
  Its text holds a digest of the Brewfile and of mise's list, so chezmoi
  runs it when one of the two lists changed
  ([ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md)). `Status`
  compares files and asks chezmoi whether the script would run. It asked no
  installer about a tool of the setup:
  [ADR-0011](0011-keep-an-installed-tool-with-the-installer-that-holds-it.md)
  covers the tools outside the setup and the second copies.
- Observed on 2026-12-31 and 2027-01-01 (the owner's machine, local clock),
  with Homebrew 7.0.25, mise 2026.12.23 and chezmoi 2.75.1, 1 run each:
  - In a throwaway home with a stand-in for Homebrew that remembers what it
    installed, and the `lodge` built from `dfe4662`: after the stand-in lost
    `bat`, `lodge status` printed "This computer matches your setup.", and
    `lodge apply` made 0 calls to Homebrew.
  - `brew list --formula --full-name -1` printed 134 formulae in 0.27
    seconds. With `--installed-on-request` it printed 34 in 0.56 seconds.
    With `--installed-on-request --installed-as-dependency` it failed:
    "Calling the `--installed-as-dependency` switch is disabled."
  - In a throwaway home whose `conf.d/lodge.toml` asked for `node = "lts"`,
    `deno = "latest"` and `usage = "2.0.0"`, none installed:
    `mise ls --current --json` took 5.0 seconds and wrote `~/.cache/mise`.
    With `MISE_OFFLINE=1` it took 0.02 seconds, listed `node` and `usage`
    with `"installed": false`, and left `deno` out, with a warning that it
    found no versions.
  - On the owner's home, `mise ls --current --json` listed `go`, which
    `conf.d/lodge.toml` asks for at `latest`, with `"installed": true`.
  - In a throwaway home without a record of mise's, with `MISE_OFFLINE=1`:
    the first `mise ls --current --json` created `~/.local/state/mise/`,
    with 4 entries under it. The second changed none of the home's 12
    entries.
  - In a throwaway home with a setup, `chezmoi state dump` showed the key
    `<home>/.chezmoiscripts/lodge-install.sh` in the bucket `entryState`,
    with the type `script`. After `chezmoi state delete --bucket=entryState
    --key=<that key>`, `chezmoi status --include=scripts` printed the
    script, and `lodge apply` called Homebrew once more.

## Decision

1. **`Status` asks the installers what they hold.** It asks Homebrew for
   every formula (`brew list --formula --full-name -1`) when the setup takes
   a tool from Homebrew, and it asks mise (`mise ls --current --json`, with
   `MISE_OFFLINE=1`, in the home directory) when the setup takes a tool
   from mise.
2. **A tool is installed when its installer says so.** For Homebrew: its
   list has the formula. For mise: its answer has the tool with
   `"installed": true`. An installer that is not on the `PATH` holds
   nothing.
3. **A tool of the setup that is not installed is a difference.** `Status`
   lists it in `NotInstalled`, and the status is not clean.
4. **A call that applies installs it again.** When a tool is not
   installed, the apply takes the install script out of chezmoi's record
   (`chezmoi state delete --bucket=entryState` with the script's key), so
   that chezmoi runs the script. Then it asks the installers again, and its
   result lists the tools that are still not installed. That is not an
   error.
5. **An answer that Lodge did not get is an error**, in `Status` and in a
   call that applies, as in ADR-0011.

## Consequences

- `lodge status` asks Homebrew a second question and mise a first one. On
  the owner's home, with 22 tools from Homebrew and 2 from mise, the
  `lodge status` of this change took 0.78 seconds and listed no tool as not
  installed (1 run, 2027-01-01).
- ADR-0011 stays for the tools outside the setup: Lodge still reads mise's
  own config itself for that list. ADR-0011 rejected a question to mise
  because the answer mixes two files, which does not matter here, and
  because mise wrote its record in a home that had none. That still
  happens, once: in a home whose setup takes a tool from mise and where
  mise never ran.
- Every call that applies asks the installers once, and once more after
  the script when a tool was not installed.
- A tool that a person uninstalled on purpose comes back with the next
  call that applies. `lodge remove` takes it out of the setup.
- A formula that Homebrew installed for another formula counts as
  installed: `brew bundle` installs nothing for it.
- mise answers for the request that it follows. When mise's own config
  asks for the tool too, the answer is about that request, and not about
  the version that the setup asks for.
- On a computer without the installer, or with the installer off the
  `PATH` of the `lodge` process, each of its tools is not installed. Every
  apply then runs the script, which skips those tools and says so.
  `Status` does not say that the installer itself is missing. The window
  needs both installers on its `PATH`.
- Lodge now changes chezmoi's record by a key. If another chezmoi writes
  the record in another form, Lodge finds no key, the script does not run,
  and the apply lists the tools as still not installed.
- A tool is matched by the name its installer knows it by, as in ADR-0011.
- The stand-ins for Homebrew and mise in `internal/testhome` now remember
  what they installed, so that a test can take a tool away.
- `TestStatusListsAToolThatItsInstallerLost`,
  `TestAFormulaInstalledForAnotherCountsAsInstalled`,
  `TestStatusAsksOnlyTheInstallersOfTheSetup`,
  `TestAnInstallerThatCannotAnswerStopsStatus`,
  `TestAnAnswerOfMisesThatIsNotJSONStopsStatus`,
  `TestAToolIsInstalledOnlyWhenItsOwnInstallerHoldsIt`,
  `TestApplySaysWhatIsStillNotInstalled`,
  `TestForgettingTheScriptKeepsTheRecordOfTheFiles` and
  `TestAChangeInstallsWhatWasLostToo` in `lodge/notinstalled_test.go` check
  the rules with the stand-ins; `TestAPersonUninstallsAToolOfTheirSetup` in
  `tests/e2e` checks them for the command.
- Not checked: the real `brew bundle` and the real `mise install` after a
  real uninstall; a formula of a tap; a mise tool named by its backend; and
  a chezmoi other than 2.75.1.

## Alternatives considered

- **Report the tool and print the installer's command.** Rejected:
  `lodge apply` is the command that brings a computer in line with its
  setup, and the window needs one action for it.
- **Run `brew bundle` and `mise install` from the engine.** Rejected: the
  install script would no longer be the one place that installs.
- **Delete the whole bucket (`chezmoi state delete-bucket`).** Rejected: it
  holds chezmoi's record of every file, which Lodge reads to tell a
  person's edit from a file that chezmoi never wrote.
- **Put what is installed into the script's text, so that chezmoi sees a
  change.** Rejected: the template would then run an installer in every
  chezmoi call.
- **Use the list of the formulae that someone asked for.** Rejected: a
  formula that is here as a dependency would count as lost, and
  `brew bundle` would install nothing for it.
- **One question to Homebrew with both switches.** Rejected: Homebrew
  refused the second switch.
- **Read mise's folder of installed tools.** Rejected: it does not say
  whether the version that the setup asks for is there.
- **Ask mise without `MISE_OFFLINE`.** Rejected: the question took 5
  seconds and used the network.

## References

- Builds on: [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
  [ADR-0005](0005-install-with-homebrew-first-and-mise-for-languages.md),
  [ADR-0011](0011-keep-an-installed-tool-with-the-installer-that-holds-it.md)
- Shapes: [setup repo spec](../specs/setup-repo.md#rules), rules 70 and 71;
  [command spec](../specs/lodge-command.md), rule 19;
  [design overview](../design/overview.md#changing-files-safely)
- Plan: [roadmap, Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
