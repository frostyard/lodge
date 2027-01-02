package lodge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// HistorySecretError names the source path of a secret in an outgoing
// blob. The path need not exist in the current checkout.
type HistorySecretError struct {
	Path, Found string
	Branch      string
	// RemoteTip is empty for a destination with no branch. ContainsTip
	// means the local branch contains the tip that Sync queried.
	RemoteTip   string
	ContainsTip bool
	// Merging means the staged merge, not an existing commit, was refused.
	Merging bool
}

func (e *HistorySecretError) Error() string {
	where := "the commits to send"
	if e.Merging {
		where = "the merge that Sync would send"
	}
	return fmt.Sprintf("setup repo file %q seems to hold a secret in %s: %s; nothing was sent", e.Path, where, strings.TrimSuffix(e.Found, "."))
}

// scanOutgoing scans the blob versions added or changed by every outgoing
// commit, not just the difference between the tips. A merge's combined
// diff covers new entries not taken unchanged from any parent. The parents
// are either scanned in their own right or already on the destination.
func (c *Client) scanOutgoing(ctx context.Context, env []string, revisions string, refusal HistorySecretError) error {
	if c.skipScan {
		return nil
	}
	out, err := c.gitSource(ctx, env, "log", "--format=", "--no-show-signature", "--raw", "--root",
		"--diff-merges=combined", "--no-renames", "--no-abbrev", "--no-color", "--no-relative", "--diff-filter=AMT", "-z", revisions, "--")
	if err != nil {
		return err
	}
	return c.scanBlobs(ctx, env, out, refusal)
}

// scanMerge runs before the merge commit and before apply. Changes only
// on the incoming side are not sent back, so compare the index with that
// side. This also scans a blob newly made by the merge or by regeneration.
func (c *Client) scanMerge(ctx context.Context, theirs string) error {
	if c.skipScan {
		return nil
	}
	out, err := c.gitSource(ctx, nil, "diff", "--cached", "--raw", "--no-renames", "--no-abbrev",
		"--no-color", "--no-relative", "--diff-filter=AMT", "-z", theirs, "--")
	if err != nil {
		return err
	}
	return c.scanBlobs(ctx, nil, out, HistorySecretError{Merging: true})
}

type outgoingBlob struct{ id, path string }

// outgoingBlobs reads Git's NUL-separated raw diff records. One colon
// marks each parent in the header. After the modes are the old and new
// object IDs, then the status, then (after NUL) the unchanged path bytes.
func outgoingBlobs(raw string) ([]outgoingBlob, error) {
	var blobs []outgoingBlob
	seen := make(map[string]bool)
	entries := nulPaths(raw)
	for i := 0; i < len(entries); i++ {
		header := strings.TrimSpace(entries[i])
		if header == "" {
			continue
		}
		parents := len(header) - len(strings.TrimLeft(header, ":"))
		fields := strings.Fields(header)
		if parents == 0 || len(fields) != 2*(parents+1)+1 || i+1 >= len(entries) {
			return nil, errors.New("cannot read the paths of the outgoing Git changes")
		}
		i++
		mode, id := fields[parents], fields[len(fields)-2]
		if mode == "160000" || seen[id] {
			continue // Gitlinks are not blobs.
		}
		seen[id] = true
		blobs = append(blobs, outgoingBlob{id, entries[i]})
	}
	return blobs, nil
}

func (c *Client) scanBlobs(ctx context.Context, env []string, raw string, refusal HistorySecretError) error {
	blobs, err := outgoingBlobs(raw)
	if err != nil {
		return err
	}
	// Bound the number of arguments and the number of copies on disk.
	for batch := range slices.Chunk(blobs, 64) {
		if err := c.scanBlobBatch(ctx, env, batch, refusal); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) scanBlobBatch(ctx context.Context, env []string, blobs []outgoingBlob, refusal HistorySecretError) error {
	root, err := os.MkdirTemp("", "lodge-scan-blobs-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(root) }()
	scan := *c
	scan.home = root
	var names []string
	for i, blob := range blobs {
		name := strconv.Itoa(i)
		if err := c.copyBlob(ctx, env, filepath.Join(root, name), blob.id); err != nil {
			return fmt.Errorf("read the outgoing blob of %q: %w", blob.path, err)
		}
		names = append(names, name)
	}
	err = scan.scan(ctx, names...)
	var secret *SecretFileError
	if errors.As(err, &secret) {
		i, convErr := strconv.Atoi(secret.Path)
		if convErr == nil && i >= 0 && i < len(blobs) {
			refusal.Path, refusal.Found = blobs[i].path, secret.Found
			return &refusal
		}
	}
	return err
}

// copyBlob writes Git's bytes directly, not a filtered checkout or a
// symlink target. Even a large blob need not fit in Lodge's memory.
func (c *Client) copyBlob(ctx context.Context, env []string, path, id string) error {
	cmd, err := c.command(ctx, c.git, "cat-file", "blob", id)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	cmd.Dir, cmd.Env = c.source, append(slices.Clone(c.env), env...)
	cmd.Stdout = file
	return errors.Join(cmd.Run(), file.Close())
}
