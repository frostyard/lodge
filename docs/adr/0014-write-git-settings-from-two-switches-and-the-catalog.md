# 0014 — Write Git settings from two switches and the catalog, and make a tool's settings do nothing without the tool

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

- The [design](../design/overview.md#the-catalog) puts "delta, short
  aliases, sensible defaults, gh" in the Git group of the starter setup, and
  its example `.lodge.toml` has `aliases = true` in `[git]`.
- [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md) puts
  Lodge's `[include]` at the top of `~/.gitconfig`, so a later line of the
  person's wins over `~/.config/lodge/gitconfig`.
- At `f0fda92` the engine reads `name` and `email` of `[git]` and writes
  them as `[user]`. No call sets them, and the catalog has no Git settings
  (`docs/specs/setup-repo.md`, "Not covered yet").
- Lodge runs Git in the setup repo with the person's own Git configuration
  (`gitSource` in `lodge/client.go`): `commit`, `revert`, `fetch`, `merge`
  and `push`.
- The setup repo reaches a second computer before its tools do: `Setup`
  writes the files, then runs the install script, and an install can fail.
- The owner's old Git configuration (`bketelsen/dotfiles`,
  `dot_gitconfig.tmpl`, read at `1e745f4` on 2026-12-31) sets
  `init.defaultBranch`, `push.default` and `push.autoSetupRemote`,
  `pull.rebase`, `fetch.prune`, `rebase.autoStash`, `diff.colorMoved`,
  `merge.conflictStyle`, `core.excludesFile`, 16 aliases, and `gh` as the
  credential helper for `github.com` and `gist.github.com`, each after a
  line that clears the helpers before it.
- Observed on 2026-12-31 on the owner's machine (Debian forky), in a
  throwaway home, with Git 2.53.0 and delta 0.26.3 from Homebrew:
  - With `core.pager = delta` and no `delta` on the `PATH`, `git diff` on a
    pseudo-terminal printed `fatal: unable to execute pager 'delta'` and
    ended with status 128.
  - With `interactive.diffFilter = delta --color-only` and no `delta`,
    `git add -p` ended with status 1 and `mismatched output from
    interactive.diffFilter`.
  - With `core.pager = "if command -v delta >/dev/null 2>&1; then delta;
    else ${PAGER:-less}; fi"`, `git diff` on a pseudo-terminal showed
    delta's output when `delta` was on the `PATH`, and the plain diff when it
    was not. The same form of `interactive.diffFilter`, with `cat` as the
    other branch, let `git add -p` show its hunk without `delta`.
  - With `helper = "!command -v gh >/dev/null 2>&1 && gh auth
    git-credential"` under `[credential "https://github.com"]`,
    `git credential fill` for `github.com` returned the answer of a stand-in
    `gh` on the `PATH`. Without a `gh`, it printed no line about `gh` and
    went on to ask for a user name. For `example.org` it did not run the
    helper.
  - With `*.x` in `~/.config/git/ignore`, `git status` ignored a file `b.x`.
    With `core.excludesFile` set to another file, it listed `b.x`.
  - `brew info --json=v2 --formula` gave each of these 17 names as a
    formula's own name: `btop`, `dust`, `dysk`, `eza`, `fd`, `gh`,
    `git-delta`, `glab`, `jq`, `just`, `lazygit`, `ripgrep`, `shellcheck`,
    `shfmt`, `tealdeer`, `tmux`, `yq`. `mise registry` gave `core:python`
    and `core:go`.

## Decision

1. **`[git]` gets two switches, `aliases` and `defaults`.** Each turns on
   one fixed set of settings that ships inside Lodge:
   `lodge/files/git-aliases.gitconfig` and
   `lodge/files/git-defaults.gitconfig`. A person does not choose single
   lines of a set: a line of their own in `~/.gitconfig` wins.
2. **A catalog entry can carry Git settings**, in `catalog/<name>.gitconfig`.
   Lodge writes them while the tool is in the setup. `git-delta` and `gh`
   have them.
