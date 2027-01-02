package lodge

import (
	"maps"
	"slices"
	"testing"
)

// TestMergeChoicesTakesEachSidesChange gives mergeChoices the choices of
// two computers and the ones both started from.
func TestMergeChoicesTakesEachSidesChange(t *testing.T) {
	type choices struct {
		tools        []string
		installer    map[string]string
		versions     map[string]string
		name         string
		keepBashKeys bool
	}
	build := func(c choices) Choices {
		return Choices{Version: choicesVersion, Tools: c.tools, Installer: c.installer, Versions: c.versions, Git: GitChoices{Name: c.name}, KeepBashKeys: c.keepBashKeys}
	}
	base := choices{tools: []string{"bat", "node"}, versions: map[string]string{"node": "20"}, name: "A Name"}

	for _, tc := range []struct {
		name         string
		ours, theirs choices
		want         choices
		clashes      []string
	}{
		{
			name:   "nothing changed",
			ours:   base,
			theirs: base,
			want:   base,
		},
		{
			name:   "each side adds a tool",
			ours:   choices{tools: []string{"bat", "fzf", "node"}, versions: base.versions, name: base.name},
			theirs: choices{tools: []string{"bat", "node", "sk"}, installer: map[string]string{"sk": Brew}, versions: base.versions, name: base.name},
			want:   choices{tools: []string{"bat", "fzf", "node", "sk"}, installer: map[string]string{"sk": Brew}, versions: base.versions, name: base.name},
		},
		{
			name:   "one side keeps Bash keys while the other adds a tool",
			ours:   choices{tools: base.tools, versions: base.versions, name: base.name, keepBashKeys: true},
			theirs: choices{tools: []string{"bat", "fzf", "node"}, versions: base.versions, name: base.name},
			want:   choices{tools: []string{"bat", "fzf", "node"}, versions: base.versions, name: base.name, keepBashKeys: true},
		},
		{
			name:   "one side removes a tool, the other sets a version",
			ours:   choices{tools: []string{"node"}, versions: base.versions, name: base.name},
			theirs: choices{tools: base.tools, versions: map[string]string{"node": "22"}, name: base.name},
			want:   choices{tools: []string{"node"}, versions: map[string]string{"node": "22"}, name: base.name},
		},
		{
			name:   "both make the same change",
			ours:   choices{tools: []string{"node", "zoxide"}, versions: map[string]string{"node": "22"}, name: "Another"},
			theirs: choices{tools: []string{"node", "zoxide"}, versions: map[string]string{"node": "22"}, name: "Another"},
			want:   choices{tools: []string{"node", "zoxide"}, versions: map[string]string{"node": "22"}, name: "Another"},
		},
		{
			name:   "one side removes a tool with its version",
			ours:   choices{tools: []string{"bat"}, name: base.name},
			theirs: base,
			want:   choices{tools: []string{"bat"}, name: base.name},
		},
		{
			name:    "both set another version",
			ours:    choices{tools: base.tools, versions: map[string]string{"node": "22"}, name: base.name},
			theirs:  choices{tools: base.tools, versions: map[string]string{"node": "24"}, name: base.name},
			want:    choices{tools: base.tools, versions: map[string]string{"node": "22"}, name: base.name},
			clashes: []string{"the version of node"},
		},
		{
			name:    "one side removes a tool whose version the other set",
			ours:    choices{tools: []string{"bat"}, name: base.name},
			theirs:  choices{tools: base.tools, versions: map[string]string{"node": "22"}, name: base.name},
			want:    choices{tools: []string{"bat"}, name: base.name},
			clashes: []string{"the version of node"},
		},
		{
			name:    "both add a tool with another installer, and both change the name",
			ours:    choices{tools: []string{"bat", "htop", "node"}, installer: map[string]string{"htop": Brew}, versions: base.versions, name: "Here"},
			theirs:  choices{tools: []string{"bat", "htop", "node"}, installer: map[string]string{"htop": Mise}, versions: base.versions, name: "There"},
			want:    choices{tools: []string{"bat", "htop", "node"}, installer: map[string]string{"htop": Brew}, versions: base.versions, name: "Here"},
			clashes: []string{"who installs htop", "the name for Git"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, clashes := mergeChoices(build(base), build(tc.ours), build(tc.theirs))
			if !slices.Equal(clashes, tc.clashes) {
				t.Fatalf("clashes = %q, want %q", clashes, tc.clashes)
			}
			want := build(tc.want)
			if !slices.Equal(got.Tools, want.Tools) || !maps.Equal(got.Installer, want.Installer) ||
				!maps.Equal(got.Versions, want.Versions) || got.Git != want.Git || got.Version != want.Version || got.KeepBashKeys != want.KeepBashKeys {
				t.Fatalf("merged = %+v, want %+v", got, want)
			}
			// The other way round, the same choices come out when nothing
			// clashes.
			if len(tc.clashes) == 0 {
				back, _ := mergeChoices(build(base), build(tc.theirs), build(tc.ours))
				if !slices.Equal(back.Tools, got.Tools) || !maps.Equal(back.Installer, got.Installer) || !maps.Equal(back.Versions, got.Versions) || back.Git != got.Git || back.KeepBashKeys != got.KeepBashKeys {
					t.Fatalf("merged the other way round = %+v, want %+v", back, got)
				}
			}
		})
	}
}

// TestMergeChoicesTakesASwitchFromTheSideThatChangedIt goes through every
// state of a switch on the two computers and at their common start.
func TestMergeChoicesTakesASwitchFromTheSideThatChangedIt(t *testing.T) {
	for _, tc := range []struct{ base, ours, theirs, want bool }{
		{false, false, false, false},
		{false, true, false, true},
		{false, false, true, true},
		{false, true, true, true},
		{true, true, true, true},
		{true, false, true, false},
		{true, true, false, false},
		{true, false, false, false},
	} {
		// The two switches go opposite ways, so one cannot stand in for
		// the other.
		build := func(aliases bool) Choices {
			return Choices{Version: choicesVersion, Git: GitChoices{Aliases: aliases, Defaults: !aliases}}
		}
		got, clashes := mergeChoices(build(tc.base), build(tc.ours), build(tc.theirs))
		if len(clashes) != 0 || got.Git.Aliases != tc.want || got.Git.Defaults != !tc.want {
			t.Errorf("start %v, here %v, there %v: aliases %v and defaults %v with the clashes %q, want aliases %v and defaults %v",
				tc.base, tc.ours, tc.theirs, got.Git.Aliases, got.Git.Defaults, clashes, tc.want, !tc.want)
		}
	}
}
