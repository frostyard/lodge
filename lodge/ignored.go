package lodge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// IgnoredFileError names an ignored path a setup change would take out
// or write over. Path is relative to the setup repo.
type IgnoredFileError struct{ Path string }

func (e *IgnoredFileError) Error() string {
	return fmt.Sprintf("the setup repo has an ignored path in the way: %q; move it out of the setup repo and try again", e.Path)
}

// IgnoredWriteError names source files that Git would leave out of the
// commit. Unlike an ignored path already in the way, moving them aside
// cannot help.
type IgnoredWriteError struct{ paths []string }

func (e *IgnoredWriteError) Error() string {
	var quoted []string
	for _, path := range e.paths {
		quoted = append(quoted, fmt.Sprintf("%q", path))
	}
	return fmt.Sprintf("Git would leave these files out of the setup commit: %s; adjust your Git ignore rules to allow them, then try again", strings.Join(quoted, ", "))
}

// checkIgnoredWrites asks Git about paths before they exist. Tracked files
// still go into commits even when a later ignore rule matches their names.
func (c *Client) checkIgnoredWrites(ctx context.Context, paths ...string) error {
	if len(paths) == 0 {
		return nil
	}
	var input strings.Builder
	for _, path := range paths {
		// A leading colon otherwise makes Git interpret the path as magic.
		input.WriteString("./" + path + "\x00")
	}
	out, err := c.runInput(ctx, c.source, nil, strings.NewReader(input.String()), c.git, "check-ignore", "--stdin", "-z")
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return err
	}
	if ignored := nulPaths(out); len(ignored) != 0 {
		for i, path := range ignored {
			ignored[i] = strings.TrimPrefix(path, "./")
		}
		slices.Sort(ignored)
		return &IgnoredWriteError{paths: slices.Compact(ignored)}
	}
	return nil
}

