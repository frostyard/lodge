package lodge

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRenderListsEachToolForItsInstaller(t *testing.T) {
	cat := mustCatalog(t)
	choices := Choices{Version: 1, Tools: []string{"bat", "node", "zoxide"}}
	files := render(choices, cat)

	want := []string{
		".chezmoiscripts/run_onchange_after_lodge-install.sh.tmpl",
		".lodge.toml",
		"dot_config/environment.d/lodge.conf",
		"dot_config/exact_lodge/Brewfile",
		"dot_config/exact_lodge/gitconfig",
		"dot_config/exact_lodge/shell.bash",
		"dot_config/mise/conf.d/lodge.toml",
	}
	var got []string
	for path := range files {
		got = append(got, path)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("render wrote %v, want %v", got, want)
	}

	brewfile := files["dot_config/exact_lodge/Brewfile"]
	if !strings.HasSuffix(brewfile, "brew \"bat\"\nbrew \"zoxide\"\n") || strings.Contains(brewfile, "node") {
		t.Fatalf("the Brewfile is:\n%s", brewfile)
	}
	mise := files["dot_config/mise/conf.d/lodge.toml"]
	if !strings.HasSuffix(mise, "[tools]\nnode = \"lts\"\n") {
		t.Fatalf("the mise file is:\n%s", mise)
	}
	shell := files["dot_config/exact_lodge/shell.bash"]
	for _, part := range []string{"mise activate bash", "zoxide init bash"} {
		if !strings.Contains(shell, part) {
			t.Errorf("shell.bash does not hold %q:\n%s", part, shell)
		}
	}
	if mi, zo := strings.Index(shell, "mise activate"), strings.Index(shell, "zoxide init"); mi > zo {
		t.Errorf("shell.bash sets up zoxide before mise, so a tool from mise would not be found:\n%s", shell)
	}
}

func TestRenderWithNoToolsStillWritesEveryFile(t *testing.T) {
	files := render(Choices{Version: 1}, mustCatalog(t))
	if len(files) != 7 {
		t.Fatalf("render wrote %d files, want 7", len(files))
	}
	if session := files[srcSessionFile]; strings.Contains(session, "PATH") {
		t.Fatalf("the session file sets PATH although no tool needs it:\n%s", session)
	}
	if shell := files["dot_config/exact_lodge/shell.bash"]; strings.Contains(shell, "mise activate bash") {
		t.Fatalf("shell.bash sets up mise although no tool needs it:\n%s", shell)
	}
	if brewfile := files["dot_config/exact_lodge/Brewfile"]; strings.Contains(brewfile, "\nbrew ") {
		t.Fatalf("the Brewfile lists a tool:\n%s", brewfile)
	}
}

func TestRenderHonoursAChosenInstallerAndVersion(t *testing.T) {
	cat := mustCatalog(t)
	choices := Choices{
		Version:   1,
		Tools:     []string{"bat", "node"},
		Installer: map[string]string{"bat": Mise},
		Versions:  map[string]string{"node": "22"},
	}
	if err := choices.validate(cat); err != nil {
		t.Fatalf("validate: %v", err)
	}
	files := render(choices, cat)
	if brewfile := files["dot_config/exact_lodge/Brewfile"]; strings.Contains(brewfile, "bat") {
		t.Fatalf("the Brewfile lists bat although the person chose mise:\n%s", brewfile)
	}
	mise := files["dot_config/mise/conf.d/lodge.toml"]
	if !strings.HasSuffix(mise, "[tools]\nbat = \"latest\"\nnode = \"22\"\n") {
		t.Fatalf("the mise file is:\n%s", mise)
	}
}

func TestGeneratedShellFilesAreValidShell(t *testing.T) {
	cat := mustCatalog(t)
	var all []string
	for name := range cat {
		all = append(all, name)
	}
	choices := Choices{Version: 1, Tools: all}
	if err := choices.validate(cat); err != nil {
		t.Fatalf("validate: %v", err)
	}
	files := render(choices, cat)
	mustParse(t, "bash", "shell.bash", files["dot_config/exact_lodge/shell.bash"])
	// The template's only actions are inside comments, so the file is a
	// shell script before chezmoi fills it in.
	mustParse(t, "sh", "the install script", files[srcScript])
	actions := 0
	for line := range strings.Lines(files[srcScript]) {
		if strings.Contains(line, "{{") {
			actions++
			if !strings.HasPrefix(line, "#") {
				t.Errorf("the install script has a template action outside a comment: %s", line)
			}
		}
	}
	// One digest for each list: a change to either runs the script again.
	if actions != 2 {
		t.Errorf("the install script has %d template actions, want 2", actions)
	}
}

// TestSystemdReadsTheSessionFile asks systemd's own reader what the session
// file gives a login: mise's shims first on PATH, before the PATH the
// computer already sets. On a computer without that reader, the test checks
// the line itself.
func TestSystemdReadsTheSessionFile(t *testing.T) {
	// systemd reads the files of all its directories in the order of their
	// names, and 99-environment.conf is /etc/environment. Where that file
	// sets PATH, as on Ubuntu, a file read before it would lose its line.
	if name := filepath.Base(sessionFile); name <= "99-environment.conf" {
		t.Fatalf("systemd would read %s before /etc/environment, which can set PATH and drop the shims", name)
	}
	files := render(Choices{Version: 1, Tools: []string{"node"}}, mustCatalog(t))
	const line = "PATH=$HOME/.local/share/mise/shims:$PATH\n"
	if !strings.HasSuffix(files[srcSessionFile], line) {
		t.Fatalf("the session file is:\n%s", files[srcSessionFile])
	}
	const reader = "/usr/lib/systemd/user-environment-generators/30-systemd-environment-d-generator"
	if _, err := os.Stat(reader); err != nil {
		t.Logf("systemd's reader is not on this computer (%v): checked the line only", err)
		return
	}
	home := t.TempDir()
	path := filepath.Join(home, filepath.FromSlash(sessionFile))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(files[srcSessionFile]), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(reader)
	cmd.Env = []string{"HOME=" + home, "XDG_CONFIG_HOME=" + filepath.Join(home, ".config"), "PATH=/usr/bin:/bin"}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v", reader, err)
	}
	// What follows the shims is the PATH that systemd had by then: the
	// one of this command, or the one /etc/environment sets.
	want := "PATH=" + home + "/.local/share/mise/shims:"
	found := slices.ContainsFunc(strings.Split(string(out), "\n"), func(line string) bool {
		return strings.HasPrefix(line, want) && len(line) > len(want)
	})
	if !found {
		t.Fatalf("systemd reads %q from the session file, want a line that starts with %q", out, want)
	}
}

// TestGitReadsTheIdentityThatLodgeWrites asks Git itself for the name and
// email in the generated file.
func TestGitReadsTheIdentityThatLodgeWrites(t *testing.T) {
	want := GitChoices{Name: `Ada "Countess" Lovelace \ King`, Email: "ada@example.com"}
	files := render(Choices{Version: 1, Git: want}, mustCatalog(t))
	path := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(path, []byte(files["dot_config/exact_lodge/gitconfig"]), 0o644); err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{"user.name": want.Name, "user.email": want.Email} {
		out, err := exec.Command("git", "config", "--file", path, key).Output()
		if err != nil {
			t.Fatalf("git config %s: %v", key, err)
		}
		if got := strings.TrimSuffix(string(out), "\n"); got != value {
			t.Errorf("Git reads %s = %q, want %q", key, got, value)
		}
	}
}
