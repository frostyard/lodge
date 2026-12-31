# Spec: The lodge command

This contract governs the `lodge` command: its subcommands, flags, exit
status and the JSON documents of `--json`. A person and a script consume it.
Each subcommand is a thin handler over one call of the Go package
`github.com/frostyard/lodge/lodge`
([ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md));
the [setup repo spec](setup-repo.md) says what each call does.

The wording of the text output is not part of the contract. The JSON
documents are.

## Interface

### Subcommands

| Command | Call | What it does |
| --- | --- | --- |
| `lodge setup [repo]` | `Setup` | Starts a new setup, or brings the one at the Git URL or path `repo` to this computer. On a computer that has a setup, applies it again. |
| `lodge status` | `Status` | Shows the tools in the setup and how this computer differs. Changes nothing. |
| `lodge install <tool>` | `Install` | Puts a tool in the setup and installs it: a catalog tool, or any tool that Homebrew or mise has. For a tool in the setup, changes its installer or version. |
| `lodge remove <tool or file>` | `Remove`, `RemoveFile` | Takes a tool out of the setup. Prints the command that uninstalls it; does not run it. For a file of the person's, takes it out of the setup and leaves the file (rule 9). |
| `lodge add <file>` | `AddFile` | Keeps a settings file of the person's in the setup. Refuses a file that usually holds a secret (rules 9 and 10). |
| `lodge save` | `Save` | Records the edits to the person's own files in the setup repo. |
| `lodge undo` | `Undo` | Reverses the last install, removal or undo. |
| `lodge apply` | `Apply` | Writes the setup's files to this computer and runs the install script. |

