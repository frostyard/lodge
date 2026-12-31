# Spec: The setup repo and the engine

This contract governs the chezmoi repo that Lodge creates (the setup repo),
the `.lodge.toml` file in it, the files that Lodge generates from it, and
what each call of the Go package `github.com/frostyard/lodge/lodge` does to
the repo and to the home directory. The `lodge` command and the window will
call that package; a person can read the repo with plain chezmoi and Git.

Phase 1 of the [roadmap](../plans/roadmap.md#phase-1--the-engine-medium)
built it, with three catalog tools. The
[design overview](../design/overview.md) describes the whole design: a key,
file or command that only the design names is not part of this contract yet.

## Interface

### Paths

The setup repo is chezmoi's default source directory,
`~/.local/share/chezmoi`.

| In the setup repo | In the home directory | Owner | Holds |
| --- | --- | --- | --- |
| `.lodge.toml` | none | Lodge | The person's choices |
| `dot_bashrc` | `~/.bashrc` | the person | Their Bash setup; its first line loads `shell.bash` |
| `dot_gitconfig` | `~/.gitconfig` | the person | Their Git settings; its first entry includes Lodge's `gitconfig` |
| `dot_config/exact_lodge/shell.bash` | `~/.config/lodge/shell.bash` | Lodge | Shell setup of the chosen tools |
| `dot_config/exact_lodge/gitconfig` | `~/.config/lodge/gitconfig` | Lodge | Git name and email |
| `dot_config/exact_lodge/Brewfile` | `~/.config/lodge/Brewfile` | Lodge | The tools that Homebrew installs |
| `dot_config/mise/conf.d/lodge.toml` | `~/.config/mise/conf.d/lodge.toml` | Lodge | The tools that mise installs |
| `dot_config/environment.d/lodge.conf` | `~/.config/environment.d/lodge.conf` | Lodge | `PATH` for apps that do not start from a terminal |
| `.chezmoiscripts/run_onchange_after_lodge-install.sh.tmpl` | none | Lodge | The install script |

chezmoi names a file of the person's by its permissions: a `~/.bashrc` that
only its owner can read is `private_dot_bashrc`.

Lodge keeps three things outside the repo:

| Path | Holds |
| --- | --- |
| `~/.local/state/lodge/lock` | The lock (rule 11) |
| `~/.local/share/lodge/backups/<UTC time>/<path>` | The copy of a file, made before Lodge changed or replaced it |
| `~/.config/chezmoi/chezmoistate.boltdb` | chezmoi's own record of what it wrote |

### `.lodge.toml`

| Key | Type | Required | Constraints |
| --- | --- | --- | --- |
| `version` | integer | yes | `1` |
| `tools` | array of strings | yes | Catalog names, in order, each once |
| `[installer]` | table of strings | no | Each key is in `tools`; each value is `"brew"` or `"mise"` |
| `[versions]` | table of strings | no | Each key is in `tools` and is installed by mise; each value is not empty |
| `[git]` `name` | string | no | No control character |
| `[git]` `email` | string | no | No control character |

```toml
# Lodge wrote this file. It holds your choices; Lodge builds its other files
# from it. Change it with Lodge, not by hand.
version = 1
tools = ["bat", "node", "zoxide"]

[versions]
node = "22"

[git]
email = "you@example.com"
name = "Your Name"
```

### The catalog

An entry is `lodge/catalog/<name>.toml`, built into the program. A file
`<name>.bash` beside it holds the lines the tool needs in a Bash startup.

| Key | Type | Required | Constraints |
| --- | --- | --- | --- |
| `name` | string | yes | The file's name; lower-case letters, digits and `._+-` |
| `about` | string | yes | Not empty |
| `package` | string | yes | The name the installer knows |
| `installer` | string | yes | `"brew"` or `"mise"` |
| `language` | boolean | no | `true` only with `installer = "mise"` |
| `version` | string | no | Only with `installer = "mise"`; the version unless `[versions]` sets one |

The catalog holds `bat` (Homebrew), `zoxide` (Homebrew, with shell lines) and
`node` (mise, a language, version `lts`).

### The generated files

Lodge writes `.lodge.toml` and the six files below on every change. The six
follow from `.lodge.toml` and the catalog only. Each says in a comment that
Lodge wrote it.

| File | Content after the comment |
| --- | --- |
| `shell.bash` | A guard that returns in a shell that is not interactive. Then `mise activate bash`, when a chosen tool is installed by mise. Then each chosen tool's `.bash` file, in the order of `tools`. |
| `gitconfig` | `[user]` with `name` and `email`, each when set. |
| `Brewfile` | `brew "<package>"` for each chosen tool that Homebrew installs. |
| `mise/conf.d/lodge.toml` | `[tools]`, then `<package> = "<version>"` for each chosen tool that mise installs. The version is the one in `[versions]`, else the catalog's, else `latest`. |
| `environment.d/lodge.conf` | `PATH=$HOME/.local/share/mise/shims:$PATH`, when a chosen tool is installed by mise. |
| the install script | Fixed text with a digest of the Brewfile and of the mise file, so chezmoi runs it again when either changes. It runs `brew bundle --no-upgrade --file=~/.config/lodge/Brewfile` when the Brewfile lists a tool, and `mise install` when the mise file lists one. An installer that is not on `PATH` is skipped with a line on standard error. An installer that fails makes the script fail. |

A tool's installer is the value in `[installer]`, else the catalog's
(steps 1 and 2 of
[ADR-0005](../adr/0005-install-with-homebrew-first-and-mise-for-languages.md)).

The two entries in the person's files are:

```text
[ ! -r ~/.config/lodge/shell.bash ] || . ~/.config/lodge/shell.bash # Lodge
```

```ini
[include]
	path = ~/.config/lodge/gitconfig
```

### The calls

`lodge.New(Options)` returns a `Client` for one home directory. Every call
below except `Status` takes the lock.

| Call | What it does | Commit it makes |
| --- | --- | --- |
| `Setup(SetupOptions)` | With no setup: starts one with `Tools`, or clones the one at `From`. Then applies. With a setup: applies it. `ReplaceExisting` lets it replace files that are in the way (rules 5 to 7). | `Start the setup`, for a new setup only |
| `Add(tool)` | Puts a catalog tool in `tools`, then applies | `Add <tool>` |
| `Remove(tool)` | Takes a tool out of `tools`, `[installer]` and `[versions]`, then applies. It does not uninstall. | `Remove <tool>` |
| `Save()` | Records the edits to the person's own files in the repo | `Save your edits to <files>` |
| `Undo()` | Reverses the last commit, then applies. It does not uninstall. | `Undo: <subject>`, or `Redo: <subject>` for the reversal of an undo |
| `Apply()` | Writes the files and runs the install script | none |
| `Status()` | Compares the home directory with the setup; changes nothing | none |

Each commit has a trailer `Lodge-Change: <kind>`, where the kind is `setup`,
`add <tool>`, `remove <tool>`, `save` or `undo <short hash>`.

| Error | Means |
| --- | --- |
| `ErrNoSetup` | The source directory has no `.lodge.toml` |
| `ErrNoChange` | The tool is already in or out of the setup, or no file has an edit to save |
| `ErrLocked` | Another Lodge holds the lock |
| `ErrCannotUndo` | The last commit is not one that `Undo` reverses (rule 9) |
| `*ConflictError` | Files are in the way: `Existing` (chezmoi never wrote them) and `Edited` (Lodge's files, changed by hand) |
| `*CommandError` | chezmoi, Git or the install script failed; `Output` holds what it printed |

| `Status` field | Lists |
| --- | --- |
| `Tools` | The tools in the setup |
| `Unsaved` | The person's files with edits that `Save` has not recorded |
| `Missing` | The person's files that were deleted on this computer |
| `Edited` | Lodge's files that were changed by hand |
| `Existing` | Files that chezmoi never wrote and that an apply would replace or remove |
| `Pending` | Changes in the repo that this computer does not have; `install script` stands for the script |
| `NotLoaded` | The person's files that no longer hold Lodge's entry |
| `Uncommitted` | Paths in the repo with changes that are not committed |

## Rules

Each rule names the test that checks it. The tests are in `lodge/`, and run
the pinned chezmoi against temporary home directories.

1. **One layout.** `Setup` refuses a source directory that holds files but no
   `.lodge.toml`, and writes nothing. It refuses a repo cloned from `From`
   that has no `.lodge.toml`, and removes the clone
   ([ADR-0004](../adr/0004-keep-the-setup-in-one-fixed-chezmoi-layout.md);
   `TestSetupRefusesARepoThatLodgeDidNotCreate`).
2. **A new setup keeps the person's files.** `Setup` puts its entry before the
   content of an existing `~/.bashrc` and `~/.gitconfig`, after it copied the
   file to the backup directory. It creates a file that is missing
   (`TestSetupChangeSaveUndoAndSecondHome`,
   `TestSetupOnAnEmptyHomeWritesLodgesEntries`).
3. **The person's lines win.** In an interactive Bash, a line of `~/.bashrc`
   replaces what a tool's lines set. A Bash that is not interactive gets
   nothing from `shell.bash` (`TestYourOwnLinesWinOverLodges`).
4. **Lodge does not change a directory it did not create.** The permissions
   of an existing directory stay, `~/.config` included. The exception is
   Lodge's own `~/.config/lodge` (`TestSetupChangeSaveUndoAndSecondHome`:
   a `~/.config` of mode 0700 stays 0700).
5. **No file is replaced without a question.** A file that chezmoi never
   wrote and that the setup would replace or remove stops the call with a
   `*ConflictError`; no file of the person's has changed. With
   `ReplaceExisting`, `Setup` copies the file to the backup directory, then
   replaces it (`TestSetupChangeSaveUndoAndSecondHome`,
   `TestAFileInLodgesFolderStopsAChange`).
6. **A Lodge file that was changed by hand stops a change** before the repo
   changes. `Setup` with `ReplaceExisting` copies it, then writes Lodge's
   file. A Lodge file that was deleted is written again without a question
   (`TestAddStopsWhenALodgeFileWasEditedByHand`, `TestDeletedFilesComeBack`).
7. **An edit that is not saved survives.** No call writes over a file of the
   person's that has an edit, and no call but `Setup` with `ReplaceExisting`
   brings back one that they deleted. `Status` lists both
   (`TestSetupChangeSaveUndoAndSecondHome`, `TestDeletedFilesComeBack`).
8. **One change is one commit.** `Add`, `Remove`, `Save` and `Undo` each make
   one commit. Each refuses to start when the repo has changes that are not
   committed, and leaves them
   (`TestAChangeStopsWhenTheRepoHasUncommittedChanges`).
9. **Undo reverses a tool change only.** It reverses a commit of kind `add`,
   `remove` or `undo`. It returns `ErrCannotUndo` for the start of the setup,
   for a `save` (that would write over the person's file with older
   content), and for a commit without the trailer
   (`TestUndoRefusesWhatItCannotReverse`, `TestUndoTwiceBringsTheToolBack`).
10. **A failed install keeps the change.** Lodge applies files first, then
    the install script. When the script fails, the call returns its `Result`
    with the commit and a `*CommandError`; `Status` lists `install script`
    under `Pending`, and `Apply` runs it again
    (`TestAFailedInstallLeavesAChangeThatApplyFinishes`).
11. **One writer.** A call that changes the setup returns `ErrLocked` while
    another holds the lock. `Status` needs no lock
    (`TestASecondLodgeIsRefusedWhileOneChangesTheSetup`).
12. **The generated files follow from the choices.** The same `.lodge.toml`
    gives the same bytes, and `Undo` writes the files again from the choices
    that are back (`TestChoicesAreTheSameAfterWritingAndReading`,
    `TestRenderListsEachToolForItsInstaller`,
    `TestRenderHonoursAChosenInstallerAndVersion`).
13. **An unknown key is an error**, in `.lodge.toml` and in a catalog entry.
    Writing the file back would drop it
    (`TestParseChoicesRejectsAKeyItDoesNotKnow`,
    `TestReadCatalogRejectsABadEntry`).
14. **Two computers with one repo have the same files.** After `Setup` from
    the same repo, the files of the setup have the same content and
    permissions in both homes, and `Status` is clean in both
    (`TestSetupChangeSaveUndoAndSecondHome`).
15. **What Lodge generates is valid for its reader.** Bash accepts
    `shell.bash` and each catalog `.bash` file, `sh` accepts the install
    script, Git reads the name and email, and systemd reads the `PATH` line
    (`TestGeneratedShellFilesAreValidShell`, `TestEveryCatalogEntryIsValid`,
    `TestGitReadsTheIdentityThatLodgeWrites`,
    `TestSystemdReadsTheSessionFile`).
16. **No test works on the real home directory.** Every `lodge.Options` in a
    test file sets `Home` (`internal/repocheck`:
    `TestEngineTestsNameTheirHome`).

## Derived artifacts

| Artifact | Derivation |
| --- | --- |
| The six generated files | `render` in `lodge/render.go`, from `.lodge.toml` and the catalog |
| The `lodge/**` entry of `.github/risk-paths.json` | This package writes to a home directory |

## Not covered yet

- No command calls the engine; Phase 2 adds the commands.
- `Add` cannot choose an installer or a version. The engine reads and follows
  `[installer]` and `[versions]`, but no call writes them.
- Steps 3 to 5 of ADR-0005's installer order need Homebrew's and mise's own
  lists.
- A deleted file of the person's cannot be saved as a deletion.
- Nothing pushes or pulls the repo.
- Not checked: a chezmoi configuration file that changes chezmoi's behaviour
  (for example `autoCommit`), and a custom `XDG_DATA_HOME` or
  `XDG_CONFIG_HOME`.
- Not checked: a real login with `environment.d/lodge.conf`. The test asks
  systemd's reader, not a desktop session.
- A `README.md` in the root of the repo becomes `~/README.md`, by chezmoi's
  own rule. Lodge writes no `.chezmoiignore` yet.
- A plain `chezmoi apply`, run by hand, sets `~/.config` to chezmoi's default
  permissions. Rule 4 covers Lodge's own calls only.

## References

- Rationale: [ADR-0004](../adr/0004-keep-the-setup-in-one-fixed-chezmoi-layout.md),
  [ADR-0005](../adr/0005-install-with-homebrew-first-and-mise-for-languages.md),
  [ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md)
- Context: [design overview](../design/overview.md#the-repo), and its
  [changing files safely](../design/overview.md#changing-files-safely)
- Plan: [roadmap, Phase 1](../plans/roadmap.md#phase-1--the-engine-medium)
