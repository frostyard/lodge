# 0015 — Start a setup from a starter, ship a tool's settings file in Lodge's folder, and write Lodge's files again after a new release

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

- The [design](../design/overview.md#the-catalog) sorts the catalog into
  five groups and marks 10 tools, with the Git aliases and defaults, as "on
  in the starter setup". Its repo layout lists `starship.toml` in Lodge's
  folder, "only while it's on".
- At `3721346` a catalog entry has no group and no `starter` key, `Setup`
  takes the tools it is given, and a new setup has both Git sets off
  (`docs/specs/setup-repo.md`, "Not covered yet"). No call lists the
  catalog: a person reads the tool names in the docs.
- At `3721346` `Install`, `AddTool`, `Remove`, `SetGit`, `Undo` and a `Sync`
  that puts two computers together write Lodge's files again from the
  choices.
  `Apply`, and `Setup` on a computer that has a setup, write the repo's
  files to the home directory as they are. `Check` returns `ErrNotApplied`
  when `~/.config/lodge/shell.bash` is not the file that this Lodge writes,
  and the command's advice for that error names `lodge apply`.
- chezmoi removes from a directory whose source name starts with `exact_`
  each file that the source does not hold
  ([ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md)).
  `~/.config/lodge` is such a directory.
- The owner's old prompt settings (`bketelsen/dotfiles`,
  `dot_config/starship.toml`, read at `1e745f4` on 2026-12-31) have a
  one-line `format`, `ssh_only = false` for the computer's name, a custom
  module that runs `test -f` on a file at every prompt, and language
  modules that show Starship's own symbols.
- Observed on 2026-12-31 on the owner's machine (Debian forky), in a scratch
  home, with Starship 1.28.1 from Homebrew, 1 run each:
  - `starship prompt` read `~/.config/starship.toml`.
  - With `STARSHIP_CONFIG` set to another file, it read that file and not
    `~/.config/starship.toml`.
  - With `XDG_CONFIG_HOME` set to another directory that held a
    `starship.toml`, it did not read that file, with and without a
    `~/.config/starship.toml`.
  - With `STARSHIP_CONFIG` set to a file that did not exist, it printed its
    default prompt and no message, and ended with status 0.
  - With a settings file that held `truncation_lenght` under `[directory]`,
    it printed a `WARN` line with `Unknown key` before the prompt.
- Homebrew has each of the 10 starter tools as a formula's own name
  ([ADR-0014](0014-write-git-settings-from-two-switches-and-the-catalog.md)).

## Decision

1. **Each catalog entry has a `group`**: `shell`, `files`, `git`, `system`
   or `languages`. The group `languages` holds the entries with
   `language = true`, and only them.
2. **An entry can say `starter = true`.** `Setup` with `Starter` starts a
   new setup with those entries and with both Git sets on. `Tools` adds to
   them. Without `Starter`, `Setup` does what it did. The command is
   `lodge setup --starter`.
3. **The starter is a way to start, not a state.** The setup holds the
   tools as plain choices. Nothing records that it began as the starter,
   and a later release that changes the starter changes no setup.
4. **The starter tools are the 10 of the design's table:** `starship`,
   `zoxide`, `fzf`, `atuin`, `bat`, `eza`, `fd`, `ripgrep`, `git-delta` and
   `gh`.
5. **An entry can name one settings file**, in `catalog/settings/`. Lodge
   writes it to `~/.config/lodge/<file>` while the tool is in the setup,
   and the entry's shell lines point the tool at it. `starship` has one.
6. **Lodge does not write the path where the tool looks by itself.** That
   path stays the person's, and a file of theirs there wins: the shell
   lines then leave the tool alone. For Starship the lines set
   `STARSHIP_CONFIG` only when `~/.config/starship.toml` does not exist and
   the variable is not set to another file.
7. **Starship's file is a one-line prompt** of the computer's name, the
   folder, the Git branch and status, the time of a long command, the
   folder's language and a mark that is red after an error. It has no
   custom module, it keeps Starship's rule for the computer's name (over
   SSH only), and it holds no character of the private use area, which
   only a patched font has.
8. **`Apply` and `Setup` write Lodge's files again when this Lodge writes
   them differently from the same choices**, as one commit, `Write Lodge's
   files again`, of kind `refresh`, before they apply. `Status` lists those
   files as `Outdated` and is not clean. `Undo` does not reverse that
   commit.
9. **One call, `CatalogTools`, lists the catalog** by group and says which
   tools the setup has. The command is `lodge catalog`. It changes nothing
   and works without a setup.

## Consequences

- A person who starts with `--starter` gets the 7 Git defaults of ADR-0014,
  `pull.rebase = true` among them, without naming them. `lodge git
  --defaults off` turns them off.
- A setup that holds `starship` gets the prompt settings with the next
  `lodge apply` or change of this Lodge. Its prompt changes from Starship's
  default to Lodge's, unless the person has a `~/.config/starship.toml`.
- `STARSHIP_CONFIG` is set in an interactive Bash only. A Starship that
  something else starts reads `~/.config/starship.toml`.
- A shell that was started from a shell with Lodge's `STARSHIP_CONFIG`,
  after the tool left the setup, names a file that is gone. Starship then
  shows its default prompt.
- The settings file is Lodge's: an edit by hand is in the way, like an edit
  of `shell.bash`. To change the prompt, a person writes their own
  `~/.config/starship.toml`, and `lodge add` keeps it.
- `lodge apply` can make a commit. It refuses to write the files again
  over a change in the repo that is not committed.
- After that commit, `lodge undo` does not reach the change before it.
  `lodge remove` and `lodge git` still change it back.
- Two computers with different releases of Lodge write the files
  differently, and each `lodge apply` writes them its own way. Lodge does
  not record which release wrote them.
- `lodge status` is not clean after a new release of Lodge changed a tool's
  lines, until `lodge apply`.

## Alternatives considered

- **The starter as what `lodge setup` does without a flag.** Rejected: at
  `3721346` that call starts a setup without tools, and a flag leaves it so.
  The window can offer the starter with its switches on.
- **Several starters with names.** Not done: the roadmap asks first whether
  the one set is right.
- **Write `~/.config/starship.toml` as a file of Lodge's.** Rejected: that
  path is where a person's own file is, and Lodge replaces no file of
  theirs without a question (ADR-0004).
- **Write it once as a file of the person's, like `~/.bashrc`.** Rejected:
  it would stay after the tool left the setup, and a later release could
  not change it.
- **Write the files again in `Status`.** Rejected: `Status` writes nothing.
- **Leave it to the next change, as at `3721346`.** Rejected: `Check`
  stops on such a setup, and the advice it gives did not help.
- **Record the release in `.lodge.toml` and refuse an older Lodge.** Not
  done: the repo is not published, and no second release exists yet.
- **Symbols of a patched font in the prompt.** Rejected: Lodge installs no
  font.

## References

- [Spec: the setup repo and the engine](../specs/setup-repo.md), rules 57 to
  62
- [Spec: the lodge command](../specs/lodge-command.md), rule 17
- [Design: the catalog](../design/overview.md#the-catalog)
- [Roadmap, Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
- [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
  [ADR-0013](0013-compare-two-real-shells-to-find-clashes.md),
  [ADR-0014](0014-write-git-settings-from-two-switches-and-the-catalog.md)
