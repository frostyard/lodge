package lodge

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ToolGuide is the beginner's guide built into a catalog entry. Program is
// the executable's name, which need not be the formula's name.
type ToolGuide struct {
	Program string      `toml:"program"`
	Summary string      `toml:"summary"`
	When    string      `toml:"when"`
	Try     []GuideStep `toml:"try"`
}

// GuideStep is one thing to type or press, and what it does.
type GuideStep struct {
	Input string `toml:"input" json:"input"`
	Does  string `toml:"does" json:"does"`
}

func (g ToolGuide) check() error {
	line := func(s string) bool { return strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\t\r\n") }
	if !toolName.MatchString(g.Program) || !line(g.Summary) || !line(g.When) {
		return errors.New("guide needs a program, a one-line summary and when to reach for it")
	}
	if len(g.Try) > 5 {
		return errors.New("guide has more than five things to try")
	}
	if len(g.Try) < 2 {
		return errors.New("guide needs at least two things to try")
	}
	for _, step := range g.Try {
		if !line(step.Input) || !line(step.Does) {
			return errors.New("each guide step needs one thing to try and what it does")
		}
	}
	return nil
}

// GuideReport describes the tools chosen for this setup. A name outside
// the catalog has no guide; an executable not found on PATH has no steps.
type GuideReport struct {
	Tools  []GuideTool `json:"tools"`
	Detail bool        `json:"detail"`
	DryRun bool        `json:"dry_run"`
}

// GuideTool is one row of the guide and, on request, its details.
type GuideTool struct {
	Name     string      `json:"name"`
	Summary  string      `json:"summary,omitempty"`
	When     string      `json:"when,omitempty"`
	Try      []GuideStep `json:"try,omitempty"`
	NotFound bool        `json:"not_found,omitempty"`
}

// Guide reads the choices, without running any program. Executable lookup
// describes the caller's PATH, not the state of an installer's inventory.
func (c *Client) Guide(name string) (*GuideReport, error) {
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
	report := &GuideReport{Tools: []GuideTool{}, Detail: name != "", DryRun: c.dryRun}
	if name != "" && !slices.Contains(choices.Tools, name) {
		if i := slices.IndexFunc(choices.Tools, func(chosen string) bool {
			tool, ok := cat[chosen]
			return ok && tool.Guide.Program == name
		}); i >= 0 {
			name = choices.Tools[i]
		} else {
			return nil, fmt.Errorf("%q is not a tool in your setup; run lodge guide to see your tools", name)
		}
	}
	for _, chosen := range choices.Tools {
		if name != "" && chosen != name {
			continue
		}
		row := GuideTool{Name: chosen}
		if tool, ok := cat[chosen]; ok {
			g := tool.Guide
			row.Summary = g.Summary
			if _, ok := c.find(g.Program); !ok {
				row.NotFound = true
			} else {
				if report.Detail {
					row.When = g.When
					row.Try = g.Try
				} else {
					row.Try = g.Try[:1]
				}
			}
		}
		report.Tools = append(report.Tools, row)
	}
	return report, nil
}
