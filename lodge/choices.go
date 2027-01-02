package lodge

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/pelletier/go-toml/v2"
)

// Installers.
const (
	Brew = "brew"
	Mise = "mise"
)

// choicesVersion is the layout version this Lodge reads and writes.
const choicesVersion = 1

// Choices is the content of .lodge.toml: everything a person chose. Lodge's
// own files are generated from it and the catalog.
type Choices struct {
	Version int `toml:"version"`
	// Tools are the tools' names, sorted, each once: a catalog name, or
	// the name an installer knows a tool outside the catalog by.
	Tools []string `toml:"tools"`
	// Installer names the installer of a tool in Tools: for a catalog tool
	// when it is not the catalog's, and for every other tool.
	Installer map[string]string `toml:"installer"`
	// Versions sets the version of a tool that mise installs.
	Versions map[string]string `toml:"versions"`
	Git      GitChoices        `toml:"git"`
}

// GitChoices is the [git] table.
type GitChoices struct {
	Name  string `toml:"name"`
	Email string `toml:"email"`
	// Aliases and Defaults turn on the two sets of Git settings that ship
	// inside Lodge (ADR-0014).
	Aliases  bool `toml:"aliases"`
	Defaults bool `toml:"defaults"`
}

// toolName is what a tool's name looks like. It covers Homebrew's formula
// names, such as "python@3.13", and the short names of mise's registry.
var toolName = regexp.MustCompile(`^[a-z0-9][a-z0-9._+@-]*$`)

// ErrUnsupportedChoices marks errors in .lodge.toml that may be due to a
// newer Lodge: unrecognized keys, a higher version, an unknown catalog tool
// without an installer, or an unrecognized installer.
var ErrUnsupportedChoices = errors.New("unsupported setup choices")

type unsupportedChoiceError struct{ error }

func (unsupportedChoiceError) Unwrap() error { return ErrUnsupportedChoices }

// UnknownSettingError names the keys in .lodge.toml that this Lodge does not read.
type UnknownSettingError struct {
	Keys []string
}

func (e *UnknownSettingError) Error() string {
	if len(e.Keys) == 1 {
		return fmt.Sprintf("This Lodge does not recognize %s in %s.", e.Keys[0], choicesFile)
	}
	return fmt.Sprintf("This Lodge does not recognize these settings in %s: %s.", choicesFile, strings.Join(e.Keys, ", "))
}

func (*UnknownSettingError) Unwrap() error { return ErrUnsupportedChoices }

// parseChoices reads a .lodge.toml. A key this Lodge does not know is an
// error: writing the file back would drop it.
func parseChoices(data []byte) (Choices, error) {
	var c Choices
	if err := decodeStrict(data, &c); err != nil {
		var strict *toml.StrictMissingError
		if errors.As(err, &strict) {
			unknown := &UnknownSettingError{}
			for _, field := range strict.Errors {
				var parts []string
				for _, part := range field.Key() {
					parts = append(parts, tomlKey(part))
				}
				unknown.Keys = append(unknown.Keys, strings.Join(parts, "."))
			}
			return Choices{}, unknown
		}
		// The strict decoder stops at a type error before reporting unknown
		// keys. Check the keys independently when the TOML can still be read.
		var raw map[string]any
		if toml.Unmarshal(data, &raw) == nil {
			keys := unknownChoiceKeys(raw, reflect.TypeFor[Choices](), "")
			if len(keys) != 0 {
				return Choices{}, &UnknownSettingError{Keys: keys}
			}
		}
		return c, fmt.Errorf("read %s: %w", choicesFile, err)
	}
	return c, nil
}

func unknownChoiceKeys(table map[string]any, schema reflect.Type, prefix string) []string {
	fields := make(map[string]reflect.Type, schema.NumField())
	for i := range schema.NumField() {
		f := schema.Field(i)
		fields[strings.ToLower(f.Tag.Get("toml"))] = f.Type
	}
	var keys []string
	for _, key := range slices.Sorted(maps.Keys(table)) {
		field := fields[strings.ToLower(key)]
		path := prefix + tomlKey(key)
		if field == nil {
			keys = append(keys, path)
		} else if field.Kind() == reflect.Struct {
			// Fixed tables such as [git] have known keys; map fields such
			// as [installer] take tool names, not fixed keys.
			child, _ := table[key].(map[string]any)
			keys = append(keys, unknownChoiceKeys(child, field, path+".")...)
		}
	}
	return keys
}

// decodeStrict reads TOML into v, and fails on a key that v has no field for.
func decodeStrict(data []byte, v any) error {
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// validate checks c against the catalog and puts Tools in order.
func (c *Choices) validate(cat catalog) error {
	if c.Version != choicesVersion {
		err := fmt.Errorf("%s has version %d; this Lodge reads version %d", choicesFile, c.Version, choicesVersion)
		if c.Version > choicesVersion {
			return unsupportedChoiceError{err}
		}
		return err
	}
	slices.Sort(c.Tools)
	for i, name := range c.Tools {
		if !toolName.MatchString(name) {
			return fmt.Errorf("%q is not a tool name", name)
		}
		if i > 0 && c.Tools[i-1] == name {
			return fmt.Errorf("%s lists %s twice", choicesFile, name)
		}
		if _, ok := cat[name]; !ok && c.Installer[name] == "" {
			return unsupportedChoiceError{fmt.Errorf("%s is not in the catalog, and [installer] does not say who installs it", name)}
		}
	}
	for name, installer := range c.Installer {
		if !slices.Contains(c.Tools, name) {
			return fmt.Errorf("[installer] names %s, which is not in tools", name)
		}
		if installer != Brew && installer != Mise {
			return unsupportedChoiceError{fmt.Errorf("[installer] %s = %q: the installer is %q or %q", name, installer, Brew, Mise)}
		}
	}
	for name, version := range c.Versions {
		if !slices.Contains(c.Tools, name) {
			return fmt.Errorf("[versions] names %s, which is not in tools", name)
		}
		if c.installerFor(c.tool(cat, name)) != Mise {
			return fmt.Errorf("[versions] names %s, which Homebrew installs: only mise takes a version", name)
		}
		if version == "" || hasControl(version) {
			return fmt.Errorf("[versions] %s has no usable version", name)
		}
	}
	if hasControl(c.Git.Name) || hasControl(c.Git.Email) {
		return errors.New("[git] name and email must not hold control characters")
	}
	return nil
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, unicode.IsControl)
}

