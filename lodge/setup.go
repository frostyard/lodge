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

// Result is what a call did.
//
// When a call returns a Result with a Commit and an error, the change is
// saved in the setup repo but this computer is not in line with it yet.
// Apply finishes it, and Undo takes it back.
type Result struct {
	// Created is true when Setup started a new setup.
	Created bool
	// Commit is the commit the call made in the setup repo, or empty.
	Commit string
	// Subject is that commit's first line.
	Subject string
	// Backups are the copies of the files that the call changed or
	// replaced.
	Backups []Backup
	// Unsaved are the person's own files with edits that are not saved.
	// The call left them as they are.
	Unsaved []string
	// Missing are the person's own files that were deleted on this
	// computer. The call did not bring them back.
	Missing []string
	// ScriptOutput is what the install script printed.
	ScriptOutput string
}

// SetupOptions says how to set a computer up.
type SetupOptions struct {
	// From is the Git URL or path of an existing setup to bring to this
	// computer. Empty starts a new setup.
	From string
	// Tools are the catalog tools of a new setup.
	Tools []string
	// ReplaceExisting lets the setup replace files that are in its way:
	// files that are already in the home directory, and Lodge's own files
	// that were changed by hand. Lodge copies each one to its backup
	// directory first. Without it, Setup returns a *ConflictError and
	// changes no file in the home directory.
	ReplaceExisting bool
}

// Setup starts a new setup in the source directory, or brings an existing
// one to this computer, and applies it. On a computer that has a setup it
// applies the setup again.
func (c *Client) Setup(ctx context.Context, opts SetupOptions) (*Result, error) {
	unlock, err := c.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()

	cat, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	res := &Result{}
	has, err := c.hasSetup()
	if err != nil {
		return nil, err
	}
	switch {
	case has:
	case opts.From != "":
		if err := c.clone(ctx, opts.From); err != nil {
			return nil, err
		}
	default:
		if err := c.create(ctx, opts.Tools, cat, res); err != nil {
			return res, err
		}
	}
	if _, err := c.loadChoices(cat); err != nil {
		return res, err
	}
	return res, c.apply(ctx, opts.ReplaceExisting, res)
}

// sourceIsEmpty reports whether the source directory is missing or empty.
func (c *Client) sourceIsEmpty() (bool, error) {
	entries, err := os.ReadDir(c.source)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	return len(entries) == 0, err
}

// errForeignRepo is the refusal to take over a chezmoi repo (ADR-0004).
func (c *Client) errForeignRepo() error {
	return fmt.Errorf("%s already holds a chezmoi repo that Lodge did not create", c.source)
}

// clone brings the setup at from into the source directory.
func (c *Client) clone(ctx context.Context, from string) error {
	empty, err := c.sourceIsEmpty()
	if err != nil {
		return err
	}
	if !empty {
		return c.errForeignRepo()
	}
	if err := os.MkdirAll(filepath.Dir(c.source), 0o777); err != nil {
		return err
	}
	if _, err := c.run(ctx, c.home, nil, c.git, "clone", "--quiet", "--", from, c.source); err != nil {
		return err
	}
	has, err := c.hasSetup()
	if err != nil {
		return err
	}
	if !has {
		// The clone went into a directory that was empty or missing a
		// moment ago, so removing it loses nothing of the person's.
		if err := os.RemoveAll(c.source); err != nil {
			return err
		}
		return fmt.Errorf("%s is not a setup that Lodge created: it has no %s", from, choicesFile)
	}
	return nil
}

// create starts a new setup: a Git repo in the source directory with the
// person's own startup files, Lodge's generated files and a first commit.
func (c *Client) create(ctx context.Context, tools []string, cat catalog, res *Result) error {
	empty, err := c.sourceIsEmpty()
	if err != nil {
		return err
	}
	if !empty {
		return c.errForeignRepo()
	}
	choices := Choices{Version: choicesVersion, Tools: slices.Clone(tools)}
	if err := choices.validate(cat); err != nil {
		return err
	}
	if err := os.MkdirAll(c.source, 0o777); err != nil {
		return err
	}
	if _, err := c.gitSource(ctx, nil, "init", "--quiet", "--initial-branch=main"); err != nil {
		return err
	}

	// The person's own files: keep what they hold, and put Lodge's entry
	// at the top. `chezmoi add` records them, so the apply sees no
	// conflict.
	var own []string
	for _, f := range entryFiles {
		b, err := c.adopt(f.rel, f.entry, f.mark)
		if err != nil {
			return err
		}
		if b != nil {
			res.Backups = append(res.Backups, *b)
		}
		own = append(own, c.abs(f.rel))
	}
	if _, err := c.cz(ctx, append([]string{"add"}, own...)...); err != nil {
		return err
	}
	if err := c.writeGenerated(choices, cat); err != nil {
		return err
	}
	const subject = "Start the setup"
	commit, err := c.commit(ctx, subject, changeSetup)
	if err != nil {
		return err
	}
	res.Created, res.Commit, res.Subject = true, commit, subject
	return nil
}

// entryFiles are the person's own files that load Lodge's files.
var entryFiles = []struct{ rel, entry, mark string }{
	{".bashrc", bashEntry, bashEntryMark},
	{".gitconfig", gitEntry, gitEntryMark},
}

// adopt puts entry at the top of the person's file at rel, unless the file
// already holds mark. It copies an existing file to the backup directory
// before it changes it.
func (c *Client) adopt(rel, entry, mark string) (*Backup, error) {
	path := c.abs(rel)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, os.WriteFile(path, []byte(entry), 0o644)
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file; Lodge needs one it can add a line to", path)
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if strings.Contains(string(old), mark) {
		return nil, nil
	}
	b, err := c.backup(rel)
	if err != nil {
		return nil, err
	}
	return &b, os.WriteFile(path, append([]byte(entry), old...), info.Mode().Perm())
}
