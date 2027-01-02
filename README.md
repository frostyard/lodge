<!-- readme-kind: tool -->
# Lodge

Lodge keeps your terminal, command-line tools and Git the same across Linux machines. It keeps your choices in a chezmoi repo and installs tools with Homebrew or mise.

**Status:** stable, starting with v0.8.0.

**Documentation:** [docs/README.md](docs/README.md)

## What it does

- **Start with a working terminal.** `lodge setup --starter` gives you 10 tools, a prompt, 16 Git shortcuts, 7 Git defaults and places for Bash additions. Browse 29 tools, including `xh`, `sd` and `micro`, with `lodge catalog`. [Design: the catalog](docs/design/overview.md#the-catalog)
- **Add a tool in one step.** `lodge install starship` installs Starship with a prompt that needs no special font. Outside the catalog, use a Homebrew core formula or a name from the mise registry, such as `lodge install htop`. [Spec: the command](docs/specs/lodge-command.md)
- **One installer for each tool.** Homebrew installs everyday tools and mise installs languages; `--with` and `--version` let you choose. [Design: which installer](docs/design/overview.md#which-installer)
- **Avoid two installers for one tool.** `brew install node` stops when Lodge installs `node` with mise. `mise use -g bat` stops when Lodge installs `bat` with Homebrew. Each tells you how to proceed. [Design: pointing brew and mise the right way](docs/design/overview.md#pointing-brew-and-mise-the-right-way)
- **Your own lines stay yours.** You write in `~/.bashrc` and `~/.gitconfig` as usual, and your lines win over Lodge's. [Design: the repo](docs/design/overview.md#the-repo)
- **Your Bash additions.** On Home, choose **Show Bash startup lines**, or run `lodge apply --bash-additions`. Lodge writes only on yes. [Design](docs/design/overview.md#the-catalog)
- **Git set up with two switches.** `lodge git --aliases on --defaults on` adds 16 short Git commands, such as `git st` and `git lg`, and 7 common defaults. `gh` and `delta` bring their Git settings when you install them, and a line of your own in `~/.gitconfig` still wins. [Design: the catalog](docs/design/overview.md#the-catalog)
- **Keep tools you already use.** For tools outside your setup, `lodge status` lists Homebrew formulae installed on request and tools requested by mise's own config. `lodge add ripgrep` adds one of those tools to your setup without changing its installer. [Design: which installer](docs/design/overview.md#which-installer)
- **Keep your own settings files.** `lodge add ~/.config/starship.toml` puts a file of yours in your setup, and `lodge save` records your later edits. Lodge refuses likely secret files, scans what it records, and names files Git would leave out. [Spec: the command](docs/specs/lodge-command.md#rules)
- **The same setup on every computer.** `lodge sync` exchanges changes through Git, scans outgoing history for secrets and stops at conflicts. A branchless remote gets the whole setup. Even a sync dry run uses the setup repo's SSH command. Only bring a setup you trust: Lodge can run code from it. [Spec: the command](docs/specs/lodge-command.md#rules)
- **Find shell clashes.** `lodge check` reports conflicts involving aliases, functions, keys and `PROMPT_COMMAND`. [Design: clash checks](docs/design/overview.md#clash-checks)
- **Undo, and a look before you change.** `lodge history` lists changes in your chezmoi repo and says whether `lodge undo` can reverse the newest. `--dry-run` shows what a command would do. [Design: changing files safely](docs/design/overview.md#changing-files-safely)
- **A window for your setup.** Start or sync a setup, manage tools, check your shell, change Git settings, keep files or view History. [Design: the window](docs/design/overview.md#the-window)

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

Setup uses [chezmoi](https://www.chezmoi.io/) and Git; Homebrew or mise install tools. The window also needs GTK 4 and Pango. The cask brings chezmoi.

Install mise for language tools: `curl -fsSL https://mise.run | sh` (installs `~/.local/bin/mise`). Lodge never runs it.

**Stopping with Lodge.** Uninstalling the command or window leaves your setup, shell lines and tools in place. Homebrew may also remove chezmoi if it installed it only for Lodge. [Disconnect Lodge from your shell and Git](docs/stopping-with-lodge.md).

## Use

A new setup stops if `~/.bashrc` or `~/.gitconfig` is a link or is not a regular file it can read and write. It backs up existing files before changing them and puts its entries after any UTF-8 byte order mark. It removes Snow's loader from `~/.bashrc`, so tools enabled only in Snow Manager stop loading in Bash. [Restore the line from the backup](docs/stopping-with-lodge.md).

If setup was interrupted, run the same command again. If a folder blocks an apply, move it and retry; `--replace` cannot override the refusal.

With Keep Bash keys on, first loading `vte.sh` below Lodge's block can break VTE titles and exit status; a personal direnv hook there can run direnv twice if Lodge loads it too. [Details](docs/design/overview.md#the-catalog)

```sh
lodge catalog
lodge setup --starter --dry-run   # see what a new setup would write
lodge setup --starter        # start with the starter tools
lodge setup --tools starship,fzf,zoxide   # start with these tools
lodge install htop
lodge git --aliases on --defaults on
lodge install node --version 22
lodge status                 # see what differs
lodge add ripgrep
lodge add ~/.config/starship.toml
lodge guide                  # tool examples
lodge shell --keep-bash-keys on
lodge check
lodge undo                   # reverse the newest change if Lodge can undo it
lodge history                # the changes of your setup, the newest first
lodge sync --to git@example.org:you/dotfiles.git
lodge sync
```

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
