package lodge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

// The first word of a commit's Lodge-Change trailer says what the commit
// did.
const (
	changeSetup  = "setup"
	changeAdd    = "add"
	changeRemove = "remove"
	changeSave   = "save"
	changeUndo   = "undo"
)

// ErrCannotUndo means the last commit in the setup repo is not one that
// Undo reverses.
var ErrCannotUndo = errors.New("there is no change to undo")

// begin takes the lock and checks that a change can start: there is a
// setup, its repo has no uncommitted changes, and no file on this computer
// is in the way. The caller releases the lock.
func (c *Client) begin(ctx context.Context) (unlock func(), f findings, err error) {
	unlock, err = c.lock()
	if err != nil {
		return nil, f, err
	}
	fail := func(err error) (func(), findings, error) {
		unlock()
		return nil, f, err
	}
	if err := c.requireSetup(); err != nil {
		return fail(err)
	}
	if err := c.requireCleanSource(ctx); err != nil {
		return fail(err)
	}
	if f, err = c.inspect(ctx); err != nil {
		return fail(err)
	}
	if err := f.conflict(); err != nil {
		return fail(err)
	}
	return unlock, f, nil
}

// Add puts a catalog tool in the setup, commits the change and applies it.
func (c *Client) Add(ctx context.Context, tool string) (*Result, error) {
	return c.changeTools(ctx, changeAdd, tool, "Add "+tool, func(choices *Choices, cat catalog) error {
		if _, ok := cat[tool]; !ok {
			return fmt.Errorf("%s is not in the catalog", tool)
		}
		if slices.Contains(choices.Tools, tool) {
			return fmt.Errorf("%w: %s is already in your setup", ErrNoChange, tool)
		}
		choices.Tools = append(choices.Tools, tool)
		return nil
	})
}

// Remove takes a tool out of the setup, commits the change and applies it.
// It does not uninstall the tool.
func (c *Client) Remove(ctx context.Context, tool string) (*Result, error) {
	return c.changeTools(ctx, changeRemove, tool, "Remove "+tool, func(choices *Choices, _ catalog) error {
		i := slices.Index(choices.Tools, tool)
		if i < 0 {
			return fmt.Errorf("%w: %s is not in your setup", ErrNoChange, tool)
		}
		choices.Tools = slices.Delete(choices.Tools, i, i+1)
		delete(choices.Installer, tool)
		delete(choices.Versions, tool)
		return nil
	})
}

// changeTools runs one change to the choices: edit, write Lodge's files,
// commit, apply.
func (c *Client) changeTools(ctx context.Context, kind, tool, subject string, edit func(*Choices, catalog) error) (*Result, error) {
	unlock, _, err := c.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()

	cat, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	choices, err := c.loadChoices(cat)
	if err != nil {
		return nil, err
	}
	if err := edit(&choices, cat); err != nil {
		return nil, err
	}
	if err := choices.validate(cat); err != nil {
		return nil, err
	}
	if err := c.writeGenerated(choices, cat); err != nil {
		return nil, err
	}
	commit, err := c.commit(ctx, subject, kind+" "+tool)
	if err != nil {
		return nil, err
	}
	res := &Result{Commit: commit, Subject: subject}
	return res, c.apply(ctx, false, res)
}

// Save records the edits to the person's own files in the setup repo, so
// the next computer gets them. It returns ErrNoChange when no file has an
// edit.
func (c *Client) Save(ctx context.Context) (*Result, error) {
	unlock, f, err := c.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()

	if len(f.unsaved) == 0 {
		return nil, fmt.Errorf("%w: no file of yours has an edit to save", ErrNoChange)
	}
	args := []string{"re-add"}
	for _, rel := range f.unsaved {
		args = append(args, c.abs(rel))
	}
	if _, err := c.cz(ctx, args...); err != nil {
		return nil, err
	}
	subject := "Save your edits to " + strings.Join(f.unsaved, ", ")
	commit, err := c.commit(ctx, subject, changeSave)
	if err != nil {
		return nil, err
	}
	return &Result{Commit: commit, Subject: subject, Missing: f.missing}, nil
}

