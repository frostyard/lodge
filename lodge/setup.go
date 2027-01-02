package lodge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// Result is what a call did.
//
// When a call returns a Result with a Commit and an error, the change is
// saved in the setup repo but this computer is not in line with it yet.
// Apply tries again. History says whether Undo reverses the newest change.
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
	// NotLoaded names inactive startup entries after apply. A dry run
	// checks only entries in files it would leave alone.
	NotLoaded []string
	// ScriptOutput is what the install script printed, on both of its
	// streams.
	ScriptOutput string
	// NotInstalled are the tools of the setup that their installer still
	// does not hold, after the install script ran for them: the installer
	// is not on this computer, or it did not install them.
	NotInstalled []SetupTool
	// MiseMissing says a tool of the setup needs mise and Lodge cannot find it.
	MiseMissing bool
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
	// KeepBashKeys is the choice written or previewed by SetKeepBashKeys.
	KeepBashKeys *bool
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
	// sets of Git settings (ADR-0015), plus places for personal Bash lines
	// (ADR-0027). Tools adds to the starter tools.
	Starter bool
	// KeepBashKeys selects or matches the choice. Nil leaves it unspecified.
	KeepBashKeys *bool
	// ReplaceExisting lets the setup replace files that are in its way:
	// files that are already in the home directory, and Lodge's own files
	// that were changed by hand. Lodge copies each one to its backup
	// directory first. Without it, a file conflict returns a *ConflictError.
	// It does not override a folder refusal or the checks on entry files
	// when starting a new setup.
	ReplaceExisting bool
	// Replacement limits ReplaceExisting to the file states shown by
	// StatusForReplace. It is only for applying an existing setup.
	Replacement *Replacement
}

