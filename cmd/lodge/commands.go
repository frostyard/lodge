package lodge

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/frostyard/clix"
	"github.com/spf13/cobra"

	sdk "github.com/frostyard/lodge/lodge"
)

// newClient returns the SDK client for the person who runs the command,
// with the common flags applied: --dry-run makes it check and report, and
// --silent keeps the install script's output off the terminal.
func newClient(cmd *cobra.Command) (*sdk.Client, error) {
	opts := sdk.Options{DryRun: clix.DryRun}
	if !clix.Silent {
		opts.Output = cmd.ErrOrStderr()
	}
	if f := cmd.Flags().Lookup(noScanFlag); f != nil {
		opts.SkipSecretScan = f.Value.String() == "true"
	}
	return sdk.New(opts)
}

// noScanFlag skips scanning when recording or sending setup files.
const noScanFlag = "no-scan"

// withNoScan gives cmd the --no-scan flag.
func withNoScan(cmd *cobra.Command) *cobra.Command {
	cmd.Flags().Bool(noScanFlag, false, "skip secret scans; use only when the finding is not a secret")
	return cmd
}

func newSetupCmd() *cobra.Command {
	var tools []string
	var replace, starter, noPrompt bool
	cmd := &cobra.Command{
		Use:   "setup [repo]",
		Short: "Start a new setup, or bring yours to this computer",
		Long: `Start a new setup on this computer, or bring the setup at the Git URL or
path "repo" to it. Lodge can run code from a setup repo, so bring only a
setup you wrote or got from someone you trust.

A new setup has the tools that --tools names. With --starter it has Lodge's
starter tools, which "lodge catalog" lists, and Lodge's Git aliases and
defaults, which "lodge git" shows. The starter also gives you places for
your Bash functions, aliases and environment in ~/.config/lodge-user/bash/.
These are local files. Lodge skips occupied paths and linked folders.
In a terminal it can show lines that load them and ask to append them to
~/.bashrc. The startup lines are optional.

A new setup needs ~/.bashrc and ~/.gitconfig to be absent or regular files
that Lodge can read and write. It stops before making changes if either
path is a link, even with --replace. Lodge backs up existing files before
changing them and adds its entries after any UTF-8 byte order mark. Lodge
removes the line in ~/.bashrc that loads Snow's terminal tools.
A tool switched on only in Snow Manager no longer gets set up when Bash
starts. The backup still has the line.

On a computer that has a setup, "lodge setup" applies it again. You can
repeat --tools or --starter if their choices match the setup. If a file
can be replaced, --replace lets Lodge write over it after keeping a copy.
If a folder is in the way, move it and try again; --replace cannot override
that refusal.`,
		Example: `  lodge setup --starter
  lodge setup --starter --tools node,jq
  lodge setup --tools bat,zoxide
  lodge setup git@github.com:you/dotfiles.git
  lodge setup --replace`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			opts := sdk.SetupOptions{Tools: tools, Starter: starter, ReplaceExisting: replace}
			if len(args) == 1 {
				opts.From = args[0]
			}
			had, err := c.HasSetup()
			if err != nil {
				return failure(err, nil)
			}
			res, err := c.Setup(cmd.Context(), opts)
			if err == nil && !noPrompt {
				err = offerBashAdditions(cmd, c, false)
			}
			return finish(cmd, c, res, err, func(res *sdk.Result) string {
				return setupHeadline(res, had, opts.From, tilde(c.Home(), c.Source()))
			})
		},
	}
	cmd.Flags().StringSliceVar(&tools, "tools", nil, "tools for a new setup, such as bat,zoxide")
	cmd.Flags().BoolVar(&starter, "starter", false, "start a new setup with Lodge's starter tools and its Git aliases and defaults")
	cmd.Flags().BoolVar(&replace, "replace", false, "back up and replace files that are in the way, not folders")
	cmd.Flags().BoolVar(&noPrompt, "no-prompt", false, "do not ask to add Bash startup lines")
	return withNoScan(cmd)
}

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show what is different on this computer",
		Long: `Show the tools in your setup, and how this computer differs from it: edits
of yours that are not saved, files that are gone or in the way, and changes
that this computer does not have yet.

It also lists the tools that Homebrew installed or that mise's own config
asks for, when your setup does not have them, and the second copies of your
setup's tools. Those do not make the computer differ from your setup:
"lodge add <tool>" keeps one. "lodge status" changes nothing.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			st, err := c.Status(cmd.Context())
			if err != nil {
				return failure(err, nil)
			}
			if written, err := clix.OutputJSON(statusDocument(st, c.Source())); written || err != nil {
				return err
			}
			return writeStatus(cmd.OutOrStdout(), c.Home(), st, c.Source())
		},
	}
}

func newInstallCmd() *cobra.Command {
	var opts sdk.InstallOptions
	cmd := &cobra.Command{
		Use:   "install <tool>",
		Short: "Put a tool in your setup and install it",
		Long: `Put a tool in your setup, and install it.