func generatedPaths(choices Choices, cat catalog) []string {
	var paths []string
	for path := range render(choices, cat) {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	return paths
}

// previewSourceWrites takes new source names from chezmoi's built-in diff.
// The name depends on the existing source directories and the target's
// contents and mode, not just on its target name.
func (c *Client) previewSourceWrites(ctx context.Context, args ...string) ([]string, error) {
	// Keep the person's source settings, but do not let presentation
	// settings hide or reverse paths, or run a text converter or a hook
	// just to make the preview. The real call still uses their config.
	out, err := c.cz(ctx, "dump-config", "--format=json")
	if err != nil {
		return nil, err
	}
	var config map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &config); err != nil {
		return nil, fmt.Errorf("read chezmoi's configuration for the source preview: %w", err)
	}
	delete(config, "diff")
	delete(config, "textConv")
	delete(config, "hooks")
	data, err := json.Marshal(config)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "lodge-preview-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return nil, err
	}
	flags := []string{"--config", path, "--dry-run", "--verbose", "--use-builtin-diff=true"}
	out, err = c.cz(ctx, append(flags, args...)...)
	if err != nil {
		return nil, err
	}
	var paths []string
	var header string
	for line := range strings.Lines(out) {
		line = strings.TrimSuffix(line, "\n")
		if p, ok := strings.CutPrefix(line, "diff --git a/"); ok {
			header = p
		} else if mode, ok := strings.CutPrefix(line, "new file mode "); ok && !strings.HasPrefix(mode, "40") {
			// In a new-file patch, the same path occurs on both sides.
			// Splitting on spaces would break paths containing them.
			n := (len(header) - len(" b/")) / 2
			if n <= 0 || header != header[:n]+" b/"+header[:n] {
				return nil, fmt.Errorf("read the new source path from chezmoi's preview: %q", header)
			}
			paths = append(paths, header[:n])
		} else if path, ok := strings.CutPrefix(line, "rename to "); ok {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

// sourceCopies finds the actual source paths of the named targets. A
// successful Keep must put a source copy in Git, not just in chezmoi.
func (c *Client) sourceCopies(ctx context.Context, abs ...string) ([]string, error) {
	var paths []string
	for _, target := range abs {
		out, err := c.cz(ctx, "source-path", "--", target)
		if err != nil {
			return nil, err
		}
		path := strings.TrimSuffix(out, "\n")
		rel, ok := within(c.source, path)
		if !ok {
			return nil, fmt.Errorf("the source copy of %q is outside the setup repo: %q", target, path)
		}
		if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("chezmoi did not write a source copy of %q", target)
		} else if err != nil {
			return nil, err
		}
		paths = append(paths, rel)
	}
	return paths, nil
}

func (c *Client) ignoredFiles(ctx context.Context) ([]string, error) {
	out, err := c.gitSource(ctx, nil, "ls-files", "-z", "--others", "--ignored", "--exclude-standard")
	return nulPaths(out), err
}

func nulPaths(out string) []string {
	if out == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
}

// protectIgnored checks leaf writes and whole subtrees removed or rewritten.
// A write can also be in the way of an ignored path's parent or child.
func protectIgnored(ignored []string, paths ...string) error {
	for _, path := range ignored {
		p := strings.TrimSuffix(path, "/") // Git marks embedded repos as folders.
		for _, changed := range paths {
			if p == changed || strings.HasPrefix(p, changed+"/") || strings.HasPrefix(changed, p+"/") {
				return &IgnoredFileError{Path: p}
			}
		}
	}
	return nil
}

// ignoredPersonalFiles leaves out the exact paths Lodge generates, not
// other paths in the same directory (or entries below a generated path).
func (c *Client) ignoredPersonalFiles(ctx context.Context, cat catalog) ([]string, error) {
	ignored, err := c.ignoredFiles(ctx)
	return slices.DeleteFunc(ignored, func(path string) bool {
		switch path {
		case choicesFile, srcBrewfile, srcShellFile, srcGitFile, srcMiseFile, srcSessionFile, srcScript:
			return true
		}
		if name, ok := strings.CutPrefix(path, srcLodgeDir+"/"); ok && name != "" {
			for _, tool := range cat {
				if name == tool.Settings {
					return true
				}
			}
		}
		return false
	}), err
}

func (c *Client) checkIgnoredGenerated(ctx context.Context, cat catalog) error {
	ignored, err := c.ignoredPersonalFiles(ctx, cat)
	if err != nil {
		return err
	}
	return protectIgnored(ignored, lodgeSources...)
}

func (c *Client) checkIgnoredUndo(ctx context.Context, cat catalog) error {
	ignored, err := c.ignoredPersonalFiles(ctx, cat)
	if err != nil || len(ignored) == 0 {
		return err
	}
	if err := protectIgnored(ignored, lodgeSources...); err != nil {
		return err
	}
	out, err := c.gitSource(ctx, nil, "diff", "--no-renames", "--name-only", "-z", "--diff-filter=ACMRT", "HEAD", "HEAD^", "--")
	if err != nil {
		return err
	}
	return protectIgnored(ignored, nulPaths(out)...)
}

func (c *Client) checkIgnoredIncoming(ctx context.Context, look *Client, cat catalog, commit string) error {
	ignored, err := c.ignoredPersonalFiles(ctx, cat)
	if err != nil || len(ignored) == 0 {
		return err
	}
	out, err := look.gitSource(ctx, nil, "ls-tree", "-r", "-z", "--name-only", commit)
	if err != nil {
		return err
	}
	atEntry := protectIgnored(ignored, nulPaths(out)...)
	atGenerated := protectIgnored(ignored, lodgeSources...)
	blocked := atEntry
	if blocked == nil {
		blocked = atGenerated
	}
	if blocked == nil {
		return nil
	}

	// Only a merge can remove an extra in Lodge's source directory, and
	// unrelated histories are not integrated at all. Find where incoming
	// commits meet the local history, using the setup's shallow boundaries
	// and the temporary objects. The path check itself needs only the tree.
	head, err := c.gitSource(ctx, nil, "rev-parse", "HEAD")
	if err != nil {
		return blocked
	}
	head = strings.TrimSpace(head)
	objects := "GIT_OBJECT_DIRECTORY=" + filepath.Join(look.source, ".git", "objects")
	out, err = c.gitSource(ctx, []string{objects}, "rev-list", "--boundary", head+".."+commit)
	if err != nil {
		return blocked
	}
	shared := false
	for line := range strings.Lines(out) {
		if strings.TrimSpace(line) == "-"+head {
			return atEntry // The incoming history reaches HEAD: fast-forward.
		}
		shared = shared || strings.HasPrefix(line, "-")
	}
	if shared {
		return blocked
	}
	return nil
}

// checkIgnoredTargets checks the source copies that AddFile, Save and
// RemoveFile hand to chezmoi. Chezmoi reads Git-ignored source entries.
func (c *Client) checkIgnoredTargets(ctx context.Context, rels ...string) error {
	ignored, err := c.ignoredFiles(ctx)
	if err != nil || len(ignored) == 0 {
		return err
	}
	for _, rel := range rels {
		abs := c.abs(rel)
		for target := abs; target != c.home; target = filepath.Dir(target) {
			out, err := c.cz(ctx, "source-path", "--", target)
			if err != nil {
				var failed *CommandError
				if errors.As(err, &failed) && failed.Output == "chezmoi: "+target+": not managed" {
					// Add can replace an entry in place of a parent, too.
					continue
				}
				return err
			}
			out = strings.TrimSuffix(out, "\n")
			if target != abs {
				info, err := os.Lstat(out)
				if err != nil {
					return err
				}
				if info.IsDir() {
					// Add uses an existing source directory as it is.
					break
				}
			}
			if path, ok := within(c.source, out); ok {
				if err := protectIgnored(ignored, path); err != nil {
					return err
				}
			}
			break
		}
	}
	return nil
}
