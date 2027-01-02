package lodge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// ConflictError lists files that stop a change without being replaced.
type ConflictError struct {
	// Existing are files that chezmoi never wrote and that the setup would
	// replace or remove. Paths are relative to the home directory.
	Existing []string
	// Edited are Lodge's own files that someone changed by hand.
	Edited []string
}

func (e *ConflictError) Error() string {
	var parts []string
	if len(e.Existing) > 0 {
		parts = append(parts, "these files already exist and would be replaced: "+strings.Join(e.Existing, ", "))
	}
	if len(e.Edited) > 0 {
		parts = append(parts, "these Lodge files were changed by hand: "+strings.Join(e.Edited, ", "))
	}
	return strings.Join(parts, "; ")
}

// statusEntry is one line of `chezmoi status`.
type statusEntry struct {
	// last is how the file differs from what chezmoi last wrote: ' ' when
	// it does not, or when chezmoi never wrote it.
	last byte
	// target is what an apply would do: 'A' add, 'M' modify, 'D' delete,
	// 'R' run a script, ' ' nothing.
	target byte
	// path is relative to the home directory, with forward slashes.
	path string
}

func parseStatus(out string) ([]statusEntry, error) {
	var entries []statusEntry
	for line := range strings.Lines(out) {
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			continue
		}
		if len(line) < 4 || line[2] != ' ' {
			return nil, fmt.Errorf("unexpected line in chezmoi status: %q", line)
		}
		entries = append(entries, statusEntry{last: line[0], target: line[1], path: line[3:]})
	}
	return entries, nil
}

// managed lists the targets chezmoi manages, as absolute paths.
func (c *Client) managed(ctx context.Context, include string, under ...string) ([]string, error) {
	args := append([]string{"managed", "--include=" + include, "--path-style=absolute", "--"}, under...)
	out, err := c.cz(ctx, args...)
	if err != nil {
		return nil, err
	}
	var paths []string
	for line := range strings.Lines(out) {
		if line = strings.TrimRight(line, "\r\n"); line != "" {
			paths = append(paths, line)
		}
	}
	return paths, nil
}

// ownConfigDir creates ~/.config when the home directory has none, and
// takes it out of what chezmoi applies.
//
// chezmoi keeps its record in ~/.config/chezmoi, and creates that
// directory, with mode 0700, before it applies anything. A ~/.config that
// did not exist when Lodge listed the targets then exists with another
// mode than the one chezmoi would give it, and chezmoi stops on that
// conflict without a message. A directory that exists is not chezmoi's to
// change, so Lodge creates it first, with the mode the XDG base directory
// specification names.
func (c *Client) ownConfigDir(f *findings) error {
	config := c.abs(".config")
	if err := os.Mkdir(config, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	f.targets = slices.DeleteFunc(f.targets, func(t string) bool { return t == config })
	return nil
}

// abs returns the absolute path of rel, a path relative to the home
// directory with forward slashes.
func (c *Client) abs(rel string) string {
	return filepath.Join(c.home, filepath.FromSlash(rel))
}

// written returns chezmoi's last-written entry records, keyed by absolute path.
func (c *Client) written(ctx context.Context) (map[string]json.RawMessage, error) {
	out, err := c.cz(ctx, "state", "dump", "--format=json")
	if err != nil {
		return nil, err
	}
	var state struct {
		EntryState map[string]json.RawMessage `json:"entryState"`
	}
	if err := json.Unmarshal([]byte(out), &state); err != nil {
		return nil, fmt.Errorf("read chezmoi's state: %w", err)
	}
	return state.EntryState, nil
}

// lodgeOwned reports whether the target path, relative to the home
// directory, is one of the files that Lodge generates.
func lodgeOwned(rel string) bool {
	return rel == miseFile || rel == sessionFile || rel == lodgeDir || strings.HasPrefix(rel, lodgeDir+"/")
}

// findings is how the home directory differs from the setup. Its paths are
// relative to the home directory unless it says otherwise.
type findings struct {
	// targets is what an apply may write, as absolute paths.
	targets []string
	plan    []targetPath
	// own are the person's own files in the setup.
	own []string
	// unsaved are the person's own files, edited since chezmoi wrote them.
	unsaved []string
	// missing are the person's own files, deleted since chezmoi wrote them.
	missing []string
	// edited are Lodge's files, changed by hand since chezmoi wrote them.
	edited []string
	// existing are files chezmoi never wrote that an apply would replace
	// or remove.
	existing []string
	// restore are targets that an apply writes without asking: Lodge's
	// files that were deleted, and Lodge's directory.
	restore []string
	// pending are changes that come from the setup repo, not from this
	// computer.
	pending []string
}

// inspect compares the home directory with the setup. It changes nothing.
func (c *Client) inspect(ctx context.Context) (findings, error) {
	var f findings
	var err error
	if f.targets, f.own, f.plan, err = c.sourceTargets(ctx); err != nil {
		return f, err
	}
	if len(f.targets) == 0 {
		return f, nil
	}
	out, err := c.cz(ctx, append([]string{"status", "--recursive=false", "--exclude=scripts"}, f.targets...)...)
	if err != nil {
		return f, err
	}
	entries, err := parseStatus(out)
	if err != nil {
		return f, err
	}
	if err := c.checkTargets(f.plan); err != nil {
		return f, err
	}
	written, err := c.written(ctx)
	if err != nil {
		return f, err
	}
	for _, e := range entries {
		info, statErr := os.Lstat(c.abs(e.path))
		exists := statErr == nil
		if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
			return f, statErr
		}
		own := lodgeOwned(e.path)
		switch {
		case exists && info.IsDir() && e.path == lodgeDir:
			f.restore = append(f.restore, e.path)
		case e.last == 'D' && own:
			f.restore = append(f.restore, e.path)
		case e.last == 'D':
			f.missing = append(f.missing, e.path)
		case e.last != ' ' && own:
			f.edited = append(f.edited, e.path)
		case e.last != ' ':
			f.unsaved = append(f.unsaved, e.path)
		case exists && e.target != 'A' && written[c.abs(e.path)] == nil:
			f.existing = append(f.existing, e.path)
		default:
			f.pending = append(f.pending, e.path)
		}
	}
	return f, nil
}

