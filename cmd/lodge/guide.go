package lodge

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/frostyard/clix"
	sdk "github.com/frostyard/lodge/lodge"
	"github.com/spf13/cobra"
)

func newGuideCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "guide [tool]",
		Short: "Find a first thing to try with each tool in your setup",
		Long: `Show what each tool in your setup is for and a first thing to try.
Name a tool or its command (for example, rg) to see a few things to try.
In Bash’s emacs mode, Alt+H opens the guide if the key is free and Bash
finds Lodge when its lines load. In vi mode, type lodge guide instead:
Alt+H would take over Escape followed by h. The guide changes nothing.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			var name string
			if len(args) == 1 {
				name = args[0]
			}
			report, err := c.Guide(name)
			if err != nil {
				return failure(err, nil)
			}
			if written, err := clix.OutputJSON(report); written || err != nil {
				return err
			}
			return writeGuide(cmd.OutOrStdout(), report)
		},
	}
}

func writeGuide(w io.Writer, report *sdk.GuideReport) error {
	var b strings.Builder
	switch {
	case len(report.Tools) == 0:
		b.WriteString("There are no tools in your setup.\n")
	case report.Detail:
		t := report.Tools[0]
		fmt.Fprintln(&b, t.Name)
		switch {
		case t.NotFound:
			b.WriteString("Not installed or not on your PATH.\n")
		case t.When != "":
			fmt.Fprintf(&b, "When: %s\n", t.When)
			for _, step := range t.Try {
				fmt.Fprintf(&b, "  %s: %s\n", step.Input, step.Does)
			}
		}
	default:
		var rows strings.Builder
		tw := tabwriter.NewWriter(&rows, 0, 0, 2, ' ', 0)
		for _, t := range report.Tools {
			switch {
			case t.NotFound:
				fmt.Fprintf(tw, "%s\t%s\tNot installed or not on your PATH\n", t.Name, t.Summary)
			case len(t.Try) == 0:
				fmt.Fprintf(tw, "%s\t\t\n", t.Name)
			default:
				fmt.Fprintf(tw, "%s\t%s\t%s\n", t.Name, t.Summary, t.Try[0].Input)
			}
		}
		if err := tw.Flush(); err != nil {
			return err
		}
		for line := range strings.Lines(rows.String()) {
			fmt.Fprintln(&b, strings.TrimRight(line, " \n"))
		}
	}
	if report.AltH {
		b.WriteString("\nPress Alt+H at the Bash prompt to bring this guide back.\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}