// tool returns the tool called name: the catalog's entry, or a tool
// outside the catalog, which has no description and no settings and comes
// from the installer that [installer] names.
func (c *Choices) tool(cat catalog, name string) Tool {
	if t, ok := cat[name]; ok {
		return t
	}
	return Tool{Name: name, Package: name, Installer: c.Installer[name]}
}

// setInstaller records who installs the tool called name.
func (c *Choices) setInstaller(name, installer string) {
	if c.Installer == nil {
		c.Installer = map[string]string{}
	}
	c.Installer[name] = installer
}

// installerFor returns the installer of a tool in the setup: the person's
// choice, then the catalog's (ADR-0005, steps 1 and 2).
func (c *Choices) installerFor(t Tool) string {
	if installer, ok := c.Installer[t.Name]; ok {
		return installer
	}
	return t.Installer
}

// setupTools returns the tools of the choices as the setup holds them, in
// the order of their names.
func (c Choices) setupTools(cat catalog) []SetupTool {
	var tools []SetupTool
	for _, name := range c.Tools {
		tools = append(tools, c.setupTool(c.tool(cat, name)))
	}
	return tools
}

// SetupTool is a tool as a setup holds it.
type SetupTool struct {
	// Name is the tool's name in the setup.
	Name string
	// About says in a few words what the tool does. It is empty for a
	// tool outside the catalog.
	About string
	// Package is the name the installer knows the tool by.
	Package string
	// Installer is Brew or Mise.
	Installer string
	// Version is the version that mise installs. It is empty for a tool
	// from Homebrew, which installs its current version.
	Version string
}

// setupTool returns t as these choices hold it.
func (c *Choices) setupTool(t Tool) SetupTool {
	st := SetupTool{Name: t.Name, About: t.About, Package: t.Package, Installer: c.installerFor(t)}
	if st.Installer == Mise {
		st.Version = c.versionFor(t)
	}
	return st
}

// versionFor returns the version mise installs for t.
func (c *Choices) versionFor(t Tool) string {
	if v, ok := c.Versions[t.Name]; ok {
		return v
	}
	if t.Version != "" {
		return t.Version
	}
	return "latest"
}

// encode writes c as .lodge.toml. The output depends only on c, so the same
// choices always give the same bytes.
func (c *Choices) encode() []byte {
	var b strings.Builder
	b.WriteString("# Lodge wrote this file. It holds your choices; Lodge builds its other files\n")
	b.WriteString("# from it. Change it with Lodge, not by hand.\n")
	fmt.Fprintf(&b, "version = %d\n", c.Version)
	quoted := make([]string, len(c.Tools))
	for i, name := range c.Tools {
		quoted[i] = strconv.Quote(name)
	}
	fmt.Fprintf(&b, "tools = [%s]\n", strings.Join(quoted, ", "))
	writeTable(&b, "installer", c.Installer)
	writeTable(&b, "versions", c.Versions)
	// The keys of [git] are in order, like those of the other tables, and
	// a switch that is off is not written.
	var git []string
	if c.Git.Aliases {
		git = append(git, "aliases = true")
	}
	if c.Git.Defaults {
		git = append(git, "defaults = true")
	}
	if c.Git.Email != "" {
		git = append(git, "email = "+strconv.Quote(c.Git.Email))
	}
	if c.Git.Name != "" {
		git = append(git, "name = "+strconv.Quote(c.Git.Name))
	}
	if len(git) > 0 {
		fmt.Fprintf(&b, "\n[git]\n%s\n", strings.Join(git, "\n"))
	}
	return []byte(b.String())
}

// writeTable writes a table of strings with its keys in order, or nothing
// for an empty table.
func writeTable(b *strings.Builder, name string, values map[string]string) {
	if len(values) == 0 {
		return
	}
	fmt.Fprintf(b, "\n[%s]\n", name)
	for _, key := range slices.Sorted(maps.Keys(values)) {
		fmt.Fprintf(b, "%s = %s\n", tomlKey(key), strconv.Quote(values[key]))
	}
}

var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// tomlKey quotes a key that is not a bare TOML key.
func tomlKey(key string) string {
	if bareKey.MatchString(key) {
		return key
	}
	return strconv.Quote(key)
}

func (c *Client) readChoices() (Choices, error) {
	data, err := os.ReadFile(filepath.Join(c.source, choicesFile))
	if err != nil {
		return Choices{}, err
	}
	return parseChoices(data)
}

// checkSetupKeys rejects unknown settings even for changes that would not
// otherwise read the choices, such as Save. Other errors still belong to
// the normal checks for the operation (there may be no setup yet).
func (c *Client) checkSetupKeys() error {
	_, err := c.readChoices()
	var unknown *UnknownSettingError
	if errors.As(err, &unknown) {
		return err
	}
	return nil
}

// loadChoices reads and validates the setup's .lodge.toml.
func (c *Client) loadChoices(cat catalog) (Choices, error) {
	choices, err := c.readChoices()
	if err != nil {
		return choices, err
	}
	return choices, choices.validate(cat)
}
