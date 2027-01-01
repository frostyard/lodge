package e2e

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

type historyDoc struct {
	Changes []struct {
		Commit  string `json:"commit"`
		Subject string `json:"subject"`
		When    string `json:"when"`
		ByLodge bool   `json:"by_lodge"`
	} `json:"changes"`
	More       bool   `json:"more"`
	CanUndo    bool   `json:"can_undo"`
	CannotUndo string `json:"cannot_undo"`
}

func (p *person) history(args ...string) historyDoc {
	p.t.Helper()
	stdout, _ := p.ok(append([]string{"history", "--json"}, args...)...)
	var doc historyDoc
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		p.t.Fatalf("lodge history --json printed something that is not one JSON document: %v\n%s", err, stdout)
	}
	return doc
}

// TestHistoryListsTheChangesAndSaysWhatUndoDoes runs `lodge history` after
// each of three changes, and `lodge undo` where it says that undo works.
func TestHistoryListsTheChangesAndSaysWhatUndoDoes(t *testing.T) {
	p := newPerson(t)
	_, stderr := p.fails("history")
	mustSay(t, "history without a setup", stderr, "lodge setup")

	p.ok("setup", "--tools", "bat")
	doc := p.history()
	if len(doc.Changes) != 1 || doc.Changes[0].Subject != "Start the setup" || doc.CanUndo || !strings.Contains(doc.CannotUndo, "no change yet") {
		t.Fatalf("the history of a new setup is %+v", doc)
	}
	_, stderr = p.fails("undo")
	mustSay(t, "undo on a new setup", stderr, doc.CannotUndo)

	p.ok("install", "fzf")
	before := p.snapshot()
	doc = p.history()
	if len(doc.Changes) != 2 || doc.Changes[0].Subject != "Install fzf" || !doc.CanUndo || doc.CannotUndo != "" || doc.More {
		t.Fatalf("the history after an install is %+v", doc)
	}
	for _, ch := range doc.Changes {
		if len(ch.Commit) != 40 || !ch.ByLodge {
			t.Fatalf("the change %+v has no full commit, or is not Lodge's", ch)
		}
		if _, err := time.Parse(time.RFC3339, ch.When); err != nil || !strings.HasSuffix(ch.When, "Z") {
			t.Fatalf("the time %q is not RFC 3339 in UTC: %v", ch.When, err)
		}
	}
	if one := p.history("--limit", "1"); len(one.Changes) != 1 || !one.More {
		t.Fatalf("the history of 1 is %+v, want 1 change and more", one)
	}
	stdout, _ := p.ok("history")
	mustSay(t, "the history", stdout, "Install fzf", "Start the setup", "`lodge undo` reverses the newest.")
	if after := p.snapshot(); after != before {
		t.Fatalf("lodge history changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}

	p.ok("undo")
	doc = p.history()
	if len(doc.Changes) != 3 || doc.Changes[0].Subject != "Undo: Install fzf" || !doc.CanUndo {
		t.Fatalf("the history after an undo is %+v", doc)
	}
}
