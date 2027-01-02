package lodge_test

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

const (
	starterDir    = ".config/lodge-user/bash"
	aliasesBash   = starterDir + "/aliases.bash"
	envBash       = starterDir + "/env.bash"
	functionsBash = starterDir + "/functions.bash"
)

func (h *home) startBash(interactive bool, script string) string {
	h.t.Helper()
	flag := "-c"
	if interactive {
		flag = "-ic"
	}
	// Source only the home under test, not this computer's system bashrc.
	cmd := exec.CommandContext(h.t.Context(), "/bin/bash", "--noprofile", "--norc", flag, ". ~/.bashrc\n"+script)
	cmd.Env = append(slices.Clone(h.env), "HOME="+h.dir)
	out, err := cmd.Output()
	if err != nil {
		h.t.Fatalf("bash: %v; stdout: %s", err, out)
	}
	return string(out)
}

func TestStarterBashFilesArePersonal(t *testing.T) {
	ctx := t.Context()
	h := newHome(t)
	opts := lodge.SetupOptions{Starter: true}
	before := h.everything()
	res, err := h.dry().Setup(ctx, opts)
	if err != nil || h.everything() != before {
		t.Fatalf("preview changed something or failed: %v", err)
	}
	if _, err := h.Setup(ctx, opts); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{aliasesBash, envBash, functionsBash} {
		if !slices.Contains(res.Would, rel) || !slices.Contains(h.files(), rel) {
			t.Errorf("%s not in the preview or the setup", rel)
		}
		text := h.read(rel)
		mustContain(t, rel, text, "Do not put secrets here.")
		for line := range strings.Lines(text) {
			if !strings.HasPrefix(line, "#") {
				t.Fatalf("%s has a line that is not a comment: %q", rel, line)
			}
		}
	}
	if out := h.startBash(true, `! type mkcd >/dev/null 2>&1 && ! alias ll >/dev/null 2>&1 && [[ $PATH != "$HOME/.local/bin:"* ]]`); out != "" {
		t.Fatalf("startup printed %q", out)
	}
	if _, err := h.Undo(ctx); !errors.Is(err, lodge.ErrCannotUndo) {
		t.Fatalf("Undo of setup: %v", err)
	}

	h.appendTo(functionsBash, `my_function() { printf 'function|'; }`+"\n")
	h.appendTo(aliasesBash, `alias my_alias="printf 'alias|'"`+"\n")
	h.appendTo(envBash, `export PATH="$HOME/my-bin:$PATH"`+"\n")
	const probe = `my_function; my_alias; [[ $PATH == "$HOME/my-bin:"* ]] && printf path`
	if got := h.startBash(true, probe); got != "function|alias|path" {
		t.Fatalf("interactive Bash got %q", got)
	}
	h.startBash(false, `! type my_function >/dev/null 2>&1 && ! alias my_alias >/dev/null 2>&1 && [[ $PATH != "$HOME/my-bin:"* ]]`)
	if _, err := h.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	st, err := h.Status(ctx)
	if err != nil || !slices.Equal(st.Unsaved, []string{aliasesBash, envBash, functionsBash}) {
		t.Fatalf("Status = %+v (%v), want unsaved Bash files", st, err)
	}
	if _, err := h.Save(ctx); err != nil {
		t.Fatal(err)
	}
	repo := emptyRepo(t)
	if _, err := h.Sync(ctx, lodge.SyncOptions{To: repo}); err != nil {
		t.Fatal(err)
	}
	other := newHome(t)
	if _, err := other.Setup(ctx, lodge.SetupOptions{From: repo}); err != nil {
		t.Fatal(err)
	}
	if got := other.startBash(true, probe); got != "function|alias|path" {
		t.Fatalf("interactive Bash on second home got %q", got)
	}
	content := h.read(functionsBash)
	if _, err := h.RemoveFile(ctx, functionsBash); err != nil {
		t.Fatal(err)
	}
	if h.read(functionsBash) != content || slices.Contains(h.files(), functionsBash) {
		t.Fatal("remove did not stop keeping the local file in the setup")
	}
	if _, err := h.Setup(ctx, opts); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(h.files(), functionsBash) {
		t.Fatal("a repeat starter setup added the file back")
	}
	if _, err := h.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if h.read(functionsBash) != content || !slices.Contains(h.files(), functionsBash) {
		t.Fatal("undo did not keep the file without changing it")
	}
}

func TestStarterSkipsOccupiedBashPaths(t *testing.T) {
	ctx := t.Context()
	h := newHome(t)
	h.write(".bashrc", `[ ! -f ~/.bash_aliases ] || . ~/.bash_aliases
. ~/.config/lodge-user/bash/functions.bash
`)
	const functions = "function_loads=$(( ${function_loads:-0} + 1 ))\n"
	const aliases = "alias_loads=$(( ${alias_loads:-0} + 1 ))\n"
	h.write(functionsBash, functions)
	h.write(".bash_aliases", aliases)
	if err := os.Symlink("not-here", h.path(envBash)); err != nil {
		t.Fatal(err)
	}
	opts := lodge.SetupOptions{Starter: true, ReplaceExisting: true}
	res, err := h.dry().Setup(ctx, opts)
	if err != nil || slices.Contains(res.Would, functionsBash) || slices.Contains(res.Would, envBash) || !slices.Contains(res.Would, aliasesBash) {
		t.Fatalf("preview = %+v (%v), want only the unused starter slot", res, err)
	}
	if _, err := h.Setup(ctx, opts); err != nil {
		t.Fatal(err)
	}
	if h.read(functionsBash) != functions || h.read(".bash_aliases") != aliases {
		t.Fatal("setup changed an existing file")
	}
	if name, err := os.Readlink(h.path(envBash)); err != nil || name != "not-here" {
		t.Fatalf("setup changed an existing link: %q (%v)", name, err)
	}
	if !slices.Contains(h.files(), aliasesBash) || slices.Contains(h.files(), functionsBash) || slices.Contains(h.files(), envBash) || slices.Contains(h.files(), ".bash_aliases") {
		t.Fatalf("setup keeps %q, want only the unused starter slot alongside the entry files", h.files())
	}
	if got := h.startBash(true, `printf '%s|%s' "$function_loads" "$alias_loads"`); got != "1|1" {
		t.Fatalf("existing loaders ran %s times, want 1|1", got)
	}
}

func TestStarterSkipsABlockedBashDirectory(t *testing.T) {
	h := newHome(t)
	h.write(starterDir, "mine\n")
	if _, err := h.Setup(t.Context(), lodge.SetupOptions{Starter: true}); err != nil {
		t.Fatal(err)
	}
	if h.read(starterDir) != "mine\n" || strings.Contains(h.read(".bashrc"), starterDir) {
		t.Fatal("setup changed or wired a blocked directory")
	}
}
