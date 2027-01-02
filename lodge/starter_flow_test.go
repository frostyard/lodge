package lodge_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

// starterTools are the tools of the starter setup, in the order of their
// names.
var starterTools = []string{"atuin", "bat", "eza", "fd", "fzf", "gh", "git-delta", "ripgrep", "starship", "zoxide"}

func toolNames(tools []lodge.SetupTool) []string {
	var names []string
	for _, t := range tools {
		names = append(names, t.Name)
	}
	return names
}

func TestSetupWithTheStarterHasItsToolsAndBothGitSets(t *testing.T) {
	ctx := t.Context()
	h := newHome(t)
	res, err := h.Setup(ctx, lodge.SetupOptions{Starter: true})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if !res.Created || !slices.Equal(toolNames(res.Tools), starterTools) {
		t.Fatalf("Setup reports created %v with the tools %v, want %v", res.Created, toolNames(res.Tools), starterTools)
	}
	st, err := h.Status(ctx)
	if err != nil || !slices.Equal(toolNames(st.Tools), starterTools) || !st.Clean() {
		t.Fatalf("Status = %+v (%v), want the starter tools and a clean home", st, err)
	}
	g, err := h.Git(ctx)
	if err != nil || !g.Aliases || !g.Defaults {
		t.Fatalf("Git = %+v (%v), want both sets on", g, err)
	}
	// Every starter tool is a catalog tool, so the setup says nothing
	// about installers.
	choices := h.read(".local/share/chezmoi/.lodge.toml")
	mustNotContain(t, "the choices", choices, "[installer]")
	mustContain(t, "the choices", choices, "aliases = true\ndefaults = true\n")
	installs := h.installs()
	for _, name := range starterTools {
		mustContain(t, "the install record", installs, `brew "`+name+`"`)
	}
	mustContain(t, "the Git file", h.read(".config/lodge/gitconfig"), "# Git aliases")
	mustContain(t, "the prompt settings", h.read(".config/lodge/starship.toml"), "# Lodge wrote this file")
	mustContain(t, "the shell lines", h.read(".config/lodge/shell.bash"), ".config/lodge/starship.toml")
	// One commit holds the whole starter setup.
	if n := h.git("rev-list", "--count", "HEAD"); n != "1" {
		t.Fatalf("the setup repo has %s commits, want 1", n)
	}
}

func TestTheStarterTakesMoreTools(t *testing.T) {
	ctx := t.Context()
	h := newHome(t)
	// bat is a starter tool already, node is a catalog tool, and htop is
	// a formula outside the catalog.
	res, err := h.Setup(ctx, lodge.SetupOptions{Starter: true, Tools: []string{"node", "bat", "htop"}})
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	want := slices.Sorted(slices.Values(append(slices.Clone(starterTools), "node", "htop")))
	if !slices.Equal(toolNames(res.Tools), want) {
		t.Fatalf("the setup has %v, want %v", toolNames(res.Tools), want)
	}
	mustContain(t, "the choices", h.read(".local/share/chezmoi/.lodge.toml"), "[installer]\nhtop = \"brew\"\n")

	// A tool that is named twice is still a mistake.
	other := newHome(t)
	_, err = other.Setup(ctx, lodge.SetupOptions{Starter: true, Tools: []string{"node", "node"}})
	if err == nil || !strings.Contains(err.Error(), "node is named twice") {
		t.Fatalf("Setup with node twice: %v", err)
	}
	if other.exists(".local/share/chezmoi") {
		t.Fatal("the refused setup left a setup repo")
	}
}

func TestSetupWithoutTheStarterHasOnlyTheToolsItIsGiven(t *testing.T) {
	ctx := t.Context()
	h := newHome(t)
	res, err := h.Setup(ctx, lodge.SetupOptions{Tools: []string{"bat"}})
	if err != nil || !slices.Equal(toolNames(res.Tools), []string{"bat"}) {
		t.Fatalf("Setup reports %v (%v), want bat", toolNames(res.Tools), err)
	}
	g, err := h.Git(ctx)
	if err != nil || g.Aliases || g.Defaults {
		t.Fatalf("Git = %+v (%v), want both sets off", g, err)
	}
	if h.exists(starterDir) || strings.Contains(h.read(".bashrc"), starterDir) {
		t.Fatal("a setup without the starter has starter Bash files or loaders")
	}
	if h.exists(".config/lodge/starship.toml") {
		t.Fatal("a setup without starship has its settings file")
	}
}

