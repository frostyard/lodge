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
built. Home shows what `Status` returns, starts a setup or brings one, and
has a button for each difference that a call brings in line. The other
pages and their actions are [not built yet](#not-covered-yet).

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
| Console | What the install script prints while it runs, and each job's start and end. It opens when a job fails |
| Message | How the last change ended, above the page and as a toast: what it did, the change in the setup repo, the copies Lodge kept, or the engine's error with the next step. It stays until the person closes it or asks for the next change |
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
| Home | built | `HasSetup`, `Status`, `Setup`, `Apply`, `Save`, `Sync` | How this computer compares with the setup: each list of `Status` that has an entry, with its entries and the button that brings it in line. On a computer without a setup: the two ways to get one |

Home shows one card for each of these lists of `Status`, in this order,
when the list has an entry. The lists of the first group count as
differences, as for `Status.Clean`.

| Group | Lists |
| --- | --- |
| Differences | `Unsaved`, `Missing`, `Edited`, `Existing`, `Pending`, `NotInstalled`, `NotLoaded`, `Uncommitted`, `Outdated` |
| Also on this computer | `Unsent`, `Copies`, `NotInSetup` (the tools that `AddTool` takes, then the others) |

Home's buttons, and the call that each makes:

| Button | Where | Call |
| --- | --- | --- |
| Start a setup | A computer without a setup | `Setup` with `Starter` as the switch says, which starts on |
| Bring it here | A computer without a setup | `Setup` with `From`, the address in the field |
| Save your edits | `Unsaved` | `Save` |
| Bring in line | `Pending`, `NotInstalled`, `Outdated` | `Apply` |
| Bring them back, Write Lodge's version, Write over them | `Missing`, `Edited`, `Existing` | After a question that lists the files of all three: `Setup` with `ReplaceExisting` |
| Sync | The page's header, when the setup has a repo; `Unsent` | `Sync` |
| Send it there | A setup without a repo | `Sync` with `To`, the address in the field |

`NotLoaded`, `Uncommitted`, `Copies` and `NotInSetup` have no button here:
the first three need the person's own hand, and the Tools page will keep a
tool.

An address is what the person typed without the spaces around it, and
with the home directory for a leading `~`.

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

11. **A change is a job that cannot be stopped**, and the window does
    not close while one runs. The job asks the engine about this computer
    again before it ends, whether the call failed or not
    (`TestBringInLineInstallsAToolThatWasLost`). A second request for the
    same change while one waits adds no job
    (`TestAskingTwiceForAChangeQueuesOneJob`).
12. **The same choices in the window and in the command give the same
    files.** After a button and after the engine's call, two homes hold
    the same setup repo and the same files of Lodge's
    (`sameSetup` in `TestSaveKeepsAnEdit`,
    `TestStartingASetupFromTheWindow` and
    `TestSyncSendsASetupAndASecondComputerBringsIt`).
13. **Lodge writes over a file only after a question** that lists the
    files. No button but the question's makes a call with
    `ReplaceExisting`; Cancel makes no call
    (`TestWritingOverAFileAsksFirst`,
    `TestCancelingTheQuestionChangesNothing`). A setup that a file stops
    leaves the file as it was, and Home lists it with the button
    (`TestAFileInTheWayStopsTheSetupUntilThePersonAllowsIt`).
14. **A computer without a setup gets one from the window**: the starter
    setup, an empty one, or the one at an address
    (`TestStartingASetupFromTheWindow`,
    `TestAnEmptySetupWhenTheStarterIsOff`,
    `TestSyncSendsASetupAndASecondComputerBringsIt`).
15. **Sync works from the window in both directions**: the first sync
    gives the setup its repo, and a later one receives and sends
    (`TestSyncSendsASetupAndASecondComputerBringsIt`).
16. **A change that failed says the engine's error and the next step**,
    and opens the console (`TestAFailureSaysTheNextStep`,
    `TestExplainNamesTheNextStep`). `ErrNoChange` is not a failure.
17. **A dry run changes nothing from any button**, and each message says
    that it was one (`TestADryRunFromTheWindowChangesNothing`, which
    compares the home before and after). A new button that changes
    something goes into that test.

## Not covered yet

- The pages Tools, Shell and Git, Your files and History of the
  [design](../design/overview.md#the-window), and with them: install,
  remove and keep a tool, the Git settings, keep a file, the check of the
  shell, and undo.
- `Options.SkipSecretScan`: the window always scans.
- A setup that is brought from a repo asks Git for it with no terminal:
  a repo that needs a password that no helper or key gives fails, and the
  window shows Git's error.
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