The [design](../design/overview.md#commands) also names `check` and `sync`,
and `add` for a tool that is installed already. They are not built.

### Flags

| Flag | On | Meaning |
| --- | --- | --- |
| `--tools a,b` | `setup` | The tools of a new setup: names as for `install` |
| `--replace` | `setup` | Write over files that are in the way, after a copy of each was kept |
| `--with brew\|mise` | `install` | The installer; Lodge records it when it differs from the catalog's |
| `--version <v>` | `install` | The version that mise installs |
| `--no-scan` | `add`, `save`, `setup` | Do not scan the person's files for secrets (rule 10) |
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
change. It is 1 for a failure. `lodge status` exits 0 whether or not this
computer matches the setup; `clean` in its document says which.

### The result document

`setup`, `install`, `remove`, `add`, `save`, `undo` and `apply` print this
document with `--json`. A key with no value is left out, except `dry_run`.

| Key | Type | Holds |
| --- | --- | --- |
| `dry_run` | boolean | `true` when the command only checked and reported |
| `nothing_to_change` | string | Why the command changed nothing; no other key but `dry_run` is set then |
| `created` | boolean | `true` when `setup` started a new setup |
| `commit` | string | The full hash of the commit in the setup repo |
| `subject` | string | The commit's first line, or the one a dry run would make |
| `tool` | object | The tool that `install` or `remove` changed: `name`, `package`, `installer`, `about` for a catalog tool, and `version` for a tool from mise. `name` is the name in the setup, which is not the name asked for when that was a Homebrew alias |
| `file` | object | The file that `add` or `remove` changed in the setup: `path`, relative to the home directory, and its `permissions_before` and `permissions_after` on this computer, each as four octal digits such as `"0644"` |
| `saved` | array of strings | The files whose edits `save` recorded |
| `would` | array of strings | What a dry run found the command would write: paths relative to the home directory, and `install script` |
| `backups` | array of objects | Each copy that Lodge kept: `path` (relative to the home directory) and `copy` (absolute) |
| `unsaved` | array of strings | The person's files that the command left alone because they have edits |
| `missing` | array of strings | The person's files that are gone from this computer and were not brought back |
| `script_output` | string | What the install script printed, on both streams |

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
| `clean` | boolean | `true` when every list below except `tools` and `files` is empty |
| `source` | string | The setup repo's directory |
| `tools` | array of objects | Each tool, as in `tool` above |
| `files` | array of strings | The person's own files in the setup, relative to the home directory |
| `unsaved`, `missing`, `edited`, `existing`, `pending`, `not_loaded`, `uncommitted` | arrays of strings | The `Status` fields of the same names in the [setup repo spec](setup-repo.md#the-calls) |

### The error document

A command that fails with `--json` prints this document on standard output,
and the same message on standard error.

| Key | Type | Holds |
| --- | --- | --- |
| `error` | boolean | `true` |
| `message`, `details` | string | The error, with the next step on a line of its own when Lodge knows one |

## Rules

Each rule names the test that checks it. The tests in `tests/e2e` build the
real binary and run it in a temporary home directory, with the pinned
chezmoi and with stand-ins for Homebrew and mise.

1. **The commands work in the order a person uses them.** Setup, install,
   save, remove, undo and apply each print what they did, and `status` ends
   clean (`TestAPersonSetsUpInstallsSavesAndUndoes`).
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
   a computer without chezmoi, and for a file that holds a secret
   (`TestAPersonSetsUpInstallsSavesAndUndoes`,
   `TestAFileInTheWaySaysWhatToDo`, `TestAFailedInstallSaysHowToFinish`,
   `TestAChezmoiSettingThatDoesNotFitStopsEveryCommand`,
   `TestAToolOutsideTheCatalog`,
   `TestWithoutChezmoiLodgeSaysWhatToInstall`,
   `TestAPersonKeepsAFileOfTheirs`, `TestASecretStaysOutOfTheSetup`).
7. **No test works on the real home directory.** Every run of the binary in
   `tests/e2e` sets `HOME` to a temporary directory.
8. **`install` and `setup --tools` take any tool that Homebrew or mise
   has.** The text says which name Lodge kept when Homebrew knows the tool
   by another, and a dry run asks the installers and changes nothing
   (`TestAToolOutsideTheCatalog`).
9. **`add` and `remove` take a file of the person's.** A path is relative
   to the working directory, and `~` is the home directory. `add` takes a
   file only: for a name that is no file there and has no `/`, it says
   that `lodge install` puts a tool in the setup. `remove` takes its
   argument as a file when it has a `/` or starts with `.` or `~`, and as a
   tool otherwise. The text of `add` says when the file's permissions
   changed, `status` lists the person's files, and `undo` reverses both
   commands (`TestAPersonKeepsAFileOfTheirs`).
10. **A secret stays out of the setup repo**
    ([ADR-0010](../adr/0010-keep-secrets-out-of-the-setup-repo.md)).
    `setup`, `save` and `add` fail for a file in which the scan finds a
    secret. The error names the file, the line and the kind of secret, and
    does not print the secret. It says that `--no-scan` runs the command
    without the scan. `--no-scan` does not let `add` take a file that it
    refuses by name (`TestASecretStaysOutOfTheSetup`,
    `TestAPersonKeepsAFileOfTheirs`).

## Not covered yet

- `lodge check` and `lodge sync`, and `lodge add` for a tool that is
  installed already.
- `add` takes one file: not a folder, and not a link.
- `remove` takes a file in the working directory as `./name`: a bare name
  is a tool.
- A tool outside the catalog comes without a description and without
  settings. A formula of another tap, a cask and a mise tool named by its
  backend are not taken.
- `remove` takes the name in the setup, not a Homebrew alias of it.
- A dry run of `setup <repo>` does not fetch the repo, so it lists no files.
- `remove` does not offer to uninstall; it prints the command.
- Shell completion and a manual page: the release tooling adds them.

## References

- Rationale: [ADR-0006](../adr/0006-write-lodge-in-go-with-one-package-behind-command-and-window.md),
  [ADR-0005](../adr/0005-install-with-homebrew-first-and-mise-for-languages.md),
  [ADR-0008](../adr/0008-refuse-chezmoi-settings-that-make-chezmoi-and-lodge-disagree.md),
  [ADR-0009](../adr/0009-ask-the-installers-about-a-tool-outside-the-catalog.md),
  [ADR-0010](../adr/0010-keep-secrets-out-of-the-setup-repo.md)
- Contract of the calls: [setup repo spec](setup-repo.md)
- Context: [design overview](../design/overview.md#commands)
- Plan: [roadmap, Phase 2](../plans/roadmap.md#phase-2--the-command-on-the-owners-machine-medium)
