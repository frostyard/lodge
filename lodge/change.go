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
	changeSetup   = "setup"
	changeInstall = "install"
	changeRemove  = "remove"
	changeSave    = "save"
	changeUndo    = "undo"
	changeAdd     = "add"
	changeForget  = "forget"
	changeGit     = "git"
	changeShell   = "shell"
	// changeRefresh, in refresh.go, and changeSync, in sync.go, are the
	// other two.
)

// ErrCannotUndo means the last commit in the setup repo is not one that
// Undo reverses.
var ErrCannotUndo = errors.New("there is no change to undo")

// ErrHistoryChanged means the newest change is not the one named for undo.
var ErrHistoryChanged = errors.New("the newest change is different now; Lodge did not undo it")

// lockForChange serializes a change and checks that any existing choices
// can be read. A dry run takes no lock.
func (c *Client) lockForChange() (unlock func(), err error) {
	if c.dryRun {
		return func() {}, c.checkSetupChoices()
	}
	// Refusing unreadable choices must not leave a new lock file behind.
	if _, err := os.Stat(c.abs(lockFile)); errors.Is(err, os.ErrNotExist) {
		if err := c.checkSetupChoices(); err != nil {
			return nil, err
		}
	}
	unlock, err = c.lock()
	if err != nil {
		return nil, err
	}
	if err := c.checkSetupChoices(); err != nil {
		unlock()
		return nil, err
	}
	return unlock, nil
}

