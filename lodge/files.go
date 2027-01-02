package lodge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// maxFileSize is the largest file that AddFile keeps: Lodge keeps settings
// files, not data.
const maxFileSize = 1 << 20

// FileChange is a file of the person's that AddFile or RemoveFile changed
// in the setup.
type FileChange struct {
	// Path is relative to the home directory, with forward slashes.
	Path string
	// Before and After are the file's permissions on this computer before
	// and after the call. They differ when chezmoi gave the file the
	// permissions that its name in the repo and the umask leave: a file of
	// mode 0644 becomes 0664 under umask 0002.
	Before, After fs.FileMode
}

// SecretFileError means Lodge did not put a file in the setup repo, because
// a file of that name usually holds a secret (AddFile), or because
// chezmoi's scan found one in it (AddFile, Save and a new Setup). A setup
// repo can be public. Nothing was changed when it is returned.
type SecretFileError struct {
	// Path is relative to the home directory.
	Path string
	// Kind says what a file of that name usually holds, such as "an SSH
	// private key". Empty when chezmoi's scan refused the file.
	Kind string
	// Found is what chezmoi's scan reported, such as "line 1: Identified a
	// Private Key". Empty when the file's name refused it.
	// Options.SkipSecretScan lets a file past the scan.
	Found string
}

func (e *SecretFileError) Error() string {
	if e.Kind != "" {
		return fmt.Sprintf("~/%s usually holds %s, so Lodge does not keep it", e.Path, e.Kind)
	}
	return fmt.Sprintf("~/%s seems to hold a secret, so Lodge does not put it in your setup repo: %s", e.Path, e.Found)
}

// secretFiles are the files that usually hold a secret, as paths relative
// to the home directory.
var secretFiles = map[string]string{
	".netrc":                             "saved logins",
	".git-credentials":                   "saved Git logins",
	".pgpass":                            "database passwords",
	".my.cnf":                            "database passwords",
	".pypirc":                            "a package index login",
	".vault-token":                       "a Vault token",
	".docker/config.json":                "registry logins",
	".aws/credentials":                   "cloud logins",
	".kube/config":                       "cluster logins",
	".config/gh/hosts.yml":               "your GitHub login",
	".config/glab-cli/config.yml":        "your GitLab login",
	".config/hub":                        "your GitHub login",
	".config/rclone/rclone.conf":         "storage logins",
	".config/sops/age/keys.txt":          "an encryption key",
	".terraform.d/credentials.tfrc.json": "a Terraform login",
	".cargo/credentials":                 "a package index login",
	".cargo/credentials.toml":            "a package index login",
	".gem/credentials":                   "a package index login",
	".bash_history":                      "your shell history",
	".zsh_history":                       "your shell history",
	".local/share/fish/fish_history":     "your shell history",
	".config/Bitwarden CLI/data.json":    "your password manager's data",
	".config/age/keys.txt":               "an encryption key",
	".config/github-copilot/hosts.json":  "your GitHub login",
	".config/github-copilot/apps.json":   "your GitHub login",
}

// secretFolders are the folders whose files usually hold secrets.
var secretFolders = map[string]string{
	".gnupg":                 "GnuPG keys",
	".password-store":        "saved passwords",
	".local/share/keyrings":  "saved passwords",
	".local/share/atuin":     "your shell history",
	".config/gcloud":         "cloud logins",
	".azure":                 "cloud logins",
	".config/op":             "your password manager's data",
	".mozilla":               "a browser profile",
	".config/google-chrome":  "a browser profile",
	".config/chromium":       "a browser profile",
	".config/BraveSoftware":  "a browser profile",
	".config/microsoft-edge": "a browser profile",
}

// sshPublic are the names in ~/.ssh that hold no private key.
var sshPublic = []string{"config", "known_hosts", "authorized_keys", "allowed_signers"}

// secretKind says what the file at rel, a path relative to the home
// directory, usually holds when that is a secret. It returns "" for a file
// whose name says nothing.
func secretKind(rel string) string {
	if kind := secretFiles[rel]; kind != "" {
		return kind
	}
	base := path.Base(rel)
	if path.Dir(rel) == ".gnupg" && path.Ext(base) == ".conf" {
		// GnuPG's settings, such as gpg.conf and gpg-agent.conf.
		return ""
	}
	for dir, kind := range secretFolders {
		if strings.HasPrefix(rel, dir+"/") {
			return kind
		}
	}
	if strings.HasPrefix(rel, ".ssh/") {
		if slices.Contains(sshPublic, base) || strings.HasSuffix(base, ".pub") || strings.HasPrefix(rel, ".ssh/config.d/") {
			return ""
		}
		return "an SSH private key"
	}
	switch {
	case base == ".env" || strings.HasPrefix(base, ".env."):
		return "the secrets of a project"
	case slices.Contains([]string{"id_rsa", "id_dsa", "id_ecdsa", "id_ed25519"}, base):
		return "an SSH private key"
	case slices.Contains([]string{".pem", ".key", ".p12", ".pfx", ".kdbx"}, path.Ext(base)):
		return "a key or saved passwords"
	}
	return ""
}

