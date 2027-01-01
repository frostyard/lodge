package lodge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

func (c *Client) checkIgnoredGenerated(ctx context.Context) error {
	ignored, err := c.ignoredFiles(ctx)
	if err != nil {
		return err
	}
	return protectIgnored(ignored, lodgeSources...)
}

// checkIgnoredGit checks new worktree entries in the incoming or reversed
// change. Deletions by Git remove tracked entries, not ignored ones.
func (c *Client) checkIgnoredGit(ctx context.Context, look *Client, generated bool, revisions ...string) error {
	ignored, err := c.ignoredFiles(ctx)
	if err != nil || len(ignored) == 0 {
		return err
	}
	if generated {
		if err := protectIgnored(ignored, lodgeSources...); err != nil {
			return err
		}
	}
	args := append([]string{"diff", "--no-renames", "--name-only", "-z", "--diff-filter=ACMRT"}, revisions...)
	out, err := look.gitSource(ctx, nil, append(args, "--")...)
	if err != nil {
		return err
	}
	return protectIgnored(ignored, nulPaths(out)...)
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
