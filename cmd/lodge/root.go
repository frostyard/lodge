// Package lodge holds the command handlers of the lodge command. A handler
// parses flags, calls the SDK package github.com/frostyard/lodge/lodge and
// formats the result; it holds no logic of its own (ADR-0006).
package lodge

import "github.com/spf13/cobra"

// NewRootCmd returns the root command with its subcommands.
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "lodge",
		Short: "Set up your terminal, tools and Git, and keep them the same on every machine",
		Long: `Lodge sets up your terminal, tools and Git, and keeps that setup the same
on every machine. It stores your choices in an ordinary chezmoi repo and
installs tools with Homebrew or mise.

Start with "lodge setup". "lodge guide" gives you a first thing to try with
your tools. "lodge history" lists changes and says whether
"lodge undo" can reverse the newest. Add --dry-run to any command to see
what it would do without changing anything.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	root.AddCommand(
		newSetupCmd(),
		newStatusCmd(),
		newInstallCmd(),
		newRemoveCmd(),
		newAddCmd(),
		newSaveCmd(),
		newUndoCmd(),
		newApplyCmd(),
		newSyncCmd(),
		newCheckCmd(),
		newGitCmd(),
		newShellCmd(),
		newCatalogCmd(),
		newGuideCmd(),
		newHistoryCmd(),
	)
	return root
}
