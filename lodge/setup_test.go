package lodge_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

// allFiles includes even the lock, backups, and Git's own files. It does
// not follow links or open special files. A permission test can supply an
// already open handle to read the contents of its inaccessible file.
func allFiles(t *testing.T, root string, held *os.File) string {
	t.Helper()
	var snapshot strings.Builder
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(&snapshot, "%q %v", path, info.Mode())
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(&snapshot, " -> %q", target)
		case info.Mode().IsRegular():
			var data []byte
			if held != nil && path == held.Name() {
				original, err := held.Stat()
				if err != nil {
					return err
				}
				if !os.SameFile(info, original) {
					return fmt.Errorf("%s was replaced", path)
				}
				data = make([]byte, info.Size())
				if _, err := held.ReadAt(data, 0); err != nil {
					return err
				}
			} else if data, err = os.ReadFile(path); err != nil {
				return err
			}
			fmt.Fprintf(&snapshot, " %q", data)
		}
		snapshot.WriteByte('\n')
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot.String()
}

func TestSetupRefusesAnUnusableEntryBeforeWriting(t *testing.T) {
	for _, tc := range []struct {
		name, kind, target string
		paths              []string
		mode               fs.FileMode
	}{
		{name: "gitconfig link", paths: []string{".gitconfig"}, kind: "symbolic link", target: "other/gitconfig"},
		{name: "bashrc link", paths: []string{".bashrc"}, kind: "symbolic link", target: "other/bashrc"},
		{name: "both links", paths: []string{".bashrc", ".gitconfig"}, kind: "symbolic link", target: "other/gitconfig"},
		{name: "broken link", paths: []string{".gitconfig"}, kind: "symbolic link", target: "missing"},
		{name: "directory", paths: []string{".gitconfig"}, kind: "directory"},
		{name: "pipe", paths: []string{".bashrc"}, kind: "named pipe"},
		{name: "not writable", paths: []string{".gitconfig"}, kind: "read and write", mode: 0o400},
		{name: "not readable", paths: []string{".gitconfig"}, kind: "read and write", mode: 0o200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHome(t)
			const mine = "# mine\n"
			h.write(".bashrc", mine)
			if tc.target != "" && tc.target != "missing" {
				h.write(tc.target, mine)
			}
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			var held *os.File
			for _, rel := range tc.paths {
				path := h.path(rel)
				if h.exists(rel) {
					h.remove(rel)
				}
				switch {
				case tc.target != "":
					must(os.Symlink(tc.target, path))
				case tc.kind == "directory":
					must(os.Mkdir(path, 0o700))
				case tc.kind == "named pipe":
					must(syscall.Mkfifo(path, 0o600))
				default:
					h.write(rel, mine)
					var err error
					held, err = os.Open(path)
					must(err)
					t.Cleanup(func() { _ = held.Close() })
					must(os.Chmod(path, tc.mode))
					if rw, err := os.OpenFile(path, os.O_RDWR, 0); err == nil {
						must(rw.Close())
						t.Skip("this user can read and write despite the file mode")
					}
				}
			}
			for _, rel := range tc.paths {
				before := allFiles(t, h.dir, held)
				var first string
				clients := []*lodge.Client{h.dry(), h.Client}
				if tc.kind == "named pipe" {
					slices.Reverse(clients)
				}
				for _, c := range clients {
					for _, replace := range []bool{false, true} {
						_, err := c.Setup(t.Context(), lodge.SetupOptions{ReplaceExisting: replace})
						if after := allFiles(t, h.dir, held); before != after {
							t.Fatalf("refused Setup changed the home (error %v)\nbefore:\n%s\nafter:\n%s", err, before, after)
						}
						if err == nil {
							t.Fatal("Setup accepted an unusable entry file")
						}
						for _, part := range []string{h.path(rel), tc.kind, tc.target, "Nothing was changed.", "try again"} {
							if !strings.Contains(err.Error(), part) {
								t.Errorf("refusal %q does not contain %q", err, part)
							}
						}
						if first == "" {
							first = err.Error()
						} else if first != err.Error() {
							t.Errorf("refusal %q differs from %q", err, first)
						}
					}
				}
				h.remove(rel)
				h.write(rel, mine)
			}
			res, err := h.Setup(t.Context(), lodge.SetupOptions{})
			if err != nil || !res.Created {
				t.Fatalf("Setup after fixing the file: %+v (%v)", res, err)
			}
			if tc.target != "" && tc.target != "missing" && h.read(tc.target) != mine {
				t.Fatal("Setup changed the former link target")
			}
			h.mustBeClean()
		})
	}
}

