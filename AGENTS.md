# Lodge

Lodge sets up a person's terminal, command-line tools and Git, and keeps that
setup the same on every machine. It is a Go command and a window over
an ordinary chezmoi repo; it installs tools with Homebrew or mise. Start at
[docs/README.md](docs/README.md); the architecture is in
[docs/design/overview.md](docs/design/overview.md) and the order of work in
[docs/plans/roadmap.md](docs/plans/roadmap.md).

**State:** The engine and 15 commands work (`lodge setup`,
`status`, `catalog`, `install`, `remove`, `add`, `save`, `check`, `git`, `shell`,
`undo`, `history`, `apply`, `sync`, `guide`), for
the 29 tools of the catalog, other formulae from Homebrew core and tools
from the mise registry.
The window (`lodge-window`) has its shell and the pages Home (start or
bring a setup, save, apply, sync), Tools (install, remove, keep),
Shell and Git (the Git settings, the Bash key choice, the check of the
shell), Your files (keep a file, take one out) and History (the changes,
with undo when the newest can be undone) ([window spec](docs/specs/lodge-window.md)). A release
builds its Debian package
([ADR-0021](docs/adr/0021-package-the-window-alone-as-a-debian-package.md)).
The design is intent until its roadmap phase lands.

This file (`AGENTS.md`) is the CANONICAL agent instructions — `CLAUDE.md`,
`GEMINI.md`, `.cursorrules`, and `.github/copilot-instructions.md` are symlinks
to it, and `.claude/skills` symlinks to `.agents/skills/`
([ADR-0002](docs/adr/0002-agent-portable-instruction-surface.md)). Edit only
the canonical paths; keep content tool-agnostic.

## Build, test, lint

- `mise install` — the pinned Node.js, golangci-lint and chezmoi. Go comes
  from `go.mod`'s `go` line, the only Go pin.