// conflict returns the *ConflictError for f, or nil when nothing is in the
// way.
func (f findings) conflict() error {
	if len(f.existing) == 0 && len(f.edited) == 0 {
		return nil
	}
	return &ConflictError{Existing: f.existing, Edited: f.edited}
}

// apply brings the home directory in line with the setup repo, in two
// steps: files first, then the install script.
//
// The first step runs with --less-interactive and --error-on-conflict, so
// chezmoi stops instead of replacing a file it did not write. With
// --less-interactive, chezmoi also refuses to run a changed run_onchange
// script, so the script runs in a second step without it.
//
// The script also runs when an installer does not hold a tool of the
// setup, although the two lists did not change: someone uninstalled the
// tool. res.NotInstalled then has the tools that are still not installed.
//
// The person's own files with edits that are not saved stay as they are.
// A file that is in the way stops the apply with a *ConflictError, unless
// replace is set: then Lodge copies it to the backup directory and writes
// over it.
func (c *Client) apply(ctx context.Context, replace bool, res *Result) error {
	return c.applyReplacing(ctx, replace, nil, res)
}

func (c *Client) applyReplacing(ctx context.Context, replace bool, expected *Replacement, res *Result, starterFiles ...starterBashFile) error {
	f, err := c.inspect(ctx)
	if err != nil {
		return err
	}
	if expected != nil {
		// Refresh may have changed which paths are in the way. Check
		// again before any backup or replacement in the home.
		if err := c.checkReplacement(f, expected); err != nil {
			return err
		}
	}
	res.Unsaved, res.Missing = f.unsaved, f.missing

	if err := c.checkTargets(f.plan); err != nil {
		return err
	}
	approved := make(map[string]entryRecord)
	for _, file := range starterFiles {
		// A file that arrived after setup planned its starter files is
		// not a replacement that the starter can approve.
		rel := file.rel()
		if slices.Contains(f.existing, rel) {
			return &ConflictError{Existing: []string{rel}}
		}
		approved[c.abs(rel)] = entryRecord{Type: "remove"}
	}
	for _, rel := range f.restore {
		path := c.abs(rel)
		t := targetPath{path: path, dir: rel == lodgeDir}
		entry, err := c.approvedEntry(t)
		if err != nil {
			return err
		}
		if entry.Type != "remove" && (!t.dir || entry.Type != "dir") {
			return &ConflictError{Existing: []string{rel}}
		}
		approved[path] = entry
	}
	keep := slices.Concat(f.unsaved, f.missing)
	if conflict := f.conflict(); conflict != nil {
		if !replace {
			return conflict
		}
		for _, rel := range slices.Concat(f.existing, f.edited) {
			path := c.abs(rel)
			var entry entryRecord
			if expected != nil {
				// Let chezmoi check the state shown in the question, not a
				// newer state read while making the backup.
				entry = expected.entries[path]
			} else {
				entry, err = c.approvedEntry(targetPath{path: path})
				if err != nil {
					return err
				}
			}
			b, err := c.backup(rel)
			if err != nil {
				return err
			}
			res.Backups = append(res.Backups, b)
			approved[path] = entry
		}
	}
	if replace {
		// The person asked for the setup's files: bring back the ones
		// they deleted.
		for _, rel := range f.missing {
			approved[c.abs(rel)] = entryRecord{Type: "remove"}
		}
		res.Missing, keep = nil, f.unsaved
	}
	if err := c.ownConfigDir(&f); err != nil {
		return err
	}
	targets := slices.DeleteFunc(slices.Clone(f.targets), func(t string) bool {
		return slices.ContainsFunc(keep, func(rel string) bool { return c.abs(rel) == t })
	})
	// Recheck the plan, including paths not in status. chezmoi's own
	// conflict check still runs after this, even for an approved file.
	if err := c.checkTargets(f.plan); err != nil {
		return err
	}
	if err := c.applyFiles(ctx, targets, approved, f.plan); err != nil {
		return err
	}
	missing, err := c.missingTools(ctx)
	if err != nil {
		return err
	}
	res.MiseMissing = c.miseMissingFor(missing)
	if len(missing) > 0 {
		if err := c.forgetScript(ctx); err != nil {
			return err
		}
	}
	scripts, err := c.managed(ctx, "scripts")
	if err != nil {
		return err
	}
	if len(scripts) > 0 {
		out, err := c.czScript(ctx, append([]string{"apply", "--recursive=false", "--include=scripts", "--error-on-conflict"}, scripts...)...)
		res.ScriptOutput = out
		if err != nil {
			return fmt.Errorf("run the install script: %w", err)
		}
	}
	if len(missing) > 0 {
		if res.NotInstalled, err = c.missingTools(ctx); err != nil {
			return err
		}
	}
	res.MiseMissing = c.miseMissingFor(res.NotInstalled)
	// The diagnostic must not turn an applied setup into a failed apply.
	res.NotLoaded, _ = c.notLoaded(nil)
	return nil
}

