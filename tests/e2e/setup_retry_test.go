package e2e

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const setupSource = ".local/share/chezmoi"

// Interrupt Lodge at subprocess boundaries, not after a delay. The shims
// still run the real Git and chezmoi, except for the injected add error.
func setupShims(p *person) {
	p.t.Helper()
	bin := filepath.Join(filepath.Dir(p.home), "bin")
	if err := os.Rename(filepath.Join(bin, "chezmoi"), filepath.Join(bin, "chezmoi-real")); err != nil {
		p.t.Fatal(err)
	}
	for name, script := range map[string]string{
		"chezmoi": `#!/bin/sh
set -eu
real=${0%/*}/chezmoi-real
case " $* " in
  *' apply '*' --include=scripts '*)
    if [ "${LODGE_STOP_AT:-}" = install ]; then export LODGE_SETUP_PID=$PPID; fi
    exec "$real" "$@" ;;
  *' add '* ) case " $* " in *' --dry-run '* ) exec "$real" "$@" ;; esac ;;
  * ) exec "$real" "$@" ;;
esac
case ${LODGE_STOP_AT:-} in
  before-chezmoi-add) kill -KILL "$PPID"; exit 0 ;;
  fail-chezmoi-add) echo 'test add failure' >&2; exit 1 ;;
  after-chezmoi-add) "$real" "$@"; kill -KILL "$PPID" ;;
  *) exec "$real" "$@" ;;
esac
`,
		"git": `#!/bin/sh
set -eu
case "${LODGE_STOP_AT:-}:$1" in
  after-init:init|after-git-add:add) /usr/bin/git "$@"; kill -KILL "$PPID" ;;
  after-render:add) test -f .lodge.toml; kill -KILL "$PPID" ;;
  after-commit:-c)
    if [ "$3" != commit ]; then exec /usr/bin/git "$@"; fi
    /usr/bin/git "$@"; kill -KILL "$PPID" ;;
  during-clone:clone|folder-during-clone:clone)
    # Let the initial check in a scratch checkout finish. Intervene only
    # in the clone that Lodge would rename to the setup's source path.
    for dest do :; done
    case "$dest" in
      "$HOME"/.local/share/.lodge-setup-*)
        if [ "$LODGE_STOP_AT" = during-clone ]; then
          export LODGE_SETUP_PID=$PPID
          shift
          exec /usr/bin/git clone --upload-pack="$HOME/.hooks/upload-pack" "$@"
        fi
        /usr/bin/git "$@"
        mkdir -p "$HOME/.config/lodge/shell.bash"
        printf 'only copy\n' > "$HOME/.config/lodge/shell.bash/keep"
        ;;
      *) exec /usr/bin/git "$@" ;;
    esac ;;
  *) exec /usr/bin/git "$@" ;;
esac
`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			p.t.Fatal(err)
		}
	}
}

func killedSetup(p *person, step string, args ...string) {
	p.t.Helper()
	stdout, stderr, err := p.lodgeWith([]string{"LODGE_STOP_AT=" + step}, append([]string{"setup"}, args...)...)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		p.t.Fatalf("setup at %s: want SIGKILL, got %v\n%s\n%s", step, err, stdout, stderr)
	}
}

func setupRetryEntries(p *person) {
	p.t.Helper()
	p.write(".bashrc", "export LODGE_RETRY_TEST=kept\n")
	p.write(".gitconfig", "[user]\n\tname = Your Name\n\temail = you@example.com\n")
}

func assertEntriesStillWork(p *person, adopted bool) {
	p.t.Helper()
	entries := map[string]string{".bashrc": "# Lodge", ".gitconfig": "path = ~/.config/lodge/gitconfig"}
	for rel, marker := range entries {
		if got := strings.Count(p.read(rel), marker); (adopted && got != 1) || (!adopted && got != 0) {
			p.t.Errorf("%s has %d Lodge entries (adopted: %v)", rel, got, adopted)
		}
	}
	// Bootstrap entries do not need Lodge's files in order for a normal
	// Bash startup or a Git command to work.
	bash := exec.Command("/bin/bash", "--noprofile", "--norc", "-c", `. "$HOME/.bashrc"; test "$LODGE_RETRY_TEST" = kept`)
	git := exec.Command("/usr/bin/git", "config", "--includes", "--get", "user.name")
	bash.Env, git.Env = p.env, p.env
	bash.Dir, git.Dir = p.home, p.home
	if out, err := bash.CombinedOutput(); err != nil || len(out) != 0 {
		p.t.Errorf("Bash after starting setup: %v\n%s", err, out)
	}
	if out, err := git.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "Your Name" {
		p.t.Errorf("Git after starting setup: %v\n%s", err, out)
	}
}

