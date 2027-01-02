package lodge

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pelletier/go-toml/v2"
)

// TestTheCatalogsGroupsAndStarterAreTheOnesTheDocsState holds the table of
// the design: a tool that changes its group, or joins or leaves the starter
// setup, changes the table too.
func TestTheCatalogsGroupsAndStarterAreTheOnesTheDocsState(t *testing.T) {
	cat := mustCatalog(t)
	want := map[string][2][]string{
		// group: the starter tools, then the others.
		"shell":     {{"atuin", "fzf", "starship", "zoxide"}, {"direnv", "tmux"}},
		"files":     {{"bat", "eza", "fd", "ripgrep"}, {"jq", "micro", "sd", "tealdeer", "yq"}},
		"git":       {{"gh", "git-delta"}, {"glab", "lazygit"}},
		"system":    {nil, {"btop", "dust", "dysk", "just", "shellcheck", "shfmt", "xh"}},
		"languages": {nil, {"go", "node", "python"}},
	}
	var ids []string
	for _, g := range Groups() {
		ids = append(ids, g.ID)
		if g.Title == "" {
			t.Errorf("the group %s has no title", g.ID)
		}
		lists, ok := want[g.ID]
		if !ok {
			t.Errorf("the test does not know the group %s", g.ID)
			continue
		}
		var starter, others []string
		for _, name := range slices.Sorted(maps.Keys(cat)) {
			switch tool := cat[name]; {
			case tool.Group != g.ID:
			case tool.Starter:
				starter = append(starter, name)
			default:
				others = append(others, name)
			}
		}
		if !slices.Equal(starter, lists[0]) || !slices.Equal(others, lists[1]) {
			t.Errorf("the group %s has the starter tools %v and the others %v, want %v and %v", g.ID, starter, others, lists[0], lists[1])
		}
	}
	if !slices.Equal(ids, []string{"shell", "files", "git", "system", "languages"}) {
		t.Fatalf("the groups are %v", ids)
	}
	// Homebrew installs every starter tool: a new setup needs no language
	// and no version.
	for name, tool := range cat {
		if tool.Starter && tool.Installer != Brew {
			t.Errorf("the starter tool %s is installed by %s", name, tool.Installer)
		}
	}
}

func TestReadCatalogReadsAnEntrysSettingsFile(t *testing.T) {
	const settings = "# Lodge wrote this file.\n--paging=auto\n"
	fsys := fstest.MapFS{
		"catalog/bat.toml":          {Data: []byte("name = \"bat\"\nabout = \"Show a file\"\npackage = \"bat\"\ninstaller = \"brew\"\ngroup = \"files\"\norder = 5\nsettings = \"bat.conf\"\n" + exampleGuide)},
		"catalog/bat.bash":          {Data: []byte("export BAT_CONFIG_PATH=\"$HOME/.config/lodge/bat.conf\"\n")},
		"catalog/settings/bat.conf": {Data: []byte(settings)},
	}
	cat, err := readCatalog(fsys, "catalog")
	if err != nil {
		t.Fatalf("readCatalog: %v", err)
	}
	if got := cat["bat"]; got.Settings != "bat.conf" || got.SettingsText != settings {
		t.Fatalf("the entry has the settings file %q with %q", got.Settings, got.SettingsText)
	}
	choices := Choices{Version: choicesVersion, Tools: []string{"bat"}}
	if got := render(choices, cat)[srcLodgeDir+"/bat.conf"]; got != settings {
		t.Fatalf("render wrote %q for the settings file", got)
	}
}

// TestRenderWritesASettingsFileOnlyWhileItsToolIsThere holds that the
// file comes and goes with its tool, in the folder that chezmoi keeps
// exact.
func TestRenderWritesASettingsFileOnlyWhileItsToolIsThere(t *testing.T) {
	cat := mustCatalog(t)
	const src = srcLodgeDir + "/starship.toml"
	with := render(Choices{Version: choicesVersion, Tools: []string{"bat", "starship"}}, cat)
	if with[src] == "" || with[src] != cat["starship"].SettingsText {
		t.Fatalf("a setup with starship has the settings file %q", with[src])
	}
	if rel, ok := homePath(src); !ok || rel != ".config/lodge/starship.toml" {
		t.Fatalf("the settings file goes to %q", rel)
	}
	if !lodgeOwned(".config/lodge/starship.toml") {
		t.Fatal("the settings file is not one of Lodge's files")
	}
	without := render(Choices{Version: choicesVersion, Tools: []string{"bat"}}, cat)
	if _, ok := without[src]; ok {
		t.Fatal("a setup without starship has its settings file")
	}
	if strings.Contains(without[srcLodgeDir+"/shell.bash"], "starship init") {
		t.Fatal("a setup without starship has its shell lines")
	}
}

// TestStarshipsSettingsHoldWhatTheDocsSay reads the prompt settings that
// ship: a one-line prompt of plain modules, in characters that every font
// has.
func TestStarshipsSettingsHoldWhatTheDocsSay(t *testing.T) {
	text := mustCatalog(t)["starship"].SettingsText
	if !strings.HasPrefix(text, settingsHeader) {
		t.Fatalf("the file starts with %q", strings.SplitN(text, "\n", 2)[0])
	}
	var got struct {
		AddNewline bool   `toml:"add_newline"`
		Format     string `toml:"format"`
		Hostname   struct {
			SSHOnly *bool `toml:"ssh_only"`
		} `toml:"hostname"`
		Custom map[string]any `toml:"custom"`
	}
	if err := toml.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("the file is not valid TOML: %v", err)
	}
	if got.AddNewline {
		t.Error("the prompt starts with an empty line")
	}
	if strings.Contains(got.Format, "\n") {
		t.Errorf("the prompt has more than one line: %q", got.Format)
	}
	want := "$hostname$directory$git_branch$git_status$cmd_duration$python$nodejs$rust$golang$character"
	if got.Format != want {
		t.Errorf("the prompt is %q, want %q", got.Format, want)
	}
	// Starship shows the computer's name only over SSH unless a file says
	// otherwise.
	if got.Hostname.SSHOnly != nil {
		t.Error("the file sets hostname.ssh_only")
	}
	// A custom module runs a command at each prompt.
	if len(got.Custom) > 0 {
		t.Errorf("the file has custom modules: %v", got.Custom)
	}
	for _, r := range text {
		// The private use area holds the icons of patched fonts.
		if r >= 0xE000 && r <= 0xF8FF || r >= 0xF0000 {
			t.Fatalf("the file holds %U, which only a patched font has", r)
		}
	}
}

func TestMergeWouldHasEachEntryOnceAndTheScriptLast(t *testing.T) {
	for _, tc := range []struct{ a, b, want []string }{
		{nil, nil, nil},
		{[]string{".bashrc"}, nil, []string{".bashrc"}},
		{[]string{"b", InstallScript}, []string{"a", "b"}, []string{"a", "b", InstallScript}},
		{[]string{InstallScript}, []string{InstallScript, "a"}, []string{"a", InstallScript}},
	} {
		if got := mergeWould(tc.a, tc.b); !slices.Equal(got, tc.want) || (got == nil) != (tc.want == nil) {
			t.Errorf("mergeWould(%q, %q) = %q, want %q", tc.a, tc.b, got, tc.want)
		}
	}
}
