# 0016 — Stop `brew install` and `mise use -g` in the shell for a tool that Lodge installs with the other installer

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

- Homebrew installs everyday tools and mise installs languages
  ([ADR-0005](0005-install-with-homebrew-first-and-mise-for-languages.md)).
  The [design](../design/overview.md#pointing-brew-and-mise-the-right-way)
  says that Lodge's `shell.bash` wraps `brew install` and `mise use -g`, so
  that the wrong installer stops and prints the command to run. At `c08ed92`
  that is not built.
- At `c08ed92` nothing stops a person who types `brew install node` on a
  computer whose setup gets `node` from mise. `lodge status` then lists a
  second copy
  ([ADR-0011](0011-keep-an-installed-tool-with-the-installer-that-holds-it.md)),
  and Lodge removes no copy.
- The design ("Which installer", read at `c08ed92`) says that `mise use -g`
  for a language of the setup edits Lodge's own
  `~/.config/mise/conf.d/lodge.toml`. Lodge writes that file again from the
  choices at its next change.
- At `c08ed92` `shell.bash` returns at its first lines in a shell that is
  not interactive. It then holds `mise activate bash`, when mise installs a
  tool of the setup, and the lines of each tool. `Check` starts no shell for
  a setup whose tools have no shell lines
  ([ADR-0013](0013-compare-two-real-shells-to-find-clashes.md)).
- A tool's name in `.lodge.toml` and in the catalog matches
  `^[a-z0-9][a-z0-9._+@-]*$` (`toolName` in `lodge/choices.go`, read at
  `c08ed92`).
- Read on 2026-12-31 in `mise use --help` of mise 2026.12.23:
  - "Run from your home directory, it writes to the global config."
  - Of `--path`, `--global` and `--env`: "If you pass more than one, the
    last one wins."
  - `--override` writes to "the global override file".
  - The flags that take a value are `--postinstall`, `--tool-option`, `-e`
    and `--env`, `-j` and `--jobs`, `-p` and `--path`,
    `--minimum-release-age` and `--remove`, and of the global flags `-C`
    and `--cd`, and `-E`. The short flags without a value are `-f`, `-g`,
    `-n`, `-q`, `-v`, `-y` and `-h`.
  - A tool can be written with options, as in
    `"cargo:ripgrep[features=pcre2]"`, and with a backend before a colon.
- Observed on 2026-12-31 on the owner's machine (Debian forky), in a
  scratch home, with mise 2026.12.23 from Homebrew and the system's Bash
  5.3.15, 1 run each:
  - `mise activate bash` defined a shell function `mise`. For `deactivate`,
    `shell` and `sh` it ran the program's output in the shell; for every
    other call it ran the program by its full path.
  - The output of `mise deactivate` held the line
    `declare -F mise >/dev/null && unset -f mise`.
  - A function `brew` that a Bash defined was not known in a Bash that it
    started, and `command brew` ran the program and not the function.
- Observed on 2026-12-31, same machine: `brew info --json=v2 --formula
  nodejs golang python3` with Homebrew 7.0.25 named the formulae `node`,
  `go` and `python@3.15`. `node` had the aliases `node.js`, `node@26`,
  `nodejs` and `npm`; `go` had `go@1.27`, `golang` and `google-go`;
  `python@3.15` had `python`, `python3` and `python@3`.

## Decision

1. **`shell.bash` ends with lines of Lodge's own**, in every setup, after
   mise's lines and the tools'. The part has the name `lodge`
   (`OwnLines`).
2. **The lines define two shell functions, `brew` and `mise`.** Each stops
   the calls of rules 3 and 4, and hands every other call to what the name
   was before the lines: the program, or an earlier function such as the
   one of `mise activate`.
3. **`brew install` stops for a tool that Lodge installs with mise.** A
   name counts without a leading `homebrew/core/` and without an `@version`.
   The call goes on with `--cask` or `--casks`, and for a name with a
   version that Lodge itself installs with Homebrew, such as `python@3.13`.
4. **`mise use` that writes mise's global config stops** for a tool that
   Lodge installs with Homebrew, and for a tool of the setup that mise
   installs. A call writes the global config with `-g` or `--global` as the
   last of `--global`, `--path` and `--env`; with `--override`; and in the
   home directory without one of those and without `-C`. A name counts
   without `[options]` and without an `@version`.
5. **Lodge installs a tool with the installer that the setup has for it, or
   else the catalog's.** The lines hold those names as three fixed lists,
   written with the file. The shell asks no program.
6. **A stop prints what to run, and ends with status 1.** The message goes
   to standard error. It names `lodge install <tool>`, with `--version`
   when the call had one, and the call as typed after `command`, which goes
   past Lodge's lines. For a tool of the setup that mise installs, it names
   `lodge install <tool> --version <version>`.
7. **Nothing else changes.** A tool that is in neither the catalog nor the
   setup is not stopped. No other subcommand is stopped. A shell that is
   not interactive has no function of Lodge's, so a script calls the
   programs.
8. **`Check` compares these lines as it compares a tool's.** The part is in
   `ShellReport.Tools` as `lodge`, and a finding about the functions has
   `lodge` as its tool.

## Consequences

- Each setup's `shell.bash` changes with this release. Its next `lodge
  apply` makes the commit `Write Lodge's files again`
  ([ADR-0015](0015-start-from-a-starter-and-ship-a-tools-settings-file.md)).
- `shell.bash` now changes when a tool enters or leaves the setup and a
  list changes with it: a tool outside the catalog, a tool that mise
  installs, and a catalog tool with another installer than the catalog's.
  A dry run of such a change lists the file.
- Every setup has shell lines. `Check` starts its two shells also for a
  setup whose tools have none, and a report always has the part `lodge`.
- A person who wants the other installer for one tool runs the printed
  `command …` line, or `lodge install <tool> --with <installer>`.
- `brew install nodejs` goes on: the lines know the catalog's name `node`
  and not Homebrew's other names for a formula.
- `mise deactivate` takes the function `mise` away for that shell, and with
  it Lodge's stop. A later `mise activate` in the person's own file puts
  mise's function in the place of Lodge's; `lodge check` then lists the
  function `mise` as a clash.
- A line `unset -f brew mise` of the person's after Lodge's line turns the
  stops off. `lodge check` lists it.
- A shell that is open keeps the lists it loaded. After `lodge install` or
  `lodge remove`, a new shell has the new lists.
- `mise use -g -n <tool>`, a dry run of mise, stops too.

## Alternatives considered

- **Programs named `brew` and `mise` in a folder ahead on the `PATH`.**
  Rejected: scripts, the install script and Lodge itself call both
  programs, and each would have to find the real one behind Lodge's.
- **Ask `lodge` at each call which installer holds the tool.** Not done:
  each `brew install` would start a program first. The lists cover the
  catalog and the setup, which are the tools that Lodge has an answer for.
- **Print a note and go on.** Rejected: the tool is then held twice, which
  is what the wrappers are for.
- **Run `lodge install` in place of the call.** Rejected: the person typed
  another command, and `lodge install` changes the setup repo.
- **Stop `mise install` too.** Not done: it installs what a config asks for
  and writes no config.
- **A switch in `.lodge.toml` that turns the lines off.** Not done: the
  person's own line after Lodge's does it, and the setup then stays one
  file format.
- **State Homebrew's other names for a tool in the catalog.** Not done:
  the aliases observed include versions (`node@26`, `go@1.27`) that change
  with Homebrew's releases.

## References

- [Spec: the setup repo and the engine](../specs/setup-repo.md), rules 63 to
  69
- [Spec: the lodge command](../specs/lodge-command.md), rule 18
- [Design: pointing `brew` and `mise` the right way](../design/overview.md#pointing-brew-and-mise-the-right-way)
- [Roadmap, Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
- [ADR-0005](0005-install-with-homebrew-first-and-mise-for-languages.md),
  [ADR-0011](0011-keep-an-installed-tool-with-the-installer-that-holds-it.md),
  [ADR-0013](0013-compare-two-real-shells-to-find-clashes.md),
  [ADR-0015](0015-start-from-a-starter-and-ship-a-tools-settings-file.md)
