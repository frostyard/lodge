package window

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/frostyard/frostui"
	"github.com/frostyard/frostui/frostuitest"
	"github.com/frostyard/lodge/internal/testhome"
	"github.com/frostyard/lodge/lodge"
)

// person is one temporary home directory with the real engine for it, the
// window's state and a loop that stands in for the UI thread. No test of
// the window touches the developer's home.
type person struct {
	t    *testing.T
	home string
	log  string
	env  []string
	eng  *lodge.Client
	loop *frostuitest.Loop
	con  *frostui.Console
	m    *Main
}

// newPerson returns an empty home whose PATH holds the stand-ins in place
// of Homebrew and mise, and a window for it that has not looked yet.
func newPerson(t *testing.T) *person {
	t.Helper()
	return newPersonWith(t, Options{Version: "test"})
}

// newPersonWith takes the window's options, and variables for the
// stand-ins, such as LODGE_TEST_BREW_INSTALLED=htop.
func newPersonWith(t *testing.T, opts Options, env ...string) *person {
	t.Helper()
	root := t.TempDir()
	p := &person{t: t, home: filepath.Join(root, "home"), log: filepath.Join(root, "installs.log"),
		loop: frostuitest.NewLoop(), con: NewConsole()}
	bin := filepath.Join(root, "bin")
	for _, dir := range []string{p.home, bin} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := testhome.WriteStandIns(bin); err != nil {
		t.Fatal(err)
	}
	p.env = append([]string{"PATH=" + bin + ":/usr/bin:/bin", "LC_ALL=C", "LODGE_TEST_LOG=" + p.log}, env...)
	p.eng = p.client(opts.DryRun)
	p.m = NewMain(p.eng, p.con, p.loop.Post, opts)
	return p
}

// client returns an engine for the home.
func (p *person) client(dryRun bool) *lodge.Client {
	p.t.Helper()
	chezmoi, err := testhome.Chezmoi()
	if err != nil {
		p.t.Fatal(err)
	}
	c, err := lodge.New(lodge.Options{Home: p.home, Env: p.env, Chezmoi: chezmoi, DryRun: dryRun,
		Output: p.con.Writer(frostui.LevelOutput, "install")})
	if err != nil {
		p.t.Fatal(err)
	}
	return c
}

// setup starts a setup with tools in the home, as `lodge setup` does.
func (p *person) setup(tools ...string) {
	p.t.Helper()
	if _, err := p.client(false).Setup(context.Background(), lodge.SetupOptions{Tools: tools}); err != nil {
		p.t.Fatalf("setup: %v", err)
	}
}

// write writes a file of the home.
func (p *person) write(rel, content string) {
	p.t.Helper()
	path := filepath.Join(p.home, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

// read returns a file of the home.
func (p *person) read(rel string) string {
	p.t.Helper()
	data, err := os.ReadFile(filepath.Join(p.home, rel))
	if err != nil {
		p.t.Fatal(err)
	}
	return string(data)
}

// settle runs the UI thread's work until no job runs or waits. The engine
// runs the real chezmoi, so it waits longer than frostuitest's RunUntil.
func (p *person) settle() {
	p.t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for {
		p.loop.Flush()
		if !p.m.Busy() && p.loop.Pending() == 0 {
			return
		}
		if time.Now().After(deadline) {
			p.t.Fatal("the window's jobs did not end")
		}
		time.Sleep(time.Millisecond)
	}
}

// look asks the engine about the home and waits for the answer.
func (p *person) look() {
	p.t.Helper()
	p.m.Refresh()
	p.settle()
}

// window draws the window without a display.
func (p *person) window() *ui.Tester {
	p.t.Helper()
	tt := ui.NewTester(p.m.View, 1280, 900)
	p.t.Cleanup(tt.Close)
	return tt
}

// hasAll fails t for each text tt does not show.
func hasAll(t *testing.T, tt *ui.Tester, texts ...string) {
	t.Helper()
	for _, s := range texts {
		if !tt.HasText(s) {
			t.Errorf("the window does not show %q; it shows:\n%s", s, strings.Join(tt.Texts(), "\n"))
		}
	}
}

// hasNone fails t for each text tt shows.
func hasNone(t *testing.T, tt *ui.Tester, texts ...string) {
	t.Helper()
	for _, s := range texts {
		if tt.HasText(s) {
			t.Errorf("the window shows %q", s)
		}
	}
}