func TestTheStarterRefusesADifferentSetupOrARepo(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat")
	before := h.everything()
	if _, err := h.Setup(ctx, lodge.SetupOptions{Starter: true}); !errors.Is(err, lodge.ErrHasSetup) {
		t.Fatalf("Setup with the starter on a home with a setup: %v, want ErrHasSetup", err)
	}
	if h.everything() != before {
		t.Fatal("the refused setup changed something")
	}
	other := newHome(t)
	_, err := other.Setup(ctx, lodge.SetupOptions{Starter: true, From: h.source})
	if err == nil || !strings.Contains(err.Error(), "brings its own tools") {
		t.Fatalf("Setup with the starter and a repo: %v", err)
	}
	if other.exists(".local/share/chezmoi") {
		t.Fatal("the refused setup left a setup repo")
	}
}

func TestSetupRefusesTheStarterWhenAGitSetIsOff(t *testing.T) {
	for _, set := range []string{"aliases", "defaults"} {
		t.Run(set, func(t *testing.T) {
			ctx := t.Context()
			h := newHome(t)
			opts := lodge.SetupOptions{Starter: true}
			if _, err := h.Setup(ctx, opts); err != nil {
				t.Fatal(err)
			}
			off := false
			git := lodge.GitOptions{Aliases: &off}
			if set == "defaults" {
				git = lodge.GitOptions{Defaults: &off}
			}
			if _, err := h.SetGit(ctx, git); err != nil {
				t.Fatal(err)
			}
			before := h.everything()
			if _, err := h.Setup(ctx, opts); !errors.Is(err, lodge.ErrHasSetup) {
				t.Fatalf("Setup with the starter and Git %s off: %v, want ErrHasSetup", set, err)
			}
			if h.everything() != before {
				t.Fatal("the refused setup changed something")
			}
		})
	}
}

func TestADryRunOfAStarterSetupChangesNothing(t *testing.T) {
	ctx := t.Context()
	h := newHome(t)
	before := h.everything()
	res, err := h.dry().Setup(ctx, lodge.SetupOptions{Starter: true})
	if err != nil {
		t.Fatalf("a dry run of Setup: %v", err)
	}
	if !res.DryRun || res.Commit != "" || !slices.Equal(toolNames(res.Tools), starterTools) {
		t.Fatalf("a dry run of Setup reports %+v", res)
	}
	if !slices.Contains(res.Would, ".config/lodge/starship.toml") || !slices.Contains(res.Would, lodge.InstallScript) {
		t.Fatalf("a dry run of Setup would write %q", res.Would)
	}
	if h.everything() != before {
		t.Fatal("a dry run of Setup changed something")
	}
}

