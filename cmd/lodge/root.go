// Package lodge holds the command handlers of the lodge command. A handler
// parses flags, calls the SDK package github.com/frostyard/lodge/lodge and
// formats the result; it holds no logic of its own (ADR-0006).
package lodge

import "github.com/spf13/cobra"

// NewRootCmd returns the root command. It has no subcommands yet: the
// roadmap's Phase 2 adds them.
func NewRootCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "lodge",
		Short: "Set up your terminal, tools and Git, and keep them the same on every machine",
		Long: `Lodge sets up your terminal, tools and Git, and keeps that setup the same
on every machine. It stores your choices in an ordinary chezmoi repo and
installs tools with Homebrew or mise.

This build has no commands yet.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
}
