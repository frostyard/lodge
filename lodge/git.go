package lodge

import (
	"context"
	_ "embed"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// The two sets of Git settings that ship inside Lodge (ADR-0014). The
// `aliases` and `defaults` switches of [git] turn each on as a whole.
var (
	//go:embed files/git-aliases.gitconfig
	gitAliases string
	//go:embed files/git-defaults.gitconfig
	gitDefaults string
)

// GitSetting is one Git setting.
type GitSetting struct {
	// Key is the setting's name as `git config` takes it, such as
	// "alias.st", "init.defaultBranch" or
	// "credential.https://github.com.helper".
	Key string
	// Value is its value, without the quotes of the file.
	Value string
}

// ToolGitSettings are the Git settings that a tool of the setup brings.
type ToolGitSettings struct {
	// Tool is the tool's name in the setup.
	Tool     string
	Settings []GitSetting
}

// GitSettings is what a setup says about Git.
type GitSettings struct {
	// Name and Email are the person's, for Git's [user]. Either can be
	// empty.
	Name  string
	Email string
	// Aliases and Defaults say whether each set is on.
	Aliases  bool
	Defaults bool
	// AliasSet and DefaultSet are the settings of each set, on or off.
	AliasSet   []GitSetting
	DefaultSet []GitSetting
	// Tools are the settings of the setup's tools that bring some, by the
	// tool's name.
	Tools []ToolGitSettings
}

// GitOptions says what SetGit changes. A nil field stays as it is.
type GitOptions struct {
	// Name and Email are the person's. An empty string clears one.
	Name  *string
	Email *string
	// Aliases and Defaults turn each set on or off.
	Aliases  *bool
	Defaults *bool
}

// Git returns what the setup says about Git. It changes nothing.
func (c *Client) Git(ctx context.Context) (*GitSettings, error) {
	if err := c.checkConfig(ctx); err != nil {
		return nil, err
	}
	if err := c.requireSetup(); err != nil {
		return nil, err
	}
	cat, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	choices, err := c.loadChoices(cat)
	if err != nil {
		return nil, err
	}
	return gitSettings(&choices, cat)
}

// SetGit changes the person's name and email address for Git, and turns
// the two sets of settings on or off. It commits the change and applies
// it. It returns ErrNoChange when the setup has every value already.
func (c *Client) SetGit(ctx context.Context, opts GitOptions) (*Result, error) {
	return c.changeChoices(ctx, func(choices *Choices, cat catalog, res *Result) (string, error) {
		if opts.Name == nil && opts.Email == nil && opts.Aliases == nil && opts.Defaults == nil {
			return "", fmt.Errorf("%w: no Git setting was named", ErrNoChange)
		}
		var parts []string
		text := func(what string, have, want *string) {
			if want == nil || strings.TrimSpace(*want) == *have {
				return
			}
			*have = strings.TrimSpace(*want)
			parts = append(parts, what)
		}
		toggle := func(what string, have, want *bool) {
			if want == nil || *want == *have {
				return
			}
			*have = *want
			state := "off"
			if *have {
				state = "on"
			}
			parts = append(parts, what+" "+state)
		}
		text("name", &choices.Git.Name, opts.Name)
		text("email", &choices.Git.Email, opts.Email)
		toggle("aliases", &choices.Git.Aliases, opts.Aliases)
		toggle("defaults", &choices.Git.Defaults, opts.Defaults)
		if len(parts) == 0 {
			return "", fmt.Errorf("%w: your setup has those Git settings already", ErrNoChange)
		}
		res.Subject = "Set the Git settings: " + strings.Join(parts, ", ")
		settings, err := gitSettings(choices, cat)
		res.Git = settings
		return changeGit, err
	})
}

// gitSettings returns what choices say about Git.
func gitSettings(choices *Choices, cat catalog) (*GitSettings, error) {
	s := &GitSettings{
		Name:     choices.Git.Name,
		Email:    choices.Git.Email,
		Aliases:  choices.Git.Aliases,
		Defaults: choices.Git.Defaults,
	}
	var err error
	if s.AliasSet, err = parseGitFile(gitAliases); err != nil {
		return nil, fmt.Errorf("the Git aliases that Lodge ships: %w", err)
	}
	if s.DefaultSet, err = parseGitFile(gitDefaults); err != nil {
		return nil, fmt.Errorf("the Git defaults that Lodge ships: %w", err)
	}
	for _, name := range choices.Tools {
		t := choices.tool(cat, name)
		if t.Git == "" {
			continue
		}
		settings, err := parseGitFile(t.Git)
		if err != nil {
			return nil, fmt.Errorf("catalog file %s.gitconfig: %w", name, err)
		}
		s.Tools = append(s.Tools, ToolGitSettings{Tool: name, Settings: settings})
	}
	return s, nil
}

// gitConfig returns the content of Lodge's Git configuration file for
// choices: the person's name and email address, the two sets that are on,
// then the settings of each tool, by the tool's name. A later line of a
// Git file wins, and no two of these parts set the same key.
func gitConfig(choices Choices, cat catalog) string {
	var b strings.Builder
	b.WriteString("# Lodge wrote this file from .lodge.toml. Your own settings go in\n")
	b.WriteString("# ~/.gitconfig, after the line that includes this file, so they win.\n")
	if choices.Git.Name != "" || choices.Git.Email != "" {
		b.WriteString("[user]\n")
		if choices.Git.Name != "" {
			fmt.Fprintf(&b, "\tname = %s\n", gitValue(choices.Git.Name))
		}
		if choices.Git.Email != "" {
			fmt.Fprintf(&b, "\temail = %s\n", gitValue(choices.Git.Email))
		}
	}
	if choices.Git.Defaults {
		fmt.Fprintf(&b, "\n# Git defaults\n%s", ensureNewline(gitDefaults))
	}
	if choices.Git.Aliases {
		fmt.Fprintf(&b, "\n# Git aliases\n%s", ensureNewline(gitAliases))
	}
	for _, name := range choices.Tools {
		if t := choices.tool(cat, name); t.Git != "" {
			fmt.Fprintf(&b, "\n# %s\n%s", name, ensureNewline(t.Git))
		}
	}
	return b.String()
}

// gitValue quotes a value for a Git configuration file.
func gitValue(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

var (
	gitSection    = regexp.MustCompile(`^\[([A-Za-z][A-Za-z0-9-]*)\]$`)
	gitSubsection = regexp.MustCompile(`^\[([A-Za-z][A-Za-z0-9-]*) "([^"\\]+)"\]$`)
	gitVariable   = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9-]*) = (.+)$`)
)

// parseGitFile reads the settings of one of Lodge's own Git files, in
// their order. It takes the plain part of Git's format only: sections,
// `key = value` lines, comment lines, and a value in double quotes with
// \" and \\ in it. Anything else is an error, so a file that Lodge ships
// never means something else to Git than to Lodge.
func parseGitFile(text string) ([]GitSetting, error) {
	var settings []GitSetting
	section := ""
	for i, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		fail := func(why string) ([]GitSetting, error) {
			return nil, fmt.Errorf("line %d: %s: %q", i+1, why, line)
		}
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		if m := gitSection.FindStringSubmatch(line); m != nil {
			section = m[1]
			continue
		}
		if m := gitSubsection.FindStringSubmatch(line); m != nil {
			section = m[1] + "." + m[2]
			continue
		}
		m := gitVariable.FindStringSubmatch(line)
		switch {
		case line[0] == '[':
			return fail("not a section that Lodge reads")
		case m == nil:
			return fail("not a `key = value` line")
		case section == "":
			return fail("a setting before the first section")
		}
		value, ok := gitUnquote(m[2])
		if !ok {
			return fail("not a value that Lodge reads")
		}
		settings = append(settings, GitSetting{Key: section + "." + m[1], Value: value})
	}
	return settings, nil
}

// gitUnquote returns the value that raw stands for in a Git file.
func gitUnquote(raw string) (string, bool) {
	if !strings.HasPrefix(raw, `"`) {
		// Outside quotes, Git starts a comment at # and ;, and reads a
		// backslash and a quote in its own ways.
		return raw, !strings.ContainsAny(raw, "\"\\#;")
	}
	if len(raw) < 2 || !strings.HasSuffix(raw, `"`) {
		return "", false
	}
	var b strings.Builder
	inner := raw[1 : len(raw)-1]
	for i := 0; i < len(inner); i++ {
		switch inner[i] {
		case '"':
			return "", false
		case '\\':
			i++
			if i == len(inner) || (inner[i] != '"' && inner[i] != '\\') {
				return "", false
			}
		}
		b.WriteByte(inner[i])
	}
	return b.String(), true
}

