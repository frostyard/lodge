package lodge

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

const starterBashDir = ".config/lodge-user/bash"

type starterBashFile struct {
	name, text string
}

// This is the order in which Bash loads the files.
var starterBash = []starterBashFile{
	{"env.bash", `# Set your environment variables and put your own programs on PATH here.
# Do not put secrets here if you keep this file in your setup.
# export PATH="$HOME/.local/bin:$PATH"
`},
	{"functions.bash", `# Define your own Bash functions here.
# Do not put secrets here if you keep this file in your setup.
# mkcd() { mkdir -p -- "$1" && cd -- "$1"; }
`},
	{"aliases.bash", `# Define your own Bash aliases here.
# Do not put secrets here if you keep this file in your setup.
# alias ll='ls -l'
`},
}

func (f starterBashFile) rel() string { return starterBashDir + "/" + f.name }

const (
	bashStateDir = ".local/state/lodge/bash-additions"
	bashPrepared = "prepared"
	bashDeclined = "declined"
	bashAccepted = "accepted"
	bashBegin    = "# Begin Lodge Bash additions"
	bashEnd      = "# End Lodge Bash additions"
)

// openBashDir walks from the home without following links below it. Use
// the returned descriptor for writes, not a second lookup by pathname.
func (c *Client) openBashDir(rel string, create bool) (*os.File, error) {
	dir, err := os.Open(c.home)
	if err != nil {
		return nil, err
	}
	for name := range strings.SplitSeq(rel, "/") {
		fd := int(dir.Fd())
		if create {
			if err := unix.Mkdirat(fd, name, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
				_ = dir.Close()
				return nil, err
			}
		}
		next, err := openBashEntry(dir, name, unix.O_RDONLY|unix.O_DIRECTORY, 0)
		_ = dir.Close()
		if err != nil {
			return nil, err
		}
		dir = next
	}
	return dir, nil
}

func openBashEntry(dir *os.File, name string, flags int, mode uint32) (*os.File, error) {
	fd, err := unix.Openat(int(dir.Fd()), name, flags|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, mode)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: filepath.Join(dir.Name(), name), Err: err}
	}
	return os.NewFile(uintptr(fd), filepath.Join(dir.Name(), name)), nil
}

