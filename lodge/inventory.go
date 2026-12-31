package lodge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// miseConfig is mise's own config, relative to the home directory: the file
// that `mise use -g` writes. Lodge reads it and never writes it (ADR-0011).
const miseConfig = ".config/mise/config.toml"

// MiseConfig is the path of mise's own config, relative to the home
// directory: the file that Status reads for the tools mise holds.
const MiseConfig = miseConfig

// InstalledTool is a tool that an installer holds on this computer and
// that the setup does not have.
type InstalledTool struct {
	// Name is the name its installer knows it by.
	Name string
	// Installer is Brew or Mise: who holds it.
	Installer string
	// Version is the version that mise's own config asks for. It is empty
	// for Homebrew, and for an entry of mise's config that is not one
	// version.
	Version string
	// Keepable is false for a name that AddTool does not take: a formula
	// from a tap, or a mise tool that is named by its backend.
	Keepable bool
}

// SecondCopy is a copy of one of the setup's tools that the setup does not
// install.
type SecondCopy struct {
	// Tool is the tool's name in the setup.
	Tool string
	// Installer is Brew or Mise: who holds the copy. It is Mise for a tool
	// that the setup takes from mise too: mise's own config then asks for
	// it as well, and mise follows that file before Lodge's.
	Installer string
	// Name is the name that installer knows the tool by.
	Name string
	// Version is the version that mise's own config asks for, or empty.
	Version string
}

// NotInstalledError means that AddTool found no installer that holds the
// tool on this computer.
type NotInstalledError struct {
	// Tool is the name that was asked for.
	Tool string
	// With is the installer the person chose, or empty.
	With string
}

func (e *NotInstalledError) Error() string {
	switch e.With {
	case Brew:
		return fmt.Sprintf("Homebrew has not installed %s on this computer", e.Tool)
	case Mise:
		return fmt.Sprintf("~/%s does not ask for %s", miseConfig, e.Tool)
	}
	return fmt.Sprintf("%s is not on this computer: Homebrew has not installed it, and ~/%s does not ask for it", e.Tool, miseConfig)
}

// brewRequested lists the formulae that Homebrew installed because someone
// asked for them, and not as a dependency of another. A formula from a tap
// has its full name, "owner/tap/name". The list is empty on a computer
// without Homebrew.
func (c *Client) brewRequested(ctx context.Context) ([]string, error) {
	brew, ok := c.find(Brew)
	if !ok {
		return nil, nil
	}
	out, err := c.run(ctx, c.home, brewQuestion, brew, "list", "--formula", "--installed-on-request", "--full-name", "-1")
	if err != nil {
		return nil, fmt.Errorf("ask Homebrew what it installed: %w", err)
	}
	return strings.Fields(out), nil
}

// miseAsks reads the tools that mise's own config asks for, with the
// version of each. The version is empty for an entry that is not one
// version: a list of versions, or a table without one.
func (c *Client) miseAsks() (map[string]string, error) {
	data, err := os.ReadFile(c.abs(miseConfig))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var config struct {
		Tools map[string]any `toml:"tools"`
	}
	if err := toml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("read ~/%s: %w", miseConfig, err)
	}
	asks := make(map[string]string, len(config.Tools))
	for name, entry := range config.Tools {
		switch entry := entry.(type) {
		case string:
			asks[name] = entry
		case map[string]any:
			asks[name], _ = entry["version"].(string)
		default:
			asks[name] = ""
		}
	}
	return asks, nil
}

// inventory compares what the installers hold on this computer with the
// setup. It returns the tools that the setup does not have, and the copies
// of the setup's tools that the setup does not install. It runs one
// question to Homebrew and reads one file, and it changes nothing.
//
// A tool is matched by the name its installer knows it by: a tool whose
// name differs between Homebrew and mise is not matched.
func (c *Client) inventory(ctx context.Context, choices Choices, cat catalog) ([]InstalledTool, []SecondCopy, error) {
	requested, err := c.brewRequested(ctx)
	if err != nil {
		return nil, nil, err
	}
	asks, err := c.miseAsks()
	if err != nil {
		return nil, nil, err
	}
	inSetup := map[string]SetupTool{}
	for _, name := range choices.Tools {
		t := choices.setupTool(choices.tool(cat, name))
		inSetup[t.Name], inSetup[t.Package] = t, t
	}
	var outside []InstalledTool
	var copies []SecondCopy
	for _, name := range requested {
		t, ok := inSetup[name]
		switch {
		case !ok:
			outside = append(outside, InstalledTool{Name: name, Installer: Brew, Keepable: toolName.MatchString(name)})
		case t.Installer != Brew:
			copies = append(copies, SecondCopy{Tool: t.Name, Installer: Brew, Name: name})
		}
	}
	for _, name := range slices.Sorted(maps.Keys(asks)) {
		if t, ok := inSetup[name]; ok {
			copies = append(copies, SecondCopy{Tool: t.Name, Installer: Mise, Name: name, Version: asks[name]})
			continue
		}
		outside = append(outside, InstalledTool{Name: name, Installer: Mise, Version: asks[name], Keepable: toolName.MatchString(name)})
	}
	slices.SortFunc(outside, func(a, b InstalledTool) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Installer, b.Installer))
	})
	slices.SortFunc(copies, func(a, b SecondCopy) int {
		return cmp.Or(cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Installer, b.Installer))
	})
	return outside, copies, nil
}

