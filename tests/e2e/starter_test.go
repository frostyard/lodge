package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

type catalogDoc struct {
	HasSetup bool `json:"has_setup"`
	Groups   []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Tools []struct {
			Name     string   `json:"name"`
			Starter  bool     `json:"starter"`
			InSetup  bool     `json:"in_setup"`
			Keys     []string `json:"keys"`
			Settings string   `json:"settings"`
		} `json:"tools"`
	} `json:"groups"`
}

func (p *person) catalog() catalogDoc {
	p.t.Helper()
	stdout, _ := p.ok("catalog", "--json")
	var doc catalogDoc
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		p.t.Fatalf("lodge catalog --json printed something that is not one JSON document: %v\n%s", err, stdout)
	}
	return doc
}

// inSetup returns the catalog tools that the document marks as in the
// setup.
func (doc catalogDoc) inSetup() string {
	var names []string
	for _, g := range doc.Groups {
		for _, t := range g.Tools {
			if t.InSetup {
				names = append(names, t.Name)
			}
		}
	}
	return strings.Join(names, " ")
}

// TestAPersonStartsWithTheStarter: someone with no setup reads the
// catalog, starts with the starter setup and one more tool, and takes the
// prompt out again.
func TestAPersonStartsWithTheStarter(t *testing.T) {
	p := newPerson(t)
	before := p.snapshot()
	stdout, _ := p.ok("catalog")
	mustSay(t, "the catalog without a setup", stdout,
		"Lodge's catalog has 26 tools. You have no setup yet.\n",
		"\nShell\n    atuin ", "\nFiles and text\n    bat ", "\nGit\n    gh ", "\nSystem and scripts\n    btop ", "\nLanguages\n    go ",
		"starter, binds Ctrl+R, Ctrl+T and Alt+C\n", "starter, a settings file\n", "starter, Git settings\n", "from mise\n",
		"`lodge setup --starter` starts a setup with the 10 tools marked starter and Lodge's Git settings.\n")
	if doc := p.catalog(); doc.HasSetup || len(doc.Groups) != 5 || doc.inSetup() != "" {
		t.Fatalf("the catalog document without a setup = %+v", doc)
	}
	p.fails("catalog", "shell")
	if after := p.snapshot(); after != before {
		t.Fatalf("lodge catalog changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}

	stdout, _ = p.ok("setup", "--starter", "--tools", "node")
	mustSay(t, "a starter setup", stdout, "Started your setup in ~/.local/share/chezmoi.\n",
		"It has 11 tools: atuin, bat, eza, fd, fzf, gh, git-delta, node, ripgrep,\n                 starship, zoxide\n")
	if got := strings.Join(p.status().tools(), ", "); got != "atuin brew, bat brew, eza brew, fd brew, fzf brew, gh brew, git-delta brew, node mise lts, ripgrep brew, starship brew, zoxide brew" {
		t.Fatalf("the setup has %s", got)
	}
	stdout, _ = p.ok("git")
	mustSay(t, "git after a starter setup", stdout, "  Aliases   on\n  Defaults  on\n")
	mustSay(t, "the prompt settings", p.read(".config/lodge/starship.toml"), "# Lodge wrote this file", "add_newline = false")
	mustSay(t, "the shell lines", p.read(".config/lodge/shell.bash"), `export STARSHIP_CONFIG="$HOME/.config/lodge/starship.toml"`)
	if st := p.status(); !st.Clean {
		t.Fatalf("the computer does not match the starter setup: %+v", st)
	}

	stdout, _ = p.ok("catalog")
	mustSay(t, "the catalog with a setup", stdout, "Your setup has 11 of them, marked *.\n", "  * starship ", "  * node ", "    tmux ",
		"`lodge install <tool>` puts a tool in your setup")
	doc := p.catalog()
	if !doc.HasSetup || doc.inSetup() != "atuin fzf starship zoxide bat eza fd ripgrep gh git-delta node" {
		t.Fatalf("the catalog document marks %q", doc.inSetup())
	}
	for _, g := range doc.Groups {
		for _, tool := range g.Tools {
			if tool.Name == "starship" && (tool.Settings != ".config/lodge/starship.toml" || !tool.Starter || tool.Keys == nil) {
				t.Fatalf("starship in the catalog document = %+v", tool)
			}
		}
	}

	// The starter is a way to start: a setup that exists takes tools one
	// by one.
	_, stderr := p.fails("setup", "--starter")
	mustSay(t, "a second starter setup", stderr, "`lodge install <tool>` adds a tool to it")

	p.ok("remove", "starship")
	if p.exists(".config/lodge/starship.toml") {
		t.Fatal("the prompt settings are still there after the removal")
	}
	mustNotSay(t, "the shell lines", p.read(".config/lodge/shell.bash"), "STARSHIP_CONFIG")
	if got := p.catalog().inSetup(); strings.Contains(got, "starship") {
		t.Fatalf("the catalog still marks starship: %q", got)
	}
}

// TestFilesOfAnotherReleaseAreWrittenAgain: the setup repo holds other
// lines for the shell than this Lodge writes from the same choices, as
// after a new release. Status says so, and apply writes them again.
func TestFilesOfAnotherReleaseAreWrittenAgain(t *testing.T) {
	p := newPerson(t)
	p.ok("setup", "--tools", "bat")
	current := p.read(".config/lodge/shell.bash")
	p.write(".local/share/chezmoi/dot_config/exact_lodge/shell.bash", "# The lines of another release.\n")
	p.git("-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "--quiet", "-a", "-m", "Install bat", "-m", "Lodge-Change: install bat")

	stdout, _ := p.ok("status")
	mustSay(t, "status", stdout,
		"Another release of Lodge wrote these files of your setup repo, and this one writes them differently:\n  dot_config/exact_lodge/shell.bash\n",
		"`lodge apply` writes them again from your choices.\n")
	mustNotSay(t, "status", stdout, "This computer matches your setup")

	before := p.snapshot()
	stdout, _ = p.ok("apply", "--dry-run")
	mustSay(t, "a dry run of apply", stdout, "Dry run: nothing was changed.", "Would bring this computer in line with your setup.",
		"Would make this change in your setup repo: Write Lodge's files again\n", "  ~/.config/lodge/shell.bash\n")
	mustNotSay(t, "a dry run of apply", stdout, "Change ")
	if after := p.snapshot(); after != before {
		t.Fatalf("a dry run of apply changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}

	stdout, _ = p.ok("apply")
	mustSay(t, "apply", stdout, "This computer is in line with your setup.\n", "in your setup repo: Write Lodge's files again\n")
	mustNotSay(t, "apply", stdout, "`lodge undo` takes this back")
	if p.read(".config/lodge/shell.bash") != current || p.read(".local/share/chezmoi/dot_config/exact_lodge/shell.bash") != current {
		t.Fatal("the shell lines are not the ones this Lodge writes")
	}
	if st := p.status(); !st.Clean {
		t.Fatalf("the computer does not match the setup: %+v", st)
	}
	_, stderr := p.fails("undo")
	mustSay(t, "undo", stderr, "wrote Lodge's own files again and left your choices as they were")
}
