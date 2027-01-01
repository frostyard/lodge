<!-- readme-kind: tool -->
# Lodge

Lodge keeps your terminal, command-line tools and Git the same across Linux machines. It keeps your choices in a chezmoi repo and installs tools with Homebrew or mise.

**Status:** stable, starting with v0.8.0.

**Documentation:** [docs/README.md](docs/README.md)

## What it does

- **Start with a working terminal.** `lodge setup --starter` starts your setup with 10 tools, a prompt, 16 short Git commands and 7 common Git defaults. `lodge catalog` lists every tool that Lodge knows, by group. [Design: the catalog](docs/design/overview.md#the-catalog)
- **Add a tool in one step.** `lodge install starship` installs Starship with a prompt that needs no special font. Outside the catalog, use a Homebrew core formula or a name from the mise registry, such as `lodge install htop`. [Spec: the command](docs/specs/lodge-command.md)
- **One installer for each tool.** Homebrew installs everyday tools and mise installs languages; `--with` and `--version` let you choose. [Design: which installer](docs/design/overview.md#which-installer)
- **`brew` and `mise` that point to Lodge.** In your terminal, `brew install node` stops when Lodge installs `node` with mise, and `mise use -g bat` stops when Homebrew holds `bat`. Each prints the `lodge install` command to run, and how to go on anyway. [Design: pointing brew and mise the right way](docs/design/overview.md#pointing-brew-and-mise-the-right-way)
- **Your own lines stay yours.** You write in `~/.bashrc` and `~/.gitconfig` as usual, and your lines win over Lodge's. [Design: the repo](docs/design/overview.md#the-repo)
- **Git set up with two switches.** `lodge git --aliases on --defaults on` adds 16 short Git commands, such as `git st` and `git lg`, and 7 common defaults. `gh` and `delta` bring their Git settings when you install them, and a line of your own in `~/.gitconfig` still wins. [Design: the catalog](docs/design/overview.md#the-catalog)
- **Keep tools you already use.** `lodge status` lists formulae installed by Homebrew and tools requested by mise's own config that are not in your setup. `lodge add ripgrep` adds one of those tools to your setup without changing its installer. [Design: which installer](docs/design/overview.md#which-installer)
- **Keep your own settings files.** `lodge add ~/.config/starship.toml` puts a file of yours in your setup, and `lodge save` records your later edits. Lodge refuses a file that usually holds a secret, and scans what it records. [Spec: the command](docs/specs/lodge-command.md#rules)
- **The same setup on every computer.** `lodge sync` exchanges changes through your Git repo and stops if changes conflict. Lodge can run code from a setup repo, so bring only a setup you wrote or got from someone you trust. [Spec: the command](docs/specs/lodge-command.md#rules)
- **See where your own lines replaced a tool's.** `lodge check` compares your shell with what the tools of your setup set up: an alias, function or key that you have another way, a tool that stopped working because a line of yours replaced `PROMPT_COMMAND`, and the keys that the tools bind. [Design: clash checks](docs/design/overview.md#clash-checks)
- **Undo, and a look before you change.** `lodge history` lists changes in your chezmoi repo and says whether `lodge undo` can reverse the newest. `--dry-run` shows what a command would do. [Design: changing files safely](docs/design/overview.md#changing-files-safely)
- **A window for your setup.** Start or sync a setup, manage tools, check your shell, change Git settings or keep files. History lists changes and offers undo when Lodge can reverse the newest. [Design: the window](docs/design/overview.md#the-window)

## Install

**Command.** Install the Lodge cask from the Frostyard tap:

```sh
brew install --cask frostyard/tap/lodge
```

You can also download the `lodge` archive for Linux amd64 or arm64 from the [GitHub releases](https://github.com/frostyard/lodge/releases) and put `lodge` on your `PATH`.

**Window.** On Debian trixie or forky (amd64 or arm64), [add Frostyard's APT repository](https://github.com/frostyard/apt-publisher#install) for your suite. Once the window package is published there, run:

```sh
sudo apt update
sudo apt install frostyard-lodge-window
```

The window opens as **Lodge** in the launcher or with `lodge-window`. The package does not install the `lodge` command.

**From source.** With the Go release that `go.mod` names, run `make build`, then put the programs in `build/` on your `PATH`.

Both programs need [chezmoi](https://www.chezmoi.io/) and Git, and use Homebrew or mise to install tools. The window also needs GTK 4 and Pango. The Homebrew cask brings in chezmoi and mise; the APT package does not.

**Stopping with Lodge.** Uninstalling the command or window leaves your setup, shell lines and tools in place. Homebrew may also remove chezmoi and mise if it installed them only for Lodge. [Disconnect Lodge from your shell and Git](docs/stopping-with-lodge.md).

## Use

A new setup backs up existing `~/.bashrc` and `~/.gitconfig` before adding Lodge's entries. It removes Snow's loader from `~/.bashrc`, so tools enabled only in Snow Manager stop loading in Bash. [Restore the line from the backup](docs/stopping-with-lodge.md).

```sh
lodge catalog                # the tools that Lodge knows, by group
lodge setup --starter --dry-run   # see what a new setup would write
lodge setup --starter        # start with the starter tools
lodge setup --tools starship,fzf,zoxide   # or start one with the tools you name
lodge install htop           # a Homebrew core formula outside the catalog
lodge git --aliases on --defaults on   # short Git commands and common defaults
lodge install node --version 22
lodge status                 # see what differs
lodge add ripgrep            # keep a tool that is installed already
lodge add ~/.config/starship.toml   # keep a settings file of yours
lodge check                  # where your shell differs from what your tools set up
lodge undo                   # reverse the newest change if Lodge can undo it
lodge history                # the changes of your setup, the newest first
lodge sync --to git@example.org:you/dotfiles.git   # send to an empty Git repo
lodge sync                   # exchange changes
```

`lodge --help` lists every command.

## Develop

```sh
mise install   # the pinned Node.js, golangci-lint and chezmoi
make ci        # what CI runs
```

`make verify` is the same gate without the race detector and the cross-builds. [AGENTS.md](AGENTS.md) explains each target.

## Where to go next

- [AGENTS.md](AGENTS.md): the rules for agents and contributors.
- [docs/README.md](docs/README.md): the decisions, designs, specs and plans.
- [docs/design/vision.md](docs/design/vision.md): who Lodge is for, and what is out of scope (a draft).
- [SECURITY.md](SECURITY.md): report a vulnerability privately.
- [LICENSE](LICENSE): MIT.