func bashEntryExists(dir *os.File, name string) (bool, error) {
	var st unix.Stat_t
	err := unix.Fstatat(int(dir.Fd()), name, &st, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func markBashState(dir *os.File, name string) error {
	f, err := openBashEntry(dir, name, unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return f.Close()
}

func blockedBashDir(err error) bool {
	return errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.ELOOP)
}

// bashFilePlan names unoccupied slots. A linked or blocked directory is
// not a place Lodge can seed. The actual create uses exclusive opens too.
func (c *Client) bashFilePlan() ([]starterBashFile, error) {
	state, err := c.openBashDir(bashStateDir, false)
	switch {
	case err == nil:
		defer state.Close()
		done, err := bashEntryExists(state, bashPrepared)
		if done || err != nil {
			return nil, err
		}
	case blockedBashDir(err):
		return nil, nil
	case !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	dir, err := c.openBashDir(starterBashDir, false)
	switch {
	case blockedBashDir(err):
		return nil, nil
	case errors.Is(err, fs.ErrNotExist):
		return starterBash, nil
	case err != nil:
		return nil, err
	}
	defer dir.Close()
	files := make([]starterBashFile, 0, len(starterBash))
	for _, file := range starterBash {
		occupied, err := bashEntryExists(dir, file.name)
		if err != nil {
			return nil, err
		}
		if !occupied {
			files = append(files, file)
		}
	}
	return files, nil
}

// PrepareBashFiles seeds missing places on this computer, not in the
// repo. It doesn't restore a deleted file or change an occupied path.
func (c *Client) PrepareBashFiles(ctx context.Context) (*Result, error) {
	if err := c.checkConfig(ctx); err != nil {
		return nil, err
	}
	unlock, err := c.lockForChange()
	if err != nil {
		return nil, err
	}
	defer unlock()
	if err := c.requireSetup(); err != nil {
		return nil, err
	}
	res := &Result{DryRun: c.dryRun}
	return res, c.prepareBashFiles(ctx, res)
}

// prepareBashFiles runs under the same lock as setup and apply. Remember
// preparation before any create, so an interrupted run can't restore a
// slot the person subsequently deletes.
func (c *Client) prepareBashFiles(ctx context.Context, res *Result) error {
	files, err := c.bashFilePlan()
	if err != nil || files == nil {
		return err
	}
	// A missing personal file that the setup already holds isn't a slot
	// to seed. Let the ordinary apply and recovery rules deal with it.
	managed, err := c.managed(ctx, "all")
	if err != nil {
		return err
	}
	files = slices.DeleteFunc(slices.Clone(files), func(f starterBashFile) bool { return slices.Contains(managed, c.abs(f.rel())) })
	if c.dryRun {
		res.Would = mergeWould(res.Would, bashFileNames(files))
		return nil
	}
	dir, err := c.openBashDir(starterBashDir, true)
	if blockedBashDir(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer dir.Close()
	state, err := c.openBashDir(bashStateDir, true)
	if err != nil {
		return err
	}
	defer state.Close()
	if err := markBashState(state, bashPrepared); err != nil {
		return err
	}
	for _, f := range files {
		out, err := openBashEntry(dir, f.name, unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, writeErr := io.WriteString(out, f.text)
		if err := errors.Join(writeErr, out.Close()); err != nil {
			return err
		}
		if err := markBashState(state, f.name); err != nil {
			return err
		}
		res.BashFiles = append(res.BashFiles, f.rel())
	}
	return nil
}

func bashFileNames(files []starterBashFile) []string {
	var names []string
	for _, f := range files {
		names = append(names, f.rel())
	}
	return names
}

// BashOffer is the exact append, tied to the startup file it was read for.
// A declined offer is only for a person who explicitly asks to see it again.
type BashOffer struct {
	text     string
	before   [32]byte
	entry    fs.FileInfo
	Declined bool
}

// Text gives the bytes to show before asking for consent.
func (o *BashOffer) Text() string { return o.text }

// BashAdditions describes the local preparation or the optional append.
type BashAdditions struct {
	CanPrepare bool
	Offer      *BashOffer
}

// BashAdditions reads the local state and a safe startup file, without
// starting Bash or changing any file.
func (c *Client) BashAdditions() (BashAdditions, error) {
	files, err := c.bashFilePlan()
	if err != nil || len(files) > 0 {
		return BashAdditions{CanPrepare: len(files) > 0}, err
	}
	offer, err := c.bashOffer()
	return BashAdditions{Offer: offer}, err
}

func (c *Client) bashOffer() (*BashOffer, error) {
	state, err := c.openBashDir(bashStateDir, false)
	if errors.Is(err, fs.ErrNotExist) || blockedBashDir(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer state.Close()
	if done, err := bashEntryExists(state, bashAccepted); done || err != nil {
		return nil, err
	}
	declined, err := bashEntryExists(state, bashDeclined)
	if err != nil {
		return nil, err
	}
	dir, err := c.openBashDir(starterBashDir, false)
	if errors.Is(err, fs.ErrNotExist) || blockedBashDir(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	rc, info, data, err := c.bashStartup(unix.O_RDONLY)
	if rc == nil {
		return nil, err
	}
	defer rc.Close()
	old := string(data)
	if strings.Contains(old, bashBegin) || strings.Contains(old, "# Begin Lodge starter Bash files") {
		return nil, nil
	}
	var lines strings.Builder
	for _, f := range starterBash {
		made, err := bashEntryExists(state, f.name)
		if err != nil {
			return nil, err
		}
		if !made || strings.Contains(old, f.rel()) {
			continue
		}
		var st unix.Stat_t
		err = unix.Fstatat(int(dir.Fd()), f.name, &st, unix.AT_SYMLINK_NOFOLLOW)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if err == nil && st.Mode&unix.S_IFMT == unix.S_IFREG {
			path := "~/" + f.rel()
			if _, err := fmt.Fprintf(&lines, "  if [[ -f %[1]s && -r %[1]s ]]; then\n    . %[1]s\n  fi\n", path); err != nil {
				return nil, err
			}
		}
	}
	if lines.Len() == 0 {
		return nil, nil
	}
	prefix := "\n"
	if len(data) > 0 && data[len(data)-1] != '\n' {
		prefix = "\n\n"
	}
	return &BashOffer{entry: info, before: sha256.Sum256(data), Declined: declined,
		text: prefix + bashBegin + "\nif [[ $- == *i* ]]; then\n" + lines.String() + "fi\n" + bashEnd + "\n"}, nil
}

// bashStartup never opens through a link or reads from a special file.
// Don't change a hard link either: appending would also change its peers.
func (c *Client) bashStartup(flags int) (*os.File, fs.FileInfo, []byte, error) {
	path := c.abs(".bashrc")
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		return nil, nil, nil, nil
	}
	if err != nil {
		return nil, nil, nil, err
	}
	f, err := os.OpenFile(path, flags|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, unix.ELOOP) {
		return nil, nil, nil, nil
	}
	if err != nil {
		return nil, nil, nil, err
	}
	now, err := f.Stat()
	if err != nil || !os.SameFile(info, now) || !now.Mode().IsRegular() || now.Size() > maxFileSize {
		_ = f.Close()
		return nil, nil, nil, err
	}
	var st unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &st); err != nil || st.Nlink != 1 {
		_ = f.Close()
		return nil, nil, nil, err
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil || len(data) > maxFileSize || strings.IndexByte(string(data), 0) >= 0 {
		_ = f.Close()
		return nil, nil, nil, err
	}
	return f, now, data, nil
}

// AnswerBashAdditions records a decision. Only an affirmative answer for
// the startup file and lines still matching the offer can append them.
func (c *Client) AnswerBashAdditions(offer *BashOffer, yes bool) (*Result, error) {
	if offer == nil {
		return nil, ErrNoChange
	}
	if err := c.requireSetup(); err != nil {
		return nil, err
	}
	unlock, err := c.lockForChange()
	if err != nil {
		return nil, err
	}
	defer unlock()
	res := &Result{DryRun: c.dryRun}
	if !yes && c.dryRun {
		return res, nil
	}
	state, err := c.openBashDir(bashStateDir, false)
	if err != nil {
		return nil, err
	}
	defer state.Close()
	if !yes {
		return res, markBashState(state, bashDeclined)
	}
	changed := errors.New("the Bash startup file or the proposed lines changed; look again before adding them")
	current, err := c.bashOffer()
	if err != nil {
		return res, err
	}
	if current == nil || current.text != offer.text || current.before != offer.before || !os.SameFile(current.entry, offer.entry) {
		return res, changed
	}
	if c.dryRun {
		res.Would = []string{".bashrc"}
		return res, nil
	}
	rc, info, data, err := c.bashStartup(unix.O_RDWR | unix.O_APPEND)
	if err != nil {
		return res, err
	}
	if rc == nil {
		return res, changed
	}
	defer rc.Close()
	if !os.SameFile(info, offer.entry) || sha256.Sum256(data) != offer.before {
		return res, changed
	}
	if err := markBashState(state, bashAccepted); err != nil {
		return res, err
	}
	_, err = rc.WriteString(offer.text)
	return res, err
}
