# Spec: The lodge command

This contract governs the `lodge` command: its subcommands, flags, exit
status and the JSON documents of `--json`. A person and a script consume it.
Each subcommand is a thin handler over one call of the Go package
`github.com/frostyard/lodge/lodge`
([ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md));
the [setup repo spec](setup-repo.md) says what each call does.

The wording of the text output is not part of the contract. The JSON
documents are. When setup, install or status reports missing mise, it
shows mise's own install command as advice, not as a step Lodge runs
([ADR-0024](../adr/0024-install-mise-separately.md), `TestMiseAdviceAndRetryWithoutChangingPath`).

## Interface

### Subcommands

| Command | Call | What it does |
| --- | --- | --- |
| `lodge setup [repo]` | `Setup` | Starts a new setup, or brings the one at the Git URL or path `repo` to this computer. `--starter` starts it with Lodge's starter tools, Git settings and personal Bash files (rule 17). On a computer that has a setup, applies it again. |
| `lodge catalog` | `CatalogTools` | Lists the catalog's tools by group, and marks the ones that the setup has. Works without a setup. Changes nothing (rule 17). |
| `lodge guide [tool]` | `Guide` | Lists just the setup’s tools and a first thing to try, or more examples for one chosen tool. Reads only (rule 22). |
| `lodge status` | `Status` | Shows the tools in the setup and how this computer differs, a tool that is not installed included (rule 19). Also lists the tools that are here and not in the setup, the second copies of the setup's tools (rule 12), and the changes that are not sent (rule 14). Changes nothing. |
| `lodge install <tool>` | `Install` | Puts a tool in the setup and installs it: a catalog tool, another Homebrew formula by its bare name or a tool from the mise registry. For a tool in the setup, changes its installer or version. |
| `lodge remove <tool or file>` | `Remove`, `RemoveFile` | Takes a tool out of the setup. Prints the command that uninstalls it; does not run it. For a file of the person's, takes it out of the setup and leaves the file (rule 9). |
| `lodge add <tool or file>` | `AddTool`, `AddFile` | Keeps an installed Homebrew formula or a tool requested by mise's own config, with that installer (rule 11). A settings file of the person's goes into the setup; a file that usually holds a secret is refused (rules 9 and 10). |
| `lodge save` | `Save` | Records the edits to the person's own files in the setup repo. |
| `lodge git` | `Git`, `SetGit` | Without one of its four flags, shows the Git settings of the setup: the name, the email address, the two sets with each setting, and what the setup's tools add. Changes nothing. With `--name`, `--email`, `--aliases` or `--defaults`, changes those settings as one change (rule 16). |
| `lodge shell` | `KeepBashKeys`, `SetKeepBashKeys` | Shows the saved choice, or with `--keep-bash-keys on\|off`, changes it for new Bash sessions (setup repo rule 77). |
| `lodge undo` | `Undo` | Reverses the newest change only if it installed, kept or removed a tool, kept or forgot a file, changed the Git settings or the Bash key choice, or was itself an undo ([setup repo spec](setup-repo.md#rules), rule 9). |
| `lodge history` | `History` | Lists the changes of the setup, the newest first, and says whether `lodge undo` reverses the newest. Changes nothing (rule 20). |
| `lodge apply [--bash-additions]` | `Apply` or `BashAdditions`, `AddBashAdditions` | Writes the setup's files to this computer and runs the install script, also for a tool of the setup that is not installed (rule 19). First writes Lodge's own files in the setup repo again, as one change, when another release of Lodge wrote them differently (rule 17). With `--bash-additions`, offers the Bash files and startup lines instead (rule 21). |
| `lodge sync` | `Sync` | Brings the changes that the setup's Git repo holds to this computer, applies them, and sends this computer's changes. `--to` names that repo for a setup that has none (rule 13). |
| `lodge check` | `Check` | Starts Bash with only the lines of the setup's tools, and with the person's startup files, and lists what the person's shell has another way. Also lists catalog keys or the observed Keep Bash keys shortcuts. Changes nothing (rule 15). |

### Flags

| Flag | On | Meaning |
| --- | --- | --- |
| `--tools a,b` | `setup` | The tools of a new setup: names as for `install`. With `--starter`, tools on top of the starter's |
| `--starter` | `setup` | Start a new setup with the starter tools of the catalog, both Git sets on and places for personal Bash lines (rule 17) |
| `--keep-bash-keys` | `setup` | Start a setup with Keep Bash keys. The default is off. On a computer with a setup the flag must match the saved choice. |
| `--keep-bash-keys on\|off` | `shell` | Change Keep Bash keys for new Bash sessions. The chords need Bash 5.2 or newer. With the choice on, Lodge does not load fzf completion. |
| `--bash-additions` | `apply` | Review optional Bash startup lines instead of applying the setup (rule 21) |
| `--replace` | `setup` | Write over files that are in the way, after a copy of each has been kept; not folders |
| `--with brew\|mise` | `install`, `add` | The installer; Lodge records it when it differs from the catalog's. For `add` of a tool: the installer whose copy to keep, which must hold the tool |
| `--version <v>` | `install` | The version that mise installs |
| `--name <name>` | `git` | The name that Git puts on the person's commits. An empty value clears it |
| `--email <address>` | `git` | The email address for the same. An empty value clears it |
| `--aliases on\|off` | `git` | Turns the set of 16 Git aliases on or off |
| `--defaults on\|off` | `git` | Turns the set of 7 Git defaults on or off |
| `--limit <n>` | `history` | How many changes to list: 20 without the flag, and 0 for all |
| `--to <address>` | `sync` | The Git repo that keeps the setup, for a setup that syncs with none yet: a URL, an address such as `git@example.org:you/dotfiles.git`, or the path of a repo on this computer. A relative path is read from the working directory |
| `--no-scan` | `add`, `save`, `setup`, `sync` | Do not scan for secrets; for `sync`, this skips both files and outgoing history (rules 10 and 13) |
| `--dry-run`, `-n` | every command | Check and report; change nothing (rule 2) |
| `--json` | every command | Print one JSON document on standard output (rule 4) |
| `--silent`, `-s` | every command | Keep the install script's output off standard error |
| `--verbose`, `-v` | every command | Accepted; changes nothing yet |

[clix](https://github.com/frostyard/clix) registers the last four on every
command.

### Streams and exit status

| Stream | Holds |
| --- | --- |
| Standard output | The result: text, or one JSON document with `--json` |
| Standard error | What the install script prints while it runs, and the error of a failed command |

The exit status is 0 for success, and for a command that had nothing to
change. It is 1 for a failure, including a path-type refusal from
`lodge status` (rule 6). When `status` succeeds, `clean` in its document
says whether this computer matches the setup. `lodge check` exits 0 when
it compares shells, whether or not it finds a difference.

### The result document

`setup`, `install`, `remove`, `add`, `save`, `undo`, `apply` and `sync`
print this document with `--json`, and so does `git` with a flag that names
a setting. A key with no value is left out, except `dry_run`.

The `apply --json` result has no field for inactive startup entries. Use
[`status --json`](#the-status-document) to see them in `not_loaded`.

| Key | Type | Holds |
| --- | --- | --- |
| `dry_run` | boolean | `true` when the command only checked and reported |
| `nothing_to_change` | string | Why the command changed nothing; no other key but `dry_run` is set then |
| `created` | boolean | `true` when `setup` started a new setup |
| `tools` | array of objects | The tools of the new setup that `setup` started, or would start in a dry run, each as in `tool` below |
| `commit` | string | The full hash of the commit in the setup repo |
| `subject` | string | The commit's first line, or the one a dry run would make |
| `tool` | object | The tool that `install`, `add` or `remove` changed: `name`, `package`, `installer`, `about` for a catalog tool, and `version` for a tool from mise. `name` is the name in the setup, which is not the name asked for when that was a Homebrew alias |
| `copies` | array of objects | After `add` of a tool: each copy of it that the setup does not install. `tool` is the name in the setup, `installer` is who holds the copy, `name` is the name that installer knows it by, and `version` is what mise's own config asks for |
| `file` | object | The file that `add` or `remove` changed in the setup: `path`, relative to the home directory, and its `permissions_before` and `permissions_after` on this computer, each as four octal digits such as `"0644"` |
| `saved` | array of strings | The files whose edits `save` recorded |
| `would` | array of strings | What a dry run found the command would write: paths relative to the home directory, and `install script` |
| `backups` | array of objects | Each copy that Lodge kept: `path` (relative to the home directory) and `copy` (absolute). A backed-up file link has the same target as the original (setup repo spec, rule 5) |
| `unsaved` | array of strings | The person's files that the command left alone because they have edits |
| `missing` | array of strings | The person's files that are gone from this computer and were not brought back |
| `script_output` | string | What the install script printed, on both streams |
| `not_installed` | array of objects | The tools of the setup that their installer still does not hold after the install script ran for them, each as in `tool` above (rule 19) |
| `mise_install_advice` | string | Advice when the setup needs mise but Lodge cannot find it, including in setup and install previews |
| `sync` | object | After `sync`: `remote` (the address) and `branch`; `first`, `true` when that repo had no branches; `restored`, present and true when it had no branches but this computer still had a tracking ref for its branch; `combined`, `true` when Lodge put the changes of both sides together; `behind`, `true` in a dry run when that repo holds changes that this computer does not have; and `received` and `sent`, the changes that came and went, oldest first, each an object with `commit` and `subject`. Both lists are present, and `[]` when empty. In a dry run `sent` is what the command would send |
| `keep_bash_keys` | boolean | After `shell` with a change: the saved or proposed choice. A plain `shell --json` prints this key alone. |
| `git` | object | After `git` with a change: the Git settings as the setup then holds them, or would hold them in a dry run, as [the Git document](#the-git-document) |

```json
{
  "dry_run": false,
  "commit": "36be36a0c0f4e0f0a2b1b8c5b7f0e4f3f5a9d111",
  "subject": "Install bat",
  "tool": {
    "name": "bat",
    "about": "Show a file with colours and line numbers",
    "package": "bat",
    "installer": "brew"
  }
}
```

### The status document

`lodge status --json` prints this document. Every list is present, and is
`[]` when it has no entry.

| Key | Type | Holds |
| --- | --- | --- |
| `clean` | boolean | `true` when every list below except `tools`, `files`, `not_in_setup`, `copies` and `unsent` is empty |
| `not_installed` | array of objects | Each tool of the setup that its installer does not hold on this computer, as in `tool` above (rule 19) |
| `mise_install_advice` | string | Advice when the setup needs mise but Lodge cannot find it; omitted otherwise |
| `outdated` | array of strings | Lodge's files in the setup repo that this Lodge writes differently from the same choices, as paths in the repo (rule 17) |
| `source` | string | The setup repo's directory |
| `tools` | array of objects | Each tool, as in `tool` above |
| `files` | array of strings | The person's own files in the setup, relative to the home directory |
| `unsaved`, `missing`, `edited`, `existing`, `pending`, `not_loaded`, `uncommitted` | arrays of strings | The `Status` fields of the same names in the [setup repo spec](setup-repo.md#the-calls) |
| `not_in_setup` | array of objects | Each tool that an installer holds on this computer and that the setup does not have: `name`, `installer`, `version` when mise's own config asks for one version, and `keepable`, which is `false` for a name that `add` does not take |
| `copies` | array of objects | Each copy of a tool of the setup that the setup does not install, as in `copies` above |
| `remote` | string | The configured push address of `origin`; `""` when the setup has no remote |
| `unsent` | array of objects | Each change here that the repo at `remote` did not have at the last sync, oldest first: `commit` and `subject` |

### The check document

`lodge check --json` prints this document. Every list is present, and is
`[]` when it has no entry.

| Key | Type | Holds |
| --- | --- | --- |
| `dry_run` | boolean | `true` when the run was a dry run |
| `compared` | boolean | `true` when Lodge started the two shells and compared them: not in a dry run, and not with `not_loaded` |
| `clean` | boolean | `true` when `not_loaded` is `false` and `inactive`, `dropped`, `clashes` and `lost_hooks` are empty. Read it with `compared` |
| `tools` | array of strings | The parts of Lodge's shell lines in the order they load: `mise`, then each tool with shell lines (or `bash-keys` for the optional fzf and Atuin steps), then `lodge`, Lodge's own lines for `brew` and `mise` (rule 18). `inactive`, `dropped`, and `tool` in `clashes` and `lost_hooks`, name a part the same way |
| `keys` | array of objects | Each key that the catalog states for those tools: `key`, the `tool` that has it, and `also`, the other tools that bind it. With Keep Bash keys, lists the observed Lodge shortcuts with `keymaps` instead. |
| `keep_bash_keys` | boolean | Present and `true` with Keep Bash keys. |
| `not_loaded` | boolean | `true` when `~/.bashrc` does not hold Lodge's line |
| `inactive` | array of strings | The tools whose lines add nothing to a new shell |
| `dropped` | array of strings | The tools of which the person's shell has nothing |
| `clashes` | array of objects | Each thing that the person's shell has another way: `tool`, `kind` (`alias`, `function` or `key`), `name`, `key` and `keymap` (both `""` unless the kind is `key`), `lodge`, `yours_kind` and `yours` (both `""` when the shell has nothing), as in `ShellReport.Clashes` of the [setup repo spec](setup-repo.md#the-calls) |
| `lost_hooks` | array of objects | Each prompt command of a tool that the person's shell does not run: `tool`, `variable` and `command` |

### The guide document

`lodge guide --json` and `lodge guide <tool> --json` print:

| Key | Type | Holds |
| --- | --- | --- |
| `dry_run` | boolean | `true` with `--dry-run`; the guide reads only either way |
| `detail` | boolean | `true` when one tool was named |
| `tools` | array of objects | In setup order, or a single row when one tool was named. Empty when the setup has no tools |

Each row has `name`. A catalog tool has `summary` and, when its executable
cannot be found, `not_found: true`. A row with examples has `try`, an array
of `{ "input", "does" }` objects: one example in the list, or two to five
and a `when` when a tool is named. Absent fields are omitted. A tool outside
of the catalog has just `name`.

### The Git document

`lodge git --json` without `--name`, `--email`, `--aliases` and `--defaults`
prints this document. Every key is present, and a list is `[]` when it has
no entry.

| Key | Type | Holds |
| --- | --- | --- |
| `name`, `email` | string | The person's name and email address for Git; `""` when not set |
| `aliases`, `defaults` | object | For each set: `on`, and `settings`, each setting of the set in the set's order as an object with `key` (such as `alias.st`) and `value`. The settings are listed whether the set is on or off |
| `tools` | array of objects | Each tool of the setup that brings Git settings, by name: `tool`, and `settings` as above |

```json
{
  "name": "Your Name",
  "email": "you@example.com",
  "aliases": {
    "on": true,
    "settings": [{ "key": "alias.s", "value": "status -s" }]
  },
  "defaults": {
    "on": false,
    "settings": [{ "key": "init.defaultBranch", "value": "main" }]
  },
  "tools": [
    {
      "tool": "git-delta",
      "settings": [{ "key": "delta.navigate", "value": "true" }]
    }
  ]
}
```

The example shows one setting of each list.

### The catalog document

`lodge catalog --json` prints this document. Every group is present, in the
catalog's order, and every list is present and `[]` when it has no entry.

| Key | Type | Holds |
| --- | --- | --- |
| `has_setup` | boolean | `true` when this computer has a setup |
| `groups` | array of objects | Each group: `id` (`shell`, `files`, `git`, `system` or `languages`), `title`, and `tools`, by name |

Each tool is an object:

| Key | Type | Holds |
| --- | --- | --- |
| `name`, `about` | string | The tool's name and description |
| `installer` | string | `brew` or `mise`: the setup's choice for a tool that the setup has, else the catalog's |
| `starter` | boolean | `true` for a tool that `setup --starter` puts in a new setup |
| `in_setup` | boolean | `true` for a tool that the setup on this computer has |
| `keys` | array of strings | The keys that the tool binds in Bash, such as `Ctrl+R`, or the choices it can offer when `keys_conditional` is present |
| `keys_conditional` | boolean | Present and `true` for fzf and Atuin with Keep Bash keys; the listed chords depend on available tools and free keys |
| `shell`, `git` | boolean | Whether the tool brings lines for the shell, and Git settings |
| `settings` | string | The settings file that comes with the tool, relative to the home directory; left out for a tool without one |

```json
{
  "has_setup": true,
  "groups": [
    {
      "id": "shell",
      "title": "Shell",
      "tools": [
        {
          "name": "starship",
          "about": "A prompt that shows Git, languages and errors",
          "installer": "brew",
          "starter": true,
          "in_setup": true,
          "keys": [],
          "shell": true,
          "git": false,
          "settings": ".config/lodge/starship.toml"
        }
      ]
    }
  ]
}
```

The example shows one group and one tool.

### The history document

`lodge history --json` prints this document. `changes` is present, and is
`[]` when it has no entry.

| Key | Type | Holds |
| --- | --- | --- |
| `changes` | array of objects | The changes, the newest first: `commit` (the full name), `subject`, `when` (the time in UTC, as RFC 3339 writes it) and `by_lodge` (`false` for a commit that Lodge did not make) |
| `more` | boolean | `true` when the setup has older changes than `changes` lists |
| `can_undo` | boolean | `true` when `lodge undo` reverses the newest change |
| `cannot_undo` | string | Why it does not; `""` when `can_undo` is `true` |

```json
{
  "changes": [
    {
      "commit": "89abcdef0123456789abcdef0123456789abcdef",
      "subject": "Install fzf",
      "when": "2027-01-01T09:30:00Z",
      "by_lodge": true
    }
  ],
  "more": true,
  "can_undo": true,
  "cannot_undo": ""
}
```

### The error document

A command that fails with `--json` prints this document on standard output
and reports the error on standard error. When Sync offers a recovery recipe
(rule 13), `--json` includes the recipe only in the document.

| Key | Type | Holds |
| --- | --- | --- |
| `error` | boolean | `true` |
| `message`, `details` | string | The error, with the next step on a line of its own when Lodge knows one |

## Rules

Each rule names the test that checks it. The tests in `tests/e2e` build the
real binary and run it in a temporary home directory, with the pinned
chezmoi and with stand-ins for Homebrew and mise. Rule 15 also names two
tests in `cmd/lodge`, which write the text and the advice from a report
that no single shell gives, and rule 16 names four there, which write the
text and the document from settings that no single setup holds. Rule 17
names five there, for the same reason, and rules 18 and 20 name one each.

1. **The commands work in the order a person uses them.** Setup, install,
   save, remove, undo and apply each print what they did, and `status` ends
   clean (`TestAPersonSetsUpInstallsSavesAndUndoes`). If `setup` is killed
   before it puts the new repo in place, the same command can be run again
   ([setup repo spec](setup-repo.md#rules), rule 1;
   `TestSetupRetriesAfterBeingKilled`, `TestSetupRetriesAfterCloneIsKilled`).
   If it is killed during installation, repeating `setup --tools` or
   `setup --starter` applies the setup it already saved, as long as the
   requested choices match (setup repo spec, rule 21). A request for
   different tools or another repo is still refused with advice, and a
   matching dry run reports without applying
   (`TestSetupRetriesAfterInstallIsKilled`).
2. **`--dry-run` changes nothing.** With it, every command leaves the home
   directory, the setup repo and the installers' record as they were, makes
   no commit and prints what it would do
   (`TestDryRunFlagChangesNothing`). A command that changes something is
   added to that test and to `TestCommandsAreTheOnesTheTestsKnow` in
   `cmd/lodge`.
3. **The install script's output is live.** It goes to standard error while
   the script runs, and `--silent` keeps it off
   (`TestSilentKeepsTheInstallersOutputOffTheTerminal`).
4. **`--json` prints one document on standard output**, for a result, for a
   command with nothing to change and for an error
   (`TestJSONOutputIsOneDocument`, `TestDryRunFlagChangesNothing`).
5. **A command that had nothing to change succeeds.** `install` of a tool
   that the setup holds the same way, and `save` with no edit, exit 0
   (`TestAPersonSetsUpInstallsSavesAndUndoes`).
6. **An error says the next step** where Lodge knows it: for no setup, for
   files in the way, for an install that failed after the change was saved,
   for a chezmoi setting that does not fit, for a tool that nobody has, for
   a computer without chezmoi, for a file that holds a secret, for an
   unusable `~/.bashrc` or `~/.gitconfig` when starting a setup (also in a
   dry run), and for a tool that is not on this computer
   (`TestAPersonSetsUpInstallsSavesAndUndoes`,
   `TestAFileInTheWaySaysWhatToDo`, `TestAFailedInstallSaysHowToFinish`,
   `TestAChezmoiSettingThatDoesNotFitStopsEveryCommand`,
   `TestAToolOutsideTheCatalog`,
   `TestWithoutChezmoiLodgeSaysWhatToInstall`,
   `TestAPersonKeepsAFileOfTheirs`, `TestASecretStaysOutOfTheSetup`,
   `TestAPersonKeepsAToolThatIsAlreadyHere`,
   `TestSetupReportsAnUnusableEntryInARealAndDryRun`).
   A path of the wrong type is named in the error, including in `status`
   and dry runs. `setup --replace` cannot remove a blocking folder. If a
   folder blocks `setup <repo>`, the error says whether the repo is here
   and to retry with the same address after moving the path
   (`TestReportsAFolderInTheWayAndResendsAMissingBranch`,
   `TestSetupDoesNotPublishAStagedRepoWithAFolderInTheWay`).
7. **No test works on the real home directory.** Every run of the binary in
   `tests/e2e` sets `HOME` to a temporary directory.
8. **`install` and `setup --tools` accept bare Homebrew formula names and
   names from the mise registry.** The text says which name Lodge kept when
   Homebrew knows the tool by another, and a dry run asks the installers
   and changes nothing
   (`TestAToolOutsideTheCatalog`).
9. **`add` and `remove` take a tool or a file of the person's.** Each takes
   its argument as a file when it has a `/` or starts with `.` or `~`, and
   as a tool otherwise. A path is relative to the working directory, and
   `~` is the home directory. A file in the working directory is `./name`:
   for a bare name that is a file there and no tool here, `add` says so.
   `add` refuses `--with` for a file. The text of `add` says when the
   file's permissions changed, `status` lists the person's files, and `undo`
   reverses both commands (`TestAPersonKeepsAFileOfTheirs`).
10. **A secret stays out of the setup repo**
    ([ADR-0010](../adr/0010-keep-secrets-out-of-the-setup-repo.md)).
    `setup`, `save` and `add` fail for a file in which the scan finds a
    secret. The error names the file, the line and the kind of secret, and
    does not print the secret. It says that `--no-scan` runs the command
    without the scan. `--no-scan` does not let `add` take a file that it
    refuses by name (`TestASecretStaysOutOfTheSetup`,
    `TestAPersonKeepsAFileOfTheirs`).
11. **`add` keeps a tool that is on this computer**
    ([ADR-0011](../adr/0011-keep-an-installed-tool-with-the-installer-that-holds-it.md)).
    The text names the installer that keeps the tool and, for mise, the
    version. It names each copy that the setup does not install, and what
    removes it: `brew uninstall`, or deleting the tool's line in
    `~/.config/mise/config.toml`. `--with` chooses the installer when both
    hold the tool. For a tool that no installer holds, the error names
    `lodge install`. For a formula name written with a tap or a tool name
    written with a mise backend, the error says that Lodge does not take
    names written that way
    (`TestAPersonKeepsAToolThatIsAlreadyHere`,
    `TestDryRunFlagChangesNothing`).
12. **`status` lists what is here and not in the setup**, also when this
    computer matches the setup: the tools by installer, then the names that
    Lodge does not take yet, and the second copies of the setup's tools.
    None of them changes `clean` or the exit status
    (`TestAPersonKeepsAToolThatIsAlreadyHere`).
13. **`sync` brings and sends the changes of the setup's Git repo**
    ([ADR-0012](../adr/0012-sync-through-the-setups-git-repo.md)).
    - The text lists the changes that came and the changes that went, says
      when Lodge put the changes of both sides together, and says after the
      first sync that anyone who can read the repo can read the files.
    - `setup REPO` can bring a setup that `sync --to REPO` sent to an
      empty bare repo whose default branch still does not exist
      ([setup repo spec](setup-repo.md#rules), rules 1 and 37).
    - `--to` with a relative path names a repo from the working directory.
      A second address is refused.
    - When the remote has no branches, Sync sends the whole setup, even
      if the branch was there before. A dry run reports that resend but
      sends nothing. It adds no remote and checks incoming target paths in
      a temporary checkout, not the setup repo
      ([ADR-0023](../adr/0023-check-folder-types-before-applying-a-setup.md);
      `TestReportsAFolderInTheWayAndResendsAMissingBranch`).
    - A secret found by scanning files in outgoing commits stops the push and
      names the file in the setup repo ([ADR-0025](../adr/0025-scan-unsent-setup-history.md)).
      The command can show a Bash recipe only for an empty destination or
      when the local branch contains the destination's tip. In text mode,
      the recipe goes to standard error without error formatting. It enters
      the setup repo and keeps
      the current tree in a new commit, even without a Git identity, without
      changing Git config. It updates the setup branch and creates the
      backup branch in one Git transaction. The local backup still holds the
      secret; keep it local and delete it when done. If the local branch
      does not contain the destination's tip, integrate the destination's
      changes without pushing and clean the affected local commits before
      syncing again
      (`TestSyncPrintsACleanHistoryRecipeOnlyWhenItKeepsTheRemoteChanges`).
    - `undo` refuses the change that put two computers together.
    - Each of these errors says the next step: a setup that syncs with no
      repo, an edit that is not saved, a choice that both computers made in
      two ways, the same lines of a file that both changed, a secret in a
      file, a file in the way after the changes came, and a repo that does
      not take the changes. A sync that stopped at a clash or at an edit
      leaves the home directory and the files of the setup repo as they
      were
      (`TestAPersonSyncsTwoComputers`, `TestDryRunFlagChangesNothing`).
14. **`status` lists the changes that are not sent**, with the address of
    the push destination, and no longer lists them after a sync. It uses
    the local tracking ref without querying the destination. They do not
    change `clean` or the exit status (`TestAPersonSyncsTwoComputers`).
15. **`check` shows where the person's shell differs from the tools' lines**
    ([ADR-0013](../adr/0013-compare-two-real-shells-to-find-clashes.md)).
    - The text names each thing with what the person's shell has in its
      place, each prompt command that does not run, each tool of which the
      shell has nothing, and each tool whose lines add nothing. A key has
      the name a person reads, with its keymap unless that is Bash's
      default.
    - With the default choice, the text lists the catalog keys, says which
      tool has a key that two bind, and marks a key that the person's shell
      has another way. With Keep Bash keys it lists the Lodge shortcuts
      observed in the person's shell and their keymaps.
    - A difference is not a failure: the exit status is 0.
    - `--dry-run` starts no shell, and says so.
    - For a `~/.bashrc` without Lodge's line, the text shows the line to
      put back.
    - Each of these errors says the next step: no setup, a shell that ends
      before its startup files are through, a shell that takes longer than
      the limit, and shell lines on this computer that are not the setup's.

    (`TestAPersonChecksTheirShell`, `TestCheckTextNamesEachKindOfFinding`,
    `TestCheckErrorsSayWhatToDo`).
16. **`git` shows and changes the Git settings of the setup**
    ([ADR-0014](../adr/0014-write-git-settings-from-two-switches-and-the-catalog.md)).
    - Without one of its four flags, it lists the name, the email address,
      whether each set is on, each setting of both sets, and the settings
      that the setup's tools add. It says that a line of the person's own in
      `~/.gitconfig` wins. It changes nothing.
    - `--aliases` and `--defaults` take `on` or `off`. Another word, or no
      word, is an error that names the flag and the two words, and changes
      nothing. The command takes no argument.
    - A change prints what the setup then holds, the change in the setup
      repo, and that `lodge undo` takes it back. The real Git then reads the
      new values, and `status` is clean.
    - The values that the setup holds already are nothing to change
      (rule 5). An empty `--name` or `--email` clears the value.
    - With `--json`, a change prints the result document with `git`, and
      the command without those flags prints the Git document.
    - Without a setup, it says the next step (rule 6). A chezmoi setting
      that does not fit stops it, with or without a flag.
    - `--dry-run` changes nothing, and says what the setup would hold
      (rule 2).

    (`TestAPersonSetsUpGit`, `TestDryRunFlagChangesNothing`,
    `TestAChezmoiSettingThatDoesNotFitStopsEveryCommand`,
    `TestGitTextShowsEachSetOnAndOff`,
    `TestGitHeadlineSaysWhatTheSetupHolds`, `TestOnOrOffTakesTwoWords`,
    `TestGitDocumentHasEveryList`).

17. **A person can start from the starter, see the catalog, and get this
    Lodge's files**
    ([ADR-0015](../adr/0015-start-from-a-starter-and-ship-a-tools-settings-file.md)).
    - `setup --starter` starts a setup with the catalog's starter tools and
      both Git sets on, and names the tools it has. `--tools` adds to them.
      It seeds personal Bash files as in the [setup repo spec](setup-repo.md#rules),
      rule 58 ([ADR-0027](../adr/0027-seed-personal-bash-files-with-the-starter.md)).
      `--dry-run` names the tools it would have, and changes nothing
      (rule 2). With a repo it is an error that changes nothing. On a
      computer that has a setup, the choices must match (rule 1).
    - A new setup of `setup` or `setup --tools` names its tools in the same
      way. The result document has them in `tools`.
    - `catalog` lists every catalog tool under its group's title, with a
      `*` before each tool of the setup, and says for a tool that it is a
      starter tool, that mise installs it, which keys it binds, that it
      brings Git settings, and that it brings a settings file. A group
      without a tool has no title. It takes no argument and changes
      nothing.
    - Without a setup, `catalog` still lists the catalog, and says how to
      start: with the starter, or with tools that the person names. With a
      setup it names `lodge install` and `lodge remove`.
    - With `--json`, `catalog` prints the catalog document. A chezmoi
      setting that does not fit stops it.
    - `status` lists paths that differ from what Lodge generates, says
      that `lodge apply` checks them before writing the files again, and
      is not clean. The status document has them in `outdated`.
    - A successful `apply` updates outdated files from another release in
      one change and names it. Both `apply` and `apply --dry-run` stop if an
      ignored personal path is in the way or Git would leave out a source
      file the refresh needs to write ([setup repo spec](setup-repo.md#rules),
      rule 73).

    (`TestAPersonStartsWithTheStarter`,
    `TestFilesOfAnotherReleaseAreWrittenAgain`,
    `TestDryRunFlagChangesNothing`,
    `TestAChezmoiSettingThatDoesNotFitStopsEveryCommand`,
    `TestCatalogTextListsEachGroupAndMarksTheSetup`,
    `TestCatalogTextSaysHowToStartWithoutASetup`,
    `TestCatalogDocumentHasEveryGroupAndList`,
    `TestANewSetupNamesItsTools`, `TestStatusNamesTheFilesOfAnotherRelease`).
18. **In a person's terminal, `brew install` and `mise use -g` stop for a
    tool that Lodge installs with the other installer, and `check` counts
    the lines that do it**
    ([ADR-0016](../adr/0016-stop-the-other-installer-in-the-shell.md)).
    The lines are part of `~/.config/lodge/shell.bash`, not of the `lodge`
    program; the [setup repo spec](setup-repo.md#rules), rules 63 to 68,
    has what they stop and what they print.
    - After `lodge setup`, a new terminal has them. `lodge install` of a
      tool, also one outside the catalog, and `lodge remove` change what
      the next terminal stops.
    - The text of `check` names the part as Lodge's: "Lodge's function",
      "where Lodge set up a function", and "Lodge's own lines for `brew`
      and `mise`" in the sentences about a part of which the shell has
      nothing or whose lines add nothing. The sentence that names the
      tools with shell lines leaves the part out.
    - A report that found nothing says that the shell has Lodge's `brew`
      and `mise`. A setup whose tools have no shell lines gets "No tool of
      your setup adds lines to your shell." before it.
    - A dry run says that Lodge's own lines are part of the comparison.
    - The check document names the part `lodge`.

    (`TestBrewAndMiseSayWhichInstallerHoldsATool`,
    `TestAPersonChecksTheirShell`, `TestCheckTextNamesLodgesOwnLines`).
19. **`status` lists a tool of the setup that is not installed, and
    `apply` installs it again**
    ([ADR-0019](../adr/0019-ask-the-installers-whether-they-hold-the-setups-tools.md);
    [setup repo spec](setup-repo.md#rules), rules 70 and 71).
    - `status` prints "These tools of your setup are not installed on this
      computer:", then each tool on a line with its installer, as
      `bat (Homebrew)`, and with the version for a tool from mise, as
      `node lts (mise)`. If mise is missing and the setup needs it, the
      section gives installation advice followed by "Then run `lodge apply`."
      Otherwise it prints "`lodge apply` installs it." or "installs them.".
      It does not print that the computer matches, and the status document
      has the tools in `not_installed` and `clean` as `false`. The exit
      status stays 0.
    - `apply --dry-run` says that the install script would run.
    - `apply` runs the script. If the tools are installed and there are no
      other differences left, it prints that the computer is in line.
    - When a tool is still not installed afterwards, `apply` and every
      other command that applies print "Still not installed:" with the
      tools, say that the script's output has the reason and that
      `lodge apply` tries again, and exit 0. `apply` then says that the
      computer still differs from the setup. The result document has the
      tools in `not_installed`.

    (`TestAPersonUninstallsAToolOfTheirSetup`).
20. **`history` lists the changes of the setup**
    ([setup repo spec](setup-repo.md#rules), rule 72).
    - It prints one line for each change, the newest first: the time in
      this computer's zone, the commit's short name and the subject. A
      commit that Lodge did not make has "(not made by Lodge)".
    - It lists 20 changes; `--limit` takes another number, and 0 lists
      all. With older changes than it lists, it names `--limit 0`.
    - Its last line says that `lodge undo` reverses the newest change, or
      why it does not: the reason is the one that `lodge undo` prints.
    - It changes nothing, and needs a setup.

    (`TestHistoryListsTheChangesAndSaysWhatUndoDoes` in `tests/e2e` and
    in `cmd/lodge`, `TestHistoryDocumentHasTheContractsKeys`).

21. **`apply --bash-additions` is separate from applying a setup**
    ([ADR-0028](../adr/0028-ask-before-loading-personal-bash-files.md),
    [setup repo spec](setup-repo.md#rules), rule 75). It needs an existing
    setup. At an interactive terminal it shows the lines and asks; only
    `y` or `yes` creates the files and appends the lines. A decline writes
    nothing. Non-terminal input, `--json` and `--silent` do not offer the
    choice. With `--dry-run`, Lodge checks without asking and reports the
    paths it would write or the refusal
    (`TestBashAdditionsAskOnlyAtATerminalAndWriteOnlyOnYes`,
    `TestDryRunFlagChangesNothing`).

22. **`guide` describes the setup’s tools without running them**
    ([ADR-0029](../adr/0029-guide-from-the-setup.md),
    [design](../design/overview.md#the-catalog)). Name a chosen tool as it
    appears in the setup or by its catalog guide’s executable name, such
    as `rg` for `ripgrep`. An exact setup name wins. Without a name the
    guide lists all chosen tools. A known tool that cannot be found on the
    path gets no example.
    The guide does not give examples that depend on the caller's shell
    keys or functions. It does not start a shell or ask an installer
    (`TestGuideReadsOnlyTheChosenTools`).

## Not covered yet

- No command adds the starter's tools as a set to a setup that exists, and
  `catalog` takes no group or tool to show.
- `catalog` lists the catalog only: not the other tools that Homebrew or
  mise has, and not a tool of the setup that is outside the catalog.
- `apply` does not ask before it writes Lodge's files again, and `undo`
  does not take that change back.
- No command shows or changes what `brew install` and `mise use -g` stop:
  the lists follow from the setup and the catalog, and the person's own
  line after Lodge's turns the two functions off (rule 18).
- `check` reads Bash only, and the files of a terminal window's Bash: not
  what a login shell reads. It does not say which line of the person's made
  a difference, and does not turn a tool's alias, function or key off.
- `install` does not say when a tool takes a key that another tool of the
  setup binds. `check` lists it afterwards.
- `git` turns a whole set on or off: it takes no single alias or default.
  It does not say when a line of the person's `~/.gitconfig` replaces a
  setting of Lodge's. Its text names the keys that a tool adds, not their
  values; the Git document has both.
- `sync` works with one repo and one branch. It does not create a repo at a
  Git host, does not change the address, and does not show a clash in a dry
  run.
- Not checked: `sync` with a repo over SSH or HTTPS, and what Git prints
  when it needs a password that nothing supplies.
- `add` takes one tool or one file for each run: not a folder, and not a
  link.
- `install` does not say when the other installer holds the tool already.
  `status` lists the second copy afterwards.
- `add` and `status` print what removes a second copy; they do not run it.
- `status` does not say that Homebrew itself is missing from the `PATH`:
  it lists each Homebrew tool in the setup as not installed, and `apply`
  prints what the install script says about it.
- A tool outside the catalog comes without a description and without
  settings. `install` does not take casks, formula names written with a tap
  (such as `owner/tap/name`), or mise backend names.
- `remove` takes the name in the setup, not a Homebrew alias of it.
- A dry run of `setup <repo>` checks for folders in the way using a
  temporary checkout. It does not list the files an import would write.
- `remove` does not offer to uninstall; it prints the command.
- Shell completion and a manual page: the release tooling adds them.

## References

- Bash key choice: [ADR-0030](../adr/0030-offer-a-choice-to-keep-bash-keys.md)

- Rationale: [ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md),
  [ADR-0005](../adr/0005-install-with-homebrew-first-and-mise-for-languages.md),
  [ADR-0008](../adr/0008-refuse-chezmoi-settings-that-make-chezmoi-and-lodge-disagree.md),
  [ADR-0009](../adr/0009-ask-the-installers-about-a-tool-outside-the-catalog.md),
  [ADR-0010](../adr/0010-keep-secrets-out-of-the-setup-repo.md),
  [ADR-0011](../adr/0011-keep-an-installed-tool-with-the-installer-that-holds-it.md),
  [ADR-0012](../adr/0012-sync-through-the-setups-git-repo.md),
  [ADR-0013](../adr/0013-compare-two-real-shells-to-find-clashes.md),
  [ADR-0014](../adr/0014-write-git-settings-from-two-switches-and-the-catalog.md),
  [ADR-0015](../adr/0015-start-from-a-starter-and-ship-a-tools-settings-file.md),
  [ADR-0016](../adr/0016-stop-the-other-installer-in-the-shell.md),
  [ADR-0019](../adr/0019-ask-the-installers-whether-they-hold-the-setups-tools.md)
- Contract of the calls: [setup repo spec](setup-repo.md)
- Context: [design overview](../design/overview.md#commands)
- Plan: [roadmap, Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
