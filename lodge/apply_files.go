package lodge

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
)

// entryRecord is the part of chezmoi's entry state used by its conflict
// check. Record the approved state, not permission to overwrite whatever
// is at the path by the time chezmoi gets to it.
type entryRecord struct {
	Type           string      `json:"type"`
	Mode           fs.FileMode `json:"mode,omitempty"`
	ContentsSHA256 string      `json:"contentsSHA256,omitempty"`
}

func (c *Client) approvedEntry(t targetPath) (entryRecord, error) {
	info, err := c.checkTarget(t)
	if err != nil {
		return entryRecord{}, err
	}
	switch {
	case info == nil:
		return entryRecord{Type: "remove"}, nil
	case info.IsDir():
		return entryRecord{Type: "dir", Mode: fs.ModeDir | info.Mode().Perm()}, nil
	case info.Mode().IsRegular():
		data, err := os.ReadFile(t.path)
		return entryRecord{Type: "file", Mode: info.Mode().Perm(), ContentsSHA256: fmt.Sprintf("%x", sha256.Sum256(data))}, err
	case info.Mode()&fs.ModeSymlink != 0:
		name, err := os.Readlink(t.path)
		return entryRecord{Type: "symlink", ContentsSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(name)))}, err
	default:
		return entryRecord{}, fmt.Errorf("%s is not a regular file or a link", t.path)
	}
}

// ErrReplacementChanged means the files no longer match a replacement approval.
var ErrReplacementChanged = errors.New("the files to write again have changed; Lodge did not replace them")

// Replacement records the home entries listed in a replacement question.
// It contains their state, not permission to replace later versions.
type Replacement struct {
	entries map[string]entryRecord
}

func (c *Client) replacementFor(f findings) (*Replacement, error) {
	r := &Replacement{entries: make(map[string]entryRecord)}
	for _, rel := range slices.Concat(f.missing, f.edited, f.existing) {
		path := c.abs(rel)
		entry, err := c.approvedEntry(targetPath{path: path})
		if err != nil {
			return nil, err
		}
		r.entries[path] = entry
	}
	return r, nil
}

func (c *Client) checkReplacement(f findings, expected *Replacement) error {
	current, err := c.replacementFor(f)
	if err != nil {
		return err
	}
	if !maps.Equal(current.entries, expected.entries) {
		return ErrReplacementChanged
	}
	return nil
}

func (c *Client) setEntry(ctx context.Context, path string, value json.RawMessage) error {
	args := []string{"state", "set", "--bucket=entryState", "--key=" + path, "--value=" + string(value)}
	if value == nil {
		args = []string{"state", "delete", "--bucket=entryState", "--key=" + path}
	}
	_, err := c.cz(ctx, args...)
	return err
}

func (c *Client) applyFiles(ctx context.Context, targets []string, approved map[string]entryRecord, plan []targetPath) error {
	if len(targets) == 0 {
		return nil
	}
	written, err := c.written(ctx)
	if err != nil {
		return err
	}
	var recorded []string
	rollback := func(cause error) error {
		for _, p := range recorded {
			cause = errors.Join(cause, c.setEntry(ctx, p, written[p]))
		}
		return cause
	}
	for _, t := range plan {
		if !slices.Contains(targets, t.path) {
			continue
		}
		var old entryRecord
		if data := written[t.path]; data != nil {
			if err := json.Unmarshal(data, &old); err != nil {
				return rollback(err)
			}
		}
		entry, ok := approved[t.path]
		if !ok {
			// If the old record's type would authorize replacing the
			// opposite kind of path, authorize absence instead. A folder
			// where a file goes (or vice versa) must still trip the check.
			switch old.Type {
			case "", "remove":
				continue
			case "dir":
				if t.dir {
					continue
				}
			default:
				if !t.dir {
					continue
				}
			}
			entry = entryRecord{Type: "remove"}
		}
		data, err := json.Marshal(entry)
		if err != nil {
			return rollback(err)
		}
		if err := c.setEntry(ctx, t.path, data); err != nil {
			return rollback(err)
		}
		recorded = append(recorded, t.path)
	}
	if err := c.checkTargets(plan); err != nil {
		return rollback(err)
	}
	args := append([]string{"apply", "--force=false", "--interactive=false", "--less-interactive", "--error-on-conflict", "--keep-going=false", "--recursive=false", "--exclude=scripts"}, targets...)
	if _, err := c.cz(ctx, args...); err != nil {
		if typeErr := c.checkTargets(plan); typeErr != nil {
			return rollback(typeErr)
		}
		return rollback(fmt.Errorf("apply the files: %w", err))
	}
	return nil
}
