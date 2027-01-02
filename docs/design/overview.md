# Lodge overview

Living document. Rationale:
[ADR-0004](../adr/0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
[ADR-0005](../adr/0005-install-with-homebrew-first-and-mise-for-languages.md),
[ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md),
[ADR-0007](../adr/0007-give-desktop-apps-mises-tools-through-environment-d.md),
[ADR-0008](../adr/0008-refuse-chezmoi-settings-that-make-chezmoi-and-lodge-disagree.md),
[ADR-0009](../adr/0009-ask-the-installers-about-a-tool-outside-the-catalog.md),
[ADR-0020](../adr/0020-build-the-window-on-frostui-and-run-every-call-as-a-job.md).
Contracts: the [setup repo spec](../specs/setup-repo.md), the
[command spec](../specs/lodge-command.md) and the
[window spec](../specs/lodge-window.md). Product: [vision](vision.md).
Order of work: [roadmap](../plans/roadmap.md).

**State on 2027-01-02:** the engine and 15 commands are built, and the
window has its shell and its five pages. The catalog
has 29 tools. Other Homebrew core formulae and tools from the mise registry
install without Lodge's settings (see [Architecture](#architecture)). A
section under [Design](#design) says what of it is built; the rest is
intent until its roadmap phase lands. Update each section in place when it does.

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
| `lodge/` | built; 29 catalog tools | The engine: choices, generated files, setup, install with a choice of installer and version, remove, apply, save, undo, history, status, the dry run, the check of chezmoi's configuration and the lock (ADR-0006; [spec](../specs/setup-repo.md)) |
| `lodge/catalog/`, `lodge/files/` | built | The catalog entries with their shell lines, Git settings and settings files, the two sets of Git settings, and the install script, built into the program |
| `cmd/lodge/` | built; 15 commands | Cobra handlers: parse flags, call `lodge/`, format output as text or JSON ([spec](../specs/lodge-command.md)) |
| `cmd/lodge-cli/main.go` | built | Entry point: `clix.App` runs the root command, with the version set by `-ldflags` |
| `internal/window/` | built: the shell and five pages | The window on [frostui](https://github.com/frostyard/frostui): its state, its job queue, its pages and the environment it gives the engine (ADR-0020; [spec](../specs/lodge-window.md)) |
| `cmd/lodge-window/main.go` | built | The window's entry point: reads `--dry-run`, `--version` and `--help`, then runs `window.Run` |
| `data/` | built | The desktop entry and the icons that the window's package installs ([ADR-0021](../adr/0021-package-the-window-alone-as-a-debian-package.md)) |
| `internal/repocheck/` | built | Tests about the repository: module path, no `kit` package, every make target `.PHONY`, every engine test names its home, the window starts no program and builds without CGO |
| `internal/testhome/` | built | What the tests of the engine, of the command and of the window share: the real chezmoi, stand-ins for Homebrew and mise, and a snapshot of a temporary home |
| `tests/e2e/` | built | Builds the real binaries: runs each command in a temporary home, and the window's options that open no window |

## Design

### The rules that keep it simple

1. **One layout.** Lodge manages only repos it created (ADR-0004).
2. **Your file loads ours.** `~/.bashrc` and `~/.gitconfig` are the person's.
   An entry before the person's lines loads Lodge's part, so the person's
   lines win. Any UTF-8 byte order mark stays first.
   A new setup removes [Snow's loader](#working-with-snow-manager)
   from `~/.bashrc`.
3. **Lodge's files are generated whole.** Nobody edits them by hand, and
   Lodge can write them again if nothing is in the way.
4. **One owner for everything.** Each tool has one installer (ADR-0005). Each
   key and alias in the catalog has one tool.
5. **Applying the repo does not require Lodge.** It holds plain files, plus one
   short script that calls `brew` and `mise`. That does not guarantee a working
   setup on macOS.
6. **Bash today.** [Phase 5](../plans/roadmap.md#phase-5--zsh-and-the-macos-command-large)
   plans Zsh on Linux first, then the macOS command. The macOS window is an
   open question ([ADR-0026](../adr/0026-plan-zsh-and-the-macos-command.md)).
   Fish remains an idea.

### The repo

```text
~/.local/share/chezmoi/
  .lodge.toml                         your choices         Lodge writes
  dot_bashrc                          ~/.bashrc            yours
  dot_gitconfig                       ~/.gitconfig         yours
  dot_config/lodge-user/bash/         personal Bash files  yours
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

`exact_` lets chezmoi remove obsolete generated files. Lodge stops if that
removal would take out a folder (see [Changing files safely](#changing-files-safely)).

The entry in `~/.bashrc` sources `~/.config/lodge/shell.bash`. The entry in
`~/.gitconfig` is `[include] path = ~/.config/lodge/gitconfig`.
See [Stopping with Lodge](../stopping-with-lodge.md) to remove them.
Before a new setup takes its lock, it checks that both paths are missing or
regular files it can read and write. A link or other unusable path stops the
setup without changing the home, also in a dry run ([setup repo spec](../specs/setup-repo.md#rules), rule 2).

`Status` reports commented-out Lodge startup entries and startup files
linked to `/dev/null` as inactive. Apply does not insert a line to repair
an inactive entry ([setup repo spec](../specs/setup-repo.md#rules), rule 7).

A new repo or clone takes shape in a fresh directory beside the source.
Lodge renames it into place after the first commit or after checking the
clone for `.lodge.toml`, and only after checking the staged repo's targets
for blocking paths. A retry ignores the unfinished directory a killed
process may leave ([setup repo spec](../specs/setup-repo.md#rules), rules
1 and 4).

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
defaults = true
```

The engine refuses changes to a setup whose choices it cannot read or
validate. When a choice may be from a newer Lodge, the command and window
suggest an update (setup repo rule 13).

Lodge leaves the person's chezmoi configuration file alone, and refuses to
use chezmoi while it has one of six settings that make chezmoi and Lodge disagree:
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

Steps 3 to 5 are for a tool outside the catalog, and are built
([ADR-0009](../adr/0009-ask-the-installers-about-a-tool-outside-the-catalog.md)): Lodge asks
`mise registry <name>` and `brew info --json=v2 --formula <name>` when the
tool is installed, and writes the answer into `[installer]`. A language is a
tool that mise builds in: its first backend is `core`. Lodge rejects formula
names written with a tap, such as `owner/tap/name`, but does not check the tap
of a formula Homebrew returns for a bare name. The tool keeps the formula's
own name, so `lodge install nvim` puts `neovim` in the setup. A catalog entry that Homebrew installs has the formula's own name too, so
`lodge install rg` and `lodge install delta` give the catalog's `ripgrep`
and `git-delta`. A
second computer reads the answer and asks nobody
([spec](../specs/setup-repo.md#rules), rules 23 and 24).

The Brewfile step uses `--no-upgrade`, so adding one tool does not update the
others. `mise use -g` writes a new tool to `~/.config/mise/config.toml`. Lodge
leaves that file out of the repo, and never writes it.

A computer has tools before it has a setup, and gets more outside Lodge.
`lodge status` lists them as "on this computer and not in your setup": the
formulae that Homebrew installed on request, and the tools that mise's own
config asks for. `lodge add <tool>` keeps one, with the installer that holds
it and, for mise, at the version its config asks for. When both hold the
tool, the order above decides, and `--with` chooses. After the change,
chezmoi runs the install script when its lists change
([ADR-0011](../adr/0011-keep-an-installed-tool-with-the-installer-that-holds-it.md);
[spec](../specs/setup-repo.md#rules), rules 34 to 36).

`lodge status` also lists a second copy of a tool of the setup: the copy of
the other installer, and an entry in mise's own config, which mise follows
before Lodge's `conf.d/lodge.toml`. Lodge removes neither. It prints what
does: `brew uninstall`, or deleting the tool's line in mise's config. None of
this makes a computer differ from its setup: a computer may have tools of its
own.

A tool of the setup that its installer does not hold is a difference: a
person ran `brew uninstall`, or mise lost the version. `lodge status` asks
Homebrew for every formula and mise for the tools it has installed, and
lists such a tool as not installed. `lodge apply`, and every other call
that applies, then runs the install script again and says what is still not
installed
([ADR-0019](../adr/0019-ask-the-installers-whether-they-hold-the-setups-tools.md);
[spec](../specs/setup-repo.md#rules), rules 70 and 71).

For a language already in the setup, `mise use -g` edits Lodge's own
`conf.d/lodge.toml`, which Lodge writes again at its next change. In a
terminal with Lodge's lines, that call stops and names `lodge install <tool>
--version <version>`, which records the version in the setup
([below](#pointing-brew-and-mise-the-right-way)).

### The catalog

The catalog ships inside Lodge. Each entry is a small file, plus a file of
shell lines or of Git settings when the tool needs one. Each entry has a
`[guide]` too; the example shows the basic fields:

```toml
name = "atuin"
about = "Search your shell history"
package = "atuin"
installer = "brew"
group = "shell"
keys = ["Ctrl+R"]
starter = true
```

| Group | On in the starter setup | Available |
| --- | --- | --- |
| Shell | starship, zoxide, fzf (Ctrl+T by default), atuin (Ctrl+R by default) | direnv, tmux |
| Files and text | bat, eza, fd, ripgrep | jq, micro, sd, yq, tealdeer |
| Git | delta, short aliases, sensible defaults, gh | glab, lazygit |
| System and scripts | none | btop, dust, dysk, just, shellcheck, shfmt, xh |
| Languages (mise) | none | node, python, go |

Other Homebrew core formulae and tools from the mise registry can be
installed without Lodge's settings.

All 29 tools of the table are built: `delta` is the entry `git-delta`, the
formula's own name. `lodge catalog` lists them by group and marks the ones
of the setup.

**The starter.** `lodge setup --starter` starts a new setup with the 10
tools of the middle column and with both Git sets on; `--tools` adds more
([ADR-0015](../adr/0015-start-from-a-starter-and-ship-a-tools-settings-file.md)).
It also seeds `env.bash`, `functions.bash` and `aliases.bash` under
`~/.config/lodge-user/bash/` where the paths are unused, and wires those
files into the end of `~/.bashrc`, after the existing startup lines
([ADR-0027](../adr/0027-seed-personal-bash-files-with-the-starter.md)).
It is a way to start, not a state: the setup holds plain choices, and
nothing records where they came from. `lodge setup` without the flag still
starts with the tools it is given. The window offers the same set: its
switch for the starter tools starts on.

**Bash additions on an existing setup.** The command and Home show the
block before asking. Yes seeds unused places and appends the shown block at
the end of `~/.bashrc`; no writes nothing. This is separate from Apply, and
the files and lines stay local unless kept and saved
([ADR-0028](../adr/0028-ask-before-loading-personal-bash-files.md);
[setup repo spec](../specs/setup-repo.md#rules), rule 75;
[roadmap, Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)).

**The guide.** `lodge guide` reads the setup’s choices and offers a first
thing to try with each catalog tool available on the path. Ask for a tool
by its setup name or command, such as `lodge guide rg`. The command does
not see the calling shell’s keys or functions, so its examples do not
use them. See [ADR-0029](../adr/0029-guide-from-the-setup.md), the
[command spec](../specs/lodge-command.md#the-guide-document) and
[Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium).

With the default key choice, `keys` states the keys that a tool's lines
bind in Bash's default keymap: Ctrl+R, Ctrl+T and Alt+C for fzf, and Ctrl+R
for Atuin. An entry with shell lines has an
`order`, and `shell.bash` loads the lines lowest first: mise, then Starship
(10), fzf (30), direnv (40), Atuin (80) and zoxide (90). The order is what
gives Ctrl+R to Atuin and leaves Ctrl+T with fzf, and what puts zoxide's
prompt hook last. Atuin loads with `--disable-up-arrow`, so the Up key
stays Bash's.

**Keep Bash keys** leaves the default integration alone unless chosen. In
that mode fzf supplies pickers without running its key-writing lines in
the parent Bash (so Lodge does not supply fzf completion). At the first
prompt in Bash 5.2 or newer, Lodge lets any personal Atuin initialization
stand and checks for occupied chords before binding its own. Ctrl+X h
uses Readline to run an accepted Atuin selection at the prompt. If the
chord is free but Atuin cannot use its Readline dispatch or `ATUIN_NOBIND`
is nonempty, Ctrl+X h opens fzf when available in the setup. When only
Lodge starts Atuin, unsetting `PROMPT_COMMAND` or replacing its whole
array before the first prompt also prevents Atuin from recording commands
in that session.
`lodge check` reports the Ctrl+X shortcuts it found in the person's Bash.

With **Keep Bash keys** on, a personal line below Lodge's block in
`~/.bashrc` that first loads `vte.sh` can stop VTE from sending window titles
and make it report exit status 0 at the prompt after a failed command.
`echo $?` still gives the actual exit status. If the system Bash startup
file does not already load VTE, move the line above Lodge's block.
If direnv is in the Lodge setup, a personal `eval "$(direnv hook bash)"`
line below the block can run the hook twice per prompt. Remove that line
and use Lodge's hook instead.

See [ADR-0030](../adr/0030-offer-a-choice-to-keep-bash-keys.md) and [the setup rules](../specs/setup-repo.md#rules).

**A tool's settings file.** An entry can name one file that Lodge writes to
`~/.config/lodge/` while the tool is in the setup (ADR-0015). Starship has
one, `starship.toml`: a prompt of one line with the folder, the Git branch
and status, the time of a long command, the folder's language and a mark
that turns red after an error. It uses no symbol that needs a patched font.
Lodge does not write `~/.config/starship.toml`, where Starship looks by
itself: that path is the person's. Starship's shell lines set
`STARSHIP_CONFIG` to Lodge's file only when the person has no file of their
own there and has not set the variable. To change the prompt, a person
writes `~/.config/starship.toml`, and `lodge add` keeps it
([spec](../specs/setup-repo.md#rules), rules 57 to 60).

**Git settings.** `~/.config/lodge/gitconfig` holds four kinds of lines, in
one order ([ADR-0014](../adr/0014-write-git-settings-from-two-switches-and-the-catalog.md)):

| Part | From | Holds |
| --- | --- | --- |
| `[user]` | `name` and `email` of `[git]` | Who the person is on a commit |
| Defaults | `defaults = true` | 7 settings: `main` as the first branch, a push that sets its upstream, a pull that rebases, a fetch that prunes, a rebase that stashes, moved lines in colour, and `zdiff3` conflict marks |
| Aliases | `aliases = true` | 16 short names, such as `git st`, `git co`, `git lg` and `git unstage` |
| A tool's settings | The tool is in the setup | `git-delta`: delta as the pager and as the filter of `git add -p`. `gh`: GitHub's credential helper |

A set is all or nothing: `lodge git` shows each line of a set, and a line of
the person's own in `~/.gitconfig` wins over any of them. No two parts set
the same key. A tool's setting that runs the tool looks for it first with
`command -v`, because the setup's files reach a second computer before its
tools do, and an install can fail. Without the guard, `git diff` ends with
an error where delta is missing. For `gh`, Lodge writes the helper line
only; `gh auth login` signs in. The defaults leave `core.excludesFile`
alone, so Git keeps reading `~/.config/git/ignore`, a file that `lodge add`
can keep ([spec](../specs/setup-repo.md#the-git-settings), rules 51 to 55).

### Clash checks

- **Inside the catalog:** a test starts a real Bash with each entry loaded and
  records the keys, aliases, functions and prompt commands it adds. Two tools
  that set the same one fail the test, except Ctrl+R, which fzf and Atuin
  both bind and Atuin gets. An entry whose stated keys are wrong fails it
  too.
- **With the terminal:** a test runs a Bash on a pseudo-terminal with the
  terminal's own startup script loaded (on Snow forky,
  `/etc/profile.d/vte-2.91.sh`) and requires that the window title and the
  last command's exit status reach the terminal as they do without Lodge.
  It also requires no fewer prompt marks than a new account's Bash sends.
  That is none: the `~/.bashrc` of a new account sets the prompt after the
  terminal's script marked it, so Lodge does not put the marks back after
  Starship
  ([ADR-0017](../adr/0017-leave-the-terminals-prompt-marks-as-a-new-account-has-them.md)).
- **With the person's files:** `lodge check` starts Bash twice, with a time
  limit: once with only the tools' lines, and once with the person's startup
  files. It compares aliases, functions, keys and prompt commands. A clash
  is information, not an error, because the person's line wins. It also
  reports a tool that the person's lines switched off by accident, such as
  a line that replaces `PROMPT_COMMAND`, and a tool whose lines do nothing.
  Lodge's own `brew` and `mise` are part of the comparison.

All three are built
([ADR-0013](../adr/0013-compare-two-real-shells-to-find-clashes.md)). The
first two need the real programs, so they run on a computer that has them
and skip elsewhere: GitHub's CI does not run them. Not built: the offer to
turn a tool's alias, function or key off.

`lodge check` runs the person's startup files, just as opening a terminal
does. It runs only when asked, and a dry run starts no shell.

### Commands

| Command | What it does |
| --- | --- |
| `lodge setup [repo]` | Start a new setup, or bring yours to this machine. `--starter` starts with Lodge's starter tools and Git settings |
| `lodge catalog` | List the catalog's tools by group, and mark the ones of the setup |
| `lodge guide [tool]` | List the setup’s tools. Show examples for catalog tools on the path |
| `lodge status` | Show what is different on this computer |
| `lodge install <tool>` | Choose the installer, save it, install it. `--with` and `--version` override |
| `lodge remove <tool or file>` | Take it out of the setup. For a tool, print the command that uninstalls it; a file stays where it is |
| `lodge add <tool or file>` | Keep something that is already here |
| `lodge save` | Save edits made to the person's own files |
| `lodge check` | Compare the person's shell with what the setup's tools set up, and list catalog keys or observed Keep Bash keys shortcuts |
| `lodge git` | Show the Git settings of the setup. With `--name`, `--email`, `--aliases on\|off` or `--defaults on\|off`, change them |
| `lodge shell` | Show the Bash key choice, or change it with `--keep-bash-keys on\|off` |
| `lodge undo` | Reverse the newest change if Lodge can undo it |
| `lodge history` | List the changes of the setup, the newest first, and say whether `lodge undo` reverses the newest |
| `lodge apply` | Bring this computer in line with the setup, such as after an install that failed, or after a new release of Lodge |
| `lodge sync` | Bring the changes of the setup's Git repo here, apply them, and send this computer's. `--to` names that repo the first time |

All fifteen are built; the [command spec](../specs/lodge-command.md) is their
contract. Every command takes `--dry-run`, which checks and reports without
changing anything, and `--json`.

`add` and `remove` take a tool or a file. A name with a `/`, or one that
starts with `.` or `~`, is a file; a bare name is a tool, so a file in the
working directory is `./name`.

**After a new release of Lodge.** The files that Lodge writes follow from
the choices and from the catalog inside the program, so a new release can
write them differently: new lines for a tool, or a settings file that did
not exist. `lodge status` lists such files, and `lodge apply` writes them
again as one change before it applies, unless a check stops the refresh
(ADR-0015; [spec](../specs/setup-repo.md#rules), rule 61). `lodge setup` does the
same on a second computer. `lodge undo` does not take that change back,
because the choices did not change. Lodge does not record which release
wrote the files, so two computers should run the same release.

Each change is one local commit. Only `lodge sync` pushes, because the repo
may be public. For the same reason, Lodge puts no secret that it can find
into the repo
([ADR-0010](../adr/0010-keep-secrets-out-of-the-setup-repo.md)): `lodge add`
refuses files that usually hold secrets, such as SSH private keys and saved
logins, and `add`, `save` and a new `setup` scan the files they record.
`--no-scan` skips the scan for a finding that is not a secret.

`lodge sync` works with one Git repo, the push destination of `origin` in the setup repo
([ADR-0012](../adr/0012-sync-through-the-setups-git-repo.md)). A new setup's
first sync sends `main`. When a bare repo still points to a branch that does
not exist, `lodge setup REPO` checks out and tracks `main` if it is there,
without changing the remote ([setup repo spec](../specs/setup-repo.md#rules),
rules 1 and 37). `sync` starts only when the person's edits are saved, and
scans present files and the blobs added or changed by outgoing commits
([ADR-0025](../adr/0025-scan-unsent-setup-history.md)). A remote with no branches gets the whole setup,
even if it held the setup before ([ADR-0023](../adr/0023-check-folder-types-before-applying-a-setup.md)).
`sync` uses the setup repo's Git settings even when fetching into a temporary
object store for the incoming path check (rule 43). When two computers both
changed the setup, it makes one merge commit: Git merges the person's own
files, and Lodge merges the choices in `.lodge.toml` and writes its own
files again from them. A plain `git merge` of two installs stops with
conflicts in `.lodge.toml` and in two generated files. When both
computers changed one choice, or the same lines of a file, in two ways,
`sync` stops without making a commit or changing the worktree or home files.
The person makes the same choice here and runs it again. `lodge status`
lists the changes that are not sent, and `lodge undo` does not reverse the
merge commit.

### Pointing `brew` and `mise` the right way

Lodge's `shell.bash` ends with two small shell functions, `brew` and `mise`
([ADR-0016](../adr/0016-stop-the-other-installer-in-the-shell.md);
[spec](../specs/setup-repo.md#rules), rules 63 to 69). This is built.

- **`brew install <tool>` stops** for a tool that Lodge installs with mise:
  the catalog's languages, and a tool that the setup gives to mise.
- **`mise use -g <tool>` stops** for a tool that Lodge installs with
  Homebrew, and for a tool of the setup that mise installs, whose version
  Lodge writes. `mise use` in the home directory counts, because mise
  writes its global config there.
- **A stop prints what to run:** `lodge install <tool>`, and the call as
  typed after `command`, which goes past Lodge. It ends with status 1, and
  the installer is not called.
- **Everything else goes on as before:** a tool that Lodge does not know, a
  folder's tools (`mise use` in a project), a cask, every other subcommand,
  and every script, because a shell that is not interactive has no
  function of Lodge's.

```
$ brew install node@22
lodge: Lodge installs node with mise, so that one installer holds each tool. To install it:
  lodge install node --version 22
To go on with Homebrew:
  command brew install node@22
```

The lines hold the names as fixed lists, written with the file, so the
shell starts no program to decide. The lists follow the setup: a tool that
the setup gives to the other installer moves with it, and a new terminal
has the new lists.

The functions come last in `shell.bash`, so that they wrap the function
that `mise activate` sets up: `mise deactivate` and `mise shell` still
change the shell they run in. `lodge check` compares them like a tool's
lines, under the name `lodge`. A person who does not want them writes
`unset -f brew mise` after Lodge's line in `~/.bashrc`, and `lodge check`
then lists both.

Not built: a stop for Homebrew's other names of a formula (`brew install
nodejs` goes on), a note after the right installer that names `lodge add`,
and a switch in `.lodge.toml`.

### Changing files safely

1. **Look first.** Before every change Lodge reads `chezmoi status` and
   chezmoi's record of what it wrote, and sorts each difference: an edit of
   the person's (left alone), a file chezmoi never wrote (in the way), a
   Lodge file changed by hand (in the way), or a change from the repo
   (applied). chezmoi can write some files and then stop at a conflict, so
   Lodge stops before it starts.
2. **Never overwrite silently.** A home file in the way stays as it was
   unless the person allows replacement. Lodge copies each such file to
   `~/.local/share/lodge/backups/` first, keeping a file link as a link
   with its original target. Later: for a Lodge file that was
   edited by hand, offer to move the edit into the person's own file.
   If a Git-ignored personal path is in the way of a setup repo write or
   removal, Lodge asks the person to move it out of the repo. The check
   leaves out the exact paths of Lodge's generated files. Separately, if
   Git would leave a source file Lodge needs to write out of a commit,
   Lodge names it and asks the person to adjust their ignore rules. A
   refresh checks only the source files it needs to write ([setup repo
   spec](../specs/setup-repo.md#rules), rule 73).
3. **Check types and leave folders in place.** A folder where the setup
   needs a file or link, and a file where it needs a folder, stop the call.
   So does a subtree that chezmoi would remove under `~/.config/lodge`.
   Move the blocking path and try again; `--replace` does not override
   the folder refusal. For an existing setup, `AddFile` refuses a linked
   parent before taking the lock unless the repo already holds it as a
   directory ([setup repo spec](../specs/setup-repo.md#rules), rule 30).
   Of the directories already present, Lodge passes only its own
   `~/.config/lodge` to chezmoi to repair its permissions. See
   [ADR-0023](../adr/0023-check-folder-types-before-applying-a-setup.md).
4. **Apply in two steps.** Files first, non-recursively, with
   `--less-interactive --error-on-conflict --exclude=scripts`. For a
   backed-up or repairable path, Lodge records the state that may be
   changed, so the conflict check still runs. Then the install script,
   with `--include=scripts --error-on-conflict`. In one step,
   `--less-interactive` refuses to re-run the script after the tool list
   changes. When the script fails, the change stays in the repo and a later apply finishes it.
   chezmoi runs the script only when one of the two lists changed. When an
   installer lost a tool of the setup, Lodge takes the script out of
   chezmoi's record first, so that chezmoi runs it (ADR-0019).
5. **Show a change before making it.** A dry run checks for paths in the
   way, then lists the files it would write and says whether the install
   script would run. It changes nothing in the home or setup repo
   and takes no lock. An import and an incoming Sync can check for folders
   in a temporary checkout. Later: list the packages too.
6. **One writer.** The command and the window share a lock.
7. **Check chezmoi's own settings first.** A setting that makes chezmoi
   commit or push by itself, write symlinks, or use another repo or home
   stops the call before the lock (ADR-0008).
8. **Scan what goes into the repo.** Before `add`, `save` or a new `setup`
   records a file of the person's, chezmoi scans it for secrets, in a dry
   run against an empty directory. A finding stops the call before it
   writes the repo or the person's files (ADR-0010). `sync` scans the
   person's present files and outgoing history before it sends a commit. If the other repo has no
   branches, every commit is outgoing again (ADR-0023).
9. **Never leave a merge half-made.** `sync` checks the choices of both
   computers before Git touches the working tree, and takes a merge back
   when Git cannot merge a file. It never forces a push (ADR-0012).

Undo may reverse the newest change: an install or removal, a kept tool,
a kept or forgotten file, a change to Git settings, or an undo.
`lodge history` says whether the newest change is of a kind that undo
reverses ([spec](../specs/setup-repo.md#rules), rules 9 and 72).
Undo does not uninstall: `lodge remove` prints the command that does. It
leaves a file of the person's as it is, and it does not reverse a save,
because that would write over the person's file with older content.

Steps 1 to 9 are built and tested; the
[spec](../specs/setup-repo.md#rules) names the test for each rule.

### Apps outside the terminal

An editor started from the desktop loads no shell file. Lodge writes
`~/.config/environment.d/lodge.conf`, which puts mise's shims on the
session's `PATH` while the setup has a tool from mise
([ADR-0007](../adr/0007-give-desktop-apps-mises-tools-through-environment-d.md)).
It takes effect at the next login.

### The window

The window uses frostui, the same kit as Snow Manager. It calls the same Go
package as the command, so it can do nothing the command cannot
([ADR-0020](../adr/0020-build-the-window-on-frostui-and-run-every-call-as-a-job.md);
[spec](../specs/lodge-window.md)).

| Page | State | What is there |
| --- | --- | --- |
| Home | built | What is different on this computer, with a choice for each |
| Tools | built | The catalog, with switches, and who installs each tool |
| Shell and Git | built | Options, and a list of every key and alias with its owner |
| Your files | built | Files the person owns, with edits waiting to be saved |
| History | built | Changes, with undo when the newest can be undone |

**Built:** the program `lodge-window`, frostui's command-center shell (top
bar with a command palette, rail, console, status bar) and Home. Home shows
each list of `Status` that has an entry, with a button for each list that a
call brings in line: save, apply, sync, and write the files again. On a computer
without a setup it starts one or brings one from a Git repo. The **Bring your
setup here** card [warns about running code from the repo](../specs/lodge-window.md#rules).
Home also lists tools outside the setup and says that keeping one from the
Tools page may install it. Lodge writes over a file only after a question
that lists the files. If a listed file changes or another file needs approval,
Home refreshes without replacing those files.

**Tools** shows the catalog by group, with a switch for each tool: on
installs it, off takes it out of the setup. Under the catalog are the
setup's tools from outside it, a form for Homebrew core formulae and tools
from the mise registry, and the tools that this computer has outside the
setup, each with a button that keeps it.

**Shell and Git** has the person's name and email address for Git, a
switch for each of the two sets of Git settings, and the settings of each
set and of the tools. It lists every key that a tool of the setup binds,
with the tool that has it. A button checks the shell
([ADR-0013](../adr/0013-compare-two-real-shells-to-find-clashes.md)): the
check runs the person's startup files, so nothing but the button starts
it.

**Your files** lists the files of the person's that the setup keeps,
and says which has edits that are not saved, which is gone and which lost
Lodge's entry. It keeps another file by its path, and takes one out; the
file stays on the computer.

**History** lists the changes of the setup, the newest first, with the
time and the commit of each. The changes of another computer that a sync
brought are among them, and a change that is not sent says so. A button
undoes the newest change shown, when it is still newest and the engine can
reverse it; when the change shown cannot be undone, the page says why. If a
different change is newest, the window reports that and refreshes History.

**A change.** A button makes one call of the engine, as a job that cannot
be stopped; the window does not close while it runs. The job then asks the
engine about the computer again, and a message in a strip under the status
bar says what the call did or why it failed, with the next step. The strip
is outside the page, so the message shows wherever the page is scrolled and
the page does not move, except as far as keeps the switch or the button
that asked for the change in view above the strip. The words are the window's
own: they name a button where the command's text names a command.

**How it works.** `internal/window` keeps one state: the shell, a job
queue, a console and a snapshot of what the engine last said. Every call of
the engine is a job of that queue, one at a time, so a read never sees half
of a change. A job runs off the UI thread and hands its result back to it;
the pages then draw from the new snapshot. The window looks at the computer
when it opens, when it gets the focus back, and on Ctrl+R.

**The engine's `PATH`.** A window that starts from the desktop gets the
session's `PATH` and reads no shell file. The window puts Homebrew's `bin`
and `sbin` first on the `PATH` it gives the engine, and `~/.local/bin`
last, when they exist and are not on it. On Snow the session's `PATH` holds
Homebrew already (`/etc/profile.d/snosi-brew.sh`, observed on 2027-01-01).

**The build.** MyGo loads GTK 4 at run time, so the window builds with
`CGO_ENABLED=0`, as the command does. It needs GTK 4 and Pango with cairo
at run time; its tests need Pango with cairo and one font.

### Working with Snow Manager

Snow Manager's "A nicer terminal" covers the same seven shell tools through
Snow's own snippets (snosi ADR-0064). A new `lodge setup` removes Snow's
line from `~/.bashrc`, so nothing loads twice
([spec](../specs/setup-repo.md#rules), rule 2). Snow Manager cannot do it
afterwards: it does not change the startup file of a home that has a
chezmoi repo. Lodge leaves Snow's links in `~/.config/snow/shell/`, which
do nothing without the line. It does not look for the line after the
setup: `lodge status` and `lodge check` do not report its presence. With
Keep Bash keys on, a selected Atuin snippet that actually runs gets to
initialize Atuin first; a saved link alone does not own a key. Later,
Snow Manager should notice Lodge and link to it instead of showing its
own switches.

## Operational notes

Each of these cost a failed prototype run:

- **chezmoi overwrites a file it has never written.** `--error-on-conflict`
  alone replaced an existing `starship.toml` on a first apply. With
  `--less-interactive` the apply stopped and kept the file.
- **The conflict flags both matter for a folder.** Observed on
  2027-01-01 with chezmoi 2.75.1: `--error-on-conflict` alone replaced an
  unrecorded folder with a file. Adding `--less-interactive` kept the
  folder and failed the apply. The test covers a first write to that
  path, not arbitrary concurrent edits inside chezmoi.
- **chezmoi is not all-or-nothing.** An existing `~/.gitconfig` stopped a
  first apply after `~/.bashrc` was already written.
- **`--less-interactive` blocks a changed `run_onchange_` script.** Hence the
  two-step apply.
- **chezmoi can prompt.** Run it with `--no-tty` and standard input closed, or
  a background run hangs on "has changed since chezmoi last wrote it".
- **Replacing `PROMPT_COMMAND` can drop earlier hooks.** A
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
  that Undo reads. Lodge reads `chezmoi dump-config` before each call
  that uses chezmoi (ADR-0008).
- **`chezmoi dump-config` reports the `--source` it was given.** Ask without
  `--source` and `--destination` to learn what a `chezmoi` command typed by
  the person uses.
- **chezmoi keeps its record of what it wrote beside its configuration
  file.** A `--config` in another directory starts a second record.
- **The install script can succeed without installing.** An installer that
  cannot be found is skipped with a line on standard error, so that a
  machine without the installer still gets its files. The command shows the
  script's output, and its wording does not claim an install. The call
  asks the installers afterwards and lists the tools that are still not
  installed, and so does `lodge status` (ADR-0019).
- **chezmoi creates `~/.config` for its own record, then stops on it.** On
  a home with no `~/.config`, `chezmoi apply` first made
  `~/.config/chezmoi` (mode 0700 for both), then met `.config` among its
  targets with another mode than its own default, and exited 1 without a
  message under `--error-on-conflict`. Lodge creates `~/.config` first and
  does not hand it to chezmoi (spec rule 27).
- **`exec.LookPath` reads this process's `PATH`.** The programs Lodge runs
  get `Options.Env`. `Client.find` looks on that `PATH`, so a test never
  reaches the developer's Homebrew. `exec.Command` with a bare name does
  the same lookup as `exec.LookPath`: observed on 2027-01-01, when a
  window whose own `PATH` had no Homebrew folder could not start chezmoi
  (`exec: "chezmoi": executable file not found in $PATH`). `Client.command`
  starts each program from the place `Client.find` gives.
- **Atuin brings bash-preexec.** `atuin init bash` (18.30.1) installs a
  `DEBUG` trap and puts `__bp_precmd_invoke_cmd` first in `PROMPT_COMMAND`.
- **`fzf --bash` binds Ctrl+R too.** The lines that load later win the key.
- **chezmoi sets a file's permissions from its name in the repo and the
  umask.** A file that others can read gets what the umask leaves, on every
  computer: the owner's `~/.bashrc` went from 0644 to 0664 in `lodge setup`
  (umask 0002). A file that only its owner can read stays private.
  `lodge add` says when the permissions change (spec rule 31), and refuses a
  file in `~/.ssh` that others can read (spec rule 30).
- **`chezmoi re-add` records a secret and only warns**, and it has no
  `--secrets` flag. `chezmoi add --dry-run --secrets=error` scans without
  writing a file, but creates the source directory when there is none. So
  Lodge scans against an empty directory of its own (ADR-0010).
- **`git status` writes.** It refreshes the index under a lock, which
  changed the time of the repo's `.git` on every `lodge status`. Lodge
  passes `--no-optional-locks` (spec rule 33).
- **mise follows its own config before Lodge's.** With `node` in both
  `~/.config/mise/config.toml` and `conf.d/lodge.toml`, mise used the
  version of `config.toml`. `lodge status` lists such an entry as a second
  copy (spec rule 34).
- **`mise unuse -g` edits Lodge's file too.** It took a tool out of
  `config.toml` and out of `conf.d/lodge.toml`. `mise unuse --path` changed
  the named file only. Lodge prints neither: it says to delete the line
  (ADR-0011).
- **`mise ls` writes.** In a home without mise's state it created
  `~/.local/state/mise/`. `lodge status` reads `config.toml` itself for
  the tools outside the setup. It does ask mise whether it holds the
  setup's tools, when the setup takes one from mise (ADR-0019): in a home
  where mise never ran, that question creates the folder, once.
- **`mise ls` asks the network about a tool that is not installed.** It
  took 5 seconds for 3 such tools. With `MISE_OFFLINE=1` it took 0.02
  seconds, and left out a tool at `latest` that is not installed. Lodge
  sets the variable, and counts a tool that is left out as not installed.
- **chezmoi keeps the install script's last text in its record**, under
  the script's path in the bucket `entryState`. Deleting that key made
  chezmoi run the script again. Lodge deletes only that key: the bucket
  also holds the record of every file.
- **`brew leaves` leaves out a formula that another one depends on**, also
  when the person installed it on request. Lodge asks
  `brew list --formula --installed-on-request` (ADR-0011).
- **A plain `git merge` of two installs conflicts in three files**:
  `.lodge.toml`, whose tools are one line, and the generated `Brewfile` and
  `shell.bash`. `git rebase` stops on the same three, and `chezmoi update`
  runs a rebase. So `sync` merges the choices itself and writes Lodge's
  files again (ADR-0012).
- **A remote's branch can be missing while the repo is not empty.** A push
  would put the setup beside the branches already there. `sync` refuses
  such a repo (spec rule 37).
- **Git asks on the terminal when it has no password.** `sync` runs Git
  with `GIT_TERMINAL_PROMPT=0`, so a missing password is an error (spec
  rule 43).
- **Bash keeps its prompt commands in three places.** `PROMPT_COMMAND` is a
  string or an array, and bash-preexec, which Atuin brings, keeps
  `precmd_functions` and `preexec_functions`. `lodge check` reads all three.
  A line `PROMPT_COMMAND='echo hi'` on an array replaces its first element
  only: Starship's and direnv's commands were gone, and zoxide's and Atuin's
  stayed.
- **Bash 5.3 prints `bind -X` without a colon**, and a newline in a macro
  as `\C-j`. A key that was bound again or removed is no longer in that
  list.
- **An interactive Bash without a terminal writes two lines to standard
  error** (`cannot set terminal process group`, `no job control in this
  shell`), and still runs `bind`. `lodge check` takes them out of an
  error's text.
- **A startup file can rename what a script calls.** An alias `printf`, a
  function `bind`, `IFS=:` and `set -u` each changed or stopped a plain
  script that printed the shell's state. Lodge's lines call each builtin as
  `\builtin`, and set their options for themselves only (spec rule 48).
- **Git stops when its pager is missing.** With `core.pager = delta` and no
  `delta`, `git diff` in a terminal ended with status 128, and `git add -p`
  with status 1 for a missing `interactive.diffFilter`. A tool's Git
  setting that runs the tool looks for it first (ADR-0014).
- **`core.excludesFile` replaces `~/.config/git/ignore`**; it does not add
  to it. Lodge's defaults do not set it.
- **Lodge's own Git reads the person's Git settings**, Lodge's defaults
  included: `pull.rebase`, a pager, aliases. Lodge calls `fetch`, `merge`
  and `push` with their arguments written out and never `pull`, and a test
  runs `sync` with both sets on (spec rule 55).
- **delta asks the terminal for its colours before it prints.** In a
  pseudo-terminal that never answers, `git add -p` with Lodge's filter line
  did not end when its answer was sent at once. With the answer sent 3
  seconds later it ended, as it did with delta's own documented line. Not
  run: delta's own line with an answer sent at once.
- **mise's shim for `go` puts mise's tool folders on the `PATH` of the
  tests.** A run that must find only Homebrew's programs uses Homebrew's
  `go` and its own `PATH` (see `AGENTS.md`).
- **Go's module index remembers the archived Lodge** (ADR-0006): no version
  below v0.8.0, no top-level `kit`.

### Releases

See the [installation instructions](../../README.md#install) for how to
get the command and window. Here is how a release is made
([ADR-0018](../adr/0018-release-the-command-from-v0-8-0-as-a-cask.md),
[ADR-0021](../adr/0021-package-the-window-alone-as-a-debian-package.md),
[ADR-0022](../adr/0022-request-apt-publication-for-the-window.md);
[window package spec](../specs/lodge-window.md#the-package),
[roadmap, Phase 3](../plans/roadmap.md#phase-3--the-window-medium)):

- **The version** comes from svu over the Conventional Commit messages
  (`.svu.yml`). The first version is v0.8.0, because Go's module index holds
  v0.1.0 to v0.7.2 of the archived repository (ADR-0006); `make tag-check`
  refuses a lower one.
- **The tag** comes from `make bump`, which the maintainer runs on `main`
  after the gate. `make bump-version` prints the version and changes
  nothing.
- **The release** comes from `.github/workflows/release.yml` on a pushed
  `v*` tag: the version and token checks, `make ci` with the Pango and the
  font that the window's tests draw with, then GoReleaser Pro. It publishes
  the command for linux amd64 and arm64 as archives with `checksums.txt`
  and build provenance.
- **The install** of the command is a cask, `Casks/lodge.rb`, that
  GoReleaser proposes to `frostyard/homebrew-tap` as a pull request. It
  depends on the formula `chezmoi` only ([ADR-0024](../adr/0024-install-mise-separately.md)).
  Lodge uses mise to install language tools. To install mise, run this in a terminal: `curl -fsSL https://mise.run | sh` (it installs ~/.local/bin/mise).
  The command and window show that advice when they need mise and cannot
  find it. Lodge never runs the command. It uses mise on `PATH` first,
  then `~/.local/bin/mise` if executable. When the setup uses mise, Lodge's
  interactive Bash lines make the same fallback available before activation
  ([setup repo spec](../specs/setup-repo.md#rules), rule 74).
- **The window** comes as a Debian package, `frostyard-lodge-window`, for
  amd64 and arm64. It holds the program, a desktop entry and an icon, and
  not the command. It depends on GTK 4, Pango with cairo and Git. The
  release attaches it to the GitHub release. After attestation, the
  workflow asks `frostyard/apt-publisher` to publish it.

Still to come: the rolling `dev` prerelease of core ADR-0012 and release
notes from `changelog.d/`.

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
| A chezmoi configuration with `git.autoCommit`, `git.autoAdd`, `git.autoPush`, `mode = "symlink"`, a `sourceDir` or a `destDir` stops the tested calls before they write anything | `TestChezmoiSettingsThatDoNotFitStopLodge` |
| Each of 8 rules, broken on purpose in a copy of the code, made a test fail: the `--dry-run` flag, the dry run of an install, the configuration check, the script's live output, `--silent`, the chosen installer, the order of check and lock, and a second setup with tools | the tests the specs name |

The second slice added tools outside the catalog and four catalog entries.
Observed on 2026-12-31, same machine, with Homebrew 7.0.25, mise 2026.12.22,
Bash 5.3.15, and from Homebrew: Starship 1.28.1, fzf 0.77.0, direnv 2.38.2,
Atuin 18.30.1, zoxide 0.11.0. The homes were throwaway directories, and the
script that typed into the pseudo-terminal was not kept:

| Observed | How |
| --- | --- |
| `lodge setup --tools bat,zoxide,node` on a copy of the owner's `.bashrc`, `.gitconfig`, `.profile` and `.bash_profile`: one line added to `.bashrc`, two to `.gitconfig`, a copy of each kept; `brew bundle` reported both formulae in use; mise installed Node into that home | The binary of `25d8143`, with the real `brew` and `mise` on `PATH`. Both formulae were installed already, so Homebrew installed nothing |
| There, `install node --version 24`, `remove zoxide`, `undo` and `save` did what they print, and `z` went and came back in an interactive Bash | Same |
| `lodge setup --dry-run` and `lodge status` on the owner's real home: no file and no directory was created or changed | Timestamps of `.bashrc`, `.gitconfig`, `~/.config`, `~/.local/share` and `~/.local/state` before and after, and a search for newer files |
| `lodge install rg` there, with the real Homebrew: `ripgrep` is in `tools`, `[installer]` says `brew`, the Brewfile lists it, and `brew bundle` ends with "7 Brewfile dependencies now installed". With the real programs, `install go` picks mise, `install delta` picks Homebrew's `git-delta`, `install jq --with mise` picks mise, and an unknown name is refused | The binary of this branch, in the second throwaway home; the last four as dry runs |
| With the six shell tools in a stock Debian account and the terminal's script loaded: Ctrl+R is bound to Atuin and opens it, Ctrl+T is bound to fzf, `z` is a function, and direnv's hook is in `PROMPT_COMMAND` | An interactive Bash in a pseudo-terminal with `VTE_VERSION` set, login and non-login; `bind -X` and `bind -s` |
| There, after `(exit 7)`: the prompt's arrow turns red, `STARSHIP_CMD_STATUS` is 7 and the terminal gets `vte.shell.postexec=7`; the window title escape is sent at every prompt | Same |
| There, the Up key stays Bash's `previous-history`. fzf's lines alone bind Ctrl+R to fzf's own history search, so the order is what gives the key to Atuin | `bind -p` and `bind -X`, in that Bash and in a Bash with only `fzf --bash` |
| That Bash starts in 0.4 seconds | Same; 1 run each |
| `brew info --json=v2 --formula` answers in 0.4 seconds: the formula's own name for an alias (`delta` gives `git-delta`), and exit status 1 with `No available formula` for an unknown name. `mise registry <name>` answers in 0.01 seconds: the backends in order (`core:node`), and exit status 1 with `not found in registry` | The real programs, 1 run each |
| Each of 9 rules, broken on purpose in a copy of the code, made a test fail: a language goes to Homebrew, the alias is kept, both installers are asked although one was chosen, shell lines in name order, no `~/.config` before chezmoi, no check for chezmoi and Git, the installer of an outside tool is not written, a tool in the setup is asked about again, and the process's `PATH` finds the installers | the tests the [spec](../specs/setup-repo.md#rules) names in rules 23 to 27 |

The third slice added the person's own files and the scan for secrets.
Observed on 2026-12-31, same machine, chezmoi 2.75.1 and Git 2.53.0, on the
branch `phase-2-add` from commit `2cfb509`. The token and the key were made
up for the runs:

| Observed | How |
| --- | --- |
| The owner's real home has a setup: one commit, `Start the setup`, of 2026-12-31 13:01 -0500, with `bat`, `node` and `zoxide`. `lodge status` from commit `2cfb509` reports that the computer matches it | `git log` in `~/.local/share/chezmoi`, and `lodge status`; the owner ran the setup (read in the log, not watched) |
| There, `~/.bashrc` has mode 0664 and the copy that the setup kept has 0644; the umask is 0002 | `stat` on both files |
| There, each `lodge status` from commit `2cfb509` changed the time of `~/.local/share/chezmoi/.git`, and no file in it | `stat` before and after, 2 runs |
| In a throwaway home: `lodge add` kept a Starship settings file, an SSH `config` of mode 0600 and a public key; refused a private key by its name and an `.npmrc` with a made-up token by its content; and refused a folder, a link, Lodge's own file, a file of the repo and `/etc/hostname`. `status` listed the files, and `remove` and `undo` did what they print | The built binary, by hand, 1 run each |
| There, the public key went from mode 0644 to 0664, and `lodge add` said so | Same |
| `chezmoi re-add` wrote a token line of `~/.bashrc` into the repo and exited 0; `chezmoi add --dry-run --secrets=error` exited 1 for the same file and changed nothing | In that home, 1 run each |
| In a home with no setup, `chezmoi add --dry-run --secrets=error` created an empty `~/.local/share/chezmoi` | `find` before and after |
| Each of 25 rules, broken on purpose in a copy of the code, made a test fail: 15 for the files (the names, the limits, what is Lodge's, the apply after the add, undo, the dry runs, `git status`) and 10 for the scan (save, a new setup and its dry run, the empty directory, the skip and the names, every file scanned, `--no-scan`, the advice) | `go test` on the changed copy, with `LODGE_TEST_CHEZMOI` set |
| `go test ./lodge/ ./tests/e2e/` passes under umask 0002, 0022 and 0077 | 1 run each |

The fourth slice added the tools that are here already. Observed on
2026-12-31, same machine, Homebrew 7.0.25 and mise 2026.12.22, on the branch
`phase-2-inventory` from commit `083db84`:

| Observed | How |
| --- | --- |
| Homebrew lists 35 formulae installed on request, of 136 installed, in 0.5 seconds. mise's own config asks for 12 tools, 2 of them named by a backend. 8 names are in both lists | `brew list --formula --installed-on-request --full-name -1`, `brew list --formula -1` and `mise ls --global --json` in the owner's home, 1 run each |
| In a throwaway home with a setup of `bat`, `zoxide` and `node`, the real Homebrew on `PATH` and a copy of the owner's mise config: `lodge status` reports that the computer matches, lists 33 formulae and 8 mise tools as not in the setup, 2 names that Lodge does not take, and `bat` and `node` as second copies in mise's config | The built binary; the setup was made with the stand-ins, so nothing was installed |
| That `lodge status` left all 994 files and folders of the home with the same permissions, sizes and times, and took 0.61 seconds with Homebrew on `PATH` and 0.05 seconds without | `find` before and after; the second run of each |
| With `node` in mise's own config at `22.1.0` and in `conf.d/lodge.toml` at `lts`, mise reports `22.1.0` from its own config | `mise ls --json` in a throwaway home with `MISE_OFFLINE=1`; nothing was installed |
| `mise unuse -g node` took `node` out of both files; `mise unuse --path` and `mise unuse --no-prune --path` changed the named file only | Same home, 1 run each |
| `brew info --json=v2 --formula` has an `installed` list: 1 entry for an installed formula, none for one that is not | The real Homebrew: 4 installed formulae, 1 of them also by its alias, and `cowsay`, which is not installed |
| Each of 33 rules, broken on purpose in a copy of the code, made a test fail: 11 for the lists of `status` (what counts as in the setup, the copies, the names Lodge does not take, an answer that failed, the question to Homebrew, `clean`), 13 for `AddTool` (who holds a tool, the order when both do, `--with`, the version, the alias, the catalog's settings, the copies, the trailer, a tool of the setup), 8 for the command (a bare name, `--with` for a file, the text and the JSON keys) and 1 for the stand-in | `go test` on the changed copy, with `LODGE_TEST_CHEZMOI` set |

The fifth slice added `lodge sync`. Observed on 2026-12-31, same machine,
Git 2.53.0 and chezmoi 2.75.1, on the branch `phase-2-sync` from commit
`724bbaa`. Every repo was a directory of a throwaway home, and `brew` and
`mise` were stand-ins:

| Observed | How |
| --- | --- |
| Two homes with one setup; one installed `zoxide` and the other `fzf`. `git merge origin/main` in the second stopped with conflicts in `.lodge.toml`, `Brewfile` and `shell.bash`, and `git rebase origin/main` stopped on the same 3 files | Plain Git in the second home's setup repo, 1 run each |
| There, `lodge sync` received `Install zoxide`, made the commit `Put the changes of two computers together`, and sent 3 commits. The first home's next `lodge sync` received them, and a third `lodge sync` said that nothing is new | The built binary in the 2 homes, with a bare repo between them, 1 run |
| There, both homes changed the same line of `~/.bashrc`: `lodge sync` in the second stopped, named `.bashrc`, and left the file and the repo's working tree as they were | Same |
| `lodge sync` without a repo, with an edit that is not saved, and with a path that holds no repo, each stopped with a message and exit status 1. `lodge undo` after the merge commit was refused | Same |
| Each of 66 rules, broken on purpose in a copy of the code, made a test fail: 47 for the engine (the address, a repo with other branches or another history, the scan, the dry run, the merge of the choices, the merge commit, a clash, what stays after a failed apply or push, `Status`) and 19 for the command (`--to`, `--no-scan`, the text, the JSON keys, the advice for each error) | 64 in one run of all, and 2 with the tests that were added after it |

The sixth slice added `lodge check`, the catalog's `keys` and the clash
tests. Observed on 2026-12-31, same machine, on the branch `phase-2-check`
from commit `5010973`, in throwaway homes, with Bash 5.3.15, util-linux
2.42.4, the terminal script of `libvte-2.91-common` 0.84.3-2, and from
Homebrew: Starship 1.28.1, fzf 0.77.0, direnv 2.38.2, Atuin 18.30.1 and
zoxide 0.11.0:

| Observed | How |
| --- | --- |
| Alone, fzf's lines changed Ctrl+R, Ctrl+T and Alt+C in the `emacs` keymap, and Ctrl+Z and Alt+( for its own lines to press; Atuin's changed Ctrl+R and three sequences that start with `\C-x\C-_`; Starship's, direnv's and zoxide's changed no key | `TestCatalogToolsBindTheKeysTheyState`, with `LODGE_TEST_REAL_TOOLS=require` and only Homebrew's programs on the `PATH` |
| With all five in catalog order, no alias, function or prompt command was set by two tools; the keys that two set were Ctrl+R in `emacs` and `vi-insert`, by fzf and then Atuin | `TestCatalogToolsTakeNothingFromEachOther`, same run |
| A Bash on a pseudo-terminal that loaded the terminal's script and then Lodge's lines sent 3 window titles and the exit statuses 0, 7, 0 for `(exit 7)`, `true` and `exit`, as without Lodge's lines. The prompt marks (`OSC 133` A and B) came 6 times without Lodge's lines and 0 times with them | `TestTerminalStillGetsItsTitleAndTheExitStatus`, same run; and 15 runs of 15 by hand in fresh homes |
| In a home with the 5 tools and `bat`, and a `~/.bashrc` that only loads Lodge's lines, `lodge check` found nothing. With `alias z`, a `bind` of Ctrl+R and `PROMPT_COMMAND='echo hi'` added, it listed the clash for `z` (zoxide) and for Ctrl+R (Atuin), and the prompt commands of Starship and direnv; the exit status was 0 | The built binary, 1 run each, with `--json` and `--dry-run` as well |
| Two Bash starts with the 5 tools, and the comparison, took 0.12 seconds | The engine in that home, 1 run |
| Without the programs on the `PATH`, the 3 tests above skipped with a line that names what is missing; with `LODGE_TEST_REAL_TOOLS=require` they failed | `go test` with `PATH=/usr/bin:/bin`, 1 run each |
| Each of 109 rules, broken on purpose in a copy of the code, made a test fail: 71 for the engine (when a shell starts, what each shell reads, the time limit and what a stopped shell leaves, a shell that ends early, the lines that print a shell's state, the reader of that output, whose thing a thing is, each kind of clash, a tool that is off, the keys, the catalog's `keys`), 8 for the catalog with the real programs (a tool's `keys`, the order, the Up key, a function or the prompt commands that a second tool takes, the title and the exit status), and 30 for the command (the text for each finding, the advice for each error, the exit status, the JSON keys) | One run of all, on the final code. A first run of 107 caught 83; 19 led to new tests, and to one fix: a tool whose own lines ended the shell was reported as the person's startup files. 2 changes had no effect on Bash 5.3 and are not counted: `set +u` in the lines that print the state, and the order of the three lists of `bind` |

Keep Bash keys was observed on Debian 13 on 2027-01-02 with fzf 0.77.0,
Atuin 18.30.1 and zoxide 0.11.0. In PTYs running Bash 5.2.37 and 5.3.15,
the usual editing keys matched stock Bash with the choice on, the shortcuts opened their
pickers, and switching off restored today's keys in a new Bash. Personal
macros and `bind -x` commands survived sourcing again, opening another
prompt and applying the setup in Bash 5.2.37 and 5.3.15. Snow's actual
snippets ran against the same tools in an isolated filesystem; no Snow
Manager window or full Snow system was used. On Bash 5.3.15, one run of
the real-tool catalog key, clash, Keep Bash keys and VTE tests passed,
also using Starship 1.28.1 and direnv 2.38.2. The installer-name test did
not run: this computer had no Homebrew.

On 2027-01-02 the first-prompt change was observed in Bash 5.2.37 with
Atuin 18.30.0 and fzf 0.77.0. The real-tool key and clash tests also ran
with direnv 2.38.2, Starship 1.28.1 and zoxide 0.11.0.

After merging main on 2027-01-02, the real-tool checks passed with those
same shell tool versions, Homebrew 7.0.24, mise 2026.12.15 and the VTE
0.84.3-2 startup script in an isolated environment. The Keep Bash keys
checks passed under umasks 0022, 0077 and 0002. This did not run Snow.

The seventh slice added the Git settings and the other 19 catalog tools.
Observed on 2026-12-31, same machine, on the branch `phase-2-git-catalog`
from commit `f0fda92`, in throwaway homes, with Git 2.53.0, chezmoi 2.75.1,
Homebrew 7.0.25, mise 2026.12.23, and from Homebrew: delta 0.26.3 and gh
2.108.0:

| Observed | How |
| --- | --- |
| With `core.pager = delta` and no `delta` on the `PATH`, `git diff` printed `fatal: unable to execute pager 'delta'` and ended with status 128. With `interactive.diffFilter = delta --color-only` and no `delta`, `git add -p` ended with status 1 | A hand-written Git file in a throwaway home, each command on a pseudo-terminal (`script`), 1 run each |
| With `*.x` in `~/.config/git/ignore`, `git status` ignored `b.x`; with `core.excludesFile` set to another file, it listed `b.x` | Same home, 1 run each |
| Homebrew gave each of the catalog's 23 formula names as a formula's own name, and mise gave a first backend `core:` for `node`, `python` and `go` | `TestCatalogToolsHaveTheInstallersOwnNames`, with only Homebrew's folder, `/usr/bin` and `/bin` on the `PATH` and `LODGE_TEST_REAL_TOOLS=require` |
| `lodge setup --tools bat,gh,delta` with the real Homebrew: `tools` is `bat`, `gh`, `git-delta`, with no `[installer]`, and `brew bundle` ended with "3 Brewfile dependencies now installed"; all three were installed before | The built binary, 1 run |
| There, `lodge git` listed both sets as off, the 16 aliases, the 7 defaults and the keys that `gh` and `git-delta` add. `lodge git --aliases on --defaults on --name … --email …` made one commit, and Git then read `alias.st`, `init.defaultBranch`, `user.email` and `core.pager` from `~/.config/lodge/gitconfig`. `lodge undo` took the alias away again | Same, with `git config --show-origin --get` |
| There, with both sets on and `delta` on the `PATH`: `git diff` on a pseudo-terminal printed delta's framed output, and `git add -p` showed delta's colours and took the answer `n`; both ended with status 0. With only `/usr/bin` and `/bin` on the `PATH`: both printed Git's own diff and ended with status 0. `git st` and `git lg` ran | `script`, `PAGER=cat`, the answer sent after 1 to 3 seconds, 1 run each |
| There, with `delta` on the `PATH` and the answer sent at once, `git add -p` did not end within 120 seconds, and was stopped. The output starts with two questions to the terminal (`OSC 10` and `OSC 11`). With the answer sent after 3 seconds, delta's documented `interactive.diffFilter = delta --color-only` gave the same output as Lodge's line, and status 0 | Same, 1 run each. Not run: delta's documented line with the answer sent at once |
| Each of 111 rules, broken on purpose in a copy of the code, made a test fail: 66 in the engine's code (what `SetGit` stores and refuses, what `Git` returns, the order of the Git file, the reader of Git's format, the rules for a tool's Git file, the two switches in `.lodge.toml` and in a sync, undo, a Homebrew alias), 20 in the files that ship (the guards of `gh` and `git-delta`, what a set may hold, an alias that Git ignores or cannot run, a missing entry) and 25 in the command (each flag, the two words, the text, the two documents) | `/tmp` copies of `cmd`, `lodge`, `internal` and `tests`, `go test` on the tests of this slice, 1 run each |

The eighth slice added the starter, a tool's settings file, the refresh of
Lodge's files and `lodge catalog`. Observed on 2026-12-31, same machine, on
the branch `phase-2-starter` from commit `3721346`, in throwaway homes, with
Git 2.53.0, chezmoi 2.75.1, Homebrew 7.0.25, Bash 5.3.15 and Starship
1.28.1 from Homebrew:

| Observed | How |
| --- | --- |
| Starship read `~/.config/starship.toml`; with `STARSHIP_CONFIG` set to another file it read that file instead; it did not read `$XDG_CONFIG_HOME/starship.toml`; with `STARSHIP_CONFIG` set to a file that did not exist it printed its default prompt, no message, and status 0; and a settings file with a key it does not know gave a `WARN` line before the prompt | `starship prompt` in a scratch home with `env -i`, 1 run each |
| The real Starship printed a prompt from Lodge's settings file with no output on standard error, with a green `>` after status 0 and a red one after status 1 | `TestStarshipTakesLodgesPromptSettings`, with only Homebrew's folder, `/usr/bin` and `/bin` on the `PATH` and `LODGE_TEST_REAL_TOOLS=require` |
| `lodge setup --starter --dry-run` named 10 tools and changed nothing. `lodge setup --starter` with the real Homebrew made the one commit `Start the setup`; `.lodge.toml` held the 10 tools and `aliases = true`, `defaults = true`; `~/.config/lodge/` held `Brewfile`, `gitconfig`, `shell.bash` and `starship.toml`; `brew bundle` found all 10 formulae installed | The built binary of the working tree, 1 run each |
| There, a real `bash -i` had `STARSHIP_CONFIG` set to Lodge's file and the prompt `~ >`; `git config alias.st` gave `status` and `init.defaultBranch` gave `main`. With an own `~/.config/starship.toml`, the variable was unset in a new shell and Starship used the own file. `lodge add ~/.config/starship.toml` kept that file, and `lodge check` found nothing, with Ctrl+R for Atuin and Ctrl+T and Alt+C for fzf | Same home, 1 run each |
| `lodge catalog` listed 26 tools in 5 groups without a setup, and marked 10 with a setup | Same, 1 run each |
| The 4 tests with the real programs of the sixth and seventh slices passed with Starship's new shell lines: the keys, no clash between the tools, the title and the exit status, and the installers' names. The prompt marks came 6 times without Lodge's lines and 0 times with them, as before | `go test` with `LODGE_TEST_REAL_TOOLS=require`, 1 run |
| Each of 104 rules, broken on purpose in a copy of the code, made a test fail: 62 in the engine's code (the checks of a catalog entry's group and settings file, the starter's tools and Git sets and its refusals, which files are outdated, when the files are written again and when that stops, the dry run's list, undo, the list of the catalog), 19 in the files that ship (which tools are starter tools, a tool's group, what Starship's settings hold, each branch of Starship's shell lines) and 23 in the command (the notes of `lodge catalog`, its text with and without a setup, both documents, `--starter`, the tools a new setup names) | Scratch copies of `cmd`, `lodge`, `internal` and `tests`, `go test` on the tests of this slice, 1 run each; 8 of them a second time after a change to the break itself, which had not compiled |

The ninth slice added Lodge's own lines for `brew` and `mise`. Observed on
2026-12-31, same machine, on the branch `phase-2-wrappers` from commit
`c08ed92`, in throwaway homes, with the system's Bash 5.3.15, and mise
2026.12.23 and Homebrew 7.0.25 from Homebrew:

| Observed | How |
| --- | --- |
| `mise activate bash` defined a function `mise` that runs the program's output in the shell for `deactivate`, `shell` and `sh`, and the program by its full path otherwise. The output of `mise deactivate` ended the function with `unset -f mise` | `declare -f mise` and `command mise deactivate` in a scratch home with `env -i`, 1 run each |
| With mise's lines and then Lodge's in one real Bash: `__lodge_mise` held mise's function; `mise use -g bat` and `mise use -g node@22` stopped with status 1 and wrote no config; `mise deactivate` ended with status 0, emptied `PROMPT_COMMAND`, and left `mise` as the program | `TestLodgesOwnLinesWrapTheRealMise` with only Homebrew's folder, `/usr/bin` and `/bin` on the `PATH` and `LODGE_TEST_REAL_TOOLS=require`, and once by hand |
| With `lodge setup --tools bat,zoxide` and the real Homebrew and mise, a `bash -i` that read `~/.bashrc` stopped `brew install node@22` and `mise use -g bat` with status 1, and ran `brew --version` and `mise --version`. `mise use -g go`, for a language that the setup does not hold, went on to mise, which installed Go 1.27.5 into the throwaway home and wrote its global config there. `lodge check` found nothing | The built binary of the working tree, 1 run each. The run of `mise use -g go` was a slip in the run by hand, which was meant to install nothing; the home was deleted afterwards |
| `brew info --json=v2 --formula nodejs golang python3` named the formulae `node`, `go` and `python@3.15`: Homebrew has other names for a formula that Lodge's lines do not know | 1 run against the real Homebrew, which changes nothing |
| The 5 tests with the real programs of the earlier slices passed with Lodge's lines as the last part: the keys, no clash between the parts, the title and the exit status, the installers' names, and Starship's settings. The prompt marks came 6 times without Lodge's lines and 0 times with them, as before | `go test` with `LODGE_TEST_REAL_TOOLS=require`, 1 run |
| In a person's interactive Bash with stand-ins for both installers, each of 6 calls stopped and reached no installer, each of 10 went on, a script reached both programs, and the lists followed `lodge install` and `lodge remove` | `TestBrewAndMiseSayWhichInstallerHoldsATool`, the built binary in a temporary home |
| Each of 112 rules, broken on purpose in a copy of the code, made a test fail: 78 in the lines that ship (each flag that `mise use` reads, which of `--global`, `--path` and `--env` wins, the home directory, a version and options in a name, `--cask`, what the message says and where it goes, what a name was before), 22 in the engine's code (the three lists, the part's place and name, a setup with only Lodge's lines in `Check`) and 12 in the command (how the text names the part) | Scratch copies of `cmd`, `lodge`, `internal` and `tests`, `go test` on the tests of this slice, 1 run each. A first run caught 103 of 107: two of the four were lines that changed nothing, which are removed, and two were a missing test case and a break that did not compile |

The tenth slice settled the prompt marks. Observed on 2026-12-31, same
machine, on the branch `phase-2-prompt-marks` from commit `49591c7`, in a
scratch home, with `libvte-2.91-common` 0.84.3-2 and the system's Bash
5.3.15:

| Observed | How |
| --- | --- |
| A Bash that read the terminal's script alone, or `/etc/bash.bashrc` alone, sent 6 prompt marks `A` and `B`, 3 marks `D`, 3 window titles and the exit statuses 0, 7, 0. A Bash that read `/etc/bash.bashrc` and then a copy of `/etc/skel/.bashrc` sent 0 marks, 6 window titles and the same exit statuses | util-linux's `script` with `VTE_VERSION` set and the commands `(exit 7)`, `true` and `exit`, 1 run each |
| With Lodge's lines for every catalog tool, the terminal got 0 prompt marks, as from a new account's Bash, and 6 with the terminal's script only | `TestTerminalStillGetsItsTitleAndTheExitStatus` with only Homebrew's folder, `/usr/bin` and `/bin` on the `PATH` and `LODGE_TEST_REAL_TOOLS=require`, 1 run |
| Each of 3 rules, broken on purpose in a copy of the code, made a test fail: a tool's lines that set `PS1`, Lodge's own lines that set `PS0`, and a comparison with a Bash that has the marks | Scratch copies of `cmd`, `lodge`, `internal` and `tests`, 1 run each |

The eleventh slice added the release tooling
([ADR-0018](../adr/0018-release-the-command-from-v0-8-0-as-a-cask.md)).
Observed on 2026-12-31 on the same machine, except for the run on GitHub's
runner, which GitHub dates 2027-01-01 (UTC):

| Observed | How |
| --- | --- |
| `make bump-version` printed `v0.8.0`. `TAG=v0.7.2 make tag-check` failed and named the module index. `make svu-version-check` failed with `mise.toml pins no svu`. svu 3.4.1 printed `v0.1.0` for `svu next` | The branch `phase-2-release` at `c53b1bc`, without a tag, 1 run each |
| GNU make 4.4.1 ran a `$(shell touch ...)` that `TAG` held when `TAG` was an argument of make, and not when it came from the environment | A scratch directory with a copy of the Makefile, 1 run each |
| GoReleaser Pro v2.20.6 passed `goreleaser check`. A snapshot built `lodge_linux_amd64.tar.gz`, `lodge_linux_arm64.tar.gz` and `checksums.txt`; the built command printed `Built by: goreleaser`; and the cask had `binary "lodge"` and `depends_on formula: ["chezmoi", "mise"]` | GitHub's runner: run 53083779937 of the `Release configuration` workflow, for pull request 15 at `c53b1bc`, 1 run |
| Each of 63 rules, broken on purpose in a copy, made a test fail: 30 in the Makefile and `.svu.yml`, 14 in `.goreleaser.yaml`, 13 in `release.yml` and 6 in `release-config.yml`. A first run was not valid: the copies held `mise.toml`, so `go` did not start there and every break looked caught | Scratch copies of the release files, `cmd` and `internal`, `go test ./internal/repocheck/`, 1 run each |
| With `svu = "3.4.1"` in `mise.toml`, `make svu-version-check` passed and `make bump-version` printed `v0.8.0`. `mise lock svu` wrote the entry of `mise.lock` and installed nothing | The branch `phase-2-svu-pin` at `bc28014`, without a tag, 1 run each |
| `lodge status` on the owner's computer printed its lists and changed nothing: 7 tools in the setup, 29 formulae and 5 mise tools outside it, 5 second copies, 2 files that the newer Lodge writes differently, and 1 change in the setup repo that is not committed | The binary built from `main` at `49591c7`, 1 run |

After the eleventh slice, the owner's computer was moved to Lodge. Observed
on 2026-12-31 on that computer (Debian forky, Homebrew 7.0.25, mise 2026.12.23), with the `lodge` built from `main` at `dfe4662`:

| Observed | How |
| --- | --- |
| The setup repo held 20 more commits, made between 22:58 and 23:04 EST: the Snow shell line removed, Lodge's files written again, the Git settings, 16 tools kept with Homebrew, and `go` installed with mise. `lodge status` listed 24 tools and said that the computer matched the setup | `git log` in the setup repo and `lodge status`, 1 run each. Who ran the commands is not recorded there |
| mise's own config no longer named `bat`, `direnv`, `eza`, `fd`, `fzf`, `gh`, `ripgrep` and `starship`, but mise still held a copy of each with its shim. The session's `PATH` has the shims before Homebrew, so each name started mise's copy. `lodge status` listed no second copy | `command -v` for each name, `mise ls` and `lodge status`, 1 run each |
| `mise prune --dry-run` named those 8 copies and no other. After `mise uninstall` of the 8, each name started Homebrew's program, and the shims were gone | 1 run each |
| `make ci` failed once in `TestStarshipTakesLodgesPromptSettings`: the test took `starship` from the `PATH`, found mise's shim, and the shim failed in the test's empty home with `starship is not a valid shim`. With 5 such shims first on the `PATH`, that test at `151a18a` failed the same way, and the 5 tests that start a real program passed with `realPath` | `make ci` at `67f4767`, then `go test` with a folder of 5 links to mise first on the `PATH`, 1 run each |
| `lodge check` printed that the shell has everything the tools set up, and no clash, before and after the owner's shortcuts were added to `~/.bashrc`. A new interactive Bash had `mkcd`, `gcom`, `extract`, the alias `..`, and Lodge's `brew` and `mise` | `lodge check` 2 runs; `bash -i` under `script`, 1 run |
| `lodge add ~/.gitignore_global` and `lodge save` made 2 commits. Without the lines that Lodge's Git file already holds, `~/.gitconfig` changed 2 settings that Git reads: `merge.conflictStyle` from `diff3` to `zdiff3`, and the GitHub login helper lost the line that clears earlier helpers | `git config --includes --list` on the file before and after, 1 run each |

After the move, the owner reported 2 bugs on 2026-12-31, and both are
fixed. Observed on 2026-12-31 and 2027-01-01 on the owner's computer, by
its own clock:

| Observed | How |
| --- | --- |
| `lodge setup` left Snow Manager's line in `~/.bashrc`: no code under `lodge/` named the line. `TestSetupTakesSnowsLineOutOfBashrc` failed in 5 of its 7 cases before the fix and passes after it | `git grep` at `8364876`; the test before and after the change, 1 run each |
| With the `lodge` built from `dfe4662`, in a throwaway home with a stand-in for Homebrew that remembers what it installed: after the stand-in lost `bat`, `lodge status` printed "This computer matches your setup.", and `lodge apply` made 0 calls to Homebrew | 1 run |
| The same run with the `lodge` of the fix: `lodge status` listed `bat (Homebrew)` as not installed, `lodge apply --dry-run` said that the install script would run, `lodge apply` called Homebrew once, and `lodge status` then said that the computer matches | 1 run |
| On the owner's home, with the real Homebrew and mise, the `lodge status` of the fix listed none of the 24 tools (22 from Homebrew, 2 from mise) as not installed, and took 0.78 seconds | 1 run, read-only |
| `brew list --formula --full-name -1` printed 134 formulae in 0.27 seconds. `mise ls --current --json` with `MISE_OFFLINE=1` took 0.02 seconds. The first such question in a home without mise's record created `~/.local/state/mise/`; the second changed none of the home's 12 entries | 1 run each; the mise runs in throwaway homes |

Observed on 2027-01-02 on Debian trixie x86-64, in throwaway homes:

| Observed | How |
| --- | --- |
| The catalog's installer names, key bindings, clash and terminal checks passed | `go test -count=1 -run 'TestCatalogTools\|TestTerminal' ./lodge/` with `LODGE_TEST_REAL_TOOLS=require`, Homebrew at `4c23a85`, mise 2026.12.15, Go 1.27.5 without shims, Bash 5.2.37, the `libvte-2.91-common` 0.84.3-2 startup script, Atuin 18.30.0, direnv 2.38.2, fzf 0.77.0, Starship 1.28.1 and zoxide 0.11.0 |
| `brew bundle` installed `xh`, `sd` and `micro`; `lodge status` then said the computer matched. Their binaries reported 0.26.4, 1.0.0 and 2.0.15, respectively | `lodge setup --tools xh,sd,micro` with Homebrew at `4c23a85` in a temporary prefix and chezmoi 2.75.1; no install on arm64 or macOS |
| The three Tools switches added their tools and the window's shell check found no clash | The built window under Xvfb with a stand-in for Homebrew |

**Reported, not observed:** the ChairLift session reported on 2026-12-31
that its own terminal switches lost the window title and the exit status on
forky when the terminal's script was also loaded (its ticket 1154). That
attempt loaded its line at the end of the startup file. With Lodge's line
at the top of `~/.bashrc`, both reached the terminal (the sixth slice,
above).

**Not checked:**

- `brew install` and `mise use -g` with Lodge's lines in a real terminal
  window, and on the owner's real home: the next `lodge apply` there writes
  the lines. `mise shell` through Lodge's function. Other releases of mise
  than 2026.12.23, whose flags rule 66 follows. The real `brew` behind the
  function: the tests call a stand-in.
- Lodge's prompt in a real terminal window, and with another release of
  Starship than 1.28.1. `lodge setup --starter`, `lodge catalog` and the
  refresh on the owner's real home: the next `lodge apply` there makes the
  commit `Write Lodge's files again`, because that setup holds `starship`.
- Two computers with different releases of Lodge on one setup.
- The real `gh` as Git's credential helper: the test and the runs above use
  a stand-in. `lodge git` on the owner's real home.
- The Git settings with a Git older than 2.53.0. Read in Git's release
  notes, not run: `push.autoSetupRemote` needs 2.37 and `zdiff3` needs 2.35.
- `git add -p` with delta in a real terminal window, which answers delta's
  question about its colours.
- A `brew bundle` run that installs a formula on the owner's real home.
- `lodge sync` with a repo at a Git host, over SSH or HTTPS: what Git
  prints when it has no password, and a repo that the host protects. The
  tests and the runs above use directories of the same computer. `lodge
  sync` on the owner's real home, whose setup has no remote yet.
- A sync of three or more computers, and a merge of commits that are
  themselves merges.
- The 3 tests with the real programs in GitHub's CI: the runner has none
  of the 5 programs, so they skip there. `lodge check` on the owner's real
  home. A login shell's files, and releases of Bash, the 5 programs and
  the terminal's script other than those in the runs above.
- In the pre-release checks above, there was no end-to-end run from a
  pushed tag through the tap pull request to Homebrew installation.
- The owner's setup on a Git host: the setup repo there has no remote, and
  no sync to a Git host has run.
- Whether `lodge status` should list a copy that mise still holds after
  its line left mise's config: it reads mise's config, not what mise has
  installed, and listed none on the owner's computer.
- Whether a three-line hook after Starship still restores the prompt marks
  (`OSC 133;A` and `B`), which the prototype showed: not run again, and
  not built (ADR-0017).
- Removing mise's copy of a tool that both installers hold, so that
  Homebrew's runs: neither `brew uninstall` nor deleting a line in mise's
  config was run. Whether `mise unuse` removes an installed version that
  Lodge's file still asks for.
- `lodge add <tool>` with the real Homebrew and mise, and on the owner's
  real home. The tests use stand-ins.
- `lodge apply` after a real `brew uninstall` or `mise uninstall` of a
  tool of the setup: the tests use stand-ins that remember what they
  installed. When Lodge cannot find Homebrew or mise, each tool that the
  setup takes from the missing installer counts as not installed.
- The name that `brew list --full-name` prints for a formula from a tap:
  the owner's machine has none.
- OpenSSH's own check of `~/.ssh/config`: rule 30 rests on its documented
  refusal of a file that the group can write, which was not run here.
- A finding of the scan that is not a secret, on a real file: the tests use
  a made-up key and token.
- `lodge add`, `lodge save` with the scan, and `lodge remove <file>` on the
  owner's real home.
- A real terminal window: the title as displayed, and what the terminal does
  with the exit status.
- Apps started from the desktop after a real login (ADR-0007). The test asks
  systemd's reader only.
- chezmoi settings other than the six that ADR-0008 names, and a custom
  `XDG_CONFIG_HOME`.
- The commands in a real terminal: the tests read their output through
  pipes.
- Zsh and Fish for the clash reader.
- The window in a Wayland session, a start from the desktop's launcher,
  and a session without a `brew` command on `PATH`.

## References

- Rationale: [ADR-0004](../adr/0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
  [ADR-0005](../adr/0005-install-with-homebrew-first-and-mise-for-languages.md),
  [ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md),
  [ADR-0007](../adr/0007-give-desktop-apps-mises-tools-through-environment-d.md),
  [ADR-0008](../adr/0008-refuse-chezmoi-settings-that-make-chezmoi-and-lodge-disagree.md),
  [ADR-0010](../adr/0010-keep-secrets-out-of-the-setup-repo.md),
  [ADR-0009](../adr/0009-ask-the-installers-about-a-tool-outside-the-catalog.md),
  [ADR-0011](../adr/0011-keep-an-installed-tool-with-the-installer-that-holds-it.md),
  [ADR-0012](../adr/0012-sync-through-the-setups-git-repo.md),
  [ADR-0013](../adr/0013-compare-two-real-shells-to-find-clashes.md),
  [ADR-0014](../adr/0014-write-git-settings-from-two-switches-and-the-catalog.md),
  [ADR-0015](../adr/0015-start-from-a-starter-and-ship-a-tools-settings-file.md),
  [ADR-0020](../adr/0020-build-the-window-on-frostui-and-run-every-call-as-a-job.md)
- Contracts: [setup repo spec](../specs/setup-repo.md),
  [command spec](../specs/lodge-command.md),
  [window spec](../specs/lodge-window.md)
- Built in: [roadmap](../plans/roadmap.md), Phases 1 to 4
- Product: [vision](vision.md)
- Repository structure: [agent-ready repository](agent-ready-repository.md)