// begin takes the lock and checks that a change can start: chezmoi's
// configuration fits, there is a setup, its repo has no uncommitted
// changes, and no file on this computer is in the way. The caller releases
// the lock.
func (c *Client) begin(ctx context.Context) (unlock func(), f findings, err error) {
	// The configuration check comes first: a call it refuses writes
	// nothing, not even the lock file.
	if err := c.checkConfig(ctx); err != nil {
		return nil, f, err
	}
	unlock, err = c.lockForChange()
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

// InstallOptions says how Install puts a tool in the setup.
type InstallOptions struct {
	// With is the installer, Brew or Mise. Empty keeps the tool's
	// installer: the one the setup has for it, else the catalog's.
	With string
	// Version is the version that mise installs, such as "22" or "lts".
	// Empty keeps the tool's version: the one the setup has for it, else
	// the catalog's.
	Version string
}

// Install puts a tool in the setup, commits the change and applies it,
// which installs the tool. The tool is a catalog name, or a name that
// Homebrew or mise on this computer has: Lodge then asks them, and picks
// the installer in the order of ADR-0005. A Homebrew alias becomes the
// formula's name, which Result.Tool reports.
//
// For a tool that is already in the setup, Install changes its installer
// or its version, and returns ErrNoChange when opts asks for what the
// setup has. It does not uninstall the copy that the other installer left.
func (c *Client) Install(ctx context.Context, tool string, opts InstallOptions) (*Result, error) {
	return c.changeTools(ctx, changeInstall, func(choices *Choices, cat catalog) (string, SetupTool, error) {
		if opts.With != "" && opts.With != Brew && opts.With != Mise {
			return "", SetupTool{}, fmt.Errorf("%q is not an installer: use %q or %q", opts.With, Brew, Mise)
		}
		t, err := c.pick(ctx, choices, cat, tool, opts.With)
		if err != nil {
			return "", SetupTool{}, err
		}
		after, had, err := choices.put(cat, t, opts)
		if err != nil {
			return "", after, err
		}
		subject := "Install " + t.Name
		if had || opts.With != "" || opts.Version != "" {
			subject = installSubject(after)
		}
		return subject, after, nil
	})
}

// put records t in the choices, installed as opts says, and returns the
// tool as the setup then holds it. had is true when the setup had the tool
// already; the error is ErrNoChange when it had it just as opts asks.
func (c *Choices) put(cat catalog, t Tool, opts InstallOptions) (after SetupTool, had bool, err error) {
	tool := t.Name
	_, inCatalog := cat[tool]
	had = slices.Contains(c.Tools, tool)
	var before SetupTool
	if had {
		before = c.setupTool(c.tool(cat, tool))
	} else {
		c.Tools = append(c.Tools, tool)
	}
	switch {
	case !inCatalog:
		// No catalog entry says who installs it, so the file does.
		c.setInstaller(tool, t.Installer)
	case opts.With == t.Installer:
		// The file holds only what differs from the catalog.
		delete(c.Installer, tool)
	case opts.With != "":
		c.setInstaller(tool, opts.With)
	}
	switch {
	case c.installerFor(t) != Mise && opts.Version != "":
		return SetupTool{}, had, fmt.Errorf("%s comes from Homebrew, which installs its current version: only mise takes a version", tool)
	case c.installerFor(t) != Mise:
		delete(c.Versions, tool)
	case opts.Version == (&Choices{}).versionFor(t):
		delete(c.Versions, tool)
	case opts.Version != "":
		if c.Versions == nil {
			c.Versions = map[string]string{}
		}
		c.Versions[tool] = opts.Version
	}
	after = c.setupTool(t)
	if had && after == before {
		return after, had, fmt.Errorf("%w: %s is already in your setup", ErrNoChange, tool)
	}
	return after, had, nil
}

// installSubject names an install that chose the installer or the version.
func installSubject(t SetupTool) string {
	if t.Installer == Mise {
		return fmt.Sprintf("Install %s %s with %s", t.Name, t.Version, Mise)
	}
	return fmt.Sprintf("Install %s with %s", t.Name, t.Installer)
}

// Remove takes a tool out of the setup, commits the change and applies it.
// It does not uninstall the tool: Result.Tool says which installer holds
// it.
func (c *Client) Remove(ctx context.Context, tool string) (*Result, error) {
	return c.changeTools(ctx, changeRemove, func(choices *Choices, cat catalog) (string, SetupTool, error) {
		i := slices.Index(choices.Tools, tool)
		if i < 0 {
			return "", SetupTool{}, fmt.Errorf("%w: %s is not in your setup", ErrNoChange, tool)
		}
		before := choices.setupTool(choices.tool(cat, tool))
		choices.Tools = slices.Delete(choices.Tools, i, i+1)
		delete(choices.Installer, tool)
		delete(choices.Versions, tool)
		return "Remove " + tool, before, nil
	})
}

// changeTools runs one change to the choices: edit, write Lodge's files,
// commit, apply. edit returns the commit's subject and the tool as the
// setup holds it: after an install, before a removal.
func (c *Client) changeTools(ctx context.Context, kind string, edit func(*Choices, catalog) (string, SetupTool, error)) (*Result, error) {
	return c.changeChoices(ctx, func(choices *Choices, cat catalog, res *Result) (string, error) {
		subject, tool, err := edit(choices, cat)
		if errors.Is(err, ErrNoChange) && tool.Installer == Mise && !c.hasMise() {
			res.DryRun, res.MiseMissing = c.dryRun, true
		}
		if err != nil {
			return "", err
		}
		res.Subject, res.Tool = subject, &tool
		return kind + " " + tool.Name, nil
	})
}

// changeChoices runs one change to the choices: edit, write Lodge's files,
// commit, apply. edit changes the choices, fills in the result's subject
// and what the change is about, and returns the change for the commit's
// trailer.
func (c *Client) changeChoices(ctx context.Context, edit func(*Choices, catalog, *Result) (string, error)) (*Result, error) {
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
	res := &Result{}
	change, err := edit(&choices, cat, res)
	if err != nil {
		if res.MiseMissing {
			return res, err
		}
		return nil, err
	}
	if err := choices.validate(cat); err != nil {
		return nil, err
	}
	if err := c.checkGenerated(choices, cat); err != nil {
		return nil, err
	}
	if err := c.checkIgnoredGenerated(ctx, cat); err != nil {
		return nil, err
	}
	paths := generatedPaths(choices, cat)
	if err := c.checkIgnoredWrites(ctx, paths...); err != nil {
		return nil, err
	}
	if c.dryRun {
		res.DryRun = true
		res.MiseMissing = c.miseMissingFor(choices.setupTools(cat))
		res.Would, err = c.wouldWrite(choices, cat)
		return res, err
	}
	if err := c.writeGenerated(choices, cat); err != nil {
		return nil, err
	}
	if res.Commit, err = c.commit(ctx, res.Subject, change, paths...); err != nil {
		return nil, err
	}
	return res, c.apply(ctx, false, res)
}

// wouldWrite lists what a change to choices would write on this computer:
// each of Lodge's files whose content changes or that goes away, as a path
// relative to the home directory, and InstallScript when one of the two
// install lists changes. It writes nothing.
func (c *Client) wouldWrite(choices Choices, cat catalog) ([]string, error) {
	stale, err := c.stale(render(choices, cat))
	if err != nil {
		return nil, err
	}
	return wouldFrom(stale), nil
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
	if err := c.checkIgnoredTargets(ctx, f.unsaved...); err != nil {
		return nil, err
	}
	// `chezmoi re-add` records a secret that its scan finds, and only warns.
	if err := c.scan(ctx, f.unsaved...); err != nil {
		return nil, err
	}
	args := []string{"re-add", "--"}
	for _, rel := range f.unsaved {
		args = append(args, c.abs(rel))
	}
	paths, err := c.previewSourceWrites(ctx, args...)
	if err != nil {
		return nil, err
	}
	if err := c.checkIgnoredWrites(ctx, paths...); err != nil {
		return nil, err
	}
	res := &Result{
		Subject: "Save your edits to " + strings.Join(f.unsaved, ", "),
		Saved:   f.unsaved,
		Missing: f.missing,
	}
	if c.dryRun {
		res.DryRun = true
		return res, nil
	}
	if _, err := c.cz(ctx, args...); err != nil {
		return nil, err
	}
	copies, err := c.sourceCopies(ctx, args[2:]...)
	if err != nil {
		return nil, err
	}
	if res.Commit, err = c.commit(ctx, res.Subject, changeSave, append(paths, copies...)...); err != nil {
		return nil, err
	}
	return res, nil
}

// Undo reverses the last commit if Install, AddTool, Remove, AddFile,
// RemoveFile, SetGit, SetKeepBashKeys or Undo made it. It commits the reversal and applies
// it without uninstalling a tool or changing the person's own files.
//
// It returns ErrCannotUndo for other kinds of commit, including the start
// of setup, a Save, a Sync merge, a refresh of Lodge's own files, or a
// commit that Lodge did not make. A Save is not undone
// because that would write over the person's own file with its older
// content.
func (c *Client) Undo(ctx context.Context) (*Result, error) {
	return c.undo(ctx, "")
}

// UndoAt works like Undo, but only if commit is still the newest change.
// Pass the full commit name from History.
func (c *Client) UndoAt(ctx context.Context, commit string) (*Result, error) {
	if commit == "" {
		return nil, ErrHistoryChanged
	}
	return c.undo(ctx, commit)
}

func (c *Client) undo(ctx context.Context, expected string) (*Result, error) {
	unlock, _, err := c.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()

	out, err := c.gitSource(ctx, nil, "log", "-1", "--format=%H%x00%h%x00%s%x00%(trailers:key="+changeTrailer+",valueonly)")
	if err != nil {
		return nil, err
	}
	parts := strings.SplitN(strings.TrimSpace(out), "\x00", 4)
	if len(parts) != 4 {
		return nil, fmt.Errorf("unexpected output from git log: %q", out)
	}
	head, short, last, change := parts[0], parts[1], parts[2], strings.TrimSpace(parts[3])
	if expected != "" && head != expected {
		return nil, ErrHistoryChanged
	}
	kind, _, _ := strings.Cut(change, " ")
	if err := undoRefusal(kind, short, last); err != nil {
		return nil, err
	}
	cat, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	if err := c.checkIgnoredUndo(ctx, cat); err != nil {
		return nil, err
	}
	res := &Result{Subject: undoSubject(last)}
	// Check the targets that the reversal would bring back before Git
	// changes the worktree, including when this is only a preview.
	if err := c.checkUndoTargets(ctx, cat); err != nil {
		return nil, err
	}
	if c.dryRun {
		choices, err := c.choicesAt(ctx, "HEAD^", cat)
		if err != nil {
			return nil, err
		}
		res.DryRun = true
		res.Would, err = c.wouldWrite(choices, cat)
		return res, err
	}

	target := "HEAD"
	if expected != "" {
		target = expected
	}
	if _, err := c.gitSource(ctx, nil, "revert", "--no-commit", target); err != nil {
		return nil, err
	}
	// Write Lodge's files again from the choices that are back, so they
	// match this Lodge and not the one that made the commit.
	choices, err := c.loadChoices(cat)
	if err != nil {
		return nil, err
	}
	if err := c.writeGenerated(choices, cat); err != nil {
		return nil, err
	}
	if res.Commit, err = c.commit(ctx, res.Subject, changeUndo+" "+short); err != nil {
		return nil, err
	}
	return res, c.apply(ctx, false, res)
}

func (c *Client) checkUndoTargets(ctx context.Context, cat catalog) error {
	look, clean, err := c.scratchSource()
	if err != nil {
		return err
	}
	defer clean()
	if _, err := c.run(ctx, c.home, nil, c.git, "clone", "--quiet", "--no-checkout", "--", c.source, look.source); err != nil {
		return err
	}
	if _, err := look.gitSource(ctx, nil, "checkout", "--quiet", "--detach", "HEAD^"); err != nil {
		return err
	}
	if _, _, _, err := look.sourceTargets(ctx); err != nil {
		return err
	}
	choices, err := look.loadChoices(cat)
	if err != nil {
		return err
	}
	return look.checkGenerated(choices, cat)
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
	cat, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	res := &Result{}
	if err := c.refresh(ctx, cat, false, res); err != nil {
		return res, err
	}
	if c.dryRun {
		return res, c.previewApply(ctx, false, res)
	}
	return res, c.apply(ctx, false, res)
}

// Status is how this computer and the setup repo differ from the setup.
type Status struct {
	// KeepBashKeys is the setup's choice for new shells.
	KeepBashKeys bool
	// Tools are the tools in the setup, in the order of their names.
	Tools []SetupTool
	// Files are the person's own files in the setup, in the order of their
	// paths: the two that load Lodge's files, and the ones AddFile keeps.
	Files []string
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
	// Replacement records the state of Missing, Edited and Existing when
	// this status came from StatusForReplace.
	Replacement *Replacement
	// Pending are changes in the setup repo that this computer does not
	// have yet. InstallScript stands for the install script.
	Pending []string
	// NotLoaded are startup files with a missing or commented-out Lodge
	// entry. Entry returns the entry of each.
	NotLoaded []string
	// Uncommitted are paths in the setup repo with changes that are not
	// committed.
	Uncommitted []string
	// Outdated are Lodge's files in the setup repo that this Lodge writes
	// differently from the same choices, as paths in the setup repo. Apply
	// checks for paths in the way before writing them again.
	Outdated []string
	// NotInSetup are the tools that an installer holds on this computer
	// and that the setup does not have, in the order of their names: the
	// formulae that Homebrew installed on request, and the tools that
	// mise's own config asks for. AddTool keeps one. They do not count for
	// Clean: a computer may have tools of its own.
	NotInSetup []InstalledTool
	// Copies are the copies of the setup's tools that the setup does not
	// install: one that the other installer holds, and one that mise's own
	// config asks for. They do not count for Clean.
	Copies []SecondCopy
	// NotInstalled are the tools of the setup that their installer does
	// not hold on this computer, in the setup's order: a formula that
	// Homebrew does not have, and a tool whose version mise has not
	// installed. Apply runs the install script again for them.
	NotInstalled []SetupTool
	// MiseMissing says a tool of the setup needs mise and Lodge cannot find it.
	MiseMissing bool
	// Remote is the first configured push address of origin, or empty
	// when the setup is only on this computer.
	Remote string
	// Unsent uses the local tracking ref to estimate which changes have
	// not been sent, oldest first. Status does not ask the push destination.
	// They do not count for Clean.
	Unsent []Change
}

// InstallScript is the entry in Status.Pending and Result.Would for the
// install script.
const InstallScript = "install script"

// Clean reports whether this computer matches the setup and nothing waits
// to be saved.
func (s *Status) Clean() bool {
	return len(s.Unsaved)+len(s.Missing)+len(s.Edited)+len(s.Existing)+
		len(s.Pending)+len(s.NotLoaded)+len(s.Uncommitted)+len(s.Outdated)+
		len(s.NotInstalled) == 0
}

// Status compares this computer with the setup. It changes nothing.
func (c *Client) Status(ctx context.Context) (*Status, error) {
	return c.status(ctx, false)
}

// StatusForReplace includes the approval to use if the person confirms
// writing the listed files again. Like Status, it changes nothing.
func (c *Client) StatusForReplace(ctx context.Context) (*Status, error) {
	return c.status(ctx, true)
}

func (c *Client) status(ctx context.Context, withReplacement bool) (*Status, error) {
	if err := c.checkConfig(ctx); err != nil {
		return nil, err
	}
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
		Files:    f.own,
		Unsaved:  f.unsaved,
		Missing:  f.missing,
		Edited:   f.edited,
		Existing: f.existing,
		Pending:  slices.Concat(f.pending, f.restore),
	}
	if withReplacement {
		if st.Replacement, err = c.replacementFor(f); err != nil {
			return nil, err
		}
	}
	st.Tools = choices.setupTools(cat)
	st.KeepBashKeys = choices.KeepBashKeys
	if st.Outdated, err = c.stale(render(choices, cat)); err != nil {
		return nil, err
	}
	script, err := c.scriptPending(ctx)
	if err != nil {
		return nil, err
	}
	if script {
		st.Pending = append(st.Pending, InstallScript)
	}
	if st.NotLoaded, err = c.notLoaded(nil); err != nil {
		return nil, err
	}
	if st.Uncommitted, err = c.uncommitted(ctx); err != nil {
		return nil, err
	}
	if st.NotInstalled, err = c.notInstalled(ctx, choices, cat); err != nil {
		return nil, err
	}
	st.MiseMissing = c.miseMissingFor(st.NotInstalled)
	if st.NotInSetup, st.Copies, err = c.inventory(ctx, choices, cat); err != nil {
		return nil, err
	}
	if st.Remote = c.remoteAddress(ctx, true); st.Remote != "" {
		// A repo that is not on a branch has nothing that Sync sends.
		if branch, err := c.branch(ctx); err == nil {
			if st.Unsent, err = c.unsent(ctx, "refs/remotes/"+remoteName+"/"+branch); err != nil {
				return nil, err
			}
		}
	}
	return st, nil
}