func TestSetupKeepsTheEntryFilesByteOrderMarkFirst(t *testing.T) {
	const bom = "\ufeff"
	for _, prefix := range []string{"", bom} {
		name := "without BOM"
		if prefix != "" {
			name = "with BOM"
		}
		for _, tc := range []struct {
			name, bash, git, bashKept string
			entries                   bool
		}{
			{name: "empty"},
			{name: "no final newline", bash: "# mine", git: "[user]\n\tname = Your Name", bashKept: "# mine"},
			{name: "Snow on the first line", bash: snowsLine + "\n# mine", git: "# mine\n", bashKept: "# mine"},
			{name: "existing entries", entries: true},
		} {
			t.Run(name+"/"+tc.name, func(t *testing.T) {
				h := newHome(t)
				bashEntry, gitEntry := lodge.Entry(".bashrc"), lodge.Entry(".gitconfig")
				if tc.entries {
					h.write(".bashrc", prefix+bashEntry)
					h.write(".gitconfig", prefix+gitEntry)
				} else {
					h.write(".bashrc", prefix+tc.bash)
					h.write(".gitconfig", prefix+tc.git)
				}
				before := allFiles(t, h.dir, nil)
				dry, err := h.dry().Setup(t.Context(), lodge.SetupOptions{})
				if err != nil {
					t.Fatal(err)
				}
				for _, rel := range []string{".bashrc", ".gitconfig"} {
					if slices.Contains(dry.Would, rel) == tc.entries {
						t.Errorf("dry run lists the wrong files: %q", dry.Would)
					}
				}
				if before != allFiles(t, h.dir, nil) {
					t.Fatal("dry-run Setup changed the home")
				}
				if _, err := h.Setup(t.Context(), lodge.SetupOptions{}); err != nil {
					t.Fatal(err)
				}
				for rel, want := range map[string]string{
					".bashrc": prefix + bashEntry + tc.bashKept, ".gitconfig": prefix + gitEntry + tc.git,
				} {
					if got := h.read(rel); got != want {
						t.Errorf("%s = %q, want %q", rel, got, want)
					}
				}
				if tc.name == "no final newline" {
					if got := h.git("config", "--global", "--get", "user.name"); got != "Your Name" {
						t.Errorf("Git reads name %q, want Your Name", got)
					}
				}
				h.mustBeClean()
			})
		}
	}
}

func TestSetupBringsMainWhenTheRemoteHeadWasNeverSet(t *testing.T) {
	for _, branch := range []string{"main", "master"} {
		t.Run(branch, func(t *testing.T) {
			ctx := t.Context()
			a := setUp(t)
			repo := filepath.Join(t.TempDir(), "dotfiles.git")
			gitIn(t, t.TempDir(), "init", "--quiet", "--bare", "--initial-branch="+branch, repo)
			res, err := a.Sync(ctx, lodge.SyncOptions{To: repo})
			mustDo(t, res, err)
			before := allFiles(t, repo, nil)
			b := newHome(t)
			res, err = b.Setup(ctx, lodge.SetupOptions{From: repo})
			mustDo(t, res, err)
			if after := allFiles(t, repo, nil); before != after {
				t.Fatal("bringing a setup changed the remote repo")
			}
			if got := b.git("symbolic-ref", "--short", "HEAD"); got != "main" {
				t.Errorf("the second computer is on %q, want main", got)
			}
			if got := b.git("rev-parse", "--abbrev-ref", "main@{upstream}"); got != "origin/main" {
				t.Errorf("the second computer follows %q, want origin/main", got)
			}
			mustMatch(t, a, b)
			for _, homes := range [][2]*home{{b, a}, {a, b}} {
				from, to := homes[0], homes[1]
				from.appendTo(".bashrc", "# an edit to send\n")
				res, err := from.Save(ctx)
				subject := mustDo(t, res, err)
				rep := from.mustSync()
				if rep.Branch != "main" {
					t.Errorf("Sync used %q, want main", rep.Branch)
				}
				mustBe(t, "Sent", rep.Sent, subject)
				mustBe(t, "Received", to.mustSync().Received, subject)
				mustMatch(t, from, to)
			}
			if got := gitIn(t, repo, "symbolic-ref", "HEAD"); got != "refs/heads/"+branch {
				t.Errorf("the remote's HEAD changed to %s", got)
			}
		})
	}
}

func TestSetupRefusesAnEmptyRepo(t *testing.T) {
	repo := emptyRepo(t)
	before := allFiles(t, repo, nil)
	h := newHome(t)
	_, err := h.Setup(t.Context(), lodge.SetupOptions{From: repo})
	if err == nil || !strings.Contains(err.Error(), repo) || !strings.Contains(err.Error(), "has no commits") {
		t.Fatalf("Setup from an empty repo: %v", err)
	}
	if h.exists(".local/share/chezmoi") || h.exists(".bashrc") || h.exists(".gitconfig") {
		t.Fatal("a refused Setup left a clone or wrote an entry file")
	}
	if before != allFiles(t, repo, nil) {
		t.Fatal("Setup changed the empty repo")
	}
}

func TestSetupWithAnEmptySourceOrALinkToOne(t *testing.T) {
	for _, bring := range []bool{false, true} {
		name := "start"
		var from string
		if bring {
			name = "bring"
			from = setUp(t).source
		}
		for _, link := range []bool{false, true} {
			suffix := "/directory"
			if link {
				suffix = "/link"
			}
			t.Run(name+suffix, func(t *testing.T) {
				h := newHome(t)
				dir := h.source
				if link {
					dir = h.path("empty")
				}
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(dir, 0o750); err != nil {
					t.Fatal(err)
				}
				if link {
					if err := os.MkdirAll(filepath.Dir(h.source), 0o700); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(dir, h.source); err != nil {
						t.Fatal(err)
					}
				}
				before := allFiles(t, h.dir, nil)
				for _, c := range []*lodge.Client{h.dry(), h.Client} {
					_, err := c.Setup(t.Context(), lodge.SetupOptions{From: from})
					if link {
						if err == nil || !strings.Contains(err.Error(), h.source) || !strings.Contains(err.Error(), "symbolic link") {
							t.Errorf("Setup with a linked source: %v", err)
						}
					} else if err != nil {
						t.Fatalf("Setup with an empty directory: %v", err)
					}
					if (link || c != h.Client) && allFiles(t, h.dir, nil) != before {
						t.Fatal("Setup changed the home on a dry run or refusal")
					}
				}
				if !link {
					if got := h.mode(".local/share/chezmoi"); got != 0o750 {
						t.Errorf("the source was mode 0750, now %04o", got)
					}
					h.mustBeClean()
				}
			})
		}
	}
}
