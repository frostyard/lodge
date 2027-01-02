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

func newCatalogCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "catalog",
		Short: "List the tools that Lodge knows, and which ones your setup has",
		Long: `List the tools of Lodge's catalog by group, and mark the ones that your
setup has. A catalog tool comes with its settings: lines for your shell,
the keys it binds, Git settings, or a settings file.

"starter" marks the tools that "lodge setup --starter" puts in a new setup.
You can also install formulae from Homebrew core or tools from the mise registry
without Lodge's settings. "lodge catalog" changes nothing.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			has, err := c.HasSetup()
			if err != nil {
				return failure(err, nil)
			}
			tools, err := c.CatalogTools(cmd.Context())
			if err != nil {
				return failure(err, nil)
			}
			if written, err := clix.OutputJSON(newCatalogDocument(tools, has)); written || err != nil {
				return err
			}
			return writeCatalog(cmd.OutOrStdout(), tools, has)
		},
	}
}

// catalogNotes says what comes with a catalog tool, in a few words.
func catalogNotes(t sdk.CatalogTool) string {
	var notes []string
	if t.Starter {
		notes = append(notes, "starter")
	}
	if t.Installer == sdk.Mise {
		notes = append(notes, "from mise")
	}
	if len(t.Keys) > 0 {
		verb := "binds "
		if t.KeysConditional {
			verb = "can bind "
		}
		notes = append(notes, verb+and(t.Keys))
	}
	if t.Git {
		notes = append(notes, "Git settings")
	}
	if t.Settings != "" {
		notes = append(notes, "a settings file")
	}
	return strings.Join(notes, ", ")
}

// writeCatalog prints the catalog by group.
func writeCatalog(w io.Writer, tools []sdk.CatalogTool, has bool) error {
	inSetup, starter := 0, 0
	for _, t := range tools {
		if t.InSetup {
			inSetup++
		}
		if t.Starter {
			starter++
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Lodge's catalog has %s.", count(len(tools), "tool"))
	switch {
	case !has:
		b.WriteString(" You have no setup yet.\n")
	case inSetup == 0:
		b.WriteString(" Your setup has none of them.\n")
	default:
		fmt.Fprintf(&b, " Your setup has %d of them, marked *.\n", inSetup)
	}
	for _, g := range sdk.Groups() {
		var table strings.Builder
		tw := tabwriter.NewWriter(&table, 0, 0, 2, ' ', 0)
		rows := 0
		for _, t := range tools {
			if t.Group != g.ID {
				continue
			}
			mark := " "
			if t.InSetup {
				mark = "*"
			}
			fmt.Fprintf(tw, "  %s %s\t%s\t%s\n", mark, t.Name, t.About, catalogNotes(t))
			rows++
		}
		if rows == 0 {
			continue
		}
		if err := tw.Flush(); err != nil {
			return err
		}
		fmt.Fprintf(&b, "\n%s\n", g.Title)
		// A tool that comes with nothing has no note: its line ends after
		// the description.
		for line := range strings.Lines(table.String()) {
			b.WriteString(strings.TrimRight(line, " \n") + "\n")
		}
	}
	b.WriteString("\n")
	if has {
		b.WriteString("`lodge install <tool>` puts a tool in your setup, and `lodge remove <tool>` takes one out.\n")
	} else {
		fmt.Fprintf(&b, "`lodge setup --starter` starts a setup with the %s marked starter and Lodge's Git settings.\n", count(starter, "tool"))
		b.WriteString("`lodge setup --tools <tool>,<tool>` starts one with the tools you name.\n")
	}
	b.WriteString("You can also install formulae from Homebrew core or tools from the mise registry without Lodge's settings.\n")
	_, err := io.WriteString(w, b.String())
	return err
}

type catalogToolDocument struct {
	Name            string   `json:"name"`
	About           string   `json:"about"`
	Installer       string   `json:"installer"`
	Starter         bool     `json:"starter"`
	InSetup         bool     `json:"in_setup"`
	Keys            []string `json:"keys"`
	KeysConditional bool     `json:"keys_conditional,omitzero"`
	Shell           bool     `json:"shell"`
	Git             bool     `json:"git"`
	// Settings is the settings file that comes with the tool, as a path
	// relative to the home directory.
	Settings string `json:"settings,omitzero"`
}

type catalogGroupDocument struct {
	ID    string                `json:"id"`
	Title string                `json:"title"`
	Tools []catalogToolDocument `json:"tools"`
}

type catalogDocument struct {
	HasSetup bool                   `json:"has_setup"`
	Groups   []catalogGroupDocument `json:"groups"`
}

// newCatalogDocument returns the catalog as the JSON document. Every group
// is present, and every list is empty and not null when it has no entry.
func newCatalogDocument(tools []sdk.CatalogTool, has bool) catalogDocument {
	doc := catalogDocument{HasSetup: has, Groups: []catalogGroupDocument{}}
	for _, g := range sdk.Groups() {
		group := catalogGroupDocument{ID: g.ID, Title: g.Title, Tools: []catalogToolDocument{}}
		for _, t := range tools {
			if t.Group != g.ID {
				continue
			}
			keys := t.Keys
			if keys == nil {
				keys = []string{}
			}
			group.Tools = append(group.Tools, catalogToolDocument{
				Name: t.Name, About: t.About, Installer: t.Installer, Starter: t.Starter, InSetup: t.InSetup,
				Keys: keys, KeysConditional: t.KeysConditional, Shell: t.Shell, Git: t.Git, Settings: t.Settings,
			})
		}
		doc.Groups = append(doc.Groups, group)
	}
	return doc
}
