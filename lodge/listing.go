package lodge

import (
	"cmp"
	"context"
	"slices"
)

// CatalogTool is a tool of the catalog, as a person chooses it.
type CatalogTool struct {
	// Name is the tool's name, which Install takes.
	Name string
	// About says in a few words what the tool does.
	About string
	// Group is the ID of the tool's group: one of Groups.
	Group string
	// Installer is who installs the tool, Brew or Mise: the setup's choice
	// for a tool that the setup has, else the catalog's.
	Installer string
	// Starter says that a setup started with SetupOptions.Starter has the
	// tool.
	Starter bool
	// InSetup says that the setup on this computer has the tool.
	InSetup bool
	// Keys are the default keys or the optional chords the tool can
	// offer, as a person reads them.
	Keys []string
	// KeysConditional means these shortcuts are offered, not guaranteed.
	KeysConditional bool
	// Shell says that the tool adds lines to the shell's startup.
	Shell bool
	// Git says that the tool adds Git settings.
	Git bool
	// Settings is the settings file that Lodge writes for the tool, as a
	// path relative to the home directory, or empty.
	Settings string
}

// CatalogTools returns the tools of the catalog, in the order of Groups and
// then of their names, and says which of them the setup on this computer
// has. A computer without a setup has none of them. It changes nothing.
func (c *Client) CatalogTools(ctx context.Context) ([]CatalogTool, error) {
	if err := c.checkConfig(ctx); err != nil {
		return nil, err
	}
	cat, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	var choices Choices
	has, err := c.hasSetup()
	if err != nil {
		return nil, err
	}
	if has {
		if choices, err = c.loadChoices(cat); err != nil {
			return nil, err
		}
	}
	place := map[string]int{}
	for i, g := range Groups() {
		place[g.ID] = i
	}
	tools := make([]CatalogTool, 0, len(cat))
	for _, t := range cat {
		tool := CatalogTool{
			Name: t.Name, About: t.About, Group: t.Group, Installer: t.Installer, Starter: t.Starter,
			InSetup: slices.Contains(choices.Tools, t.Name),
			Keys:    slices.Clone(t.Keys), Shell: t.Shell != "", Git: t.Git != "",
		}
		if tool.InSetup {
			tool.Installer = choices.installerFor(t)
		}
		if choices.KeepBashKeys {
			switch t.Name {
			case "atuin":
				tool.Keys = []string{"Ctrl+X h"}
				tool.KeysConditional = true
			case "fzf":
				tool.Keys = []string{"Ctrl+X f", "Ctrl+X h"}
				tool.KeysConditional = true
			}
		}
		if t.Settings != "" {
			tool.Settings = lodgeDir + "/" + t.Settings
		}
		tools = append(tools, tool)
	}
	slices.SortFunc(tools, func(a, b CatalogTool) int {
		return cmp.Or(cmp.Compare(place[a.Group], place[b.Group]), cmp.Compare(a.Name, b.Name))
	})
	return tools, nil
}
