package lodge_test

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/frostyard/lodge/internal/testhome"
	"github.com/frostyard/lodge/lodge"
)

// home is one temporary home directory with a Client for it.
type home struct {
	t      *testing.T
	dir    string
	source string
	log    string
	env    []string
	*lodge.Client
}

// newHome returns an empty home directory whose PATH holds the stand-ins
// in place of Homebrew and mise.
func newHome(t *testing.T) *home {
	t.Helper()
	root := t.TempDir()
	h := &home{
		t:   t,
		dir: filepath.Join(root, "home"),
		log: filepath.Join(root, "installs.log"),
	}
	h.source = filepath.Join(h.dir, ".local", "share", "chezmoi")
	bin := filepath.Join(root, "bin")
	for _, dir := range []string{h.dir, bin} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := testhome.WriteStandIns(bin); err != nil {
		t.Fatal(err)
	}
	h.env = []string{"PATH=" + bin + ":/usr/bin:/bin", "LC_ALL=C", "LODGE_TEST_LOG=" + h.log, gitConfigEnv(t, root)}
	h.Client = h.client()
	return h
}

// gitConfigEnv keeps background maintenance out of snapshots that include
// Git's files. The system config override also reaches local receive-pack
// and leaves the fixture's ~/.gitconfig available to lodge.
func gitConfigEnv(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "test.gitconfig")
	const config = `[maintenance]
	auto = false
[gc]
	auto = 0
[receive]
	autogc = false
`
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	return "GIT_CONFIG_SYSTEM=" + path
}

// client returns a Client for the home with extra environment variables.
func (h *home) client(extraEnv ...string) *lodge.Client {
	h.t.Helper()
	return h.clientWith(nil, extraEnv...)
}

// clientWith returns a Client for the home whose options edit changed.
func (h *home) clientWith(edit func(*lodge.Options), extraEnv ...string) *lodge.Client {
	h.t.Helper()
	chezmoi, err := testhome.Chezmoi()
	if err != nil {
		h.t.Fatal(err)
	}
	opts := lodge.Options{Home: h.dir, Env: append(h.env[:len(h.env):len(h.env)], extraEnv...), Chezmoi: chezmoi}
	if edit != nil {
		edit(&opts)
	}
	c, err := lodge.New(opts)
	if err != nil {
		h.t.Fatal(err)
	}
	return c
}

// dry returns a Client for the home that only checks and reports.
func (h *home) dry() *lodge.Client {
	h.t.Helper()
	return h.clientWith(func(o *lodge.Options) { o.DryRun = true })
}

// everything returns what a call that changes nothing must leave alone:
// the home directory, the setup repo's last commit and the installers'
// record.
func (h *home) everything() string {
	h.t.Helper()
	snapshot, err := testhome.Snapshot(h.dir, h.log)
	if err != nil {
		h.t.Fatal(err)
	}
	return snapshot
}

func (h *home) path(rel string) string { return filepath.Join(h.dir, filepath.FromSlash(rel)) }

func (h *home) write(rel, content string) {
	h.t.Helper()
	if err := os.MkdirAll(filepath.Dir(h.path(rel)), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(h.path(rel), []byte(content), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

func (h *home) appendTo(rel, content string) {
	h.t.Helper()
	h.write(rel, h.read(rel)+content)
}

func (h *home) read(rel string) string {
	h.t.Helper()
	data, err := os.ReadFile(h.path(rel))
	if err != nil {
		h.t.Fatal(err)
	}
	return string(data)
}

func (h *home) exists(rel string) bool {
	h.t.Helper()
	_, err := os.Lstat(h.path(rel))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		h.t.Fatal(err)
	}
	return err == nil
}

func (h *home) mode(rel string) fs.FileMode {
	h.t.Helper()
	info, err := os.Lstat(h.path(rel))
	if err != nil {
		h.t.Fatal(err)
	}
	return info.Mode().Perm()
}

// privateConfig gives the home a ~/.config that only its owner can read,
// as many desktops create it.
func (h *home) privateConfig() {
	h.t.Helper()
	if err := os.Mkdir(h.path(".config"), 0o700); err != nil {
		h.t.Fatal(err)
	}
}

// installs returns what the stand-ins recorded since the last call.
func (h *home) installs() string {
	h.t.Helper()
	data, err := os.ReadFile(h.log)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(h.log, nil, 0o644); err != nil {
		h.t.Fatal(err)
	}
	return string(data)
}

// git runs git in the home's setup repo and returns its output.
func (h *home) git(args ...string) string {
	h.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", h.source, "-c", "user.name=Test", "-c", "user.email=test@example.com"}, args...)...)
	cmd.Env = append(h.env[:len(h.env):len(h.env)], "HOME="+h.dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		h.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// mustBeClean fails the test unless the home matches its setup.
func (h *home) mustBeClean() {
	h.t.Helper()
	st, err := h.Status(h.t.Context())
	if err != nil {
		h.t.Fatalf("Status: %v", err)
	}
	if !st.Clean() {
		h.t.Fatalf("the home does not match its setup: %+v", *st)
	}
}

// outsideTheSetup are the paths that differ between two computers with the
// same setup: chezmoi's state, Lodge's lock and backups, and Git's own
// files.
var outsideTheSetup = []string{
	".config/chezmoi",
	".local/state/lodge",
	".local/share/lodge",
	".local/share/chezmoi/.git",
}

// tree returns every file and directory of the home that belongs to the
// setup, with its permissions and a digest of its content.
func (h *home) tree() map[string]string {
	h.t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(h.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(h.dir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		for _, skip := range outsideTheSetup {
			if rel == skip {
				return fs.SkipDir
			}
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			out[rel] = fmt.Sprintf("dir %04o", info.Mode().Perm())
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[rel] = fmt.Sprintf("file %04o %x", info.Mode().Perm(), sha256.Sum256(data))
		return nil
	})
	if err != nil {
		h.t.Fatal(err)
	}
	return out
}
