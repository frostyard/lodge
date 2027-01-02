package lodge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Paths of the layout (docs/specs/setup-repo.md). The source paths are
// relative to the chezmoi source directory, the target paths to the home.
const (
	choicesFile = ".lodge.toml"

	srcLodgeDir    = "dot_config/exact_lodge"
	srcMiseFile    = "dot_config/mise/conf.d/lodge.toml"
	srcSessionFile = "dot_config/environment.d/lodge.conf"
	srcScript      = ".chezmoiscripts/run_onchange_after_lodge-install.sh.tmpl"

	lodgeDir    = ".config/lodge"
	miseFile    = ".config/mise/conf.d/lodge.toml"
	sessionFile = ".config/environment.d/lodge.conf"

	lockFile  = ".local/state/lodge/lock"
	backupDir = ".local/share/lodge/backups"
)

// ErrNoChange means the request changes nothing: the tool is already in the
// setup, or no file has an edit to save.
var ErrNoChange = errors.New("nothing to change")

// ErrLocked means another Lodge process is changing this setup.
var ErrLocked = errors.New("another Lodge is changing your setup")

// ErrHasSetup means the computer already has a setup, so Setup can neither
// start one nor bring another.
var ErrHasSetup = errors.New("this computer already has a setup")

// ErrNoSetup means the source directory holds no setup that Lodge created.
var ErrNoSetup = errors.New("there is no setup here yet")

// Options says where a Client works. The zero value is the current user's
// home directory and chezmoi's default source directory.
type Options struct {
	// Home is the home directory. Default: the current user's.
	Home string
	// Source is the chezmoi source directory. Default:
	// <Home>/.local/share/chezmoi.
	Source string
	// Env is the environment of the programs Lodge runs. Default: this
	// process's. Lodge always sets HOME to Home in it.
	Env []string
	// Chezmoi and Git name the programs. Default: "chezmoi" and "git".
	Chezmoi string
	Git     string
	// Output receives what the install script prints, on both of its
	// streams, while it runs. Default: nothing. Result.ScriptOutput holds
	// the same text afterwards.
	Output io.Writer
	// DryRun makes every call that would change something check and report
	// instead. A dry run writes no file, makes no commit, runs no
	// installer and takes no lock.
	DryRun bool
	// SkipSecretScan lets AddFile, Save and Setup put a file in the setup
	// repo without chezmoi's scan for secrets. It is for a file in which
	// the scan found something that is not a secret. AddFile still refuses
	// a file whose name says that it holds one.
	SkipSecretScan bool
}

// Client changes one setup: one home directory and its chezmoi source
// directory. It keeps no state between calls.
type Client struct {
	home     string
	source   string
	env      []string
	chezmoi  string
	git      string
	output   io.Writer
	dryRun   bool
	skipScan bool
	// sourceGiven is true when the caller named the source directory.
	sourceGiven bool
	now         func() time.Time
	// systemBashrc is the file that Bash reads before ~/.bashrc, and
	// shellLimit is how long Check gives a shell to start.
	systemBashrc string
	shellLimit   time.Duration
}

// Home returns the home directory this client works on.
func (c *Client) Home() string { return c.home }

// Source returns the chezmoi source directory: the setup repo.
func (c *Client) Source() string { return c.source }

// HasSetup reports whether the source directory holds a setup that Lodge
// created.
func (c *Client) HasSetup() (bool, error) { return c.hasSetup() }

// New returns a Client for opts. It reads and changes nothing.
func New(opts Options) (*Client, error) {
	home := opts.Home
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("find the home directory: %w", err)
		}
		home = h
	}
	if !filepath.IsAbs(home) {
		return nil, fmt.Errorf("the home directory %q is not an absolute path", home)
	}
	source := opts.Source
	if source == "" {
		source = filepath.Join(home, ".local", "share", "chezmoi")
	}
	if !filepath.IsAbs(source) {
		return nil, fmt.Errorf("the source directory %q is not an absolute path", source)
	}
	env := opts.Env
	if env == nil {
		env = os.Environ()
	}
	c := &Client{
		home:     filepath.Clean(home),
		source:   filepath.Clean(source),
		env:      append(slices.Clone(env), "HOME="+filepath.Clean(home)),
		chezmoi:  opts.Chezmoi,
		git:      opts.Git,
		output:   opts.Output,
		dryRun:   opts.DryRun,
		skipScan: opts.SkipSecretScan,

		sourceGiven: opts.Source != "",
		now:         time.Now,

		systemBashrc: "/etc/bash.bashrc",
		shellLimit:   10 * time.Second,
	}
	if c.chezmoi == "" {
		c.chezmoi = "chezmoi"
	}
	if c.git == "" {
		c.git = "git"
	}
	return c, nil
}

