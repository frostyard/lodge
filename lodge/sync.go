package lodge

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const (
	changeSync = "sync"

	// remoteName is the Git remote that a setup syncs with. `git clone`
	// gives a setup that came from a repo this remote.
	remoteName = "origin"

	// combineSubject is the subject of the commit that puts the changes of
	// two computers together.
	combineSubject = "Put the changes of two computers together"
)

// ErrNoRemote means the setup repo has no Git repo to sync with.
var ErrNoRemote = errors.New("your setup is only on this computer")

// ErrUnsaved means the person's own files have edits that Save has not
// recorded. Sync brings the other computer's version of a file, so it
// starts only when this computer's version is saved.
var ErrUnsaved = errors.New("files of yours have edits that are not saved")

// SyncOptions says where Sync keeps the setup.
type SyncOptions struct {
	// To is the address of the Git repo that keeps the setup: a URL, an
	// address such as git@example.org:you/dotfiles.git, or the full path
	// of a repo on this computer. It is for a setup that syncs with no
	// repo yet. Sync refuses another address than the one the setup has.
	To string
}

// Change is one commit in a setup repo.
type Change struct {
	Commit  string
	Subject string
}

// SyncReport is what Sync did or, in a dry run, would do.
type SyncReport struct {
	// Remote is the address of the Git repo that the setup syncs with.
	Remote string
	// Branch is the branch of the setup repo, here and there.
	Branch string
	// First is true when the repo at Remote had no branches.
	First bool
	// Restored is true when First and this computer had a tracking ref
	// for the branch.
	Restored bool
	// Received are the changes that came from Remote, oldest first.
	Received []Change
	// Combined is true when both sides had changes, and Sync put them
	// together in one more commit.
	Combined bool
	// Sent are the changes that went to Remote, oldest first.
	Sent []Change
	// Behind is true in a dry run when Remote holds changes that this
	// computer does not have. Received is empty, and Sent is what this
	// computer knows of.
	Behind bool
}

// DivergedError means this computer and the repo it syncs with both
// changed the same thing, in two ways. The setup repo and the home
// directory are as they were, apart from what Sync fetched.
type DivergedError struct {
	// Remote is the address of the Git repo that the setup syncs with.
	Remote string
	// Choices says what both changed in the setup's choices, such as "the
	// version of node".
	Choices []string
	// Files are the person's own files that both changed in the same
	// place, as paths relative to the home directory.
	Files []string
}

// SendError means Git did not take this computer's changes. They are
// still in the setup repo here.
type SendError struct {
	Remote string
	Err    error
}

func (e *SendError) Error() string {
	return fmt.Sprintf("send the changes to %s: %v", e.Remote, e.Err)
}

func (e *SendError) Unwrap() error { return e.Err }

func (e *DivergedError) Error() string {
	what := strings.Join(e.Choices, ", ")
	if len(e.Files) > 0 {
		what = "the same lines of " + strings.Join(e.Files, ", ")
	}
	return fmt.Sprintf("this computer and %s both changed %s, in two ways", e.Remote, what)
}

// network is the environment of a Git call that talks to the other repo.
// Git must not ask for a name or a password: a window has no terminal.
var network = []string{"GIT_TERMINAL_PROMPT=0"}

