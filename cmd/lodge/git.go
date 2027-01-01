package lodge

import (
	"fmt"
	"io"
	"strings"

	"github.com/frostyard/clix"
	"github.com/spf13/cobra"

	sdk "github.com/frostyard/lodge/lodge"
)

func newGitCmd() *cobra.Command {
	var name, email, aliases, defaults string
	cmd := &cobra.Command{
		Use:   "git",
		Short: "Show or change the Git settings of your setup",
		Long: `Show what your setup says about Git, or change it.

Your setup can hold your name and email address for Git, and two sets of
settings that come with Lodge: short aliases such as "git st", and defaults
such as "main" as the branch of a new repo. Each set is on or off as a
whole. A tool of your setup can bring settings too: git-delta shows diffs,
and gh signs Git in to GitHub once you have run "gh auth login".

Lodge writes all of these to ~/.config/lodge/gitconfig, which the first
line of your ~/.gitconfig includes. A line of your own in ~/.gitconfig
comes later and wins.

Without a flag, it shows the settings and changes nothing.`,
		Example: `  lodge git
  lodge git --name "Your Name" --email you@example.com
  lodge git --aliases on --defaults on
  lodge git --aliases off`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			// Only a flag that was given changes something: an empty
			// --name clears the name, and no --name leaves it.
			var opts sdk.GitOptions
			flags := cmd.Flags()
			if flags.Changed("name") {
				opts.Name = &name
			}
			if flags.Changed("email") {
				opts.Email = &email
			}
			if flags.Changed("aliases") {
				on, err := onOrOff("aliases", aliases)
				if err != nil {
					return failure(err, nil)
				}
				opts.Aliases = &on
			}
			if flags.Changed("defaults") {
				on, err := onOrOff("defaults", defaults)
				if err != nil {
					return failure(err, nil)
				}
				opts.Defaults = &on
			}
			if opts == (sdk.GitOptions{}) {
				settings, err := c.Git(cmd.Context())
				if err != nil {
					return failure(err, nil)
				}
				if written, err := clix.OutputJSON(newGitDocument(settings)); written || err != nil {
					return err
				}
				return writeGit(cmd.OutOrStdout(), settings)
			}
			res, err := c.SetGit(cmd.Context(), opts)
			return finish(cmd, c, res, err, gitHeadline)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "your name for Git; an empty name clears it")
	cmd.Flags().StringVar(&email, "email", "", "your email address for Git; an empty address clears it")
	cmd.Flags().StringVar(&aliases, "aliases", "", `turn Lodge's Git aliases "on" or "off"`)
	cmd.Flags().StringVar(&defaults, "defaults", "", `turn Lodge's Git defaults "on" or "off"`)
	return cmd
}

