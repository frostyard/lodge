package lodge_test

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/frostyard/lodge/lodge"
)

const starship = ".config/starship.toml"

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

// madeUpToken returns text with the shape of a GitHub access token, which
// chezmoi's scan refuses. It is put together here, and opens nothing.
func madeUpToken() string {
	sum := sha256.Sum256([]byte("a token that Lodge's tests made up"))
	body := strings.NewReplacer("+", "a", "/", "b", "=", "c").Replace(base64.StdEncoding.EncodeToString(sum[:]))
	return "ghp" + "_" + body[:36]
}

// skipScan returns a Client for the home that skips chezmoi's scan.
func (h *home) skipScan() *lodge.Client {
	h.t.Helper()
	return h.clientWith(func(o *lodge.Options) { o.SkipSecretScan = true })
}

// chmod gives the file at rel the permissions mode, whatever the umask.
func (h *home) chmod(rel string, mode os.FileMode) {
	h.t.Helper()
	if err := os.Chmod(h.path(rel), mode); err != nil {
		h.t.Fatal(err)
	}
}

func (h *home) files() []string {
	h.t.Helper()
	st, err := h.Status(h.t.Context())
	if err != nil {
		h.t.Fatalf("Status: %v", err)
	}
	return st.Files
}

// TestAddFileKeepsAFileOfThePersons: spec rule 28.
func TestAddFileKeepsAFileOfThePersons(t *testing.T) {
	ctx := t.Context()
	a := setUp(t, "bat")
	if got, want := a.files(), []string{".bashrc", ".gitconfig"}; !slices.Equal(got, want) {
		t.Fatalf("Status.Files of a new setup = %q, want %q", got, want)
	}
	a.write(starship, "format = \"$all\"\n")

	res, err := a.AddFile(ctx, starship)
	if err != nil {
		t.Fatalf("AddFile: %v", err)
	}
	if res.File == nil || res.File.Path != starship || res.Commit == "" || res.Subject != "Keep ~/"+starship {
		t.Fatalf("AddFile reported %+v (file %+v)", res, res.File)
	}
	if trailer := a.git("log", "-1", "--format=%(trailers:key=Lodge-Change,valueonly)"); trailer != "add "+starship {
		t.Fatalf("the commit's trailer is %q, want %q", trailer, "add "+starship)
	}
	if got, want := a.files(), []string{".bashrc", starship, ".gitconfig"}; !slices.Equal(got, want) {
		t.Fatalf("Status.Files = %q, want %q", got, want)
	}
	a.mustBeClean()

	// An absolute path names the same file, and a second AddFile has
	// nothing to do.
	if _, err := a.AddFile(ctx, a.path(starship)); !errors.Is(err, lodge.ErrNoChange) {
		t.Fatalf("a second AddFile: %v, want ErrNoChange", err)
	}

	// Save records a later edit, as it does for ~/.bashrc.
	a.appendTo(starship, "add_newline = false\n")
	st, err := a.Status(ctx)
	if err != nil || !slices.Equal(st.Unsaved, []string{starship}) {
		t.Fatalf("Status after an edit: %+v, %v, want %s unsaved", st, err, starship)
	}
	if _, err := a.Save(ctx); err != nil {
		t.Fatalf("Save: %v", err)
	}
	a.mustBeClean()

	// A folder of the person's keeps its permissions (rule 4).
	a.write("code/app/settings.toml", "a = 1\n")
	a.chmod("code", 0o750)
	if _, err := a.AddFile(ctx, "code/app/settings.toml"); err != nil {
		t.Fatalf("AddFile of a file in a folder: %v", err)
	}
	if got := a.mode("code"); got != 0o750 {
		t.Fatalf("AddFile changed the folder's permissions from 0750 to %04o", got)
	}
	a.mustBeClean()

	// A second computer gets the files.
	b := newHome(t)
	if _, err := b.Setup(ctx, lodge.SetupOptions{From: a.source}); err != nil {
		t.Fatalf("Setup on the second computer: %v", err)
	}
	for _, rel := range []string{starship, "code/app/settings.toml"} {
		if got, want := b.read(rel), a.read(rel); got != want {
			t.Fatalf("%s on the second computer:\n%s\nwant\n%s", rel, got, want)
		}
	}
	b.mustBeClean()
}