// scriptTarget is the install script as chezmoi names it in its record:
// where the script would be in the home directory.
const scriptTarget = ".chezmoiscripts/lodge-install.sh"

// forgetScript takes the install script out of chezmoi's record, so that
// the next apply runs it. chezmoi runs a run_onchange script when its text
// differs from the text in that record. The rendered text includes a
// digest of each install list.
//
// It reads the key from the record itself: chezmoi writes the home
// directory there by the name it knows it by.
func (c *Client) forgetScript(ctx context.Context) error {
	out, err := c.cz(ctx, "state", "dump", "--format=json")
	if err != nil {
		return fmt.Errorf("read chezmoi's record: %w", err)
	}
	var record struct {
		Entries map[string]struct {
			Type string `json:"type"`
		} `json:"entryState"`
	}
	if err := json.Unmarshal([]byte(out), &record); err != nil {
		return fmt.Errorf("read chezmoi's record: %w", err)
	}
	for key, entry := range record.Entries {
		if entry.Type != "script" || !strings.HasSuffix(filepath.ToSlash(key), "/"+scriptTarget) {
			continue
		}
		if _, err := c.cz(ctx, "state", "delete", "--bucket=entryState", "--key="+key); err != nil {
			return fmt.Errorf("make chezmoi run the install script again: %w", err)
		}
	}
	return nil
}

