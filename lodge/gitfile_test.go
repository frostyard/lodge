package lodge

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseGitFileReadsThePlainFormat(t *testing.T) {
	const text = `# a comment
; another

[alias]
	st = status
	lg = log --oneline -20
[credential "https://example.org"]
	helper = "!f() { echo \"a \\ b\"; }; f"
[core]
pager = "less # not a comment; still not"
`
	got, err := parseGitFile(text)
	if err != nil {
		t.Fatalf("parseGitFile: %v", err)
	}
	want := []GitSetting{
		{"alias.st", "status"},
		{"alias.lg", "log --oneline -20"},
		{"credential.https://example.org.helper", `!f() { echo "a \ b"; }; f`},
		{"core.pager", "less # not a comment; still not"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("parseGitFile read\n%q, want\n%q", got, want)
	}
	if got, err := parseGitFile(""); err != nil || len(got) != 0 {
		t.Fatalf("parseGitFile of an empty file: %q, %v", got, err)
	}
}

// TestParseGitFileRefusesWhatItDoesNotRead holds the parts of Git's format
// that mean something else to Git than their text says.
func TestParseGitFileRefusesWhatItDoesNotRead(t *testing.T) {
	for name, tc := range map[string]struct{ text, want string }{
		"a setting before the first section": {"st = status\n", "line 1: a setting before the first section"},
		"a section with a dot":               {"[alias.x]\n\tst = status\n", "line 1: not a section that Lodge reads"},
		"a subsection with a quote in it":    {"[url \"a\\\"b\"]\n\tx = y\n", "line 1: not a section that Lodge reads"},
		"a key without a value":              {"[core]\n\tbare\n", "line 2: not a `key = value` line"},
		"a key with an underscore":           {"[core]\n\tmy_key = 1\n", "line 2: not a `key = value` line"},
		"a comment after a bare value":       {"[core]\n\tpager = less # mine\n", "line 2: not a value that Lodge reads"},
		"a semicolon in a bare value":        {"[alias]\n\tx = !a; b\n", "line 2: not a value that Lodge reads"},
		"a backslash in a bare value":        {"[core]\n\teditor = a\\tb\n", "line 2: not a value that Lodge reads"},
		"a quote inside a bare value":        {"[alias]\n\tx = log --format=\"%h\"\n", "line 2: not a value that Lodge reads"},
		"a quote that is not closed":         {"[core]\n\tpager = \"less\n", "line 2: not a value that Lodge reads"},
		"a lone quote":                       {"[core]\n\tpager = \"\n", "line 2: not a value that Lodge reads"},
		"a quote in the middle":              {"[core]\n\tpager = \"a\" \"b\"\n", "line 2: not a value that Lodge reads"},
		"an escape that Lodge does not read": {"[core]\n\tpager = \"a\\nb\"\n", "line 2: not a value that Lodge reads"},
		"a backslash at the end":             {"[core]\n\tpager = \"a\\\"\n", "line 2: not a value that Lodge reads"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := parseGitFile(tc.text)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("parseGitFile: %q, %v, want an error with %q", got, err, tc.want)
			}
		})
	}
}

// gitFiles returns each Git file that Lodge ships: the two sets, and the
// file of each catalog tool that has one.
func gitFiles(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{"files/git-aliases.gitconfig": gitAliases, "files/git-defaults.gitconfig": gitDefaults}
	for name, tool := range mustCatalog(t) {
		if tool.Git != "" {
			files["catalog/"+name+".gitconfig"] = tool.Git
		}
	}
	if len(files) != 4 {
		t.Fatalf("Lodge ships %d Git files, want the 2 sets and the files of gh and git-delta", len(files))
	}
	return files
}

// gitList asks Git for the settings of a file with the content text.
func gitList(t *testing.T, text string) []GitSetting {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "config", "--file", path, "--list", "-z").Output()
	if err != nil {
		t.Fatalf("git config --list: %v", err)
	}
	var settings []GitSetting
	for _, entry := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		key, value, _ := strings.Cut(entry, "\n")
		settings = append(settings, GitSetting{Key: key, Value: value})
	}
	return settings
}