// TestAddFileRefusesAFileThatHoldsASecret: spec rule 29.
func TestAddFileRefusesAFileThatHoldsASecret(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	byName := []string{
		".ssh/id_ed25519", ".ssh/work", ".netrc", ".git-credentials", ".config/gh/hosts.yml",
		".gnupg/pubring.kbx", ".gnupg/private-keys-v1.d/key.conf", ".aws/credentials", ".kube/config", ".docker/config.json",
		".env", "code/app/.env.local", "certs/server.pem", "certs/server.key", "keys/id_rsa",
		".bash_history", ".local/share/atuin/history.db", ".password-store/mail.gpg",
		".mozilla/firefox/profiles.ini",
	}
	for _, rel := range byName {
		h.write(rel, "nothing secret, but the name says otherwise\n")
	}
	h.write("notes/key.txt", madeUpKey())
	before := h.everything()

	for _, rel := range byName {
		for _, c := range []*lodge.Client{h.Client, h.dry()} {
			var secret *lodge.SecretFileError
			_, err := c.AddFile(ctx, rel)
			if !errors.As(err, &secret) || secret.Path != rel || secret.Kind == "" {
				t.Fatalf("AddFile(%s): %v, want a SecretFileError that says what the file holds", rel, err)
			}
		}
	}
	for _, c := range []*lodge.Client{h.Client, h.dry()} {
		var secret *lodge.SecretFileError
		_, err := c.AddFile(ctx, "notes/key.txt")
		if !errors.As(err, &secret) || secret.Kind != "" || !strings.HasPrefix(secret.Found, "line 1: ") {
			t.Fatalf("AddFile of a file with a private key in it: %v, want a SecretFileError from chezmoi's scan", err)
		}
	}
	if after := h.everything(); after != before {
		t.Fatalf("a refused AddFile changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}

	// SkipSecretScan lets a file past the scan, and not past its name.
	var secret *lodge.SecretFileError
	if _, err := h.skipScan().AddFile(ctx, ".ssh/id_ed25519"); !errors.As(err, &secret) || secret.Kind == "" {
		t.Fatalf("AddFile of a private key without the scan: %v, want a SecretFileError for its name", err)
	}
	if after := h.everything(); after != before {
		t.Fatalf("a refused AddFile changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if _, err := h.skipScan().AddFile(ctx, "notes/key.txt"); err != nil {
		t.Fatalf("AddFile without the scan: %v", err)
	}

	// The names in ~/.ssh that hold no private key are kept.
	for _, rel := range []string{".ssh/config", ".ssh/id_ed25519.pub", ".ssh/known_hosts", ".ssh/config.d/work", ".gnupg/gpg.conf"} {
		h.write(rel, "Host example\n")
		h.chmod(rel, 0o600)
		if _, err := h.AddFile(ctx, rel); err != nil {
			t.Fatalf("AddFile(%s): %v", rel, err)
		}
	}
	h.mustBeClean()
}

// TestSaveRefusesAFileThatHoldsASecret: spec rule 29. `chezmoi re-add`
// records a secret and only warns.
func TestSaveRefusesAFileThatHoldsASecret(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat")
	h.write(starship, "format = \"$all\"\n")
	if _, err := h.AddFile(ctx, starship); err != nil {
		t.Fatalf("AddFile: %v", err)
	}
	h.appendTo(starship, "add_newline = false\n")
	h.appendTo(".bashrc", "export GITHUB_TOKEN="+madeUpToken()+"\n")
	line := strings.Count(h.read(".bashrc"), "\n")
	before := h.everything()

	for _, c := range []*lodge.Client{h.Client, h.dry()} {
		var secret *lodge.SecretFileError
		_, err := c.Save(ctx)
		if !errors.As(err, &secret) || secret.Path != ".bashrc" || !strings.HasPrefix(secret.Found, fmt.Sprintf("line %d: ", line)) {
			t.Fatalf("Save: %v, want a SecretFileError for line %d of .bashrc", err, line)
		}
	}
	if after := h.everything(); after != before {
		t.Fatalf("a refused Save changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}

	res, err := h.skipScan().Save(ctx)
	if err != nil || !slices.Equal(res.Saved, []string{".bashrc", starship}) {
		t.Fatalf("Save without the scan: %+v, %v", res, err)
	}
	h.mustBeClean()
}

// TestSetupRefusesASecretInThePersonsFile: spec rule 29. A new setup takes
// ~/.bashrc and ~/.gitconfig into the repo.
func TestSetupRefusesASecretInThePersonsFile(t *testing.T) {
	ctx := t.Context()
	for _, rel := range []string{".bashrc", ".gitconfig"} {
		t.Run(rel, func(t *testing.T) {
			h := newHome(t)
			h.write(".bashrc", "# mine\n")
			h.write(".gitconfig", "[user]\n\tname = Your Name\n")
			h.appendTo(rel, "# token = "+madeUpToken()+"\n")
			before, bashrc, gitconfig := h.everything(), h.read(".bashrc"), h.read(".gitconfig")

			opts := lodge.SetupOptions{Tools: []string{"bat"}}
			// The dry run comes first: it takes no lock, and the real
			// call leaves its empty lock file.
			for _, c := range []*lodge.Client{h.dry(), h.Client} {
				var secret *lodge.SecretFileError
				_, err := c.Setup(ctx, opts)
				if !errors.As(err, &secret) || secret.Path != rel || secret.Found == "" {
					t.Fatalf("Setup: %v, want a SecretFileError for %s", err, rel)
				}
				if c != h.Client {
					if after := h.everything(); after != before {
						t.Fatalf("a refused dry run of Setup changed something:\nbefore:\n%s\nafter:\n%s", before, after)
					}
				}
			}
			if h.read(".bashrc") != bashrc || h.read(".gitconfig") != gitconfig {
				t.Fatal("a refused Setup changed the person's files")
			}
			for _, made := range []string{".local/share", ".config"} {
				if h.exists(made) {
					t.Fatalf("a refused Setup created ~/%s", made)
				}
			}

			if _, err := h.skipScan().Setup(ctx, opts); err != nil {
				t.Fatalf("Setup without the scan: %v", err)
			}
			h.mustBeClean()
		})
	}
}

// TestAddFileRefusesWhatIsNotAFileOfThePersons: spec rule 30.
func TestAddFileRefusesWhatIsNotAFileOfThePersons(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat")
	h.write("big.bin", strings.Repeat("x", 1<<20+1))
	h.write("folder/inside.toml", "a = 1\n")
	h.write(".config/chezmoi/extra.toml", "# not Lodge's to keep\n")
	h.write(".ssh/config", "Host example\n")
	h.chmod(".ssh/config", 0o644)
	if err := os.Symlink(".bashrc", h.path("link")); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filepath.Dir(h.dir), "outside.toml")
	if err := os.WriteFile(outside, []byte("a = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := h.everything()

	for path, want := range map[string]string{
		"":                                 "name a file",
		".config/lodge/shell.bash":         "~/.config/lodge/shell.bash is a file that Lodge writes",
		".config/mise/conf.d/lodge.toml":   "is a file that Lodge writes",
		".local/share/chezmoi/.lodge.toml": "belongs to Lodge or chezmoi",
		".config/chezmoi/extra.toml":       "belongs to Lodge or chezmoi",
		".local/state/lodge/lock":          "belongs to Lodge or chezmoi",
		"folder":                           "is a folder",
		"link":                             "is a link",
		"no/such/file":                     "there is no file at ~/no/such/file",
		"big.bin":                          "settings files of at most",
		".ssh/config":                      "has permissions 0644",
		outside:                            "is not a file in your home directory",
		"../outside.toml":                  "is not a file in your home directory",
		"folder/in\x07side.toml":           "control character",
	} {
		for _, c := range []*lodge.Client{h.Client, h.dry()} {
			_, err := c.AddFile(ctx, path)
			if err == nil || !strings.Contains(err.Error(), want) || errors.Is(err, lodge.ErrNoChange) {
				t.Fatalf("AddFile(%q): %v, want an error that says %q", path, err, want)
			}
		}
	}
	if after := h.everything(); after != before {
		t.Fatalf("a refused AddFile changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// TestAddFileSaysWhenThePermissionsChange: spec rule 31. chezmoi gives a
// file the permissions that its name in the repo and the umask leave.
func TestAddFileSaysWhenThePermissionsChange(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	// A file created with every permission has what the umask leaves.
	if err := os.WriteFile(h.path("plain.toml"), []byte("a = 1\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	plain := h.mode("plain.toml")

	// 0604 is no permission that chezmoi gives under any umask.
	h.write("odd.toml", "a = 1\n")
	h.chmod("odd.toml", 0o604)
	res, err := h.AddFile(ctx, "odd.toml")
	if err != nil {
		t.Fatalf("AddFile: %v", err)
	}
	if res.File.Before != 0o604 || res.File.After != h.mode("odd.toml") || res.File.After == 0o604 {
		t.Fatalf("AddFile reported %04o to %04o, and the file has %04o: want a change from 0604",
			res.File.Before, res.File.After, h.mode("odd.toml"))
	}
	h.mustBeClean()

	// A private file stays private, and a file with the umask's
	// permissions stays as it is.
	h.write("private.toml", "a = 1\n")
	h.chmod("private.toml", 0o600)
	for rel, want := range map[string]os.FileMode{"private.toml": 0o600, "plain.toml": plain} {
		res, err := h.AddFile(ctx, rel)
		if err != nil {
			t.Fatalf("AddFile(%s): %v", rel, err)
		}
		if res.File.Before != want || res.File.After != want || h.mode(rel) != want {
			t.Fatalf("AddFile(%s) reported %04o to %04o, and the file has %04o: want %04o throughout",
				rel, res.File.Before, res.File.After, h.mode(rel), want)
		}
	}
	h.mustBeClean()
}

// TestSetupSetsThePermissionsOfThePersonsFiles: spec rule 31, for the two
// files that a new setup takes.
func TestSetupSetsThePermissionsOfThePersonsFiles(t *testing.T) {
	h := newHome(t)
	if err := os.WriteFile(h.path("plain"), nil, 0o666); err != nil {
		t.Fatal(err)
	}
	plain := h.mode("plain")
	h.write(".bashrc", "# mine\n")
	h.chmod(".bashrc", 0o604)
	h.write(".gitconfig", "[user]\n\tname = Your Name\n")
	h.chmod(".gitconfig", 0o600)

	if _, err := h.Setup(t.Context(), lodge.SetupOptions{}); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if got := h.mode(".bashrc"); got != plain {
		t.Fatalf("~/.bashrc has permissions %04o after Setup, want %04o: what the umask leaves", got, plain)
	}
	if got := h.mode(".gitconfig"); got != 0o600 {
		t.Fatalf("a private ~/.gitconfig has permissions %04o after Setup, want 0600", got)
	}
	h.mustBeClean()
}

// TestRemoveFileLeavesTheFile: spec rule 32.
func TestRemoveFileLeavesTheFile(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat")
	h.write(starship, "format = \"$all\"\n")
	if _, err := h.AddFile(ctx, starship); err != nil {
		t.Fatalf("AddFile: %v", err)
	}

	res, err := h.RemoveFile(ctx, starship)
	if err != nil {
		t.Fatalf("RemoveFile: %v", err)
	}
	if res.File == nil || res.File.Path != starship || res.Commit == "" || res.Subject != "Stop keeping ~/"+starship {
		t.Fatalf("RemoveFile reported %+v (file %+v)", res, res.File)
	}
	if got := h.read(starship); got != "format = \"$all\"\n" {
		t.Fatalf("RemoveFile changed the file: %q", got)
	}
	if got, want := h.files(), []string{".bashrc", ".gitconfig"}; !slices.Equal(got, want) {
		t.Fatalf("Status.Files = %q, want %q", got, want)
	}
	h.mustBeClean()

	if _, err := h.RemoveFile(ctx, starship); !errors.Is(err, lodge.ErrNoChange) {
		t.Fatalf("a second RemoveFile: %v, want ErrNoChange", err)
	}
	before := h.everything()
	for path, want := range map[string]string{
		".bashrc":                  "loads Lodge's file",
		".gitconfig":               "loads Lodge's file",
		".config/lodge/shell.bash": "is a file that Lodge writes",
	} {
		if _, err := h.RemoveFile(ctx, path); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("RemoveFile(%s): %v, want an error that says %q", path, err, want)
		}
	}
	if after := h.everything(); after != before {
		t.Fatalf("a refused RemoveFile changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// TestUndoReversesAFileChange: spec rule 9, for AddFile and RemoveFile.
func TestUndoReversesAFileChange(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	h.write(starship, "format = \"$all\"\n")
	kept := []string{".bashrc", starship, ".gitconfig"}
	not := []string{".bashrc", ".gitconfig"}
	step := func(what string, call func() (*lodge.Result, error), want []string) {
		t.Helper()
		if _, err := call(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if got := h.files(); !slices.Equal(got, want) {
			t.Fatalf("after %s, Status.Files = %q, want %q", what, got, want)
		}
		if got := h.read(starship); got != "format = \"$all\"\n" {
			t.Fatalf("%s changed the file: %q", what, got)
		}
		h.mustBeClean()
	}
	undo := func() (*lodge.Result, error) { return h.Undo(ctx) }
	step("AddFile", func() (*lodge.Result, error) { return h.AddFile(ctx, starship) }, kept)
	step("Undo of AddFile", undo, not)
	step("Undo of that Undo", undo, kept)
	step("RemoveFile", func() (*lodge.Result, error) { return h.RemoveFile(ctx, starship) }, not)
	step("Undo of RemoveFile", undo, kept)
}

// TestADryRunOfAFileChangeChangesNothing: spec rule 18, for AddFile and
// RemoveFile.
func TestADryRunOfAFileChangeChangesNothing(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat")
	h.write(starship, "format = \"$all\"\n")
	h.write(".config/kept.toml", "a = 1\n")
	if _, err := h.AddFile(ctx, ".config/kept.toml"); err != nil {
		t.Fatalf("AddFile: %v", err)
	}
	before := h.everything()

	res, err := h.dry().AddFile(ctx, starship)
	if err != nil || !res.DryRun || res.Commit != "" || res.File == nil || res.File.Path != starship || res.Subject != "Keep ~/"+starship {
		t.Fatalf("a dry run of AddFile: %+v, %v", res, err)
	}
	res, err = h.dry().RemoveFile(ctx, ".config/kept.toml")
	if err != nil || !res.DryRun || res.Commit != "" || res.File == nil || res.File.Path != ".config/kept.toml" {
		t.Fatalf("a dry run of RemoveFile: %+v, %v", res, err)
	}
	if after := h.everything(); after != before {
		t.Fatalf("a dry run of a file change changed something:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

func TestAddFileRefusesAFileBelowALink(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	h.write("real/app/settings.toml", "a = 1\n")
	if err := os.Symlink("real", h.path("linked")); err != nil {
		t.Fatal(err)
	}
	h.remove(".local/state/lodge/lock")
	before := fullHome(t, h.dir, nil)
	for _, c := range []*lodge.Client{h.dry(), h.Client} {
		_, err := c.AddFile(ctx, "linked/app/settings.toml")
		if err == nil || !strings.Contains(err.Error(), "~/linked is a link") {
			t.Errorf("AddFile: %v, want a refusal naming the linked parent", err)
		}
		if fullHome(t, h.dir, nil) != before {
			t.Error("AddFile changed the home or the setup repo")
		}
	}
	if _, err := h.AddFile(ctx, "real/app/settings.toml"); err != nil {
		t.Fatalf("AddFile through ordinary folders after the refusal: %v", err)
	}
}

func TestAddFileTakesAPathBelowALinkedConfig(t *testing.T) {
	for _, location := range []string{"inside", "outside"} {
		t.Run(location, func(t *testing.T) {
			ctx := t.Context()
			h := setUp(t)
			config := h.path("actual-config")
			if location == "outside" {
				config = filepath.Join(filepath.Dir(h.dir), "actual-config")
			}
			if err := os.Rename(h.path(".config"), config); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(config, h.path(".config")); err != nil {
				t.Fatal(err)
			}
			h.write(starship, "format = \"$all\"\n")
			before := fullHome(t, filepath.Dir(h.dir), nil)
			if res, err := h.dry().AddFile(ctx, starship); err != nil || !res.DryRun || res.File.Path != starship {
				t.Fatalf("dry-run AddFile below a linked ~/.config: %+v, %v", res, err)
			}
			if fullHome(t, filepath.Dir(h.dir), nil) != before {
				t.Fatal("dry-run AddFile changed the setup or link target")
			}
			mustAddFile(t, h, starship)
			if got, err := os.Readlink(h.path(".config")); err != nil || got != config {
				t.Fatalf("~/.config link = %q, %v, want %q", got, err, config)
			}
			st, err := h.Status(ctx)
			if err != nil || !st.Clean() || !slices.Contains(st.Files, starship) {
				t.Fatalf("Status: %+v, %v, want a clean setup tracking %s", st, err, starship)
			}
		})
	}
}

// TestAddFileTakesAPathThroughALinkToTheHome: on Snow, /home is a link to
// /var/home, so a person's path can reach the home by another name.
func TestAddFileTakesAPathThroughALinkToTheHome(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	h.write(starship, "format = \"$all\"\n")
	other := filepath.Join(filepath.Dir(h.dir), "other-name")
	if err := os.Symlink(h.dir, other); err != nil {
		t.Fatal(err)
	}
	res, err := h.AddFile(ctx, filepath.Join(other, filepath.FromSlash(starship)))
	if err != nil || res.File.Path != starship {
		t.Fatalf("AddFile through a link to the home: %+v, %v", res, err)
	}
	h.mustBeClean()
}

// TestStatusWritesNothingInTheRepo: `git status` takes the index lock to
// refresh the index unless it is told not to, which changes .git.
func TestStatusWritesNothingInTheRepo(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat")
	gitDir := filepath.Join(h.source, ".git")
	stamp := func() string {
		t.Helper()
		info, err := os.Stat(gitDir)
		if err != nil {
			t.Fatal(err)
		}
		return info.ModTime().String()
	}
	everything := h.everything()
	// A tracked file with a new time makes Git want to refresh its index.
	now := time.Now().Add(time.Second)
	if err := os.Chtimes(filepath.Join(h.source, ".lodge.toml"), now, now); err != nil {
		t.Fatal(err)
	}
	before := stamp()
	for range 3 {
		if _, err := h.Status(ctx); err != nil {
			t.Fatalf("Status: %v", err)
		}
	}
	if after := stamp(); after != before {
		t.Fatalf("Status changed %s: its time went from %s to %s", gitDir, before, after)
	}
	if after := h.everything(); after != everything {
		t.Fatalf("Status changed something:\nbefore:\n%s\nafter:\n%s", everything, after)
	}
}
