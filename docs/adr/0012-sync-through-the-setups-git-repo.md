# 0012 — Sync through the setup's Git repo, and put two computers' changes together from the choices

- **Status:** Accepted; points 4 and 10 superseded by [0023](0023-check-folder-types-before-applying-a-setup.md)
- **Date:** 2026-12-31

## Context

- The [design](../design/overview.md#commands) names `lodge sync`: pull,
  apply and push. It says that only `lodge sync` pushes, because the setup
  repo may be public.
- [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md) makes
  `.lodge.toml` the only input, and Lodge's other files follow from it
  ([spec](../specs/setup-repo.md#rules), rule 12). The person owns
  `~/.bashrc`, `~/.gitconfig` and the files that `lodge add` keeps.
- [ADR-0010](0010-keep-secrets-out-of-the-setup-repo.md) scans a file of the
  person's when `add`, `save` or a new `setup` records it. `--no-scan`
  records a file without the scan, and the scan was added after the first
  commands, so a repo can hold a file that no scan read.
- Each change is one commit with a `Lodge-Change` trailer, and `lodge undo`
  reverses the last commit by the kind in that trailer (spec rule 9).
- The window will call the same engine
  ([ADR-0006](0006-write-lodge-in-go-with-one-package-behind-command-and-window.md)).
  A window has no terminal for Git to ask a name or a password on.
- Observed on 2026-12-31 with Git 2.53.0 and chezmoi 2.75.1, in throwaway
  homes with stand-ins for Homebrew and mise, 1 run each:
  - Two homes had one setup. One installed `zoxide` and the other `fzf`.
    `git merge origin/main` in the second then stopped with conflicts in 3
    files: `.lodge.toml` (the one line `tools = [...]`),
    `dot_config/exact_lodge/Brewfile` and `dot_config/exact_lodge/shell.bash`.
    `git rebase origin/main` stopped on the same 3 files.
  - `git merge --no-ff --no-commit` with a conflict exited 1 and left
    `MERGE_HEAD`. `git add -A -- <path>` then marked that path as merged, and
    `git merge --abort` brought the working tree back, with no change left.
  - `git merge-base` of two histories with no common commit exited 1.
  - `git ls-remote --heads` on an empty bare repo printed nothing and
    exited 0.
  - `git remote add -- origin <path>` accepted the address after `--`.
- Read on 2026-12-31 in `chezmoi help update` of chezmoi 2.75.1: without an
  `update.command`, `chezmoi update` runs `git pull --autostash --rebase`.

## Decision

1. **Where.** A setup syncs with the Git remote `origin` of its repo, on the
   branch that the repo is on. `lodge setup <repo>` gives it by cloning.
   `lodge sync --to <address>` gives it to a setup that has none. Lodge
   creates no repo at a Git host.
2. **One address.** `sync` refuses `--to` with another address than the one
   the setup has. It refuses an address that starts with a dash, has a
   control character or a space at either end, or is a relative path. It
   refuses a repo that has branches and none with the setup's name, and a
   repo whose branch shares no commit with the setup.
3. **Only what is saved.** `sync` refuses to start while a file of the
   person's has an edit that `lodge save` has not recorded. The files that
   it sends and the files on this computer are then the same.
4. **A scan before sending.** When this computer has commits that the other
   repo did not have at the last sync, `sync` scans the person's files on
   this computer, as ADR-0010 does, before it talks to the other repo.
   `--no-scan` skips it.
5. **Only the other side changed:** the repo moves forward to its commits.
6. **Both sides changed:** `sync` makes one merge commit, `Put the changes
   of two computers together`, with the trailer kind `sync`.
   - Git merges the person's own files.
   - Lodge merges the choices itself, from the last commit that both sides
     have: the tools by name, the installer and the version for each tool,
     and the Git name and email. A choice that one side changed is that
     side's. A choice that both changed in the same way is that.
   - Lodge writes its own files again from the merged choices, whatever Git
     made of them.
7. **A clash stops the sync.** When both sides changed one choice in two
   ways, or the same lines of a file of the person's, `sync` returns an
   error that names the choice or the file. It makes no commit, and leaves
   the working tree and the home directory as they were. No conflict marker
   reaches a commit or the home directory.
8. **Then apply, then send.** `sync` applies what it received, as `lodge
   apply` does, and then pushes with a plain `git push`. It never forces a
   push. A push that fails leaves the commits in the repo here.
9. **`undo` refuses a `sync` commit.**
10. **A dry run fetches nothing.** It asks the other repo for its last
    commit, and reports what it would send, or that the other repo holds
    changes that this computer does not have.
11. **Git does not ask.** Every Git call that talks to the other repo runs
    with `GIT_TERMINAL_PROMPT=0`.
12. **`lodge status` lists the commits that are not sent**, from what the
    repo here knows. It does not talk to the other repo, and the list does
    not make the computer differ from its setup.

## Consequences

- Two computers can each install a tool and sync, in any order, with no
  conflict (rule 39 of the spec).
- The history has merge commits. A person who reads it with Git sees which
  computer's changes came together where.
- A person resolves a clash with Lodge's own commands: the same choice here
  as there, or the same lines here as there and `lodge save`. Nobody edits a
  conflict marker.
- A merge commit cannot be undone with `lodge undo`. The changes that it
  joined can be reversed by a new `lodge remove` or `lodge install`.
- The scan reads the files as they are now. Not scanned: an earlier commit
  that held a secret which a later commit took out, and a file of the
  person's that is deleted on this computer and still in the repo.
- A dry run cannot see a clash, or a repo with another history behind a
  branch of the same name: both need the other repo's commits.
- A `sync` whose apply stops, such as at a file in the way, leaves the repo
  ahead of the home directory. `lodge apply` or `lodge setup --replace`
  finishes it, and the next `lodge sync` sends this computer's changes.
- A repo that needs a password which no credential helper or SSH agent
  supplies fails with Git's message, in the command and in the window.
- `sync` talks to the network. No other command does, except `setup <repo>`
  and the installers.

## Alternatives considered

- **`chezmoi update`.** It runs `git pull --autostash --rebase` (read
  above). The rebase stopped on Lodge's generated files in the run above,
  and it gives a commit that was made here another hash.
- **A plain `git merge` or `git pull`.** It stopped with 3 conflicts for 2
  installs, in the run above. Two of the 3 files are generated.
- **Rebase the commits of this computer onto the other side's, and write
  Lodge's files again in each.** It keeps the history a line, and gives
  each commit that was made here another hash. A rebase that stops at a
  file of the person's has moved some commits and not the others.
- **The last computer wins.** A forced push drops the other computer's
  changes without a message.
- **Send every change at once.** The design keeps a change local until the
  person runs `sync`, because the repo may be public.
- **Leave the conflict markers for the person.** A marker in `~/.bashrc`
  breaks the next shell, and one in `.lodge.toml` stops every Lodge command.

## References

- Contract: [setup repo spec](../specs/setup-repo.md#rules), rules 37 to 44,
  and [command spec](../specs/lodge-command.md#rules), rules 13 and 14
- Design: [overview, commands](../design/overview.md#commands)
- [ADR-0004](0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
  [ADR-0010](0010-keep-secrets-out-of-the-setup-repo.md)
- Plan: [roadmap, Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
