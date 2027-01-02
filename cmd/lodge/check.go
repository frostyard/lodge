package lodge

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/frostyard/clix"
	"github.com/spf13/cobra"

	sdk "github.com/frostyard/lodge/lodge"
)

func newCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "Compare your shell with what your setup's tools set up",
		Long: `Start Bash twice, once with only the lines of your setup's tools and once
with your own startup files, as a terminal window does, and compare the two.

It lists each alias, function and key that a tool sets up and that your
shell has another way, each command that a tool runs at every prompt and
that your shell does not run, and each tool whose lines do nothing. Your own
lines come after Lodge's and win, so a difference is not an error: it shows
where a line of yours replaced something, on purpose or not.

It lists the catalog keys, or the Lodge shortcuts found with Keep Bash keys
on. Lodge's own lines
are part of the comparison: they make "brew install" and "mise use -g" stop
for a tool that Lodge installs with the other installer.

It changes nothing. It does run your startup files, as opening a terminal
does. With --dry-run it starts no shell.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			rep, err := c.Check(cmd.Context())
			if err != nil {
				return failure(err, nil)
			}
			if written, err := clix.OutputJSON(checkDocument(rep)); written || err != nil {
				return err
			}
			return writeCheck(cmd.OutOrStdout(), rep)
		},
	}
}

// and joins names as a sentence does: "a", "a and b", "a, b and c".
func and(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// binding says what a key does, from what Bash prints for it.
func binding(value string) string {
	kind, what, _ := strings.Cut(value, " ")
	switch kind {
	case "readline":
		return "Bash's " + what
	case "command":
		return "the command " + strings.Trim(what, `"`)
	case "macro":
		return "the keys " + what
	}
	return value
}

// ownLines is how the text names Lodge's own lines in a list of tools.
const ownLines = "Lodge's own lines for `brew` and `mise`"

// whose names the part of Lodge's shell lines that set a thing up: the
// tool, or Lodge for its own lines.
func whose(part string) string {
	if part == sdk.OwnLines || part == sdk.BashKeysLines {
		return "Lodge"
	}
	return part
}

// partNames names parts of Lodge's shell lines for a sentence.
func partNames(parts []string) []string {
	names := make([]string, len(parts))
	for i, part := range parts {
		names[i] = part
		switch part {
		case sdk.OwnLines:
			names[i] = ownLines
		case sdk.BashKeysLines:
			names[i] = "Lodge’s optional Bash key lines"
		}
	}
	return names
}

// toolsOf returns the parts that are tools: all but Lodge's own lines.
func toolsOf(parts []string) []string {
	return slices.DeleteFunc(slices.Clone(parts), func(part string) bool { return part == sdk.OwnLines || part == sdk.BashKeysLines })
}

// clashLine says what the person's shell has in place of a tool's thing.
func clashLine(c sdk.Clash) (name, line string) {
	name = c.Name
	tool := whose(c.Tool)
	theirs := tool + "'s " + c.Kind
	if c.Kind == sdk.KindKey {
		name = c.Key
		if c.Keymap != "emacs" {
			name += " (" + c.Keymap + ")"
		}
		theirs = tool + "'s binding"
	}
	switch c.YoursKind {
	case "":
		line = "nothing, where " + tool + " set up " + article(c.Kind) + " " + c.Kind
		if c.Kind == sdk.KindKey {
			line = "not bound, where " + tool + " bound it"
		}
	case sdk.KindKey:
		line = binding(c.Yours) + ", not " + theirs
	default:
		line = "your " + c.YoursKind + ", not " + theirs
	}
	return name, line
}

func article(kind string) string {
	if kind == sdk.KindAlias {
		return "an"
	}
	return "a"
}