// previewApply fills res with what apply would do, and changes nothing. It
// returns the *ConflictError that apply would return.
func (c *Client) previewApply(ctx context.Context, replace bool, res *Result) error {
	res.DryRun = true
	f, err := c.inspect(ctx)
	if err != nil {
		return err
	}
	res.Unsaved, res.Missing = f.unsaved, f.missing
	would := slices.Concat(f.pending, f.restore)
	if conflict := f.conflict(); conflict != nil && !replace {
		return conflict
	}
	if replace {
		would = slices.Concat(would, f.existing, f.edited, f.missing)
		res.Missing = nil
	}
	slices.Sort(would)
	script, err := c.scriptPending(ctx)
	if err != nil {
		return err
	}
	if !script {
		// The script also runs for a tool that its installer lost.
		missing, err := c.missingTools(ctx)
		if err != nil {
			return err
		}
		res.MiseMissing = c.miseMissingFor(missing)
		script = len(missing) > 0
	} else if !c.hasMise() {
		cat, err := loadCatalog()
		if err != nil {
			return err
		}
		choices, err := c.loadChoices(cat)
		if err != nil {
			return err
		}
		res.MiseMissing = c.miseMissingFor(choices.setupTools(cat))
	}
	if script {
		would = append(would, InstallScript)
	}
	res.Would = mergeWould(res.Would, would)
	res.NotLoaded, _ = c.notLoaded(res.Would)
	return nil
}

// scriptPending reports whether an apply would run the install script.
func (c *Client) scriptPending(ctx context.Context) (bool, error) {
	out, err := c.cz(ctx, "status", "--include=scripts")
	if err != nil {
		return false, err
	}
	scripts, err := parseStatus(out)
	return len(scripts) > 0, err
}

// lock takes the setup's lock, so the command and the window cannot change
// the repo at the same time. The kernel releases it when the process ends.
func (c *Client) lock() (unlock func(), err error) {
	path := c.abs(lockFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	return flock(f)
}

// flock takes an exclusive lock and takes ownership of f, closing it on
// failure or when the caller releases the lock.
func flock(f *os.File) (func(), error) {
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrLocked
		}
		return nil, fmt.Errorf("lock %s: %w", f.Name(), err)
	}
	return func() { _ = f.Close() }, nil
}

// Backup is a copy of a file or symbolic link before Lodge changed it.
type Backup struct {
	// Path is the file, relative to the home directory.
	Path string
	// Copy is the absolute path of the copy. A copied link has the same
	// target text as the original, relative to its original location.
	Copy string
}

// backup copies the entry at rel (relative to the home directory) into the
// backup directory of this moment, without following a link at rel.
func (c *Client) backup(rel string) (Backup, error) {
	src := c.abs(rel)
	info, err := c.checkTarget(targetPath{path: src})
	if err != nil {
		return Backup{}, err
	}
	if info == nil {
		return Backup{}, &os.PathError{Op: "backup", Path: src, Err: fs.ErrNotExist}
	}
	var link string
	var data []byte
	if info.Mode()&fs.ModeSymlink != 0 {
		link, err = os.Readlink(src)
	} else {
		data, err = os.ReadFile(src)
	}
	if err != nil {
		return Backup{}, err
	}
	stamp := c.now().UTC().Format("20060102T150405Z")
	root := filepath.Join(c.abs(backupDir), stamp)
	if err := checkLinkedParents(root, rel, func(parent string) error {
		return fmt.Errorf("a backup folder is a link: %s", filepath.Join(root, parent))
	}); err != nil {
		return Backup{}, err
	}
	first := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(first), 0o700); err != nil {
		return Backup{}, err
	}
	// Two backups of one file in the same second get numbered names.
	dst := first
	for n := 1; ; n++ {
		err := writeBackup(dst, link, data, info.Mode().Perm())
		if !errors.Is(err, fs.ErrExist) {
			return Backup{Path: rel, Copy: dst}, err
		}
		dst = fmt.Sprintf("%s.%d", first, n)
	}
}

func writeBackup(dst, link string, data []byte, mode fs.FileMode) error {
	if link != "" {
		return os.Symlink(link, dst)
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return werr
}