func unfinishedSource(p *person, want bool) string {
	p.t.Helper()
	if _, err := os.Lstat(filepath.Join(p.home, setupSource)); !errors.Is(err, os.ErrNotExist) {
		p.t.Fatalf("Lodge put the setup in place before it was ready: %v", err)
	}
	parent := filepath.Join(p.home, filepath.Dir(setupSource))
	dirs, err := os.ReadDir(parent)
	if err != nil {
		p.t.Fatal(err)
	}
	var stages []string
	for _, dir := range dirs {
		if dir.Name() != "lodge" { // the backup directory, if any
			stages = append(stages, filepath.Join(parent, dir.Name()))
		}
	}
	if !want && len(stages) == 0 {
		return ""
	}
	if !want || len(stages) != 1 {
		p.t.Fatalf("source parent after failed setup: %v (want one unfinished directory: %v)", dirs, want)
	}
	return stages[0]
}

func TestSetupRetriesAfterBeingKilled(t *testing.T) {
	for _, step := range []string{"after-init", "before-chezmoi-add", "after-chezmoi-add", "after-render", "after-git-add", "after-commit"} {
		t.Run(step, func(t *testing.T) {
			p := newPerson(t)
			setupRetryEntries(p)
			setupShims(p)
			killedSetup(p, step)
			unfinished := unfinishedSource(p, true)
			assertEntriesStillWork(p, step != "after-init")
			if step != "after-init" {
				for _, rel := range []string{".bashrc", ".gitconfig"} {
					copies, err := filepath.Glob(filepath.Join(p.home, ".local/share/lodge/backups", "*", rel))
					if err != nil || len(copies) != 1 {
						t.Errorf("backup of %s after interruption: %v (%v)", rel, copies, err)
					}
				}
			}
			p.ok("setup")
			assertEntriesStillWork(p, true)
			if _, err := os.Stat(filepath.Join(unfinished, ".git")); err != nil {
				t.Fatalf("retry removed the first attempt: %v", err)
			}
			if got := p.git("log", "-1", "--format=%s"); got != "Start the setup" {
				t.Errorf("the retried setup has commit %q", got)
			}
		})
	}
}

func TestSetupRetriesAfterInstallIsKilled(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"tools", []string{"--tools", "bat,skim"}},
		{"starter", []string{"--starter"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPerson(t)
			setupShims(p)
			brew := filepath.Join(filepath.Dir(p.home), "bin", "brew")
			if err := os.Rename(brew, brew+"-real"); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(brew, []byte(`#!/bin/sh
set -eu
if [ "$1" = bundle ] && [ -n "${LODGE_SETUP_PID:-}" ]; then
  printf 'brew bundle\n' > "$LODGE_TEST_LOG.interrupted"
  kill -KILL "$LODGE_SETUP_PID"
  exit 1
fi
exec "$0-real" "$@"
`), 0o755); err != nil {
				t.Fatal(err)
			}

			killedSetup(p, "install", tc.args...)
			head := p.git("rev-parse", "HEAD")
			if data, err := os.ReadFile(p.log + ".interrupted"); err != nil || string(data) != "brew bundle\n" {
				t.Fatalf("setup did not reach brew bundle: %q (%v)", data, err)
			}
			if _, err := os.Stat(p.log); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("an installer ran before the interruption: %v", err)
			}

			args := append([]string{"setup"}, tc.args...)
			before := p.snapshot()
			stdout, stderr, err := p.lodge(append(args, "--dry-run")...)
			if err != nil {
				t.Errorf("dry-run retry: %v\n%s\n%s", err, stdout, stderr)
			} else {
				mustSay(t, "dry-run retry", stdout, "Would run the install script")
			}
			for _, different := range [][]string{{"--tools", "fzf"}, {emptyRepo(t)}} {
				_, stderr := p.fails(append([]string{"setup"}, different...)...)
				mustSay(t, "refused setup", stderr, "this computer already has a setup", "`lodge setup` alone", "`lodge install <tool>`")
			}
			if p.snapshot() != before {
				t.Fatal("the dry run or a refusal changed the setup")
			}

			stdout, stderr = p.ok(args...)
			mustSay(t, "setup retry", stdout, "This computer is in line with your setup")
			mustSay(t, "setup retry's progress", stderr, "brew stand-in: on standard output")
			if !p.status().Clean || p.git("rev-parse", "HEAD") != head {
				t.Fatal("the retry did not finish applying the original commit")
			}

			const rel = ".config/lodge/shell.bash"
			edited := p.read(rel) + "\n# an edit of mine\n"
			p.write(rel, edited)
			_, stderr = p.fails(args...)
			mustSay(t, "retry with a file in the way", stderr, rel, "--replace")
			if p.read(rel) != edited {
				t.Fatal("the retry replaced the edit without permission")
			}
		})
	}
}