// Sync brings the changes that the setup's Git repo holds to this
// computer, applies them, and sends the changes that this computer made.
// With opts.To it first gives a setup that syncs with no repo that repo.
//
// When both sides have changes, Sync puts them together in one more
// commit: Git merges the person's own files, and Lodge merges the choices
// and writes its own files again from them. It returns a *DivergedError
// when both changed the same choice or the same lines in two ways.
//
// Sync returns ErrUnsaved when a file of the person's has edits that are
// not saved, and a *SecretFileError when a file it would send holds a
// secret. A dry run can look at incoming files in a temporary checkout,
// but does not bring their commits into the setup repo.
func (c *Client) Sync(ctx context.Context, opts SyncOptions) (*Result, error) {
	unlock, f, err := c.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer unlock()

	if len(f.unsaved) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrUnsaved, strings.Join(f.unsaved, ", "))
	}
	cat, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	ours, err := c.loadChoices(cat)
	if err != nil {
		return nil, err
	}
	branch, err := c.branch(ctx)
	if err != nil {
		return nil, err
	}
	remote, add, err := c.remote(ctx, opts.To)
	if err != nil {
		return nil, err
	}
	theirs := "refs/remotes/" + remoteName + "/" + branch

	there, others, err := c.remoteHead(ctx, remote, branch)
	if err != nil {
		return nil, fmt.Errorf("ask %s for its last change: %w", remote, err)
	}
	if there == "" && len(others) > 0 {
		// Do not start a setup alongside branches the repo already holds.
		return nil, fmt.Errorf("the repo at %s holds something other than this setup: it has no branch %s, and it has %s",
			remote, branch, strings.Join(others, ", "))
	}
	// The remote's answer takes precedence over a stale tracking ref.
	// With no branch there, a push sends the whole setup again.
	var unsent []Change
	switch {
	case there == "":
		unsent, err = c.changes(ctx, "HEAD")
	case c.hasCommit(ctx, there):
		unsent, err = c.changes(ctx, there+"..HEAD")
	default:
		unsent, err = c.unsent(ctx, theirs)
	}
	if err != nil {
		return nil, err
	}
	// Look at incoming targets outside the home before either a dry run
	// or a real sync can accept a folder in their way.
	var incoming *Client
	if there != "" && !c.isAncestor(ctx, there) {
		look, clean, err := c.scratchSource()
		if err != nil {
			return nil, err
		}
		defer clean()
		from := remoteName
		if add {
			from = remote
		}
		if err := c.incomingSource(ctx, from, there, look); err != nil {
			return nil, fmt.Errorf("fetch the changes from %s: %w", remote, err)
		}
		incoming = look
		if _, _, _, err := look.sourceTargets(ctx); err != nil {
			return nil, err
		}
		head, err := c.gitSource(ctx, nil, "rev-parse", "HEAD")
		if err != nil {
			return nil, err
		}
		here := strings.TrimSpace(head)
		base, err := look.gitSource(ctx, nil, "merge-base", here, there)
		if err == nil {
			base = strings.TrimSpace(base)
			if err := c.checkIgnoredGit(ctx, look, base != here, base, there); err != nil {
				return nil, err
			}
		} else {
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 {
				return nil, err
			}
			// No common ancestor means there is no incoming change to check.
			// Leave the refusal to real Sync; the preview still reports Behind.
		}
	}
	if len(unsent) > 0 {
		if err := c.scan(ctx, present(f)...); err != nil {
			return nil, err
		}
	}
	rep := &SyncReport{Remote: remote, Branch: branch, First: there == "", Restored: there == "" && c.hasCommit(ctx, theirs)}
	res := &Result{Sync: rep, DryRun: c.dryRun}
	if c.dryRun {
		return res, c.previewSync(ctx, there, unsent, rep)
	}

	if add {
		if _, err := c.gitSource(ctx, nil, "remote", "add", "--", remoteName, remote); err != nil {
			return nil, err
		}
	}
	forget := func(cause error) error {
		if !add {
			return cause
		}
		// The remote is one that this call added: leave the repo as it
		// was.
		_, err := c.gitSource(ctx, nil, "remote", "remove", remoteName)
		return errors.Join(cause, err)
	}
	if !rep.First {
		fetchFrom := remoteName
		if incoming != nil {
			// Integrate the same snapshot we just checked, not a different
			// one if the branch moved while we were looking.
			fetchFrom = incoming.source
		}
		if _, err := c.gitSource(ctx, network, "fetch", "--quiet", fetchFrom, "+"+there+":"+theirs); err != nil {
			return nil, forget(fmt.Errorf("fetch the changes from %s: %w", remote, err))
		}
		base, err := c.gitSource(ctx, nil, "merge-base", "HEAD", theirs)
		if err != nil {
			return nil, forget(fmt.Errorf("the repo at %s holds something other than this setup", remote))
		}
		received, err := c.changes(ctx, "HEAD.."+theirs)
		if err != nil {
			return nil, err
		}
		if len(received) > 0 {
			if err := c.receive(ctx, cat, ours, strings.TrimSpace(base), theirs, received, res); err != nil {
				return res, err
			}
		}
		if unsent, err = c.changes(ctx, theirs+"..HEAD"); err != nil {
			return res, err
		}
	}
	if len(unsent) == 0 {
		return res, nil
	}
	args := []string{"push", "--quiet"}
	if rep.First {
		args = append(args, "--set-upstream")
	}
	if _, err := c.gitSource(ctx, network, append(args, remoteName, "HEAD:refs/heads/"+branch)...); err != nil {
		if rep.First {
			// Nothing says that the address is right.
			err = forget(err)
		}
		return res, &SendError{Remote: remote, Err: err}
	}
	rep.Sent = unsent
	return res, nil
}