// onOrOff reads the value of a flag that turns something on or off.
func onOrOff(flag, value string) (bool, error) {
	switch value {
	case "on":
		return true, nil
	case "off":
		return false, nil
	}
	return false, fmt.Errorf("--%s takes \"on\" or \"off\", not %q", flag, value)
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// gitHeadline says what the setup says about Git after a change.
func gitHeadline(res *sdk.Result) string {
	g := res.Git
	text := func(what, value string) string {
		if value == "" {
			return "no " + what
		}
		return what + " " + value
	}
	state := strings.Join([]string{
		text("name", g.Name), text("email", g.Email),
		"aliases " + onOff(g.Aliases), "defaults " + onOff(g.Defaults),
	}, ", ")
	if res.DryRun {
		return "Git in your setup would be: " + state + "."
	}
	return "Git in your setup: " + state + "."
}

// writeGit prints what the setup says about Git: the person's name and
// email address, each set with its settings, and what the tools bring.
func writeGit(w io.Writer, g *sdk.GitSettings) error {
	var b strings.Builder
	orNotSet := func(s string) string {
		if s == "" {
			return "not set"
		}
		return s
	}
	b.WriteString("Git in your setup:\n")
	fmt.Fprintf(&b, "  Name      %s\n", orNotSet(g.Name))
	fmt.Fprintf(&b, "  Email     %s\n", orNotSet(g.Email))
	fmt.Fprintf(&b, "  Aliases   %s\n", onOff(g.Aliases))
	fmt.Fprintf(&b, "  Defaults  %s\n", onOff(g.Defaults))

	b.WriteString("\n")
	if g.Aliases {
		fmt.Fprintf(&b, "The aliases are on: %s for Git commands.\n", count(len(g.AliasSet), "short name"))
	} else {
		fmt.Fprintf(&b, "The aliases are off. `lodge git --aliases on` adds these %s for Git commands:\n", count(len(g.AliasSet), "short name"))
	}
	width := 0
	for _, s := range g.AliasSet {
		width = max(width, len(aliasName(s)))
	}
	for _, s := range g.AliasSet {
		fmt.Fprintf(&b, "  git %-*s  %s\n", width, aliasName(s), s.Value)
	}

	b.WriteString("\n")
	if g.Defaults {
		fmt.Fprintf(&b, "The defaults are on: %s.\n", count(len(g.DefaultSet), "setting"))
	} else {
		fmt.Fprintf(&b, "The defaults are off. `lodge git --defaults on` adds these %s:\n", count(len(g.DefaultSet), "setting"))
	}
	for _, s := range g.DefaultSet {
		fmt.Fprintf(&b, "  %s = %s\n", s.Key, s.Value)
	}

	if len(g.Tools) > 0 {
		b.WriteString("\nYour tools add:\n")
		width = 0
		for _, t := range g.Tools {
			width = max(width, len(t.Tool))
		}
		for _, t := range g.Tools {
			keys := make([]string, len(t.Settings))
			for i, s := range t.Settings {
				keys[i] = s.Key
			}
			fmt.Fprintf(&b, "  %-*s  %s\n", width, t.Tool, strings.Join(keys, ", "))
		}
	}
	b.WriteString("\nA line of your own in ~/.gitconfig wins over any of these.\n")
	_, err := io.WriteString(w, b.String())
	return err
}

// aliasName returns the name of the alias that s sets: "st" for
// "alias.st".
func aliasName(s sdk.GitSetting) string {
	_, name, _ := strings.Cut(s.Key, ".")
	return name
}

type gitSettingDocument struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type gitSetDocument struct {
	On       bool                 `json:"on"`
	Settings []gitSettingDocument `json:"settings"`
}

type gitToolDocument struct {
	Tool     string               `json:"tool"`
	Settings []gitSettingDocument `json:"settings"`
}

type gitDocument struct {
	Name     string            `json:"name"`
	Email    string            `json:"email"`
	Aliases  gitSetDocument    `json:"aliases"`
	Defaults gitSetDocument    `json:"defaults"`
	Tools    []gitToolDocument `json:"tools"`
}

// newGitDocument returns g as the JSON document. Every list is present,
// and is empty and not null when it has no entry.
func newGitDocument(g *sdk.GitSettings) gitDocument {
	settings := func(set []sdk.GitSetting) []gitSettingDocument {
		docs := []gitSettingDocument{}
		for _, s := range set {
			docs = append(docs, gitSettingDocument{Key: s.Key, Value: s.Value})
		}
		return docs
	}
	doc := gitDocument{
		Name:     g.Name,
		Email:    g.Email,
		Aliases:  gitSetDocument{On: g.Aliases, Settings: settings(g.AliasSet)},
		Defaults: gitSetDocument{On: g.Defaults, Settings: settings(g.DefaultSet)},
		Tools:    []gitToolDocument{},
	}
	for _, t := range g.Tools {
		doc.Tools = append(doc.Tools, gitToolDocument{Tool: t.Tool, Settings: settings(t.Settings)})
	}
	return doc
}
