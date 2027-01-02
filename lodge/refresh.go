package lodge

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// changeRefresh is the kind of the change that writes Lodge's files again
// from the same choices.
const changeRefresh = "refresh"

// refreshSubject is the subject of that change's commit.
const refreshSubject = "Write Lodge's files again"

// stale returns Lodge's files in the setup repo that this Lodge writes
// differently from the choices, as paths in the source directory, sorted:
// a file whose content differs, a file that is not there, and a file of
// Lodge's folder that the choices do not give. A release of Lodge can
// change the lines of a tool; the choices stay the same (ADR-0015).
func (c *Client) stale(choices Choices, cat catalog) ([]string, error) {
	files := render(choices, cat)
	var stale []string
	for src, content := range files {
		old, err := os.ReadFile(filepath.Join(c.source, filepath.FromSlash(src)))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if err != nil || string(old) != content {
			stale = append(stale, src)
		}
	}
	entries, err := os.ReadDir(filepath.Join(c.source, filepath.FromSlash(srcLodgeDir)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, entry := range entries {
		src := srcLodgeDir + "/" + entry.Name()
		if _, ok := files[src]; !ok {
			stale = append(stale, src)
		}
	}
	slices.Sort(stale)
	return stale, nil
}

// refresh writes Lodge's files in the setup repo again when this Lodge
// writes them differently from the choices, and commits that as one change.
// It does nothing for a repo whose files are the ones this Lodge writes. A
// dry run adds what it would write to res and changes nothing.
//
// Without replace, a file that is in the way stops it before the repo
// changes, with the *ConflictError that the apply would return.
func (c *Client) refresh(ctx context.Context, cat catalog, replace bool, res *Result) error {
	choices, err := c.loadChoices(cat)
	if err != nil {
		return err
	}
	if _, _, _, err := c.sourceTargets(ctx); err != nil {
		return err
	}
	if err := c.checkGenerated(choices, cat); err != nil {
		return err
	}
	paths := generatedPaths(choices, cat)
	if err := c.checkIgnoredWrites(ctx, paths...); err != nil {
		return err
	}
	stale, err := c.stale(choices, cat)
	if err != nil || len(stale) == 0 {
		return err
	}
	if err := c.checkIgnoredGenerated(ctx, cat); err != nil {
		return err
	}
	if c.dryRun {
		res.Subject = refreshSubject
		res.Would = mergeWould(res.Would, wouldFrom(stale))
		return nil
	}
	if err := c.requireCleanSource(ctx); err != nil {
		return err
	}
	if !replace {
		f, err := c.inspect(ctx)
		if err != nil {
			return err
		}
		if err := f.conflict(); err != nil {
			return err
		}
	}
	if err := c.writeGenerated(choices, cat); err != nil {
		return err
	}
	commit, err := c.commit(ctx, refreshSubject, changeRefresh, paths...)
	if errors.Is(err, ErrNoChange) {
		// A refresh need not result in a commit.
		return nil
	}
	if err != nil {
		return err
	}
	res.Commit, res.Subject = commit, refreshSubject
	return nil
}

// wouldFrom returns what writing the stale files of the setup repo again
// changes on this computer: the place of each in the home directory, and
// InstallScript when the script or one of its install lists changes.
func wouldFrom(stale []string) []string {
	var would []string
	for _, src := range stale {
		if rel, ok := homePath(src); ok {
			would = append(would, rel)
		}
		if src == srcBrewfile || src == srcMiseFile || src == srcScript {
			would = append(would, InstallScript)
		}
	}
	return mergeWould(would, nil)
}

// mergeWould returns the entries of both lists of what a call would write,
// each once: the paths in their order, then InstallScript when a list has
// it.
func mergeWould(a, b []string) []string {
	all := slices.Concat(a, b)
	script := slices.Contains(all, InstallScript)
	all = slices.DeleteFunc(all, func(s string) bool { return s == InstallScript })
	slices.Sort(all)
	all = slices.Compact(all)
	if script {
		all = append(all, InstallScript)
	}
	return all
}
