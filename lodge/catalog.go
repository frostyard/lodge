package lodge

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

//go:embed catalog/*.toml catalog/*.bash catalog/*.gitconfig catalog/settings/*
var catalogFiles embed.FS

// settingsDir is the folder of the catalog that holds the tools' settings
// files.
const settingsDir = "settings"

// Group is one of the groups that the catalog sorts its tools into.
type Group struct {
	// ID is the value of an entry's `group`.
	ID string
	// Title is the group's name as a person reads it.
	Title string
}

// Groups returns the catalog's groups, in the order a person reads them.
func Groups() []Group {
	return []Group{
		{ID: "shell", Title: "Shell"},
		{ID: "files", Title: "Files and text"},
		{ID: "git", Title: "Git"},
		{ID: "system", Title: "System and scripts"},
		{ID: languagesGroup, Title: "Languages"},
	}
}

// languagesGroup is the group of the tools that are languages.
const languagesGroup = "languages"

// Tool is one catalog entry: catalog/<name>.toml, plus catalog/<name>.bash
// when the tool needs lines in the shell's startup,
// catalog/<name>.gitconfig when it brings Git settings, and a file in
// catalog/settings when it brings a settings file.
type Tool struct {
	Name  string    `toml:"name"`
	About string    `toml:"about"`
	Guide ToolGuide `toml:"guide"`
	// Package is the name the installer knows the tool by.
	Package string `toml:"package"`
	// Installer is Brew or Mise: who installs the tool unless the person
	// chooses otherwise.
	Installer string `toml:"installer"`
	// Language marks a language runtime. mise installs those (ADR-0005).
	Language bool `toml:"language"`
	// Version is the version mise installs unless the person sets one.
	Version string `toml:"version"`
	// Order places the tool's shell lines among the others': a lower
	// number loads first. An entry has it exactly when it has shell lines.
	Order int `toml:"order"`
	// Keys are the keys that the tool's shell lines bind in Bash's default
	// keymap, as a person reads them: "Ctrl+R", "Alt+C". Only an entry
	// with shell lines has them.
	Keys []string `toml:"keys"`
	// Group is the ID of the group that the tool belongs to: one of
	// Groups.
	Group string `toml:"group"`
	// Starter says that the tool is in the starter setup (ADR-0015).
	Starter bool `toml:"starter"`
	// Settings is the name of the settings file that Lodge writes to
	// ~/.config/lodge while the tool is in the setup, or empty. The tool's
	// shell lines point the tool at it.
	Settings string `toml:"settings"`
	// SettingsText is the content of that file: catalog/settings/<Settings>.
	SettingsText string `toml:"-"`
	// Shell is the content of catalog/<name>.bash, or empty.
	Shell string `toml:"-"`
	// Git is the content of catalog/<name>.gitconfig, or empty: the Git
	// settings that Lodge writes while the tool is in the setup.
	Git string `toml:"-"`
}

type catalog map[string]Tool

// Catalog returns the tools Lodge knows, by name.
func Catalog() ([]Tool, error) {
	cat, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	tools := make([]Tool, 0, len(cat))
	for _, name := range slices.Sorted(maps.Keys(cat)) {
		tools = append(tools, cat[name])
	}
	return tools, nil
}

// loadCatalog reads the embedded catalog and checks every entry.
func loadCatalog() (catalog, error) {
	return readCatalog(catalogFiles, "catalog")
}

func readCatalog(fsys fs.FS, dir string) (catalog, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	cat := catalog{}
	shells, gits := map[string]string{}, map[string]string{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			continue
		}
		data, err := fs.ReadFile(fsys, path.Join(dir, name))
		if err != nil {
			return nil, err
		}
		base, ext := strings.TrimSuffix(name, path.Ext(name)), path.Ext(name)
		switch ext {
		case ".bash":
			shells[base] = string(data)
		case ".gitconfig":
			gits[base] = string(data)
		case ".toml":
			var t Tool
			if err := decodeStrict(data, &t); err != nil {
				var strict *toml.StrictMissingError
				if errors.As(err, &strict) {
					return nil, fmt.Errorf("catalog entry %s: a key this Lodge does not know: %s", name, strings.TrimSpace(strict.String()))
				}
				return nil, fmt.Errorf("catalog entry %s: %w", name, err)
			}
			if err := t.check(base); err != nil {
				return nil, fmt.Errorf("catalog entry %s: %w", name, err)
			}
			cat[t.Name] = t
		}
	}
	for name, shell := range shells {
		t, ok := cat[name]
		if !ok {
			return nil, fmt.Errorf("catalog file %s.bash has no %s.toml", name, name)
		}
		t.Shell = shell
		cat[name] = t
	}
	for name, git := range gits {
		t, ok := cat[name]
		if !ok {
			return nil, fmt.Errorf("catalog file %s.gitconfig has no %s.toml", name, name)
		}
		t.Git = git
		cat[name] = t
	}
	for _, name := range slices.Sorted(maps.Keys(cat)) {
		switch t := cat[name]; {
		case t.Shell == "" && t.Order != 0:
			return nil, fmt.Errorf("catalog entry %s.toml has an order and no %s.bash", name, name)
		case t.Shell != "" && (t.Order < 1 || t.Order > 99):
			return nil, fmt.Errorf("catalog entry %s.toml: order is %d, want 1 to 99 for an entry with shell lines", name, t.Order)
		case t.Shell == "" && len(t.Keys) > 0:
			return nil, fmt.Errorf("catalog entry %s.toml has keys and no %s.bash", name, name)
		case t.Shell == "" && t.Settings != "":
			return nil, fmt.Errorf("catalog entry %s.toml has settings and no %s.bash to point the tool at them", name, name)
		}
	}
	if err := readSettings(fsys, dir, cat); err != nil {
		return nil, err
	}
	return cat, checkToolGit(cat)
}

