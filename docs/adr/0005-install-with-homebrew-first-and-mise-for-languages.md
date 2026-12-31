# 0005 — Install everyday tools with Homebrew and languages with mise

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

- Homebrew and mise can both install most command-line tools. Of the 1,106
  names in mise's registry, 692 are also Homebrew formula names (mise
  2026.12.22 and Homebrew 7.0.25, read on 2026-12-31).
- When both install a tool, the copy that runs depends on `PATH` order. On
  the owner's machine 10 tools were installed by both, and mise's copy ran.
- Homebrew links a formula's shell completions and manual pages into shared
  directories. Of 6 tools compared on that machine, mise's copies of 4 had
  neither, and 2 kept them inside the install directory.
- mise pins a version for each project directory. Homebrew installs 1 version
  for the whole machine.
- `mise use -g <tool>` writes a new tool to `~/.config/mise/config.toml`. For
  a tool already listed in a `conf.d` file it edits that file.
- The owner chose Homebrew as the default installer.

## Decision

Each tool has 1 installer. Lodge picks it in this order:

1. The person's own choice for that tool, in `[installer]` of `.lodge.toml`.
2. The catalog entry.
3. mise, for a language.
4. Homebrew, if it has a formula of that name.
5. mise, for anything else.

Lodge writes a Brewfile and a mise `conf.d` file from that choice. The install
script runs `brew bundle --no-upgrade`, so adding 1 tool does not update the
others.

Lodge's shell file wraps `brew install` and `mise use -g` in shell functions.
For a tool that Lodge knows, the wrong installer stops with the command to run
instead, and `command brew` or `command mise` goes ahead anyway. Every other
subcommand, every unknown tool, every project install and every script goes
straight through.

## Consequences

- Everyday tools get completions and manual pages without work in Lodge.
- A person can still override the installer for 1 tool, and Lodge remembers.
- Lodge must find tools that both installers hold and ask which copy to keep.
- A tool installed with `mise use -g` outside Lodge lands in mise's own file.
  Lodge keeps that file out of the repo and lists the tool as not in the
  setup.
- The wrappers exist only in an interactive shell that loaded Lodge's file.
  They are advice, not enforcement.
- The catalog has to say which names are languages.

## Alternatives considered

- **mise by default:** Lodge would have to set up completions and manual
  pages itself for every tool.
- **Programs named `brew` and `mise` early on `PATH`:** `mise activate` calls
  mise by its full path, and Homebrew's shell setup puts its own directory
  first, so they are skipped; they would also change what scripts run.
- **`HOMEBREW_FORBIDDEN_FORMULAE`:** it also refuses a formula that depends on
  a forbidden one, so forbidding `node` blocks tools that need it.
- **mise's `disable_tools`:** in a test it did not stop `mise use -g bat` from
  installing, and it hid a version that a project had pinned.

## References

- Shapes: [design overview](../design/overview.md),
  [product vision](../design/vision.md), [roadmap](../plans/roadmap.md),
  [setup repo spec](../specs/setup-repo.md),
  [command spec](../specs/lodge-command.md)
- Builds on: [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md)