// AddOptions says how AddTool keeps a tool.
type AddOptions struct {
	// With is the installer whose copy to keep, Brew or Mise. Empty keeps
	// the copy of the installer that holds the tool, and lets the order of
	// ADR-0005 decide when both hold it.
	With string
}

// AddTool puts a tool that is on this computer already in the setup,
// commits the change and applies it. The tool stays with the installer
// that holds it: Homebrew when it installed the formula, mise when its own
// config asks for the tool, at the version that config asks for
// (ADR-0011). A tool from the catalog comes with its settings, as with
// Install.
//
// AddTool returns a *NotInstalledError when no installer holds the tool,
// and ErrNoChange when the setup has it. It installs nothing new, and it
// leaves Homebrew's copy and mise's own config as they are:
// Result.Copies lists what the setup then does not use.
func (c *Client) AddTool(ctx context.Context, name string, opts AddOptions) (*Result, error) {
	var copies []SecondCopy
	res, err := c.changeTools(ctx, changeInstall, func(choices *Choices, cat catalog) (string, SetupTool, error) {
		none := SetupTool{}
		switch {
		case opts.With != "" && opts.With != Brew && opts.With != Mise:
			return "", none, fmt.Errorf("%q is not an installer: use %q or %q", opts.With, Brew, Mise)
		case strings.ContainsAny(name, ":/") && !strings.ContainsAny(name, " \t"):
			return "", none, fmt.Errorf("%s is a formula from a tap or a mise tool that is named by its backend, and Lodge does not take those yet", name)
		case !toolName.MatchString(name):
			return "", none, fmt.Errorf("%q is not a tool name", name)
		}
		asks, err := c.miseAsks()
		if err != nil {
			return "", none, err
		}
		formula, inBrew, installed, err := c.brewHas(ctx, name)
		if err != nil {
			return "", none, err
		}
		// A Homebrew alias stands for the formula's name, also in mise's
		// config: "rg" finds "ripgrep" there.
		names := []string{name}
		if inBrew == has && formula != name {
			names = append(names, formula)
		}
		for _, n := range names {
			if slices.Contains(choices.Tools, n) {
				return "", none, fmt.Errorf("%w: %s is already in your setup", ErrNoChange, n)
			}
		}
		brewHolds := inBrew == has && installed
		miseName, miseHolds := "", false
		for _, n := range names {
			if _, ok := asks[n]; ok && !miseHolds {
				miseName, miseHolds = n, true
			}
		}

		var installer string
		switch {
		case opts.With == Brew && brewHolds, opts.With == Mise && miseHolds:
			installer = opts.With
		case opts.With != "":
			return "", none, &NotInstalledError{Tool: name, With: opts.With}
		case brewHolds && miseHolds:
			// Both hold it, so the order of ADR-0005 decides, as it does
			// for an install.
			t, err := c.pick(ctx, choices, cat, name, "")
			if err != nil {
				return "", none, err
			}
			installer = t.Installer
		case brewHolds:
			installer = Brew
		case miseHolds:
			installer = Mise
		default:
			return "", none, &NotInstalledError{Tool: name}
		}

		kept, version := formula, ""
		if installer == Mise {
			kept, version = miseName, asks[miseName]
			if version == "" {
				return "", none, fmt.Errorf("~/%s asks for %s in a way that is not one version: `lodge install %s --with mise --version <version>` puts it in your setup", miseConfig, kept, kept)
			}
		}
		t, ok := cat[kept]
		if !ok {
			t = Tool{Name: kept, Package: kept, Installer: installer}
		}
		after, _, err := choices.put(cat, t, InstallOptions{With: installer, Version: version})
		if err != nil {
			return "", none, err
		}
		if miseHolds {
			copies = append(copies, SecondCopy{Tool: kept, Installer: Mise, Name: miseName, Version: asks[miseName]})
		}
		if brewHolds && installer == Mise {
			copies = append(copies, SecondCopy{Tool: kept, Installer: Brew, Name: formula})
		}
		return keepSubject(after), after, nil
	})
	if res != nil {
		res.Copies = copies
	}
	return res, err
}

// keepSubject names the change that keeps a tool with its installer.
func keepSubject(t SetupTool) string {
	if t.Installer == Mise {
		return fmt.Sprintf("Keep %s %s with %s", t.Name, t.Version, Mise)
	}
	return fmt.Sprintf("Keep %s with %s", t.Name, t.Installer)
}