// incomingSource fetches with the setup repo's Git settings but keeps
// incoming objects and the checkout in look, without updating setup refs.
func (c *Client) incomingSource(ctx context.Context, from, commit string, look *Client) error {
	format, err := c.gitSource(ctx, nil, "rev-parse", "--show-object-format")
	if err != nil {
		return err
	}
	objects, err := c.gitSource(ctx, nil, "rev-parse", "--path-format=absolute", "--git-path", "objects")
	if err != nil {
		return err
	}
	if _, err := c.gitSource(ctx, nil, "init", "--quiet", "--template=", "--object-format="+strings.TrimSpace(format), "--", look.source); err != nil {
		return err
	}
	store := filepath.Join(look.source, ".git", "objects")
	// Both fetch and checkout can read existing objects from the setup.
	if err := os.WriteFile(filepath.Join(store, "info", "alternates"), []byte(objects), 0o600); err != nil {
		return err
	}
	env := append(slices.Clone(network), "GIT_OBJECT_DIRECTORY="+store)
	// Fetch the same commit that ls-remote reported. The empty ref map
	// keeps the setup's configured tracking refs out of the fetch.
	if _, err := c.gitSource(ctx, env, "fetch", "--quiet", "--no-write-fetch-head", "--no-tags", "--no-prune",
		"--no-recurse-submodules", "--no-auto-maintenance", "--no-write-commit-graph", "--refmap=", "--", from, commit); err != nil {
		return err
	}
	_, err = look.gitSource(ctx, nil, "checkout", "--quiet", "--detach", commit, "--")
	return err
}

func (c *Client) isAncestor(ctx context.Context, commit string) bool {
	_, err := c.gitSource(ctx, nil, "merge-base", "--is-ancestor", commit, "HEAD")
	return err == nil
}

// receive brings the commits of theirs, received, into the setup repo and
// applies them. ours are the choices here, and base is the last commit
// that both sides have. Result.Sync.Received is set once the repo holds
// the commits.
func (c *Client) receive(ctx context.Context, cat catalog, ours Choices, base, theirs string, received []Change, res *Result) error {
	rep := res.Sync
	// A setup that this Lodge cannot read must not become the setup here.
	their, err := c.choicesAt(ctx, theirs, cat)
	if err != nil {
		return fmt.Errorf("the setup at %s is not one that this Lodge reads: %w", rep.Remote, err)
	}
	ahead, err := c.changes(ctx, theirs+"..HEAD")
	if err != nil {
		return err
	}
	if len(ahead) == 0 {
		if _, err := c.gitSource(ctx, nil, "merge", "--quiet", "--ff-only", "--no-overwrite-ignore", theirs); err != nil {
			return err
		}
	} else {
		start, err := c.choicesAt(ctx, base, cat)
		if err != nil {
			return err
		}
		merged, clashes := mergeChoices(start, ours, their)
		if len(clashes) > 0 {
			return &DivergedError{Remote: rep.Remote, Choices: clashes}
		}
		if err := merged.validate(cat); err != nil {
			return fmt.Errorf("the changes of this computer and of %s do not fit together: %w", rep.Remote, err)
		}
		if err := c.checkGenerated(merged, cat); err != nil {
			return err
		}
		if err := c.combine(ctx, cat, merged, theirs, res); err != nil {
			return err
		}
		rep.Combined = true
	}
	rep.Received = received
	return c.apply(ctx, false, res)
}

