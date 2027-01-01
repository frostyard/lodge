package e2e

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var (
	windowOnce sync.Once
	windowPath string
	windowErr  error
)

// windowBinary builds cmd/lodge-window once for the package, the way the
// Makefile builds it: without CGO, as MyGo's production build (ADR-0020).
func windowBinary(t *testing.T) string {
	t.Helper()
	windowOnce.Do(func() {
		dir, err := os.MkdirTemp("", "lodge-e2e-window")
		if err != nil {
			windowErr = err
			return
		}
		windowPath = filepath.Join(dir, "lodge-window")
		cmd := exec.Command("go", "build", "-tags", "mygo_noinspector",
			"-ldflags", "-X main.version="+testVersion+" -X github.com/egoist/mygo.production=1",
			"-o", windowPath, "../../cmd/lodge-window")
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			windowErr = &buildError{err: err, output: string(out)}
		}
	})
	if windowErr != nil {
		t.Fatalf("build lodge-window: %v", windowErr)
	}
	return windowPath
}

// runWindow runs the window's program with options that open no window. It
// gets a home of its own and no display, so a mistake in a test cannot
// open a window on the developer's setup.
func runWindow(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := exec.Command(windowBinary(t), args...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	cmd.Env = []string{"HOME=" + t.TempDir(), "PATH=" + os.Getenv("PATH")}
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

func TestTheWindowBuildsWithoutCGOAndPrintsItsHelp(t *testing.T) {
	stdout, stderr, err := runWindow(t, "--help")
	if err != nil {
		t.Fatalf("lodge-window --help: %v\nstderr:\n%s", err, stderr)
	}
	for _, want := range []string{"lodge-window", "--dry-run", "--version"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the help does not name %s:\n%s", want, stdout)
		}
	}
}

func TestTheWindowPrintsTheBuildVersion(t *testing.T) {
	stdout, stderr, err := runWindow(t, "--version")
	if err != nil {
		t.Fatalf("lodge-window --version: %v\nstderr:\n%s", err, stderr)
	}
	if !strings.Contains(stdout, testVersion) {
		t.Errorf("the version is not %s:\n%s", testVersion, stdout)
	}
}

// TestTheWindowRefusesAnOptionItDoesNotKnow checks that a mistyped
// --dry-run does not open a window that changes things.
func TestTheWindowRefusesAnOptionItDoesNotKnow(t *testing.T) {
	_, stderr, err := runWindow(t, "--dryrun")
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 2 {
		t.Fatalf("lodge-window --dryrun: %v, want exit status 2\nstderr:\n%s", err, stderr)
	}
	if !strings.Contains(stderr, `unknown option "--dryrun"`) {
		t.Errorf("the error does not name the option:\n%s", stderr)
	}
}
