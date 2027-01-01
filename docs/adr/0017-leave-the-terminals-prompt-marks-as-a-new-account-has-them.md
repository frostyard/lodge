# 0017 — Leave the terminal's prompt marks as a new account has them

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

- A terminal that is built on VTE loads a script in every interactive Bash.
  On Debian forky `/etc/bash.bashrc` loads `/etc/profile.d/vte-2.91.sh`
  (read on 2026-12-31, `libvte-2.91-common` 0.84.3-2). The script reports
  the window title and each command's exit status to the terminal. It also
  puts marks around the prompt (`OSC 133` `D`, `A` and `B`), by a change to
  `PS1`, and only when `PS1` holds no such mark yet.
- Spec rule 50 requires that the terminal gets the window title and the
  exit status with Lodge's lines as it does without them
  ([ADR-0013](0013-compare-two-real-shells-to-find-clashes.md)). It does
  not require the prompt marks. ADR-0013 left that decision open, and the
  roadmap carried it.
- Starship sets `PS1` at every prompt. With Lodge's lines for the catalog's
  tools, a Bash on a pseudo-terminal sent 0 prompt marks, and 6 with the
  terminal's script alone (`TestTerminalStillGetsItsTitleAndTheExitStatus`,
  observed on 2026-12-31 at `49591c7`, with Starship 1.28.1).
- At `49591c7` no shell lines of Lodge's name `PS0` to `PS4`: not a catalog
  tool's `.bash` file, and not Lodge's own lines (read with `grep`).
- Observed on 2026-12-31 on the owner's machine (Debian forky), in a scratch
  home with a copy of `/etc/skel/.bashrc`, on a pseudo-terminal of
  util-linux's `script` with `VTE_VERSION` set, for the commands `(exit 7)`,
  `true` and `exit`, 1 run each:

  | Bash read | Marks `A` and `B` | Marks `D` | Window titles | Exit statuses |
  | --- | --- | --- | --- | --- |
  | The terminal's script only | 6 | 3 | 3 | 0, 7, 0 |
  | `/etc/bash.bashrc` only | 6 | 3 | 3 | 0, 7, 0 |
  | `/etc/bash.bashrc`, then the stock `~/.bashrc` | 0 | 0 | 6 | 0, 7, 0 |

  The stock `~/.bashrc` assigns `PS1` (read: `/etc/skel/.bashrc`, lines 60,
  62 and 69), which drops the marks that the script put there.
- The design's record of the prototype runs says that three lines after
  Starship's put the marks back, with the right exit status ("What the
  prototypes showed", read at `49591c7`). That was not run again.

## Decision

1. **Lodge does not put the prompt marks back.** A setup with Starship
   sends none, as a new account on Debian forky sends none.
2. **No shell lines of Lodge's set a prompt variable.** The tool that draws
   the prompt sets it.
3. **Rule 50 gains one requirement:** with Lodge's lines, the terminal gets
   no fewer prompt marks than from a new account's Bash, which reads the
   terminal's script and then `/etc/skel/.bashrc`.

## Consequences

- A person who moves from a new account to Lodge loses no mark that they
  had.
- What a terminal does with the marks, such as a jump to the last prompt,
  does not work with Lodge's prompt, as it does not work in a new account.
- When Debian's `/etc/skel/.bashrc` or the terminal's script changes so
  that a new account keeps the marks, the test of rule 50 fails on a
  computer with the real programs, and this decision is due again.
- A person who had the marks from a `~/.bashrc` of their own that does not
  assign `PS1` loses them with Starship, with or without Lodge.
- A person who wants the marks adds lines of their own after Lodge's line
  in `~/.bashrc`; their lines win.

## Alternatives considered

- **Three lines after Starship's that wrap `PS1` at every prompt.** Not
  done: they would give a Lodge setup something that a stock account does
  not have, in lines that run at every prompt and depend on how Starship
  and the terminal's script each set `PS1`.
- **Marks in Starship's settings file.** Not done: the file is a prompt of
  plain modules with no custom module
  ([ADR-0015](0015-start-from-a-starter-and-ship-a-tools-settings-file.md)),
  and the marks would then follow the person's own settings file or not.
- **Require as many marks as the terminal's script alone sends.**
  Rejected: no account reads that script alone, and a new account's own
  file already drops the marks.

## References

- [Spec: the setup repo and the engine](../specs/setup-repo.md), rule 50
- [Design: clash checks](../design/overview.md#clash-checks)
- [Roadmap, Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
- [ADR-0013](0013-compare-two-real-shells-to-find-clashes.md),
  [ADR-0015](0015-start-from-a-starter-and-ship-a-tools-settings-file.md)
