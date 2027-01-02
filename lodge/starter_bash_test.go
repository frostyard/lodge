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
		if !slices.Contains(res.Would, rel) || slices.Contains(h.files(), rel) {
			t.Errorf("%s is not in the preview or was kept without asking", rel)
		}
		text := h.read(rel)
		mustContain(t, rel, text, "Do not put secrets here")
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

	beforeRC := h.read(".bashrc")
	if strings.Contains(beforeRC, "# Begin Lodge Bash additions") {
		t.Fatal("setup added the block before an answer")
	}
	addBashLines(t, h)
	if !strings.HasPrefix(h.read(".bashrc"), beforeRC) {
		t.Fatal("answer did not preserve the original bytes")
	}
	for _, rel := range []string{aliasesBash, envBash, functionsBash} {
		if _, err := h.AddFile(ctx, rel); err != nil {
			t.Fatal(err)
		}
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
	if err != nil || !slices.Equal(st.Unsaved, []string{".bashrc", aliasesBash, envBash, functionsBash}) {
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
	offer := addBashLines(t, h)
	if strings.Contains(offer, functionsBash) || strings.Contains(offer, envBash) || !strings.Contains(offer, aliasesBash) {
		t.Fatalf("offer %q should only load the unused slot", offer)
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

func TestStarterBashFilesLoadAfterDefaults(t *testing.T) {
	check := func(t *testing.T, bashrc string) {
		t.Helper()
		ctx := t.Context()
		h := newHome(t)
		h.write(".bashrc", bashrc)
		h.write(".bash_aliases", `alias_loads=$(( ${alias_loads:-0} + 1 )); alias old_alias='printf old'`+"\n")
		if _, err := h.Setup(ctx, lodge.SetupOptions{Starter: true}); err != nil {
			t.Fatal(err)
		}
		const probe = `alias ls; printf '%s|%s|%s|%s|%s|%s\n' "$HISTSIZE" "$HISTFILESIZE" "$HISTCONTROL" "$alias_loads" "$(type -t brew)" "${starter_loads:-0}"; old_alias`
		if got, want := h.startBash(true, probe), "alias ls='ls --color=auto'\n1000|2000|ignoreboth|1|function|0\nold"; got != want {
			t.Fatalf("before edits: got %q, want %q", got, want)
		}
		addBashLines(t, h)
		h.appendTo(envBash, "HISTSIZE=42\nHISTFILESIZE=43\nHISTCONTROL=ignorespace\nstarter_loads=$(( ${starter_loads:-0} + 1 ))\n")
		h.appendTo(aliasesBash, "alias ls='ls -lah'\n")
		if got, want := h.startBash(true, probe), "alias ls='ls -lah'\n42|43|ignorespace|1|function|1\nold"; got != want {
			t.Fatalf("after edits: got %q, want %q", got, want)
		}
	}

	// The relevant defaults in a short fixture, including a final line
	// without a newline, so the test runs on hosts that aren't Debian.
	t.Run("fixture", func(t *testing.T) {
		check(t, `HISTSIZE=1000
HISTFILESIZE=2000
HISTCONTROL=ignoreboth
[ ! -f ~/.bash_aliases ] || . ~/.bash_aliases
alias ls='ls --color=auto'`)
	})
	t.Run("Debian 13 stock", func(t *testing.T) {
		release, err := os.ReadFile("/etc/os-release")
		if err != nil || !strings.Contains(string(release), "\nID=debian\n") ||
			!strings.Contains(string(release), "\nVERSION_ID=\"13\"\n") {
			t.Skip("Debian 13 is not the test host")
		}
		bashrc, err := os.ReadFile("/etc/skel/.bashrc")
		if err != nil {
			t.Fatal(err)
		}
		check(t, string(bashrc))
	})
}

func TestStarterSkipsALinkedConfig(t *testing.T) {
	ctx := t.Context()
	h := newHome(t)
	config := t.TempDir()
	if err := os.Symlink(config, h.path(".config")); err != nil {
		t.Fatal(err)
	}
	opts := lodge.SetupOptions{Starter: true}
	res, err := h.dry().Setup(ctx, opts)
	if err != nil || slices.ContainsFunc(res.Would, func(rel string) bool { return strings.HasPrefix(rel, starterDir+"/") }) {
		t.Fatalf("preview with linked config: %+v (%v)", res, err)
	}
	if _, err := h.Setup(ctx, opts); err != nil {
		t.Fatal(err)
	}
	if target, err := os.Readlink(h.path(".config")); err != nil || target != config {
		t.Fatalf("setup changed the config link: %q (%v)", target, err)
	}
	if h.exists(".config/lodge-user") || strings.Contains(h.read(".bashrc"), starterDir) {
		t.Fatal("setup seeded or wired starter files through the config link")
	}
}

func getBashOffer(t *testing.T, h *home) *lodge.BashOffer {
	t.Helper()
	state, err := h.BashAdditions()
	if err != nil || state.Offer == nil {
		t.Fatalf("Bash additions: %+v (%v), want an offer", state, err)
	}
	return state.Offer
}

func addBashLines(t *testing.T, h *home) string {
	t.Helper()
	offer := getBashOffer(t, h)
	if _, err := h.AnswerBashAdditions(offer, true); err != nil {
		t.Fatal(err)
	}
	return offer.Text()
}

func TestExistingBashAdditionsAreOptionalAndNotRestored(t *testing.T) {
	ctx := t.Context()
	h := setUp(t)
	// Leave the old bytes intact, including the initial BOM and mixed
	// line endings, and terminate the last line before the new block.
	old := "\ufeff# first\r\n# no final newline"
	h.write(".bashrc", old)
	before := h.everything()
	res, err := h.dry().PrepareBashFiles(ctx)
	mustBeDry(t, "PrepareBashFiles", res, err, "", aliasesBash, envBash, functionsBash)
	if h.everything() != before {
		t.Fatal("preview seeded files")
	}
	if _, err := h.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	offer := getBashOffer(t, h)
	before = h.everything()
	res, err = h.dry().AnswerBashAdditions(offer, true)
	mustBeDry(t, "AnswerBashAdditions", res, err, "", ".bashrc")
	if _, err := h.dry().AnswerBashAdditions(offer, false); err != nil || h.everything() != before {
		t.Fatalf("dry-run answer changed the home or failed: %v", err)
	}
	if _, err := h.AnswerBashAdditions(offer, false); err != nil || h.read(".bashrc") != old {
		t.Fatalf("No changed ~/.bashrc or failed: %v", err)
	}
	if offer = getBashOffer(t, h); !offer.Declined || !strings.HasPrefix(offer.Text(), "\n\n# Begin Lodge Bash additions\n") {
		t.Fatalf("declined offer = %+v", offer)
	}
	if _, err := h.AnswerBashAdditions(offer, true); err != nil || h.read(".bashrc") != old+offer.Text() {
		t.Fatalf("Yes didn't append exactly what was shown: %v", err)
	}
	h.remove(aliasesBash)
	h.write(".bashrc", old)
	if _, err := h.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	state, err := h.BashAdditions()
	if err != nil || state.Offer != nil || h.read(".bashrc") != old || h.exists(aliasesBash) {
		t.Fatalf("apply did not respect the deletions: %+v (%v)", state, err)
	}
}

func TestBashConsentIsForTheFileAndLinesShown(t *testing.T) {
	h := setUp(t)
	if _, err := h.PrepareBashFiles(t.Context()); err != nil {
		t.Fatal(err)
	}
	old := h.read(".bashrc")
	offer := getBashOffer(t, h)
	h.write(".bashrc", old+"# changed\n")
	if _, err := h.AnswerBashAdditions(offer, true); err == nil || h.read(".bashrc") != old+"# changed\n" {
		t.Fatal("the approval applied to a changed file")
	}
	offer = getBashOffer(t, h)
	h.remove(".bashrc")
	h.write("rc", old+"# changed\n")
	if err := os.Symlink("rc", h.path(".bashrc")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.AnswerBashAdditions(offer, true); err == nil || h.read("rc") != old+"# changed\n" {
		t.Fatal("the approval applied through a linked file")
	}
}