// homePath returns the path of p relative to the home directory, with
// forward slashes. p is absolute, or relative to the home directory.
func (c *Client) homePath(p string) (string, error) {
	if p == "" {
		return "", errors.New("name a file")
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(c.home, p)
	}
	p = filepath.Clean(p)
	rel, ok := within(c.home, p)
	if !ok {
		// The home directory can be reached by another name: on Snow,
		// /home is a link to /var/home.
		dir, errDir := filepath.EvalSymlinks(filepath.Dir(p))
		home, errHome := filepath.EvalSymlinks(c.home)
		if errDir == nil && errHome == nil {
			rel, ok = within(home, filepath.Join(dir, filepath.Base(p)))
		}
	}
	if !ok {
		return "", fmt.Errorf("%s is not a file in your home directory", p)
	}
	if strings.ContainsFunc(rel, unicode.IsControl) {
		return "", fmt.Errorf("the name %q has a control character", rel)
	}
	return rel, nil
}

// within returns p relative to dir, with forward slashes, when p is inside
// dir.
func within(dir, p string) (string, bool) {
	rel, err := filepath.Rel(dir, p)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// notThePersons returns an error when rel names something that Lodge or
// chezmoi keeps for itself.
func (c *Client) notThePersons(rel string) error {
	if lodgeOwned(rel) {
		return fmt.Errorf("~/%s is a file that Lodge writes", rel)
	}
	own := []string{".config/chezmoi", filepath.ToSlash(filepath.Dir(lockFile)), filepath.ToSlash(filepath.Dir(backupDir))}
	if src, ok := within(c.home, c.source); ok {
		own = append(own, src)
	}
	for _, dir := range own {
		if rel == dir || strings.HasPrefix(rel, dir+"/") {
			return fmt.Errorf("~/%s belongs to Lodge or chezmoi", rel)
		}
	}
	return nil
}

// isManaged reports whether chezmoi manages the file at rel.
func (c *Client) isManaged(ctx context.Context, rel string) (bool, error) {
	files, err := c.managed(ctx, "files,symlinks")
	return slices.Contains(files, c.abs(rel)), err
}

// AddFile keeps a file of the person's in the setup, so the next computer
// gets it and Save records its later edits. path is absolute, or relative
// to the home directory.
//
// It keeps a regular file of at most 1 MiB in the home directory. It
// refuses a link, or a path below a linked folder the setup does not
// already hold as a directory. It returns a *SecretFileError and changes
// nothing for a file that usually holds a secret or one in which chezmoi's
// scan finds a secret;
// Options.SkipSecretScan lets a file past the scan, not past its name. It
// returns ErrNoChange for a file that is already in the setup.
//
// chezmoi sets a file's permissions from its name in the repo and the
// umask. AddFile applies the file at once, so Result.File says when its
// permissions changed.
func (c *Client) AddFile(ctx context.Context, path string) (*Result, error) {
	rel, err := c.homePath(path)
	if err != nil {
		return nil, err
	}
	// Without a setup, let begin make its usual checks and report the error.
	hasSetup, _ := c.hasSetup()
	if hasSetup {
		if err := c.checkAddParents(ctx, rel); err != nil {
			return nil, err
		}
	}
	unlock, _, err := c.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if !hasSetup {
		// A setup became available before begin checked for it.
		if err := c.checkAddParents(ctx, rel); err != nil {
			return nil, err
		}
	}

	abs := c.abs(rel)
	if err := c.notThePersons(rel); err != nil {
		return nil, err
	}
	info, err := os.Lstat(abs)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("there is no file at ~/%s", rel)
	case err != nil:
		return nil, err
	case info.Mode()&fs.ModeSymlink != 0:
		return nil, fmt.Errorf("~/%s is a link: Lodge keeps files, not links", rel)
	case info.IsDir():
		return nil, fmt.Errorf("~/%s is a folder: add its files one at a time", rel)
	case !info.Mode().IsRegular():
		return nil, fmt.Errorf("~/%s is not a regular file", rel)
	}
	if err := c.checkIgnoredTargets(ctx, rel); err != nil {
		return nil, err
	}
	managed, err := c.isManaged(ctx, rel)
	if err != nil {
		return nil, err
	}
	if managed {
		return nil, fmt.Errorf("%w: ~/%s is already in your setup", ErrNoChange, rel)
	}
	if kind := secretKind(rel); kind != "" {
		return nil, &SecretFileError{Path: rel, Kind: kind}
	}
	mode := info.Mode().Perm()
	if strings.HasPrefix(rel, ".ssh/") && !strings.HasSuffix(rel, ".pub") && mode&0o077 != 0 {
		// chezmoi would give the file the permissions the umask leaves,
		// and SSH refuses a file that the group or others can write.
		return nil, fmt.Errorf("~/%s has permissions %04o: Lodge keeps a file in ~/.ssh only when no one else can read it (0600)", rel, mode)
	}
	if info.Size() > maxFileSize {
		return nil, fmt.Errorf("~/%s has %d bytes: Lodge keeps settings files of at most %d bytes", rel, info.Size(), maxFileSize)
	}

	if err := c.scan(ctx, rel); err != nil {
		return nil, err
	}
	paths, err := c.previewSourceWrites(ctx, "add", "--secrets=ignore", "--", abs)
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("chezmoi would not write a source copy of ~/%s; check your chezmoi ignore rules", rel)
	}
	if err := c.checkIgnoredWrites(ctx, paths...); err != nil {
		return nil, err
	}

	res := &Result{
		Subject: "Keep ~/" + rel,
		File:    &FileChange{Path: rel, Before: mode, After: mode},
	}
	if c.dryRun {
		res.DryRun = true
		return res, nil
	}
	// The scan above is the check. chezmoi scans again here unless the
	// caller skipped the scan.
	secrets := "--secrets=error"
	if c.skipScan {
		secrets = "--secrets=ignore"
	}
	if _, err := c.cz(ctx, "add", secrets, abs); err != nil {
		return nil, c.secretFound(err)
	}
	copies, err := c.sourceCopies(ctx, abs)
	if err != nil {
		return nil, err
	}
	if res.Commit, err = c.commit(ctx, res.Subject, changeAdd+" "+rel, copies...); err != nil {
		return nil, err
	}
	// The file is chezmoi's now, so this computer gets the permissions
	// that every other one gets.
	if _, err := c.cz(ctx, "apply", "--less-interactive", "--error-on-conflict", "--exclude=scripts", abs); err != nil {
		return res, fmt.Errorf("apply the file: %w", err)
	}
	after, err := os.Lstat(abs)
	if err != nil {
		return res, err
	}
	res.File.After = after.Mode().Perm()
	return res, nil
}