// settingsName is the form of a settings file's name.
var settingsName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// readSettings reads the settings file of each entry that names one, from
// the folder settings of the catalog, and checks that the entry's shell
// lines point the tool at it.
func readSettings(fsys fs.FS, dir string, cat catalog) error {
	files := map[string][]byte{}
	entries, err := fs.ReadDir(fsys, path.Join(dir, settingsDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, entry := range entries {
		data, err := fs.ReadFile(fsys, path.Join(dir, settingsDir, entry.Name()))
		if err != nil {
			return err
		}
		files[entry.Name()] = data
	}
	owner := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(cat)) {
		t := cat[name]
		if t.Settings == "" {
			continue
		}
		fail := func(format string, args ...any) error {
			return fmt.Errorf("catalog entry %s.toml: settings is %q: %s", name, t.Settings, fmt.Sprintf(format, args...))
		}
		data, ok := files[t.Settings]
		switch {
		case !settingsName.MatchString(t.Settings):
			return fail("want a plain file name")
		case slices.Contains(lodgeDirFiles, t.Settings):
			return fail("that is a file of Lodge's own")
		case owner[t.Settings] != "":
			return fail("%s.toml has that file too", owner[t.Settings])
		case !ok:
			return fail("the catalog has no %s/%s", settingsDir, t.Settings)
		case !strings.HasPrefix(string(data), settingsHeader):
			return fail("the file does not start with %q", settingsHeader)
		case !strings.Contains(t.Shell, "/"+lodgeDir+"/"+t.Settings):
			return fail("%s.bash does not point the tool at ~/%s/%s", name, lodgeDir, t.Settings)
		}
		if path.Ext(t.Settings) == ".toml" {
			var parsed map[string]any
			if err := toml.Unmarshal(data, &parsed); err != nil {
				return fail("the file is not valid TOML: %v", err)
			}
		}
		owner[t.Settings] = name
		t.SettingsText = string(data)
		cat[name] = t
	}
	for _, file := range slices.Sorted(maps.Keys(files)) {
		if owner[file] == "" {
			return fmt.Errorf("catalog file %s/%s belongs to no entry", settingsDir, file)
		}
	}
	return nil
}

// settingsHeader starts every settings file, as each file that Lodge
// writes says that Lodge wrote it.
const settingsHeader = "# Lodge wrote this file"

// lodgeDirFiles are the files that Lodge always writes to ~/.config/lodge.
var lodgeDirFiles = []string{"shell.bash", "gitconfig", "Brewfile"}

// check validates one entry read from <file>.toml.
func (t Tool) check(file string) error {
	switch {
	case t.Name != file:
		return fmt.Errorf("name is %q, want the file's name %q", t.Name, file)
	case !toolName.MatchString(t.Name):
		return fmt.Errorf("%q is not a tool name", t.Name)
	case t.About == "":
		return errors.New("about is empty")
	case t.Package == "":
		return errors.New("package is empty")
	case t.Installer != Brew && t.Installer != Mise:
		return fmt.Errorf("installer is %q, want %q or %q", t.Installer, Brew, Mise)
	case t.Installer == Brew && t.Package != t.Name:
		// An alias of Homebrew's leads to the formula's own name, and
		// that name must find the entry (ADR-0014).
		return fmt.Errorf("package is %q, want the entry's name: an entry that Homebrew installs has the formula's own name", t.Package)
	case t.Language && t.Installer != Mise:
		return errors.New("a language is installed by mise")
	case t.Version != "" && t.Installer != Mise:
		return errors.New("only a tool that mise installs has a version")
	case !slices.ContainsFunc(Groups(), func(g Group) bool { return g.ID == t.Group }):
		return fmt.Errorf("group is %q, want one of the groups of the catalog", t.Group)
	case t.Language != (t.Group == languagesGroup):
		return fmt.Errorf("the group %s holds the languages, and only them", languagesGroup)
	}
	for i, key := range t.Keys {
		if _, ok := keySequence(key); !ok {
			return fmt.Errorf("%q is not a key: want the form Ctrl+R, Alt+C or Ctrl+Alt+E", key)
		}
		if slices.Contains(t.Keys[:i], key) {
			return fmt.Errorf("the key %s is there twice", key)
		}
	}
	return t.Guide.check()
}
