package lodge_test

import (
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/frostyard/lodge/internal/testhome"
	"github.com/frostyard/lodge/lodge"
)

// fullHome includes the Git index, ref files, chezmoi state and Lodge lock.
// An open descriptor lets the snapshot read the fixture with mode 000
// without changing its mode (or giving the subprocess that descriptor).
func fullHome(t *testing.T, root string, unreadable *os.File) string {
	t.Helper()
	var out strings.Builder
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(&out, "%s %s", path, info.Mode())
		switch {
		case info.Mode().IsRegular():
			var data []byte
			if unreadable != nil && unreadable.Name() == path {
				data, err = io.ReadAll(io.NewSectionReader(unreadable, 0, info.Size()))
			} else {
				data, err = os.ReadFile(path)
			}
			fmt.Fprintf(&out, " %x", sha256.Sum256(data))
		case info.Mode()&fs.ModeSymlink != 0:
			var name string
			name, err = os.Readlink(path)
			fmt.Fprintf(&out, " %q", name)
		}
		out.WriteByte('\n')
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func folderRefusal(t *testing.T, path string, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), "~/"+path) || !strings.Contains(err.Error(), "move it away and try again") {
		t.Errorf("got %v, want a refusal naming ~/%s and saying how to try again", err, path)
	}
}

const shellFile = ".config/lodge/shell.bash"

func TestApplyRefusesFolderCollisions(t *testing.T) {
	for _, tc := range []struct{ name, source, path, obstacle string }{
		{"nonempty", "dot_note", ".note", ".note/keep"},
		{"empty", "dot_note", ".note", ""},
		{"unreadable member", "dot_note", ".note", ".note/keep"},
		{"link to a folder", "dot_note", ".note", "outside/keep"},
		{"Lodge's file", "", shellFile, shellFile + "/keep"},
		{"setup link", "symlink_dot_note", ".note", ".note/keep"},
		{"parent file", "dot_note/child", ".note", ".note"},
		{"extra exact folder", "", ".config/lodge/extra", ".config/lodge/extra/keep"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := setUp(t)
			if tc.source != "" {
				h.write(".local/share/chezmoi/"+tc.source, "version-from-setup\n")
				h.git("add", "--", tc.source)
				h.git("commit", "-m", "Keep a path")
			}
			if h.exists(tc.path) {
				h.remove(tc.path)
			}
			if tc.obstacle == "" {
				if err := os.Mkdir(h.path(tc.path), 0o700); err != nil {
					t.Fatal(err)
				}
			} else {
				h.write(tc.obstacle, "only copy\n")
			}
			if tc.name == "link to a folder" {
				if err := os.Symlink("outside", h.path(tc.path)); err != nil {
					t.Fatal(err)
				}
			}
			var unreadable *os.File
			if tc.name == "unreadable member" {
				var err error
				unreadable, err = os.Open(h.path(tc.obstacle))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = unreadable.Close() })
				if err := unreadable.Chmod(0); err != nil {
					t.Fatal(err)
				}
			}
			before := fullHome(t, h.dir, unreadable)
			// Check read-only calls first, so a failing apply on an old binary
			// cannot destroy the fixture before these checks run.
			ctx := t.Context()
			_, err := h.Status(ctx)
			folderRefusal(t, tc.path, err)
			for _, c := range []*lodge.Client{h.dry(), h.Client} {
				_, err := c.Apply(ctx)
				folderRefusal(t, tc.path, err)
				if fullHome(t, h.dir, unreadable) != before {
					t.Fatal("Apply changed the home")
				}
				_, err = c.Setup(ctx, lodge.SetupOptions{ReplaceExisting: true})
				folderRefusal(t, tc.path, err)
				if fullHome(t, h.dir, unreadable) != before {
					t.Fatal("Setup --replace changed the home")
				}
			}
		})
	}
}

func TestFreshSetupRefusesAPathInTheWay(t *testing.T) {
	for _, tc := range []struct{ path, obstacle string }{
		{".gitconfig", ".gitconfig/keep"},
		{shellFile, shellFile + "/keep"},
		{".config/lodge", ".config/lodge"},
		{".config", ".config"},
		{".config/lodge/extra", ".config/lodge/extra/keep"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			h := newHome(t)
			h.write(tc.obstacle, "only copy\n")
			before := fullHome(t, h.dir, nil)
			for _, c := range []*lodge.Client{h.dry(), h.Client} {
				for _, replace := range []bool{false, true} {
					_, err := c.Setup(t.Context(), lodge.SetupOptions{ReplaceExisting: replace})
					folderRefusal(t, tc.path, err)
					if fullHome(t, h.dir, nil) != before {
						t.Fatalf("Setup (replace %v) changed a fresh home", replace)
					}
				}
			}
		})
	}
}

