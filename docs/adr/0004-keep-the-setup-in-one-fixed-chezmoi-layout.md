# 0004 — Keep the setup in one fixed chezmoi layout

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

- Lodge keeps a person's terminal setup the same on every machine. chezmoi
  already stores dotfiles in a Git repo and applies them, and the owner
  requires it.
- chezmoi repos differ widely: templates, data files, scripts and names are
  the author's choice. A tool that edits any repo must understand all of them.
- A person also writes their own lines in `~/.bashrc` and `~/.gitconfig`, and
  other programs write there too.
- chezmoi does not apply everything or nothing. With `--error-on-conflict` it
  can write some files and then stop at a file that changed.
- In a layout that built files from `.chezmoidata` and templates, reverting
  the Git commit that added a tool left the tool's settings file in the home
  directory. In a directory marked `exact_`, the same revert removed it.

## Decision

Lodge manages only repos it created, in 1 layout:

- `.lodge.toml` holds the person's choices. It is the only input.
- `dot_config/exact_lodge/` (`~/.config/lodge/`) and
  `dot_config/mise/conf.d/lodge.toml` hold files that Lodge generates whole
  from `.lodge.toml` and its catalog. Nobody edits them by hand.
- `dot_bashrc` and `dot_gitconfig` belong to the person. Each has 1 entry at
  the top that loads Lodge's file, so every later line of the person's wins.
- 1 `run_onchange_` script, with fixed text, calls `brew bundle` and
  `mise install`. The repo holds plain files and that script, so
  `chezmoi apply` sets up a machine that has no Lodge.
- Each change is 1 commit in the repo. Undo reverts the last one.

Lodge supports Bash first.

## Consequences

- Lodge can always write its files again, and a hand edit to one of them is a
  conflict that Lodge reports instead of merging.
- Turning a tool off, and undo, remove its files on every machine, because
  `exact_` deletes what the repo no longer holds.
- A person's own alias, function or key binding beats Lodge's without a
  setting. Lodge has to report the clash instead of preventing it.
- A person with an existing chezmoi repo starts a new one and brings lines
  over by hand. Lodge does not import it.
- A line in the person's file that replaces `PROMPT_COMMAND` can switch off a
  Lodge tool. `lodge check` must detect that.
- The layout is a contract: a change to it needs a migration for every repo
  that Lodge created.

## Alternatives considered

- **Snow's own files, without chezmoi:** the owner wants the tool to own his
  chezmoi setup and to sync through it.
- **Adopt any existing chezmoi repo:** Lodge would have to parse arbitrary
  templates and scripts, and could not promise that its edits are safe.
- **Templates and `.chezmoidata` instead of generated files:** a Git revert
  left a file behind, and a template error shows up only at apply time.
- **Lodge's entry at the end of the startup file:** Lodge's tools would beat
  the person's own lines, which is the opposite of the rule above.

## References

- Shapes: [design overview](../design/overview.md),
  [product vision](../design/vision.md), [roadmap](../plans/roadmap.md),
  [setup repo spec](../specs/setup-repo.md)
- Builds on: [ADR-0001](0001-record-architecture-decisions.md)
- Related: [ADR-0005](0005-install-with-homebrew-first-and-mise-for-languages.md),
  [ADR-0006](0006-write-lodge-in-go-with-one-package-behind-command-and-window.md),
  [ADR-0008](0008-refuse-chezmoi-settings-that-make-chezmoi-and-lodge-disagree.md)