- `make build` — `build/lodge` and `build/lodge-window`, both with
  `CGO_ENABLED=0`. The window is MyGo's production build (`-tags
  mygo_noinspector`, `-X github.com/egoist/mygo.production=1`).
- `make test` — `go test ./...`, the end-to-end tests included. The tests of
  `lodge/` and of `internal/window/` run the pinned chezmoi and need Git,
  Bash and `sh`; they fail, not skip, when chezmoi is missing.
  `LODGE_TEST_CHEZMOI=<path>` runs them against another chezmoi. The tests
  of `internal/window/` draw without a display and need Pango with cairo
  and one font (Debian: `libpangocairo-1.0-0`, `fonts-dejavu-core`); CI
  installs both, and so does every workflow that runs the tests: a new one
  gets the same step
  (`TestEveryWorkflowThatRunsTheTestsInstallsTheirTextRuntime`).
  `LODGE_SNAPSHOT_DIR=<dir>` makes them write PNGs of the pages there.
- `make fmt` — `gofmt -s -w` on the Go files.
- `make verify` — the credential-free gate that changes no file: the template
  gate (`make verify-template`), `go mod tidy -diff`, `go vet`, the gofmt
  check, the pinned golangci-lint, then `go test ./...`.
- `make check` — `make fmt`, then `make verify`.
- `make ci` — `make verify`, the corrections comparison when `BASE` is set
  (`make ci BASE=origin/main`), the race detector, and the linux amd64 and
  arm64 builds of the command and the window into `build/ci-linux-<arch>/`.
  The CI job `verify` runs it.
- `make bump-version` — prints the version that `make bump` would tag, and
  changes nothing. `TAG=v0.8.0 make tag-check` fails for a name that is not
  `vMAJOR.MINOR.PATCH` or is below v0.8.0.
- `make bump` — the maintainer's release command. Never run it: see
  **Releases and dependencies**.

## Skills (follow these for common tasks)

Step-by-step procedures live in [.agents/skills/](.agents/skills/); follow
them rather than improvising, whichever agent you are:

- *(none yet — add the first one when a procedure repeats; start from a copy
  of `.agents/skills/SKILL.template.md`)*

## Code conventions (live — the code exists)

Rules here describe the code as it is. A rule graduates into this list only
when the code that enforces or shows it has landed; until then it lives in a
design doc as intent.

- **Logic lives in `lodge/`.** `cmd/lodge/` holds Cobra handlers that parse
  flags, call `lodge/` and format the result; `cmd/lodge-cli/main.go` only
  runs the root command through `clix.App`
  ([ADR-0006](docs/adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md)).
  `lodge/` never imports a `cmd/` package. Example: `cmd/lodge/commands.go`.
- **The window calls `lodge/` too, and starts no program of its own**
  ([ADR-0020](docs/adr/0020-build-the-window-on-frostui-and-run-every-call-as-a-job.md);
  [spec](docs/specs/lodge-window.md)). `internal/window` holds the state,
  the pages and the app's wiring; `cmd/lodge-window/main.go` reads the
  options. The rules for a change there:
  - A page draws from `Main.snap`, what the engine last said, and changes
    it nowhere: a job builds a new snapshot (`load`) and hands it over.
  - Every call of the engine runs in a job of `Main.jobs`, never on the UI
    thread and never on a goroutine of your own. A method that the window
    calls goes into `window.Engine`.
  - A call that changes a setup goes through `Main.change`: a job that
    cannot be stopped, that reads the computer again and leaves a message
    (`outcome`). Its button goes into
    `TestADryRunFromTheWindowChangesNothing` or its page's dry-run test,
    and a test compares its files with the engine's own call
    (`sameSetup`).
  - Home's **Bring your setup here** card warns above **Bring it here**
    that Lodge can run code from the setup repo
    ([window spec](docs/specs/lodge-window.md#rules), rule 14).
  - A page other than Home starts with `Main.ready`, which draws the
    states without an answer: still looking, an error, no setup.
  - A look checks for chezmoi even before a setup exists. Advice for a
    missing chezmoi comes from the snapshot's check of Homebrew's prefix.
    Finding chezmoi again clears its missing-program report, not the
    console's history (`TestLookingAgainClearsTheMissingChezmoiError`).
  - The shell has one scroller for every page, and `Main.View` scrolls it
    to the top when the page changes (`TestAPageOpensAtItsTop`). A page
    draws nothing above its header that comes and goes: the report of a
    change is `Main.outcomeStrip`, in a strip under the shell, where it
    shows on a scrolled page and moves nothing
    (`TestTheReportOfAChangeShowsWhereThePersonIs`). frostui's toast
    draws its title only, so a toast is no place for a report.
  - The strip takes its room from the lower edge of the page, so a
    control that asks for a change low on a page gets a name: `Main.asks`
    for a button, `Main.as` for a switch's or a field's handler with
    `Main.where` on the row. The page then scrolls as little as shows
    that control above the report, once
    (`TestTheReportLeavesTheControlThatAskedInView`). A name is one
    control's: no two controls of the window share one.
  - A field that shows a value of the setup follows the setup only while
    the person has not changed it (`Main.adopt`): the window looks again
    whenever it gets the focus.
  - Only `Main.CheckShell` calls `Check`, from its button. A test of the
    window never runs the real `Check`, which reads the startup files of
    the computer: it gives the window `cannedCheck`
    (`internal/window/shell_test.go`), or a dry run.
  - Only `Main.Replace` passes `ReplaceExisting`, after its question and
    with the file states from `StatusForReplace`.
  - `History` and `Undo` decide with one function what an undo reverses
    (`undoRefusal` in `lodge/history.go`): a new kind of change gets its
    case there, and the window's History page offers undo only when
    `History.CannotUndo` is empty. It passes the newest commit it drew to
    `UndoAt`.
  - The window's words name a button, never a `lodge` command: `said.go`
    and `explain.go` write them, and `cmd/lodge/output.go` stays the
    command's.
  - No file of the two packages imports `os/exec`
    (`TestTheWindowRunsNoProgramItself`).
  - A test gets its window from `newPerson` in
    `internal/window/person_test.go`: a temporary home with the real
    engine, and a `frostuitest.Loop` for the UI thread. Wait with
    `person.settle`, not with frostuitest's `RunUntil`: the engine runs
    the real chezmoi, and `RunUntil` gives up after 5 seconds. No test
    calls `window.Run` or `window.NewEngine`, which work on the real home
    (`TestWindowTestsNeverOpenTheRealHome`). A window that draws makes
    MyGo write into the cache folder of the person who runs it, so
    `TestMain` gives the tests a cache folder of their own
    (`TestDrawingWritesIntoTheTestsOwnCache`).
  - MyGo and frostui are bumped together, to the pair that a frostui
    release names in its `go.mod`. They write the crash log and two
    caches outside the setup: after a bump, read those places in their
    source again and change the spec's table
    ([The files outside the setup](docs/specs/lodge-window.md#the-files-outside-the-setup)).
  - The package holds the window only (ADR-0021): `data/` has its
    desktop entry and icons. A new file of the package goes into the
    `nfpms` section of `.goreleaser.yaml`, into the package check of
    `release-config.yml` and into the window spec's table. The symbolic
    icon in `data/` is a copy of `internal/window/assets/lodge-symbolic.svg`:
    change both (`internal/repocheck/package_test.go`).
- **Every command honours `--dry-run`, `--json` and `--silent`**, which clix
  puts on all of them. A handler gets its client from `newClient`, which
  passes `--dry-run` to the engine, and ends in `finish` or `failure`, which
  print text or one JSON document. A command that changes something goes
  into `TestDryRunFlagChangesNothing` (`tests/e2e`) and
  `TestCommandsAreTheOnesTheTestsKnow` (`cmd/lodge`). The JSON keys are a
  contract: add a key, never rename or remove one. The contract is
  [docs/specs/lodge-command.md](docs/specs/lodge-command.md).
- **A call that changes something has a dry run.** `Options.DryRun` makes it
  check and report; it changes nothing in the home or setup repo and takes no lock
  (`Client.lockForChange`, `TestADryRunChangesNothing`). A new call returns
  before its first write to either when `c.dryRun` is set, and gets a case in that
  test.
- **The module path is `github.com/frostyard/lodge`, and no top-level package
  is named `kit`.** Go's module index holds versions of the archived Lodge
  under both paths. `internal/repocheck/module_test.go` checks both.
- **Every Makefile target is in `.PHONY`.** The repository has a `test/`
  directory, so a `test` target outside `.PHONY` runs nothing.
  `internal/repocheck/makefile_test.go` checks it.
- **No test touches the developer's home or installs anything.** A test that
  runs the binary gives it a temporary `HOME`: `newPerson` in
  `tests/e2e/commands_test.go`, or `run` in `tests/e2e/cli_test.go`. A test
  never runs the real `brew`, `mise` or `chezmoi` against the real home.
  A test of `lodge/` gets its home from `newHome` in `lodge/home_test.go`:
  a temporary directory, an environment with nothing of the developer's, and
  stand-ins for `brew` and `mise` that record their calls
  (`internal/testhome`). A `lodge.Options` without `Home` means the real
  home, so `internal/repocheck/homes_test.go` fails on one in a test file,
  and on a test in `tests/e2e` that runs the binary without setting its
  environment. A test in `cmd/lodge` runs no subcommand in the test process:
  the handlers work on the real home.
- **chezmoi applies the setup; Git tracks it.**
  `Client.cz` gives chezmoi the source, the destination, `--no-tty` and an
  empty standard input, so a question is an error and not a hang. Every
  call that uses chezmoi reads its configuration first and stops on a
  setting that does not fit (`Client.checkConfig`,
  [ADR-0008](docs/adr/0008-refuse-chezmoi-settings-that-make-chezmoi-and-lodge-disagree.md)).
  `Client.begin` takes the lock and checks existing setups before a
  change. `Setup` has its own checks for starting or bringing a setup.
  For an existing setup, `--tools`, `--starter` and `--keep-bash-keys`
  must match the saved choices when given before following the same apply
  or dry-run path as plain `setup`.
  The contract, with the test for each rule, is
  [docs/specs/setup-repo.md](docs/specs/setup-repo.md): change the spec in
  the commit that changes the behaviour.
- **No secret goes into a setup repo**
  ([ADR-0010](docs/adr/0010-keep-secrets-out-of-the-setup-repo.md)). A call
  that puts the content of a file of the person's into the repo runs
  `Client.scan` on it before it changes the repo or the person's files, and
  in a dry run: `AddFile`, `Save` and a new `Setup` do. `chezmoi re-add` records a secret and only
  warns, and a plain `chezmoi add` warns too. `Options.SkipSecretScan`
  (`--no-scan`) skips the scan, never the names in `lodge/files.go`. A test
  puts a secret-shaped string together at run time (`madeUpKey` and
  `madeUpToken` in `lodge/files_test.go`), so the repository holds none.
- **A file of the person's gets chezmoi's permissions.** chezmoi sets them
  from the file's name in the repo and the umask, so a file of mode 0644
  becomes 0664 under umask 0002. `AddFile` reports the change
  (`Result.File`), and a test that compares permissions asks the umask
  (`TestAddFileSaysWhenThePermissionsChange`). The name of the repo's copy
  follows too: `dot_bashrc` becomes `private_dot_bashrc` under umask 0077,
  so a test reads the copy under either name (`repoBashrc`). Run a new
  engine test under umask 0077, 0022 and 0002 before its pull request: CI
  runs one umask.
- **Check a new setup's entry files before taking the lock.**
  `Client.checkEntryFiles` accepts missing paths or regular files it can
  open for reading and writing. A refusal creates no lock file, source
  repo or backup, even with `ReplaceExisting`; the dry run gives the same
  refusal.
- **Put only a complete new repo at the source path.** `Client.stageSource`
  uses a fresh directory beside the source. It moves a new repo into place
  after its first commit, or a clone after checking it for the setup
  marker. Check the staged repo's targets before that move, even if an
  earlier check found nothing in the way. A call that fails before the
  move removes only its own staging directory. A retry does not use or
  remove one left by a kill.
- **A new setup takes one line out of `~/.bashrc`: Snow Manager's.**
  `snowLine` in `lodge/setup.go` is a copy of the line that
  frostyard/chairlift's `internal/shellsetup` writes (snosi ADR-0064). A
  change of that line there needs the same change here and in
  `TestSetupTakesSnowsLineOutOfBashrc`, which writes the line out again.
  `entryFile.adopted` alone decides what a new setup makes of a person's
  file: the write and the dry run both call it. A UTF-8 byte order mark
  stays before Lodge's entry in either file. No other call takes a line
  out of a file of the person's. Setup help and the window's setup card
  warn about the removed line before setup starts; keep those words in
  line with rule 2 of the [setup repo spec](docs/specs/setup-repo.md#rules).
- **Lodge reads what the installers hold, and changes none of it**
  ([ADR-0011](docs/adr/0011-keep-an-installed-tool-with-the-installer-that-holds-it.md)).
  `Client.inventory` asks Homebrew one question and reads
  `~/.config/mise/config.toml` itself: it runs no mise command, because
  `mise ls` writes mise's state, and `Status` writes nothing. No code writes
  mise's own config or uninstalls a formula: Lodge prints what does. An
  answer that Lodge did not get is an error, never an empty list. The lists
  `Status.NotInSetup` and `Status.Copies` do not count for `Clean`: a
  computer may have tools of its own. `AddTool` keeps a tool with the
  installer that holds it, and its commit has the kind `install <tool>`, so
  `Undo` needs no new case.
- **A tool of the setup that its installer lost is a difference, and an
  apply installs it again**
  ([ADR-0019](docs/adr/0019-ask-the-installers-whether-they-hold-the-setups-tools.md)).
  `Client.notInstalled` asks Homebrew for every formula and mise for what
  it has installed, each only when the setup takes a tool from it.
  `miseQuestion` sets `MISE_OFFLINE=1`: without it mise asks the network.
  `Status.NotInstalled` counts for `Clean`. `Client.apply` calls
  `forgetScript` when a tool is not installed: the only code that changes
  the install script's record; it deletes that script's key and no other.
  Never install from the engine: the script stays the one place. The
  stand-ins in `internal/testhome` remember what they installed, and
  `testhome.Lose` takes a tool away as an uninstall does; a new stand-in
  command keeps that record true.
- **`Setup` clones, and only `Sync` pushes; it never forces**
  ([ADR-0012](docs/adr/0012-sync-through-the-setups-git-repo.md)). A clone
  without a checked-out commit takes `main` if it exists, without changing
  the remote. `Sync` works with `origin`'s one push destination and the
  local repo's branch. Git calls that talk to the remote get `network`
  (`GIT_TERMINAL_PROMPT=0`).
  `Sync` runs those calls from the setup repo, even when the incoming path
  check fetches into a temporary object store (`Client.incomingSource`).
  `Sync` starts only when the person's edits are saved (`ErrUnsaved`), and
  scans their present files and outgoing blobs against the push destination's
  reported tip ([ADR-0025](docs/adr/0025-scan-unsent-setup-history.md)). It
  checks a new merge's staged changes before committing. If the destination
  has no branches, it sends every commit even when a tracking ref is left over from the last
  sync (ADR-0023). Two computers' changes become one merge commit of kind
  `sync`: Git merges the person's files, `mergeChoices` merges `.lodge.toml`,
  and `writeGenerated` writes Lodge's files again, so a new key of
  `.lodge.toml` needs a case in
  `mergeChoices` and in `TestMergeChoicesTakesEachSidesChange` (the two
  switches of `[git]` have `TestMergeChoicesTakesASwitchFromTheSideThatChangedIt`). A clash
  returns a `*DivergedError` and leaves no half-made merge. `Undo` refuses a
  `sync` commit. `Status.Unsent` comes from the repo here, with no network
  call, and does not count for `Clean`. A test syncs with a bare repo in a
  temporary directory, never with a Git host.
- **`add` and `remove` read their argument one way** (`isFileArg` in
  `cmd/lodge/commands.go`): a `/`, or a leading `.` or `~`, makes it a file,
  and a bare name is a tool, also when a file of that name is in the working
  directory.
- **Check target types before an apply.** `sourceTargets` leaves out existing
  directories except `~/.config/lodge`, because chezmoi applies permissions
  as well as contents. A mismatched type or a folder that an exact-directory
  removal would take out stops the change, including `--replace` and dry
  runs. File applies stay non-recursive and use `--less-interactive` with
  `--error-on-conflict`, not `--force`. An approved replacement or repair
  records the particular state that chezmoi may change (`applyFiles`), not
  permission to write over whatever arrives at the path. See
  [ADR-0023](docs/adr/0023-check-folder-types-before-applying-a-setup.md).
- **Keep linked paths intact.** With an existing setup, `AddFile` refuses
  a linked parent that the setup repo does not already hold as a directory
  before taking the change lock. A backup of a replaced file link is another
  link with the original target, not a copy of the referent. `Status` does
  not count commented-out startup entries as active and reports startup files
  linked to `/dev/null` under `NotLoaded`. Apply does not insert an entry just
  because it is inactive (setup repo spec, rules 5, 7 and 30).
- **Lodge's files are generated whole, from `.lodge.toml` and the catalog**
  (`render` in `lodge/render.go`). A new generated file goes into `render`,
  into `lodgeOwned`, into the ignored-path exemption and into the spec's
  path table. A catalog entry is
  `lodge/catalog/<name>.toml`, with a `[guide]` for its first examples,
  `<name>.bash` for shell lines and `<name>.gitconfig` for Git settings;
  `TestEveryCatalogEntryIsValid` loads every entry. An entry with shell
  lines has an `order` that no other entry has: it decides who gets a key
  that two tools bind. It states the keys that its lines bind in `keys`.
  Every entry has a `group`, and `starter = true` puts it in the starter
  setup: a change to either changes
  `TestTheCatalogsGroupsAndStarterAreTheOnesTheDocsState`, the spec's table
  and the design's.
- **Starter Bash files are personal files.** When starting a starter
  setup, seed them outside the exact Lodge directory. Add loads to the
  end of the person's `~/.bashrc` only for the unused paths that setup
  seeds, so distribution defaults do not override the additions. Leave
  `~/.bash_aliases` alone. Use the same path check for the preview and the
  start, and include the planned source paths in the first-commit Git
  ignore and staging checks. Keep the seeded files out of `render` and
  `lodgeOwned`
  ([ADR-0027](docs/adr/0027-seed-personal-bash-files-with-the-starter.md)).
  For existing setups, only a yes to the shown block seeds the unused
  files and appends the block. Check the source paths against Git ignore
  rules first; don't apply or commit as part of the offer. A decline
  writes nothing ([ADR-0028](docs/adr/0028-ask-before-loading-personal-bash-files.md)).
- **Keep Bash keys leaves the default integration untouched.** In the
  optional mode, never load fzf's key-writing initializer in the parent
  shell. Wait for the first prompt to let personal lines (including Snow's
  loader) set the editing mode, initialize Atuin and bind keys first.
  Keep the one-shot out of `PROMPT_COMMAND[0]` so a scalar assignment does
  not replace it. Test Readline's functions, macros and shell-command binds
  before adding a chord. Atuin's history shortcut must hand accepted
  commands to Readline, not evaluate them inside a shell function. Check
  both pickers in emacs and vi with a PTY that runs the picked command
  (`TestTerminalRunsKeepBashKeysHistoryAtThePrompt`) ([ADR-0030](docs/adr/0030-offer-a-choice-to-keep-bash-keys.md)).
- **A tool's settings file lives in Lodge's folder, and the person's own
  file wins**
  ([ADR-0015](docs/adr/0015-start-from-a-starter-and-ship-a-tools-settings-file.md)).
  An entry names it in `settings`, the file is
  `lodge/catalog/settings/<file>`, and Lodge writes it to
  `~/.config/lodge/<file>` while the tool is in the setup. Never write the
  path where the tool looks by itself, such as `~/.config/starship.toml`:
  the entry's shell lines point the tool at Lodge's file, and only when the
  person has no file and no variable of their own. Give a new settings file
  a test like `TestStarshipReadsLodgesSettingsUnlessYouHaveYourOwn`, which
  runs the lines in a real Bash with a stand-in, and one with the real
  program that skips without it.
- **Protect ignored personal paths in the setup repo.** Check Git's ignored
  paths before regenerating Lodge's files, integrating incoming changes,
  undoing, or keeping, saving or forgetting a file. Only the exact paths
  of Lodge's generated files are exempt, not editor backups in their
  directory. Check incoming Sync against the tree, not a merge base.
  The same check runs in a dry run; `--replace` does not override it
  (setup repo spec, rule 73). Separately, before Keep, Save, starting or
  bringing a setup, or writing generated files in a refresh or choices
  change, ask Git whether it would leave a required source path out of
  the commit. A refresh writes only outdated files and checks only those
  it would write: an unchanged, ignored generated file must not stop a
  refresh or a home repair. Name the path and ask the person to adjust the
  rule; do not force-add. Check the path chezmoi will write, not the home path.
- **A release that writes a file differently changes the setup on a
  successful `lodge apply`** (ADR-0015; `lodge/refresh.go`). `Apply` and `Setup`
  compare Lodge's files in the repo with what this code writes from the
  same choices, and commit the difference as `Write Lodge's files again`.
  So a change to a `.bash` file, a `.gitconfig` file, a settings file, the
  install script or `render` reaches a person's repo as a commit that
  `lodge undo` does not reverse. Say so in the changelog fragment of such a
  change.
