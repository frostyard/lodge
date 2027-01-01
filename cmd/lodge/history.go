package lodge

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/frostyard/clix"
	"github.com/spf13/cobra"

	sdk "github.com/frostyard/lodge/lodge"
)

// historyLimit is how many changes `lodge history` lists without --limit.
const historyLimit = 20

func newHistoryCmd() *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "history",
		Short: "List the changes of your setup, the newest first",
		Long: `List the changes of your setup, the newest first: each install, removal,
saved edit and sync, with the changes that your other computers made and
that "lodge sync" brought here.

It says whether "lodge undo" reverses the newest change. It changes
nothing.`,
		Example: `  lodge history
  lodge history --limit 0
  lodge history --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			hist, err := c.History(cmd.Context(), limit)
			if err != nil {
				return failure(err, nil)
			}
			if written, err := clix.OutputJSON(newHistoryDocument(hist)); written || err != nil {
				return err
			}
			return writeHistory(cmd.OutOrStdout(), hist)
		},
	}
	cmd.Flags().IntVar(&limit, "limit", historyLimit, "how many changes to list; 0 lists all")
	return cmd
}

// writeHistory prints the changes, one on a line: when, the commit and
// what it did.
func writeHistory(w io.Writer, hist *sdk.History) error {
	var b strings.Builder
	b.WriteString("The changes of your setup, the newest first:\n")
	for _, ch := range hist.Changes {
		note := ""
		if !ch.ByLodge {
			note = "  (not made by Lodge)"
		}
		fmt.Fprintf(&b, "  %s  %s  %s%s\n", ch.When.Format("2006-01-02 15:04"), short(ch.Commit), ch.Subject, note)
	}
	if hist.More {
		b.WriteString("There are older changes: `lodge history --limit 0` lists all.\n")
	}
	if hist.CannotUndo == "" {
		b.WriteString("`lodge undo` reverses the newest.\n")
	} else {
		fmt.Fprintf(&b, "`lodge undo` does not reverse the newest: %s.\n", hist.CannotUndo)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

type historyDocument struct {
	Changes []pastChangeDocument `json:"changes"`
	// More is true when the setup has older changes than Changes lists.
	More bool `json:"more"`
	// CanUndo says whether `lodge undo` reverses the newest change, and
	// CannotUndo why not: "" when it does.
	CanUndo    bool   `json:"can_undo"`
	CannotUndo string `json:"cannot_undo"`
}

type pastChangeDocument struct {
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
	// When is the time of the change, in UTC, as RFC 3339 writes it.
	When    string `json:"when"`
	ByLodge bool   `json:"by_lodge"`
}

// newHistoryDocument returns hist as the JSON document. The list is
// present, and is empty and not null when it has no entry.
func newHistoryDocument(hist *sdk.History) historyDocument {
	doc := historyDocument{Changes: []pastChangeDocument{}, More: hist.More, CanUndo: hist.CannotUndo == "", CannotUndo: hist.CannotUndo}
	for _, ch := range hist.Changes {
		doc.Changes = append(doc.Changes, pastChangeDocument{
			Commit: ch.Commit, Subject: ch.Subject, When: ch.When.UTC().Format(time.RFC3339), ByLodge: ch.ByLodge,
		})
	}
	return doc
}