A tool from Lodge's catalog comes with its settings. Outside the catalog,
use a bare Homebrew formula name or a name from the mise registry. Lodge
does not take Homebrew casks, formula names written with a tap (such as
owner/tap/name), or mise backend names.
Lodge does not supply settings for tools outside the catalog.

With --with you name the installer yourself, and Lodge remembers it. For a
tool that is already in your setup, --with and --version change how it is
installed.`,
		Example: `  lodge install starship
  lodge install ripgrep
  lodge install node --version 22
  lodge install bat --with mise`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			asked := args[0]
			res, err := c.Install(cmd.Context(), asked, opts)
			return finish(cmd, c, res, err, func(res *sdk.Result) string { return installHeadline(res, asked) })
		},
	}
	cmd.Flags().StringVar(&opts.With, "with", "", fmt.Sprintf("the installer: %s or %s", sdk.Brew, sdk.Mise))
	cmd.Flags().StringVar(&opts.Version, "version", "", "the version that mise installs, such as 22 or lts")
	return cmd
}

func newRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove <tool or file>",
		Short: "Take a tool or a file of yours out of your setup",
		Long: `Take a tool out of your setup, with its settings. Lodge does not uninstall
the tool: it prints the command that does.

A name with a "/", or one that starts with "." or "~", is a file of yours
that "lodge add" put in your setup. Lodge takes it out of the setup, and the
file stays on this computer as it is.`,
		Example: `  lodge remove bat
  lodge remove ~/.config/starship.toml`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			if isFileArg(args[0]) {
				file, err := filePath(c.Home(), args[0])
				if err != nil {
					return failure(err, nil)
				}
				res, err := c.RemoveFile(cmd.Context(), file)
				return finish(cmd, c, res, err, removeFileHeadline)
			}
			res, err := c.Remove(cmd.Context(), args[0])
			return finish(cmd, c, res, err, removeHeadline)
		},
	}
}

func newAddCmd() *cobra.Command {
	var opts sdk.AddOptions
	cmd := &cobra.Command{
		Use:   "add <tool or file>",
		Short: "Keep a tool or file in your setup",
		Long: `Keep a tool or file of yours in your setup, so the next computer gets it.

A tool stays with the installer that holds it: Homebrew when it installed
the tool, mise when ~/.config/mise/config.toml asks for it, at the version
that file asks for. When both hold it, Homebrew keeps an everyday tool and
mise a language; --with chooses. For tools outside your setup, "lodge status"
lists Homebrew formulae installed on request and tools requested by mise's config.

A name with a "/", or one that starts with "." or "~", is a settings file
of yours, such as ~/.config/starship.toml. Afterwards "lodge save" records
the edits you make to it. Lodge does not keep a file that usually holds a
secret, such as an SSH private key or a saved login, or one in which it
finds a secret: a setup repo can be public.

For a tool that neither installer holds, use "lodge install".`,
		Example: `  lodge add ripgrep
  lodge add bat --with mise
  lodge add ~/.config/starship.toml
  lodge add ./notes.toml`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			asked := args[0]
			if !isFileArg(asked) {
				res, err := c.AddTool(cmd.Context(), asked, opts)
				var notHere *sdk.NotInstalledError
				if _, statErr := os.Lstat(asked); statErr == nil && errors.As(err, &notHere) {
					err = fmt.Errorf("%w\nfor the file of that name here, run `lodge add ./%s`", err, asked)
				}
				return finish(cmd, c, res, err, func(res *sdk.Result) string { return keepHeadline(res, asked) })
			}
			if opts.With != "" {
				return failure(fmt.Errorf("--with names the installer of a tool, and %s is a file", asked), nil)
			}
			file, err := filePath(c.Home(), asked)
			if err != nil {
				return failure(err, nil)
			}
			if _, statErr := os.Lstat(file); statErr != nil && isQualifiedTool(asked) {
				return failure(fmt.Errorf("there is no file at %s, and Lodge does not take formula names written with a tap or tool names written with a mise backend", asked), nil)
			}
			res, err := c.AddFile(cmd.Context(), file)
			return finish(cmd, c, res, err, addHeadline)
		},
	}
	cmd.Flags().StringVar(&opts.With, "with", "", fmt.Sprintf("the installer whose copy of a tool to keep: %s or %s", sdk.Brew, sdk.Mise))
	return withNoScan(cmd)
}

// isFileArg reports whether a person means a file by arg, not a tool: it
// has a "/", or it starts with "." or "~". No tool name has a "/" or
// starts with ".": a name that mise knows by its backend, such as
// aqua:owner/repo, is not taken yet, and needs a rule here when it is. A
// file in the working directory is "./name".
func isFileArg(arg string) bool {
	return strings.ContainsRune(arg, '/') || strings.HasPrefix(arg, ".") || strings.HasPrefix(arg, "~")
}

// isQualifiedTool reports whether arg looks like a tool's name that has a
// "/": a formula from a tap, "owner/tap/name", or a mise tool that is
// named by its backend, "aqua:owner/repo". isFileArg takes both for a
// path.
func isQualifiedTool(arg string) bool {
	if strings.HasPrefix(arg, ".") || strings.HasPrefix(arg, "~") || strings.HasPrefix(arg, "/") {
		return false
	}
	return strings.ContainsRune(arg, ':') || strings.Count(arg, "/") == 2
}

// filePath returns the absolute path a person means by arg: "~" is the
// home directory, and any other relative path starts at the working
// directory.
func filePath(home, arg string) (string, error) {
	if arg == "~" || strings.HasPrefix(arg, "~/") {
		return filepath.Join(home, strings.TrimPrefix(arg, "~")), nil
	}
	return filepath.Abs(arg)
}

func newSaveCmd() *cobra.Command {
	return withNoScan(&cobra.Command{
		Use:   "save",
		Short: "Save the edits you made to your own files",
		Long: `Record the edits you made to your own files, such as ~/.bashrc, in your
