# Spec: The Lodge window

This contract governs `lodge-window`: its options, the environment it gives
the engine, its pages and the call that each action makes. A person
consumes it. Each action is one call of the Go package
`github.com/frostyard/lodge/lodge`
([ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md),
[ADR-0020](../adr/0020-build-the-window-on-frostui-and-run-every-call-as-a-job.md));
the [setup repo spec](setup-repo.md) says what each call does.

The wording and the layout of a page are not part of the contract. The
calls are.

**State on 2027-01-01:** the program, the shell and the Home page are
built. Home shows what `Status` returns and changes nothing. The other
pages and every action that changes a setup are
[not built yet](#not-covered-yet).

## Interface

### The program

| Option | Meaning |
| --- | --- |
| `-d`, `--dry-run` | The engine only checks and reports (`lodge.Options.DryRun`). The status bar says `Dry run` |
| `-v`, `--version` | Print the version and exit. No window opens |
| `-h`, `--help` | Print the options and exit. No window opens |

An option that the program does not know ends it with status 2, before a
window opens. The app ID is `org.frostyard.Lodge`, and the window's title
is `Lodge`.

### The window

The window is frostui's command-center shell: a top bar with the command
palette, a rail with the pages, the page, the console and a status bar.

| Part | What it shows |
| --- | --- |
| Rail | The pages. Home's badge counts the differences |
| Console | What the install script prints while it runs, and each job's start and end |
| Status bar | The running job, or how this computer compares with the setup; at its end, `Dry run` and the setup repo's folder |

| Action | Key | What it does |
| --- | --- | --- |
| Look again | Ctrl+R | Asks the engine about this computer again (rule 2) |
| Command palette | Ctrl+K | Lists the actions and the pages |
| Console | Ctrl+J | Opens and closes the console |
| Go to a page | Alt+1 and up | Shows that page |

### The pages

| Page | State | Calls | What is there |
| --- | --- | --- | --- |
| Home | built, read-only | `HasSetup`, `Status` | How this computer compares with the setup: each list of `Status` that has an entry, with its entries |

Home shows one card for each of these lists of `Status`, in this order,
when the list has an entry. The lists of the first group count as
differences, as for `Status.Clean`.

| Group | Lists |
| --- | --- |
| Differences | `Unsaved`, `Missing`, `Edited`, `Existing`, `Pending`, `NotInstalled`, `NotLoaded`, `Uncommitted`, `Outdated` |
| Also on this computer | `Unsent`, `Copies`, `NotInSetup` (the tools that `AddTool` takes, then the others) |

## Rules

Each rule names the test that checks it. The tests in `internal/window`
draw the window without a display (`ui.NewTester`) for a temporary home
directory, with the real engine, the pinned chezmoi and stand-ins for
Homebrew and mise.

1. **The window starts no program of its own.** Its packages call the
   package `lodge` through `window.Engine` and import no `os/exec`
   (`TestTheWindowRunsNoProgramItself` in `internal/repocheck`).
2. **Every call of the engine is a job of one queue**, and the pages draw
   from what the last job that asked returned. A request to look again
   while one waits adds no job (`TestLookingTwiceQueuesOneJob`).
3. **Looking changes nothing.** The window asks `HasSetup`, and `Status`
   on a computer with a setup. On a computer without one it says so
   (`TestHomeSaysThatThereIsNoSetup`, which compares the home before and
   after).
4. **Home shows a setup that matches as one**: the counts of the tools and
   of the person's files, and no difference
   (`TestHomeShowsASetupThatMatches`).
5. **Home names each difference** with its files or tools, and Home's
   badge and the status bar count them (`TestHomeListsEachDifference`).
6. **A read that failed shows the engine's error**, and the console opens
   (`TestHomeSaysWhyItCouldNotRead`).
7. **The engine's programs find Homebrew.** The window puts Homebrew's
   `bin` and `sbin` first on the `PATH` of the engine's environment, and
   `~/.local/bin` last, each when the folder exists and `PATH` does not
   hold it. Homebrew counts where `/home/linuxbrew/.linuxbrew` or
   `~/.linuxbrew` has `bin/brew`
   (`TestEnvironmentPutsHomebrewOnThePath`).
8. **A dry run says so** in the status bar (`TestADryRunSaysSo`).
9. **The program builds without CGO, as MyGo's production build**, and
   its options open no window
   (`TestTheWindowBuildsWithoutCGOAndPrintsItsHelp`,
   `TestTheWindowPrintsTheBuildVersion` and
   `TestTheWindowRefusesAnOptionItDoesNotKnow` in `tests/e2e`;
   `TestMakeBuildsTheWindowAsTheReleaseDoes` in `internal/repocheck`).
10. **No test works on the real home directory.** A test of
    `internal/window` gets its window from `newPerson`, and none calls
    `Run` or `NewEngine` (`TestWindowTestsNeverOpenTheRealHome` in
    `internal/repocheck`). A run of the program in `tests/e2e` sets `HOME`
    to a temporary directory
    (`TestCommandTestsSetTheirEnvironment`).

## Not covered yet

- Every action that changes a setup: apply, save, sync, setup, install,
  remove, keep, the Git settings and undo. Home names the command that
  does each.
- The pages Tools, Shell and Git, Your files and History of the
  [design](../design/overview.md#the-window).
- A computer without a setup: the window says that there is none, and
  starts none.
- A desktop entry, an icon in the desktop's theme and a package.
- The window does not show the commands that the engine runs, only the
  install script's output.
- Not checked: the window in a Wayland session, a start from the
  desktop's launcher, and linux arm64 at run time. No test starts the
  program with a display; ADR-0020 records one run under Xvfb by hand.

## References

- Rationale: [ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md),
  [ADR-0020](../adr/0020-build-the-window-on-frostui-and-run-every-call-as-a-job.md),
  [ADR-0019](../adr/0019-ask-the-installers-whether-they-hold-the-setups-tools.md)
- Contract of the calls: [setup repo spec](setup-repo.md)
- The command that makes the same calls: [command spec](lodge-command.md)
- Context: [design overview](../design/overview.md#the-window)
- Plan: [roadmap, Phase 3](../plans/roadmap.md#phase-3--the-window-medium)
