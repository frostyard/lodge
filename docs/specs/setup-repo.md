# Spec: The setup repo and the engine

This contract governs the chezmoi repo that Lodge creates (the setup repo),
the `.lodge.toml` file in it, the files that Lodge generates from it, and
what each call of the Go package `github.com/frostyard/lodge/lodge` does to
the repo and to the home directory. The `lodge` command calls that package
([command spec](lodge-command.md)), and so does the window
([window spec](lodge-window.md)); a person can read the repo with plain
chezmoi and Git.

Phase 1 of the [roadmap](../plans/roadmap.md#phase-1--the-engine-medium)
built it, with three catalog tools. Phase 2 added the choice of installer
and version, the dry run, the check of chezmoi's configuration, tools
outside the catalog, the person's own files with the scan for secrets, the
tools that are on a computer already, the sync with a Git repo, the
comparison of the person's shell with the tools' lines, and the Git
settings: two sets of Lodge's, and what a tool brings. The
[design overview](../design/overview.md) describes the whole design: a key,
file or command that only the design names is not part of this contract yet.

## Interface

### Paths

The setup repo is chezmoi's default source directory,
`~/.local/share/chezmoi`. Lodge refuses to work when chezmoi itself would
use another directory (rule 19).

| In the setup repo | In the home directory | Owner | Holds |
| --- | --- | --- | --- |
| `.lodge.toml` | none | Lodge | The person's choices |
| `dot_bashrc` | `~/.bashrc` | the person | Their Bash setup, with Lodge's entry for `shell.bash` |
| `dot_config/lodge-user/bash/{env,functions,aliases}.bash` | `~/.config/lodge-user/bash/{env,functions,aliases}.bash` | the person | Bash additions (rules 58 and 75) |
| `dot_gitconfig` | `~/.gitconfig` | the person | Their Git settings, with Lodge's `[include]` entry |
| `dot_config/exact_lodge/shell.bash` | `~/.config/lodge/shell.bash` | Lodge | Shell setup of the chosen tools |
| `dot_config/exact_lodge/gitconfig` | `~/.config/lodge/gitconfig` | Lodge | Git settings: who the person is, the two sets and the tools' settings |
| `dot_config/exact_lodge/<file>`, such as `starship.toml` | `~/.config/lodge/<file>` | Lodge | The settings file of a chosen tool that has one (rule 59) |
| `dot_config/exact_lodge/Brewfile` | `~/.config/lodge/Brewfile` | Lodge | The tools that Homebrew installs |
| `dot_config/mise/conf.d/lodge.toml` | `~/.config/mise/conf.d/lodge.toml` | Lodge | The tools that mise installs |
| `dot_config/environment.d/lodge.conf` | `~/.config/environment.d/lodge.conf` | Lodge | `PATH` for apps that do not start from a terminal |
| `.chezmoiscripts/run_onchange_after_lodge-install.sh.tmpl` | none | Lodge | The install script |
| chezmoi's name for the file, such as `dot_config/starship.toml` | The file, such as `~/.config/starship.toml` | the person | A file that `AddFile` put in the setup |

chezmoi names a file of the person's by its permissions: a `~/.bashrc` that
only its owner can read is `private_dot_bashrc`. It gives the file the
permissions that the name and the umask leave (rule 31).

Lodge keeps three things outside the repo:

| Path | Holds |
| --- | --- |
| `~/.local/state/lodge/lock` | The lock (rule 11) |
| `~/.local/share/lodge/backups/<UTC time>/<path>` | The copy of a file or symbolic link, made before Lodge changed or replaced it |
| `~/.config/chezmoi/chezmoistate.boltdb` | chezmoi's own record of what it wrote |

### `.lodge.toml`

| Key | Type | Required | Constraints |
| --- | --- | --- | --- |
| `version` | integer | yes | `1` |
| `tools` | array of strings | yes | Tool names, in order, each once: a catalog name, or the name an installer knows a tool outside the catalog by. Lower-case letters, digits and `._+@-` |
| `keep_bash_keys` | boolean | no | Defaults to `false`; Lodge writes it only when `true` (rule 77) |
| `[installer]` | table of strings | no | Each key is in `tools`; each value is `"brew"` or `"mise"`. A catalog tool has a key only when its installer is not the catalog's. A tool outside the catalog always has one |
| `[versions]` | table of strings | no | Each key is in `tools` and is installed by mise; each value is not empty |
| `[git]` `name` | string | no | No control character |
| `[git]` `email` | string | no | No control character |
| `[git]` `aliases` | boolean | no | `true` turns the alias set on (rule 51). Lodge writes the key only when it is `true` |
| `[git]` `defaults` | boolean | no | `true` turns the default set on (rule 51). Lodge writes the key only when it is `true` |

```toml
# Lodge wrote this file. It holds your choices; Lodge builds its other files
# from it. Change it with Lodge, not by hand.
version = 1
tools = ["bat", "htop", "node", "zoxide"]

[installer]
htop = "brew"

[versions]
node = "22"

[git]
aliases = true
defaults = true
email = "you@example.com"
name = "Your Name"
```

### The catalog

An entry is `lodge/catalog/<name>.toml`, built into the program. A file
`<name>.bash` beside it holds the lines the tool needs in a Bash startup,
and a file `<name>.gitconfig` the Git settings that the tool brings
([the Git settings](#the-git-settings)). A file in `lodge/catalog/settings/`
is the settings file of the entry that names it.

| Key | Type | Required | Constraints |
| --- | --- | --- | --- |
| `name` | string | yes | The file's name; lower-case letters, digits and `._+-` |
| `about` | string | yes | Not empty |
| `[guide]` | table | yes | One executable name (`program`), a one-line `summary` and `when`, and two to five `try` entries with an `input` and `does`. |
| `package` | string | yes | The name the installer knows. With `installer = "brew"` it is the entry's name, which is the formula's own name (rule 56) |
| `installer` | string | yes | `"brew"` or `"mise"` |
| `language` | boolean | no | `true` only with `installer = "mise"` |
| `version` | string | no | Only with `installer = "mise"`; the version unless `[versions]` sets one |
| `order` | integer | with a `.bash` file | 1 to 99, and only with a `.bash` file: a lower number's shell lines load first. No two entries share one |
| `keys` | array of strings | no | Only with a `.bash` file: the keys that the lines bind in Bash's default keymap, each written `Ctrl+R`, `Alt+C`, `Alt+Shift+C` or `Ctrl+Alt+E`, and each once (rule 49) |
| `group` | string | yes | `shell`, `files`, `git`, `system` or `languages`; `languages` exactly when `language = true` (rule 57) |
| `starter` | boolean | no | `true` puts the tool in the starter setup (rule 58) |
| `settings` | string | no | Only with a `.bash` file: the name of the tool's settings file in `lodge/catalog/settings/`. A plain file name, not `shell.bash`, `gitconfig` or `Brewfile`, and not another entry's. The file starts with `# Lodge wrote this file`, a file with the ending `.toml` is valid TOML, and the `.bash` file holds the path `/.config/lodge/<settings>` (rule 59) |

The catalog holds 29 tools, in five groups. `Groups()` returns the groups
in this order, each with its `ID` and `Title`:

| `ID` | `Title` | Starter tools | Other tools |
| --- | --- | --- | --- |
| `shell` | Shell | `atuin`, `fzf`, `starship`, `zoxide` | `direnv`, `tmux` |
| `files` | Files and text | `bat`, `eza`, `fd`, `ripgrep` | `jq`, `micro`, `sd`, `tealdeer`, `yq` |
| `git` | Git | `gh`, `git-delta` | `glab`, `lazygit` |
| `system` | System and scripts | none | `btop`, `dust`, `dysk`, `just`, `shellcheck`, `shfmt`, `xh` |
| `languages` | Languages | none | `go`, `node`, `python` |

- Homebrew installs 26. Five have shell lines: `starship` (order 10), `fzf`
  (30), `direnv` (40), `atuin` (80) and `zoxide` (90). `fzf` states the keys
  Ctrl+R, Ctrl+T and Alt+C, and `atuin` states Ctrl+R. `starship` has a
  settings file, `starship.toml`. Two have Git
  settings: `gh` and `git-delta`. The other 19 are `bat`, `btop`, `dust`,
  `dysk`, `eza`, `fd`, `glab`, `jq`, `just`, `lazygit`, `micro`, `ripgrep`, `sd`,
  `shellcheck`, `shfmt`, `tealdeer`, `tmux`, `xh` and `yq`.
- mise installs 3, each a language: `node` at version `lts`, and `go` and
  `python` without a version of the catalog's.

A tool outside the catalog has no entry: it has no description and no shell
lines, its package is its name, and `[installer]` in `.lodge.toml` says who
installs it (rule 23).

### The generated files

Lodge writes `.lodge.toml` and the files below on every change. They
follow from `.lodge.toml` and the catalog only. Each says in a comment that
Lodge wrote it.

| File | Content after the comment |
| --- | --- |
| `shell.bash` | A guard that returns in a shell that is not interactive. When a chosen tool uses mise, use the fallback in rule 74 before `mise activate bash`. Then each chosen tool's `.bash` file, in the order of the entries' `order`, lowest first (rule 25). With Keep Bash keys, replace the fzf and Atuin steps with the optional shortcut step (rule 77). Then Lodge's own lines, after `# lodge`: the functions `brew` and `mise` with the lists of rule 64 (rules 63 to 68). |
| `gitconfig` | `[user]` with `name` and `email`, each when set. Then the default set after `# Git defaults`, when `defaults` is on; the alias set after `# Git aliases`, when `aliases` is on; and the `.gitconfig` file of each chosen tool that has one after `# <tool>`, by the tool's name (rule 52). |
| `Brewfile` | `brew "<package>"` for each chosen tool that Homebrew installs. |
| a tool's settings file | The catalog's file for each chosen tool that has one, byte for byte. A setup without the tool has no such file, and chezmoi removes it from `~/.config/lodge` (rule 59). |
| `mise/conf.d/lodge.toml` | `[tools]`, then `<package> = "<version>"` for each chosen tool that mise installs. The version is the one in `[versions]`, else the catalog's, else `latest`. |
| `environment.d/lodge.conf` | `PATH=$HOME/.local/share/mise/shims:$PATH`, when a chosen tool is installed by mise. |
| the install script | Fixed text with a digest of the Brewfile and of the mise file, so chezmoi runs it again when either changes. It runs `brew bundle --no-upgrade --file=~/.config/lodge/Brewfile` when the Brewfile lists a tool, and `mise install` when the mise file lists one. If neither `PATH` nor the mise fallback in rule 74 gives the script the installer, it skips those tools with a line on standard error. An installer that fails makes the script fail. |

A tool's installer is the value in `[installer]`, else the catalog's
(steps 1 and 2 of
[ADR-0005](../adr/0005-install-with-homebrew-first-and-mise-for-languages.md)).
For a tool outside the catalog, `Install` and `Setup` put the answer of
steps 3 to 5 into `[installer]` (rule 23).

The two entries in the person's files are:

```text
[ ! -r ~/.config/lodge/shell.bash ] || . ~/.config/lodge/shell.bash # Lodge
```

```ini
[include]
	path = ~/.config/lodge/gitconfig
```

### The calls

`lodge.New(Options)` returns a `Client` for one home directory.

| `Options` field | Default | Holds |
| --- | --- | --- |
| `Home` | The current user's home directory | The home directory |
| `Source` | `<Home>/.local/share/chezmoi` | The setup repo |
| `Env` | This process's environment | The environment of the programs Lodge runs; Lodge sets `HOME` in it |
| `Chezmoi`, `Git` | `chezmoi`, `git` | The programs |
| `Output` | none | Where the install script's output goes while it runs (rule 20) |
| `DryRun` | `false` | Makes every call check and report instead of change (rule 18) |
| `SkipSecretScan` | `false` | Skips the content scan in `AddFile`, `Save`, `Setup` and `Sync` (rules 29 and 41) |

Every call below except `HasSetup`, `Entry`, `KeyName` and `Guide` reads chezmoi's
configuration first (rule 19). `Setup`, `Install`, `AddTool`, `Remove`, `AddFile`,
`RemoveFile`, `SetGit`, `SetKeepBashKeys`, `Save`, `Undo`, `UndoAt`, `Apply`
and `Sync` then take the lock, unless the call is a dry run. `AddBashAdditions`
takes an existing setup lock, without creating one, unless it is a dry run.
`Catalog()` and `Groups()` are functions of the package: they read the catalog only.

| Call | What it does | Commit it makes |
| --- | --- | --- |
| `BashAdditions(ctx)` | Plans the optional Bash files and exact append on an existing setup (rule 75) | none |
| `AddBashAdditions(ctx, offer)` | Seeds the approved local files and appends the block (rule 75) | none |
| `Setup(SetupOptions)` | With no setup: starts one with `Tools` (catalog names, or names an installer has, as for `Install`), or clones the one at `From`. `Starter` starts it with the starter tools and both Git sets, and seeds personal Bash files (rule 58). Then applies. With a setup: applies it (rule 21). Before it applies a setup that it did not just start, it writes Lodge's files again when this Lodge writes them differently (rule 61). `ReplaceExisting` lets it replace files that are in the way (rules 5 to 7). On an existing setup, a `Replacement` from `StatusForReplace` makes it refuse if the files listed for approval no longer match. | `Start the setup`, for a new setup; `Write Lodge's files again`, when they differed |
| `Install(tool, InstallOptions)` | Puts a tool in `tools`, then applies. The tool is a catalog name, a bare Homebrew formula name or a name from the mise registry (rule 23). `With` and `Version` choose the installer and the version, also for a tool that is in the setup (rule 17). | `Install <tool>`, or `Install <tool> [<version>] with <installer>` when the call chose either |
| `AddTool(tool, AddOptions)` | Keeps an installed Homebrew formula or a tool requested by mise's own config in `tools`, with that installer, then applies. `With` chooses the installer when both hold the tool. See rules 35 and 36. | `Keep <tool> with brew`, or `Keep <tool> <version> with mise` |
| `Remove(tool)` | Takes a tool out of `tools`, `[installer]` and `[versions]`, then applies. It does not uninstall. | `Remove <tool>` |
| `AddFile(path)` | Puts a file of the person's in the setup, then applies that file (rules 28 to 31). `path` is absolute, or relative to the home directory. | `Keep ~/<path>` |
| `RemoveFile(path)` | Takes a file of the person's out of the setup. The file stays on this computer (rule 32). | `Stop keeping ~/<path>` |
| `SetGit(GitOptions)` | Sets `name`, `email`, `aliases` and `defaults` of `[git]`, each when the option names it, then applies (rule 55). An empty `Name` or `Email` clears the value. | `Set the Git settings: <what changed>`, such as `name, aliases on` |
| `SetKeepBashKeys(on)` | Saves and applies the Bash key choice (rule 77) | `Turn Keep Bash keys on` or `Turn Keep Bash keys off` |
| `KeepBashKeys()` | Returns the saved Bash key choice without starting Bash | none |
| `Git()` | Returns what the setup says about Git: the name, the email address, whether each set is on, the settings of each set, and the settings that the setup's tools bring (rule 55); changes nothing | none |
| `Save()` | Records the edits to the person's own files in the repo | `Save your edits to <files>` |
| `Undo()` | Reverses the last commit if it is of a kind listed in rule 9, then applies. It does not uninstall. | `Undo: <subject>`, or `Redo: <subject>` for the reversal of an undo |
| `UndoAt(commit)` | Like `Undo`, if the full commit name still names the newest change; otherwise refuses (see the [window spec](lodge-window.md#rules)). | As for `Undo` |
| `Apply()` | Writes Lodge's files in the repo again when this Lodge writes them differently (rule 61). Then writes the files to the home directory and runs the install script, also for a tool that its installer lost (rule 71) | `Write Lodge's files again`, when they differed; else none |
| `Sync(SyncOptions)` | Brings the changes of the Git repo that the setup syncs with to this computer, applies them, and sends this computer's changes (rules 37 to 43). `To` is the address of that repo, for a setup that syncs with none yet. | `Put the changes of two computers together`, when both sides had changes; else none |
| `History(limit)` | Lists the setup's changes, the newest first, at most `limit` of them, and says why `Undo` does not reverse the newest (rule 72); changes nothing | none |
| `Status()` | Compares the home directory with the setup, and lists the tools of the setup that their installer does not hold (rule 70), what the installers hold outside it (rule 34) and the commits that are not sent (rule 44); changes nothing | none |
| `StatusForReplace()` | Like `Status`, with the file states needed to confirm replacing `Missing`, `Edited` and `Existing` (see the [window spec](lodge-window.md#rules)). | none |
| `CatalogTools()` | Returns the catalog's tools in the order of the groups, then of the names, and says which of them the setup has. It works on a computer without a setup (rule 62); changes nothing | none |
| `Guide(name)` | Reads the setup’s guide without running a program (rule 76) | none |
| `Check()` | Starts Bash twice, with only the shell lines of the setup's tools and with the person's startup files, and reports how the two differ (rules 45 to 48). It also lists catalog keys (rule 49) or observed Keep Bash keys shortcuts (rule 77). It changes nothing itself; the shells run the person's startup files | none |
| `HasSetup()` | Reports whether the source directory holds a `.lodge.toml` | none |
| `Entry(rel)` | Returns the entry for the person's file `rel`, or nothing | none |
| `KeyName(sequence)` | Returns how a person reads a key sequence that Bash prints: `Ctrl+R` for `\C-r`. It returns the sequence itself for most multi-key sequences and for a key without Ctrl or Alt; it also names Ctrl+X h and Ctrl+X f | none |

Each commit has a trailer `Lodge-Change: <kind>`, where the kind is `setup`,
`install <tool>`, `remove <tool>`, `add <path>`, `forget <path>`, `git`,
`shell`, `save`, `undo <short hash>`, `sync` or `refresh`. A path is relative to the home directory.
`AddTool` makes a commit of kind `install <tool>`.

| `Result` field | Holds |
| --- | --- |
| `Created` | `true` when `Setup` started a new setup |
| `Tools` | The tools of the new setup that `Setup` started, or would start in a dry run, as in `Status.Tools` |
| `Commit`, `Subject` | The commit the call made, and its first line. A dry run sets `Subject` only. |
| `Tool` | The tool that `Install`, `AddTool` or `Remove` changed, as the setup holds it: after an install, before a removal |
| `Copies` | After `AddTool`: each copy of `Tool` that the setup does not install, as in `Status.Copies` |
| `File` | The file that `AddFile` or `RemoveFile` changed in the setup: its `Path`, relative to the home directory, and its permissions on this computer `Before` and `After` the call (rule 31) |
| `KeepBashKeys` | After `SetKeepBashKeys`: the saved or proposed choice |
| `Git` | After `SetGit`: the Git settings as the setup then holds them, as `Git()` returns them. In a dry run, as the setup would hold them |
| `Saved` | The person's files whose edits `Save` recorded |
| `Backups` | The copy of each file or symbolic link that the call changed or replaced |
| `Unsaved`, `Missing` | The person's files that the call left alone: edited, or deleted on this computer |
| `NotLoaded` | Startup files with inactive entries after apply; a dry run lists only those it would leave unchanged |
| `ScriptOutput` | What the install script printed, on both streams |
| `NotInstalled` | The tools of the setup that their installer still does not hold after the install script ran for them, as in `Status.Tools` (rule 71) |
| `MiseMissing` | The setup takes a tool from mise but Lodge cannot find mise (rule 74) |
| `Sync` | What `Sync` did, or would do in a dry run: the `Remote` address and the `Branch`; `First`, when that repo had no branches; `Restored`, when it had no branches but the computer still had a tracking ref for its branch; the commits `Received` and `Sent`, oldest first, each with its `Commit` and `Subject`; `Combined`, when `Sync` put the changes of both sides together; and `Behind`, in a dry run, when that repo holds changes that this computer does not have |
| `DryRun` | `true` when the call only checked and reported |
| `Would` | What a dry run found the call would write: paths relative to the home directory, in order, then `install script` when the script would run |

A call that returns a `Result` with a `Commit` and an error saved the change
in the repo, but did not bring this computer in line (rule 10). A `Sync`
that returns a `Result` with commits in `Sync.Received` and an error brought
those commits into the repo. With a `*SendError` it also applied them; with
any other error this computer is not in line with them yet (rule 42).

| Error | Means |
| --- | --- |
| `ErrNoSetup` | The source directory has no `.lodge.toml` |
| `ErrHasSetup` | The computer has a setup, and `Setup` was asked to start or bring another (rule 21) |
| `ErrNoChange` | The setup already holds the tool that way, `AddTool` was asked for a tool of the setup, the tool is not in the setup, the file is already in the setup or is not in it, no file has an edit to save, or a Git or Bash key change asked for the values that the setup already has |
| `ErrLocked` | Another Lodge holds the lock |
| `ErrCannotUndo` | The last commit is not one that `Undo` reverses (rule 9) |
| `ErrNoRemote` | `Sync` was called without `To` for a setup that syncs with no repo (rule 37) |
| `ErrUnsaved` | `Sync` found a file of the person's with an edit that `Save` has not recorded; the error names each (rule 41) |
| `*DivergedError` | This computer and the repo at `Remote` both changed the same thing in two ways: `Choices` names what, such as `the version of node`, or `Files` names the person's files, relative to the home directory (rule 40) |
| `*SendError` | The repo at `Remote` did not take this computer's commits; `Err` holds Git's failure (rule 42) |
| `*UnsupportedSetupError` | This Lodge cannot read a choice, such as an unknown setting, newer layout version, unsupported tool, installer or value type (rule 13) |
| `*UnknownToolError` | The catalog has no tool of that name, and neither has an installer that Lodge could ask; `Asked` names the installers that have no such tool (rule 24) |
| `*NotInstalledError` | `AddTool` found no installer that holds the tool on this computer, or `With` names one that does not; `Tool` and `With` name them (rule 36) |
| `*MissingProgramError` | chezmoi or Git is not on the `PATH`, or Bash for `Check`; `Program` names it (rule 26) |
| `ErrNotApplied` | `Check` found that `~/.config/lodge/shell.bash` on this computer is not the file that the setup writes (rule 47) |
| `*ShellError` | A Bash that `Check` started did not get to the end of its startup files: `Yours` says whether it read the person's files, `TimedOut` and `Limit` whether Lodge stopped it, `Output` holds the end of what it wrote to standard error, and `Err` how it ended (rule 48) |
| `*SecretFileError` | Lodge refused a file in the home directory: `Kind` says what a file of that name usually holds, or `Found` says what chezmoi's scan reported, with the line (rules 29 and 41) |
| `*HistorySecretError` | Sync refused an outgoing blob: `Path` names the file in the setup repo and `Found` gives the scan finding. `Merging` says the staged merge was refused (rule 41) |
| `*ConflictError` | Files are in the way: `Existing` (chezmoi never wrote them) and `Edited` (Lodge's files, changed by hand) |
| `*ConfigError` | chezmoi's configuration has a setting that Lodge does not work with; `Problems` names each (rule 19) |
| `*CommandError` | chezmoi, Git or the install script failed; `Output` holds what it printed |

| `Status` field | Lists |
| --- | --- |
| `KeepBashKeys` | The saved choice for new Bash sessions (rule 77) |
| `Tools` | The tools in the setup, each with its `Name`, `About`, `Package`, `Installer` and, for a tool from mise, `Version` |
| `Files` | The person's own files in the setup, `~/.bashrc` and `~/.gitconfig` included, relative to the home directory |
| `Unsaved` | The person's files with edits that `Save` has not recorded |
| `Missing` | The person's files that were deleted on this computer |
| `Edited` | Lodge's files that were changed by hand |
| `Existing` | Files that chezmoi never wrote and that an apply would replace or remove |
| `Pending` | Changes in the repo that this computer does not have; `install script` stands for the script |
| `MiseMissing` | The setup takes a tool from mise but Lodge cannot find mise (rule 74) |
| `NotLoaded` | Existing startup files whose Lodge entry is missing or commented out, including files linked to `/dev/null` (rule 7) |
| `Uncommitted` | Paths in the repo with changes that are not committed |
| `Outdated` | Lodge's files in the repo that this Lodge writes differently from the same choices, as paths in the repo (rule 61) |
| `NotInstalled` | The tools of the setup that their installer does not hold on this computer, as in `Tools`, in the setup's order (rule 70) |
| `NotInSetup` | The tools that an installer holds on this computer and that the setup does not have, each with its `Name`, `Installer`, `Version` and `Keepable` (rule 34). They do not count for `Clean`. |
| `Remote` | The first configured push address of `origin`, or nothing |
| `Unsent` | The estimate from the local tracking ref, oldest first, each with its `Commit` and `Subject` (rule 44) |
| `Copies` | The copies of the setup's tools that the setup does not install, each with the `Tool`, the `Installer` that holds the copy, the `Name` that installer knows it by and the `Version` (rule 34). They do not count for `Clean`. |

| `GitSettings` field | Holds |
| --- | --- |
| `Name`, `Email` | `name` and `email` of `[git]`; either can be empty |
| `Aliases`, `Defaults` | Whether each set is on |
| `AliasSet`, `DefaultSet` | The settings of each set, in the order of its file, whether the set is on or off: each with its `Key`, such as `alias.st`, and its `Value` |
| `Tools` | The settings that the setup's tools bring, by the tool's name: each with the `Tool` and its `Settings` |

| `CatalogTool` field | Holds |
| --- | --- |
| `Name`, `About` | The entry's name and description |
| `Group` | The `ID` of the entry's group |
| `Installer` | `brew` or `mise`: the setup's choice for a tool that the setup has, else the catalog's |
| `Starter` | `true` for a tool of the starter setup |
| `InSetup` | `true` for a tool that the setup on this computer has |
| `Keys` | The keys that the catalog states for the tool |
| `Shell`, `Git` | Whether the tool brings shell lines, and Git settings |
| `Settings` | The tool's settings file as a path relative to the home directory, such as `.config/lodge/starship.toml`, or nothing |

| `ShellReport` field | Holds |
| --- | --- |
| `Tools` | The parts of Lodge's shell lines in the order they load: `mise` when mise installs a tool of the setup, then each tool with shell lines (or `bash-keys` for the optional fzf and Atuin lines), then `lodge` (`OwnLines`), Lodge's own lines (rule 69) |
| `Keys` | With the default choice: the keys that the catalog states (rule 49). With Keep Bash keys: the Lodge shortcuts observed with their `Keymaps`, and none if Bash was not started (rule 77). Each entry names its `Key`, `Tool`, and the tools that `Also` bind it |
| `KeepBashKeys` | Whether the setup uses the optional Bash key choice (rule 77) |
| `Compared` | `true` when `Check` started the two shells and compared them: not in a dry run, and not with `NotLoaded` |
| `NotLoaded` | `true` when `~/.bashrc` does not hold Lodge's entry; `Check` then starts no shell (rule 47) |
| `Inactive` | The entries of `Tools` whose lines add nothing to a shell (rule 46) |
| `Dropped` | The entries of `Tools` of which the person's shell has nothing (rule 46) |
| `Clashes` | Each thing that a tool sets up and that the person's shell has another way: the `Tool`; the `Kind`, which is `alias`, `function` or `key`; the `Name`, which for a key is the sequence as Bash prints it; for a key, the `Key` as `KeyName` gives it and the `Keymap` (`emacs`, `vi-insert` or `vi-command`); `Lodge`, what the tool set; and `YoursKind` and `Yours`, what the person's shell has, both empty when it has nothing. A key's value is `readline <function>`, `macro "<keys>"` or `command "<shell command>"` (rule 45) |
| `LostHooks` | Each command that a tool runs at every prompt and that the person's shell does not have: the `Tool`, the `Variable` (`PROMPT_COMMAND`, `precmd_functions` or `preexec_functions`) and the `Command` (rule 45) |
| `DryRun` | `true` when the call was a dry run |

`ShellReport.Clean` is `true` when `NotLoaded` is `false` and `Inactive`,
`Dropped`, `Clashes` and `LostHooks` are empty.

### The Git settings

The two sets are `lodge/files/git-defaults.gitconfig` and
`lodge/files/git-aliases.gitconfig`, built into the program (rule 51).

| Default | Value |
| --- | --- |
| `init.defaultBranch` | `main` |
| `push.autoSetupRemote` | `true` |
| `pull.rebase` | `true` |
| `fetch.prune` | `true` |
| `rebase.autoStash` | `true` |
| `diff.colorMoved` | `zebra` |
| `merge.conflictStyle` | `zdiff3` |

| Alias | Runs `git` |
| --- | --- |
| `s` | `status -s` |
| `st` | `status` |
| `d` | `diff` |
| `dc` | `diff --cached` |
| `ds` | `diff --stat` |
| `br` | `branch` |
| `branches` | `branch -vv` |
| `co` | `checkout` |
| `cob` | `checkout -b` |
| `ci` | `commit` |
| `ca` | `commit --amend` |
| `l` | `log --oneline -20` |
| `lg` | `log --oneline --graph --decorate -20` |
| `last` | `log -1 HEAD --stat` |
| `undo` | `reset HEAD~1 --mixed` |
| `unstage` | `reset HEAD --` |

A tool's settings are in its catalog file (rule 54):

| Tool | Setting | Value |
| --- | --- | --- |
| `gh` | `credential.https://github.com.helper` | `!command -v gh >/dev/null 2>&1 && gh auth git-credential` |
| `gh` | `credential.https://gist.github.com.helper` | The same |
| `git-delta` | `core.pager` | `if command -v delta >/dev/null 2>&1; then delta; else ${PAGER:-less}; fi` |
| `git-delta` | `interactive.diffFilter` | `if command -v delta >/dev/null 2>&1; then delta --color-only; else cat; fi` |
| `git-delta` | `delta.navigate` | `true` |

Lodge reads these four files in a plain part of Git's format (rule 53):

- a line `[section]` or `[section "subsection"]`;
- a line `key = value`, after a section line;
- a line that starts with `#` or `;`, and an empty line.

A value is bare, without `"`, `\`, `#` or `;` in it, or it is in double
quotes, where `\"` and `\\` are the only escapes. A setting's key is
`section.key`, or `section.subsection.key`.

## Rules

Each rule names the test that checks it. The tests are in `lodge/`, and run
the pinned chezmoi against temporary home directories. The tests of rules 49
and 50 that start the catalog's real programs run only on a computer that
has them (rule 50). The
[command spec](lodge-command.md) has the rules of the `lodge` command.

1. **One layout.** `Setup` refuses a source directory that holds files but no
   `.lodge.toml`, and refuses a link in place of an empty source directory;
   neither refusal writes anything. An ordinary empty source directory is
   allowed ([ADR-0004](../adr/0004-keep-the-setup-in-one-fixed-chezmoi-layout.md);
   `TestSetupRefusesARepoThatLodgeDidNotCreate`,
   `TestSetupWithAnEmptySourceOrALinkToOne`).

   A new repo and a new clone are prepared in a fresh directory beside the
   source. `Setup` renames that directory into place after the first commit,
   or after checkout and the `.lodge.toml` check for a clone. In both cases
   it checks for blocking folders against the staged repo before the rename
   (rule 4). A failure before the rename removes only the call's own staging
   directory. A kill can leave a staging directory; a retry does not use or
   remove it. Entry
   files already changed by a start, and their backups, stay in the home
   (`TestSetupRetriesAfterBeingKilled`, `TestSetupRetriesAfterAddOrCommitFails`,
   `TestSetupRetriesAfterCloneIsKilled` in `tests/e2e`).

   When Git has no commit checked out after cloning, `Setup` checks out and
   tracks the remote's `main` if present, without changing the remote. It
   refuses an empty repo and a clone that has no `.lodge.toml`
   (`TestSetupBringsMainWhenTheRemoteHeadWasNeverSet`,
   `TestSetupRefusesAnEmptyRepo`, `TestSetupRefusesARepoThatLodgeDidNotCreate`).
2. **A new setup keeps the person's files.** `Setup` puts its entry before the
   content of an existing `~/.bashrc` and `~/.gitconfig`, after any initial
   UTF-8 byte order mark. It copies a file to the backup directory before
   changing it and creates a file that is missing
   (`TestSetupChangeSaveUndoAndSecondHome`,
   `TestSetupOnAnEmptyHomeWritesLodgesEntries`,
   `TestSetupKeepsTheEntryFilesByteOrderMarkFirst`).

   Before it makes any change, including taking the lock, `Setup` checks
   that both paths are missing or regular files it can read and write.
   A refusal names the path, the link target or other problem, that nothing
   changed, and what to do next. A dry run gives the same refusal.
   `ReplaceExisting` does not bypass this check
   (`TestSetupRefusesAnUnusableEntryBeforeWriting`).

   It takes one line out of `~/.bashrc`: the line that Snow Manager adds to
   load Snow's own shell setup, which sets up the same tools a second time.

   ```text
   [ ! -r /usr/share/snow/shell/bash/load.bash ] || . /usr/share/snow/shell/bash/load.bash # Snow shell setup
   ```

   A line is that line when it holds this text from its first character
   after any initial UTF-8 byte order mark, with nothing but spaces and
   tabs after it. Each such line goes, also from a file that has Lodge's
   entry already; a commented or indented copy stays. The repo gets the file without the line, a dry run lists
   `.bashrc` in `Would`, and the copy in the backup directory holds the
   file as it was (`TestSetupTakesSnowsLineOutOfBashrc`).
3. **The person's lines win.** In an interactive Bash, a line of `~/.bashrc`
   replaces what a tool's lines set. A Bash that is not interactive gets
   nothing from `shell.bash` (`TestYourOwnLinesWinOverLodges`).
4. **Lodge does not change a directory it did not create.** The permissions
   of an existing directory stay, `~/.config` included. The exception is
   Lodge's own `~/.config/lodge` (`TestSetupChangeSaveUndoAndSecondHome`:
   a `~/.config` of mode 0700 stays 0700; `TestLodgesFolderCanStillBeRepaired`).
   **A type collision stops a change**, even with `ReplaceExisting`. A
   folder (or a link to a folder that would be replaced) at a file or
   link target, an extra folder
   under `~/.config/lodge`, or a file at a directory target returns a
   `*PathTypeError`. The error names the path and asks the person to move
   it. `Status` and a dry run report the same obstruction. Before staging an
   import, `Setup` with `From` checks the targets of a temporary checkout.
   It also checks the clone it stages before moving that clone into place
   ([ADR-0023](../adr/0023-check-folder-types-before-applying-a-setup.md);
   `TestApplyRefusesFolderCollisions`, `TestFreshSetupRefusesAPathInTheWay`,
   `TestImportRefusesAFolderAndCanBeRetried`,
   `TestSetupDoesNotPublishAStagedRepoWithAFolderInTheWay` in `tests/e2e`,
   `TestChangesRefuseThePathsTheyWouldApply`,
   `TestUndoRefusesAFolderAtAFileItWouldBringBack`,
   `TestSyncRefusesAFolderAtAnIncomingFile`,
   `TestAFileApprovedForRepairCannotBecomeAFolder`).
5. **No file is replaced without a question.** A file that chezmoi never
   wrote and that the setup would replace or remove stops the call with a
   `*ConflictError`; the blocking file is left alone. With
   `ReplaceExisting`, `Setup` copies the file to the backup directory, then
   replaces it. A file link is copied as a link with the same target text,
   even if the target does not exist. A relative target is relative to the
   link's original location; to restore the link, copy the backup without
   following it to the original path (on Linux, `cp -PT -- <backup>
   <original>`). A dry run makes no backup
   (`TestSetupChangeSaveUndoAndSecondHome`,
   `TestAFileInLodgesFolderStopsAChange`,
   `TestSetupReplaceBacksUpALinkAsALink`).
6. **A Lodge file that was changed by hand stops a change** before the repo
   changes. `Setup` with `ReplaceExisting` copies it, then writes Lodge's
   file. A Lodge file that was deleted is written again without a question
   (`TestInstallStopsWhenALodgeFileWasEditedByHand`,
   `TestDeletedFilesComeBack`).
7. **An edit that is not saved survives.** No call writes over a file of the
   person's that has an edit, and no call but `Setup` with `ReplaceExisting`
   brings back one that they deleted. `Status` lists both
   (`TestSetupChangeSaveUndoAndSecondHome`, `TestDeletedFilesComeBack`).
   `Status` also lists an existing startup file in `NotLoaded` if the only
   matches for Lodge's entry are on comment lines, even after the comment
   was saved. It skips lines starting with `#` after whitespace (also `;`
   for Git); it does not run Bash. Apply does not insert an entry to repair
   this difference (`TestStatusNamesACommentedOutBashEntry`). A startup file
   linked to `/dev/null` is also listed under `NotLoaded`
   (`TestStatusNamesAStartupFileLinkedToDevNull`).
8. **One change is one commit.** `Install`, `AddTool`, `Remove`, `AddFile`,
   `RemoveFile`, `SetGit`, `SetKeepBashKeys`, `Save`, `Undo` and `UndoAt`
   each make one commit. `Sync` makes one when it puts the changes of two computers
   together, and none otherwise.
   `Apply` and `Setup` make one when they write Lodge's files again (rule
   61). A change that would make a commit refuses to start when the repo
   has changes that are not committed, and leaves them (`TestAChangeStopsWhenTheRepoHasUncommittedChanges`,
   `TestWritingAgainStopsBeforeTheRepoChanges`).
9. **Undo reverses a change to the tools, to the list of files or to the
   Git or Bash settings.** It reverses a commit of kind `install`, `remove`,
   `add`, `forget`, `git`, `shell` or `undo`.
   The reversal of an `add` or a `forget` leaves the file on this computer
   as it is. It returns `ErrCannotUndo` for the start of the setup,
   for a `save` (that would write over the person's file with older
   content), for a `sync` (the commit joins the changes of two computers),
   for a `refresh` (the choices did not change),
   and for a commit without the trailer
   (`TestUndoRefusesWhatItCannotReverse`, `TestUndoTwiceBringsTheToolBack`,
   `TestApplyWritesLodgesFilesAgainAfterAnotherRelease`,
   `TestUndoReversesAFileChange`,
   `TestSetGitChangesTheGitSettingsInOneCommit`,
   `TestSyncPutsTheChangesOfTwoComputersTogether`).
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
    that are back. A repo whose files another release of Lodge wrote gets
    this one's from `Apply` (rule 61)
    (`TestChoicesAreTheSameAfterWritingAndReading`,
    `TestRenderListsEachToolForItsInstaller`,
    `TestRenderHonoursAChosenInstallerAndVersion`).
13. **An unknown key is an error**, in `.lodge.toml` and in a catalog entry.
    An existing setup with choices Lodge cannot read or validate is not
    changed, including by Save, Keep, Forget and offers to add Bash files.
    Lodge names unrecognized keys even if a known setting has an
    unsupported value type. The command and window give update advice
    for unsupported choices, including an unknown layout version,
    a tool missing from both the catalog and `[installer]`, or an
    unrecognized installer
    (`TestParseChoicesRejectsAKeyItDoesNotKnow`,
    `TestReadCatalogRejectsABadEntry`,
    `TestUnsupportedSetupGivesUpdateAdviceWithoutWrites`,
    `TestBashAdditionsRefuseUnknownChoicesAddedAfterPreview`).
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
17. **The person's installer and version win.** `Install` with `With` records
    the installer in `[installer]`, and with `Version` the version in
    `[versions]`; each key is written only while it differs from the catalog.
    A tool moves between the Brewfile and mise's list with its installer. A
    version for a tool that Homebrew installs, and an installer other than
    `brew` or `mise`, are refused before anything changes. `Install` returns
    `ErrNoChange` when it asks for what the setup has
    ([ADR-0005](../adr/0005-install-with-homebrew-first-and-mise-for-languages.md),
    step 1; `TestInstallChoosesTheInstallerAndTheVersion`).
18. **A dry run changes nothing.** With `Options.DryRun`, each call makes the
    same checks and returns the same refusals as the real call, except that
    a `Sync` preview does not refuse unrelated history (rule 43). It reports
    in `Result.Would` what it would write. It writes no file in the home
    directory or the repo, makes no commit, runs no installer and takes no
    lock. A dry run of `Setup` with `From` checks the source directory is
    free and looks for blocked paths in a temporary checkout. It does not
    list what the import would write. `Would` also lists a file of Lodge's that the call
    would take away, such as a tool's settings file after `Remove`
    (`TestADryRunChangesNothing`,
    `TestADryRunOfAFileChangeChangesNothing`,
    `TestADryRunOfRemoveListsTheSettingsFileThatGoesAway`).
19. **A chezmoi setting that makes chezmoi and Lodge disagree stops every
    call that uses chezmoi**, before the lock and before any write, with a `*ConfigError`:
    `git.autoAdd`, `git.autoCommit` or `git.autoPush` on, a `mode` other
    than `file`, a `destDir` other than the home directory, and a
    `sourceDir` other than Lodge's source directory. The last also covers a
    custom `XDG_DATA_HOME`, and does not apply when the caller set
    `Options.Source`. Lodge leaves the person's configuration file as it is
    ([ADR-0008](../adr/0008-refuse-chezmoi-settings-that-make-chezmoi-and-lodge-disagree.md);
    `TestChezmoiSettingsThatDoNotFitStopLodge`,
    `TestOtherChezmoiSettingsStayThePersons`,
    `TestASourceTheCallerNamedIsNotCompared`).
20. **The install script's output reaches the caller.** Each line that the
    script or an installer prints, on standard output or standard error,
    goes to `Options.Output` while the script runs and is in
    `Result.ScriptOutput`, also when the install fails
    (`TestTheInstallScriptsOutputReachesThePerson`).
21. **A computer has one setup.** On a computer that has a setup, `Setup`
    with `Tools` or `Starter` applies the existing setup only if the tools
    match exactly, including their installers and versions. `Starter`
    also requires both Git sets to be on. When supplied, `KeepBashKeys`
    must match the saved choice. A mismatch returns `ErrHasSetup`
    without changing the setup. The same `From` again applies the setup,
    so a second try with `ReplaceExisting` works. A different `From`
    returns `ErrHasSetup`; `From` together with `Tools`, `Starter` or
    `KeepBashKeys` is refused
    (`TestSetupOnAnEmptyHomeWritesLodgesEntries`,
    `TestSetupChangeSaveUndoAndSecondHome`,
    `TestTheStarterRefusesADifferentSetupOrARepo`,
    `TestSetupRefusesTheStarterWhenAGitSetIsOff`,
    `TestSetupRetriesAfterInstallIsKilled` in `tests/e2e`).
22. **What the calls report matches the setup.** `Status.Tools` and
    `Result.Tool` give each tool's installer and, for mise, its version;
    `Entry` returns the lines that `Setup` wrote, and `Guide` lists examples
    for the tools of the setup without relying on shell bindings (rule 76)
    (`TestStatusListsEachToolWithItsInstaller`,
    `TestRemoveSaysWhichInstallerHoldsTheTool`,
    `TestEntryIsTheLineThatSetupWrites`).

## Derived artifacts

| Artifact | Derivation |
| --- | --- |
| The generated files | `render` in `lodge/render.go`, from `.lodge.toml` and the catalog |
| The `lodge/**` entry of `.github/risk-paths.json` | This package writes to a home directory |

23. **Lodge asks the installers for a tool outside the catalog**, and keeps
    the answer
    ([ADR-0009](../adr/0009-ask-the-installers-about-a-tool-outside-the-catalog.md)).
    For a name that the catalog does not have, `Install` and `Setup` pick
    the installer in the order of
    [ADR-0005](../adr/0005-install-with-homebrew-first-and-mise-for-languages.md):
    the installer the person chose with `With`; else mise, when
    `mise registry <name>` lists a first backend that starts with `core:`
    (a language); else Homebrew, when
    `brew info --json=v2 --formula <name>` knows a formula; else mise, when
    its registry has the name. Only the installer that `With` names is
    asked, and Homebrew is not asked about a language. The tool's name in
    the setup is the formula's own name, so an alias such as `nvim` becomes
    `neovim`. When that name is a catalog entry's, as `ripgrep` is for
    `rg`, the tool is the catalog's (rule 56). Else `[installer]` records
    the answer, so a second computer asks
    nobody, and neither does a later change to a tool in the setup
    (`TestInstallAsksTheInstallersForAToolOutsideTheCatalog`,
    `TestOnlyMiseIsHere`, `TestAToolOutsideTheCatalogLivesInTheSetup`,
    `TestSetupTakesToolsOutsideTheCatalog`).
24. **A name that nobody knows changes nothing.** `Install` returns an
    `*UnknownToolError` that says which installers were asked, and one that
    says so when the chosen installer, or every installer, is not on this
    computer. A name that is not a tool name reaches no installer
    (`TestInstallRefusesAToolThatNoInstallerHas`).
25. **The catalog orders the shell lines.** `shell.bash` loads mise first,
    then each tool's lines by its entry's `order`. With the default choice,
    Atuin's lines come after fzf's, so Ctrl+R is Atuin's and Ctrl+T is fzf's,
    and zoxide's come last of the tools'. Keep Bash keys replaces the fzf
    and Atuin steps with its own step after the other tools (rule 77).
    Lodge's installer lines come last in both cases (rule 63)
    (`TestShellLinesComeInCatalogOrder`, `TestEveryCatalogEntryIsValid`,
    `TestReadCatalogRejectsABadEntry`).
26. **Lodge says which program is missing.** A call that uses chezmoi on a computer without
    chezmoi or Git returns a `*MissingProgramError` before it runs
    anything. Lodge looks programs up on the `PATH` of `Options.Env`, not
    on its own process's (`TestLodgeSaysWhichProgramIsMissing`), and
    starts chezmoi and Git from the place it found them there
    (`TestLodgeFindsItsProgramsOnThePathItGivesThem`).
27. **A home without `~/.config` gets one from Lodge.** Before chezmoi
    applies anything, Lodge creates `~/.config` with mode 0700 when the home
    directory has none, and does not hand it to chezmoi. chezmoi otherwise
    creates it for its own record and then stops on it
    (`TestSetupFromARepoOnAHomeWithoutAConfigFolder`).
28. **`AddFile` keeps a file of the person's.** It records the file in the
    repo with `chezmoi add`, makes one commit, and applies that one file.
    `Status.Files` lists it, `Save` records its later edits, and a second
    computer gets it. A folder that holds the file keeps its permissions on
    this computer (rule 4). A path that reaches the home directory through
    a link, such as `/home/<user>` on Snow, names the same file
    (`TestAddFileKeepsAFileOfThePersons`,
    `TestAddFileTakesAPathThroughALinkToTheHome`).
29. **Lodge puts no secret that it can find into the repo**
    ([ADR-0010](../adr/0010-keep-secrets-out-of-the-setup-repo.md)). Each
    refusal is a `*SecretFileError`, and does not change the repo or the
    person's files.
    - By name: `AddFile` refuses a file whose path is in the table below.
      Nothing overrides the names.
    - By content: `AddFile`, `Save` and a new `Setup` run chezmoi's scan on
      each file whose content they would put into the repo (the named file,
      the files with an edit, and an existing `~/.bashrc` and
      `~/.gitconfig`), before they change the repo or the person's files,
      and in a dry run as well. The scan is `chezmoi add --dry-run --secrets=error` against an
      empty source directory outside the home directory.
    - `Options.SkipSecretScan` skips the scan, not the names.

    | A path, relative to the home directory | Refused as |
    | --- | --- |
    | In `.ssh/`: every file but `config`, `known_hosts`, `authorized_keys`, `allowed_signers`, `*.pub` and the files of `config.d/` | An SSH private key |
    | `id_rsa`, `id_dsa`, `id_ecdsa`, `id_ed25519`, in any folder | An SSH private key |
    | `.env` and `.env.*`, in any folder | The secrets of a project |
    | `*.pem`, `*.key`, `*.p12`, `*.pfx`, `*.kdbx`, in any folder | A key or saved passwords |
    | The files in `secretFiles` of `lodge/files.go`, such as `.netrc`, `.git-credentials`, `.aws/credentials`, `.kube/config`, `.docker/config.json`, `.config/gh/hosts.yml` and `.bash_history` | Saved logins, or the commands the person typed |
    | Every file under a folder in `secretFolders` of `lodge/files.go`, such as `.gnupg` (but not its `*.conf` settings files), `.password-store`, `.local/share/atuin`, `.config/gcloud` and `.mozilla` | Keys, saved passwords, or a browser's or a tool's saved logins |

    (`TestAddFileRefusesAFileThatHoldsASecret`,
    `TestSaveRefusesAFileThatHoldsASecret`,
    `TestSetupRefusesASecretInThePersonsFile`).
30. **`AddFile` keeps a settings file in the home directory, and nothing
    else.** It refuses, and changes nothing: a path outside the home
    directory; a file that Lodge writes; a path in the setup repo, in
    `~/.config/chezmoi`, or in Lodge's lock and backup directories; a
    folder; a link; a file that is not a regular file; a file of more than
    1 MiB; a name with a control character; and a file in `~/.ssh` that
    someone else can read, unless its name ends in `.pub`, because rule 31
    would make it writable by its group under umask 0002
    (`TestAddFileRefusesWhatIsNotAFileOfThePersons`). The linked-parent check
    only runs for an existing setup. Without a setup, a linked parent does
    not replace the `ErrNoSetup` error (`TestAddBelowLinkedConfigWithoutSetup`).
    Before taking the lock for an existing setup, `AddFile` refuses a linked
    parent unless the setup repo already holds it as a directory. A dry run
    makes the same check. For example, a linked `~/.config` can still hold
    files to keep, whether its target is inside or outside the home
    (`TestAddFileRefusesAFileBelowALink`,
    `TestAddFileTakesAPathBelowALinkedConfig`).
31. **chezmoi sets the permissions of a file in the setup.** A file that
    only its owner can read keeps that. Any other file gets the permissions
    that the umask leaves, on every computer: a file of mode 0644 becomes
    0664 under umask 0002. That holds for the file that `AddFile` takes,
    and for the `~/.bashrc` and `~/.gitconfig` that a new `Setup` takes.
    `Result.File` gives the file's permissions before and after `AddFile`
    (`TestAddFileSaysWhenThePermissionsChange`,
    `TestSetupSetsThePermissionsOfThePersonsFiles`).
32. **`RemoveFile` leaves the file.** It takes the file out of the repo with
    `chezmoi forget`, makes one commit, and changes nothing in the home
    directory. It refuses `~/.bashrc` and `~/.gitconfig`, which load Lodge's
    files, and a file that Lodge writes
    (`TestRemoveFileLeavesTheFile`).
33. **`Status` writes nothing.** It runs `git status` with
    `--no-optional-locks`, so Git does not refresh its index and the
    repo's `.git` directory keeps its time. For rule 34 it asks Homebrew one
    question and reads one file, and runs no mise command
    (`TestStatusWritesNothingInTheRepo`,
    `TestStatusListsTheToolsThatAreNotInTheSetup`).
34. **`Status` lists what the installers hold outside the setup**
    ([ADR-0011](../adr/0011-keep-an-installed-tool-with-the-installer-that-holds-it.md)).
    Homebrew's list is the output of `brew list --formula
    --installed-on-request --full-name -1`. mise's list is the `[tools]`
    table of `~/.config/mise/config.toml`; an entry's version is its string,
    or the `version` of its table, and is empty for anything else.
    - `NotInSetup` has each entry of the 2 lists whose name is not the name
      or the package of a tool in the setup, in the order of the names.
      `Keepable` is `false` for a name that is not a tool name in
      `.lodge.toml`, such as `owner/tap/name` and `aqua:owner/repo`.
    - `Copies` has each entry of Homebrew's list for a tool that the setup
      takes from mise, and each entry of mise's list for a tool of the
      setup, whichever installer the setup takes it from.
    - Neither list counts for `Clean`.
    - A computer without Homebrew has no entry from it, and one without the
      file has none from mise. A question to Homebrew that fails, and a
      file that is not TOML, make `Status` return an error
      (`TestStatusListsTheToolsThatAreNotInTheSetup`,
      `TestStatusHasNoInventoryWithoutInstallers`,
      `TestStatusFailsWhenTheInventoryCannotBeRead`).
35. **`AddTool` keeps a tool with the installer that holds it**
    (ADR-0011). Homebrew holds a tool when `brew info --json=v2 --formula`
    reports the formula as installed. mise holds it when its own config has
    an entry for the name, or for the formula's name when the name is a
    Homebrew alias.
    - The installer that holds the tool keeps it. When both hold it, the
      order of rule 23 decides: the catalog's installer for a catalog tool,
      mise for a language, Homebrew for anything else. `With` chooses
      between the two.
    - A tool that Homebrew keeps has the formula's name. A tool that mise
      keeps has the version of mise's own config, written to `[versions]`
      unless it is the catalog's version or `latest`.
    - A catalog tool gets its entry's description and settings.
    - `AddTool` asks mise's registry only when both installers hold a tool
      outside the catalog.
    - The commit has the kind `install <tool>`, so `Undo` reverses it.
    - `Result.Copies` lists the entry in mise's own config, when there is
      one, and Homebrew's copy when mise keeps the tool
      (`TestAddToolKeepsAToolWithTheInstallerThatHoldsIt`,
      `TestAKeptToolReachesTheSecondComputer`,
      `TestADryRunOfAToolKeptChangesNothing`).
36. **`AddTool` leaves the installers' own config alone** (ADR-0011).
    - It returns a `*NotInstalledError` for a tool that no installer holds,
      and for a `With` that names an installer which does not hold it.
    - It returns `ErrNoChange` for a tool that the setup has, also with
      `With`: `Install` changes the installer of a tool in the setup.
    - It refuses a name with a `:` or a `/`, and an entry of mise's config
      that is not one version.
    - It does not write `~/.config/mise/config.toml`. The install script
      runs once, with the kept tool in its list
      (`TestAddToolRefusesWhatItCannotKeep`,
      `TestAddToolInstallsNothingNew`,
      `TestAddToolKeepsAToolWithTheInstallerThatHoldsIt`).
37. **A setup syncs with one Git repo**
    ([ADR-0012](../adr/0012-sync-through-the-setups-git-repo.md)): the
    push destination of `origin` in the setup repo, on the branch the
    setup repo is on ([ADR-0025](../adr/0025-scan-unsent-setup-history.md)).
    If `pushurl` is set, Sync queries and fetches from that address, not
    the fetch URL. Sync refuses
    multiple push addresses and an address that Git rewrites differently
    when read (`TestSyncLooksAtItsPushDestination`,
    `TestFirstSyncUsesThePushInsteadOfAddress`).
    `Setup` with `From` gives it. `Sync` with `To` gives it to a setup that
    has none, and returns `ErrNoRemote` for such a setup without `To`.
    - The first `Sync` from a new setup sends `main`. A second computer
      that brings it from a repo whose default branch does not exist
      syncs on `main` too (rule 1;
      `TestSetupBringsMainWhenTheRemoteHeadWasNeverSet`).
    - `Sync` refuses a `To` that is not the address the setup has. It
      refuses one that starts with a dash, has a control character, has a
      space at either end, or is a relative path.
    - It refuses a repo that has branches and none with the name of the
      setup's branch, and a repo whose branch shares no commit with the
      setup.
    - A `Sync` with `To` that is refused or fails leaves the setup repo
      without a remote, and the other repo as it was
      (`TestSyncSendsASetupToAnEmptyRepo`,
      `TestSyncRefusesAnAddressItCannotUse`).
38. **`Sync` receives, applies and sends** (ADR-0012). When only the other
    repo has new commits, the setup repo moves forward to them. `Sync` then
    applies as `Apply` does, and sends the commits of this computer with
    `git push`, without `--force`. `Result.Sync` lists both. A `Sync` with
    nothing new on either side reports no commits sent or received. After
    each computer has synced, both have the same setup. When the remote
    has no branches, Sync treats every commit as outgoing and sends the
    whole setup, even if the remote-tracking ref still exists
    (`TestSyncSendsASetupToAnEmptyRepo`,
    `TestSyncBringsAChangeToTheOtherComputer`,
    `TestSyncSendsAllCommitsAgainWhenTheRemoteHasNoBranch`).
39. **`Sync` puts the changes of two computers together** (ADR-0012). When
    both sides have new commits, it makes one merge commit with the kind
    `sync`.
    - Git merges the person's own files.
    - Lodge merges `.lodge.toml` from the last commit that both sides have:
      `tools` by name, each key of `[installer]` and `[versions]`, and
      `name`, `email`, `aliases` and `defaults` of `[git]`. A value that one
      side changed is that side's; a value that both changed in the same way
      takes that change.
    - Lodge's files are written again from the merged choices (rule 12).
    - `Result.Commit` and `Result.Subject` are the merge commit's, and
      `Sync.Combined` is `true`
      (`TestSyncPutsTheChangesOfTwoComputersTogether`,
      `TestMergeChoicesTakesEachSidesChange`,
      `TestMergeChoicesTakesASwitchFromTheSideThatChangedIt`).
40. **A clash stops `Sync`** (ADR-0012). When both sides changed one value
    of `.lodge.toml` in two ways, or Git cannot merge a file of the
    person's, `Sync` returns a `*DivergedError`. It makes no commit, and the
    working tree of the repo and the home directory are as they were. The
    repo has the other side's commits under `refs/remotes/origin/`
    (`TestSyncStopsWhenBothChangedTheSameThing`,
    `TestMergeChoicesTakesEachSidesChange`).
41. **`Sync` checks for unsaved edits and scans present files and outgoing
    history before sending** ([ADR-0025](../adr/0025-scan-unsent-setup-history.md)). It returns `ErrUnsaved` while
    a file of the person's has an edit that `Save` has not recorded.
    - When there are commits to send, Sync scans the person's present
      files. It also scans Git blobs added or changed in commits reachable
      from the setup branch but not from the tip the push destination
      reported. If the destination has no branches, every commit of the
      setup branch is outgoing. A later change, rename or deletion does
      not hide an outgoing version from the scan.
    - Both scans run in a dry run. A real Sync that makes a merge also
      scans staged blobs that differ from the incoming tree before it
      commits or applies the merge. A finding aborts the merge.
    - A finding names the file and prevents any push. For a historical
      version it names the source path in the setup repo. Lodge never
      rewrites history; `SkipSecretScan` skips these scans.
    - `TestSyncStartsOnlyWhenEditsAreSaved`, `TestSyncScansWhatItSends`,
      `TestSyncScansBeforeSendingTheWholeSetupAgain`,
      `TestSyncScansTheUnsentSideOfAMerge`, `TestSyncScansTheMergeBeforeRecordingIt`.
42. **What `Sync` received stays when a later step fails** (ADR-0012).
    - A `.lodge.toml` on the other side that this Lodge cannot read stops
      `Sync` before the repo here moves
      (`TestSyncRefusesASetupThatThisLodgeCannotRead`).
    - When the apply stops, such as with a `*ConflictError`, `Sync` returns
      its `Result` with `Sync.Received`. The repo has the commits, `Status`
      lists what is pending, and `Apply` or `Setup` with `ReplaceExisting`
      finishes (`TestSyncStopsAtAFileInTheWay`).
    - When the other repo does not take the push, `Sync` returns a
      `*SendError`. The commits stay in the repo here, `Status.Unsent`
      lists them, and the next `Sync` sends them
      (`TestSyncKeepsChangesThatTheRepoDoesNotTake`).
43. **A dry run of `Sync` leaves the setup repo alone, and Git never asks**
    (ADR-0012, ADR-0023). It asks for the remote branches and reports what
    it would send. When the other repo's last commit is not in the history
    here, it sets `Sync.Behind` and checks for folders in the way in a
    temporary checkout. The ignored-path check looks for collisions in the
    incoming tree (rule 73). With no shared history, a real `Sync` refuses
    the other repo; a dry run still reports `Sync.Behind`. The dry run adds
    no remote. Both the dry run and real `Sync` fetch incoming changes
    with the setup repo's Git settings, including `core.sshCommand`. Every
    Git call that talks to the other repo runs with `GIT_TERMINAL_PROMPT=0` (`TestADryRunOfASyncChangesNothing`,
    `TestSyncUsesTheSetupReposSSHCommandForIncomingChanges`,
    `TestSyncReceivesIntoAShallowClone`,
    `TestSyncWithAnIgnoredFileStillRecognizesUnrelatedHistory`,
    `TestSyncNeverLetsGitAsk`).
44. **`Status` lists the commits that are not sent** (ADR-0012), from the
    local tracking ref: every commit when it has a remote but no tracking
    ref for the branch. It shows the configured push address but does not
    ask it whether the estimate is current. A setup
    without a remote has no `Remote` and no `Unsent`. The list does not
    count for `Clean`
    (`TestSyncSendsASetupToAnEmptyRepo`,
    `TestSyncBringsAChangeToTheOtherComputer`,
    `TestSyncKeepsChangesThatTheRepoDoesNotTake`,
    `TestStatusListsEveryChangeForARepoItNeverTalkedTo`,
    `TestSyncLooksAtItsPushDestination`).

45. **`Check` compares two real shells**
    ([ADR-0013](../adr/0013-compare-two-real-shells-to-find-clashes.md)).
    It starts Bash twice, interactive, without a terminal, and with
    `--noprofile --norc`. The first reads `/etc/bash.bashrc` and then the
    shell lines of each entry of `Tools`. The second reads
    `/etc/bash.bashrc` and `~/.bashrc`. A thing is a tool's when its value
    after Lodge's lines is not the one the first shell had before them; it
    belongs to the tool whose lines gave it that value.
    - `Clashes` lists each alias, function and key of a tool that the
      person's shell has with another value, as another kind, or not at
      all. An alias of the person's with the name of a tool's function is
      a clash, because Bash looks for an alias first.
    - `LostHooks` lists each prompt command of a tool that the person's
      shell does not have. A line of the person's that adds to
      `PROMPT_COMMAND` loses none.
    - What the person set up themselves, and what `/etc/bash.bashrc` set up
      and no tool changed, is not in the report.
    - The lists are in the order the tools load

    (`TestCheckFindsNothingInAShellThatOnlyLoadsLodge`,
    `TestCheckReportsWhatYourLinesReplace`,
    `TestCheckReportsAPromptCommandThatYourLinesDrop`,
    `TestCheckLeavesOutWhatWasThereBeforeLodge`,
    `TestSnapshotReadsWhatBashHas`,
    `TestParseBindingReadsEachFormBashPrints`).
46. **`Check` names a tool that is off once** (ADR-0013). A tool whose
    lines add nothing to the first shell is in `Inactive`: Bash does not
    find its program, or something before Lodge's lines set it up. A tool
    of which the person's shell has nothing is in `Dropped`, and none of its
    things is in `Clashes` or `LostHooks`. A `~/.bashrc` whose line for
    Lodge is a comment puts every tool, and Lodge's own lines (rule 69), in
    `Dropped`
    (`TestCheckReportsAToolWhoseLinesAddNothing`,
    `TestCheckReportsAToolThatYourShellDoesNotHave`).
47. **`Check` starts a shell only when it has two things to compare**
    (ADR-0013). It returns `ErrNotApplied` when `~/.config/lodge/shell.bash`
    is missing or is not the file that the setup writes. It sets
    `NotLoaded`, and starts no shell, when `~/.bashrc` does not hold
    Lodge's entry. It starts none in a dry run, which makes the same
    checks and reports `Tools` and `Keys`. A setup whose tools have no
    shell lines still has Lodge's own (rule 63), so `Check` compares it
    (`TestCheckRefusesWhenLodgesLinesAreNotTheSetups`,
    `TestCheckStartsNoShellWithoutLodgesLine`,
    `TestCheckDryRunStartsNoShell`).
48. **A startup file cannot hold `Check` up or change what it reads**
    (ADR-0013).
    - A shell that is not through its startup files after 10 seconds is
      stopped, with the programs it started, and `Check` returns a
      `*ShellError` with `TimedOut`.
    - A shell that ends before the last line of Lodge's script, as after
      `exit` or `exec`, gives a `*ShellError` with what it wrote to standard
      error, without the two lines that every Bash without a terminal
      writes. That holds for the first shell too, when a tool's own lines
      end it after an earlier tool's: `Yours` is then `false`.
    - Lodge's own lines name each builtin as a builtin, set the options
      they need for themselves only, and start each line of their output
      with a word that is new for each run. A startup file that gives a
      builtin's name to an alias or a function, changes `IFS`, or sets
      `-u` or `-f`, does not change the report. Neither does a function
      whose name is a pattern that matches a file, and the lines leave no
      option of their own set in the shell.
    - `Check` takes no lock, makes no commit and runs no installer

    (`TestCheckStopsAShellThatDoesNotFinish`,
    `TestCheckReportsAShellThatStopsEarly`,
    `TestCheckReadsAShellWhoseStartupFileRenamesBuiltins`,
    `TestSnapshotReadsWhatBashHas`, `TestEachRunHasItsOwnMark`,
    `TestParseShellNeedsTheEndOfEachSnapshot`,
    `TestCheckFindsNothingInAShellThatOnlyLoadsLodge`,
    `TestCheckReportsAToolWhoseLinesAddNothing`).
49. **The catalog states the keys that a tool binds** (ADR-0013). `keys` of
    an entry lists them as a person reads them, and an entry without shell
    lines has none. With the default choice, `ShellReport.Keys` lists
    the keys of the setup's tools from the catalog. A key that several of
    them state belongs to the one that loads last, and `Also` names the
    others. With the real programs,
    the keys that each tool's lines change in the `emacs` keymap of a Bash
    are the ones its entry states, apart from the keys that the tool binds
    for its own lines to press, and no tool changes an arrow key
    (`TestReadCatalogRejectsABadEntry`, `TestKeyNamesGoBothWays`,
    `TestCheckFindsNothingInAShellThatOnlyLoadsLodge`,
    `TestCatalogToolsBindTheKeysTheyState`).
50. **The catalog's tools work together, and with the terminal**
    (ADR-0013). With the real programs of every catalog entry that has
    shell lines:
    - In a Bash that loads all of them in catalog order, no alias, function
      or prompt command is set by two tools, and the keys that two tools
      set are Ctrl+R in the `emacs` and `vi-insert` keymaps, by fzf and
      then Atuin (`TestCatalogToolsTakeNothingFromEachOther`).
    - A Bash on a pseudo-terminal that loads the terminal's own script
      (`/etc/profile.d/vte*.sh`) and then Lodge's lines sends the terminal
      as many window titles, and the same exit statuses, as it does
      without Lodge's lines (`TestTerminalStillGetsItsTitleAndTheExitStatus`).
    - That Bash sends the terminal no fewer prompt marks (`OSC 133` `A` and
      `B`) than a Bash that loads the terminal's script and then a new
      account's `/etc/skel/.bashrc`
      ([ADR-0017](../adr/0017-leave-the-terminals-prompt-marks-as-a-new-account-has-them.md);
      the same test, which leaves this part out on a computer without that
      file).
    - No shell lines of Lodge's name a prompt variable, `PS0` to `PS4`:
      not a catalog tool's lines and not Lodge's own (ADR-0017,
      `TestLodgesShellLinesDoNotSetThePrompt`, which needs no program).

    These tests and `TestCatalogToolsBindTheKeysTheyState` skip on a
    computer where a program, the terminal's script or util-linux's
    `script` is missing. With `LODGE_TEST_REAL_TOOLS=require` they fail
    there instead. GitHub's CI has none of the programs, so it does not run
    them. They take each program from the `PATH` without the folders of
    mise's shims, so a program that only a shim provides counts as missing
    (`TestRealProgramIsNotAShimOfMise`, which needs no program).
51. **`[git]` has two switches, and each turns on one fixed set**
    ([ADR-0014](../adr/0014-write-git-settings-from-two-switches-and-the-catalog.md)).
    With `defaults = true` the Git file holds the 7 defaults, and with
    `aliases = true` the 16 aliases, as
    [the Git settings](#the-git-settings) list them. A set that is off is
    not in the file. Each alias runs a command that Git has, and no alias
    has the name of one: Git ignores such an alias
    (`TestTheGitSetsHoldWhatTheDocsSay`, `TestEveryAliasRunsAGitCommand`,
    `TestRenderWritesGitSettingsInTheirOrder`,
    `TestChoicesAreTheSameAfterWritingAndReading`).
52. **The Git file has one order, and no key twice** (ADR-0014).
    `~/.config/lodge/gitconfig` holds `[user]`, the defaults, the aliases,
    then each tool's settings by the tool's name, each part exactly while
    its choice is in the setup. No two of the two sets and the catalog's
    files set one key, compared without case, so the order decides nothing.
    A set holds no `[user]`, `[include]` or `[includeIf]`, the alias set
    holds aliases only, and the default set holds none and does not set
    `core.excludesFile`: Git then reads the person's `~/.config/git/ignore`
    (`TestRenderWritesGitSettingsInTheirOrder`,
    `TestNoTwoGitPartsSetOneKey`, `TestReadCatalogRejectsABadEntry`,
    `TestTheDefaultsLeaveYourIgnoreFileInUse`).
53. **Lodge reads its Git files as Git does** (ADR-0014). Lodge reads the
    plain part of the format that [the Git settings](#the-git-settings)
    describe, and refuses any other line with its number. For each of the
    four files, the real Git lists the same keys and values that Lodge
    reads, and it reads the whole generated file as the parts one after the
    other (`TestParseGitFileReadsThePlainFormat`,
    `TestParseGitFileRefusesWhatItDoesNotRead`,
    `TestGitReadsLodgesGitFilesAsLodgeDoes`,
    `TestRenderWritesGitSettingsInTheirOrder`).
54. **A tool's Git settings change nothing without the tool** (ADR-0014).
    The setup's files reach a computer before its tools do. With the real
    Git and a `PATH` that has no `gh` and no `delta`:
    - `git credential fill` for `github.com` and `gist.github.com` prints no
      line about `gh` and goes on to ask the person. With a `gh` on the
      `PATH` it returns that program's answer. For another host, Git does
      not run `gh`.
    - Run by the shell, as Git runs them, the value of `core.pager` runs
      the pager of the person's `PAGER`, and the value of
      `interactive.diffFilter` passes its input on unchanged. With a `delta`
      on the `PATH` both run `delta`, the filter with `--color-only`.

    A catalog file with Git settings has at least one setting, and no
    `[user]`, `[include]` or `[includeIf]`
    (`TestAToolsGitSettingsDoNothingWithoutTheTool`,
    `TestReadCatalogRejectsABadEntry`).
55. **`SetGit` changes the Git settings in one commit, and the person's own
    line still wins** (ADR-0014,
    [ADR-0004](../adr/0004-keep-the-setup-in-one-fixed-chezmoi-layout.md)).
    - `SetGit` changes only the values that its options name, without the
      spaces around a name or an email address, and makes one commit of
      kind `git` (rule 8) that `Undo` reverses (rule 9).
    - It returns `ErrNoChange` when the options name no setting, and when
      the setup holds every named value already. It refuses a name or an
      email address with a control character. Neither changes anything.
    - A dry run reports the subject, the settings as they would be and
      `.config/lodge/gitconfig` in `Would` (rule 18).
    - `Git` returns both sets whether they are on or off, and the settings
      of the setup's tools. It returns `ErrNoSetup` without a setup, and
      changes nothing.
    - The real Git reads the values that `SetGit` wrote. A line in the
      person's `~/.gitconfig` after Lodge's `[include]` wins over the same
      key of a set, and the other keys of the set stay.
    - `Sync` carries the settings to a second computer and merges the
      switches (rule 39). It works with both sets on: Lodge runs Git in the
      setup repo with the person's configuration, `pull.rebase` included.

    (`TestSetGitChangesTheGitSettingsInOneCommit`,
    `TestSetGitRefusesWhatChangesNothingOrIsNotAValue`,
    `TestADryRunOfSetGitChangesNothing`,
    `TestGitShowsBothSetsAndTheToolsSettings`,
    `TestYourOwnGitLinesWinOverLodges`,
    `TestSyncCarriesTheGitSettingsAndRunsWithThem`).
56. **A catalog entry that Homebrew installs has the formula's own name**
    (ADR-0014). `package` of such an entry is its `name`. `Install` of an
    alias of Homebrew's, such as `delta` for `git-delta`, then gives the
    catalog's entry, with its description and its settings, and writes no
    `[installer]` key. With the real installers, Homebrew knows each of its
    entries under the entry's name, and mise's first backend for each of
    its entries starts with `core:` exactly when the entry is a language.
    That test
    skips on a computer without Homebrew or mise, as the tests of rule 50
    do (`TestReadCatalogRejectsABadEntry`,
    `TestInstallOfAnAliasFindsTheCatalogEntry`,
    `TestCatalogToolsHaveTheInstallersOwnNames`).

57. **Each catalog tool is in one group**
    ([ADR-0015](../adr/0015-start-from-a-starter-and-ship-a-tools-settings-file.md)).
    `group` of an entry is one of the five that `Groups()` returns, and it
    is `languages` exactly for a language. The groups and the starter tools
    are the ones of the table in [the catalog](#the-catalog)
    (`TestReadCatalogRejectsABadEntry`,
    `TestTheCatalogsGroupsAndStarterAreTheOnesTheDocsState`).
58. **`Setup` with `Starter` starts a setup with the starter tools, both
    Git sets and places for personal Bash lines** (ADR-0015). The new setup
    holds each entry with `starter = true`, and `aliases` and `defaults` of
    `[git]` are on.
    Homebrew installs every starter tool, so the setup has no `[installer]`
    and no `[versions]`. `Tools` adds to them: a starter tool that is named
    as well is taken once, and any other tool that is named twice is an
    error. The whole setup is the one commit `Start the setup`, and
    `Result.Tools` lists its tools. Without `Starter`, a new setup holds the
    tools of `Tools` only and both sets are off. Nothing in the setup
    records `Starter`; a retry checks the choices (rule 21)
    (`TestSetupWithTheStarterHasItsToolsAndBothGitSets`,
    `TestTheStarterTakesMoreTools`,
    `TestSetupWithoutTheStarterHasOnlyTheToolsItIsGiven`,
    `TestADryRunOfAStarterSetupChangesNothing`).

    For a new starter only, setup seeds `env.bash`, `functions.bash` and
    `aliases.bash` in `~/.config/lodge-user/bash/` as ordinary personal
    files in the first commit
    ([ADR-0027](../adr/0027-seed-personal-bash-files-with-the-starter.md)).
    Each starts with comments only: its purpose, a warning not to put secrets
    there, and a commented example.
    Setup skips occupied paths, including links, and skips the files under a
    blocked or linked parent. A symlink at `~/.config` means no starter
    Bash files are seeded. Setup does not take `~/.bash_aliases` into the
    setup or add another loader for it. A dry run lists the starter files
    it would seed in `Would` if Git would commit them (rule 73).

    Setup appends a marked block to `~/.bashrc` for the files it seeds.
    The block loads readable regular files in an interactive Bash, in the
    order above, after the existing startup lines so its settings can
    override distribution defaults.
    Normal personal-file rules then apply: `Status` reports edits, `Apply`
    leaves unsaved edits alone, `Save` keeps them and `Sync` sends them.
    Removing one from the setup leaves the local file and loader; undoing
    that removal resumes keeping the file. Bringing a starter repo to an
    existing home uses the ordinary import conflict checks (rules 4 to 7)
    (`TestStarterBashFilesArePersonal`, `TestStarterSkipsOccupiedBashPaths`,
    `TestStarterSkipsABlockedBashDirectory`, `TestStarterSkipsALinkedConfig`,
    `TestStarterBashFilesLoadAfterDefaults`).
59. **A tool's settings file comes and goes with the tool** (ADR-0015).
    While a tool with `settings` is in the setup, `~/.config/lodge/<file>`
    is the catalog's file. `Install` writes it, `Remove` takes it away, and
    `Undo` brings it back, on every computer of the setup. The file is
    Lodge's: an edit by hand is in the way (rule 6). A catalog entry whose
    settings file is missing, is shared, has a path, has the name of a file
    of Lodge's, does not say who wrote it, is not valid TOML when its name
    ends in `.toml`, or is not named by the entry's shell lines, does not
    load; neither does a settings file of no entry
    (`TestReadCatalogRejectsABadEntry`,
    `TestReadCatalogReadsAnEntrysSettingsFile`,
    `TestRenderWritesASettingsFileOnlyWhileItsToolIsThere`,
    `TestASettingsFileComesAndGoesWithItsTool`).
60. **The person's own settings win over a tool's settings file**
    (ADR-0015). Lodge writes no file at the path where the tool looks by
    itself. Starship's lines export `STARSHIP_CONFIG` with Lodge's file only
    when `~/.config/lodge/starship.toml` can be read, `~/.config/starship.toml`
    does not exist, and the variable is not set or names Lodge's file. They
    unset a `STARSHIP_CONFIG` that names Lodge's file when one of the first
    two does not hold, as in a shell that was started from another. They
    leave a `STARSHIP_CONFIG` that names another file, and they do nothing
    without `starship`. Starship's file is a prompt of one line with the
    modules `hostname`, `directory`, `git_branch`, `git_status`,
    `cmd_duration`, `python`, `nodejs`, `rust`, `golang` and `character`;
    it has no custom module, does not set `hostname.ssh_only`, and holds no
    character of the private use area. The real Starship prints the prompt
    from it without a message, with a green mark after status 0 and a red
    one after status 1; that test skips on a computer without `starship`, as
    the tests of rule 50 do
    (`TestStarshipReadsLodgesSettingsUnlessYouHaveYourOwn`,
    `TestStarshipsSettingsHoldWhatTheDocsSay`,
    `TestStarshipTakesLodgesPromptSettings`).
61. **`Apply` and `Setup` write Lodge's files again when this Lodge writes
    them differently** (ADR-0015). A file of Lodge's in the repo is outdated
    when its content is not what this Lodge writes from the choices, when
    it is missing, or when it is in Lodge's folder and the choices do not
    give it. `Status.Outdated` lists those files, and `Status` is then not
    clean. `Apply`, and `Setup` before it applies, refresh only those paths
    and commit any Git changes as `Write Lodge's files again`, of kind
    `refresh`; the result names the commit. When nothing is outdated, they
    apply the setup without a refresh or a commit. A refresh stops before
    changing the repo if it has uncommitted changes, Git would omit a file
    the refresh needs to write, or a file is in the way and `ReplaceExisting`
    is not set (rules 5, 6 and 73). An ignored personal path can also stop
    a refresh if it is in the way (rule 73).
    A dry run reports the subject and the files, and
    `install script` when the script or an install list changes. `Undo` does
    not reverse the commit (rule 9). A setup that `Setup` brings from a repo
    gets this Lodge's files in the same way
    (`TestApplyWritesLodgesFilesAgainAfterAnotherRelease`,
    `TestSetupWritesLodgesFilesAgainToo`,
    `TestWritingAgainTakesAwayWhatTheChoicesDoNotGive`,
    `TestWritingAgainStopsBeforeTheRepoChanges`,
    `TestApplyAndSetupRepairHomeWithAnUnchangedIgnoredGeneratedFile`,
    `TestRefreshLeavesAnUnchangedIgnoredGeneratedFileAlone`,
    `TestMergeWouldHasEachEntryOnceAndTheScriptLast`,
    `TestPreviewReportsAnOutdatedInstallScript`).
62. **`CatalogTools` lists the catalog and changes nothing** (ADR-0015). It
    returns every catalog tool once, in the order of `Groups()` and then of
    the names, on a computer with or without a setup. `InSetup` marks the
    tools of the setup, and `Installer` is the setup's choice for those. A
    tool of the setup that is outside the catalog is not in the list
    (`TestCatalogToolsListsTheCatalogByGroup`,
    `TestCatalogToolsMarksTheToolsOfTheSetup`).
63. **`shell.bash` ends with Lodge's own lines**
    ([ADR-0016](../adr/0016-stop-the-other-installer-in-the-shell.md)).
    Every setup has them, also one without a tool, as the last part of the
    file, after `# lodge`. The lines are `lodge/files/installers.bash` with
    the lists of rule 64. They leave five functions in a shell: `brew`,
    `mise`, `__lodge_brew`, `__lodge_mise` and `__lodge_stop`. They export
    nothing, and set no alias, trap or prompt command
    (`TestLodgesOwnLinesAreTheLastPartOfTheShellFile`,
    `TestLodgesOwnLinesAddFiveFunctionsAndExportNothing`).
64. **The lines name the installer of each tool that Lodge knows**
    (ADR-0016), as three lists of names, each sorted: the tools that Lodge
    installs with Homebrew, the tools that it installs with mise, and the
    tools of the setup that mise installs. A tool of the setup has the
    installer of `[installer]`, else the catalog's; a catalog tool outside
    the setup has the catalog's. A tool that is in neither is in no list
    (`TestLodgesOwnLinesKnowEachToolsInstaller`).
65. **`brew install` stops for a tool that Lodge installs with mise**
    (ADR-0016). Each word after `install` is a name, without a leading
    `homebrew/core/` and without an `@version`. The call goes on when a
    word is `--cask` or `--casks`, and for a name with its version that is
    in the Homebrew list, such as `python@3.13`. No other subcommand is
    looked at
    (`TestBrewAndMiseStopForAToolThatLodgeInstallsAnotherWay`).
66. **`mise use` that writes mise's global config stops for a tool that
    Lodge installs with Homebrew, and for a tool of the setup that mise
    installs** (ADR-0016). `u` is `use`. The call writes the global config:
    - with `-g` or `--global` as the last of `--global`, `-p`, `--path`,
      `-e` and `--env`. `-g` counts also in one word with `-f`, `-n`, `-q`,
      `-v` or `-y`, such as `-gy`;
    - with `--override`;
    - in the home directory, with none of those flags and without `-C` or
      `--cd`.

    Each other word is a name, without `[options]` and without an
    `@version`, except the word after a flag that takes a value: `-e`,
    `--env`, `-E`, `-j`, `--jobs`, `-p`, `--path`, `-C`, `--cd`,
    `--postinstall`, `--tool-option`, `--minimum-release-age` and
    `--remove`. No other subcommand is looked at
    (`TestBrewAndMiseStopForAToolThatLodgeInstallsAnotherWay`,
    `TestMiseUseTakesAFlagsValueForNoTool`).
67. **A stop prints what to run, and the installer is not called**
    (ADR-0016). The function writes to standard error and returns 1. For a
    tool of the other installer:

    ```
    lodge: Lodge installs node with mise, so that one installer holds each tool. To install it:
      lodge install node --version 22
    To go on with Homebrew:
      command brew install node@22
    ```

    `--version` is there when the call named a version and the tool is
    mise's. The last line is the call as typed, quoted for the shell. For a
    tool of the setup that mise installs:

    ```
    lodge: node is in your setup, and Lodge writes the version that mise installs. To change it:
      lodge install node --version 22
    To go on with mise:
      command mise use -g node@22
    ```

    with `<version>` when the call named none
    (`TestBrewAndMiseStopForAToolThatLodgeInstallsAnotherWay`,
    `TestBrewAndMiseSayWhichInstallerHoldsATool` in `tests/e2e`).
68. **Every other call goes on as before** (ADR-0016).
    - It reaches what the name was before Lodge's lines, with its words
      unchanged, and has its status: the program, or an earlier function.
      The function that `mise activate` sets up still runs in the shell,
      so `mise deactivate` and `mise shell` work.
    - The lines can load a second time.
    - They work under `set -u`.
    - `command brew` and `command mise` go past them.
    - A shell that is not interactive has none of the functions, and
      neither has a program that the shell starts

    (`TestBrewAndMiseGoOnAsBefore`,
    `TestLodgesOwnLinesKeepWhatBrewAndMiseWere`,
    `TestAShellThatIsNotInteractiveHasNoFunctionOfLodges`,
    `TestLodgesOwnLinesWrapTheRealMise`, which needs the real mise).
69. **`Check` compares Lodge's own lines as a part** (ADR-0016). `Tools`
    ends with `lodge`. A function of rule 63 that the person's shell has
    another way, or not at all, is a `Clash` with the tool `lodge`; a shell
    with none of the five has `lodge` in `Dropped`
    (`TestCheckComparesLodgesOwnLines`).
70. **`Status` lists a tool of the setup that its installer does not hold**
    ([ADR-0019](../adr/0019-ask-the-installers-whether-they-hold-the-setups-tools.md)).
    - A tool from Homebrew is installed when the output of `brew list
      --formula --full-name -1` has its package: every formula, also one
      that Homebrew installed for another.
    - A tool from mise is installed when the answer of `mise ls --current
      --json` has its package with `"installed": true`. Lodge runs that
      command in the home directory with `MISE_OFFLINE=1`.
    - `Status` asks an installer only when the setup takes a tool from it.
      An installer that Lodge cannot find holds nothing, and the copy
      that the other installer holds does not count. A question that fails,
      and an answer of mise's that is not JSON, make `Status` fail, as in
      rule 34.
    - `NotInstalled` has each tool that is not installed, in the setup's
      order. It counts for `Clean`.

    (`TestStatusListsAToolThatItsInstallerLost`,
    `TestAFormulaInstalledForAnotherCountsAsInstalled`,
    `TestAToolIsInstalledOnlyWhenItsOwnInstallerHoldsIt`,
    `TestStatusAsksOnlyTheInstallersOfTheSetup`,
    `TestAnInstallerThatCannotAnswerStopsStatus`,
    `TestAnAnswerOfMisesThatIsNotJSONStopsStatus`).
71. **A call that applies installs such a tool again** (ADR-0019). Before
    the install script, the apply asks the installers as in rule 70. When a
    tool is not installed, it takes the script out of chezmoi's record: it
    deletes each key of the bucket `entryState` that has the type `script`
    and ends with `/.chezmoiscripts/lodge-install.sh`. chezmoi then runs
    the script, although neither list changed. The record of the files
    stays.
    - After the script, the apply asks again. `Result.NotInstalled` has the
      tools that are still not installed; that is not an error.
    - With every tool installed, the apply leaves chezmoi's record alone,
      and chezmoi runs the script only when its rendered text changed.
    - A dry run lists `install script` in `Would` when a tool is not
      installed, and changes nothing.
    - A question that fails stops the apply before the script.

    (`TestStatusListsAToolThatItsInstallerLost`,
    `TestApplySaysWhatIsStillNotInstalled`,
    `TestForgettingTheScriptKeepsTheRecordOfTheFiles`,
    `TestAChangeInstallsWhatWasLostToo`,
    `TestAnInstallerThatCannotAnswerStopsStatus`,
    `TestAToolOutsideTheCatalogLivesInTheSetup`).
72. **`History` lists the commits of the setup repo, the newest first.**
    It asks Git for the commits that the repo's `HEAD` reaches, so the
    changes of another computer that `Sync` brought are among them. It
    changes nothing, takes no lock, and is the same in a dry run.
    - Each `PastChange` has the commit's full name, its subject and its
      time, as the computer that made it wrote it. `ByLodge` is false for
      a commit without the trailer `Lodge-Change`: one made by hand.
    - A `limit` above 0 lists that many; `More` then says whether the
      setup has older changes. A `limit` of 0 or less lists all.
    - `CannotUndo` is empty when the newest change is of a kind that
      `Undo` reverses: an install, a removal, a kept or forgotten file, a
      change to the Git settings, or an undo. Otherwise it is the reason
      that `Undo` gives in its `ErrCannotUndo`. One function decides for
      both calls (`undoRefusal`).
    - `CannotUndo` says nothing about the other reasons that stop a
      change: the lock, a file in the way, a commit that Git does not
      make.
    - Without a setup it returns `ErrNoSetup`, and a chezmoi setting that
      does not fit stops it (rule 19).

    (`TestHistoryListsTheChangesNewestFirst`,
    `TestHistorySaysWhyUndoWouldRefuse`, `TestHistoryNeedsASetup`,
    `TestHistoryHasTheChangesOfAnotherComputer`,
    `TestChezmoiSettingsThatDoNotFitStopLodge`).

73. **A change checks for ignored personal paths in the way.** Before
    regenerating Lodge's files, receiving changes, undoing, keeping a file,
    saving edits or forgetting a file, Lodge checks Git-ignored, untracked
    paths in the standard setup layout. The exact paths of Lodge's generated
    files are outside the check, including the catalog's settings files.
    Other ignored paths in the same directory, such as editor backups, are
    still checked. Incoming `Sync` checks for paths at, above or below an
    incoming tree entry. When the changes have to be combined, it also
    checks for paths that regenerating Lodge's files would touch. A
    fast-forward does not stop for an ignored backup in Lodge's source
    directory if it does not collide with the incoming tree.

    A refusal names the path relative to the setup repo and asks the person
    to move it out of the repo and try again. It comes before writing setup
    files, commits or tracking refs. A dry run gives the same refusal.
    `ReplaceExisting` is not an override. If a file has an unsaved edit
    and its source copy is ignored, `Save` stops without saving any file.
    Ignored files elsewhere in the repo do not block the change
    (`TestApplyLeavesAnIgnoredBackupInTheRepo`,
    `TestSyncLeavesAnIgnoredFileInTheRepo`,
    `TestUndoLeavesAnIgnoredFileInTheRepo`,
    `TestTrackedGeneratedFilesThatMatchIgnoreRulesDoNotBlockChanges`,
    `TestSyncReplacesAnIgnoredGeneratedFile`,
    `TestChoiceChangesAndSetupLeaveAnIgnoredBackupInTheRepo`,
    `TestAddLeavesAnIgnoredRemoveEntryInTheRepo`,
    `TestSaveAndRemoveLeaveAnIgnoredSourceCopyInTheRepo`).

    Separately, `AddFile`, `Save` and `Setup` stop if Git would omit a
    required source file from a commit. This also applies to a new source
    name for a saved file, to planned Bash files for a new starter setup
    (rule 58), to local Bash additions (rule 75), and to generated files
    that `Setup` would restore after cloning. For example, a global `*.bash` rule blocks a new starter setup
    and its dry run before startup files are changed, naming the planned
    Bash files and Lodge's generated `shell.bash`. A change to choices uses the same check; a
    refresh checks only outdated generated files it needs to write, not
    unchanged files. A refusal names the source path and asks the person
    to adjust their Git ignore rules. The dry run gives the same refusal;
    Lodge does not force-add. If an older Lodge left an untracked generated
    file behind, allow the path, move the untracked copy out of the setup
    repo and apply again to regenerate and commit it. An ignore rule
    matching a file already tracked by Git does not stop its edits from
    being saved (`TestKeepChecksGitIgnoreBeforeWritingTheSourceCopy`,
    `TestSaveChecksGitIgnoreWhenTheSourceNameChanges`,
    `TestSetupChecksGitIgnoreForTheFirstCommit`,
    `TestSetupChecksGitIgnoreForStarterBash`,
    `TestSetupFromRepoChecksGitIgnoreBeforeRegenerating`,
    `TestInstallChecksGitIgnoreForNewGeneratedFile`,
    `TestApplyExplainsHowToRecoverAnOutdatedUntrackedGeneratedFile`).

74. **Find mise separately from Homebrew** ([ADR-0024](../adr/0024-install-mise-separately.md)).
    The engine and the install script look on `PATH` first, then use
    `~/.local/bin/mise` if it is an executable file. When the setup uses
    mise, `shell.bash` likewise adds `~/.local/bin` if it has that file and
    Bash found no mise executable on `PATH`.
    If mise is missing, setup and install of known tools still save the
    choices, but the install script skips mise's tools. For a setup that
    uses mise, `Status` sets `MiseMissing` as well as listing those tools
    as not installed. It still reports inactive startup entries under
    `NotLoaded`. Setup and install previews report missing mise for the
    proposed choices; they do not run the script
    (`TestMiseAdviceAndRetryWithoutChangingPath`,
    `TestInactiveStartupEntriesAndMissingMiseAreReportedTogether`,
    `TestNewBashFindsLocalMiseWithoutALogin`).

75. **An existing setup gets Bash additions only on request and with
    consent** ([ADR-0028](../adr/0028-ask-before-loading-personal-bash-files.md)).
    `BashAdditions` offers a block for unused paths from rule 58. It skips
    files that already exist or that the repo holds, and does not offer
    another block when a Lodge additions block is already present. It does
    not plan an append to a linked startup file or through a linked Bash
    additions directory. `AddBashAdditions` refuses if the startup file or
    planned paths have changed. It asks Git whether it would omit any of
    the prospective source paths (rule 73); if so, it writes neither the
    files nor the block. Otherwise it creates the comment-only files and
    appends the exact block to `~/.bashrc`. The files and edit stay local;
    this does not apply the setup or make a commit. The dry run reports
    the same refusal or lists the files it would write
    (`TestBashAdditionsAppendOnlyTheShownBlockAndSeedUnusedFiles`,
    `TestBashAdditionsRefuseAnIgnoreRuleAddedAfterPreview`,
    `TestBashAdditionsChecksTheSourceNameForAnExistingDirectory`,
    `TestBashAdditionsRefuseChangedStartupFileOrSlots`,
    `TestADryRunChangesNothing`).

76. **Give first examples for the tools of this setup**
    ([ADR-0029](../adr/0029-guide-from-the-setup.md),
    [design](../design/overview.md#the-catalog)). `Guide` reads `.lodge.toml`
    and looks for the catalog tool’s executable on the path. Its argument
    matches a setup name first, then a chosen catalog tool’s executable
    name. It does not run chezmoi, a shell, an installer or a tool, or write
    to the setup. The guide adds no startup lines and gives no key advice
    (`TestReadCatalogRejectsABadEntry`, `TestGuideReadsOnlyTheChosenTools`,
    `TestGuideDoesNotAdvertisePickerKeysWithKeepBashKeys`,
    `TestGuideDoesNotInitializeReadlineAtStartup`).

77. **Keep Bash keys is a choice, not a new default.** An existing setup
    without `keep_bash_keys` and a new setup without the choice keep the
    default fzf and Atuin integration. The choice takes effect in a new
    Bash. Sync puts it together as it does the other switches, and Undo
    can reverse the change.

    - On Bash 5.2 or newer, Lodge's optional lines do not assign Ctrl+R,
      Ctrl+T, Alt+C, Ctrl+Z, Up or vi command-mode `/`. Snow's own active
      switch may still assign keys. Lodge waits until the first prompt to
      initialize Atuin without its default bindings, unless a personal
      line (including Snow's loader) already initialized it. Lodge does
      not load the fzf default initializer into the person's Bash.
    - On Bash 5.2 or newer, in emacs and vi insert, Lodge offers Ctrl+X h
      for Atuin's history picker when its Readline accept-line support
      and dispatch keys are available and `ATUIN_NOBIND` is empty or
      unset. Otherwise it offers fzf's history picker if fzf is available
      in the setup. Atuin's Run and Bash's Enter after an fzf selection
      execute the selection at the Bash prompt. Lodge replays fzf's
      requested history deletions in that Bash. It offers Ctrl+X f for fzf's file
      picker. Without either tool it adds no chord. This mode does not
      install fzf's completion integration. On older Bash it adds no
      optional integration.
    - Lodge does not call `bind` until the first prompt. An occupied chord
      or incompatible personal Ctrl+X prefix is left alone, and a second
      source does not rebind the chords. Assigning a scalar to
      `PROMPT_COMMAND` leaves the one-shot in its own array slot; unsetting
      the variable or replacing the whole array before the first prompt
      drops the one-shot and its shortcuts. If Lodge is the only thing
      that initializes Atuin, this also prevents Atuin from recording
      commands in that session. With a personal bash-preexec,
      Atuin can miss the first command. Readline cannot
      distinguish a binding identical to Bash's default; in vi insert,
      Ctrl+X bound to `self-insert` counts as the default, even if the
      person set it explicitly, and the chords may take the prefix.
    - With the choice on, if a personal line below Lodge's block in
      `~/.bashrc` is the first to source `vte.sh`, VTE can stop sending
      window titles and report exit status 0 at the prompt even after a
      failed command. Bash's `$?` and later hooks still see the actual
      status. Move the line above Lodge's block if the system Bash startup
      file does not already load VTE.
    - With the choice on and direnv in the setup, a personal
      `eval "$(direnv hook bash)"` below Lodge's block can run the direnv
      hook twice per prompt. Remove the personal line to use Lodge's hook.
    - `CatalogTools` gives possible chords (`KeysConditional`); `Check`
      gives the optional Lodge chords found in the person's Bash, naming
      their maps. Neither treats Snow's own keys as Lodge's shortcuts.
      See [ADR-0030](../adr/0030-offer-a-choice-to-keep-bash-keys.md) (`TestKeepBashKeysFromTheCommand`,
      `TestCatalogToolsKeepBashKeys`, `TestCatalogToolsKeepPersonalBindingsOnSource`,
      `TestCheckKeepBashKeysAfterPersonalLines`, `TestTerminalKeepBashKeysAfterPersonalStartup`,
      `TestTerminalRunsKeepBashKeysHistoryAtThePrompt`).

## Not covered yet

- The ignored-path check does not follow a tracked symlink put in place of
  a generated source file. A refresh can still write through such a link
  to an ignored file.

- `History` lists the commits in the order that `git log` gives them:
  by the time that each computer wrote. A computer with a wrong clock
  puts its changes in the wrong place. Not checked: a setup repo with
  thousands of commits, and a commit whose subject has a control
  character.
- Rules 70 and 71 were checked with stand-ins for Homebrew and mise that
  remember what they installed. Not checked: the real `brew bundle` and the
  real `mise install` after a real uninstall, and a chezmoi other than
  2.75.1. Observed on 2027-01-01, 1 run: `lodge status` on the owner's home,
  with the real Homebrew 7.0.25 and mise 2026.12.23, listed none of its 24
  tools as not installed.
- `Status` does not say that Homebrew itself is missing: each Homebrew tool
  in the setup is then not installed, and every apply runs the script, which
  skips them.
- mise answers for the request it follows, so a tool that mise's own config
  asks for too counts by that request. The first question to mise in a home
  where mise never ran creates `~/.local/state/mise/`.

- Lodge's own lines know the catalog and the setup. They do not stop a
  tool outside both, a cask, a formula named with another tap, a mise tool
  named by its backend such as `aqua:owner/repo`, or another name that
  Homebrew has for a formula: `brew install nodejs` goes on. Observed on 2026-12-31 with
  Homebrew 7.0.25: `nodejs`, `golang` and `python3` are aliases of `node`,
  `go` and `python@3.15`.
- The lines stop `brew install` and `mise use` only. `brew reinstall`,
  `brew bundle`, `mise install` and `mise unuse -g` go on. After a call of
  the right installer for a tool outside the setup, nothing says `lodge
  add`.
- `mise deactivate` takes the function `mise` away for that shell
  (rule 68 runs mise's own lines), and a later `mise activate` in the
  person's file replaces it. No key of `.lodge.toml` turns the lines off:
  a line `unset -f brew mise` of the person's does.
- Rule 66 reads the flags that `mise use --help` of mise 2026.12.23 lists.
  It does not read `-g` in one word with a flag that takes a value, such
  as `-gj4`, and it stops a dry run of mise (`-n`) like any other call.
- A shell that is open keeps the lists it loaded.

- Lodge does not record which release wrote the files of a setup. Two
  computers with different releases of Lodge each write them their own way
  (rule 61), and `Sync` carries each commit to the other.
- A settings file reaches the tool through a variable that the shell lines
  set. A tool that is started outside an interactive Bash, such as from a
  desktop entry, does not get it.
- Only `starship` has a settings file. The starter is one set: no call
  offers another, and no call adds the starter to a setup that exists.
- Not checked: rule 60 with another release of Starship than 1.28.1.
- No call says that a line of the person's `~/.gitconfig` replaces a
  setting of Lodge's. `Check` compares shells, not Git settings.
- A person turns a whole set on or off. No call chooses single aliases or
  defaults, and the catalog's tools other than `gh` and `git-delta` bring no
  Git settings.
- Lodge does not check Git's version. Read in Git's release notes, not
  checked here: `push.autoSetupRemote` needs Git 2.37 and `zdiff3` needs
  2.35. The tests ran with Git 2.53.0.
- For `gh`, Lodge writes the helper line only. It does not sign in, and it
  does not clear a helper that the system's Git configuration sets before
  it. Not checked: the real `gh` as the helper; the test uses a stand-in.
- Not checked: `git diff` and `git add -p` themselves with the catalog's
  `core.pager` and `interactive.diffFilter` in a test. The test runs the two
  values with the shell. ADR-0014 records a run by hand of both commands on
  a pseudo-terminal.
- A setup that held `gh` or `git-delta` as a tool outside the catalog gets
  the tool's Git settings with the next change that Lodge makes, not
  before. Its `[installer]` key stays
  (`TestAToolThatJoinedTheCatalogKeepsItsSetup`).
- `Check` reads the files of a terminal window's Bash: `/etc/bash.bashrc`
  and `~/.bashrc`. It does not read what a login shell reads, it finds
  `bash` on the `PATH`, and it knows no other shell.
- `Check` does not compare the prompt, variables, shell options or
  completions. It does not say which line of the person's made a
  difference, and it turns nothing of a tool's off.
- `keys` states the `emacs` keymap only. No call tells a person before an
  install that a tool takes a key from another.
- Lodge does not put the terminal's prompt marks (`OSC 133` A and B) back
  after Starship (ADR-0017). Rule 50 requires only as many as a new account
  sends, which is none on Debian forky with `libvte-2.91-common` 0.84.3.
- Not checked: rules 49 and 50 with other releases of the five programs
  than the ones in [ADR-0013](../adr/0013-compare-two-real-shells-to-find-clashes.md),
  with a Bash older than 5.3, and with another terminal script than the one
  of `libvte-2.91-common` 0.84.3.
- `Install` does not take casks, formula names written with a tap, such as
  `owner/tap/name`, or mise backend names, such as `aqua:owner/repo`.
- A tool outside the catalog has no description.
- `Remove` takes the name in the setup. It does not look up an alias:
  after `Install` of `rg`, the tool to remove is `ripgrep`.
- Rule 34 matches a tool by the name its installer knows it by. A tool
  with one name in Homebrew and another in mise is not matched.
- Rule 34 reads `~/.config/mise/config.toml` only: not `config.local.toml`,
  `~/.tool-versions` or another file in `conf.d/`. It does not list a
  formula that Homebrew installed as a dependency, a cask, or a tool that
  mise installed and no config asks for.
- Not observed: the name that `brew list --full-name` prints for a formula
  from a tap. The owner's machine has none.
- `Install` does not look for a copy of the tool that is on this computer.
- `AddTool` keeps one tool for each call.
- Lodge does not remove a second copy, and does not write mise's own
  config.
- `AddFile` keeps one regular file. Not covered: a folder with its files,
  and a link.
- Nothing keeps a file that rule 29 refuses by name, and the setup holds no
  encrypted file.
- The history scan does not check commits already reachable from the
  destination branch's reported tip. `Setup` with `From` does not scan the
  imported history, and Sync does not scan incoming history.
- If someone rewinds or deletes the destination branch between Lodge's
  query and Git's own check when it pushes, a non-forced push can resend
  older commits that were excluded from the scan. Run Sync after a
  planned rewind or deletion has finished.
- A dry run of `AddFile` does not say whether the file's permissions would
  change.
- `RemoveFile` leaves a folder in the repo's working tree that has no file
  left. Git does not track it.
- A dry run does not list the packages that the install script would
  install.
- A deleted file of the person's cannot be saved as a deletion.
- `Sync` works with one remote, `origin`, and one branch. It does not
  create a repo at a Git host, and does not change the address.
- A dry run of `Sync` does not see a clash, or a repo whose branch has
  another history; it checks incoming target paths but does not try to merge.
- `Sync` does not run the install script when it received nothing; `Apply`
  does.
- `Undo` does not reverse a `sync` commit.
- Not checked: `Sync` with a repo on an SSH or HTTPS server. The test of a
  repo-local SSH command uses a stand-in and a local repo.
- Not checked: chezmoi settings other than the six of rule 19, such as
  hooks, `umask`, `scriptEnv`, `interpreters` and `encryption`; and a custom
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
  [ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md),
  [ADR-0008](../adr/0008-refuse-chezmoi-settings-that-make-chezmoi-and-lodge-disagree.md),
  [ADR-0009](../adr/0009-ask-the-installers-about-a-tool-outside-the-catalog.md),
  [ADR-0010](../adr/0010-keep-secrets-out-of-the-setup-repo.md),
  [ADR-0011](../adr/0011-keep-an-installed-tool-with-the-installer-that-holds-it.md),
  [ADR-0012](../adr/0012-sync-through-the-setups-git-repo.md),
  [ADR-0013](../adr/0013-compare-two-real-shells-to-find-clashes.md),
  [ADR-0014](../adr/0014-write-git-settings-from-two-switches-and-the-catalog.md),
  [ADR-0015](../adr/0015-start-from-a-starter-and-ship-a-tools-settings-file.md),
  [ADR-0016](../adr/0016-stop-the-other-installer-in-the-shell.md),
  [ADR-0017](../adr/0017-leave-the-terminals-prompt-marks-as-a-new-account-has-them.md),
  [ADR-0019](../adr/0019-ask-the-installers-whether-they-hold-the-setups-tools.md),
  [ADR-0027](../adr/0027-seed-personal-bash-files-with-the-starter.md),
  [ADR-0028](../adr/0028-ask-before-loading-personal-bash-files.md),
  [ADR-0029](../adr/0029-guide-from-the-setup.md),
  [ADR-0030](../adr/0030-offer-a-choice-to-keep-bash-keys.md)
- The command over these calls: [command spec](lodge-command.md)
- Context: [design overview](../design/overview.md#the-repo), and its
  [changing files safely](../design/overview.md#changing-files-safely)
- Plan: [roadmap, Phase 1](../plans/roadmap.md#phase-1--the-engine-medium)
  and [Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
