package window

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// madeUpKey returns text with the shape of a private key, which chezmoi's
// scan refuses. It is put together here, so the repo holds no such text.
func madeUpKey() string {
	var body strings.Builder
	for i := range 4 {
		sum := sha256.Sum256([]byte{byte(i)})
		body.WriteString(base64.StdEncoding.EncodeToString(sum[:]) + "\n")
	}
	const dashes = "-----"
	return dashes + "BEGIN OPENSSH " + "PRIVATE KEY" + dashes + "\n" + body.String() +
		dashes + "END OPENSSH " + "PRIVATE KEY" + dashes + "\n"
}

// TestYourFilesListsTheFilesOfTheSetup opens the page: the two files that
// load Lodge's part have no button, and a file with an edit says so.
func TestYourFilesListsTheFilesOfTheSetup(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	p.write(".config/htop/htoprc", "color_scheme=0\n")
	if _, err := p.client(false).AddFile(context.Background(), ".config/htop/htoprc"); err != nil {
		t.Fatal(err)
	}
	p.write(".config/htop/htoprc", "color_scheme=6\n")
	p.look()
	tt := p.window()
	p.open(tt, "files")
	hasAll(t, tt, "3 files of yours in your setup, 1 with edits that are not saved",
		"~/.bashrc", "~/.gitconfig", "~/.config/htop/htoprc", "Has edits that are not saved.", "Save your edits")
	if _, ok := tt.Find("Take ~/.config/htop/htoprc out of your setup"); !ok {
		t.Error("the file that the person keeps has no button that takes it out")
	}
	for _, rel := range []string{".bashrc", ".gitconfig"} {
		if _, ok := tt.Find("Take ~/" + rel + " out of your setup"); ok {
			t.Errorf("~/%s loads Lodge's part, and the page offers to take it out", rel)
		}
	}
	click(t, tt, "Save your edits")
	p.done(tt)
	hasAll(t, tt, "Saved your edits to ~/.config/htop/htoprc.", "3 files of yours in your setup")
	hasNone(t, tt, "Has edits that are not saved.")
}

// TestKeepingAndTakingOutAFile types a path with a ~, keeps the file, and
// takes it out again: the calls of `lodge add` and `lodge remove` for a
// file.
func TestKeepingAndTakingOutAFile(t *testing.T) {
	p, q := newPerson(t), newPerson(t)
	const rel = ".config/htop/htoprc"
	for _, x := range []*person{p, q} {
		x.setup("bat")
		x.write(rel, "color_scheme=0\n")
	}
	p.look()
	tt := p.window()
	p.open(tt, "files")
	typeInto(t, tt, "The file to keep", " ~/"+rel+" ")
	click(t, tt, "Keep the file in your setup")
	p.done(tt)
	hasAll(t, tt, "~/"+rel+" is in your setup.", "3 files of yours in your setup")
	if files := p.status().Files; !slices.Contains(files, rel) {
		t.Fatalf("the setup keeps %v, want %s among them", files, rel)
	}
	ctx := context.Background()
	if _, err := q.client(false).AddFile(ctx, rel); err != nil {
		t.Fatal(err)
	}
	sameSetup(t, p, q)

	click(t, tt, "Take ~/"+rel+" out of your setup")
	p.done(tt)
	hasAll(t, tt, "Took ~/"+rel+" out of your setup. The file stays on this computer.", "2 files of yours in your setup")
	if files := p.status().Files; slices.Contains(files, rel) {
		t.Fatalf("the setup still keeps %s", rel)
	}
	if got := p.read(rel); got != "color_scheme=0\n" {
		t.Errorf("the file on this computer changed:\n%s", got)
	}
	if _, err := q.client(false).RemoveFile(ctx, rel); err != nil {
		t.Fatal(err)
	}
	sameSetup(t, p, q)
}

// TestAFileWithASecretIsNotKept types the path of a file that holds a
// private key, and of one that usually holds logins.
func TestAFileWithASecretIsNotKept(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	p.write("notes/key.txt", madeUpKey())
	p.write(".netrc", "machine example.com\n")
	p.look()
	tt := p.window()
	p.open(tt, "files")
	before := p.snapshot()
	for path, want := range map[string]string{
		"~/notes/key.txt": "Take the secret out of the file, then try again.",
		"~/.netrc":        "keep a secret in a password manager",
	} {
		p.m.forms.file.Set(path)
		tt.Frame()
		click(t, tt, "Keep the file in your setup")
		p.done(tt)
		if o := p.m.outcome; o == nil || !o.Failed || !strings.Contains(o.Advice, want) {
			t.Errorf("for %s the outcome is %+v, want a refusal with %q", path, o, want)
		}
	}
	if after := p.snapshot(); after != before {
		t.Errorf("a refused file changed the home:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	entries, err := os.ReadDir(filepath.Join(p.home, ".local/share/chezmoi"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), "notes") || strings.Contains(e.Name(), "netrc") {
			t.Errorf("the setup repo holds %s", e.Name())
		}
	}
}

// TestYourFilesSaysHowAFileStands deletes one file and takes Lodge's
// entry out of another.
func TestYourFilesSaysHowAFileStands(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	if err := os.Remove(filepath.Join(p.home, ".gitconfig")); err != nil {
		t.Fatal(err)
	}
	p.write(".bashrc", "# nothing of Lodge's\n")
	p.look()
	tt := p.window()
	p.open(tt, "files")
	hasAll(t, tt, "Gone from this computer. Home brings it back.", "Does not load Lodge's part any more.")
}

// TestADryRunOfYourFilesChangesNothing presses each control of the page in
// a window that was started with --dry-run.
func TestADryRunOfYourFilesChangesNothing(t *testing.T) {
	p := newPersonWith(t, Options{DryRun: true})
	p.setup("bat")
	ctx := context.Background()
	p.write(".config/htop/htoprc", "color_scheme=0\n")
	if _, err := p.client(false).AddFile(ctx, ".config/htop/htoprc"); err != nil {
		t.Fatal(err)
	}
	p.write(".config/htop/htoprc", "color_scheme=6\n")
	p.write(".inputrc", "set bell-style none\n")
	p.look()
	tt := p.window()
	p.open(tt, "files")
	before := p.snapshot()
	dry := func(what string) {
		t.Helper()
		p.done(tt)
		if o := p.m.outcome; o == nil || o.Failed || !strings.HasPrefix(o.Headline, "Dry run: nothing was changed.") {
			t.Errorf("after %s the outcome is %+v, want a dry run", what, o)
		}
	}
	click(t, tt, "Save your edits")
	dry("Save your edits")
	click(t, tt, "Take ~/.config/htop/htoprc out of your setup")
	dry("Take out")
	typeInto(t, tt, "The file to keep", "~/.inputrc")
	click(t, tt, "Keep the file in your setup")
	dry("Keep it")
	if after := p.snapshot(); after != before {
		t.Errorf("a dry run changed the home:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}
