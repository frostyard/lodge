package lodge

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// PastChange is one change in a setup's history: a commit of the setup
// repo.
type PastChange struct {
	// Commit is the commit's full name.
	Commit string
	// Subject is its first line, which says what the change did.
	Subject string
	// When is when the change was made, by the clock of the computer
	// that made it.
	When time.Time
	// ByLodge is false for a commit that Lodge did not make: one made by
	// hand in the setup repo.
	ByLodge bool
}

// History is what History returns: the changes of a setup.
type History struct {
	// Changes are the setup's changes, the newest first.
	Changes []PastChange
	// More is true when the setup has older changes than Changes lists.
	More bool
	// CannotUndo says why Undo does not reverse the newest change. It is
	// empty when that change is of a kind that Undo reverses. Undo can
	// still stop for another reason, as every change can: a file that is
	// in the way, or a commit that is not made.
	CannotUndo string
}

// History lists the changes of the setup, the newest first, at most limit
// of them; a limit of 0 or less lists all. The changes of another
// computer that Sync brought are among them. It changes nothing.
func (c *Client) History(ctx context.Context, limit int) (*History, error) {
	if err := c.checkConfig(ctx); err != nil {
		return nil, err
	}
	if err := c.requireSetup(); err != nil {
		return nil, err
	}
	// The unit separator ends a field and the record separator a commit:
	// a trailer's value ends with a line feed, so a line is no record.
	args := []string{"log", "--format=%H%x1f%ct%x1f%s%x1f%(trailers:key=" + changeTrailer + ",valueonly)%x1e"}
	if limit > 0 {
		// One more than asked says whether there are more.
		args = append(args, "-n", strconv.Itoa(limit+1))
	}
	out, err := c.gitSource(ctx, nil, append(args, "HEAD", "--")...)
	if err != nil {
		return nil, err
	}
	h := &History{}
	for record := range strings.SplitSeq(out, "\x1e") {
		record = strings.TrimSpace(record)
		if record == "" {
			continue
		}
		fields := strings.Split(record, "\x1f")
		if len(fields) != 4 {
			return nil, fmt.Errorf("unexpected output from git log: %q", record)
		}
		seconds, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("unexpected time in git log: %q", fields[1])
		}
		kind, _, _ := strings.Cut(strings.TrimSpace(fields[3]), " ")
		if len(h.Changes) == 0 {
			if err := undoRefusal(kind, fields[0], fields[2]); err != nil {
				h.CannotUndo = strings.TrimPrefix(err.Error(), ErrCannotUndo.Error()+": ")
			}
		}
		if limit > 0 && len(h.Changes) == limit {
			h.More = true
			break
		}
		h.Changes = append(h.Changes, PastChange{Commit: fields[0], Subject: fields[2], When: time.Unix(seconds, 0), ByLodge: kind != ""})
	}
	return h, nil
}

// undoRefusal returns why Undo does not reverse a commit whose
// Lodge-Change trailer starts with kind, or nil for a kind that it
// reverses. commit and subject name the commit for the person.
func undoRefusal(kind, commit, subject string) error {
	switch kind {
	case changeInstall, changeRemove, changeUndo, changeAdd, changeForget, changeGit, changeShell:
		return nil
	case changeSetup:
		return fmt.Errorf("%w: the setup has no change yet", ErrCannotUndo)
	case changeSave:
		return fmt.Errorf("%w: the last change saved your own edits, and Lodge does not take those back", ErrCannotUndo)
	case changeSync:
		return fmt.Errorf("%w: the last change put the changes of two computers together, and Lodge does not take that apart", ErrCannotUndo)
	case changeRefresh:
		return fmt.Errorf("%w: the last change wrote Lodge's own files again and left your choices as they were", ErrCannotUndo)
	}
	if len(commit) > 7 {
		commit = commit[:7]
	}
	return fmt.Errorf("%w: Lodge did not make the last commit in your setup repo (%s %s)", ErrCannotUndo, commit, subject)
}
