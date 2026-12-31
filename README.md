<!-- readme-kind: tool -->
# Lodge

Lodge is a command, and later a window, for people on Linux who want their terminal, command-line tools and Git set up the same way on every machine. It keeps your choices in an ordinary chezmoi repo and installs tools with Homebrew or mise, so the repo still sets up a machine that has no Lodge.

**Status:** pre-release. Nothing is released; this repository holds the design, the plan, the engine for three tools, and a command that prints only its help and version.

**Documentation:** [docs/README.md](docs/README.md)

## What it does

Nothing yet. The [roadmap](docs/plans/roadmap.md) builds these, in order:

- **Add a tool in one step.** Pick a common tool and get it installed with sensible settings. [Design: the catalog](docs/design/overview.md#the-catalog)
- **One installer for each tool.** Homebrew installs everyday tools and mise installs languages, so a tool is never installed twice. [Design: which installer](docs/design/overview.md#which-installer)
- **Your own lines stay yours.** You write in `~/.bashrc` and `~/.gitconfig` as usual, and your lines win over Lodge's. [Design: the repo](docs/design/overview.md#the-repo)
- **Clash checks.** See which keys and aliases two tools, or a tool and your own files, both claim. [Design: clash checks](docs/design/overview.md#clash-checks)
- **Undo, and the same setup everywhere.** Each change is one commit in your chezmoi repo. [Design: changing files safely](docs/design/overview.md#changing-files-safely)

## Install

There is no release yet. Build the command from source, with the Go release that `go.mod` names:

```sh
make build
```

The result is `build/lodge`.

## Use

```sh
build/lodge --help
```

This build has no commands. The [design](docs/design/overview.md#commands) lists the ones to come.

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