// combine merges theirs into the setup repo as one commit. Git merges the
// person's own files; Lodge's files come from the merged choices, whatever
// Git made of them. It returns a *DivergedError, and leaves the repo as it
// was, when Git cannot merge a file of the person's.
func (c *Client) combine(ctx context.Context, cat catalog, merged Choices, theirs string, res *Result) error {
	env := c.identityEnv(ctx)
	_, mergeErr := c.gitSource(ctx, env, "-c", "commit.gpgsign=false",
		"merge", "--quiet", "--no-ff", "--no-commit", "--no-overwrite-ignore", theirs)
	if _, err := c.gitSource(ctx, nil, "rev-parse", "--verify", "--quiet", "MERGE_HEAD"); err != nil {
		// Git did not start a merge, so there is nothing to take back.
		if mergeErr == nil {
			mergeErr = errors.New("git started no merge")
		}
		return fmt.Errorf("merge the changes from %s: %w", res.Sync.Remote, mergeErr)
	}
	abort := func(cause error) error {
		if _, err := c.gitSource(ctx, nil, "merge", "--abort"); err != nil {
			return errors.Join(cause, fmt.Errorf("take the half-made merge back: %w", err))
		}
		return cause
	}
	if err := c.writeGenerated(merged, cat); err != nil {
		return abort(err)
	}
	add := append([]string{"add", "-A", "--"}, lodgeSources...)
	if _, err := c.gitSource(ctx, nil, add...); err != nil {
		return abort(err)
	}
	out, err := c.gitSource(ctx, nil, "diff", "--name-only", "--diff-filter=U")
	if err != nil {
		return abort(err)
	}
	if unmerged := strings.Fields(out); len(unmerged) > 0 {
		files := make([]string, len(unmerged))
		for i, src := range unmerged {
			files[i] = c.targetOf(ctx, src)
		}
		slices.Sort(files)
		return abort(&DivergedError{Remote: res.Sync.Remote, Files: files})
	}
	if _, err := c.gitSource(ctx, nil, "add", "-A"); err != nil {
		return abort(err)
	}
	// `git commit` ends the merge, also when the merged files are the ones
	// this computer had.
	if _, err := c.gitSource(ctx, env, "-c", "commit.gpgsign=false",
		"commit", "--quiet", "-m", combineSubject, "-m", changeTrailer+": "+changeSync); err != nil {
		return abort(err)
	}
	head, err := c.gitSource(ctx, nil, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	res.Commit, res.Subject = strings.TrimSpace(head), combineSubject
	return nil
}

// lodgeSources are the paths in the source directory that Lodge writes.
var lodgeSources = []string{choicesFile, srcLodgeDir, srcMiseFile, srcSessionFile, srcScript}

// targetOf returns where chezmoi writes the source file src, as a path
// relative to the home directory, or src when chezmoi does not say.
func (c *Client) targetOf(ctx context.Context, src string) string {
	out, err := c.cz(ctx, "target-path", filepath.Join(c.source, filepath.FromSlash(src)))
	if err != nil {
		return src
	}
	rel, ok := within(c.home, strings.TrimSpace(out))
	if !ok {
		return src
	}
	return rel
}

// previewSync fills rep with what Sync would do, from the last commit
// there that the other repo reports, and changes nothing.
func (c *Client) previewSync(ctx context.Context, there string, unsent []Change, rep *SyncReport) error {
	head, err := c.gitSource(ctx, nil, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	switch {
	case there == "":
		rep.Sent = unsent
		return nil
	case there == strings.TrimSpace(head):
		return nil
	}
	if c.isAncestor(ctx, there) {
		rep.Sent, err = c.changes(ctx, there+"..HEAD")
		return err
	}
	// The other repo's last commit is not part of the history here.
	rep.Behind, rep.Sent = true, unsent
	return nil
}

// branch returns the branch that the setup repo is on.
func (c *Client) branch(ctx context.Context) (string, error) {
	out, err := c.gitSource(ctx, nil, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return "", errors.New("your setup repo is not on a branch")
	}
	return strings.TrimSpace(out), nil
}

// remoteAddress returns the address of the Git repo that the setup syncs
// with, or "" when it has none.
func (c *Client) remoteAddress(ctx context.Context) string {
	out, err := c.gitSource(ctx, nil, "remote", "get-url", remoteName)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// remote returns the address that Sync works with, and whether the setup
// repo has to learn it first.
func (c *Client) remote(ctx context.Context, to string) (address string, add bool, err error) {
	have := c.remoteAddress(ctx)
	switch {
	case to == "" && have == "":
		return "", false, ErrNoRemote
	case to == "" || to == have:
		return have, false, nil
	case have != "":
		return "", false, fmt.Errorf("your setup already syncs with %s", have)
	}
	// An address that starts with a dash would be an option to Git.
	if strings.HasPrefix(to, "-") || hasControl(to) || strings.TrimSpace(to) != to {
		return "", false, fmt.Errorf("%q is not the address of a Git repo", to)
	}
	// Git reads a relative path from the setup repo, not from where the
	// person is.
	if !strings.Contains(to, ":") && !filepath.IsAbs(to) {
		return "", false, fmt.Errorf("%q is not the address of a Git repo: give a URL, or the full path of a repo on this computer", to)
	}
	return to, true, nil
}

// remoteHead asks the repo at address for the last commit of branch. It
// returns "" when that repo has no such branch, as an empty repo has not.
// others names the other branches of that repo.
func (c *Client) remoteHead(ctx context.Context, address, branch string) (commit string, others []string, err error) {
	out, err := c.gitSource(ctx, network, "ls-remote", "--heads", "--", address)
	if err != nil {
		return "", nil, err
	}
	for line := range strings.Lines(out) {
		id, ref, ok := strings.Cut(strings.TrimSpace(line), "\t")
		name, isHead := strings.CutPrefix(ref, "refs/heads/")
		switch {
		case !ok || !isHead:
		case name == branch:
			commit = id
		default:
			others = append(others, name)
		}
	}
	return commit, others, nil
}

func (c *Client) hasCommit(ctx context.Context, id string) bool {
	_, err := c.gitSource(ctx, nil, "rev-parse", "--verify", "--quiet", id+"^{commit}")
	return err == nil
}

// unsent lists the commits here that the repo the setup syncs with did not
// have when this computer last talked to it: all of them when it never
// did. theirs is the ref that holds what that repo had.
func (c *Client) unsent(ctx context.Context, theirs string) ([]Change, error) {
	if !c.hasCommit(ctx, theirs) {
		return c.changes(ctx, "HEAD")
	}
	return c.changes(ctx, theirs+"..HEAD")
}

// changes lists the commits of the range, oldest first.
func (c *Client) changes(ctx context.Context, revisions string) ([]Change, error) {
	out, err := c.gitSource(ctx, nil, "log", "--reverse", "--format=%H%x00%s", revisions, "--")
	if err != nil {
		return nil, err
	}
	var changes []Change
	for line := range strings.Lines(out) {
		commit, subject, ok := strings.Cut(strings.TrimRight(line, "\n"), "\x00")
		if ok {
			changes = append(changes, Change{Commit: commit, Subject: subject})
		}
	}
	return changes, nil
}

// choicesAt reads and validates the .lodge.toml of a commit.
func (c *Client) choicesAt(ctx context.Context, commit string, cat catalog) (Choices, error) {
	data, err := c.gitSource(ctx, nil, "show", commit+":"+choicesFile)
	if err != nil {
		return Choices{}, err
	}
	choices, err := parseChoices([]byte(data))
	if err != nil {
		return choices, err
	}
	return choices, choices.validate(cat)
}

// present returns the person's own files of f that are on this computer:
// the ones a scan can read.
func present(f findings) []string {
	var rels []string
	for _, rel := range f.own {
		if !slices.Contains(f.missing, rel) {
			rels = append(rels, rel)
		}
	}
	return rels
}

// mergeChoices puts together the choices of two computers that both
// started from base. A choice that one side changed is that side's; a
// choice that both changed in the same way is that; a choice that both
// changed in two ways is a clash, and clashes names each.
func mergeChoices(base, ours, theirs Choices) (merged Choices, clashes []string) {
	merged = Choices{Version: ours.Version, Installer: map[string]string{}, Versions: map[string]string{}}
	pick := func(what, base, ours, theirs string) string {
		switch {
		case ours == theirs, theirs == base:
			return ours
		case ours == base:
			return theirs
		}
		clashes = append(clashes, what)
		return ours
	}
	in := func(tools []string, name string) string {
		if slices.Contains(tools, name) {
			return "in"
		}
		return ""
	}
	for _, name := range union(base.Tools, ours.Tools, theirs.Tools) {
		// A tool is in or out, so one side always agrees with base.
		if pick("", in(base.Tools, name), in(ours.Tools, name), in(theirs.Tools, name)) != "" {
			merged.Tools = append(merged.Tools, name)
		}
	}
	keys := func(a, b, c map[string]string) []string {
		return union(slices.Collect(maps.Keys(a)), slices.Collect(maps.Keys(b)), slices.Collect(maps.Keys(c)))
	}
	for _, name := range keys(base.Installer, ours.Installer, theirs.Installer) {
		if v := pick("who installs "+name, base.Installer[name], ours.Installer[name], theirs.Installer[name]); v != "" {
			merged.Installer[name] = v
		}
	}
	for _, name := range keys(base.Versions, ours.Versions, theirs.Versions) {
		if v := pick("the version of "+name, base.Versions[name], ours.Versions[name], theirs.Versions[name]); v != "" {
			merged.Versions[name] = v
		}
	}
	merged.Git.Name = pick("the name for Git", base.Git.Name, ours.Git.Name, theirs.Git.Name)
	merged.Git.Email = pick("the email address for Git", base.Git.Email, ours.Git.Email, theirs.Git.Email)
	// A switch is on or off, so one side always agrees with base.
	on := func(b bool) string {
		if b {
			return "on"
		}
		return ""
	}
	merged.Git.Aliases = pick("", on(base.Git.Aliases), on(ours.Git.Aliases), on(theirs.Git.Aliases)) != ""
	merged.Git.Defaults = pick("", on(base.Git.Defaults), on(ours.Git.Defaults), on(theirs.Git.Defaults)) != ""
	return merged, clashes
}

// union returns every string of lists once, in order.
func union(lists ...[]string) []string {
	all := slices.Concat(lists...)
	slices.Sort(all)
	return slices.Compact(all)
}