func TestImportRefusesAFolderAndCanBeRetried(t *testing.T) {
	ctx := t.Context()
	a := setUp(t)
	a.write("note", "ours\n")
	mustAddFile(t, a, "note")
	h := newHome(t)
	h.write("note/keep", "theirs\n")
	before := fullHome(t, h.dir, nil)
	opts := lodge.SetupOptions{From: a.source}
	for _, c := range []*lodge.Client{h.dry(), h.Client} {
		for _, replace := range []bool{false, true} {
			opts.ReplaceExisting = replace
			_, err := c.Setup(ctx, opts)
			folderRefusal(t, "note", err)
			if err == nil || !strings.Contains(err.Error(), "hasn't been brought to this computer") || !strings.Contains(err.Error(), "same repo address") {
				t.Errorf("Setup from repo didn't report its state and how to retry: %v", err)
			}
			if fullHome(t, h.dir, nil) != before {
				t.Fatal("Setup from repo changed the home")
			}
		}
	}
	if err := os.Rename(h.path("note"), h.path("moved")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Setup(ctx, opts); err != nil || h.read("note") != "ours\n" || h.read("moved/keep") != "theirs\n" {
		t.Fatalf("Setup after moving the folder: %v", err)
	}
}

func mustAddFile(t *testing.T, h *home, rel string) {
	t.Helper()
	if _, err := h.AddFile(t.Context(), rel); err != nil {
		t.Fatal(err)
	}
}

func TestChangesRefuseThePathsTheyWouldApply(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		name string
		call func(*lodge.Client) (*lodge.Result, error)
	}{
		{"setup", func(c *lodge.Client) (*lodge.Result, error) { return c.Setup(ctx, lodge.SetupOptions{}) }},
		{"install", func(c *lodge.Client) (*lodge.Result, error) {
			return c.Install(ctx, "starship", lodge.InstallOptions{})
		}},
		{"remove", func(c *lodge.Client) (*lodge.Result, error) { return c.Remove(ctx, "bat") }},
		{"git", func(c *lodge.Client) (*lodge.Result, error) {
			return c.SetGit(ctx, lodge.GitOptions{Aliases: ptr(true)})
		}},
		{"undo", func(c *lodge.Client) (*lodge.Result, error) { return c.Undo(ctx) }},
		{"sync", func(c *lodge.Client) (*lodge.Result, error) { return c.Sync(ctx, lodge.SyncOptions{}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := setUp(t)
			res, err := h.Install(ctx, "bat", lodge.InstallOptions{})
			mustDo(t, res, err)
			if tc.name == "sync" {
				if _, err := h.Sync(ctx, lodge.SyncOptions{To: emptyRepo(t)}); err != nil {
					t.Fatal(err)
				}
			}
			rel := shellFile
			if tc.name == "install" {
				rel = ".config/lodge/starship.toml"
			} else {
				h.remove(rel)
			}
			h.write(rel+"/keep", "only copy\n")
			before := fullHome(t, h.dir, nil)
			for _, c := range []*lodge.Client{h.dry(), h.Client} {
				_, err := tc.call(c)
				folderRefusal(t, rel, err)
				if fullHome(t, h.dir, nil) != before {
					t.Fatal("the refused change changed the home")
				}
			}
		})
	}
}

func TestUndoRefusesAFolderAtAFileItWouldBringBack(t *testing.T) {
	h := setUp(t)
	h.write("note", "tracked once\n")
	mustAddFile(t, h, "note")
	if _, err := h.RemoveFile(t.Context(), "note"); err != nil {
		t.Fatal(err)
	}
	h.remove("note")
	h.write("note/keep", "only copy\n")
	before := fullHome(t, h.dir, nil)
	for _, c := range []*lodge.Client{h.dry(), h.Client} {
		_, err := c.Undo(t.Context())
		folderRefusal(t, "note", err)
		if fullHome(t, h.dir, nil) != before {
			t.Fatal("Undo changed the home")
		}
	}
}

func TestSyncRefusesAFolderAtAnIncomingFile(t *testing.T) {
	a, h, _ := twoComputers(t)
	a.write("note", "file from another computer\n")
	mustAddFile(t, a, "note")
	a.mustSync()
	h.write("note/keep", "only copy\n")
	before := fullHome(t, h.dir, nil)
	for _, c := range []*lodge.Client{h.dry(), h.Client} {
		_, err := c.Sync(t.Context(), lodge.SyncOptions{})
		folderRefusal(t, "note", err)
		if fullHome(t, h.dir, nil) != before {
			t.Fatal("Sync changed the home or the setup repo")
		}
	}
}

func TestAFileApprovedForRepairCannotBecomeAFolder(t *testing.T) {
	h := setUp(t)
	h.remove(shellFile)
	h.write(shellFile+"/keep", "only copy\n")
	before := h.everything()
	late := filepath.Join(t.TempDir(), "late")
	if err := os.Rename(h.path(shellFile), late); err != nil {
		t.Fatal(err)
	}
	cz, err := testhome.Chezmoi()
	if err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(t.TempDir(), "chezmoi")
	text := `#!/bin/sh
for arg do
  if [ "$arg" = apply ] && [ -d "$LODGELATE" ]; then
    mv -- "$LODGELATE" "$LODGETARGET" || exit 2
    break
  fi
done
exec "$LODGE_CHEZMOI" "$@"
`
	if err := os.WriteFile(wrapper, []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
	c := h.clientWith(func(o *lodge.Options) { o.Chezmoi = wrapper },
		"LODGELATE="+late, "LODGETARGET="+h.path(shellFile), "LODGE_CHEZMOI="+cz)
	_, err = c.Apply(t.Context())
	folderRefusal(t, shellFile, err)
	if h.everything() != before {
		t.Fatal("Apply changed the home with the late folder")
	}
}

func TestPinnedChezmoiRequiresLessInteractiveForAnUnrecordedFolder(t *testing.T) {
	cz, err := testhome.Chezmoi()
	if err != nil {
		t.Fatal(err)
	}
	for _, guard := range []bool{false, true} {
		h := newHome(t)
		h.write(".local/share/chezmoi/note", "setup file\n")
		h.write("note/keep", "only copy\n")
		args := []string{"--source", h.source, "--destination", h.dir, "apply", "--no-tty", "--error-on-conflict", "--recursive=false"}
		if guard {
			args = append(args, "--less-interactive")
		}
		cmd := exec.CommandContext(t.Context(), cz, append(args, h.path("note"))...)
		cmd.Env = append(h.env, "HOME="+h.dir)
		out, err := cmd.CombinedOutput()
		if guard {
			if err == nil || h.read("note/keep") != "only copy\n" {
				t.Fatalf("both flags did not protect the folder: %v\n%s", err, out)
			}
		} else if err != nil || h.read("note") != "setup file\n" {
			t.Fatalf("--error-on-conflict alone behaved differently: %v\n%s", err, out)
		}
	}
}

func TestLodgesFolderCanStillBeRepaired(t *testing.T) {
	h := setUp(t)
	const dir = ".config/lodge"
	mode := h.mode(dir)
	if err := os.Chmod(h.path(dir), 0o500); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Apply(t.Context()); err != nil || h.mode(dir) != mode {
		t.Fatalf("Lodge's folder mode was not repaired: %v", err)
	}
	if err := os.RemoveAll(h.path(dir)); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Apply(t.Context()); err != nil || h.mode(dir) != mode || !h.exists(shellFile) {
		t.Fatalf("Lodge's missing folder was not repaired: %v", err)
	}
}

func TestRetiredLodgesHostIDIsNotSilentlyRemoved(t *testing.T) {
	h := setUp(t)
	const rel = ".config/lodge/host-id"
	h.write(rel, "retired Lodge's host ID\n")
	before := fullHome(t, h.dir, nil)
	if _, err := h.Apply(t.Context()); err == nil || !strings.Contains(err.Error(), rel) {
		t.Fatalf("Apply did not refuse the extra file: %v", err)
	}
	if fullHome(t, h.dir, nil) != before {
		t.Fatal("Apply changed the home")
	}
	res, err := h.Setup(t.Context(), lodge.SetupOptions{ReplaceExisting: true})
	if err != nil || len(res.Backups) != 1 || res.Backups[0].Path != rel || h.exists(rel) {
		t.Fatalf("Setup --replace: %+v, %v", res, err)
	}
	if data, err := os.ReadFile(res.Backups[0].Copy); err != nil || string(data) != "retired Lodge's host ID\n" {
		t.Fatalf("host-id backup = %q, %v", data, err)
	}
}

func TestAnAlreadyMatchingFolderLinkIsLeftAlone(t *testing.T) {
	h := setUp(t)
	h.write("folder/keep", "only copy\n")
	h.write(".local/share/chezmoi/symlink_link", "folder\n")
	h.git("add", "symlink_link")
	h.git("commit", "-m", "Keep a link")
	if _, err := h.Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	before := fullHome(t, h.dir, nil)
	for _, c := range []*lodge.Client{h.dry(), h.Client} {
		if _, err := c.Apply(t.Context()); err != nil {
			t.Fatalf("Apply stopped at an unchanged link: %v", err)
		}
		if fullHome(t, h.dir, nil) != before {
			t.Fatal("Apply changed the home with a matching link")
		}
	}
}