// TestGitReadsLodgesGitFilesAsLodgeDoes compares what Lodge reads in each
// Git file it ships with what Git reads. Git prints a section and a key in
// lower case.
func TestGitReadsLodgesGitFilesAsLodgeDoes(t *testing.T) {
	for name, text := range gitFiles(t) {
		got, err := parseGitFile(text)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := gitList(t, text)
		if len(got) != len(want) {
			t.Fatalf("%s: Lodge reads %d settings and Git %d:\n%q\n%q", name, len(got), len(want), got, want)
		}
		for i := range got {
			if !strings.EqualFold(got[i].Key, want[i].Key) || got[i].Value != want[i].Value {
				t.Errorf("%s: Lodge reads %q and Git %q", name, got[i], want[i])
			}
		}
	}
}

// TestTheGitSetsHoldWhatTheDocsSay pins the two sets (ADR-0014). A change
// here is a change to the spec and to what `lodge git` shows.
func TestTheGitSetsHoldWhatTheDocsSay(t *testing.T) {
	lines := func(text string) []string {
		settings, err := parseGitFile(text)
		if err != nil {
			t.Fatal(err)
		}
		var lines []string
		for _, s := range settings {
			lines = append(lines, s.Key+" = "+s.Value)
		}
		return lines
	}
	wantDefaults := []string{
		"init.defaultBranch = main",
		"push.autoSetupRemote = true",
		"pull.rebase = true",
		"fetch.prune = true",
		"rebase.autoStash = true",
		"diff.colorMoved = zebra",
		"merge.conflictStyle = zdiff3",
	}
	if got := lines(gitDefaults); !slices.Equal(got, wantDefaults) {
		t.Fatalf("the defaults are\n%q, want\n%q", got, wantDefaults)
	}
	wantAliases := []string{
		"alias.s = status -s",
		"alias.st = status",
		"alias.d = diff",
		"alias.dc = diff --cached",
		"alias.ds = diff --stat",
		"alias.br = branch",
		"alias.branches = branch -vv",
		"alias.co = checkout",
		"alias.cob = checkout -b",
		"alias.ci = commit",
		"alias.ca = commit --amend",
		"alias.l = log --oneline -20",
		"alias.lg = log --oneline --graph --decorate -20",
		"alias.last = log -1 HEAD --stat",
		"alias.undo = reset HEAD~1 --mixed",
		"alias.unstage = reset HEAD --",
	}
	if got := lines(gitAliases); !slices.Equal(got, wantAliases) {
		t.Fatalf("the aliases are\n%q, want\n%q", got, wantAliases)
	}
}

// TestEveryAliasRunsAGitCommand asks Git for its commands. Git ignores an
// alias that has the name of one, and an alias for a command that Git does
// not have fails when a person types it.
func TestEveryAliasRunsAGitCommand(t *testing.T) {
	out, err := exec.Command("git", "--list-cmds=main").Output()
	if err != nil {
		t.Fatalf("git --list-cmds: %v", err)
	}
	commands := strings.Fields(string(out))
	settings, err := parseGitFile(gitAliases)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range settings {
		name := strings.TrimPrefix(s.Key, "alias.")
		command, _, _ := strings.Cut(s.Value, " ")
		if slices.Contains(commands, name) {
			t.Errorf("the alias %s has the name of a Git command, so Git ignores it", name)
		}
		if !slices.Contains(commands, command) {
			t.Errorf("the alias %s runs %q, which is not a Git command", name, command)
		}
	}
}

// TestNoTwoGitPartsSetOneKey holds decision 3 of ADR-0014: the two sets
// and the tools' files never set the same key, so their order in the file
// decides nothing. The defaults also leave alone what is the person's.
func TestNoTwoGitPartsSetOneKey(t *testing.T) {
	owner := map[string]string{}
	for name, text := range gitFiles(t) {
		settings, err := parseGitFile(text)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range settings {
			key := strings.ToLower(s.Key)
			if other, taken := owner[key]; taken {
				t.Errorf("%s and %s both set %s", other, name, s.Key)
			}
			owner[key] = name
			if !strings.HasPrefix(name, "files/") {
				continue
			}
			switch section := gitSectionOf(s.Key); {
			case section == "user", section == "include", section == "includeif":
				t.Errorf("%s sets %s: a set has no [%s]", name, s.Key, section)
			case key == "core.excludesfile":
				t.Errorf("%s sets %s, which switches off the person's ~/.config/git/ignore", name, s.Key)
			case (section == "alias") != (name == "files/git-aliases.gitconfig"):
				t.Errorf("%s sets %s: aliases are in the alias set, and only there", name, s.Key)
			}
		}
	}
}