// gitSectionOf returns the section of key in lower case: "alias" for
// "alias.st", and "credential" for "credential.https://github.com.helper".
func gitSectionOf(key string) string {
	section, _, _ := strings.Cut(key, ".")
	return strings.ToLower(section)
}

// checkToolGit checks the Git settings of the catalog's tools: each file
// is one that Lodge reads, none includes another file or sets who the
// person is, and no two tools set the same key.
func checkToolGit(cat catalog) error {
	owner := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(cat)) {
		t := cat[name]
		if t.Git == "" {
			continue
		}
		settings, err := parseGitFile(t.Git)
		if err != nil {
			return fmt.Errorf("catalog file %s.gitconfig: %w", name, err)
		}
		if len(settings) == 0 {
			return fmt.Errorf("catalog file %s.gitconfig has no setting", name)
		}
		for _, s := range settings {
			switch section := gitSectionOf(s.Key); section {
			case "include", "includeif", "user":
				return fmt.Errorf("catalog file %s.gitconfig sets %s: a tool's file has no [%s]", name, s.Key, section)
			}
			key := strings.ToLower(s.Key)
			if other, taken := owner[key]; taken {
				return fmt.Errorf("catalog files %s.gitconfig and %s.gitconfig both set %s", other, name, s.Key)
			}
			owner[key] = name
		}
	}
	return nil
}
