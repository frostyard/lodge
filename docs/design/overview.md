# Lodge overview

Living document. Rationale:
[ADR-0004](../adr/0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
[ADR-0005](../adr/0005-install-with-homebrew-first-and-mise-for-languages.md),
[ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md),
[ADR-0007](../adr/0007-give-desktop-apps-mises-tools-through-environment-d.md),
[ADR-0008](../adr/0008-refuse-chezmoi-settings-that-make-chezmoi-and-lodge-disagree.md).
Contracts: the [setup repo spec](../specs/setup-repo.md) and the
[command spec](../specs/lodge-command.md). Product: [vision](vision.md).
Order of work: [roadmap](../plans/roadmap.md).

**State on 2026-12-31:** the engine and 7 commands are built, for 3 catalog
tools (see [Architecture](#architecture)). A section under
[Design](#design) says what of it is built; the rest is intent until its
roadmap phase lands. Update each section in place when it does.

## Overview

Lodge sets up a person's terminal, command-line tools and Git, and keeps that
setup the same on every machine. It stores the person's choices in an ordinary
chezmoi repo, generates its own files from those choices and a built-in
catalog, and installs tools with Homebrew or mise. A command and a window
drive the same Go package.

```text
lodge command ─┐                      ┌─► files in your home directory
               ├─► lodge package ─► chezmoi apply
lodge window ──┘        │             └─► install script ─► brew bundle, mise install
                        └─► git: 1 commit in your chezmoi repo for each change
```

## Architecture

| Path | State | What it is |
| --- | --- | --- |
| `lodge/` | built for 3 tools | The engine: choices, generated files, setup, install with a choice of installer and version, remove, apply, save, undo, status, the dry run, the check of chezmoi's configuration and the lock (ADR-0006; [spec](../specs/setup-repo.md)) |
| `lodge/catalog/`, `lodge/files/` | built | The catalog entries and the install script, built into the program |
| `cmd/lodge/` | 7 of 10 commands | Cobra handlers: parse flags, call `lodge/`, format output as text or JSON ([spec](../specs/lodge-command.md)) |
| `cmd/lodge-cli/main.go` | built | Entry point: `clix.App` runs the root command, with the version set by `-ldflags` |
| `internal/repocheck/` | built | Tests about the repository: module path, no `kit` package, every make target `.PHONY`, every engine test names its home |
| `internal/testhome/` | built | What the tests of the engine and of the command share: the real chezmoi, stand-ins for Homebrew and mise, and a snapshot of a temporary home |
| `tests/e2e/` | built | Builds the real binary and runs each command in a temporary home |

The window (Phase 3) adds a second entry point on
[frostui](https://github.com/frostyard/frostui) that calls `lodge/`.

## Design

### The rules that keep it simple

1. **One layout.** Lodge manages only repos it created (ADR-0004).
2. **Your file loads ours.** `~/.bashrc` and `~/.gitconfig` are the person's.
   One entry at the top loads Lodge's part. The person's lines come after it,
   so they win.
3. **Lodge's files are generated whole.** Nobody edits them by hand, and
   Lodge can always write them again.
4. **One owner for everything.** Each tool has one installer (ADR-0005). Each
   key and alias in the catalog has one tool.
5. **The repo works without Lodge.** It holds plain files, plus one short
   script that calls `brew` and `mise`.
6. **Bash first.** Zsh and Fish come later, if someone needs them.

### The repo

```text
~/.local/share/chezmoi/
  .lodge.toml                         your choices         Lodge writes
  dot_bashrc                          ~/.bashrc            yours
  dot_gitconfig                       ~/.gitconfig         yours
  dot_config/exact_lodge/             ~/.config/lodge/     Lodge writes
    shell.bash
    gitconfig
    Brewfile
    starship.toml                     only while it's on
  dot_config/mise/conf.d/lodge.toml   languages            Lodge writes
  dot_config/environment.d/lodge.conf desktop apps' PATH   Lodge writes
  .chezmoiscripts/
    run_onchange_after_lodge-install.sh.tmpl               fixed text
```

`exact_` is chezmoi's marker for "remove anything here that the repo does not
hold". It makes turning a tool off, and undo, clean up on every machine.

The entry at the top of `~/.bashrc` sources `~/.config/lodge/shell.bash`. The
entry at the top of `~/.gitconfig` is `[include] path = ~/.config/lodge/gitconfig`.

The [setup repo spec](../specs/setup-repo.md) is the exact contract for the
part that is built: every path, every key and what each call does.

### Configuration

`.lodge.toml` is the only input. Everything marked "Lodge writes" is built
from it and the catalog:

```toml
version = 1
tools = ["atuin", "bat", "fzf", "gh", "node", "starship", "zoxide"]

[installer]          # only where you disagree with the catalog
shellcheck = "mise"

[versions]           # languages only
node = "24"

[git]
name = "Your Name"
email = "you@example.com"
aliases = true
```

The engine reads `version`, `tools`, `[installer]`, `[versions]` and the
`name` and `email` of `[git]` today, and refuses a key it does not know.
`aliases` and the other tools come with the catalog in Phase 2.

Lodge leaves the person's chezmoi configuration file alone, and refuses to
work while it has one of six settings that make chezmoi and Lodge disagree:
`git.autoAdd`, `git.autoCommit`, `git.autoPush`, a `mode` other than `file`,
and a `sourceDir` or `destDir` of its own
([ADR-0008](../adr/0008-refuse-chezmoi-settings-that-make-chezmoi-and-lodge-disagree.md)).

Lodge reads no environment variable of its own. The build sets
`main.version`, `main.commit`, `main.date` and `main.builtBy` with `-ldflags`
(see the `Makefile`).

### Which installer

Homebrew installs everyday tools. mise installs languages. Lodge picks in this
order (ADR-0005):

1. The person's own choice in `[installer]`.
2. The catalog.
3. mise, for a language.
4. Homebrew, if it has the tool.
5. mise, for anything else.

The Brewfile step uses `--no-upgrade`, so adding one tool does not update the
others. `mise use -g` writes a new tool to `~/.config/mise/config.toml`. Lodge
leaves that file out of the repo and lists what it finds there as "not in your
setup". For a language already in the setup, mise edits Lodge's own
`conf.d/lodge.toml`, so Lodge offers to keep the new version.

### The catalog

The catalog ships inside Lodge. Each entry is a small file, plus a shell or
settings snippet when the tool needs one:

```toml
name = "atuin"
about = "Search all your shell history"
package = "atuin"
installer = "brew"
keys = ["ctrl-r"]
starter = true
```

| Group | On in the starter setup | Available |
| --- | --- | --- |
| Shell | starship, zoxide, fzf (Ctrl+T), atuin (Ctrl+R) | direnv, tmux |
| Files and text | bat, eza, fd, ripgrep | jq, yq, tealdeer |
| Git | delta, short aliases, sensible defaults, gh | glab, lazygit |
| System and scripts | none | btop, dust, dysk, just, shellcheck, shfmt |
| Languages (mise) | none | node, python, go |

Any other Homebrew or mise tool can still be installed. It comes without
settings.

### Clash checks

- **Inside the catalog:** a test starts a real Bash with each entry loaded and
  records the keys, aliases and functions it adds. Two tools that claim the
  same one fail the build. So does an entry whose stated keys are wrong.
- **With the terminal:** the same test runs with the terminal's own startup
  script loaded (on Snow forky, `/etc/profile.d/vte-2.91.sh`) and requires
  that the window title and the last command's exit status still reach the
  terminal.
- **With the person's files:** `lodge check` opens their real shell, with a
  time limit, and compares. A clash is information, not an error, because the
  person's line wins. Lodge says "Your `cat` is used instead of Lodge's" and
  offers to turn its own off. It also reports a Lodge tool that the person's
  lines switched off by accident, such as a line that replaces
  `PROMPT_COMMAND`.

`lodge check` runs the person's startup files, just as opening a terminal
does. It runs only when asked.

### Commands

| Command | What it does |
| --- | --- |
| `lodge setup [repo]` | Start a new setup, or bring yours to this machine |
| `lodge status` | Show what is different on this computer |
| `lodge install <tool>` | Choose the installer, save it, install it. `--with` and `--version` override |
| `lodge remove <tool>` | Take it out of the setup, and print the command that uninstalls it |
| `lodge add <tool or file>` | Keep something that is already here |
| `lodge save` | Save edits made to the person's own files |
| `lodge check` | Look for clashes with the person's own files |
| `lodge undo` | Reverse the last change |
| `lodge apply` | Bring this computer in line with the setup, such as after an install that failed |
| `lodge sync` | Pull, apply and push |

`setup`, `status`, `install`, `remove`, `save`, `undo` and `apply` are built;
the [command spec](../specs/lodge-command.md) is their contract. `add`,
`check` and `sync` are not. Every command takes `--dry-run`, which checks and
reports without changing anything, and `--json`.

Each change is one local commit. Only `lodge sync` pushes, because the repo
may be public. For the same reason, `lodge add` refuses files that usually
hold secrets, such as SSH private keys and saved logins.

### Pointing `brew` and `mise` the right way

Lodge's `shell.bash` wraps `brew install` and `mise use -g` in small shell
functions. For a tool Lodge knows, the wrong installer stops and prints the
command to run, plus `command mise …` to go ahead anyway. Unknown tools,
project installs, every other subcommand and all scripts go straight through.

### Changing files safely

1. **Look first.** Before every change Lodge reads `chezmoi status` and
   chezmoi's record of what it wrote, and sorts each difference: an edit of
   the person's (left alone), a file chezmoi never wrote (in the way), a
   Lodge file changed by hand (in the way), or a change from the repo
   (applied). chezmoi can write some files and then stop at a conflict, so
   Lodge stops before it starts.
2. **Never overwrite silently.** A file that is in the way stops the call
   before the repo or the home changes. A setup may replace such files when
   the person says so; Lodge copies each one to
   `~/.local/share/lodge/backups/` first. Later: for a Lodge file that was
   edited by hand, offer to move the edit into the person's own file.
3. **Leave folders alone.** chezmoi sets the permissions of every folder it
   applies. Lodge gives it the files, Lodge's own folder and the folders
   that do not exist yet, never a folder that is already there.
4. **Apply in two steps.** Files first, with `--less-interactive
   --error-on-conflict --exclude=scripts`. Then the install script, with
   `--include=scripts --error-on-conflict`. In one step, `--less-interactive`
   refuses to re-run the script after the tool list changes. When the script
   fails, the change stays in the repo and a later apply finishes it.
5. **Show a change before making it.** A dry run makes the same checks as
   the real call, then lists the files it would write and says whether the
   install script would run. It writes nothing and takes no lock. Later:
   list the packages too.
6. **One writer.** The command and the window share a lock.
7. **Check chezmoi's own settings first.** A setting that makes chezmoi
   commit or push by itself, write symlinks, or use another repo or home
   stops the call before the lock (ADR-0008).

Undo reverses the last tool change: files and settings. It does not
uninstall: `lodge remove` prints the command that does. It does not reverse
a save, because that would write over the person's file with older content.

Steps 1 to 7 are built and tested; the
[spec](../specs/setup-repo.md#rules) names the test for each rule.

### Apps outside the terminal

An editor started from the desktop loads no shell file. Lodge writes
`~/.config/environment.d/lodge.conf`, which puts mise's shims on the
session's `PATH` while the setup has a tool from mise
([ADR-0007](../adr/0007-give-desktop-apps-mises-tools-through-environment-d.md)).
It takes effect at the next login.

### The window

The window uses frostui, the same kit as Snow Manager. It calls the same Go
package as the command, so it can do nothing the command cannot.

| Page | What is there |
| --- | --- |
| Home | What is different on this computer, with a choice for each |
| Tools | The catalog, with switches, and who installs each tool |
| Shell and Git | Options, and a list of every key and alias with its owner |
| Your files | Files the person owns, with edits waiting to be saved |
| History | Each change, with undo for the latest |

### Working with Snow Manager

Snow Manager's "A nicer terminal" covers the same seven shell tools through
Snow's own snippets (snosi ADR-0064). `lodge setup` removes Snow's line from
`~/.bashrc`, so nothing loads twice. Later, Snow Manager should notice Lodge
and link to it instead of showing its own switches.

## Operational notes

Each of these cost a failed prototype run:

- **chezmoi overwrites a file it has never written.** `--error-on-conflict`
  alone replaced an existing `starship.toml` on a first apply. With
  `--less-interactive` the apply stopped and kept the file.
- **chezmoi is not all-or-nothing.** An existing `~/.gitconfig` stopped a
  first apply after `~/.bashrc` was already written.
- **`--less-interactive` blocks a changed `run_onchange_` script.** Hence the
  two-step apply.
- **chezmoi can prompt.** Run it with `--no-tty` and standard input closed, or
  a background run hangs on "has changed since chezmoi last wrote it".
- **A line that replaces `PROMPT_COMMAND` drops every hook before it.** A
  later `PROMPT_COMMAND='history -a'` removed the Starship, zoxide and direnv
  hooks.
- **Debian's `.bashrc` assigns `PS1`.** On Snow forky that already removes the
  terminal's prompt marks (`OSC 133`) for a stock account, before Lodge does
  anything.
- **`mise install -g` is an error.** The global install command is
  `mise use -g`.
- **chezmoi sets the permissions of a folder that already exists.** A plain
  apply changed a `~/.config` of mode 0700 to 0775 (umask 0002) without a
  word. With `--less-interactive` the same folder stopped the apply. Lodge
  names its targets instead (step 3 above).
- **`chezmoi status` shows a file that chezmoi never wrote and one that only
  the repo changed in the same way** (` M`). Lodge tells them apart with
  `chezmoi state dump`.
- **Git gives the files of a clone the permissions that the umask leaves.**
  Lodge writes the repo's files the same way, or two homes differ.
- **A mise shim does not work under another `HOME`.** The tests ask
  `mise which chezmoi` for the program, or take it from `LODGE_TEST_CHEZMOI`.
- **A `README.md` in the root of a chezmoi repo becomes `~/README.md`.** A
  file whose name starts with a dot does not.
- **systemd reads `environment.d` files in the order of their names, and
  `/etc/environment` as `99-environment.conf`.** On GitHub's Ubuntu runner
  that file sets `PATH`. `lodge.conf` is read after it, so the shims come
  first; a name such as `60-lodge.conf` would lose its line (ADR-0007).
- **A chezmoi configuration can make chezmoi commit by itself.** With
  `git.autoCommit` on, `chezmoi add` ran `git commit`, without the trailer
  that Undo reads. Lodge reads `chezmoi dump-config` before every call
  (ADR-0008).
- **`chezmoi dump-config` reports the `--source` it was given.** Ask without
  `--source` and `--destination` to learn what a `chezmoi` command typed by
  the person uses.
- **chezmoi keeps its record of what it wrote beside its configuration
  file.** A `--config` in another directory starts a second record.
- **The install script can succeed without installing.** An installer that
  is not on `PATH` is skipped with a line on standard error, so that a
  machine without Homebrew still gets its files. The command shows the
  script's output, and its wording does not claim an install.
- **Go's module index remembers the archived Lodge** (ADR-0006): no version
  below v0.8.0, no top-level `kit`.

## What the prototypes showed

All rows: observed on 2026-12-31, on Snow forky (build 20261231030938), in
throwaway home directories, with chezmoi 2.75.1, mise 2026.12.22 and Homebrew
7.0.25. The prototype scripts were not kept. Each row becomes a test in
Phase 1 or 2.

| Observed | Notes |
| --- | --- |
| The layout applies and leaves a clean `chezmoi status` | Needs a home whose `~/.config` exists |
| A Git revert of "add starship" removes `starship.toml` | Because of `exact_` |
| `chezmoi re-add` saves a hand edit of `~/.bashrc` to the repo | |
| The person's Git alias and shell alias win over Lodge's | Lodge's other aliases stay available |
| A hand edit of a Lodge file stops the apply and is kept | |
| The two-step apply re-runs the install script after each tool change, and a second home ends up identical | `brew` and `mise` were stand-ins |
| The `brew install` and `mise use -g` wrappers behave the same in Bash, Zsh and Fish | After `mise activate` |
| Reading a real Bash's aliases, functions and key bindings takes 0.2 seconds on the owner's old dotfiles | Bash only |
| With Lodge's line at the top of `~/.bashrc`: the prompt, Ctrl+R, Ctrl+T, `z` and direnv work | Snow's snippets stood in for `shell.bash` |
| With the terminal's script loaded: the window title escape is sent at every prompt, and the terminal gets the right exit status (0, then 7) | Bash in a pseudo-terminal with `VTE_VERSION` set, login and non-login, Debian's `.bashrc` |
| Prompt marks are absent in a stock account and with Lodge; a three-line hook after Starship restores them, with the right status | Same setup |

Phase 1 turned these into tests. Observed on 2026-12-31, same machine, with
`go test ./lodge/` under umask 0002, 0022 and 0077, and the chezmoi that
`mise.toml` pins:

| Observed | Test |
| --- | --- |
| Create a setup, add a tool, save a hand edit, undo a tool, set up a second home: both homes hold the same files with the same permissions, and both statuses are clean | `TestSetupChangeSaveUndoAndSecondHome` |
| A `~/.config` of mode 0700 keeps its mode | same test |
| An interactive Bash gets Lodge's lines first and the person's lines win; a Bash that is not interactive gets nothing | `TestYourOwnLinesWinOverLodges` |
| systemd's reader gives a login the shims directory first on `PATH` | `TestSystemdReadsTheSessionFile` |
| Each of 8 rules, broken on purpose in a copy of the code, made a test fail: existing folders, the entry's place, unsaved files, chezmoi's record, the lock, the script's digests, the check before a change, undo after a save | the tests the [spec](../specs/setup-repo.md#rules) names |

The first slice of Phase 2 added the commands. Observed on 2026-12-31, same
machine, with `go test ./...`:

| Observed | Test |
| --- | --- |
| The real binary, in a temporary home: setup, install with a version, save, remove, undo and apply each print what they did, and `status --json` ends clean | `TestAPersonSetsUpInstallsSavesAndUndoes` |
| With `--dry-run`, each of 7 commands leaves the home directory, the setup repo and the installers' record byte for byte as they were | `TestDryRunFlagChangesNothing`, `TestADryRunChangesNothing` |
| A chezmoi configuration with `git.autoCommit`, `git.autoAdd`, `git.autoPush`, `mode = "symlink"`, a `sourceDir` or a `destDir` stops every call before it writes anything | `TestChezmoiSettingsThatDoNotFitStopLodge` |
| Each of 8 rules, broken on purpose in a copy of the code, made a test fail: the `--dry-run` flag, the dry run of an install, the configuration check, the script's live output, `--silent`, the chosen installer, the order of check and lock, and a second setup with tools | the tests the specs name |

**Reported, not observed:** the ChairLift session reported on 2026-12-31
that its own terminal switches lost the window title and the exit status on
forky when the terminal's script was also loaded (its ticket 1154). That
attempt loaded its line at the end of the startup file.

**Not checked:**

- Real `brew bundle` and `mise install` runs from the install script.
- Removing mise's copy of a tool that both installers hold, so that
  Homebrew's runs.
- A real terminal window: the title as displayed, and what the terminal does
  with the exit status.
- Apps started from the desktop after a real login (ADR-0007). The test asks
  systemd's reader only.
- chezmoi settings other than the six that ADR-0008 names, and a custom
  `XDG_CONFIG_HOME`.
- The commands in a real terminal: the tests read their output through
  pipes.
- Zsh and Fish for the clash reader. Debian trixie.
- Anything in a window.

## References

- Rationale: [ADR-0004](../adr/0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
  [ADR-0005](../adr/0005-install-with-homebrew-first-and-mise-for-languages.md),
  [ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md),
  [ADR-0007](../adr/0007-give-desktop-apps-mises-tools-through-environment-d.md),
  [ADR-0008](../adr/0008-refuse-chezmoi-settings-that-make-chezmoi-and-lodge-disagree.md)
- Contracts: [setup repo spec](../specs/setup-repo.md),
  [command spec](../specs/lodge-command.md)
- Built in: [roadmap](../plans/roadmap.md), Phases 1 to 4
- Product: [vision](vision.md)
- Repository structure: [agent-ready repository](agent-ready-repository.md)
