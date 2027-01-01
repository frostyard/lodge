package lodge

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	sdk "github.com/frostyard/lodge/lodge"
)

func testHistory() *sdk.History {
	return &sdk.History{
		Changes: []sdk.PastChange{
			{Commit: "0123456789abcdef0123456789abcdef01234567", Subject: "Add my notes", When: time.Date(2027, 1, 1, 9, 30, 0, 0, time.UTC)},
			{Commit: "89abcdef0123456789abcdef0123456789abcdef", Subject: "Install fzf", When: time.Date(2026, 12, 31, 18, 5, 0, 0, time.UTC), ByLodge: true},
		},
		More:       true,
		CannotUndo: "Lodge did not make the last commit in your setup repo (0123456 Add my notes)",
	}
}

func TestHistoryTextListsTheChangesAndSaysWhatUndoDoes(t *testing.T) {
	var out bytes.Buffer
	if err := writeHistory(&out, testHistory()); err != nil {
		t.Fatal(err)
	}
	want := "The changes of your setup, the newest first:\n" +
		"  2027-01-01 09:30  0123456  Add my notes  (not made by Lodge)\n" +
		"  2026-12-31 18:05  89abcde  Install fzf\n" +
		"There are older changes: `lodge history --limit 0` lists all.\n" +
		"`lodge undo` does not reverse the newest: Lodge did not make the last commit in your setup repo (0123456 Add my notes).\n"
	if out.String() != want {
		t.Fatalf("the history prints\n%s\nwant\n%s", out.String(), want)
	}

	out.Reset()
	hist := testHistory()
	hist.Changes, hist.More, hist.CannotUndo = hist.Changes[1:], false, ""
	if err := writeHistory(&out, hist); err != nil {
		t.Fatal(err)
	}
	want = "The changes of your setup, the newest first:\n" +
		"  2026-12-31 18:05  89abcde  Install fzf\n" +
		"`lodge undo` reverses the newest.\n"
	if out.String() != want {
		t.Fatalf("the history prints\n%s\nwant\n%s", out.String(), want)
	}
}

func TestHistoryDocumentHasTheContractsKeys(t *testing.T) {
	data, err := json.Marshal(newHistoryDocument(testHistory()))
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"changes":[` +
		`{"commit":"0123456789abcdef0123456789abcdef01234567","subject":"Add my notes","when":"2027-01-01T09:30:00Z","by_lodge":false},` +
		`{"commit":"89abcdef0123456789abcdef0123456789abcdef","subject":"Install fzf","when":"2026-12-31T18:05:00Z","by_lodge":true}],` +
		`"more":true,"can_undo":false,"cannot_undo":"Lodge did not make the last commit in your setup repo (0123456 Add my notes)"}`
	if string(data) != want {
		t.Fatalf("the document is\n%s\nwant\n%s", data, want)
	}
	empty, err := json.Marshal(newHistoryDocument(&sdk.History{}))
	if err != nil {
		t.Fatal(err)
	}
	if string(empty) != `{"changes":[],"more":false,"can_undo":true,"cannot_undo":""}` {
		t.Fatalf("the empty document is %s", empty)
	}
}
