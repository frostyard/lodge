# 0020 — Build the window in one package on frostui, and run every call of the engine as a job

- **Status:** Accepted; see [ADR-0024](0024-install-mise-separately.md) for the engine's mise lookup
- **Date:** 2027-01-01

## Context

- The window is the second entry point of
  [ADR-0006](0006-write-lodge-in-go-with-one-package-behind-command-and-window.md):
  it calls the package `lodge/`, and it can do nothing the command cannot.
  The roadmap's Phase 3 builds it, starting with Home.
- On 2027-01-01 the owner asked for the window in a series of pull
  requests, with Snow Manager (frostyard/chairlift) as the example for the
  structure, the styling and the layout.
- Read on 2026-12-31 and 2027-01-01, in the ChairLift checkout at `9dc4456`
  and in Go's module cache:
  - ChairLift pins `github.com/egoist/mygo v1.0.0-beta.15` and
    `github.com/frostyard/frostui v0.13.1`. frostui's own `go.mod` requires
    that MyGo release.
  - frostui's example `examples/commandcenter` keeps one state struct with a
    `frostui.Shell`, a `frostui.Dialogs`, a `*frostui.Console` and a
    `*frostui.Jobs`. The pages are chosen by the shell's selection. Work
    runs in a `frostui.Job` on a goroutine of its own, and the job's `Done`
    runs on the UI thread. The queue runs one job at a time.
  - A `frostui.Job` with `Unstoppable` set is not canceled by
    `Jobs.CancelAll`.
  - ChairLift builds its window with `CGO_ENABLED=0`, `-tags
    mygo_noinspector` and `-ldflags "-X github.com/egoist/mygo.production=1"`.
  - ChairLift's CI installs `fonts-dejavu-core` and `libpangocairo-1.0-0`
    for the view tests, which draw with `ui.NewTester` and no display.
  - ChairLift's desktop entry starts `chairlift-wrapper`, a shell script
    that runs `eval "$(/home/linuxbrew/.linuxbrew/bin/brew shellenv)"` when
    that `brew` exists, and then the program.
- Lodge finds Homebrew, mise and chezmoi on the `PATH` of the environment
  that `lodge.Options.Env` holds (`Client.find`). Without an installer on
  it, `Status` lists each of that installer's tools as not installed, and
  the install script skips them
  ([ADR-0019](0019-ask-the-installers-whether-they-hold-the-setups-tools.md)).
- Observed on the owner's machine (Snow Linux, build 20261231030938) on
  2027-01-01, 1 run each:
  - `systemctl --user show-environment` printed a `PATH` with
    `/home/linuxbrew/.linuxbrew/bin` and `/home/linuxbrew/.linuxbrew/sbin`.
    `/etc/profile.d/snosi-brew.sh` runs `brew shellenv` for a login shell,
    and its comment says that a GNOME session starts through one.
  - With the two modules added, `CGO_ENABLED=0 go build -tags
    mygo_noinspector -ldflags "-X github.com/egoist/mygo.production=1"
    ./cmd/lodge-window` made a program of 20,779,633 bytes.
  - The tests of `internal/window` drew Home with `ui.NewTester` and no
    display, with Pango 1.58.2, in 0.5 seconds. They ran the real chezmoi
    in a temporary home.
  - `lodge-window --dry-run`, started under `xvfb-run` and
    `dbus-run-session` with an empty temporary home and `GDK_BACKEND=x11`,
    opened a viewable window with the title `Lodge` and the `WM_CLASS`
    instance `org.frostyard.Lodge` (`xwininfo -root -tree`), with GTK
    4.24.1. It ended with status 0 after `SIGTERM`.
- The engine keeps no state between calls, and a lock lets one process
  change a setup at a time (ADR-0006).

## Decision

1. **One package draws the window.** `internal/window` holds the window's
   state, its pages and the application's wiring. `cmd/lodge-window/main.go`
   reads the options and calls `window.Run`. The program is `lodge-window`,
   and its app ID is `org.frostyard.Lodge`.
2. **The window pins the two modules that ChairLift pins**: MyGo
   `v1.0.0-beta.15` and frostui `v0.13.1`. A bump changes both in one
   commit.
3. **The window calls the engine through one interface.** `window.Engine`
   lists the methods of `*lodge.Client` that the window calls. A page shows
   what a call returned, and a button makes one call. The window's own code
   starts no program.
4. **Every call of the engine is a job of one queue.** A read and a change
   both run on the job's goroutine, one at a time, in the order they were
   asked. A job that changes a setup is `Unstoppable`, and the window does
   not close while one runs. The pages draw from a snapshot: what the
   engine said the last time the window asked. A job that changes
   something asks again before it ends.