- **The catalog's shell lines are checked with the real programs, and CI
  has none of them**
  ([ADR-0013](docs/adr/0013-compare-two-real-shells-to-find-clashes.md)).
  `lodge/catalog_shell_test.go` loads each tool's lines in a real Bash,
  compares the keys with `keys`, fails on a thing that two tools set
  (`sharedKeys` lists the keys they may share, `ownUseKeys` the keys a tool
  binds for its own lines), and requires the terminal's window title and
  exit status on a pseudo-terminal, with no fewer prompt marks than a new
  account's Bash sends
  ([ADR-0017](docs/adr/0017-leave-the-terminals-prompt-marks-as-a-new-account-has-them.md):
  no shell lines of Lodge's set `PS0` to `PS4`, which
  `TestLodgesShellLinesDoNotSetThePrompt` holds everywhere). These tests,
  including the Keep Bash keys tests, skip without Starship, fzf, direnv,
  Atuin and zoxide. Another, `TestCatalogToolsHaveTheInstallersOwnNames`,
  asks the real Homebrew and mise for each entry, and skips without them.
  Before a new entry merges, or a change to a `.bash` file, `keys` or
  `order`, run them on a
  computer that has the programs, and record the versions in the design's
  [table](docs/design/overview.md#what-the-prototypes-showed):

  ```sh
  env -i HOME="$HOME" PATH=/home/linuxbrew/.linuxbrew/bin:/usr/bin:/bin \
    LODGE_TEST_REAL_TOOLS=require \
    go test -count=1 -run 'TestCatalogTools|TestTerminal' ./lodge/
  ```

  `require` makes a missing program a failure. Use Homebrew's `go`: mise's
  shim for `go` puts mise's tool folders on the `PATH`. The tests take each
  program from `realPath`, the `PATH` without the folders of mise's shims: a
  shim asks mise, which looks in the home directory, and a test's home is
  empty. So a program that only a shim provides counts as missing
  (`TestRealProgramIsNotAShimOfMise`).
- **Git settings come from two fixed sets and the catalog, and a tool's
  setting does nothing without the tool**
  ([ADR-0014](docs/adr/0014-write-git-settings-from-two-switches-and-the-catalog.md)).
  The sets are `lodge/files/git-defaults.gitconfig` and
  `git-aliases.gitconfig`; a tool's settings are `catalog/<name>.gitconfig`.
  `gitConfig` in `lodge/git.go` writes them into `~/.config/lodge/gitconfig`
  in one order. The rules for a change to any of these files:
  - No two of them set one key (`TestNoTwoGitPartsSetOneKey`), and a set
    has no `[user]` and no `core.excludesFile`.
  - A tool's setting that runs the tool looks for it with `command -v`
    first, and otherwise does what Git does without the setting: the
    setup's files reach a computer before its tools.
    `TestAToolsGitSettingsDoNothingWithoutTheTool` runs each such value
    with a `PATH` that has no `gh` and no `delta`; add the new one there.
  - Write only the plain format that `parseGitFile` reads. A test compares
    what Lodge reads with what the real Git lists.
  - A change to a set changes `TestTheGitSetsHoldWhatTheDocsSay`, the
    spec's tables and what `lodge git` shows.
  - Lodge's own Git calls read the person's Git settings, these included.
    Keep their arguments written out, and never call `git pull`.
- **A catalog entry that Homebrew installs has the formula's own name**
  (ADR-0014), so `pick` in `lodge/resolve.go` finds the entry for an alias
  such as `rg` or `delta`. The tests' tools outside the catalog are `sk`
  (alias `skim`), `htop` and `deno` (`internal/testhome`): a name that
  joins the catalog can no longer stand for one.
- **`Guide` reads choices and looks for executables without running a
  program.** It never uses `Status`, `Check` or installer lookups. It
  adds nothing to shell startup and gives no advice that depends on the
  calling shell's keys or functions
  ([ADR-0029](docs/adr/0029-guide-from-the-setup.md)). A tool's command name
  from `[guide].program` is accepted, after an exact setup name.
- **Only `Check` starts a shell, and only when asked** (ADR-0013). It runs
  the person's startup files, so no other call may start one, and a dry run
  starts none. A shell gets no terminal, a session of its own and
  `Client.shellLimit`; `readShell` stops it with what it started. The lines
  that print a shell's state (`dumpFunction`) call each builtin as
  `\builtin` and start each line with a mark that is new for each run: a
  startup file may have renamed anything. A clash is a report, never an
  error: `lodge check` exits 0 with one. A test of `Check` sets the system
  file and the limit with `SetShellForTest`, so it does not read
  `/etc/bash.bashrc` of the computer it runs on.
- **`shell.bash` ends with Lodge's own lines, in every setup** (ADR-0016).
  They are `lodge/files/installers.bash`, with the marks `@BREW@`, `@MISE@`
  and `@SETUP@` filled by `installerStep` in `lodge/render.go`, and their
  part has the name `OwnLines` (`lodge`) in `Check`. They come last, so
  that they wrap the function of `mise activate`; a part that must load
  after a tool's lines goes before them. The file is Bash that a person's
  interactive shell runs at every start: it starts no program, works under
  `set -u`, can load a second time, and hands each call that it does not stop to
  `__lodge_brew` or `__lodge_mise` with the words unchanged. A flag that
  `mise use` gains goes into rule 66 of the setup repo spec and into the
  table of `TestBrewAndMiseStopForAToolThatLodgeInstallsAnotherWay`. The
  lists change with a tool outside the catalog, a tool that mise installs
  and a tool with another installer than the catalog's, so a dry run of
  such an install or removal lists `shell.bash`.
- **Lodge finds a program with `Client.find`, never `exec.LookPath`.** The
  programs Lodge runs get `Options.Env`; `exec.LookPath` reads this
  process's `PATH`, and in a test that is the developer's. `exec.Command`
  with a bare name does the same lookup, so a new call starts its program
  with `Client.run` or `Client.command`, or with a path from `Client.find`
  (`TestLodgeFindsItsProgramsOnThePathItGivesThem`). mise on `PATH` wins;
  `Client.find`, the install script and the shell's mise step also use
  `~/.local/bin/mise` when it is executable and no mise is on `PATH`.
  When mise is missing, `MiseInstallAdvice` is text for the command and
  window to show, never a command for Lodge to run
  ([ADR-0024](docs/adr/0024-install-mise-separately.md)). The stand-ins for
  `brew` and `mise` (`internal/testhome`) answer the questions Lodge asks
  about a tool outside the catalog, from `LODGE_TEST_FORMULAE` and
  `LODGE_TEST_REGISTRY`, and record each question in
  `$LODGE_TEST_LOG.asked`.
- **Refuse changes to a setup when its choices cannot be read or
  validated.** That includes file-only edits and Bash additions; check
  again after consent to the additions. The command and window give
  update advice for `UnsupportedSetupError`. Strict catalog decoding
  also refuses unknown keys (setup repo spec, rule 13).
- **Tests under `tests/e2e/` build the real binary** and run it as a
  subprocess. They are part of `go test ./...`, so they stay fast and
  read-only outside their temporary directories. The Sync recovery test
  needs util-linux `script` and `stty`: it copies the Bash block from a
  narrow terminal and runs it without a configured Git identity. Keep the
  Bash block out of clix's error formatter.
- Run `make verify` before you call any change done. CI job `verify` runs
  `make ci`, which also checks the corrections records against the PR base: no
  record removed or renamed, only an empty `promoted_to` filled, and the old
  corrections file does not come back. Run `make ci BASE=origin/main` for the
  same check locally.
- A doc that says what a gate refuses names the command, the condition it
  runs under (for example `make ci BASE=<ref>`, not `make ci`) and each change
  the gate allows (for example a filled empty `promoted_to`), as the
  `Makefile`, the workflow and the gate's code define them.
- `mise.toml` and `mise.lock` pin every tool the gate runs except Go (ADR-0043
  in core); run `mise install` to get those versions. They also pin svu
  3.4.1, which only `make bump` runs; CI does not install it. Change a pin
  only with `mise lock`, in a commit of its own.
- **A change that users can notice needs a changelog fragment**: 1 file in
  `changelog.d/`, named `<topic>-<8-hex>.md`, as
  [changelog.d/README.md](changelog.d/README.md) defines it. The stream
  `stable` in `.github/changelog.json` says which paths count. The check is
  advisory: `make ci BASE=<ref>` and the `Changelog advisory` workflow report
  a missing fragment and never fail on it, and only the owner applies the
  `no-changelog` label. `make changelog-check BASE=<ref>` is the strict local
  check. The add-on's source is [addons/changelog/](addons/changelog/README.md).

**Test reliability.** No sleeps for timing (wait on a condition or inject a
clock). No network and no wall clock in unit tests (inject them). A flaky test
gets an issue, then a fix or a quarantine (skip with the issue link) in the
same PR. Never retry a job or a test until it is green.

**Blocker to guard.** When a review (agent cross-review, owner review, or a
human) finds a blocking point, the PR that fixes it also adds a guard: a
targeted test that fails without the fix (preferred), or an `AGENTS.md` rule
when no test can catch it. The same PR adds 1 record file under
`.memory/corrections/` (name `<date>-pr-<N>-<words>.json`; `evidence`: the PR
and the review; `promoted_to`: the test or the rule). See `.memory/README.md`.

**Risk paths.** `.github/risk-paths.json` gives each glob a level, from `L1`
(read every line) to `L4` (title and CI); `L1` and `L2` also add `risk:high`,
which means the high risk tier. Add a path when you add a file of that kind
(signing, auth, publish, secrets, destructive operations, CI), with a `why`
that names its category. Code that writes to a person's home directory is a
destructive operation: `lodge/**`, `cmd/**` and `internal/window/**` are L2
for that reason, and a new package that writes to a home goes on the list in
the same PR. The release files are L1 (publication): `.svu.yml`,
`.goreleaser.yaml`, `.github/workflows/release.yml` and
`scripts/format-lodge-cask.sed`. The files that the window's package
installs, `data/**`, are L2 (publication). The gate requires schema version 2.

**Vendored files.** `scripts/lib/risk-paths.mjs`,
`scripts/lib/check-readme.mjs` and `scripts/check-corrections.mjs` are copies
from frostyard/core; never edit them by hand (`make verify` checks their hashes).
The template gate runs the README checker unchanged for root `README.md`
([core README spec](https://github.com/frostyard/core/blob/main/docs/specs/readme.md),
baseline B17, rules R1 to R12).

## Repository boundary

- Lodge manages a person's terminal setup. System settings and updates belong
  to Snow Manager ([frostyard/chairlift](https://github.com/frostyard/chairlift)),
  and Snow's own shell snippets belong to
  [frostyard/snosi](https://github.com/frostyard/snosi).
- A person's choices live in their own chezmoi repo, never here. This
  repository holds no one's dotfiles, name, email address or secrets;
  examples use `Your Name` and `you@example.com`.
- The catalog of tools and their settings belongs here, in `lodge/catalog/`.
- No build output is committed: `build/` and `dist/` are ignored.
- An org-wide rule is decided in frostyard/core (an ADR listed in
  `docs/org-adrs.md`); this repository only follows it. Change the 3 vendored
  core files only by copying them again from core (see **Vendored files**).

## Releases and dependencies

- **Tag format:** `vMAJOR.MINOR.PATCH`.
- **The first tag is v0.8.0, and no tag is lower.** Go's module index holds
  `github.com/frostyard/lodge` v0.1.0 to v0.7.2 from the archived repository
  (`frostyard/lodge-archive`); a lower version would serve that code
  ([ADR-0006](docs/adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md)).
  `make tag-check` holds the floor (`FIRST_VERSION` in the Makefile), for
  `make bump` and for the release workflow.
- **Who tags:** Brian. Agents never run `make bump`, tag, push a tag or
  create a release. `make bump-version` is read-only: use it to say which
  version is due.
- **Version rule**
  ([ADR-0018](docs/adr/0018-release-the-command-from-v0-8-0-as-a-cask.md)):
  svu derives the next version from the Conventional Commit messages since
  the last tag (`.svu.yml`, the fleet's: `tag.prefix: "v"`, `v0: true`,
  `always: true`; core ADR-0012, ADR-0053). Without a release tag,
  `make bump` tags v0.8.0, whatever svu derives.
- **How a release starts:** `make bump` on `main`. It requires the svu that
  `mise.toml` pins, `main` at the commit of `origin/main`, a passing
  `make verify` and a clean tree; then it makes 1 annotated tag and pushes
  that tag only. `mise.toml` pins svu 3.4.1, the fleet's. The repository
  tests check the tag and push steps as text.
- **What a tag does:** `.github/workflows/release.yml` runs on a pushed `v*`
  tag: `make tag-check` on the tag's name, checks that `HOMEBREW_TAP_TOKEN`
  and `APT_PUBLISH_TOKEN` are nonempty, `make ci` on the tagged source,
  then GoReleaser Pro (`.goreleaser.yaml`: the linux amd64 and arm64 archives
  of the command, the window's Debian package `frostyard-lodge-window` for
  both, and `checksums.txt`), build-provenance attestation, and a pull
  request with `Casks/lodge.rb` into `frostyard/homebrew-tap`. The cask
  depends on the formula `chezmoi` only (ADR-0024). The `before_publish`
  hook formats its stanza for `brew style`; `release-config.yml` checks
  the blank line and single formula dependency in the snapshot cask. The
  command has no Debian package. After attestation, the workflow asks
  `frostyard/apt-publisher` to publish the window's package
  ([ADR-0022](docs/adr/0022-request-apt-publication-for-the-window.md)). A request
  is not a publication. There is no rolling `dev` prerelease and no
  release notes from `changelog.d/` yet.
- **Release secrets:** As of 2027-01-01, availability of `HOMEBREW_TAP_TOKEN`
  has not been confirmed. The release-config run of pull request 15 used
  `GORELEASER_KEY`. The maintainer confirmed sharing `APT_PUBLISH_TOKEN`
  with Lodge; its rights have not been tested in the release workflow.
- **The release configuration is checked by a workflow, not by `make ci`.**
  `.github/workflows/release-config.yml` runs `goreleaser check` and builds
  a snapshot on pull requests and pushes to `main` that change
  `.goreleaser.yaml`, `scripts/format-lodge-cask.sed` or either release
  workflow. It publishes nothing and skips both commands without the key.
  GoReleaser has 1 exact version pin, in both workflows: change the 3
  lines together. `internal/repocheck/release_test.go` holds the rules of
  the targets, the configuration and the workflows, and needs no GoReleaser;
  `package_test.go` beside it holds the rules of the window's package.
- **Pass a tag's name to make through the environment**
  (`TAG="$name" make tag-check`), never as an argument: make expands an
  argument before the recipe runs, `$(shell ...)` included.
- **Go dependencies** (take versions from `go.mod`, never from prose):
  `github.com/frostyard/clix` (the entry point: version string, common flags),
  `github.com/spf13/cobra` and `github.com/pelletier/go-toml/v2` (reads
  `.lodge.toml` and the catalog); for the window only,
  `github.com/egoist/mygo` and `github.com/frostyard/frostui`, which are
  bumped together (ADR-0020). Dependabot groups Go updates monthly with
  the prefix `build`.
- **Tools Lodge drives:** chezmoi and Git, from `lodge/`; Homebrew and mise,
  from the install script that chezmoi runs. `mise.toml` pins the chezmoi
  that the tests run. After a chezmoi bump, run the tests and read what
  changed in `chezmoi status`, `chezmoi state dump` and the flags
  `--less-interactive` and `--error-on-conflict`: the engine depends on
  their exact behaviour. Read a tool's behaviour in a test, not in its docs:
  the [design overview](docs/design/overview.md#operational-notes) lists what
  the prototypes found.
- **Other pins** (Dependabot bumps the action SHAs monthly; change a
  `mise.toml` or `mise.lock` pin with `mise lock`):
  - frostyard/core's reusable workflow `pr-triage.yml`, pinned in
    [`risk-paths.yml`](.github/workflows/risk-paths.yml).
  - The 3 vendored core files (see **Vendored files**), each pinned by core
    commit and sha256 in `checkVendored()` of
    [`scripts/check-template.mjs`](scripts/check-template.mjs).

## Documentation rules

`make verify` checks only 2 of these: each doc is in the `docs/README.md`
index (and its links resolve), and each ADR that a design doc links links that
design doc back. Check the rest yourself.

Docs live in `docs/` in four categories. **Every new doc starts from its
category's `TEMPLATE.md`** and follows its structure:

- `docs/adr/` — why we decided. Immutable once Accepted; reversals are new
  ADRs that mark the old one Superseded. A new org-wide rule goes in a core
  ADR listed in `docs/org-adrs.md`; a new project rule goes in a new ADR.
- `docs/design/` — how it fits together. Living; updated in place to match
  reality. The [product vision](docs/design/vision.md) is the starting document
  for intended users, outcomes and scope. For product discovery, read the
  vision and cite the user benefit of a proposed change.
  [overview.md](docs/design/overview.md) is the entry point for the
  architecture; when a roadmap phase lands, change its section from intent to
  what the code does.
- `docs/specs/` — exact contracts. Change only alongside implementing code.
- `docs/plans/` — order of work. Phases with "Done when" outcomes.

A record of a test or a prototype says how each fact is known (observed,
reported or read), on what date, and what was not checked.

### Cross-linking is mandatory

A doc without its required links is incomplete — do not finish a docs change
until they exist, in both directions:

- **ADR** → links every design doc/spec it shapes, and prior ADRs it builds on.
- **Design doc** → links the ADR(s) providing its rationale, the spec(s)
  pinning its contracts, and the roadmap phase that builds it.
- **Spec** → links its motivating ADR(s) and the design doc showing where it
  fits.
- **Plan** → every phase links the design docs/specs it implements; resolved
  open questions become ADRs.

When you touch a doc, verify its links still hold (targets exist, section
anchors valid) and add the back-links on the targets. Use relative paths.

### Housekeeping

- New doc ⇒ add a line to the index in [docs/README.md](docs/README.md).
- New significant decision ⇒ new ADR *first*, then update the affected design
  docs/specs in the same change.
- Convert relative dates ("next weekend") to absolute dates in all docs.
- After a change to the code, update `AGENTS.md`, `README.md` and the design
  docs that describe it, in the same change.