// TestASettingsFileComesAndGoesWithItsTool installs and removes Starship
// in a home, and on a second computer through a repo.
func TestASettingsFileComesAndGoesWithItsTool(t *testing.T) {
	ctx := t.Context()
	h := setUp(t, "bat")
	const file = ".config/lodge/starship.toml"
	res, err := h.dry().Install(ctx, "starship", lodge.InstallOptions{})
	if err != nil || !slices.Contains(res.Would, file) {
		t.Fatalf("a dry run of Install would write %q (%v)", res.Would, err)
	}
	if _, err := h.Install(ctx, "starship", lodge.InstallOptions{}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if !h.exists(file) {
		t.Fatal("the install wrote no settings file")
	}
	h.mustBeClean()

	// The file is Lodge's: an edit by hand is in the way.
	h.appendTo(file, "# mine\n")
	st, err := h.Status(ctx)
	if err != nil || !slices.Equal(st.Edited, []string{file}) {
		t.Fatalf("Status = %+v (%v), want the settings file as edited by hand", st, err)
	}
	if _, err := h.Setup(ctx, lodge.SetupOptions{ReplaceExisting: true}); err != nil {
		t.Fatalf("Setup with ReplaceExisting: %v", err)
	}
	mustNotContain(t, "the settings file", h.read(file), "# mine")

	if _, err := h.Remove(ctx, "starship"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if h.exists(file) {
		t.Fatal("the settings file is still there after the removal")
	}
	if _, err := h.Undo(ctx); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	if !h.exists(file) {
		t.Fatal("the undo did not bring the settings file back")
	}
	h.mustBeClean()
}

// starshipShell returns the shell lines of the catalog's Starship.
func starshipShell(t *testing.T) string {
	t.Helper()
	tools, err := lodge.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools {
		if tool.Name == "starship" {
			return tool.Shell
		}
	}
	t.Fatal("the catalog has no starship")
	return ""
}

// TestStarshipReadsLodgesSettingsUnlessYouHaveYourOwn runs the catalog's
// lines for Starship in a real Bash, with a stand-in for the program.
func TestStarshipReadsLodgesSettingsUnlessYouHaveYourOwn(t *testing.T) {
	lines := starshipShell(t)
	for name, tc := range map[string]struct {
		lodges, own bool   // which settings files the home has
		before      string // STARSHIP_CONFIG when the shell starts; "~" is the home
		program     bool   // starship is on the PATH
		want        string
	}{
		"nothing of your own":                      {lodges: true, program: true, want: "~/.config/lodge/starship.toml"},
		"your own settings file":                   {lodges: true, own: true, program: true, want: ""},
		"your own STARSHIP_CONFIG":                 {lodges: true, before: "~/mine.toml", program: true, want: "~/mine.toml"},
		"your own STARSHIP_CONFIG and a file":      {lodges: true, own: true, before: "~/mine.toml", program: true, want: "~/mine.toml"},
		"a shell inside a shell":                   {lodges: true, before: "~/.config/lodge/starship.toml", program: true, want: "~/.config/lodge/starship.toml"},
		"a shell inside a shell, and now your own": {lodges: true, own: true, before: "~/.config/lodge/starship.toml", program: true, want: ""},
		"Lodge's file is not here yet":             {program: true, want: ""},
		"Lodge's file went away":                   {before: "~/.config/lodge/starship.toml", program: true, want: ""},
		"starship is not installed":                {lodges: true, want: ""},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			dir, bin := filepath.Join(root, "home"), filepath.Join(root, "bin")
			for _, d := range []string{filepath.Join(dir, ".config", "lodge"), bin} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if tc.lodges {
				if err := os.WriteFile(filepath.Join(dir, ".config", "lodge", "starship.toml"), []byte("# Lodge wrote this file\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if tc.own {
				if err := os.WriteFile(filepath.Join(dir, ".config", "starship.toml"), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if tc.program {
				// The stand-in prints what `starship init bash` would: a
				// line for the shell to run.
				if err := os.WriteFile(filepath.Join(bin, "starship"), []byte("#!/bin/sh\necho 'STARSHIP_RAN=1'\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			script := lines + "\nprintf '%s|%s|%s' \"${STARSHIP_CONFIG-unset}\" \"${STARSHIP_RAN-0}\" \"$(export -p | grep -c 'STARSHIP_CONFIG=')\"\n"
			cmd := exec.Command("bash", "--noprofile", "--norc", "-c", script)
			cmd.Env = []string{"HOME=" + dir, "PATH=" + bin + ":/usr/bin:/bin"}
			if tc.before != "" {
				cmd.Env = append(cmd.Env, "STARSHIP_CONFIG="+strings.Replace(tc.before, "~", dir, 1))
			}
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("bash: %v\n%s", err, out)
			}
			want := "unset|0|0"
			switch {
			case tc.want != "":
				// The variable is exported: Starship is another program.
				want = strings.Replace(tc.want, "~", dir, 1) + "|1|1"
			case tc.program:
				want = "unset|1|0"
			}
			if string(out) != want {
				t.Fatalf("after the lines, the shell has %q, want %q", out, want)
			}
		})
	}
}