// scan returns a *SecretFileError when chezmoi's scan finds a secret in one
// of the person's files at rels, paths relative to the home directory. A
// setup repo can be public, so Lodge puts no secret in it.
//
// The scan is a dry run of `chezmoi add`, which writes no file. It runs
// against an empty source directory outside the home directory, because a
// dry run creates the real one when it does not exist.
func (c *Client) scan(ctx context.Context, rels ...string) error {
	if c.skipScan || len(rels) == 0 {
		return nil
	}
	empty, err := os.MkdirTemp("", "lodge-scan-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(empty) }()
	args := []string{
		"--source", empty, "--destination", c.home, "--no-tty", "--no-pager", "--color=false",
		"add", "--dry-run", "--secrets=error",
	}
	for _, rel := range rels {
		args = append(args, c.abs(rel))
	}
	if _, err := c.run(ctx, c.home, nil, c.chezmoi, args...); err != nil {
		return c.secretFound(err)
	}
	return nil
}

// secretLine matches what chezmoi prints for a secret its scan found:
// "chezmoi: <path>:<line>: <what>".
var secretLine = regexp.MustCompile(`^(?:chezmoi: )?(.+):(\d+): (.+)$`)

// secretFound turns the failure of `chezmoi add --secrets=error` into a
// *SecretFileError when chezmoi's scan found a secret in a file of the home
// directory.
func (c *Client) secretFound(err error) error {
	var failed *CommandError
	if !errors.As(err, &failed) {
		return err
	}
	for line := range strings.Lines(failed.Output) {
		m := secretLine.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
		if m == nil {
			continue
		}
		rel, ok := within(c.home, m[1])
		n, convErr := strconv.Atoi(m[2])
		if ok && convErr == nil {
			return &SecretFileError{Path: rel, Found: fmt.Sprintf("line %d: %s", n, m[3])}
		}
	}
	return err
}

// RemoveFile takes a file of the person's out of the setup. The file stays
// on this computer as it is. path is absolute, or relative to the home
// directory.
//
// It returns ErrNoChange for a file that is not in the setup. It refuses
// Lodge's own files, and the two files that load them.
func (c *Client) RemoveFile(ctx context.Context, path string) (*Result, error) {
	rel, err := c.homePath(path)
	if err != nil {
		return nil, err
	}
	unlock, _, err := c.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()

	if err := c.notThePersons(rel); err != nil {
		return nil, err
	}
	if Entry(rel) != "" {
		return nil, fmt.Errorf("~/%s loads Lodge's file, so it stays in your setup", rel)
	}
	managed, err := c.isManaged(ctx, rel)
	if err != nil {
		return nil, err
	}
	if !managed {
		return nil, fmt.Errorf("%w: ~/%s is not in your setup", ErrNoChange, rel)
	}
	if err := c.checkIgnoredTargets(ctx, rel); err != nil {
		return nil, err
	}
	res := &Result{Subject: "Stop keeping ~/" + rel, File: &FileChange{Path: rel}}
	if info, err := os.Lstat(c.abs(rel)); err == nil {
		res.File.Before, res.File.After = info.Mode().Perm(), info.Mode().Perm()
	}
	if c.dryRun {
		res.DryRun = true
		return res, nil
	}
	if _, err := c.cz(ctx, "forget", "--force", c.abs(rel)); err != nil {
		return nil, err
	}
	if res.Commit, err = c.commit(ctx, res.Subject, changeForget+" "+rel); err != nil {
		return nil, err
	}
	return res, nil
}
