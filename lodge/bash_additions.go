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

const (
	bashBegin    = "# Begin Lodge Bash additions"
	bashEnd      = "# End Lodge Bash additions"
	bashFileMode = 0o666
	bashDirMode  = 0o700
)

// BashOffer ties the exact append to the startup file and slots shown.
type BashOffer struct {
	text   string
	before [32]byte
	entry  fs.FileInfo
	files  []starterBashFile
}

// Text is the exact block to show before asking for consent.
func (o *BashOffer) Text() string { return o.text }

// BashAdditions plans additions to an existing setup, without writing to it.
// A nil offer means there is no eligible startup file or no unused slot.
func (c *Client) BashAdditions(ctx context.Context) (*BashOffer, error) {
	if err := c.checkConfig(ctx); err != nil {
		return nil, err
	}
	return c.planBashAdditions(ctx)
}

func (c *Client) planBashAdditions(ctx context.Context) (*BashOffer, error) {
	if err := c.requireSetup(); err != nil {
		return nil, err
	}
	cat, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	if _, err := c.loadChoices(cat); err != nil {
		return nil, err
	}
	rc, info, data, err := c.bashStartup(unix.O_RDONLY)
	if rc == nil {
		return nil, err
	}
	_ = rc.Close()
	old := string(data)
	if strings.Contains(old, bashBegin) || strings.Contains(old, "# Begin Lodge starter Bash files") {
		return nil, nil
	}
	files, err := c.starterBashPlan()
	if err != nil || len(files) == 0 {
		return nil, err
	}
	managed, err := c.managed(ctx, "all")
	if err != nil {
		return nil, err
	}
	// Don't seed a missing file the repo already holds, or add a second
	// loader for a path named in the person's startup file.
	files = slices.DeleteFunc(slices.Clone(files), func(f starterBashFile) bool {
		return slices.Contains(managed, c.abs(f.rel())) || strings.Contains(old, f.rel())
	})
	if len(files) == 0 {
		return nil, nil
	}
	var text strings.Builder
	if len(data) > 0 && data[len(data)-1] != '\n' {
		text.WriteByte('\n')
	}
	text.WriteString("\n" + bashBegin + "\nif [[ $- == *i* ]]; then\n")
	for _, f := range files {
		path := "~/" + f.rel()
		fmt.Fprintf(&text, "  if [[ -f %[1]s && -r %[1]s ]]; then\n    . %[1]s\n  fi\n", path)
	}
	text.WriteString("fi\n" + bashEnd + "\n")
	return &BashOffer{text: text.String(), before: sha256.Sum256(data), entry: info, files: files}, nil
}

// checkBashWrites asks chezmoi how it would name these files if kept
// later. Using a scratch destination lets us ask before seeding the home.
func (c *Client) checkBashWrites(ctx context.Context, files []starterBashFile) error {
	dest, err := os.MkdirTemp("", "lodge-bash-preview-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dest) }()
	var rel string
	for part := range strings.SplitSeq(starterBashDir, "/") {
		rel = filepath.Join(rel, part)
		mode := fs.FileMode(bashDirMode)
		info, err := os.Lstat(c.abs(rel))
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return err
		case !info.IsDir():
			return errBashOfferChanged
		default:
			mode = info.Mode().Perm()
		}
		// Inherit the names an eventual Keep would get from chezmoi;
		// a private parent and a public parent can get different names.
		path := filepath.Join(dest, rel)
		if err := os.Mkdir(path, bashDirMode); err != nil {
			return err
		}
		if err := os.Chmod(path, mode); err != nil {
			return err
		}
	}
	args := []string{"--destination", dest, "add", "--secrets=ignore", "--"}
	for _, f := range files {
		path := filepath.Join(dest, f.rel())
		if err := os.WriteFile(path, []byte(localBashText(f)), bashFileMode); err != nil {
			return err
		}
		args = append(args, path)
	}
	paths, err := c.previewSourceWrites(ctx, args...)
	if err != nil {
		return err
	}
	if len(paths) != len(files) {
		return errors.New("chezmoi did not name a source copy for each Bash file")
	}
	return c.checkIgnoredWrites(ctx, paths...)
}

func localBashText(f starterBashFile) string {
	return strings.Replace(f.text, "This file syncs with your setup. Do not put secrets here.",
		"Do not put secrets here if you keep this file in your setup.", 1)
}

var errBashOfferChanged = errors.New("the Bash startup file or the proposed paths changed; review the lines again before adding them")

// AddBashAdditions seeds and appends only the additions approved by the
// person. It does not apply, save or commit any part of the setup.
func (c *Client) AddBashAdditions(ctx context.Context, offer *BashOffer) (*Result, error) {
	if offer == nil {
		return nil, ErrNoChange
	}
	res := &Result{DryRun: c.dryRun}
	if err := c.checkConfig(ctx); err != nil {
		return res, err
	}
	if !c.dryRun {
		// Use the setup's lock if present, but don't create it just to
		// make this local edit. A writable .bashrc has its own lock too.
		f, err := os.OpenFile(c.abs(lockFile), os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
		if err == nil {
			unlock, err := flock(f)
			if err != nil {
				return res, err
			}
			defer unlock()
		} else if !errors.Is(err, fs.ErrNotExist) {
			return res, err
		}
	}
	current, err := c.planBashAdditions(ctx)
	if err != nil {
		return res, err
	}
	if current == nil || current.text != offer.text || current.before != offer.before || !os.SameFile(current.entry, offer.entry) {
		return res, errBashOfferChanged
	}
	if err := c.checkBashWrites(ctx, current.files); err != nil {
		return res, err
	}
	if c.dryRun {
		res.Would = []string{".bashrc"}
		for _, f := range current.files {
			res.Would = append(res.Would, f.rel())
		}
		slices.Sort(res.Would)
		return res, nil
	}
	rc, info, data, err := c.bashStartup(unix.O_RDWR | unix.O_APPEND)
	if err != nil {
		return res, err
	}
	if rc == nil {
		return res, errBashOfferChanged
	}
	defer rc.Close()
	if !os.SameFile(info, current.entry) || sha256.Sum256(data) != current.before {
		return res, errBashOfferChanged
	}
	if err := c.seedLocalBash(current.files); err != nil {
		return res, err
	}
	_, err = rc.WriteString(current.text)
	return res, err
}

// Walk beneath the home without following links. Create only absent
// slots, relative to the opened directory rather than its pathname.
func (c *Client) seedLocalBash(files []starterBashFile) error {
	dir, err := os.Open(c.home)
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	for name := range strings.SplitSeq(starterBashDir, "/") {
		fd := int(dir.Fd())
		if err := unix.Mkdirat(fd, name, bashDirMode); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		next, err := openBashEntry(dir, name, unix.O_RDONLY|unix.O_DIRECTORY, 0)
		if err != nil {
			return err
		}
		_ = dir.Close()
		dir = next
	}
	for _, f := range files {
		out, err := openBashEntry(dir, f.name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL, bashFileMode)
		if err != nil {
			return err
		}
		_, err = io.WriteString(out, localBashText(f))
		if err := errors.Join(err, out.Close()); err != nil {
			return err
		}
	}
	return nil
}

func openBashEntry(dir *os.File, name string, flags int, mode uint32) (*os.File, error) {
	path := filepath.Join(dir.Name(), name)
	fd, err := unix.Openat(int(dir.Fd()), name, flags|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, mode)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return os.NewFile(uintptr(fd), path), nil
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
	if flags&unix.O_RDWR != 0 {
		if _, err := flock(f); err != nil {
			return nil, nil, nil, err
		}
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
