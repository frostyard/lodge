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
	// ScriptOutput is what the install script printed, on both of its
	// streams.
	ScriptOutput string
	// NotInstalled are the tools of the setup that their installer still
	// does not hold, after the install script ran for them: the installer
	// is not on this computer, or it did not install them.
	NotInstalled []SetupTool
	// Tools are the tools of the new setup that Setup started, in the order
	// of their names.
	Tools []SetupTool
	// Tool is the tool that Install, AddTool or Remove changed, as the
	// setup holds it: after an install, before a removal.
	Tool *SetupTool
	// Copies are the copies of Tool that the setup does not install, after
	// AddTool: the one that the other installer holds, and mise's own
	// config when it asks for the tool.
	Copies []SecondCopy
	// Saved are the person's own files whose edits Save recorded.
	Saved []string
	// File is the file of the person's that AddFile or RemoveFile changed
	// in the setup.
	File *FileChange
	// Sync is what Sync received and sent.
	Sync *SyncReport
	// Git is what the setup says about Git after SetGit.
	Git *GitSettings
	// DryRun is true when the call only checked and reported, because the
	// client's options asked for a dry run. Commit is empty then.
	DryRun bool
	// Would lists what a dry run found the call would write on this
	// computer: paths relative to the home directory, and InstallScript
	// when the install script would run.
	Would []string
}

// SetupOptions says how to set a computer up.
type SetupOptions struct {
	// From is the Git URL or path of an existing setup to bring to this
	// computer. Empty starts a new setup.
	From string
	// Tools are the tools of a new setup: catalog names, or names that an
	// installer on this computer has.
	Tools []string
	// Starter starts a new setup with the catalog's starter tools and both
	// sets of Git settings (ADR-0015). Tools adds to them.
	Starter bool
	// ReplaceExisting lets the setup replace files that are in its way:
	// files that are already in the home directory, and Lodge's own files
	// that were changed by hand. Lodge copies each one to its backup
	// directory first. Without it, Setup returns a *ConflictError instead
	// of replacing those files. It never overrides a folder refusal.
	ReplaceExisting bool
}

// Setup starts a new setup in the source directory, or brings an existing
// one to this computer, and applies it. On a computer that has a setup it
// applies the setup again. It returns ErrHasSetup when opts names tools,
// or a repo other than the one the setup came from: Install adds a tool to
// a setup.
//
// A dry run of an import checks for folders in the way using a temporary
// checkout, without bringing the setup into the home.
func (c *Client) Setup(ctx context.Context, opts SetupOptions) (*Result, error) {
	if err := c.checkConfig(ctx); err != nil {
		return nil, err
	}

	cat, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	res := &Result{}
	has, err := c.hasSetup()
	if err != nil {
		return nil, err
	}
	if !has && opts.From == "" {
		for _, f := range entryFiles {
			if _, err := c.checkTarget(targetPath{path: c.abs(f.rel)}); err != nil {
				return res, err
			}
		}
		// Check the generated path set before create adopts the startup
		// files. PreviewCreate still computes the ordinary preview.
		if err := c.checkGenerated(Choices{}, cat); err != nil {
			return res, err
		}
	}
	if !has && opts.From != "" && len(opts.Tools) == 0 && !opts.Starter {
		if err := c.requireFreeSource(); err != nil {
			return res, err
		}
		if err := c.lookAtImport(ctx, opts.From, cat); err != nil {
			var folder *PathTypeError
			if errors.As(err, &folder) {
				return res, fmt.Errorf("the setup repo hasn't been brought to this computer: %w (use the same repo address)", err)
			}
			return res, err
		}
	}
	unlock, err := c.lockForChange()
	if err != nil {
		return nil, err
	}
	defer unlock()

	// A setup could have appeared while we looked at the proposed files.
	has, err = c.hasSetup()
	if err != nil {
		return nil, err
	}
	switch {
	case opts.From != "" && (len(opts.Tools) > 0 || opts.Starter):
		return nil, errors.New("a setup that comes from a repo brings its own tools: leave out the tools and the starter setup, or leave out the repo")
	case has && (len(opts.Tools) > 0 || opts.Starter):
		return nil, fmt.Errorf("%w in %s", ErrHasSetup, c.source)
	case has && opts.From != "":
		// The same repo again is a second try, such as one with
		// ReplaceExisting after a conflict.
		origin, _ := c.gitSource(ctx, nil, "remote", "get-url", "origin")
		if strings.TrimSpace(origin) != opts.From {
			return nil, fmt.Errorf("%w in %s", ErrHasSetup, c.source)
		}
	case has:
	case opts.From != "":
		if c.dryRun {
			res.DryRun = true
			return res, nil
		}
		if err := c.clone(ctx, opts.From); err != nil {
			return nil, err
		}
	default:
		if c.dryRun {
			return res, c.previewCreate(ctx, opts, cat, res)
		}
		if err := c.create(ctx, opts, cat, res); err != nil {
			return res, err
		}
	}
	// A setup that another release of Lodge wrote gets the files of this
	// one, from the same choices.
	err = c.refresh(ctx, cat, opts.ReplaceExisting, res)
	if err == nil {
		if c.dryRun {
			err = c.previewApply(ctx, opts.ReplaceExisting, res)
		} else {
			err = c.apply(ctx, opts.ReplaceExisting, res)
		}
	}
	var folder *PathTypeError
	if opts.From != "" && errors.As(err, &folder) {
		err = fmt.Errorf("the setup repo is here, but this computer is not in line with it: %w (use the same repo address)", err)
	}
	return res, err
}

