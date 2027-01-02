package lodge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// PathTypeError names a folder or file in the way. ReplaceExisting does
// not override this refusal.
type PathTypeError struct {
	Path    string // relative to the home directory
	WantDir bool
}

func (e *PathTypeError) Error() string {
	if e.WantDir {
		return fmt.Sprintf("Lodge needs a folder at ~/%s and doesn't replace what's there with a folder; move it away and try again", e.Path)
	}
	return fmt.Sprintf("Lodge doesn't replace a folder (or a link to one) at ~/%s; move it away and try again", e.Path)
}

type targetPath struct {
	path string // absolute
	dir  bool
}

// checkLinkedParents checks each linked parent of rel below root, before
// following it. root itself can be reached by a link.
func checkLinkedParents(root, rel string, check func(parent string) error) error {
	parts := strings.Split(rel, "/")
	for i := range parts[:len(parts)-1] {
		parent := strings.Join(parts[:i+1], "/")
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(parent)))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			if err := check(parent); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkAddParents stops before chezmoi can add a stray symlink for a
// parent. chezmoi uses a source directory that already exists as-is.
func (c *Client) checkAddParents(ctx context.Context, rel string) error {
	var dirs []string
	checked := false
	return checkLinkedParents(c.home, rel, func(parent string) error {
		if !checked {
			if err := c.checkConfig(ctx); err != nil {
				return err
			}
			var err error
			dirs, err = c.managed(ctx, "dirs")
			if err != nil {
				return err
			}
			checked = true
		}
		if !slices.Contains(dirs, c.abs(parent)) {
			return fmt.Errorf("~/%s is a link: name the file without going through this linked folder", parent)
		}
		return nil
	})
}

// checkTarget checks parents before looking at the leaf, so a file or
// symlink in place of a directory is reported there, not on a child.
func (c *Client) checkTarget(t targetPath) (fs.FileInfo, error) {
	rel, ok := within(c.home, t.path)
	if !ok {
		return nil, fmt.Errorf("%s is not inside the home folder", t.path)
	}
	parts := strings.Split(rel, "/")
	for i := range parts {
		p := strings.Join(parts[:i+1], "/")
		path := c.abs(p)
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if i < len(parts)-1 || t.dir {
			if info.Mode()&fs.ModeSymlink != 0 && p != lodgeDir {
				info, err = os.Stat(path)
				if err != nil && !errors.Is(err, fs.ErrNotExist) {
					return nil, err
				}
			}
			if info == nil || !info.IsDir() {
				return nil, &PathTypeError{Path: p, WantDir: true}
			}
			if i == len(parts)-1 {
				return info, nil
			}
			continue
		}
		if info.IsDir() {
			return nil, &PathTypeError{Path: p}
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			if referent, err := os.Stat(path); err == nil && referent.IsDir() {
				return nil, &PathTypeError{Path: p}
			} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
		}
		return info, nil
	}
	return nil, nil
}

// sourceTargets checks both kinds of target before chezmoi status looks at
// their contents. Removal entries include extra entries in exact folders.
func (c *Client) sourceTargets(ctx context.Context) (targets []string, own []string, plan []targetPath, err error) {
	for _, include := range []string{"dirs", "files,symlinks", "remove"} {
		paths, err := c.managed(ctx, include)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, path := range paths {
			if include == "remove" && !strings.HasPrefix(path, c.abs(lodgeDir)+string(filepath.Separator)) {
				continue
			}
			file := include == "files,symlinks"
			if file {
				if rel, ok := within(c.home, path); ok && !lodgeOwned(rel) {
					own = append(own, rel)
				}
			}
			t := targetPath{path: path, dir: include == "dirs"}
			info, err := c.checkTarget(t)
			if err != nil {
				var blocked *PathTypeError
				if file && errors.As(err, &blocked) && !blocked.WantDir && c.sameFolderLink(ctx, path) {
					// No replacement is needed. Do not pass this link to apply.
					continue
				}
				return nil, nil, nil, err
			}
			plan = append(plan, t)
			if !t.dir || info == nil || path == c.abs(lodgeDir) {
				targets = append(targets, path)
			}
		}
	}
	slices.Sort(own)
	return targets, own, plan, nil
}

// sameFolderLink is the no-op case: the setup also names this exact link.
// Readlink does not follow it, and a real directory always fails this check.
func (c *Client) sameFolderLink(ctx context.Context, path string) bool {
	name, err := os.Readlink(path)
	if err != nil {
		return false
	}
	links, err := c.managed(ctx, "symlinks", path)
	if err != nil || !slices.Contains(links, path) {
		return false
	}
	want, err := c.cz(ctx, "cat", "--", path)
	return err == nil && strings.TrimSuffix(want, "\n") == name
}

func (c *Client) checkTargets(plan []targetPath) error {
	for _, t := range plan {
		if _, err := c.checkTarget(t); err != nil {
			return err
		}
	}
	return nil
}

// checkGenerated checks the files a new set of choices would write, even
// when the current source does not contain those files yet.
func (c *Client) checkGenerated(choices Choices, cat catalog) error {
	return c.checkRendered(render(choices, cat))
}

func (c *Client) checkRendered(files map[string]string) error {
	var paths []string
	for src := range files {
		if rel, ok := homePath(src); ok {
			paths = append(paths, rel)
		}
	}
	slices.Sort(paths)
	for _, rel := range paths {
		if _, err := c.checkTarget(targetPath{path: c.abs(rel)}); err != nil {
			return err
		}
	}
	return c.checkLodgeExtras()
}

// checkLodgeExtras guards the removals chezmoi's exact_lodge will infer.
func (c *Client) checkLodgeExtras() error {
	dir := c.abs(lodgeDir)
	if info, err := c.checkTarget(targetPath{path: dir, dir: true}); err != nil || info == nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if _, err := c.checkTarget(targetPath{path: filepath.Join(dir, entry.Name())}); err != nil {
			return err
		}
	}
	return nil
}

// scratchSource makes a client that reads a temporary checkout against the
// same home. It never applies that checkout.
func (c *Client) scratchSource() (*Client, func(), error) {
	root, err := os.MkdirTemp("", "lodge-look-")
	if err != nil {
		return nil, nil, err
	}
	look := *c
	look.source = filepath.Join(root, "source")
	return &look, func() { _ = os.RemoveAll(root) }, nil
}