// Setup starts a new setup in the source directory, or brings an existing
// one to this computer, and applies it. On a computer that has a setup it
// applies the setup again. It returns ErrHasSetup if the requested tools
// or starter settings do not match, or if the repo differs from the one
// the setup came from. Install adds a tool to a setup.
//
// A dry run of an import checks for folders in the way using a temporary
// checkout, without bringing the setup into the home.
func (c *Client) Setup(ctx context.Context, opts SetupOptions) (*Result, error) {
	if err := c.checkConfig(ctx); err != nil {
		return nil, err
	}
	if opts.From != "" && opts.KeepBashKeys != nil {
		return nil, errors.New("a setup that comes from a repo brings its own Bash key choice: leave out that choice or the repo")
	}
	if opts.From != "" && (len(opts.Tools) > 0 || opts.Starter) {
		return nil, errors.New("a setup that comes from a repo brings its own tools: leave out the tools and the starter setup, or leave out the repo")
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
	if opts.Replacement != nil {
		if !opts.ReplaceExisting || opts.From != "" || opts.Starter || len(opts.Tools) > 0 {
			return nil, errors.New("a replacement approval is only for writing an existing setup again")
		}
		if !has {
			return nil, ErrReplacementChanged
		}
	}
	// These refusals must not leave even the lock file behind.
	if !has {
		if _, err := c.freeSourceMode(); err != nil {
			return nil, err
		}
		if opts.From == "" {
			if err := c.checkEntryFiles(); err != nil {
				return res, err
			}
			if err := c.checkGenerated(Choices{}, cat); err != nil {
				return res, err
			}
		} else if err := c.lookAtImport(ctx, opts.From, cat, res); err != nil {
			return res, refusedImport(err)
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
	if opts.Replacement != nil {
		if !has {
			return nil, ErrReplacementChanged
		}
		f, err := c.inspect(ctx)
		if err != nil {
			return nil, err
		}
		if err := c.checkReplacement(f, opts.Replacement); err != nil {
			return nil, err
		}
	}
	var starterFiles []starterBashFile
	switch {
	case has && (len(opts.Tools) > 0 || opts.Starter || opts.KeepBashKeys != nil):
		current, err := c.loadChoices(cat)
		if err != nil {
			return nil, err
		}
		wanted, err := c.newChoices(ctx, opts, cat)
		if err != nil || ((len(opts.Tools) > 0 || opts.Starter) && !slices.Equal(wanted.setupTools(cat), current.setupTools(cat))) ||
			(opts.KeepBashKeys != nil && current.KeepBashKeys != *opts.KeepBashKeys) ||
			(opts.Starter && (!current.Git.Aliases || !current.Git.Defaults)) {
			return nil, fmt.Errorf("%w in %s", ErrHasSetup, c.source)
		}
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
		if err := c.stageSource(func(staged *Client) error {
			return staged.cloneAndCheck(ctx, opts.From, cat)
		}); err != nil {
			return res, refusedImport(err)
		}
	default:
		if opts.Starter {
			starterFiles, err = c.starterBashPlan()
			if err != nil {
				return res, err
			}
		}
		if c.dryRun {
			return res, c.previewCreate(ctx, opts, cat, res, starterFiles)
		}
		if err := c.create(ctx, opts, cat, res, starterFiles); err != nil {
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
			err = c.applyReplacing(ctx, opts.ReplaceExisting, opts.Replacement, res, starterFiles...)
		}
	}
	var folder *PathTypeError
	if opts.From != "" && errors.As(err, &folder) {
		err = fmt.Errorf("the setup repo is here, but this computer is not in line with it: %w (use the same repo address)", err)
	}
	return res, err
}

func refusedImport(err error) error {
	var folder *PathTypeError
	if errors.As(err, &folder) {
		return fmt.Errorf("the setup repo hasn't been brought to this computer: %w (use the same repo address)", err)
	}
	return err
}

// lookAtImport looks for blocked paths without writing a setup into the home.
func (c *Client) lookAtImport(ctx context.Context, from string, cat catalog, res *Result) error {
	look, clean, err := c.scratchSource()
	if err != nil {
		return err
	}
	defer clean()
	if err := look.cloneAndCheck(ctx, from, cat); err != nil {
		return err
	}
	if c.dryRun {
		choices, err := look.loadChoices(cat)
		if err != nil {
			return err
		}
		res.MiseMissing = c.miseMissingFor(choices.setupTools(cat))
	}
	return nil
}

// freeSourceMode accepts only a missing or empty source directory. It
// returns the mode to give the finished repo.
func (c *Client) freeSourceMode() (fs.FileMode, error) {
	info, err := os.Lstat(c.source)
	if errors.Is(err, fs.ErrNotExist) {
		return 0o700, nil
	}
	if err != nil {
		return 0, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return 0, fmt.Errorf("the setup directory %q is a symbolic link. Use an ordinary directory or leave the path unused", c.source)
	}
	entries, err := os.ReadDir(c.source)
	if err != nil {
		return 0, err
	}
	if len(entries) != 0 {
		return 0, fmt.Errorf("%s already holds a chezmoi repo that Lodge did not create", c.source)
	}
	return info.Mode(), nil
}

// previewCreate fills res with what starting a new setup would do, and
// changes nothing. It returns the *ConflictError that the setup would
// return.
func (c *Client) previewCreate(ctx context.Context, opts SetupOptions, cat catalog, res *Result, starterFiles []starterBashFile) error {
	res.DryRun = true
	choices, err := c.newChoices(ctx, opts, cat)
	if err != nil {
		return err
	}
	if err := c.scanEntryFiles(ctx); err != nil {
		return err
	}
	look, clean, err := c.scratchSource()
	if err != nil {
		return err
	}
	defer clean()
	if err := os.Mkdir(look.source, 0o700); err != nil {
		return err
	}
	if err := look.initSetupRepo(ctx); err != nil {
		return err
	}
	if err := look.checkInitialWrites(ctx, choices, cat, starterFiles); err != nil {
		return err
	}
	res.Tools = choices.setupTools(cat)
	res.MiseMissing = c.miseMissingFor(res.Tools)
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
	for _, f := range starterFiles {
		would = append(would, f.rel())
	}
	for _, f := range entryFiles {
		data, err := os.ReadFile(c.abs(f.rel))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err != nil || f.adopted(string(data), starterFiles) != string(data) {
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

// stageSource builds or clones the repo beside its final location. The
// source gets the whole repo in one rename. An interrupted call can leave
// its staging directory behind; no other call uses or removes it.
func (c *Client) stageSource(build func(*Client) error) (err error) {
	mode, err := c.freeSourceMode()
	if err != nil {
		return err
	}
	parent := filepath.Dir(c.source)
	if err := os.MkdirAll(parent, 0o777); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(parent, ".lodge-setup-")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(dir))
		}
	}()
	staged := *c
	staged.source = dir
	if err := build(&staged); err != nil {
		return err
	}
	if err := os.Chmod(dir, mode); err != nil {
		return err
	}
	// Unlike os.Rename, the kernel can replace an empty directory in
	// the same operation. It refuses a nonempty directory or a link.
	if err := syscall.Rename(dir, c.source); err != nil {
		return &os.LinkError{Op: "rename", Old: dir, New: c.source, Err: err}
	}
	return nil
}

// cloneAndCheck checks the actual checkout before it can be put in place.
// The remote or the home may have changed since the first look.
func (c *Client) cloneAndCheck(ctx context.Context, from string, cat catalog) error {
	if _, err := c.run(ctx, c.home, network, c.git, "clone", "--quiet", "--origin="+remoteName, "--", from, c.source); err != nil {
		return err
	}
	if err := c.checkoutSetupBranch(ctx, from); err != nil {
		return err
	}
	has, err := c.hasSetup()
	if err != nil {
		return err
	}
	if !has {
		return fmt.Errorf("%s is not a setup that Lodge created: it has no %s", from, choicesFile)
	}
	if _, _, _, err := c.sourceTargets(ctx); err != nil {
		return err
	}
	choices, err := c.loadChoices(cat)
	if err != nil {
		return err
	}
	if err := c.checkGenerated(choices, cat); err != nil {
		return err
	}
	return c.checkIgnoredWrites(ctx, generatedPaths(choices, cat)...)
}

const setupBranch = "main"

// checkoutSetupBranch keeps the branch Git checked out. When the remote's
// HEAD points to a branch that does not exist, use the main that a new
// setup sends. Set the upstream here; do not change the remote's HEAD.
func (c *Client) checkoutSetupBranch(ctx context.Context, from string) error {
	if _, err := c.gitSource(ctx, nil, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); err == nil {
		return nil
	} else {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return err
		}
	}
	refs := "refs/remotes/" + remoteName + "/"
	out, err := c.gitSource(ctx, nil, "for-each-ref", "--format=%(refname)", refs, "refs/tags/")
	if err != nil {
		return err
	}
	names := strings.Fields(out)
	if slices.Contains(names, refs+setupBranch) {
		_, err := c.gitSource(ctx, nil, "switch", "--quiet", "--track", "-c", setupBranch, refs+setupBranch)
		return err
	}
	if len(names) == 0 {
		return fmt.Errorf("the repo at %s has no commits. Send your setup to it first, then try again", from)
	}
	return fmt.Errorf("the repo at %s has no default branch to check out and no %s branch. Set its default branch to the branch that holds your setup, then try again", from, setupBranch)
}

// create starts a new setup: a Git repo in the source directory with the
// person's own startup files, Lodge's generated files and a first commit.
func (c *Client) create(ctx context.Context, opts SetupOptions, cat catalog, res *Result, starterFiles []starterBashFile) error {
	choices, err := c.newChoices(ctx, opts, cat)
	if err != nil {
		return err
	}
	res.Tools = choices.setupTools(cat)
	if err := c.scanEntryFiles(ctx); err != nil {
		return err
	}
	var commit string
	if err := c.stageSource(func(staged *Client) error {
		var err error
		commit, err = staged.buildSetup(ctx, choices, cat, res, starterFiles)
		if err != nil {
			return err
		}
		_, _, _, err = staged.sourceTargets(ctx)
		return err
	}); err != nil {
		return err
	}
	res.Created, res.Commit, res.Subject = true, commit, startSubject
	return nil
}

func (c *Client) initSetupRepo(ctx context.Context) error {
	_, err := c.gitSource(ctx, nil, "init", "--quiet", "--initial-branch="+setupBranch)
	return err
}

// checkInitialWrites lets chezmoi name the adopted entry files without
// changing the real home, then checks all paths needed in the first commit.
func (c *Client) checkInitialWrites(ctx context.Context, choices Choices, cat catalog, starterFiles []starterBashFile) error {
	dest, err := os.MkdirTemp("", "lodge-entries-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dest) }()
	args := []string{"--destination", dest, "add", "--secrets=ignore", "--"}
	for _, f := range entryFiles {
		old, err := os.ReadFile(c.abs(f.rel))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		path := filepath.Join(dest, f.rel)
		if err := os.WriteFile(path, []byte(f.adopted(string(old), starterFiles)), 0o644); err != nil {
			return err
		}
		if info, err := os.Lstat(c.abs(f.rel)); err == nil {
			if err := os.Chmod(path, info.Mode().Perm()); err != nil {
				return err
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		args = append(args, path)
	}
	paths, err := c.previewSourceWrites(ctx, args...)
	if err != nil {
		return err
	}
	return c.checkIgnoredWrites(ctx, append(paths, initialSourcePaths(choices, cat, starterFiles)...)...)
}

// initialSourcePaths lists the source files Lodge writes for the first commit,
// apart from the entry files named by chezmoi.
func initialSourcePaths(choices Choices, cat catalog, starterFiles []starterBashFile) []string {
	paths := generatedPaths(choices, cat)
	for _, f := range starterFiles {
		paths = append(paths, f.sourcePath())
	}
	return paths
}

// buildSetup prepares the initial commit in the staging directory.
func (c *Client) buildSetup(ctx context.Context, choices Choices, cat catalog, res *Result, starterFiles []starterBashFile) (string, error) {
	if err := c.initSetupRepo(ctx); err != nil {
		return "", err
	}
	if err := c.checkInitialWrites(ctx, choices, cat, starterFiles); err != nil {
		return "", err
	}

	if err := c.seedStarterBash(starterFiles); err != nil {
		return "", err
	}

	// The person's own files: keep what they hold, and put Lodge's entry
	// at the top, after a byte order mark if present. `chezmoi add`
	// records them, so the apply sees no conflict.
	var own []string
	for _, f := range entryFiles {
		b, err := c.adopt(f, starterFiles)
		if err != nil {
			return "", err
		}
		if b != nil {
			res.Backups = append(res.Backups, *b)
		}
		own = append(own, c.abs(f.rel))
	}
	if _, err := c.cz(ctx, append([]string{"add"}, own...)...); err != nil {
		return "", err
	}
	if err := c.writeGenerated(choices, cat); err != nil {
		return "", err
	}
	copies, err := c.sourceCopies(ctx, own...)
	if err != nil {
		return "", err
	}
	return c.commit(ctx, startSubject, changeSetup, append(copies, initialSourcePaths(choices, cat, starterFiles)...)...)
}

// checkEntryFiles refuses links and checks access without creating or
// truncating anything.
func (c *Client) checkEntryFiles() error {
	for _, f := range entryFiles {
		path := c.abs(f.rel)
		refuse := func(problem, next string) error {
			return fmt.Errorf("%q cannot be used for a new Lodge setup: %s. Nothing was changed. %s, then try again", path, problem, next)
		}
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return refuse(fmt.Sprintf("it could not be inspected (%v)", err), "Check that you can access the path")
		}
		if info.Mode()&os.ModeSymlink != 0 {
			problem := "it is a symbolic link"
			if target, err := os.Readlink(path); err == nil {
				problem += fmt.Sprintf(" to %q", target)
			}
			err := refuse(problem, "Move the link aside and put a regular file there, or leave the path unused")
			if referent, statErr := os.Stat(path); statErr == nil && referent.IsDir() {
				return fmt.Errorf("%w. %w", err, &PathTypeError{Path: f.rel})
			}
			return err
		}
		if !info.Mode().IsRegular() {
			err := refuse(entryFileType(info.Mode()), "Move it aside and put a regular file there, or leave the path unused")
			if info.IsDir() {
				return fmt.Errorf("%w. %w", err, &PathTypeError{Path: f.rel})
			}
			return err
		}
		file, err := os.OpenFile(path, os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			return refuse(fmt.Sprintf("it cannot be opened for read and write access (%v)", err), "Make sure you can read and write the file")
		}
		if err := file.Close(); err != nil {
			return refuse(fmt.Sprintf("it could not be checked (%v)", err), "Make sure you can read and write the file")
		}
	}
	return nil
}

func entryFileType(mode fs.FileMode) string {
	switch {
	case mode.IsDir():
		return "it is a directory"
	case mode&os.ModeNamedPipe != 0:
		return "it is a named pipe"
	case mode&os.ModeSocket != 0:
		return "it is a socket"
	case mode&os.ModeDevice != 0:
		return "it is a device"
	default:
		return "it is not a regular file"
	}
}

// scanEntryFiles returns a *SecretFileError when a file that a new setup
// takes into the repo, ~/.bashrc or ~/.gitconfig, holds a secret. It runs
// before Setup creates the repo or changes those files.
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
// belong at the top of that file, after a byte order mark if present.
// It returns "" for a file that has no entry.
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

// hasActiveMark is a line check for Status, not a shell or Git parser.
func (f entryFile) hasActiveMark(text string) bool {
	for line := range strings.Lines(strings.TrimPrefix(text, "\ufeff")) {
		line = strings.TrimLeft(line, " \t")
		if strings.HasPrefix(line, "#") || f.rel == ".gitconfig" && strings.HasPrefix(line, ";") {
			continue
		}
		if strings.Contains(line, f.mark) {
			return true
		}
	}
	return false
}

func (c *Client) notLoaded(wouldWrite []string) ([]string, error) {
	var inactive []string
	for _, f := range entryFiles {
		if slices.Contains(wouldWrite, f.rel) {
			continue
		}
		path := c.abs(f.rel)
		info, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return inactive, err
		}
		// A link to /dev/null can turn off a startup file. Don't read
		// character devices to look for startup entries.
		if info.Mode()&os.ModeCharDevice != 0 {
			inactive = append(inactive, f.rel)
			continue
		}
		if !info.Mode().IsRegular() {
			return inactive, fmt.Errorf("%s is not a regular file", path)
		}
		data, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return inactive, err
		}
		if err == nil && !f.hasActiveMark(string(data)) {
			inactive = append(inactive, f.rel)
		}
	}
	return inactive, nil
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
// after any UTF-8 byte order mark, unless the file holds f.mark. Append
// loaders for newly seeded Bash files after the existing lines. A line is f.drop
// when it is that text from its first character, with nothing but spaces
// and tabs after it.
func (f entryFile) adopted(old string, starterFiles []starterBashFile) string {
	const bom = "\ufeff"
	text, marked := strings.CutPrefix(old, bom)
	if f.drop != "" {
		var kept strings.Builder
		for line := range strings.Lines(text) {
			if strings.TrimRight(line, " \t\r\n") != f.drop {
				kept.WriteString(line)
			}
		}
		text = kept.String()
	}
	if !strings.Contains(text, f.mark) {
		text = f.entry + text
	}
	if f.rel == ".bashrc" {
		var loaders strings.Builder
		for _, file := range starterFiles {
			line := file.loader()
			if !strings.Contains(text, line) {
				loaders.WriteString(line)
			}
		}
		if loaders.Len() > 0 {
			text = ensureNewline(text) + "\n# Begin Lodge starter Bash files\ncase $- in *i*)\n" + loaders.String() +
				";; esac\n# End Lodge starter Bash files\n"
		}
	}
	if marked {
		return bom + text
	}
	return text
}

// adopt makes the person's file what f.adopted returns. It copies an
// existing file to the backup directory before it changes it, and leaves a
// file alone that is already so.
func (c *Client) adopt(f entryFile, starterFiles []starterBashFile) (*Backup, error) {
	path := c.abs(f.rel)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, os.WriteFile(path, []byte(f.adopted("", starterFiles)), 0o644)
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
	text := f.adopted(string(old), starterFiles)
	if text == string(old) {
		return nil, nil
	}
	b, err := c.backup(f.rel)
	if err != nil {
		return nil, err
	}
	return &b, os.WriteFile(path, []byte(text), info.Mode().Perm())
}