// lookAtImport looks for blocked paths without writing a setup into the home.
func (c *Client) lookAtImport(ctx context.Context, from string, cat catalog) error {
	look, clean, err := c.scratchSource()
	if err != nil {
		return err
	}
	defer clean()
	look.env = append(slices.Clone(c.env), network...)
	if err := look.clone(ctx, from); err != nil {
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

// requireFreeSource fails when the source directory holds something: Lodge
// does not take over a chezmoi repo it did not create (ADR-0004).
func (c *Client) requireFreeSource() error {
	empty, err := c.sourceIsEmpty()
	if err != nil {
		return err
	}
	if !empty {
		return c.errForeignRepo()
	}
	return nil
}

// previewCreate fills res with what starting a new setup would do, and
// changes nothing. It returns the *ConflictError that the setup would
// return.
func (c *Client) previewCreate(ctx context.Context, opts SetupOptions, cat catalog, res *Result) error {
	res.DryRun = true
	if err := c.requireFreeSource(); err != nil {
		return err
	}
	choices, err := c.newChoices(ctx, opts, cat)
	if err != nil {
		return err
	}
	if err := c.scanEntryFiles(ctx); err != nil {
		return err
	}
	res.Tools = choices.setupTools(cat)
	var would, existing []string
	for src := range render(choices, cat) {
		rel, ok := homePath(src)
		if !ok {
			continue
		}
		would = append(would, rel)
		if _, err := os.Lstat(c.abs(rel)); err == nil {
			existing = append(existing, rel)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	for _, f := range entryFiles {
		data, err := os.ReadFile(c.abs(f.rel))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err != nil || f.adopted(string(data)) != string(data) {
			would = append(would, f.rel)
		}
	}
	slices.Sort(would)
	slices.Sort(existing)
	if len(existing) > 0 && !opts.ReplaceExisting {
		return &ConflictError{Existing: existing}
	}
	if len(choices.Tools) > 0 {
		would = append(would, InstallScript)
	}
	res.Created, res.Subject, res.Would = true, startSubject, would
	return nil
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
	if err := c.requireFreeSource(); err != nil {
		return err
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
func (c *Client) create(ctx context.Context, opts SetupOptions, cat catalog, res *Result) error {
	if err := c.requireFreeSource(); err != nil {
		return err
	}
	choices, err := c.newChoices(ctx, opts, cat)
	if err != nil {
		return err
	}
	res.Tools = choices.setupTools(cat)
	if err := c.scanEntryFiles(ctx); err != nil {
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
		b, err := c.adopt(f)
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
	commit, err := c.commit(ctx, startSubject, changeSetup)
	if err != nil {
		return err
	}
	res.Created, res.Commit, res.Subject = true, commit, startSubject
	return nil
}

// scanEntryFiles returns a *SecretFileError when a file that a new setup
// takes into the repo, ~/.bashrc or ~/.gitconfig, holds a secret. It runs
// before the setup changes anything.
func (c *Client) scanEntryFiles(ctx context.Context) error {
	var have []string
	for _, f := range entryFiles {
		if info, err := os.Lstat(c.abs(f.rel)); err == nil && info.Mode().IsRegular() {
			have = append(have, f.rel)
		}
	}
	return c.scan(ctx, have...)
}

// startSubject is the subject of a setup's first commit.
const startSubject = "Start the setup"

// Entry returns the lines that load Lodge's file from the person's own file
// at rel, a path relative to the home directory such as ".bashrc". They
// belong at the top of that file. It returns "" for a file that has no
// entry.
func Entry(rel string) string {
	for _, f := range entryFiles {
		if f.rel == rel {
			return f.entry
		}
	}
	return ""
}

// entryFile is one of the person's own files that load Lodge's files.
type entryFile struct {
	// rel is the file, relative to the home directory.
	rel string
	// entry is what loads Lodge's file, and mark is what a file holds
	// when it has the entry.
	entry, mark string
	// drop is a line that a new setup takes out of the file, or empty.
	drop string
}

// entryFiles are the person's own files that load Lodge's files.
var entryFiles = []entryFile{
	{rel: ".bashrc", entry: bashEntry, mark: bashEntryMark, drop: snowLine},
	{rel: ".gitconfig", entry: gitEntry, mark: gitEntryMark},
}

// snowLine is the line that Snow Manager adds to ~/.bashrc
// (frostyard/chairlift, internal/shellsetup; snosi ADR-0064). It loads
// Snow's own shell setup, which sets up the same tools as Lodge's shell
// lines: with both lines each tool would load twice. Snow Manager does not
// change the startup file of a home that has a chezmoi repo, so it cannot
// take the line out after a setup.
const snowLine = "[ ! -r /usr/share/snow/shell/bash/load.bash ] || . /usr/share/snow/shell/bash/load.bash # Snow shell setup"

// adopted returns the content of the person's file as a new setup keeps
// it: without the lines that are f.drop, and with f.entry at the top
// unless the file holds f.mark. A line is f.drop when it is that text from
// its first character, with nothing but spaces and tabs after it.
func (f entryFile) adopted(old string) string {
	text := old
	if f.drop != "" {
		var kept strings.Builder
		for line := range strings.Lines(old) {
			if strings.TrimRight(line, " \t\r\n") != f.drop {
				kept.WriteString(line)
			}
		}
		text = kept.String()
	}
	if !strings.Contains(text, f.mark) {
		text = f.entry + text
	}
	return text
}

// adopt makes the person's file what f.adopted returns. It copies an
// existing file to the backup directory before it changes it, and leaves a
// file alone that is already so.
func (c *Client) adopt(f entryFile) (*Backup, error) {
	path := c.abs(f.rel)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, os.WriteFile(path, []byte(f.entry), 0o644)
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
	text := f.adopted(string(old))
	if text == string(old) {
		return nil, nil
	}
	b, err := c.backup(f.rel)
	if err != nil {
		return nil, err
	}
	return &b, os.WriteFile(path, []byte(text), info.Mode().Perm())
}
