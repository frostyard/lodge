package lodge

import (
	"context"
	"errors"
	"fmt"
	"os"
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