// CommandError reports a program that Lodge ran and that failed.
type CommandError struct {
	Program string
	Args    []string
	// Output is what the program wrote to standard error, or to standard
	// output when standard error is empty.
	Output string
	Err    error
}

func (e *CommandError) Error() string {
	name := filepath.Base(e.Program)
	if len(e.Args) > 0 {
		name += " " + firstCommandWord(e.Args)
	}
	if e.Output == "" {
		return fmt.Sprintf("%s: %v", name, e.Err)
	}
	return fmt.Sprintf("%s: %v: %s", name, e.Err, e.Output)
}

func (e *CommandError) Unwrap() error { return e.Err }

// firstCommandWord returns the subcommand in args: the first word that is
// not a flag or a flag's value.
func firstCommandWord(args []string) string {
	skip := false
	for _, a := range args {
		switch {
		case skip:
			skip = false
		case a == "-C" || a == "-c" || a == "--source" || a == "--destination":
			skip = true
		case strings.HasPrefix(a, "-"):
		default:
			return a
		}
	}
	return ""
}

// command returns the command that starts program with args. A bare name
// is looked up on the PATH of the client's environment (Client.find):
// exec.Command looks it up on the PATH of this process, which a caller
// such as the window does not change when it gives Lodge another one.
func (c *Client) command(ctx context.Context, program string, args ...string) (*exec.Cmd, error) {
	path, ok := c.find(program)
	if !ok {
		return nil, &MissingProgramError{Program: filepath.Base(program)}
	}
	return exec.CommandContext(ctx, path, args...), nil
}

// run runs program in dir with the client's environment plus extraEnv, and
// returns its standard output. Standard input is empty, so a program that
// asks a question fails instead of waiting.
func (c *Client) run(ctx context.Context, dir string, extraEnv []string, program string, args ...string) (string, error) {
	return c.runInput(ctx, dir, extraEnv, nil, program, args...)
}

func (c *Client) runInput(ctx context.Context, dir string, extraEnv []string, input io.Reader, program string, args ...string) (string, error) {
	cmd, err := c.command(ctx, program, args...)
	if err != nil {
		return "", err
	}
	cmd.Dir = dir
	cmd.Env = append(slices.Clone(c.env), extraEnv...)
	cmd.Stdin = input
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		output := strings.TrimSpace(stderr.String())
		if output == "" {
			output = strings.TrimSpace(stdout.String())
		}
		return stdout.String(), &CommandError{Program: program, Args: args, Output: output, Err: err}
	}
	return stdout.String(), nil
}

// cz runs chezmoi on this client's source and home. chezmoi never gets a
// terminal: with --no-tty and an empty standard input, a question is an
// error.
func (c *Client) cz(ctx context.Context, args ...string) (string, error) {
	return c.run(ctx, c.home, nil, c.chezmoi, c.czArgs(args)...)
}

func (c *Client) czArgs(args []string) []string {
	base := []string{"--source", c.source, "--destination", c.home, "--no-tty", "--no-pager", "--color=false"}
	return append(base, args...)
}

// czScript runs chezmoi for the install script. What chezmoi and the
// script print, on both streams, goes to the client's Output as it comes,
// and is returned whole.
func (c *Client) czScript(ctx context.Context, args ...string) (string, error) {
	args = c.czArgs(args)
	cmd, err := c.command(ctx, c.chezmoi, args...)
	if err != nil {
		return "", err
	}
	cmd.Dir = c.home
	cmd.Env = slices.Clone(c.env)
	var all bytes.Buffer
	var w io.Writer = &all
	if c.output != nil {
		w = io.MultiWriter(&all, c.output)
	}
	// One writer for both streams keeps their lines in order.
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Run(); err != nil {
		return all.String(), &CommandError{Program: c.chezmoi, Args: args, Output: strings.TrimSpace(all.String()), Err: err}
	}
	return all.String(), nil
}

