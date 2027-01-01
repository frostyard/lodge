// Package e2e holds black-box tests: they build the real lodge binary and
// run it as a subprocess, the way a person would. They change nothing
// outside their temporary directories.
package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const testVersion = "0.0.0-e2e"

var (
	buildOnce sync.Once
	binPath   string
	buildErr  error
)

// lodgeBinary builds cmd/lodge-cli once for the package, with the version
// injected the way the Makefile injects it.
func lodgeBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "lodge-e2e-bin")
		if err != nil {
			buildErr = err
			return
		}
		binPath = filepath.Join(dir, "lodge")
		cmd := exec.Command("go", "build",
			"-ldflags", "-X main.version="+testVersion,
			"-o", binPath, "../../cmd/lodge-cli")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = &buildError{err: err, output: string(out)}
		}
	})
	if buildErr != nil {
		t.Fatalf("build lodge: %v", buildErr)
	}
	return binPath
}

type buildError struct {
	err    error
	output string
}

func (e *buildError) Error() string { return e.err.Error() + "\n" + e.output }

func TestMain(m *testing.M) {
	code := m.Run()
	if binPath != "" {
		_ = os.RemoveAll(filepath.Dir(binPath))
	}
	if windowPath != "" {
		_ = os.RemoveAll(filepath.Dir(windowPath))
	}
	os.Exit(code)
}

func run(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := exec.Command(lodgeBinary(t), args...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	// A home of its own: the test must not read or write the developer's.
	cmd.Env = []string{"HOME=" + t.TempDir(), "PATH=" + os.Getenv("PATH")}
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

func TestHelpSaysWhatLodgeIs(t *testing.T) {
	stdout, stderr, err := run(t, "--help")
	if err != nil {
		t.Fatalf("lodge --help: %v\nstderr:\n%s", err, stderr)
	}
	if !strings.Contains(stdout+stderr, "terminal, tools and Git") {
		t.Fatalf("help does not say what Lodge is:\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
}

func TestVersionFlagPrintsTheBuildVersion(t *testing.T) {
	stdout, stderr, err := run(t, "--version")
	if err != nil {
		t.Fatalf("lodge --version: %v\nstderr:\n%s", err, stderr)
	}
	if !strings.Contains(stdout+stderr, testVersion) {
		t.Fatalf("version output does not hold %q:\nstdout:\n%s\nstderr:\n%s", testVersion, stdout, stderr)
	}
}

func TestUnknownCommandFails(t *testing.T) {
	stdout, stderr, err := run(t, "no-such-command")
	if err == nil {
		t.Fatalf("lodge no-such-command: want a failure, got none\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
}

func TestHelpDescribesUndoAndItsLimits(t *testing.T) {
	stdout, stderr, err := run(t, "--help")
	if err != nil {
		t.Fatalf("lodge --help: %v\n%s", err, stderr)
	}
	mustSay(t, "lodge --help", stdout, `"lodge history" lists changes and says whether`, `"lodge undo" can reverse the newest`)
	mustNotSay(t, "lodge --help", stdout, "Every change is one commit")

	stdout, stderr, err = run(t, "undo", "--help")
	if err != nil {
		t.Fatalf("lodge undo --help: %v\n%s", err, stderr)
	}
	mustSay(t, "lodge undo --help", strings.Join(strings.Fields(stdout), " "),
		"installed, kept or removed a tool", "kept or forgot a file", "changed the Git settings", "was itself an undo",
		`does not uninstall a tool`, `leaves "lodge save" alone`, "a sync that joined two computers' changes",
		"the start of the setup", "Lodge writing its own files again", "a commit you made by hand")
}

func TestHelpExplainsToolNamesAndSetupTrust(t *testing.T) {
	for _, tc := range []struct {
		command string
		want    []string
		absent  []string
	}{
		{"install", []string{
			"bare Homebrew formula name", "name from the mise registry",
			"does not take Homebrew casks, formula names written with a tap (such as owner/tap/name), or mise backend names",
		}, []string{"Any other tool that Homebrew or mise has", "formulae from other taps"}},
		{"add", []string{"mise when ~/.config/mise/config.toml asks for it", "lists Homebrew formulae installed on request"}, []string{"installs nothing new"}},
		{"setup", []string{
			"Lodge can run code from a setup repo", "setup you wrote or got from someone you trust",
			"It stops before making changes if either path is a link, even with --replace.",
			"If a folder is in the way, move it and try again; --replace cannot override that refusal.",
			"removes the line in ~/.bashrc that loads Snow's terminal tools",
			"A tool switched on only in Snow Manager no longer gets set up when Bash starts.",
			"The backup still has the line.",
		}, []string{"everything else in those files stays yours"}},
		{"sync", []string{"If the remote has no branches, Lodge sends the whole setup, even if it had sent it there before."}, []string{"a dry run does not fetch"}},
	} {
		stdout, stderr, err := run(t, tc.command, "--help")
		if err != nil {
			t.Fatalf("lodge %s --help: %v\n%s", tc.command, err, stderr)
		}
		what := "lodge " + tc.command + " --help"
		help := strings.Join(strings.Fields(stdout), " ")
		mustSay(t, what, help, tc.want...)
		for _, absent := range tc.absent {
			mustNotSay(t, what, help, absent)
		}
	}
}
