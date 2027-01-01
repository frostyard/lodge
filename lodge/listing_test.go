package lodge_test

import (
	"slices"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

func catalogTool(t *testing.T, tools []lodge.CatalogTool, name string) lodge.CatalogTool {
	t.Helper()
	for _, tool := range tools {
		if tool.Name == name {
			return tool
		}
	}
	t.Fatalf("the catalog has no %s", name)
	return lodge.CatalogTool{}
}

func TestCatalogToolsListsTheCatalogByGroup(t *testing.T) {
	ctx := t.Context()
	h := newHome(t)
	before := h.everything()
	tools, err := h.CatalogTools(ctx)
	if err != nil {
		t.Fatalf("CatalogTools on a home without a setup: %v", err)
	}
	if h.everything() != before {
		t.Fatal("CatalogTools changed something")
	}
	all, err := lodge.Catalog()
	if err != nil || len(tools) != len(all) {
		t.Fatalf("CatalogTools lists %d tools, and the catalog has %d (%v)", len(tools), len(all), err)
	}
	// The order is the groups' order, then the names'.
	var groups []string
	place := map[string]int{}
	for i, g := range lodge.Groups() {
		place[g.ID] = i
	}
	for i, tool := range tools {
		if tool.InSetup {
			t.Errorf("%s is in the setup of a home without one", tool.Name)
		}
		if tool.About == "" || tool.Installer == "" {
			t.Errorf("%s has no description or no installer", tool.Name)
		}
		if !slices.Contains(groups, tool.Group) {
			groups = append(groups, tool.Group)
		}
		if i > 0 {
			prev := tools[i-1]
			if place[prev.Group] > place[tool.Group] || prev.Group == tool.Group && prev.Name >= tool.Name {
				t.Errorf("%s comes before %s", prev.Name, tool.Name)
			}
		}
	}
	if !slices.Equal(groups, []string{"shell", "files", "git", "system", "languages"}) {
		t.Fatalf("the groups come in the order %v", groups)
	}

	var starter []string
	for _, tool := range tools {
		if tool.Starter {
			starter = append(starter, tool.Name)
		}
	}
	slices.Sort(starter)
	if !slices.Equal(starter, starterTools) {
		t.Fatalf("the starter tools are %v, want %v", starter, starterTools)
	}
	if got := catalogTool(t, tools, "starship"); got.Settings != ".config/lodge/starship.toml" || !got.Shell || got.Git {
		t.Errorf("starship = %+v", got)
	}
	if got := catalogTool(t, tools, "fzf"); !slices.Equal(got.Keys, []string{"Ctrl+R", "Ctrl+T", "Alt+C"}) || got.Settings != "" {
		t.Errorf("fzf = %+v", got)
	}
	if got := catalogTool(t, tools, "gh"); !got.Git || got.Shell || got.Keys != nil {
		t.Errorf("gh = %+v", got)
	}
	if got := catalogTool(t, tools, "node"); got.Installer != lodge.Mise || got.Group != "languages" {
		t.Errorf("node = %+v", got)
	}
}

func TestCatalogToolsMarksTheToolsOfTheSetup(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat", "htop")
	if _, err := h.Install(ctx, "shellcheck", lodge.InstallOptions{With: lodge.Mise}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	before := h.everything()
	tools, err := h.CatalogTools(ctx)
	if err != nil {
		t.Fatalf("CatalogTools: %v", err)
	}
	if h.everything() != before {
		t.Fatal("CatalogTools changed something")
	}
	var in []string
	for _, tool := range tools {
		if tool.InSetup {
			in = append(in, tool.Name)
		}
		// htop is in the setup and not in the catalog.
		if tool.Name == "htop" {
			t.Error("the list has a tool outside the catalog")
		}
	}
	if !slices.Equal(in, []string{"bat", "shellcheck"}) {
		t.Fatalf("the tools of the setup are %v", in)
	}
	// The setup's choice of installer, not the catalog's.
	if got := catalogTool(t, tools, "shellcheck"); got.Installer != lodge.Mise {
		t.Errorf("shellcheck is installed by %s in the list", got.Installer)
	}
	if got := catalogTool(t, tools, "bat"); got.Installer != lodge.Brew {
		t.Errorf("bat is installed by %s in the list", got.Installer)
	}
}