5. **The window gives the engine an environment with Homebrew on `PATH`.**
   `window.Environment` takes the program's environment and puts
   Homebrew's `bin` and `sbin` first on `PATH`, when that Homebrew has a
   `brew` and `PATH` does not hold the folder. It puts `~/.local/bin` last
   the same way. It looks for Homebrew in `/home/linuxbrew/.linuxbrew` and
   in `~/.linuxbrew`.
6. **The install script's output goes to the console as it runs**
   (`lodge.Options.Output`), and the console opens when a job fails.
7. **`lodge-window --dry-run` makes the engine's dry run.** The window
   then says so in its status bar, and a dry run does not take MyGo's
   single-instance lock.
8. **The window builds as ChairLift's does**: `CGO_ENABLED=0`, `-tags
   mygo_noinspector`, and MyGo's `production` variable set. `make build`
   makes `build/lodge-window`, and `make ci` builds it for linux amd64 and
   arm64.
9. **The views are tested without a display, on a temporary home with the
   real engine.** A test gets its window from `newPerson`. CI installs
   Pango with cairo and one font for them.

## Consequences

- `go.mod` gains MyGo, frostui and purego, and the modules they need. The
  command does not import them: `cmd/lodge-cli` builds as before.
- The window runs on Linux only (ADR-0006), and it needs GTK 4 and Pango
  with cairo at run time. The command needs neither.
- Dependabot proposes MyGo and frostui one at a time. A pull request that
  bumps only one of the two can fail to build.
- A read waits for the change before it, and a change for the read before
  it. A window that asks while an install runs shows the old snapshot
  until the install ends.
- A person cannot stop a change from the window once it started. The
  command has no such rule: Ctrl+C stops it.
- The command and the window can still run at the same time. The second
  one to change the setup gets `ErrLocked`.
- On a computer where the session's `PATH` holds Homebrew, as on the
  owner's, `Environment` changes nothing. On another computer the window
  finds Homebrew where the command in a terminal finds it only after
  `brew shellenv`.
- `Environment` knows 2 places for Homebrew. A Homebrew in a third place is
  found only when the session's `PATH` holds it.
- The window tests run the real chezmoi, as the engine's do, and fail
  without it.
- `.github/risk-paths.json` lists `internal/window/**` at L2: the window
  runs the engine on the real home directory.
- `TestEnvironmentPutsHomebrewOnThePath`,
  `TestHomeSaysThatThereIsNoSetup`, `TestHomeShowsASetupThatMatches`,
  `TestHomeListsEachDifference`, `TestHomeSaysWhyItCouldNotRead`,
  `TestADryRunSaysSo` and `TestLookingTwiceQueuesOneJob` in
  `internal/window` check the window;
  `TestTheWindowRunsNoProgramItself`,
  `TestWindowTestsNeverOpenTheRealHome` and
  `TestMakeBuildsTheWindowAsTheReleaseDoes` in `internal/repocheck` check
  rules 3, 8 and 9; and `tests/e2e/window_test.go` builds the program
  without CGO and runs its options.
- Not checked: a window that a desktop's launcher started, because no
  desktop entry exists yet; a Wayland session; linux arm64 at run time; a
  GTK other than 4.24.1; and a computer whose session `PATH` has no
  Homebrew.

## Alternatives considered

- **Run the `lodge` command from the window and read its JSON.** Rejected:
  ADR-0006 decided on one package behind both, and the window would then
  need the command installed.
- **A wrapper script that runs `brew shellenv`, as ChairLift has.**
  Rejected: a script is one more file to install, and no test of Lodge
  runs it. The same rule in Go has a test.
- **Run reads beside the queue.** Rejected: a read in the middle of a
  change reports a state that no call left behind, and the engine takes no
  lock for a read.
- **Let a person cancel a change.** Rejected: nothing shows that a chezmoi
  apply or an install script that is killed half way leaves a home that
  the next call understands.
- **A fake engine in the view tests.** Rejected as the default: a fake
  answers what the test author expects. A test may still wrap the engine
  to make an error that a temporary home cannot make.
- **Newer releases of MyGo and frostui.** Rejected for now: MyGo has
  releases after `beta.15`, and no frostui release is known to work with
  them.

## References

- Builds on: [ADR-0006](0006-write-lodge-in-go-with-one-package-behind-command-and-window.md),
  [ADR-0019](0019-ask-the-installers-whether-they-hold-the-setups-tools.md),
  [ADR-0007](0007-give-desktop-apps-mises-tools-through-environment-d.md)
- Shapes: [design overview](../design/overview.md#the-window),
  [window spec](../specs/lodge-window.md)
- Plan: [roadmap, Phase 3](../plans/roadmap.md#phase-3--the-window-medium)