func TestSetupRetriesAfterAddOrCommitFails(t *testing.T) {
	for _, step := range []string{"fail-chezmoi-add", "fail-commit-hook"} {
		t.Run(step, func(t *testing.T) {
			p := newPerson(t)
			setupRetryEntries(p)
			setupShims(p)
			if step == "fail-commit-hook" {
				p.setupHook("pre-commit", `if [ "${LODGE_STOP_AT:-}" = fail-commit-hook ]; then echo 'test hook failure' >&2; exit 1; fi`)
			}
			_, stderr, err := p.lodgeWith([]string{"LODGE_STOP_AT=" + step}, "setup")
			if err == nil || (!strings.Contains(stderr, "test add failure") && !strings.Contains(stderr, "test hook failure")) {
				t.Fatalf("setup at %s: %v\n%s", step, err, stderr)
			}
			unfinishedSource(p, false)
			assertEntriesStillWork(p, true)
			p.ok("setup")
			assertEntriesStillWork(p, true)
		})
	}
}

// setupHook adds a real Git hook to the home this test owns.
func (p *person) setupHook(hook, script string) {
	p.t.Helper()
	p.write(".gitconfig", p.read(".gitconfig")+"[core]\n\thooksPath = ~/.hooks\n")
	rel := ".hooks/" + hook
	p.write(rel, "#!/bin/sh\nset -eu\n"+script+"\n")
	if err := os.Chmod(filepath.Join(p.home, rel), 0o755); err != nil {
		p.t.Fatal(err)
	}
}

func TestSetupRetriesAfterCloneIsKilled(t *testing.T) {
	a, b := newPerson(t), newPerson(t)
	a.ok("setup")
	repo := emptyRepo(t)
	a.ok("sync", "--to", repo)
	setupRetryEntries(b)
	setupShims(b)
	// Interrupt Lodge when Git starts the local transport, before it
	// reads the objects. Git itself is allowed to finish the transfer.
	b.write(".hooks/upload-pack", "#!/bin/sh\nset -eu\nkill -KILL \"$LODGE_SETUP_PID\"\nexec /usr/bin/git-upload-pack \"$@\"\n")
	if err := os.Chmod(filepath.Join(b.home, ".hooks/upload-pack"), 0o755); err != nil {
		t.Fatal(err)
	}
	url := "file://" + repo
	killedSetup(b, "during-clone", "--replace", url)
	unfinished := unfinishedSource(b, true)
	assertEntriesStillWork(b, false)
	// The existing entry files still cause the normal import conflict.
	// Use the same command with --replace both before and after the kill.
	b.ok("setup", "--replace", url)
	if _, err := os.Stat(filepath.Join(unfinished, ".git")); err != nil {
		t.Fatalf("retry removed the interrupted clone: %v", err)
	}
	if got := b.git("rev-parse", "HEAD"); got != a.git("rev-parse", "HEAD") {
		t.Error("the two computers do not have the same commit")
	}
}

func TestSetupDoesNotPublishAStagedRepoWithAFolderInTheWay(t *testing.T) {
	for _, bring := range []bool{false, true} {
		name := "start"
		if bring {
			name = "bring"
		}
		t.Run(name, func(t *testing.T) {
			p := newPerson(t)
			args := []string{"setup", "--replace"}
			step := "folder-after-commit"
			if bring {
				a := newPerson(t)
				a.ok("setup")
				args = append(args, filepath.Join(a.home, setupSource))
				setupShims(p)
				step = "folder-during-clone"
			} else {
				p.write(".gitconfig", "# mine\n")
				p.setupHook("post-commit", `
if [ "${LODGE_STOP_AT:-}" = folder-after-commit ]; then
  mkdir -p "$HOME/.config/lodge/shell.bash"
  printf 'only copy\n' > "$HOME/.config/lodge/shell.bash/keep"
fi`)
			}
			_, stderr, err := p.lodgeWith([]string{"LODGE_STOP_AT=" + step}, args...)
			if err == nil {
				t.Fatal("setup accepted a folder in the way")
			}
			mustSay(t, "setup with a late folder", stderr, "Lodge doesn't replace a folder", "~/.config/lodge/shell.bash")
			if bring {
				mustSay(t, "staged import with a late folder", stderr, "hasn't been brought to this computer", "same repo address")
			}
			unfinishedSource(p, false)
			const rel = ".config/lodge/shell.bash"
			if p.read(rel+"/keep") != "only copy\n" {
				t.Fatal("setup did not preserve the folder's contents")
			}
			if err := os.Rename(filepath.Join(p.home, rel), filepath.Join(p.home, "moved")); err != nil {
				t.Fatal(err)
			}
			p.ok(args...)
		})
	}
}
