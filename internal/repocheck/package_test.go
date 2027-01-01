package repocheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The rules of the window's package (ADR-0021). GoReleaser builds it in a
// release, and the workflow release-config.yml reads the built package;
// these tests read the configuration and the files that go into it, and
// need no GoReleaser.

// section returns the part of the GoReleaser configuration from the line
// start to the next line that begins a top-level key or a list entry of the
// same depth.
func section(t *testing.T, config, start string) string {
	t.Helper()
	i := strings.Index(config, start)
	if i < 0 {
		t.Fatalf(".goreleaser.yaml has no %q", start)
	}
	rest := config[i+len(start):]
	end := regexp.MustCompile(`(?m)^(  - id: |[a-z_]+:)`).FindStringIndex(rest)
	if end == nil {
		return rest
	}
	return rest[:end[0]]
}

func TestGoreleaserBuildsTheWindowAsMakeDoes(t *testing.T) {
	config := readRepoFile(t, ".goreleaser.yaml")
	build := section(t, config, "  - id: lodge-window\n    binary: lodge-window\n")
	names := mainVariable.FindAllStringSubmatch(readRepoFile(t, "cmd/lodge-window/main.go"), -1)
	if len(names) != 4 {
		t.Fatalf("cmd/lodge-window/main.go sets %d variables at build time, want 4", len(names))
	}
	for _, m := range names {
		if flag := "-X main." + m[1] + "="; !strings.Contains(build, flag) {
			t.Errorf("the window's build does not set %s", flag)
		}
	}
	// MyGo's production build, without the inspector and without CGO: the
	// Makefile's WINDOW_TAGS and WINDOW_LDFLAGS (ADR-0020).
	for _, line := range []string{
		"    main: ./cmd/lodge-window\n",
		"      - CGO_ENABLED=0\n",
		"    goos:\n      - linux\n    goarch:\n      - amd64\n      - arm64\n",
		"      - -trimpath\n",
		"      - -tags=mygo_noinspector\n",
		"      - -X github.com/egoist/mygo.production=1\n",
	} {
		if !strings.Contains(build, line) {
			t.Errorf("the window's build has no %q", line)
		}
	}
	makefile := readRepoFile(t, "Makefile")
	for _, want := range []string{"WINDOW_TAGS := mygo_noinspector\n", "-X github.com/egoist/mygo.production=1"} {
		if !strings.Contains(makefile, want) {
			t.Errorf("the Makefile does not hold %q, which the release's build has", want)
		}
	}
}

func TestThePackageHoldsTheWindowOnly(t *testing.T) {
	config := readRepoFile(t, ".goreleaser.yaml")
	pkg := section(t, config, "nfpms:\n  - id: lodge-window\n")
	for _, line := range []string{
		// Only the window's build: the command has no package (ADR-0018).
		"    ids:\n      - lodge-window\n    package_name: frostyard-lodge-window\n",
		"    bindir: /usr/bin\n",
		"    maintainer: Frostyard\n",
		"    dependencies:\n      - libc6\n      - libgtk-4-1 (>= 4.14)\n      - libpangocairo-1.0-0\n      - git\n    contents:\n",
		"    formats:\n      - deb\n",
	} {
		if !strings.Contains(pkg, line) {
			t.Errorf("the package has no %q", line)
		}
	}
	if n := strings.Count(config, "package_name: "); n != 1 {
		t.Errorf(".goreleaser.yaml makes %d packages, want 1: the window's", n)
	}
	// No script runs at install time, and no file goes outside /usr.
	for _, never := range []string{"scripts:", "preinstall", "postinstall", "dst: /etc", "dst: /home", "dst: /opt"} {
		if strings.Contains(pkg, never) {
			t.Errorf("the package holds %q", never)
		}
	}
	root := repoRoot(t)
	pairs := regexp.MustCompile(`(?m)^      - src: \./(\S+)\n        dst: (\S+)$`).FindAllStringSubmatch(pkg, -1)
	if len(pairs) != 4 || strings.Count(pkg, "- src: ") != 4 {
		t.Fatalf("the package names %d files, want 4: the licence, desktop entry and two icons", len(pairs))
	}
	const copyright = "/usr/share/doc/frostyard-lodge-window/copyright"
	if !strings.Contains(pkg, "      - src: ./LICENSE\n        dst: "+copyright+"\n") {
		t.Errorf("the package does not install LICENSE at %s", copyright)
	}
	workflow := readRepoFile(t, ".github/workflows/release-config.yml")
	if !strings.Contains(workflow, "for file in usr/bin/lodge-window "+strings.TrimPrefix(copyright, "/")+" ") {
		t.Errorf("the package check does not require %s", copyright)
	}
	for _, m := range pairs {
		if info, err := os.Stat(filepath.Join(root, m[1])); err != nil || info.Size() == 0 {
			t.Errorf("the package's file %s is missing or empty: %v", m[1], err)
		}
		if m[1] == "LICENSE" {
			continue
		}
		// A desktop file keeps its name, and goes where the desktop looks.
		if !strings.HasPrefix(m[2], "/usr/share/applications/") && !strings.HasPrefix(m[2], "/usr/share/icons/hicolor/") {
			t.Errorf("%s goes to %s, outside the desktop's folders", m[1], m[2])
		}
		if want := "/usr/share/" + strings.TrimPrefix(m[1], "data/"); m[2] != want && m[2] != "/usr/share/applications/"+filepath.Base(m[1]) {
			t.Errorf("%s goes to %s, want %s", m[1], m[2], want)
		}
	}
}

func TestTheDesktopEntryStartsTheWindowUnderItsAppID(t *testing.T) {
	id := regexp.MustCompile(`(?m)^\tAppID\s+= "([^"]+)"$`).FindStringSubmatch(readRepoFile(t, "internal/window/main.go"))
	if id == nil {
		t.Fatal("internal/window/main.go has no AppID")
	}
	entry := readRepoFile(t, "data/"+id[1]+".desktop")
	for _, line := range []string{
		"[Desktop Entry]\n",
		"Type=Application\n",
		"Name=Lodge\n",
		// The window puts Homebrew's folders on the PATH itself, so no
		// wrapper starts it (window.Environment).
		"Exec=lodge-window\n",
		"Terminal=false\n",
		// The desktop finds the window's icon and groups its windows by
		// the app ID that the window sets.
		"Icon=" + id[1] + "\n",
		"StartupWMClass=" + id[1] + "\n",
	} {
		if !strings.Contains(entry, line) {
			t.Errorf("the desktop entry has no line %q", strings.TrimSpace(line))
		}
	}
	for _, rel := range []string{
		"data/icons/hicolor/scalable/apps/" + id[1] + ".svg",
		"data/icons/hicolor/symbolic/apps/" + id[1] + "-symbolic.svg",
	} {
		if !strings.Contains(readRepoFile(t, rel), "<svg ") {
			t.Errorf("%s is not an SVG picture", rel)
		}
	}
	// One picture: the symbolic icon is the one that the window draws in
	// its own top bar.
	if readRepoFile(t, "data/icons/hicolor/symbolic/apps/"+id[1]+"-symbolic.svg") != readRepoFile(t, "internal/window/assets/lodge-symbolic.svg") {
		t.Error("the package's symbolic icon differs from internal/window/assets/lodge-symbolic.svg")
	}
}