func writeCheck(w io.Writer, rep *sdk.ShellReport) error {
	var b strings.Builder
	table := func(rows [][2]string) error {
		var t strings.Builder
		tw := tabwriter.NewWriter(&t, 0, 0, 2, ' ', 0)
		for _, row := range rows {
			fmt.Fprintf(tw, "  %s\t%s\n", row[0], row[1])
		}
		if err := tw.Flush(); err != nil {
			return err
		}
		b.WriteString(t.String())
		return nil
	}
	keys := func() error {
		if len(rep.Keys) == 0 {
			return nil
		}
		if rep.KeepBashKeys {
			b.WriteString("\nLodge shortcuts found in your shell:\n")
		} else {
			b.WriteString("\nKeys that the tools of your setup bind:\n")
		}
		var rows [][2]string
		for _, k := range rep.Keys {
			who := k.Tool
			if len(k.Also) > 0 {
				who += fmt.Sprintf(" (%s binds it too, and %s loads later)", and(k.Also), k.Tool)
			}
			// The catalog states the keys of Bash's default keymap.
			if !rep.KeepBashKeys && slices.ContainsFunc(rep.Clashes, func(c sdk.Clash) bool {
				return c.Kind == sdk.KindKey && c.Keymap == "emacs" && c.Key == k.Key
			}) {
				who += "; your shell has it another way"
			}
			if len(k.Keymaps) > 0 {
				who += " (" + and(k.Keymaps) + ")"
			}
			rows = append(rows, [2]string{k.Key, who})
		}
		return table(rows)
	}

	tools := toolsOf(rep.Tools)
	switch {
	case rep.NotLoaded:
		b.WriteString("~/.bashrc does not load Lodge's part, so your shell has nothing of your setup's tools.\n")
		b.WriteString("It needs this at its top:\n")
		for line := range strings.Lines(sdk.Entry(".bashrc")) {
			b.WriteString("    " + strings.TrimRight(line, "\n") + "\n")
		}
		b.WriteString("Put the line back, then run `lodge save`.\n")
	case rep.DryRun:
		b.WriteString("Dry run: no shell was started.\n")
		b.WriteString("Would start Bash twice, once with only the lines of your setup's tools and once with your startup files, and compare the two.\n")
		if len(tools) > 0 {
			fmt.Fprintf(&b, "The tools with lines for your shell: %s.\n", and(tools))
		} else if !slices.Contains(rep.Tools, sdk.BashKeysLines) {
			b.WriteString("No tool of your setup adds lines to your shell.\n")
		}
		b.WriteString("Lodge's own lines for `brew` and `mise` are part of the comparison.\n")
	case rep.Clean():
		if len(tools) > 0 {
			fmt.Fprintf(&b, "Your shell has everything that the tools of your setup set up: %s.\n", and(tools))
		} else if !slices.Contains(rep.Tools, sdk.BashKeysLines) {
			b.WriteString("No tool of your setup adds lines to your shell.\n")
		}
		if slices.Contains(rep.Tools, sdk.BashKeysLines) {
			b.WriteString("Your shell has Lodge’s optional Bash key lines.\n")
		}
		b.WriteString("It has Lodge's `brew` and `mise`, which stop an install that belongs to the other installer.\n")
	default:
		b.WriteString("Lodge compared a Bash that has only the lines of your setup's tools with one that reads your startup files.\n")
	}

	if len(rep.Clashes) > 0 {
		b.WriteString("\nYour shell does not have these as the tool set them up:\n")
		var rows [][2]string
		for _, c := range rep.Clashes {
			name, line := clashLine(c)
			rows = append(rows, [2]string{name, line})
		}
		if err := table(rows); err != nil {
			return err
		}
		b.WriteString("Your lines come after Lodge's, so yours is the one in use. Change your line if you want the tool's.\n")
	}
	if len(rep.LostHooks) > 0 {
		b.WriteString("\nThese tools run a command at every prompt, and your shell does not run it:\n")
		var rows [][2]string
		for _, h := range rep.LostHooks {
			rows = append(rows, [2]string{whose(h.Tool), h.Command + " (" + h.Variable + ")"})
		}
		if err := table(rows); err != nil {
			return err
		}
		b.WriteString("A line that sets PROMPT_COMMAND drops what was in it, and the tool stops working.\n")
		b.WriteString("`PROMPT_COMMAND+=('your command')` adds to it.\n")
	}
	if len(rep.Dropped) > 0 {
		fmt.Fprintf(&b, "\nYour shell has nothing of %s.\n", and(partNames(rep.Dropped)))
		b.WriteString("A line of yours takes away what Lodge's lines set up, or your startup files do not get to Lodge's line.\n")
	}
	if len(rep.Inactive) > 0 {
		fmt.Fprintf(&b, "\nThe lines of %s add nothing to a new shell.\n", and(partNames(rep.Inactive)))
		b.WriteString("Either the shell does not find the program, or something before Lodge's lines sets the tool up already.\n")
		b.WriteString("`lodge status` shows whether an install is waiting.\n")
	}
	if rep.KeepBashKeys && rep.Compared && len(rep.Keys) == 0 {
		b.WriteString("\nNo Lodge shortcuts found in your shell.\n")
	}
	if err := keys(); err != nil {
		return err
	}
	_, err := io.WriteString(w, b.String())
	return err
}