setup repo, so the next computer gets them.

Lodge does not save a file in which it finds a secret, such as an access
token: a setup repo can be public.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			res, err := c.Save(cmd.Context())
			return finish(cmd, c, res, err, saveHeadline)
		},
	})
}

func newUndoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "undo",
		Short: "Reverse the newest change if Lodge can undo it",
		Long: `Reverse the newest change if it installed, kept or removed a tool, kept or
forgot a file, changed the Git settings, or was itself an undo. Undo makes
one new commit in your setup repo. A second "lodge undo" brings the change back.

Undo does not uninstall a tool. It leaves "lodge save" alone rather than
write over your own file with its older content. It does not reverse a
sync that joined two computers' changes, the start of the setup, Lodge
writing its own files again, or a commit you made by hand.

"lodge history" says whether the newest change can be undone.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			res, err := c.Undo(cmd.Context())
			return finish(cmd, c, res, err, undoHeadline)
		},
	}
}

func newApplyCmd() *cobra.Command {
	var reconsider, noPrompt bool
	cmd := &cobra.Command{
		Use:   "apply",
		Short: "Bring this computer in line with your setup",
		Long: `Write the files of your setup to this computer and run the install script.
Use it when "lodge status" shows changes that this computer does not have
yet, such as after an install that failed halfway.

A new release of Lodge can change the lines that a tool gets. When your
setup repo holds the files of another release, "lodge apply" first writes
them again from your choices, as one change.

Apply also prepares unused places for your own Bash lines. In a terminal
Lodge shows the startup lines before asking to append them to ~/.bashrc.
Use --bash-additions to see the offer again after declining.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			res, err := c.Apply(cmd.Context())
			if err == nil && !noPrompt {
				err = offerBashAdditions(cmd, c, reconsider)
			}
			return finish(cmd, c, res, err, applyHeadline)
		},
	}
	cmd.Flags().BoolVar(&reconsider, "bash-additions", false, "show the optional Bash startup lines again after declining")
	cmd.Flags().BoolVar(&noPrompt, "no-prompt", false, "do not ask to add Bash startup lines")
	return cmd
}

func newSyncCmd() *cobra.Command {
	var to string
	cmd := withNoScan(&cobra.Command{
		Use:   "sync",
		Short: "Bring the changes of your other computers here, and send yours",
		Long: `Bring the changes that your setup's Git repo holds to this computer, apply
them, and send the changes that this computer made.

The first time, --to names the Git repo that keeps your setup: an empty repo
that you made for it. A setup that "lodge setup <repo>" brought has one
already. If the remote has no branches, Lodge sends the whole setup, even
if it had sent it there before.

When this computer and the repo both have changes, Lodge puts them
together. It stops if both changed the same thing in two ways, or if a
folder is in the way of applying the incoming setup.

Anyone who can read that Git repo can read the files in your setup. Lodge
scans current files and files in outgoing commits for secrets before pushing.
Save your edits before you sync: "lodge sync" does not start while a file
of yours has edits that are not saved.`,
		Example: `  lodge sync --to git@github.com:you/dotfiles.git
  lodge sync
  lodge sync --dry-run`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			res, err := c.Sync(cmd.Context(), sdk.SyncOptions{To: localRepo(to)})
			return finish(cmd, c, res, err, syncHeadline)
		},
	})
	cmd.Flags().StringVar(&to, "to", "", "the Git repo that keeps your setup, for a setup that has none yet")
	return cmd
}

// localRepo returns the full path of to when it names a directory on this
// computer by a relative path: Git would read that path from the setup
// repo, not from where the person is.
func localRepo(to string) string {
	if to == "" || strings.Contains(to, ":") || filepath.IsAbs(to) {
		return to
	}
	abs, err := filepath.Abs(to)
	if err != nil {
		return to
	}
	if info, err := os.Stat(abs); err != nil || !info.IsDir() {
		return to
	}
	return abs
}
