package e2e

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

// gitSays returns what Git reads for key in the person's configuration.
func (p *person) gitSays(key string) string {
	p.t.Helper()
	cmd := exec.Command("git", "config", "--get", key)
	cmd.Dir = p.home
	cmd.Env = append([]string{"GIT_CONFIG_NOSYSTEM=1"}, p.env...)
	out, err := cmd.Output()
	if err != nil {
		p.t.Fatalf("git config --get %s: %v", key, err)
	}
	return strings.TrimSuffix(string(out), "\n")
}

func TestAPersonSetsUpGit(t *testing.T) {
	p := newPerson(t)
	_, stderr := p.fails("git")
	mustSay(t, "git without a setup", stderr, "`lodge setup` starts one")
	_, stderr = p.fails("git", "--aliases", "on")
	mustSay(t, "a change to Git without a setup", stderr, "`lodge setup` starts one")

	p.ok("setup", "--tools", "bat,gh")
	before := p.snapshot()
	stdout, _ := p.ok("git")
	mustSay(t, "git", stdout,
		"Git in your setup:\n  Name      not set\n  Email     not set\n  Aliases   off\n  Defaults  off\n",
		"The aliases are off. `lodge git --aliases on` adds these 16 short names for Git commands:\n  git s         status -s\n  git st        status\n",
		"The defaults are off. `lodge git --defaults on` adds these 7 settings:\n  init.defaultBranch = main\n",
		"Your tools add:\n  gh  credential.https://github.com.helper, credential.https://gist.github.com.helper\n",
		"A line of your own in ~/.gitconfig wins over any of these.\n")
	if after := p.snapshot(); after != before {
		t.Fatalf("lodge git changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}

	// A flag takes one of two words, and the command takes no argument.
	_, stderr = p.fails("git", "--aliases", "yes")
	mustSay(t, "a switch that is neither on nor off", stderr, `--aliases takes "on" or "off", not "yes"`)
	_, stderr = p.fails("git", "--defaults", "")
	mustSay(t, "a switch without a word", stderr, `--defaults takes "on" or "off"`)
	p.fails("git", "aliases")
	if after := p.snapshot(); after != before {
		t.Fatalf("a refused lodge git changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}

	stdout, _ = p.ok("git", "--name", "A Name", "--email", "a@example.org", "--aliases", "on", "--defaults", "on")
	mustSay(t, "a change to Git", stdout,
		"Git in your setup: name A Name, email a@example.org, aliases on, defaults on.\n",
		"in your setup repo: Set the Git settings: name, email, aliases on, defaults on\n",
		"`lodge undo` takes this back.\n")
	for key, want := range map[string]string{
		"user.name": "A Name", "user.email": "a@example.org", "alias.st": "status", "init.defaultBranch": "main",
	} {
		if got := p.gitSays(key); got != want {
			t.Errorf("Git reads %s = %q, want %q", key, got, want)
		}
	}
	if st := p.status(); !st.Clean {
		t.Fatalf("status after the change = %+v, want a computer that matches its setup", st)
	}
	stdout, _ = p.ok("git")
	mustSay(t, "git after the change", stdout,
		"  Name      A Name\n  Email     a@example.org\n  Aliases   on\n  Defaults  on\n",
		"The aliases are on: 16 short names for Git commands.\n", "The defaults are on: 7 settings.\n")

	// The same values again change nothing, and an empty name clears it.
	stdout, _ = p.ok("git", "--aliases", "on", "--name", "A Name")
	mustSay(t, "the same values again", stdout, "Nothing to change: your setup has those Git settings already.")
	stdout, _ = p.ok("git", "--name", "", "--defaults", "off")
	mustSay(t, "a name cleared and a set off", stdout,
		"Git in your setup: no name, email a@example.org, aliases on, defaults off.\n",
		"Set the Git settings: name, defaults off\n")

	stdout, _ = p.ok("git", "--json")
	var doc struct {
		Name    string `json:"name"`
		Email   string `json:"email"`
		Aliases struct {
			On       bool `json:"on"`
			Settings []struct {
				Key   string `json:"key"`
				Value string `json:"value"`
			} `json:"settings"`
		} `json:"aliases"`
		Defaults struct {
			On       bool       `json:"on"`
			Settings []struct{} `json:"settings"`
		} `json:"defaults"`
		Tools []struct {
			Tool     string     `json:"tool"`
			Settings []struct{} `json:"settings"`
		} `json:"tools"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("lodge git --json: %v\n%s", err, stdout)
	}
	if doc.Name != "" || doc.Email != "a@example.org" || !doc.Aliases.On || doc.Defaults.On ||
		len(doc.Aliases.Settings) != 16 || doc.Aliases.Settings[1].Key != "alias.st" || doc.Aliases.Settings[1].Value != "status" ||
		len(doc.Defaults.Settings) != 7 || len(doc.Tools) != 1 || doc.Tools[0].Tool != "gh" || len(doc.Tools[0].Settings) != 2 {
		t.Fatalf("lodge git --json = %+v\n%s", doc, stdout)
	}

	// A change says what the setup then holds, also as a document.
	stdout, _ = p.ok("git", "--aliases", "off", "--json")
	var res struct {
		Commit  string `json:"commit"`
		Subject string `json:"subject"`
		Git     *struct {
			Email   string `json:"email"`
			Aliases struct {
				On bool `json:"on"`
			} `json:"aliases"`
		} `json:"git"`
	}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("lodge git --aliases off --json: %v\n%s", err, stdout)
	}
	if res.Commit == "" || res.Subject != "Set the Git settings: aliases off" || res.Git == nil || res.Git.Email != "a@example.org" || res.Git.Aliases.On {
		t.Fatalf("lodge git --aliases off --json = %+v\n%s", res, stdout)
	}

	stdout, _ = p.ok("undo")
	mustSay(t, "undo", stdout, "Undo: Set the Git settings: aliases off")
	if got := p.gitSays("alias.co"); got != "checkout" {
		t.Fatalf("after the undo Git reads alias.co = %q, want checkout", got)
	}
}