func TestRenderWritesGitSettingsInTheirOrder(t *testing.T) {
	cat := mustCatalog(t)
	const header = "# Lodge wrote this file from .lodge.toml. Your own settings go in\n" +
		"# ~/.gitconfig, after the line that includes this file, so they win.\n"
	file := func(c Choices) string {
		c.Version = choicesVersion
		return render(c, cat)[srcLodgeDir+"/gitconfig"]
	}

	// Nothing chosen: the file is its two comment lines.
	if got := file(Choices{Tools: []string{"bat", "fzf"}}); got != header {
		t.Fatalf("the Git file of a setup without Git settings is\n%s", got)
	}
	// One switch brings its set and not the other.
	only := file(Choices{Git: GitChoices{Aliases: true}})
	if want := header + "\n# Git aliases\n" + gitAliases; only != want {
		t.Fatalf("the Git file with the aliases on is\n%s\nwant\n%s", only, want)
	}
	only = file(Choices{Git: GitChoices{Defaults: true}})
	if want := header + "\n# Git defaults\n" + gitDefaults; only != want {
		t.Fatalf("the Git file with the defaults on is\n%s\nwant\n%s", only, want)
	}
	// A tool's settings are there exactly while the tool is in the setup.
	only = file(Choices{Tools: []string{"bat", "gh"}})
	if want := header + "\n# gh\n" + cat["gh"].Git; only != want {
		t.Fatalf("the Git file of a setup with gh is\n%s\nwant\n%s", only, want)
	}

	all := file(Choices{
		Tools: []string{"bat", "gh", "git-delta"},
		Git:   GitChoices{Name: "A Name", Email: "a@example.org", Aliases: true, Defaults: true},
	})
	last := -1
	for _, part := range []string{
		"[user]\n\tname = \"A Name\"\n\temail = \"a@example.org\"\n",
		"\n# Git defaults\n" + gitDefaults,
		"\n# Git aliases\n" + gitAliases,
		"\n# gh\n" + cat["gh"].Git,
		"\n# git-delta\n" + cat["git-delta"].Git,
	} {
		at := strings.Index(all, part)
		if at <= last {
			t.Fatalf("the Git file does not hold this part after the one before it:\n%s\nthe file:\n%s", part, all)
		}
		last = at
	}
	// Git reads the whole file, and each part's settings in it.
	got := gitList(t, all)
	want := []GitSetting{{"user.name", "A Name"}, {"user.email", "a@example.org"}}
	for _, text := range []string{gitDefaults, gitAliases, cat["gh"].Git, cat["git-delta"].Git} {
		want = append(want, gitList(t, text)...)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("Git reads %q in the whole file, want %q", got, want)
	}
}

// TestAToolThatJoinedTheCatalogKeepsItsSetup: a setup that held gh as a
// tool outside the catalog names its installer. It still loads, and the
// files written from it have the catalog's settings (ADR-0014).
func TestAToolThatJoinedTheCatalogKeepsItsSetup(t *testing.T) {
	cat := mustCatalog(t)
	choices, err := parseChoices([]byte("version = 1\ntools = [\"gh\", \"ripgrep\"]\n\n[installer]\ngh = \"brew\"\nripgrep = \"brew\"\n"))
	if err != nil {
		t.Fatalf("parseChoices: %v", err)
	}
	if err := choices.validate(cat); err != nil {
		t.Fatalf("validate: %v", err)
	}
	files := render(choices, cat)
	if got := files[srcLodgeDir+"/gitconfig"]; !strings.Contains(got, "\n# gh\n"+cat["gh"].Git) {
		t.Fatalf("the Git file has no settings of gh:\n%s", got)
	}
	if got := files[srcLodgeDir+"/Brewfile"]; !strings.Contains(got, "brew \"gh\"\nbrew \"ripgrep\"\n") {
		t.Fatalf("the Brewfile is\n%s", got)
	}
	if tool := choices.tool(cat, "gh"); tool.About == "" {
		t.Fatal("gh has no description: the catalog's entry is not in use")
	}
}