3. **`~/.config/lodge/gitconfig` has a fixed order:** `[user]`, the
   defaults, the aliases, then each tool's settings by the tool's name. No
   two of the sets and the tools' files set the same key.
4. **A tool's Git settings change nothing on a computer that does not have
   the tool.** A setting that runs the tool runs it behind `command -v`, and
   otherwise does what Git does without the setting.
5. **For `gh`, Lodge writes the helper line only.** It does not clear the
   helpers before it, and it does not sign in: `gh auth login` does.
6. **The defaults do not set `core.excludesFile`.** Git reads
   `~/.config/git/ignore` without it, and `lodge add` keeps that file.
7. **The defaults are 7 settings from the owner's old file:**
   `init.defaultBranch = main`, `push.autoSetupRemote`, `pull.rebase`,
   `fetch.prune`, `rebase.autoStash`, `diff.colorMoved = zebra` and
   `merge.conflictStyle = zdiff3`. The aliases are its 16.
8. **One call, `SetGit`, changes `name`, `email` and the two switches**, as
   one commit that `Undo` reverses. `Sync` puts the switches of two
   computers together as it does every other choice. The command is
   `lodge git`: without a flag it shows the settings, and it changes
   nothing.
9. **The catalog gets the other 19 tools of the design's table.** An entry
   that Homebrew installs has the formula's own name, so an alias such as
   `delta` or `rg` finds the entry.

## Consequences

- A second computer, or one where an install failed, has a working `git
  diff` and `git add -p` before `delta` is there.
- The two guarded lines are longer than the ones in delta's own
  instructions, and they start a shell for each pager.
- Git asks a helper of the system's configuration before `gh`, where one is
  set. `gh auth setup-git` clears those; Lodge does not.
- A person who wants one alias of the set and not another turns the set on
  and writes their own line, or leaves the set off.
- `pull.rebase` and the other defaults also apply to the Git that Lodge
  runs in the setup repo. A test runs `Sync` with both switches on.
- The defaults need Git 2.37 or later (`push.autoSetupRemote`;
  `zdiff3` needs 2.35). Lodge does not check the version.
- A setup that already holds `gh` or `git-delta` as a tool outside the
  catalog gets their Git settings with the next change that this Lodge
  makes.
- `git-delta` is the entry's name, not `delta`: `lodge install delta` works
  through Homebrew's alias, and `lodge remove` takes `git-delta`.

## Alternatives considered

- **The lines of delta's and gh's own instructions.** Rejected: without the
  program, `git diff` ends with status 128 and `git add -p` with status 1.
- **A switch for each alias and each default.** Rejected: the person's own
  line already wins, and each switch is a key to keep, merge and show.
- **`core.excludesFile` with an ignore file that Lodge writes.** Rejected:
  it switches off the person's `~/.config/git/ignore`.
- **Clear the credential helpers before `gh`, as `gh auth setup-git`
  does.** Rejected: the line would also take effect without `gh`.
- **Run Lodge's own Git without the person's configuration.** Not done:
  commits use the person's identity and `Sync` their credentials.
- **`lodge set git.aliases on`.** Rejected for now: no other setting needs
  it yet, and `lodge git` also shows what a switch adds.
- **Catalog names as people say them (`delta`, `rg`).** Rejected:
  [ADR-0009](0009-ask-the-installers-about-a-tool-outside-the-catalog.md)
  keeps a tool under the formula's own name, and the list of installed
  formulae uses that name.

## References

- [Spec: the setup repo and the engine](../specs/setup-repo.md), rules 51 to
  56
- [Spec: the lodge command](../specs/lodge-command.md), rule 16
- [Design: the catalog](../design/overview.md#the-catalog)
- [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
  [ADR-0005](0005-install-with-homebrew-first-and-mise-for-languages.md),
  [ADR-0009](0009-ask-the-installers-about-a-tool-outside-the-catalog.md),
  [ADR-0012](0012-sync-through-the-setups-git-repo.md)
