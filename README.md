<!-- readme-kind: tool -->
# Lodge

Lodge is a command and a window for people on Linux who want their terminal, command-line tools and Git set up the same way on every machine. It keeps your choices in an ordinary chezmoi repo and installs tools with Homebrew or mise, so the repo still sets up a machine that has no Lodge.

**Status:** pre-release. Nothing is released; the catalog holds 26 tools, and any other Homebrew or mise tool installs without settings.

**Documentation:** [docs/README.md](docs/README.md)

## What it does

Built:

- **Start with a working terminal.** `lodge setup --starter` starts your setup with 10 tools, a prompt, 16 short Git commands and 7 common Git defaults. `lodge catalog` lists every tool that Lodge knows, by group. [Design: the catalog](docs/design/overview.md#the-catalog)
- **Add a tool in one step.** `lodge install starship` puts the tool in your setup, with its shell lines and a prompt that needs no special font, and installs it. `lodge install htop` works for anything else that Homebrew or mise has. [Spec: the command](docs/specs/lodge-command.md)
- **One installer for each tool.** Homebrew installs everyday tools and mise installs languages; `--with` and `--version` let you choose. [Design: which installer](docs/design/overview.md#which-installer)
- **`brew` and `mise` that point to Lodge.** In your terminal, `brew install node` stops when Lodge installs `node` with mise, and `mise use -g bat` stops when Homebrew holds `bat`. Each prints the `lodge install` command to run, and how to go on anyway. [Design: pointing brew and mise the right way](docs/design/overview.md#pointing-brew-and-mise-the-right-way)
- **Your own lines stay yours.** You write in `~/.bashrc` and `~/.gitconfig` as usual, and your lines win over Lodge's. [Design: the repo](docs/design/overview.md#the-repo)
- **Git set up with two switches.** `lodge git --aliases on --defaults on` adds 16 short Git commands, such as `git st` and `git lg`, and 7 common defaults. `gh` and `delta` bring their Git settings when you install them, and a line of your own in `~/.gitconfig` still wins. [Design: the catalog](docs/design/overview.md#the-catalog)
- **Keep what you have already.** `lodge status` lists the tools that Homebrew and mise hold on this computer and that your setup does not have. `lodge add ripgrep` keeps one, with the installer that holds it, and installs nothing new. [Design: which installer](docs/design/overview.md#which-installer)
- **Keep your own settings files.** `lodge add ~/.config/starship.toml` puts a file of yours in your setup, and `lodge save` records your later edits. Lodge refuses a file that usually holds a secret, and scans what it records. [Spec: the command](docs/specs/lodge-command.md#rules)
- **The same setup on every computer.** `lodge sync` brings and sends changes through your Git repo. It merges changes from two computers unless they changed the same setting or lines differently. If the remote has no branches, it sends the setup again. Even a dry run uses the setup repo's SSH command. [Spec: the command](docs/specs/lodge-command.md#rules)
- **See where your own lines replaced a tool's.** `lodge check` compares your shell with what the tools of your setup set up: an alias, function or key that you have another way, a tool that stopped working because a line of yours replaced `PROMPT_COMMAND`, and the keys that the tools bind. [Design: clash checks](docs/design/overview.md#clash-checks)
- **Undo, and a look before you change.** `lodge history` lists changes, `lodge undo` reverses the latest supported change, and `--dry-run` previews. A folder in the way must be moved, even with `--replace`. [Design: changing files safely](docs/design/overview.md#changing-files-safely)
- **A window, for the same things without a terminal.** `lodge-window` has five pages: Home starts a setup or brings yours, shows how this computer differs from it, and saves, applies and syncs; Tools installs and removes tools; Shell and Git sets your Git settings and checks your shell; Your files keeps a settings file of yours; History lists each change and undoes the newest. [Design: the window](docs/design/overview.md#the-window)

Still to come, in the order of the [roadmap](docs/plans/roadmap.md):

- **A release**: a Homebrew cask for the command; an APT publication request for the window. [Design: releases](docs/design/overview.md#releases)

## Install

There is no release yet. Build both programs from source, with the Go release that `go.mod` names:

```sh
make build
```

The results are `build/lodge` and `build/lodge-window`. Both need [chezmoi](https://www.chezmoi.io/) and Git on your `PATH`, and Homebrew or mise to install tools. The window also needs GTK 4 and Pango on the computer.

## Use

```sh
build/lodge catalog                # the tools that Lodge knows, by group
build/lodge setup --starter --dry-run   # see what a new setup would write
build/lodge setup --starter        # start a setup in ~/.local/share/chezmoi, with the starter tools
build/lodge setup --tools starship,fzf,zoxide   # or start one with the tools you name
build/lodge install htop           # any Homebrew or mise tool
build/lodge git --aliases on --defaults on   # short Git commands and common defaults
build/lodge install node --version 22
build/lodge status                 # what is different on this computer, and what is here outside your setup
build/lodge add ripgrep            # keep a tool that is installed already
build/lodge add ~/.config/starship.toml   # keep a settings file of yours
build/lodge check                  # where your shell differs from what your tools set up
build/lodge undo                   # take the last change back
build/lodge history                # the changes of your setup, the newest first
build/lodge sync --to git@example.org:you/dotfiles.git   # keep your setup in an empty Git repo of yours
build/lodge sync                   # later: bring the changes of your other computers, and send yours
```

Setup backs up `~/.bashrc` and `~/.gitconfig` before adding loaders after any UTF-8 byte order mark. It refuses linked startup files and blocking folders. If interrupted before the repo is in place, retry.

## Develop

```sh
mise install   # the pinned Node.js, golangci-lint and chezmoi
make ci        # what CI runs
```

`make verify` is the same gate without the race detector and the cross-builds. [AGENTS.md](AGENTS.md) explains each target.

## Where to go next

- [AGENTS.md](AGENTS.md): the rules for agents and contributors.
- [Docs index](docs/README.md) and [window trust warning](docs/specs/lodge-window.md#rules).
- [docs/design/vision.md](docs/design/vision.md): who Lodge is for, and what is out of scope (a draft).
- [SECURITY.md](SECURITY.md): report a vulnerability privately.
- [LICENSE](LICENSE): MIT.
