package window

import (
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/frostyard/frostui"
	"github.com/frostyard/lodge/internal/testhome"
	"github.com/frostyard/lodge/lodge"
)

// picture writes the window as a PNG, light and dark, into the directory
// that LODGE_SNAPSHOT_DIR names. Without the variable it only draws.
func picture(t *testing.T, p *person, name string) {
	t.Helper()
	// The icons come from Adwaita where it is installed, so a picture does
	// not depend on the desktop it was taken on.
	t.Setenv("FROSTUI_ICON_THEME", "Adwaita")
	frostui.SetIcons(frostui.NewIcons(map[string][]byte{AppID + "-symbolic": logoSVG}))
	t.Cleanup(func() { frostui.SetIcons(nil) })
	dir := os.Getenv("LODGE_SNAPSHOT_DIR")
	// LODGE_SNAPSHOT_HEIGHT draws a taller window, to see a long page
	// whole.
	height := float32(800)
	if h, err := strconv.Atoi(os.Getenv("LODGE_SNAPSHOT_HEIGHT")); err == nil && h > 0 {
		height = float32(h)
	}
	for _, dark := range []bool{false, true} {
		tt := ui.NewTesterWith(p.m.View, 1200, height, ui.TesterOptions{Dark: dark})
		if dir == "" {
			tt.Close()
			continue
		}
		file := name + ".png"
		if dark {
			file = name + "-dark.png"
		}
		f, err := os.Create(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		tt.Close()
		t.Logf("wrote %s", f.Name())
	}
}

// TestHomeSnapshot draws Home with differences, in both themes.
func TestHomeSnapshot(t *testing.T) {
	p := newPerson(t)
	p.setup("bat", "ripgrep", "fzf")
	p.write(".bashrc", p.read(".bashrc")+"\nalias ll='ls -l'\n")
	if err := testhome.Lose(p.log, "brew", "bat"); err != nil {
		t.Fatal(err)
	}
	p.look()
	picture(t, p, "home")
}

// TestSetupSnapshot draws Home on a computer without a setup.
func TestSetupSnapshot(t *testing.T) {
	p := newPerson(t)
	p.look()
	picture(t, p, "no-setup")
}

// TestOutcomeSnapshot draws Home after a change that worked, and after
// one that the engine refused.
func TestOutcomeSnapshot(t *testing.T) {
	p := newPerson(t)
	p.setup("bat", "ripgrep")
	p.write(".bashrc", p.read(".bashrc")+"\nalias ll='ls -l'\n")
	p.look()
	p.m.Sync("")
	p.settle()
	picture(t, p, "refused")
	p.m.Save()
	p.settle()
	picture(t, p, "saved")
}

// TestToolsSnapshot draws Tools with a tool outside the catalog and tools
// that only this computer has.
func TestToolsSnapshot(t *testing.T) {
	p := newPersonWith(t, Options{Version: "test"}, "LODGE_TEST_BREW_INSTALLED=htop owner/tap/thing")
	p.setup("bat", "fzf", "starship", "node", "sk")
	p.look()
	p.m.shell.Select("tools")
	picture(t, p, "tools")
	p.m.forms.others.Set(true)
	p.m.forms.toolFilter.Set("no such words")
	picture(t, p, "tools-rest")
}

// TestShellSnapshot draws Shell and Git before a check and after one that
// found something.
func TestShellSnapshot(t *testing.T) {
	p := newPerson(t)
	if _, err := p.client(false).Setup(t.Context(), lodge.SetupOptions{Starter: true}); err != nil {
		t.Fatal(err)
	}
	p.look()
	p.m.shell.Select("shell")
	p.m.forms.aliasList.Set(true)
	picture(t, p, "shell")
	p.m.forms.aliasList.Set(false)
	p.m.check = &checked{Report: &lodge.ShellReport{
		Tools:    []string{"atuin", "fzf", "starship", lodge.OwnLines},
		Keys:     []lodge.BoundKey{{Key: "Ctrl+R", Tool: "fzf", Also: []string{"atuin"}}, {Key: "Ctrl+T", Tool: "fzf"}},
		Compared: true,
		Clashes: []lodge.Clash{
			{Tool: "fzf", Kind: lodge.KindKey, Name: `\C-r`, Key: "Ctrl+R", Keymap: "emacs", YoursKind: lodge.KindKey, Yours: "readline reverse-search-history"},
		},
		LostHooks: []lodge.LostHook{{Tool: "starship", Variable: "PROMPT_COMMAND", Command: "starship_precmd"}},
		Dropped:   []string{"atuin"},
	}}
	picture(t, p, "shell-checked")
}

// TestFilesSnapshot draws Your files with a file that has an edit.
func TestFilesSnapshot(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	p.write(".config/htop/htoprc", "color_scheme=0\n")
	if _, err := p.client(false).AddFile(t.Context(), ".config/htop/htoprc"); err != nil {
		t.Fatal(err)
	}
	p.write(".config/htop/htoprc", "color_scheme=6\n")
	p.look()
	p.m.shell.Select("files")
	picture(t, p, "files")
}

// TestHistorySnapshot draws History with a change that is not sent.
func TestHistorySnapshot(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	ctx := t.Context()
	if _, err := p.client(false).Sync(ctx, lodge.SyncOptions{To: emptyRepo(t)}); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"fzf", "ripgrep"} {
		if _, err := p.client(false).Install(ctx, tool, lodge.InstallOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	p.look()
	p.m.shell.Select("history")
	picture(t, p, "history")
}
