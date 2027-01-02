# Spec: The Lodge window

This contract governs `lodge-window`: its options, the environment it gives
the engine, its pages and the call that each action makes. A person
consumes it. Each action is one call of the Go package
`github.com/frostyard/lodge/lodge`
([ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md),
[ADR-0020](../adr/0020-build-the-window-on-frostui-and-run-every-call-as-a-job.md));
the [setup repo spec](setup-repo.md) says what each call does.

The wording and the layout of a page are not part of the contract. The
calls are. Home and Tools report a missing mise when the setup takes a
tool from it. The setup and install reports, including dry runs, tell
the person how to install mise without running its installer
([ADR-0024](../adr/0024-install-mise-separately.md), `TestMissingMiseIsReportedAfterInstallAndOnHome`).

**State on 2027-01-01:** the program, the shell and all five pages are
built: Home, Tools, Shell and Git, Your files and History. Home shows what `StatusForReplace` returns, starts a
setup or brings one, and has a button for each difference that a call
brings in line. Tools installs, removes and keeps a tool. Shell and Git
changes the Git settings and checks the shell. Your files keeps a file
and takes one out. History lists the changes of the setup and offers undo
when the newest can be undone. A release builds [the package](#the-package).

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

### The package

A release builds the Debian package `frostyard-lodge-window` for amd64 and
arm64
([ADR-0021](../adr/0021-package-the-window-alone-as-a-debian-package.md)).
After attestation the release workflow requests APT publication for the
repository and tag, without overriding the configured suites
([ADR-0022](../adr/0022-request-apt-publication-for-the-window.md);
[TestReleaseWorkflowRequestsAPTPublicationAfterAttestation](../../internal/repocheck/release_test.go)).
See [design: releases](../design/overview.md#releases).

| Path | Holds |
| --- | --- |
| `/usr/bin/lodge-window` | The program |
| `/usr/share/doc/frostyard-lodge-window/copyright` | Lodge's MIT licence |
| `/usr/share/applications/org.frostyard.Lodge.desktop` | The desktop entry: it starts `lodge-window`, with the app ID as `Icon` and `StartupWMClass` |
| `/usr/share/icons/hicolor/scalable/apps/org.frostyard.Lodge.svg` | The icon |
| `/usr/share/icons/hicolor/symbolic/apps/org.frostyard.Lodge-symbolic.svg` | The symbolic icon: the picture of the window's top bar |

The package depends on `libc6`, `libgtk-4-1 (>= 4.14)`,
`libpangocairo-1.0-0` and `git`. It does not hold the command, runs no
script at install time, and names no package for chezmoi, Homebrew or
mise.

### The window

The window is frostui's command-center shell: a top bar with the command
palette, a rail with the pages, the page, the console and a status bar.

| Part | What it shows |
| --- | --- |
| Rail | The pages. Home's badge counts the differences |
| Page without a setup | When a look finds chezmoi but no setup, every page but Home says so, with a button to Home |
| Console | What the install script prints while it runs, and each job's start and end. It opens when a job fails |
| Message | How the last change ended, in a strip of its own under the status bar: what it did, the change in the setup repo, the copies Lodge kept, or the engine's error with the next step. It shows wherever the page is scrolled, and the page does not move when it comes or goes (rule 39), except to keep the control that asked for the change in view (rule 40). It stays until the person closes it or asks for the next change. A look that finds chezmoi also dismisses a message that said it was missing (rule 6) |
| Status bar | The running job, or how this computer compares with the setup; at its end, `Dry run` and the setup repo's folder |

| Action | Key | What it does |
| --- | --- | --- |
| Look again | Ctrl+R | Asks the engine about this computer again (rule 2) |
| Command palette | Ctrl+K | Lists the actions and the pages |
| Console | Ctrl+J | Opens and closes the console |
| Go to a page | Alt+1 and up | Shows that page from its top (rule 38): Home, Tools, Shell and Git, Your files, History |

### The files outside the setup

The window's own code writes no file: the engine writes the setup's. MyGo
and frostui, which draw the window, write three kinds of file into the
folders of the person who runs the program. None holds anything of the
setup. The folders are Go's `os.UserConfigDir` and `os.UserCacheDir`:
`$XDG_CONFIG_HOME` and `$XDG_CACHE_HOME`, or `~/.config` and `~/.cache`.

| Path | Holds | Written |
| --- | --- | --- |
| `~/.config/org.frostyard.Lodge/logs/crash.log` | Go's report of a panic or a fatal error that ends the program, with the stacks of its goroutines. Empty until the program crashes | At every start, also with `--dry-run`: the file is created when it is missing, and starts over when it is above 1 MiB |
| `~/.cache/mygo/fonts/<hash>.font` | The two font files of frostui, Inter upright and italic, which fontconfig reads from there | When the window first draws. A file that is there is not written again |
| `~/.cache/mygo/vulkan/<device>.bin` | The compiled drawing pipelines of the graphics device, so that the next start does not compile them again | While the window draws with Vulkan: after it has made pipelines, and when it closes, unless the file holds the same bytes. `MYGO_VULKAN_CACHE=0` in the environment turns it off |

How each is known, on 2027-01-01, for MyGo v1.0.0-beta.15 and frostui
v0.13.1:

- Read in the source: `logCrashes` in MyGo's `crash.go`, which `App.Run`
  calls, opens `crash.log` in `App.Path(PathLogs)` and gives it to
  `debug.SetCrashOutput`. The folder's name is the app ID, which `Run` in
  `internal/window/app.go` sets with `mygo.App.SetName`. A program that
  `go run` or `go test` built writes no crash log.
- Read in the source: `register` in MyGo's `internal/text/pango_linux.go`
  writes a font that `ui.RegisterFont` gets, and `registerInter` in
  frostui's `fonts.go` registers the two files.
- Read in the source: `saveCache` in MyGo's
  `internal/gpu/vulkan/shared.go` writes the file, whose name is the
  device's UUID.
- Observed: `build/lodge-window --dry-run` ran for 10 seconds under Xvfb
  with an empty temporary directory as `HOME`. Afterwards the directory
  held the empty `crash.log`, two `.font` files and one `.bin` file, at
  the paths above, and nothing of a setup. It also held files that
  libraries under MyGo wrote: `.cache/fontconfig` (fontconfig),
  `.cache/mesa_shader_cache` and `.cache/radv_builtin_shaders` (the Mesa
  graphics driver), `.cache/dconf/user` (dconf) and `.config/ibus/bus`
  (IBus). Which of these a computer gets depends on its graphics driver
  and its desktop.
- Not checked: a crash that fills `crash.log`, a Wayland session, and a
  computer without Vulkan.

### The pages

| Page | State | Calls | What is there |
| --- | --- | --- | --- |
| Home | built | `HasSetup`, `StatusForReplace`, `Setup`, `Apply`, `Save`, `Sync` | How this computer compares with the setup: each list of `Status` that has an entry, with its entries and the button that brings it in line. When a look finds chezmoi but no setup: the two ways to get one |
| Tools | built | `CatalogTools`, `StatusForReplace`, `Install`, `Remove`, `AddTool` | The catalog by group with a switch for each tool, the setup's tools outside the catalog, a form for Homebrew core formulae and tools from the mise registry, and the tools that this computer has outside the setup |
| Shell and Git | built | `Git`, `CatalogTools`, `SetGit`, `SetKeepBashKeys`, `Check` | The person's name and email address for Git, the two sets of Git settings with every setting, the Git settings of the tools, the Bash key choice, the tools' shortcuts, and the check of the shell |
| Your files | built | `StatusForReplace`, `AddFile`, `RemoveFile`, `Save` | The files of the person's that the setup keeps (`Status.Files`), each with how it stands on this computer, and a field that keeps another |
| History | built | `History`, `StatusForReplace`, `UndoAt` | The changes of the setup, the newest first, each with its time and its commit, and undo when the newest can be undone |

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
| Start a setup | A computer with chezmoi but no setup | `Setup` with `Starter` from the starter switch (starts on) and `KeepBashKeys` from **Keep Bash keys** (starts off) |
| Bring it here | A computer with chezmoi but no setup | `Setup` with `From`, the address in the field |
| Save your edits | `Unsaved` | `Save` |
| Bring in line | `Pending`, `NotInstalled`, `Outdated` | `Apply` |
| Bring them back, Write Lodge's version, Write over them | `Missing`, `Edited`, `Existing` | After a question that lists the files of all three: `Setup` with `ReplaceExisting` and the `Replacement` from `StatusForReplace` |
| Sync | The page's header, when the setup has a repo; `Unsent` | `Sync` |
| Send it there | A setup without a repo | `Sync` with `To`, the address in the field |

`NotLoaded`, `Uncommitted`, `Copies` and `NotInSetup` have no button here:
the first three need the person's own hand. Home lists keepable tools under
**Tools outside your setup**, including tools requested by mise's own config
that are not installed. It points to the Tools page and says keeping a tool
may install it (`TestKeepingAToolStaysWithMise`).

An address is what the person typed without the spaces around it, and
with the home directory for a leading `~`.

Tools' controls, and the call that each makes:

| Control | Where | Call |
| --- | --- | --- |
| A tool's switch, on | The catalog | `Install` with the tool's name and no options |
| A tool's switch, off | The catalog | `Remove` |
| Remove | A tool of the setup outside the catalog | `Remove` |
| Install it | The form: a name, who installs it, a version | `Install` with `With` (empty, `Brew` or `Mise`) and `Version` |
| Keep in your setup | A tool of `Status.NotInSetup` that is `Keepable` | `AddTool` with `With`, the installer that holds the tool |

A catalog tool shows its name, who installs it, whether the starter setup
has it, what it does, and what it comes with: shell lines, keys, Git
settings, a settings file. A tool of `Status.NotInstalled` says so. The
search field narrows the catalog to the tools whose name or description
holds every word typed; it makes no call.

Shell and Git's controls, and the call that each makes:

| Control | Call |
| --- | --- |
| Save, under the name and the email address | `SetGit` with `Name` and `Email`, each without the spaces around it, when one differs from the setup. An empty field clears one |
| Short Git commands | `SetGit` with `Aliases` |
| Git defaults | `SetGit` with `Defaults` |
| Keep Bash keys | `SetKeepBashKeys` with the new choice; the result asks for a new Bash |
| Check your shell | `Check`, as a job that can be stopped |

With the default choice, the keys come from the catalog until a check has
run; after a check, `ShellReport.Keys` names the tool that loads later.
With Keep Bash keys, the page shows possible chords until a check runs
and then lists the observed Lodge shortcuts with their keymaps. When a look
finds that the Bash key choice changed outside the window, the page stops
showing the old check (`TestARefocusHidesACheckMadeWithAnotherBashKeyChoice`).
A change from the window also clears the findings: `Clashes`, `LostHooks`,
`Dropped`, `Inactive`, `NotLoaded`.

Your files' controls, and the call that each makes:

| Control | Where | Call |
| --- | --- | --- |
| Save your edits | The page's header, when `Unsaved` has an entry | `Save` |
| Take out | A file other than `~/.bashrc` or `~/.gitconfig` | `RemoveFile` |
| Keep it | The field with a path | `AddFile` with the address typed |

A file of `Unsaved`, `Missing` or `NotLoaded` says so. The two startup
files (`lodge.Entry`) have no **Take out** button, even if their Lodge
entries are inactive: the engine refuses to take them out.

History's controls, and the call that each makes:

| Control | Where | Call |
| --- | --- | --- |
| Undo the newest change | The page's header, when `History.CannotUndo` is empty | `UndoAt`, with the full commit name of the newest change shown |
| Show the older changes | Under the list, when `History.More` is true | `History(0)`, with the rest of what the window reads |

The window asks for 50 changes until the person asks for the older ones.
A change of `Status.Unsent` has the mark "Not sent", and a commit that
Lodge did not make (`ByLodge` false) says so. When `Undo` does not
reverse the newest change, the page has no button and says why, in the
engine's words. An undo asks no question: a second undo brings the
change back.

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
3. **Looking changes nothing.** The window asks `HasSetup` and checks for
   chezmoi, then asks `StatusForReplace` on a computer with a setup. If it finds
   chezmoi but no setup, it says there is no setup
   (`TestHomeSaysThatThereIsNoSetup`, which compares the home before and
   after).
4. **Home shows a setup that matches as one**: the counts of the tools and
   of the person's files, and no difference
   (`TestHomeShowsASetupThatMatches`).
5. **Home names each difference** with its files or tools, and Home's
   badge and the status bar count them (`TestHomeListsEachDifference`).
6. **A read that failed shows the engine's error**, and the console opens
   (`TestHomeSaysWhyItCouldNotRead`). When chezmoi is missing, the window
   gives the install command. If the person cannot write to Homebrew's
   prefix, it asks them to have whoever manages Homebrew run the command.
   With no setup and starter tools selected, it also says how to start
   without them after chezmoi is installed
   (`TestMissingChezmoiWithAnUnwritableHomebrewPrefix`). After installing
   chezmoi, **Look again** clears its error from the page and from the
   message strip. The console keeps the old job entries
   (`TestLookingAgainClearsTheMissingChezmoiError`).
7. **The engine's programs find Homebrew.** The window puts Homebrew's
   `bin` and `sbin` first on the `PATH` of the engine's environment, and
   `~/.local/bin` last, each when the folder exists and `PATH` does not
   hold it. Homebrew counts where `/home/linuxbrew/.linuxbrew` or
   `~/.linuxbrew` has `bin/brew`
   (`TestEnvironmentPutsHomebrewOnThePath`). The engine starts chezmoi
   and Git from that `PATH`, not from the window's own
   ([setup repo spec](setup-repo.md), rule 26).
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
    (`TestCommandTestsSetTheirEnvironment`). A test that draws a window
    writes MyGo's fonts into a cache folder of the tests' own, which
    `TestMain` of `internal/window` names in `XDG_CACHE_HOME`
    (`TestDrawingWritesIntoTheTestsOwnCache`).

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
    `TestCancelingTheQuestionChangesNothing`). If a listed file changes or
    another file needs approval, the window reports the refusal and refreshes
    Home (`TestReplacementRefusesFilesChangedAfterTheQuestion`). A setup
    that a file stops leaves the file as it was, and Home lists it with the button
    (`TestAFileInTheWayStopsTheSetupUntilThePersonAllowsIt`). A folder in
    the way stops the window too, including in a dry run. Move the path
    and try the button again; the replacement question cannot remove it
    ([ADR-0023](../adr/0023-check-folder-types-before-applying-a-setup.md);
    `TestTheWindowRefusesAFolderInTheWay`).
14. **A computer without a setup gets one from the window**: the starter
    setup, an empty one, or the one at an address. The starter seeds the
    same personal Bash files as the command ([setup repo spec](setup-repo.md#rules),
    rule 58; [ADR-0027](../adr/0027-seed-personal-bash-files-with-the-starter.md))
    (`TestStartingASetupFromTheWindow`,
    `TestAnEmptySetupWhenTheStarterIsOff`,
    `TestSyncSendsASetupAndASecondComputerBringsIt`). The **Bring your
    setup here** card warns above **Bring it here** to bring only a setup
    you trust because Lodge can run code from it
    (`TestTheBringCardWarnsBeforeImport`). If an unusable `~/.bashrc` or
    `~/.gitconfig` stops **Start a setup**, the message strip
    shows the engine's refusal, also in a dry run
    ([setup repo spec](setup-repo.md#rules), rule 2;
    `TestStartingASetupShowsTheUnusableEntryRefusal`).
15. **Sync works from the window in both directions**: the first sync
    gives the setup its repo, and a later one receives and sends
    (`TestSyncSendsASetupAndASecondComputerBringsIt`). A secret in an
    outgoing commit stops the push; the report names the setup repo file
    and says to take the secret out of the affected local commits
    ([ADR-0025](../adr/0025-scan-unsent-setup-history.md), `TestExplainNamesTheNextStep`).
16. **A change that failed says the engine's error and the next step**,
    and opens the console (`TestAFailureSaysTheNextStep`,
    `TestExplainNamesTheNextStep`). `ErrNoChange` is not a failure.
17. **A dry run changes nothing from any button**, and each message says
    that it was one (`TestADryRunFromTheWindowChangesNothing`, which
    compares the home before and after). A new button that changes
    something goes into that test.

18. **Tools shows the whole catalog by group**, and a switch is on for a
    tool of the setup, also for one that is not installed
    (`TestToolsShowsTheCatalogByGroup`,
    `TestToolsNamesAToolThatIsNotInstalled`). The search field narrows it
    (`TestTheFilterNarrowsTheCatalog`).
19. **A switch installs and removes a tool** as `lodge install` and
    `lodge remove` do; a removal says how to uninstall the tool if it is
    installed (`TestASwitchInstallsAndRemovesATool`, with
    `sameSetup`).
20. **The form installs Homebrew core formulae and tools from the mise
    registry**, with the installer and the version that the person chose.
    A name that neither knows fails and changes nothing (`TestInstallingAnyOtherTool`, with
    `sameSetup`; `TestAnUnknownToolSaysSo`).
21. **Keeping a tool uses the installer listed for it.** A tool requested
    by mise's own config can be installed when kept. A name that `AddTool`
    does not take has no button (`TestKeepingAToolOfThisComputer`, with
    `sameSetup`; `TestKeepingAToolStaysWithMise`).
22. **A page other than Home needs a setup**, and says so when a look finds
    chezmoi but no setup (`TestToolsNeedsASetup`).
23. **A dry run changes nothing from any control of Tools**
    (`TestADryRunOfToolsChangesNothing`).

24. **Shell and Git shows what the setup says about Git**: the name, the
    email address, both switches, and each setting of the two sets and of
    the tools (`TestShellAndGitShowsWhatTheSetupSaysAboutGit`).
25. **The Git controls make the calls of `lodge git`**
    (`TestChangingYourNameAndEmailForGit` and
    `TestTheGitSwitchesTurnEachSetOnAndOff`, with `sameSetup`).
26. **A look does not take away what a person typed.** A field follows
    the setup until the person changes it
    (`TestLookingAgainKeepsWhatYouTyped`).
27. **Only the button checks the shell.** A look, the page and the focus
    start no check; a change of the setup takes a check's findings away
    (`TestTheShellIsCheckedOnlyOnRequest`). The page says what a check
    found or why it failed (`TestTheCheckSaysWhatItFound`). These tests
    give the window an engine whose `Check` starts no shell: the
    [setup repo spec](setup-repo.md) holds the rules of the real one.
28. **A dry run changes nothing from any control of Shell and Git**, and
    its check starts no shell (`TestADryRunOfShellAndGitChangesNothing`,
    with the real engine).

29. **Your files lists the files of the setup** with how each stands,
    and offers to take out files other than `~/.bashrc` and `~/.gitconfig`.
    Those two files cannot be taken out even when their Lodge entries are
    inactive
    (`TestYourFilesListsTheFilesOfTheSetup`,
    `TestYourFilesSaysHowAFileStands`).
30. **The page keeps a file and takes one out** as `lodge add` and
    `lodge remove` do for a file; the file stays on the computer
    (`TestKeepingAndTakingOutAFile`, with `sameSetup`).
31. **A file with a secret is not kept**, by its name or by what the scan
    finds, and nothing changes (`TestAFileWithASecretIsNotKept`).
32. **A dry run changes nothing from any control of Your files**
    (`TestADryRunOfYourFilesChangesNothing`).

33. **History lists the changes of the setup, the newest first**, marks
    the ones that are not sent and the commits that Lodge did not make,
    and shows the older ones on request (`TestHistoryListsTheChanges`,
    `TestHistoryShowsTheOlderChangesOnRequest`,
    `TestHistoryNamesACommitMadeByHand`).
34. **Undo reverses the change drawn as newest**, if it is still newest.
    If the newest change is different, the window reports the refusal and
    refreshes History (`TestUndoRefusesANewerChangeThanHistoryShows`). On
    success the result is the same as `lodge undo`, and a second undo brings
    the change back (`TestUndoReversesTheNewestChange`, with `sameSetup`).
35. **The page offers no undo for a change that the engine does not
    reverse**, and says why (`TestHistorySaysWhyThereIsNoUndo`).
36. **A dry run changes nothing from any control of History**
    (`TestADryRunOfHistoryChangesNothing`).

37. **The package holds the window only, with its desktop entry and its
    icon** (ADR-0021). The release builds the window as `make build` does;
    the desktop entry starts `lodge-window` under the window's app ID; the
    symbolic icon is the window's own picture
    (`TestGoreleaserBuildsTheWindowAsMakeDoes`,
    `TestThePackageHoldsTheWindowOnly`,
    `TestTheDesktopEntryStartsTheWindowUnderItsAppID`, in
    `internal/repocheck`; the workflow `release-config.yml` reads the built
    package).

38. **A page opens at its top.** The shell has one scroller for all
    pages: when another page is chosen, from the rail, with the keys or by
    a button, the window scrolls it to the top. Looking again leaves a
    page where the person scrolled it (`TestAPageOpensAtItsTop`).
39. **The report of a change shows wherever the page is scrolled, and
    moves nothing of the page.** It is in a strip under the shell, outside
    the page's scroller: the page keeps its place when the report comes
    and when the person closes it
    (`TestTheReportOfAChangeShowsWhereThePersonIs`); rule 40 has the one
    exception. The strip takes at
    most 200 DIPs of the window's height, a third of the least height, and
    a longer report scrolls in it (`TestALongReportLeavesThePageItsRoom`).
    No toast repeats the report.
40. **The report does not cover the control that asked for the change.**
    The strip takes its room from the lower edge of the page. When the
    switch or the button that asked for the change is in that room, the
    page scrolls as little as shows it whole above the report; a control
    that shows already moves nothing. The page does this once: it stays
    where the person scrolls it after that, when the window looks again
    and when the person closes the report
    (`TestTheReportLeavesTheControlThatAskedInView`). A change that a
    question asked for, such as writing over files, has no such control.

41. **Home offers personal Bash files and startup lines together.**
    **Show Bash startup lines** displays the exact block to append to
    `~/.bashrc`. **No, leave it alone** closes the preview without
    writing. **Yes, add files and lines** asks the engine to seed the
    files and append the block as a separate job, not an Apply
    ([ADR-0028](../adr/0028-ask-before-loading-personal-bash-files.md),
    [setup repo spec](setup-repo.md#rules), rule 75;
    `TestBashAdditionsShowBeforeYesAndNoWritesNothing`,
    `TestBashAdditionsDryRunFromTheWindow`).

## Not covered yet

- An APT publication request is not proof that the package is available.
  Not checked here: installation from Frostyard's APT repository, and the
  entry and icon in a desktop's launcher.
- History takes back no older change, and it shows no change's content.
- A file chooser: the path of a file to keep is typed.
- The aliases and functions of the shell: the page lists keys, and Git's
  aliases. A check names an alias or a function only when the person's
  shell has it another way.
- Like the engine, the window uninstalls no tool: a removal names the
  command that does.
- `Options.SkipSecretScan`: the window always scans.
- A setup that is brought from a repo asks Git for it with no terminal:
  a repo that needs a password that no helper or key gives fails, and the
  window shows Git's error.
- The window does not show the commands that the engine runs, only the
  install script's output.
- Not checked: the window in a Wayland session, a start from the
  desktop's launcher, and linux arm64 at run time. No test starts the
  program with a display; ADR-0020 and ADR-0021 each record one run under
  Xvfb by hand.

## References

- Bash key choice: [ADR-0030](../adr/0030-offer-a-choice-to-keep-bash-keys.md)

- Rationale: [ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md),
  [ADR-0020](../adr/0020-build-the-window-on-frostui-and-run-every-call-as-a-job.md),
  [ADR-0019](../adr/0019-ask-the-installers-whether-they-hold-the-setups-tools.md),
  [ADR-0013](../adr/0013-compare-two-real-shells-to-find-clashes.md) (the
  check of the shell),
  [ADR-0014](../adr/0014-write-git-settings-from-two-switches-and-the-catalog.md)
  (the Git settings),
  [ADR-0021](../adr/0021-package-the-window-alone-as-a-debian-package.md)
  (the package)
- Contract of the calls: [setup repo spec](setup-repo.md)
- The command that makes the same calls: [command spec](lodge-command.md)
- Context: [design overview](../design/overview.md#the-window)
- Plan: [roadmap, Phase 3](../plans/roadmap.md#phase-3--the-window-medium)