type checkDoc struct {
	DryRun bool `json:"dry_run"`
	// Compared is false when Lodge started no shell: a dry run, and a
	// ~/.bashrc without Lodge's line.
	Compared     bool            `json:"compared"`
	Clean        bool            `json:"clean"`
	Tools        []string        `json:"tools"`
	Keys         []keyDocument   `json:"keys"`
	KeepBashKeys bool            `json:"keep_bash_keys,omitzero"`
	NotLoaded    bool            `json:"not_loaded"`
	Inactive     []string        `json:"inactive"`
	Dropped      []string        `json:"dropped"`
	Clashes      []clashDocument `json:"clashes"`
	LostHooks    []hookDocument  `json:"lost_hooks"`
}

type keyDocument struct {
	Key     string   `json:"key"`
	Tool    string   `json:"tool"`
	Also    []string `json:"also"`
	Keymaps []string `json:"keymaps,omitzero"`
}

type clashDocument struct {
	Tool string `json:"tool"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Key and Keymap are empty for an alias and a function.
	Key    string `json:"key"`
	Keymap string `json:"keymap"`
	Lodge  string `json:"lodge"`
	// YoursKind is empty when the shell has nothing under the name.
	YoursKind string `json:"yours_kind"`
	Yours     string `json:"yours"`
}

type hookDocument struct {
	Tool     string `json:"tool"`
	Variable string `json:"variable"`
	Command  string `json:"command"`
}

// checkDocument returns rep as the JSON document. Every list is present,
// and is empty and not null when it has no entry.
func checkDocument(rep *sdk.ShellReport) checkDoc {
	list := func(s []string) []string {
		if s == nil {
			return []string{}
		}
		return s
	}
	doc := checkDoc{
		DryRun:       rep.DryRun,
		Compared:     rep.Compared,
		Clean:        rep.Clean(),
		Tools:        list(rep.Tools),
		Keys:         []keyDocument{},
		KeepBashKeys: rep.KeepBashKeys,
		NotLoaded:    rep.NotLoaded,
		Inactive:     list(rep.Inactive),
		Dropped:      list(rep.Dropped),
		Clashes:      []clashDocument{},
		LostHooks:    []hookDocument{},
	}
	for _, k := range rep.Keys {
		doc.Keys = append(doc.Keys, keyDocument{Key: k.Key, Tool: k.Tool, Also: list(k.Also), Keymaps: k.Keymaps})
	}
	for _, c := range rep.Clashes {
		doc.Clashes = append(doc.Clashes, clashDocument{Tool: c.Tool, Kind: c.Kind, Name: c.Name, Key: c.Key, Keymap: c.Keymap,
			Lodge: c.Lodge, YoursKind: c.YoursKind, Yours: c.Yours})
	}
	for _, h := range rep.LostHooks {
		doc.LostHooks = append(doc.LostHooks, hookDocument{Tool: h.Tool, Variable: h.Variable, Command: h.Command})
	}
	return doc
}
