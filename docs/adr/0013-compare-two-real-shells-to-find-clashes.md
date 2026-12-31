# 0013 — Compare two real shells to find clashes, and state each tool's keys in the catalog

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

- The [design](../design/overview.md#clash-checks) names three clash checks:
  inside the catalog, with the terminal's own startup script, and with the
  person's files (`lodge check`).
- [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md) puts
  Lodge's line at the top of `~/.bashrc`, so a later line of the person's
  wins. A clash with the person's files is therefore expected, and the
  design calls it information, not an error.
- The catalog's shell lines call each tool's own setup command, such as
  `eval "$(fzf --bash)"`. What that sets up comes from the installed
  program, not from Lodge's files.
- The [catalog](../specs/setup-repo.md#the-catalog) orders the shell lines
  with `order`, and the design names a key `keys` that was not built.
- The ChairLift session reported on 2026-12-31 that its terminal switches
  lost the window title and the last exit status on Debian forky, where
  every Bash in a terminal loads the terminal's script (its ticket 1154).
- The window will call the same engine
  ([ADR-0006](0006-write-lodge-in-go-with-one-package-behind-command-and-window.md)),
  and it has no terminal.
- GitHub's runner for the `verify` job installs Node, golangci-lint and
  chezmoi with mise (`.github/workflows/ci.yml`, read at `5010973`). It
  installs none of the catalog's tools.
- Observed on 2026-12-31 on the owner's machine (Debian forky), in throwaway
  homes, with Bash 5.3.15, util-linux 2.42.4, the terminal script of
  `libvte-2.91-common` 0.84.3-2, and from Homebrew: Starship 1.28.1, fzf
  0.77.0, direnv 2.38.2, Atuin 18.30.1, zoxide 0.11.0:
  - `bash --noprofile --norc -i -c <script>` without a terminal ran `bind`
    and the tools' lines, and wrote two lines to standard error: `cannot set
    terminal process group` and `no job control in this shell`.
  - Alone, fzf's lines changed Ctrl+R, Ctrl+T and Alt+C in the `emacs`
    keymap, and Ctrl+Z and Alt+( for its own lines to press. Atuin's
    changed Ctrl+R, and three sequences that start with `\C-x\C-_`.
    Starship's, direnv's and zoxide's changed no key.
  - With the lines of all five in catalog order, the only things that two
    tools set were Ctrl+R in the `emacs` and `vi-insert` keymaps: fzf, then
    Atuin. In `vi-command`, Ctrl+R stayed fzf's and Atuin took `/`.
  - After `bind -x` on a key, a second `bind` or `bind -r` on that key took
    it out of the list of `bind -X`.
  - With `PROMPT_COMMAND` as an array, each element saw the exit status of
    the last command (7), also after an earlier element returned 5.
  - A line `PROMPT_COMMAND='echo hi'` after Lodge's lines replaced the first
    element only: Starship's and direnv's commands were gone, and zoxide's
    and Atuin's stayed.
  - Two Bash starts with the five tools, and the comparison, took 0.12
    seconds (1 run).
  - On a pseudo-terminal with `VTE_VERSION` set, a Bash that loaded the
    terminal's script and then Lodge's lines for the five tools sent 3
    window titles and the exit statuses 0, 7, 0 for `(exit 7)`, `true` and
    `exit`: the same as without Lodge. 15 runs of 15 in fresh homes gave
    that result, in 0.28 seconds each. The prompt marks (`OSC 133` A and B)
    came 6 times without Lodge and 0 times with it.

## Decision

1. **`Check` compares two real shells.** It starts Bash twice, interactive,
   without a terminal and without Bash's own reading of startup files. The
   first reads `/etc/bash.bashrc` and then the shell lines of each tool of
   the setup, in the order `shell.bash` has them. The second reads
   `/etc/bash.bashrc` and `~/.bashrc`, as the Bash of a terminal window
   does. Lodge reads from each its aliases, its functions, the keys of the
   `emacs`, `vi-insert` and `vi-command` keymaps, and the commands in
   `PROMPT_COMMAND`, `precmd_functions` and `preexec_functions`.
2. **A tool's thing** is one that differs, after Lodge's lines, from what
   the first shell had before them. It belongs to the tool whose lines gave
   it its last value.
3. **A clash is a report, not a failure.** `Check` lists each thing of a
   tool that the person's shell has another way, and each prompt command of
   a tool that the person's shell does not have. `lodge check` exits 0 with
   them.
4. **A tool that is off is named once.** A tool whose lines add nothing to
   the first shell is listed as inactive. A tool of which the person's
   shell has nothing is listed as dropped, in place of a line for each
   thing.
5. **`Check` compares only what is applied.** It refuses when
   `~/.config/lodge/shell.bash` on this computer is not the file that the
   setup writes. When `~/.bashrc` does not hold Lodge's line, it says so
   and starts no shell.
6. **A shell gets 10 seconds, no terminal and its own session.** Lodge
   stops the shell and what it started when the time is over. A shell that
   ends before the last line of Lodge's script is an error.
7. **`Check` runs only when asked.** No other call starts a shell. A dry
   run starts none.
8. **The catalog states each tool's keys.** `keys` lists the keys that the
   tool's lines bind in Bash's default keymap, as a person reads them
   (`Ctrl+R`). `Check` reports them from the catalog. A key that two tools
   of the setup state belongs to the one that loads later.
9. **Tests with the real programs hold the catalog to Bash.** They load each
   tool's lines alone and compare the keys with `keys`; load all in order
   and fail on a thing that two tools set, except a key in the test's list
   of shared keys; and run a Bash on a pseudo-terminal with the terminal's
   script, to require the window title and the exit status. They skip on a
   computer without the programs, and fail there when
   `LODGE_TEST_REAL_TOOLS` is `require`.

## Consequences

- `lodge check` runs the person's startup files, and the tools' own setup
  commands, as opening a terminal does. What those write, they write.
- `Check` reads the files of a terminal window's Bash. It does not read
  what a login shell reads (`/etc/profile`, `~/.bash_profile`,
  `~/.profile`), and it finds `bash` on the `PATH`, not in the person's
  account.
- A startup file that ends the shell, hands it to another program or waits
  for input makes `Check` fail, with what the shell printed.
- Decision 8 states the `emacs` keymap only. A person who uses Bash's vi
  mode sees the vi keys in a clash, and not in the list of keys.
- Decision 9's tests do not run in GitHub's CI, because the runner has none
  of the five programs. They ran on the owner's machine. A change to a
  tool's `.bash` file, `keys` or `order` is checked only where someone runs
  them.
- A new release of a tool can change what its setup command binds. The
  tests show it on the next run with that release.
- Lodge does not put the prompt marks back after Starship. The decision is
  open in the [roadmap](../plans/roadmap.md).
- `lodge check` does not offer to turn a tool's thing off, which the design
  names.

## Alternatives considered

- **Read the person's files as text.** Rejected: an alias can come from a
  file that `~/.bashrc` loads, from a condition or from a program's output,
  and a key binding has several spellings.
- **One shell, with a snapshot before and after `~/.bashrc`.** Rejected:
  `~/.bashrc` itself loads Lodge's lines, so the shell cannot show what
  those lines set up without the person's.
- **Fail on a clash.** Rejected: ADR-0004 lets the person's line win on
  purpose.
- **Run the comparison in `lodge status`.** Rejected: `Status` writes
  nothing and starts no program of the person's, and a startup file can do
  both.
- **Write the keys only in the test.** Rejected: the command and the window
  show them to the person.
- **Install the five programs in CI now.** Not done: it needs downloads in
  each run, or new pins in `mise.toml`, and neither was asked for. The
  owner decides.
- **A pseudo-terminal from Go.** Rejected: it needs a direct dependency on
  `golang.org/x/sys` or cgo for one test. The test uses util-linux's
  `script`, and skips where it is missing.

## References

- [Spec: the setup repo and the engine](../specs/setup-repo.md), rules 45 to
  50
- [Spec: the lodge command](../specs/lodge-command.md), rule 15
- [Design: clash checks](../design/overview.md#clash-checks)
- [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
  [ADR-0006](0006-write-lodge-in-go-with-one-package-behind-command-and-window.md)