// Undo reverses the last change that Add, Remove or Undo made, commits the
// reversal and applies it. It does not uninstall a tool.
//
// It returns ErrCannotUndo when the last commit is the start of the setup,
// a Save, or a commit that Lodge did not make. A Save is not undone
// because that would write over the person's own file with its older
// content.
func (c *Client) Undo(ctx context.Context) (*Result, error) {
	unlock, _, err := c.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()

	out, err := c.gitSource(ctx, nil, "log", "-1", "--format=%h%x00%s%x00%(trailers:key="+changeTrailer+",valueonly)")
	if err != nil {
		return nil, err
	}
	parts := strings.SplitN(strings.TrimSpace(out), "\x00", 3)
	if len(parts) != 3 {
		return nil, fmt.Errorf("unexpected output from git log: %q", out)
	}
	short, last, change := parts[0], parts[1], strings.TrimSpace(parts[2])
	kind, _, _ := strings.Cut(change, " ")
	switch kind {
	case changeAdd, changeRemove, changeUndo:
	case changeSetup:
		return nil, fmt.Errorf("%w: the setup has no change yet", ErrCannotUndo)
	case changeSave:
		return nil, fmt.Errorf("%w: the last change saved your own edits, and Lodge does not take those back", ErrCannotUndo)
	default:
		return nil, fmt.Errorf("%w: Lodge did not make the last commit in your setup repo (%s %s)", ErrCannotUndo, short, last)
	}

	if _, err := c.gitSource(ctx, nil, "revert", "--no-commit", "HEAD"); err != nil {
		return nil, err
	}
	// Write Lodge's files again from the choices that are back, so they
	// match this Lodge and not the one that made the commit.
	cat, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	choices, err := c.loadChoices(cat)
	if err != nil {
		return nil, err
	}
	if err := c.writeGenerated(choices, cat); err != nil {
		return nil, err
	}
	subject := undoSubject(last)
	commit, err := c.commit(ctx, subject, changeUndo+" "+short)
	if err != nil {
		return nil, err
	}
	res := &Result{Commit: commit, Subject: subject}
	return res, c.apply(ctx, false, res)
}

// undoSubject names the reversal of the commit with the subject last.
func undoSubject(last string) string {
	if rest, ok := strings.CutPrefix(last, "Undo: "); ok {
		return "Redo: " + rest
	}
	if rest, ok := strings.CutPrefix(last, "Redo: "); ok {
		return "Undo: " + rest
	}
	return "Undo: " + last
}

// Apply brings this computer in line with the setup repo: it writes the
// files and runs the install script. It stops with a *ConflictError when a
// file is in the way.
func (c *Client) Apply(ctx context.Context) (*Result, error) {
	unlock, err := c.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	if err := c.requireSetup(); err != nil {
		return nil, err
	}
	res := &Result{}
	return res, c.apply(ctx, false, res)
}

// Status is how this computer and the setup repo differ from the setup.
type Status struct {
	// Tools are the tools in the setup.
	Tools []string
	// Unsaved are the person's own files with edits that Save has not
	// recorded.
	Unsaved []string
	// Missing are the person's own files that were deleted on this
	// computer.
	Missing []string
	// Edited are Lodge's files that someone changed by hand.
	Edited []string
	// Existing are files that chezmoi never wrote and that an apply would
	// replace or remove.
	Existing []string
	// Pending are changes in the setup repo that this computer does not
	// have yet. InstallScript stands for the install script.
	Pending []string
	// NotLoaded are the person's own files that no longer hold the entry
	// that loads Lodge's file.
	NotLoaded []string
	// Uncommitted are paths in the setup repo with changes that are not
	// committed.
	Uncommitted []string
}

// InstallScript is the entry in Status.Pending for the install script.
const InstallScript = "install script"

// Clean reports whether this computer matches the setup and nothing waits
// to be saved.
func (s *Status) Clean() bool {
	return len(s.Unsaved)+len(s.Missing)+len(s.Edited)+len(s.Existing)+
		len(s.Pending)+len(s.NotLoaded)+len(s.Uncommitted) == 0
}

// Status compares this computer with the setup. It changes nothing.
func (c *Client) Status(ctx context.Context) (*Status, error) {
	if err := c.requireSetup(); err != nil {
		return nil, err
	}
	cat, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	choices, err := c.loadChoices(cat)
	if err != nil {
		return nil, err
	}
	f, err := c.inspect(ctx)
	if err != nil {
		return nil, err
	}
	st := &Status{
		Tools:    choices.Tools,
		Unsaved:  f.unsaved,
		Missing:  f.missing,
		Edited:   f.edited,
		Existing: f.existing,
		Pending:  slices.Concat(f.pending, f.restore),
	}
	out, err := c.cz(ctx, "status", "--include=scripts")
	if err != nil {
		return nil, err
	}
	scripts, err := parseStatus(out)
	if err != nil {
		return nil, err
	}
	if len(scripts) > 0 {
		st.Pending = append(st.Pending, InstallScript)
	}
	for _, f := range entryFiles {
		data, err := os.ReadFile(c.abs(f.rel))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if err == nil && !strings.Contains(string(data), f.mark) {
			st.NotLoaded = append(st.NotLoaded, f.rel)
		}
	}
	if st.Uncommitted, err = c.uncommitted(ctx); err != nil {
		return nil, err
	}
	return st, nil
}
