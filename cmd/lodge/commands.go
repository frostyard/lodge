package lodge

import (
	"fmt"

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
	return sdk.New(opts)
}

func newSetupCmd() *cobra.Command {
	var tools []string
	var replace bool
	cmd := &cobra.Command{
		Use:   "setup [repo]",
		Short: "Start a new setup, or bring yours to this computer",
		Long: `Start a new setup on this computer, or bring the setup at the Git URL or
path "repo" to it.

Lodge puts one entry at the top of ~/.bashrc and of ~/.gitconfig that loads
its own files; everything else in those files stays yours. It keeps a copy
of each file before it changes it.

On a computer that has a setup, "lodge setup" applies it again. A file that
is in the way stops the setup; --replace lets Lodge write over it, after it
kept a copy.`,
		Example: `  lodge setup --tools bat,zoxide
  lodge setup git@github.com:you/dotfiles.git
  lodge setup --replace`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			opts := sdk.SetupOptions{Tools: tools, ReplaceExisting: replace}
			if len(args) == 1 {
				opts.From = args[0]
			}
			had, err := c.HasSetup()
			if err != nil {
				return failure(err, nil)
			}
			res, err := c.Setup(cmd.Context(), opts)
			return finish(cmd, c, res, err, func(res *sdk.Result) string {
				return setupHeadline(res, had, opts.From, tilde(c.Home(), c.Source()))
			})
		},
	}
	cmd.Flags().StringSliceVar(&tools, "tools", nil, "tools from Lodge's catalog for a new setup, such as bat,zoxide")
	cmd.Flags().BoolVar(&replace, "replace", false, "write over files that are in the way; Lodge keeps a copy of each")
	return cmd
}

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show what is different on this computer",
		Long: `Show the tools in your setup, and how this computer differs from it: edits
of yours that are not saved, files that are gone or in the way, and changes
that this computer does not have yet. It changes nothing.`,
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

A tool from Lodge's catalog comes with its settings. Any other tool that
Homebrew or mise has works too, without settings: Lodge asks them for the
name. Homebrew installs everyday tools and mise installs languages.

--with names the installer yourself, and Lodge remembers it. For a tool that
is already in your setup, --with and --version change how it is installed.`,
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
		Use:   "remove <tool>",
		Short: "Take a tool out of your setup",
		Long: `Take a tool out of your setup, with its settings. Lodge does not uninstall
the tool: it prints the command that does.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			res, err := c.Remove(cmd.Context(), args[0])
			return finish(cmd, c, res, err, removeHeadline)
		},
	}
}

func newSaveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "save",
		Short: "Save the edits you made to your own files",
		Long: `Record the edits you made to your own files, such as ~/.bashrc, in your
setup repo, so the next computer gets them.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			res, err := c.Save(cmd.Context())
			return finish(cmd, c, res, err, saveHeadline)
		},
	}
}

func newUndoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "undo",
		Short: "Reverse the last change",
		Long: `Reverse the last install, removal or undo, as a new commit in your setup
repo. A second "lodge undo" brings the change back.

Undo does not uninstall a tool, and it does not take back "lodge save":
that would write over your own file with its older content.`,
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
	return &cobra.Command{
		Use:   "apply",
		Short: "Bring this computer in line with your setup",
		Long: `Write the files of your setup to this computer and run the install script.
Use it when "lodge status" shows changes that this computer does not have
yet, such as after an install that failed halfway.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			res, err := c.Apply(cmd.Context())
			return finish(cmd, c, res, err, applyHeadline)
		},
	}
}