// gitSource runs git in the source directory.
func (c *Client) gitSource(ctx context.Context, extraEnv []string, args ...string) (string, error) {
	return c.run(ctx, c.source, extraEnv, c.git, args...)
}

// hasSetup reports whether the source directory holds a setup: a
// .lodge.toml file.
func (c *Client) hasSetup() (bool, error) {
	_, err := os.Stat(filepath.Join(c.source, choicesFile))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func (c *Client) requireSetup() error {
	has, err := c.hasSetup()
	if err != nil {
		return err
	}
	if !has {
		return fmt.Errorf("%w: %s has no %s", ErrNoSetup, c.source, choicesFile)
	}
	return nil
}

// requireCleanSource fails when the source directory has changes that are
// not committed: Lodge commits whole changes, and must not sweep up someone
// else's half-finished one.
func (c *Client) requireCleanSource(ctx context.Context) error {
	changed, err := c.uncommitted(ctx)
	if err != nil {
		return err
	}
	if len(changed) > 0 {
		return fmt.Errorf("your setup repo has changes that are not committed: %s; in %s, commit or revert tracked changes, or move untracked files out of the repo, then try again", strings.Join(changed, ", "), c.source)
	}
	return nil
}

// uncommitted lists the paths in the source directory that differ from the
// last commit.
func (c *Client) uncommitted(ctx context.Context) ([]string, error) {
	// Without --no-optional-locks, git status takes the index lock to
	// refresh the index, which writes into .git: Status must write
	// nothing, and must not stop another Git process.
	out, err := c.gitSource(ctx, nil, "--no-optional-locks", "status", "--porcelain")
	if err != nil {
		return nil, err
	}
	var paths []string
	for line := range strings.Lines(out) {
		line = strings.TrimRight(line, "\n")
		if len(line) > 3 {
			paths = append(paths, line[3:])
		}
	}
	return paths, nil
}

// commit stages every change in the source directory and commits it with
// the subject and a "Lodge-Change" trailer. It returns the new commit, or
// ErrNoChange when there is nothing to commit. Required source copies
// must be in the index, not just on disk.
func (c *Client) commit(ctx context.Context, subject, change string, required ...string) (string, error) {
	if err := c.checkIgnoredWrites(ctx, required...); err != nil {
		return "", err
	}
	if _, err := c.gitSource(ctx, nil, "add", "-A"); err != nil {
		return "", err
	}
	if len(required) != 0 {
		args := append([]string{"--literal-pathspecs", "ls-files", "--error-unmatch", "--"}, required...)
		if _, err := c.gitSource(ctx, nil, args...); err != nil {
			return "", fmt.Errorf("Git did not stage all the expected source paths: %w", err)
		}
	}
	changed, err := c.uncommitted(ctx)
	if err != nil {
		return "", err
	}
	if len(changed) == 0 {
		return "", ErrNoChange
	}
	// A commit that waits for a signing passphrase would hang a window.
	_, err = c.gitSource(ctx, c.identityEnv(ctx), "-c", "commit.gpgsign=false",
		"commit", "--quiet", "-m", subject, "-m", changeTrailer+": "+change)
	if err != nil {
		return "", err
	}
	out, err := c.gitSource(ctx, nil, "rev-parse", "HEAD")
	return strings.TrimSpace(out), err
}

const changeTrailer = "Lodge-Change"

// identityEnv returns an author and committer for git when the person has
// set none, so the first commit on a new machine does not fail.
func (c *Client) identityEnv(ctx context.Context) []string {
	name, errName := c.gitSource(ctx, nil, "config", "user.name")
	email, errEmail := c.gitSource(ctx, nil, "config", "user.email")
	if errName == nil && errEmail == nil && strings.TrimSpace(name) != "" && strings.TrimSpace(email) != "" {
		return nil
	}
	return []string{
		"GIT_AUTHOR_NAME=Lodge", "GIT_AUTHOR_EMAIL=lodge@localhost",
		"GIT_COMMITTER_NAME=Lodge", "GIT_COMMITTER_EMAIL=lodge@localhost",
	}
}
