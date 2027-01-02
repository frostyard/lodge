package repocheck

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The release rules of ADR-0018: `make bump` is the only way to a tag, the
// first version is v0.8.0, and a pushed tag builds the command with
// GoReleaser and proposes a cask to the Homebrew tap. ADR-0022 adds the APT
// publication request for the window. The Makefile targets run here
// against a repository in a temporary directory, with a stand-in
// for svu. No test runs the real `make bump`.

// releaseRepo is a clone with the Makefile of this repository, and the bare
// repository it calls origin.
type releaseRepo struct {
	t      *testing.T
	dir    string // holds work, origin.git and bin
	work   string
	origin string
	env    []string
}

// svuStandIn is what the stand-in for svu prints.
type svuStandIn struct {
	version string // after "GitVersion:" for --version
	next    string // for `svu next`
	fails   bool   // `svu next` exits 1
}

// newReleaseRepo makes the clone on main, pushed to origin. pin is the svu
// pin in mise.toml, or empty for no pin.
func newReleaseRepo(t *testing.T, pin string, svu svuStandIn) *releaseRepo {
	t.Helper()
	for _, program := range []string{"make", "git"} {
		if _, err := exec.LookPath(program); err != nil {
			t.Fatalf("%s is not on PATH, and the release targets need it", program)
		}
	}
	dir := t.TempDir()
	r := &releaseRepo{t: t, dir: dir, work: filepath.Join(dir, "work"), origin: filepath.Join(dir, "origin.git")}
	bin := filepath.Join(dir, "bin")
	// Not the caller's environment: `make ci` runs this test under make,
	// whose MAKEFLAGS would reach the make that the test starts.
	r.env = []string{
		"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + dir,
		"LC_ALL=C",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Your Name", "GIT_AUTHOR_EMAIL=you@example.com",
		"GIT_COMMITTER_NAME=Your Name", "GIT_COMMITTER_EMAIL=you@example.com",
	}

	write := func(path, content string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
	next := "echo " + svu.next
	if svu.fails {
		next = "echo 'svu: no commits' >&2; exit 1"
	}
	write(filepath.Join(bin, "svu"), "#!/bin/sh\ncase \"$1\" in\n--version) printf 'svu\\n\\nGitVersion:    %s\\n' '"+svu.version+"' ;;\nnext) "+next+" ;;\n*) exit 2 ;;\nesac\n", 0o755)

	root := repoRoot(t)
	for _, name := range []string{"Makefile", "changelog.mk"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(r.work, name), string(data), 0o644)
	}
	mise := "[tools]\nnode = \"24.0.0\"\n"
	if pin != "" {
		mise += "svu = \"" + pin + "\"\n"
	}
	write(filepath.Join(r.work, "mise.toml"), mise, 0o644)

	r.git(dir, "init", "--quiet", "--bare", "--initial-branch=main", r.origin)
	r.git(r.work, "init", "--quiet", "--initial-branch=main")
	r.git(r.work, "add", "-A")
	r.git(r.work, "commit", "--quiet", "-m", "feat: start")
	r.git(r.work, "remote", "add", "origin", r.origin)
	r.git(r.work, "push", "--quiet", "origin", "main")
	return r
}

// git runs Git in dir and returns what it printed.
func (r *releaseRepo) git(dir string, args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = dir, r.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// make runs a target in the clone. extraEnv entries are NAME=value.
func (r *releaseRepo) make(extraEnv []string, args ...string) (stdout, stderr string, err error) {
	r.t.Helper()
	cmd := exec.Command("make", append([]string{"--no-print-directory"}, args...)...)
	cmd.Dir, cmd.Env = r.work, append(slices.Clone(r.env), extraEnv...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

// tags lists the tags of a repository.
func (r *releaseRepo) tags(dir string) string {
	r.t.Helper()
	return r.git(dir, "tag", "--list")
}

func TestBumpVersionIsTheFirstVersionWithoutAReleaseTag(t *testing.T) {
	// svu derives v0.1.0 from a repository without a tag. Go's module index
	// holds that version of the archived repository (ADR-0006).
	r := newReleaseRepo(t, "3.4.1", svuStandIn{version: "3.4.1", next: "v0.1.0"})
	// Tags that are not release versions do not count.
	r.git(r.work, "tag", "dev")
	r.git(r.work, "tag", "continuous")
	stdout, stderr, err := r.make(nil, "bump-version")
	if err != nil || stdout != "v0.8.0\n" {
		t.Fatalf("make bump-version printed %q (%v), want v0.8.0\n%s", stdout, err, stderr)
	}
	if got := r.tags(r.work); got != "continuous\ndev" {
		t.Errorf("make bump-version changed the tags to %q", got)
	}
}

func TestBumpVersionFollowsSvuAfterTheFirstRelease(t *testing.T) {
	r := newReleaseRepo(t, "3.4.1", svuStandIn{version: "3.4.1", next: "v0.9.0"})
	r.git(r.work, "tag", "v0.8.0")
	stdout, stderr, err := r.make(nil, "bump-version")
	if err != nil || stdout != "v0.9.0\n" {
		t.Fatalf("make bump-version printed %q (%v), want v0.9.0\n%s", stdout, err, stderr)
	}
}

func TestBumpVersionRefusesWhatIsNotAVersionFromTheFirstOn(t *testing.T) {
	for _, tc := range []struct {
		name, tag string
		svu       svuStandIn
		want      string
	}{
		{"a version below the first", "v0.7.2", svuStandIn{next: "v0.7.3"}, "v0.7.3 is below v0.8.0"},
		{"a version without the prefix", "v0.8.0", svuStandIn{next: "0.9.0"}, "a release tag is vMAJOR.MINOR.PATCH; found '0.9.0'"},
		{"no answer of svu", "v0.8.0", svuStandIn{fails: true}, "svu next failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.svu.version = "3.4.1"
			r := newReleaseRepo(t, "3.4.1", tc.svu)
			r.git(r.work, "tag", tc.tag)
			stdout, stderr, err := r.make(nil, "bump-version")
			if err == nil {
				t.Fatalf("make bump-version passed and printed %q", stdout)
			}
			if stdout != "" {
				t.Errorf("a refused make bump-version printed a version: %q", stdout)
			}
			if !strings.Contains(stderr, tc.want) {
				t.Errorf("the refusal does not say %q:\n%s", tc.want, stderr)
			}
		})
	}
}

func TestTagCheckTakesOnlyAReleaseVersionFromTheFirstOn(t *testing.T) {
	r := newReleaseRepo(t, "", svuStandIn{})
	for _, tag := range []string{"v0.8.0", "v0.8.1", "v0.10.0", "v1.0.0", "v12.0.3"} {
		if _, stderr, err := r.make(nil, "tag-check", "TAG="+tag); err != nil {
			t.Errorf("make tag-check TAG=%s failed: %v\n%s", tag, err, stderr)
		}
	}
	for _, tc := range []struct {
		tag, want string
		// envOnly: make expands an argument before the recipe runs, so a
		// name that make can read as a function goes through the environment.
		envOnly bool
	}{
		{tag: "v0.7.2", want: "below v0.8.0"},
		{tag: "v0.7.99", want: "below v0.8.0"},
		{tag: "v0.1.0", want: "below v0.8.0"},
		{tag: "v0.0.0", want: "below v0.8.0"},
		{tag: "", want: "vMAJOR.MINOR.PATCH"},
		{tag: "0.8.0", want: "vMAJOR.MINOR.PATCH"},
		{tag: "V0.8.0", want: "vMAJOR.MINOR.PATCH"},
		{tag: "v0.8", want: "vMAJOR.MINOR.PATCH"},
		{tag: "v0.8.0.1", want: "vMAJOR.MINOR.PATCH"},
		{tag: "v0.08.0", want: "vMAJOR.MINOR.PATCH"},
		{tag: "v0.8.0-rc.1", want: "vMAJOR.MINOR.PATCH"},
		{tag: "v1.0.0+build", want: "vMAJOR.MINOR.PATCH"},
		{tag: "dev", want: "vMAJOR.MINOR.PATCH"},
		// A name that a shell or make could read as a command.
		{tag: "v0.8.0;touch${IFS}pwned", want: "vMAJOR.MINOR.PATCH"},
		{tag: "v0.8.0`touch pwned`", want: "vMAJOR.MINOR.PATCH"},
		{tag: "v0.8.0'\"; touch pwned; '", want: "vMAJOR.MINOR.PATCH"},
		{tag: "v0.8.0$(shell touch pwned)", want: "vMAJOR.MINOR.PATCH", envOnly: true},
		{tag: "$(shell touch pwned)v0.8.0", want: "vMAJOR.MINOR.PATCH", envOnly: true},
	} {
		// Once as an argument of make, and once from the environment.
		for _, how := range []string{"argument", "environment"} {
			if tc.envOnly && how == "argument" {
				continue
			}
			var stdout, stderr string
			var err error
			if how == "argument" {
				stdout, stderr, err = r.make(nil, "tag-check", "TAG="+tc.tag)
			} else {
				stdout, stderr, err = r.make([]string{"TAG=" + tc.tag}, "tag-check")
			}
			if err == nil {
				t.Errorf("make tag-check took %q as an %s", tc.tag, how)
				continue
			}
			if !strings.Contains(stdout+stderr, tc.want) {
				t.Errorf("the refusal of %q as an %s does not say %q:\n%s%s", tc.tag, how, tc.want, stdout, stderr)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(r.work, "pwned")); err == nil {
		t.Error("make tag-check ran a command that a tag's name held")
	}
}

func TestSvuVersionCheckRequiresThePinnedSvu(t *testing.T) {
	for _, tc := range []struct {
		name, pin, installed, want string
	}{
		{"no pin", "", "3.4.1", "mise.toml pins no svu"},
		{"another release", "3.4.1", "3.4.4", "expected svu 3.4.1, found 3.4.4"},
		{"the pin", "3.4.1", "3.4.1", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newReleaseRepo(t, tc.pin, svuStandIn{version: tc.installed, next: "v0.9.0"})
			stdout, stderr, err := r.make(nil, "svu-version-check")
			if tc.want == "" {
				if err != nil {
					t.Fatalf("make svu-version-check failed with the pinned svu: %v\n%s%s", err, stdout, stderr)
				}
				return
			}
			if err == nil || !strings.Contains(stdout+stderr, tc.want) {
				t.Fatalf("make svu-version-check: %v, want a refusal that says %q:\n%s%s", err, tc.want, stdout, stderr)
			}
		})
	}
}

func TestBumpMainCheckRequiresMainAsOriginHasIt(t *testing.T) {
	commit := func(r *releaseRepo, dir, name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		r.git(dir, "add", "-A")
		r.git(dir, "commit", "--quiet", "-m", "feat: "+name)
	}
	for _, tc := range []struct {
		name    string
		prepare func(r *releaseRepo)
		want    string
	}{
		{"main as origin has it", func(*releaseRepo) {}, ""},
		{"another branch", func(r *releaseRepo) { r.git(r.work, "switch", "--quiet", "-c", "topic") }, "make bump must run on main"},
		{"no branch", func(r *releaseRepo) { r.git(r.work, "switch", "--quiet", "--detach") }, "found detached HEAD"},
		{"a commit that origin does not have", func(r *releaseRepo) { commit(r, r.work, "ahead") }, "is not origin/main"},
		{"a commit of origin that is not here", func(r *releaseRepo) {
			other := filepath.Join(r.dir, "other")
			r.git(r.dir, "clone", "--quiet", r.origin, other)
			commit(r, other, "behind")
			r.git(other, "push", "--quiet", "origin", "main")
		}, "is not origin/main"},
		{"no origin to ask", func(r *releaseRepo) { r.git(r.work, "remote", "set-url", "origin", filepath.Join(r.dir, "gone.git")) }, "cannot fetch origin main"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newReleaseRepo(t, "3.4.1", svuStandIn{version: "3.4.1", next: "v0.9.0"})
			tc.prepare(r)
			stdout, stderr, err := r.make(nil, "bump-main-check")
			if tc.want == "" {
				if err != nil {
					t.Fatalf("make bump-main-check failed on main as origin has it: %v\n%s%s", err, stdout, stderr)
				}
				return
			}
			if err == nil || !strings.Contains(stdout+stderr, tc.want) {
				t.Fatalf("make bump-main-check: %v, want a refusal that says %q:\n%s%s", err, tc.want, stdout, stderr)
			}
		})
	}
}

// A `make bump` that a check stops makes no tag, here or at origin. The
// gate cannot pass in the temporary repository, which has no code, so the
// last case stops there.
func TestBumpMakesNoTagWhenACheckFails(t *testing.T) {
	for _, tc := range []struct {
		name, pin string
		prepare   func(r *releaseRepo)
		want      string
	}{
		{"no svu pin", "", func(*releaseRepo) {}, "mise.toml pins no svu"},
		{"another branch", "3.4.1", func(r *releaseRepo) { r.git(r.work, "switch", "--quiet", "-c", "topic") }, "make bump must run on main"},
		{"a gate that fails", "3.4.1", func(*releaseRepo) {}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newReleaseRepo(t, tc.pin, svuStandIn{version: "3.4.1", next: "v0.9.0"})
			tc.prepare(r)
			stdout, stderr, err := r.make(nil, "bump")
			if err == nil {
				t.Fatalf("make bump passed:\n%s%s", stdout, stderr)
			}
			if !strings.Contains(stdout+stderr, tc.want) {
				t.Errorf("make bump does not say %q:\n%s%s", tc.want, stdout, stderr)
			}
			if got := r.tags(r.work) + r.tags(r.origin); got != "" {
				t.Errorf("a failed make bump left the tags %q", got)
			}
		})
	}
}

// recipe returns the recipe lines of a Makefile target.
func recipe(t *testing.T, target string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	inside := false
	for line := range strings.SplitSeq(string(data), "\n") {
		switch {
		case strings.HasPrefix(line, target+":"):
			inside = true
		case inside && strings.HasPrefix(line, "\t"):
			lines = append(lines, line)
		case inside:
			return lines
		}
	}
	if len(lines) == 0 {
		t.Fatalf("the Makefile has no target %s", target)
	}
	return lines
}

func TestBumpRunsEveryCheckBeforeItTagsAndPushesOneTag(t *testing.T) {
	lines := recipe(t, "bump")
	text := strings.Join(lines, "\n")
	// In this order. The branch check runs twice: before the gate, and
	// again just before the tag, because the gate takes minutes.
	steps := []string{
		"svu-version-check",
		"bump-main-check",
		"$(MAKE) --no-print-directory verify",
		"git status --porcelain",
		"bump-main-check",
		"$(MAKE) --no-print-directory bump-version",
		`git tag -a "$$version" -m "Version $$version" || exit 1`,
		`git push origin "refs/tags/$$version"`,
	}
	at := 0
	for _, step := range steps {
		i := strings.Index(text[at:], step)
		if i < 0 {
			t.Fatalf("the bump recipe does not run %q after the steps before it:\n%s", step, text)
		}
		at += i + len(step)
	}
	if strings.TrimSpace(text[at:]) != "" {
		t.Errorf("the bump recipe does something after it pushes the tag: %q", text[at:])
	}
	for _, never := range []string{"--force", " -f", "--tags", "push origin main", "git commit"} {
		if strings.Contains(text, never) {
			t.Errorf("the bump recipe holds %q", never)
		}
	}
	if n := strings.Count(text, "git push"); n != 1 {
		t.Errorf("the bump recipe pushes %d times, want 1", n)
	}
}

func TestVersionRuleIsTheFleetsWithLodgesFirstVersion(t *testing.T) {
	root := repoRoot(t)
	makefile, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	// ADR-0006: the archived repository's versions end at v0.7.2.
	if !strings.Contains(string(makefile), "\nFIRST_VERSION := v0.8.0\n") {
		t.Error("the Makefile does not set FIRST_VERSION := v0.8.0")
	}
	svu, err := os.ReadFile(filepath.Join(root, ".svu.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{`tag.prefix: "v"`, "v0: true", "always: true"} {
		if !strings.Contains("\n"+string(svu), "\n"+line+"\n") {
			t.Errorf(".svu.yml has no line %q (core ADR-0012)", line)
		}
	}
	// svu reads only .svu.yml, and gives no error for another name (core ADR-0053).
	if _, err := os.Stat(filepath.Join(root, ".svu.yaml")); err == nil {
		t.Error(".svu.yaml exists; svu reads only .svu.yml")
	}
}

// readRepoFile returns a file of the repository as text.
func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

var (
	topLevelKey  = regexp.MustCompile(`(?m)^([a-z_]+):`)
	emailAddress = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+\.[A-Za-z]{2,}`)
	mainVariable = regexp.MustCompile(`(?m)^\t(\w+)\s+= "`)
)

func TestGoreleaserBuildsTheCommandWithItsFourVariables(t *testing.T) {
	config := readRepoFile(t, ".goreleaser.yaml")
	names := mainVariable.FindAllStringSubmatch(readRepoFile(t, "cmd/lodge-cli/main.go"), -1)
	if len(names) != 4 {
		t.Fatalf("cmd/lodge-cli/main.go sets %d variables at build time, want 4", len(names))
	}
	makefile := readRepoFile(t, "Makefile")
	for _, m := range names {
		flag := "-X main." + m[1] + "="
		if !strings.Contains(config, flag) {
			t.Errorf(".goreleaser.yaml does not set %s", flag)
		}
		if !strings.Contains(makefile, flag) {
			t.Errorf("the Makefile does not set %s", flag)
		}
	}
	for _, line := range []string{
		"    main: ./cmd/lodge-cli\n",
		"    binary: lodge\n",
		"      - CGO_ENABLED=0\n",
		"    goos:\n      - linux\n    goarch:\n      - amd64\n      - arm64\n",
		"      - -trimpath\n",
	} {
		if !strings.Contains(config, line) {
			t.Errorf(".goreleaser.yaml has no %q", line)
		}
	}
}

func TestGoreleaserPublishesTheArchivesTheCaskAndTheWindowsPackage(t *testing.T) {
	config := readRepoFile(t, ".goreleaser.yaml")
	var keys []string
	for _, m := range topLevelKey.FindAllStringSubmatch(config, -1) {
		keys = append(keys, m[1])
	}
	// A section that publishes something more, such as another package
	// or an image, gets an ADR first.
	want := []string{"version", "pro", "project_name", "metadata", "git", "snapshot", "gomod", "builds", "archives", "checksum", "changelog", "release", "nfpms", "before_publish", "homebrew_casks"}
	if !slices.Equal(keys, want) {
		t.Errorf(".goreleaser.yaml has the sections %v, want %v (ADR-0018, ADR-0021)", keys, want)
	}
	// No one's address is in what a release publishes.
	if found := emailAddress.FindString(config); found != "" {
		t.Errorf(".goreleaser.yaml holds an email address: %s", found)
	}
	for _, line := range []string{
		"  - name: lodge\n",
		"    binaries:\n      - lodge\n",
		"    directory: Casks\n",
		"    skip_upload: auto\n",
		"    dependencies:\n      - formula: chezmoi\n    repository:\n",
		"      owner: frostyard\n      name: homebrew-tap\n",
		"      token: \"{{ .Env.HOMEBREW_TAP_TOKEN }}\"\n",
		"      pull_request:\n        enabled: true\n",
		// The archive holds the command only, with no version in its name.
		"archives:\n",
		"  - ids:\n      - lodge\n    name_template: \"{{ .ProjectName }}_{{ .Os }}_{{ .Arch }}\"\n",
		"  name_template: checksums.txt\n",
	} {
		if !strings.Contains(config, line) {
			t.Errorf(".goreleaser.yaml has no %q", line)
		}
	}
}

var (
	goreleaserPin = regexp.MustCompile(`(?m)^\s+version: (\S+)$`)
	secretName    = regexp.MustCompile(`secrets\.([A-Z_]+)`)
)

func TestReleaseWorkflowChecksTheTagAndTheSourceBeforeItPublishes(t *testing.T) {
	workflow := readRepoFile(t, ".github/workflows/release.yml")
	for _, text := range []string{
		"on:\n  push:\n    tags:\n      - \"v*\"\n",
		"\npermissions: {}\n",
		"          persist-credentials: false\n",
		"          args: release --clean\n",
		"            dist/checksums.txt\n            dist/*.tar.gz\n            dist/*.deb\n",
	} {
		if !strings.Contains(workflow, text) {
			t.Errorf("release.yml has no %q", text)
		}
	}
	// Nothing else starts a release.
	for _, never := range []string{"workflow_dispatch", "pull_request", "schedule:", "branches:"} {
		if strings.Contains(workflow, never) {
			t.Errorf("release.yml holds %q", never)
		}
	}
	at := 0
	for _, step := range []string{
		`run: TAG="$GITHUB_REF_NAME" make tag-check` + "\n",
		"Require the Homebrew tap token",
		"      - name: Require the APT publication token\n" +
			"        env:\n          APT_PUBLISH_TOKEN: ${{ secrets.APT_PUBLISH_TOKEN }}\n" +
			"        run: |\n          if [ -z \"$APT_PUBLISH_TOKEN\" ]; then\n",
		textRuntime,
		"run: make ci\n",
		"goreleaser/goreleaser-action@",
		"actions/attest-build-provenance@",
	} {
		i := strings.Index(workflow[at:], step)
		if i < 0 {
			t.Fatalf("release.yml does not run %q after the steps before it", step)
		}
		at += i + len(step)
	}
	// A job that publishes restores no cache.
	if n := strings.Count(workflow, "          cache: false\n"); n != 2 {
		t.Errorf("release.yml turns the cache off %d times, want 2: setup-go and mise-action", n)
	}
	var secrets []string
	for _, m := range secretName.FindAllStringSubmatch(workflow, -1) {
		if !slices.Contains(secrets, m[1]) {
			secrets = append(secrets, m[1])
		}
	}
	slices.Sort(secrets)
	if want := []string{"APT_PUBLISH_TOKEN", "GITHUB_TOKEN", "GORELEASER_KEY", "HOMEBREW_TAP_TOKEN"}; !slices.Equal(secrets, want) {
		t.Errorf("release.yml reads the secrets %v, want %v", secrets, want)
	}
}

func TestReleaseWorkflowRequestsAPTPublicationAfterAttestation(t *testing.T) {
	workflow := readRepoFile(t, ".github/workflows/release.yml")
	const dispatch = "      - name: Request APT publication\n"
	before, step, found := strings.Cut(workflow, dispatch)
	if !found || !strings.Contains(before, "      - uses: actions/attest-build-provenance@") {
		t.Fatal("release.yml does not request APT publication after attestation (ADR-0022)")
	}
	// The template gate checks the SHA pin. The request uses the publisher's
	// configured suites, so the payload holds only the repository and tag.
	action, inputs, _ := strings.Cut(step, "\n")
	if !strings.HasPrefix(action, "        uses: peter-evans/repository-dispatch@") {
		t.Errorf("release.yml uses the wrong action for the APT publication request: %s", action)
	}
	const want = `        with:
          token: ${{ secrets.APT_PUBLISH_TOKEN }}
          repository: frostyard/apt-publisher
          event-type: publish-deb
          client-payload: '{"repo": "${{ github.repository }}", "tag": "${{ github.ref_name }}"}'
`
	if inputs != want {
		t.Errorf("release.yml must end with the APT publication request inputs:\n%s", want)
	}
}

// runsTheGate finds a step of a workflow that runs the tests: `make ci`,
// `make verify`, `make check` or `make test`, alone or with variables.
var runsTheGate = regexp.MustCompile(`(?m)^\s+(?:- )?run: (?:\S+=\S+ )*make (?:ci|verify|check|test)\b`)

// textRuntime is the step that installs what the window's tests draw
// text with: Pango with cairo, and one font (ADR-0020).
const textRuntime = "sudo apt-get install --yes --no-install-recommends fonts-dejavu-core libpangocairo-1.0-0\n"

// TestEveryWorkflowThatRunsTheTestsInstallsTheirTextRuntime holds the
// gate of a release to what the gate of a pull request has: the tests of
// internal/window draw text without a display, and a runner without Pango
// or without a font fails them. A release would stop at its own gate.
func TestEveryWorkflowThatRunsTheTestsInstallsTheirTextRuntime(t *testing.T) {
	dir := filepath.Join(repoRoot(t), ".github", "workflows")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, e := range entries {
		rel := filepath.Join(".github", "workflows", e.Name())
		workflow := readRepoFile(t, rel)
		gate := runsTheGate.FindStringIndex(workflow)
		if gate == nil {
			continue
		}
		found = append(found, e.Name())
		install := strings.Index(workflow, textRuntime)
		switch {
		case install < 0:
			t.Errorf("%s runs the tests and does not install their text runtime: no %q", rel, strings.TrimSpace(textRuntime))
		case install > gate[0]:
			t.Errorf("%s installs the text runtime of the tests after it runs them", rel)
		}
		if update := strings.Index(workflow, "sudo apt-get update\n"); update < 0 || update > install {
			t.Errorf("%s does not run `apt-get update` before it installs the text runtime", rel)
		}
	}
	// The two workflows that run the tests today. A third one joins the
	// list here, so that a change of the pattern above cannot lose one.
	if want := []string{"ci.yml", "release.yml"}; !slices.Equal(found, want) {
		t.Errorf("the workflows that run the tests are %v, want %v", found, want)
	}
}

func TestReleaseConfigurationCheckPublishesNothing(t *testing.T) {
	workflow := readRepoFile(t, ".github/workflows/release-config.yml")
	paths := "    paths:\n      - .goreleaser.yaml\n      - scripts/format-lodge-cask.sed\n      - .github/workflows/release.yml\n      - .github/workflows/release-config.yml\n"
	if n := strings.Count(workflow, paths); n != 2 {
		t.Errorf("release-config.yml lists the release configuration paths %d times, want 2: for a pull request and for main", n)
	}
	for _, text := range []string{
		"\npermissions: {}\n",
		"    permissions:\n      contents: read\n    env:\n",
		"          persist-credentials: false\n",
		"          args: check\n",
		"          args: release --snapshot --clean\n",
	} {
		if !strings.Contains(workflow, text) {
			t.Errorf("release-config.yml has no %q", text)
		}
	}
	for _, never := range []string{"write", "HOMEBREW_TAP_TOKEN", "GITHUB_TOKEN", "args: release --clean"} {
		if strings.Contains(workflow, never) {
			t.Errorf("release-config.yml holds %q", never)
		}
	}
	if n := strings.Count(workflow, "args: "); n != 2 {
		t.Errorf("release-config.yml runs GoReleaser %d times, want 2", n)
	}
	// Every step after the first runs only with the key.
	steps := len(regexp.MustCompile(`(?m)^      - (name|uses): `).FindAllString(workflow, -1))
	if guarded := strings.Count(workflow, "        if: env.HAS_GORELEASER_KEY == 'true'\n"); steps < 5 || guarded != steps-1 {
		t.Errorf("release-config.yml has %d steps, and %d that need the key, want all but the first", steps, guarded)
	}
}

func TestGoreleaserHasOneExactPin(t *testing.T) {
	var pins []string
	for _, rel := range []string{".github/workflows/release.yml", ".github/workflows/release-config.yml"} {
		for _, m := range goreleaserPin.FindAllStringSubmatch(readRepoFile(t, rel), -1) {
			pins = append(pins, m[1])
		}
	}
	if len(pins) != 3 {
		t.Fatalf("the two release workflows name a GoReleaser version %d times, want 3: %v", len(pins), pins)
	}
	exact := regexp.MustCompile(`^v\d+\.\d+\.\d+$`)
	for _, pin := range pins {
		if pin != pins[0] || !exact.MatchString(pin) {
			t.Errorf("the GoReleaser versions are %v, want 1 exact version", pins)
			break
		}
	}
}

func TestTheCaskHookFormatsTheChezmoiDependency(t *testing.T) {
	const raw = "cask \"lodge\" do\n  livecheck do\n    skip \"Generated by GoReleaser\"\n  end\n  depends_on formula: [\n      \"chezmoi\",\n    ]\n\n  binary \"lodge\"\nend\n"
	const want = "cask \"lodge\" do\n  livecheck do\n    skip \"Generated by GoReleaser\"\n  end\n\n  depends_on formula: \"chezmoi\"\n\n  binary \"lodge\"\nend\n"
	cmd := exec.CommandContext(t.Context(), "sed", "-z", "-f", filepath.Join(repoRoot(t), "scripts/format-lodge-cask.sed"))
	cmd.Stdin = strings.NewReader(raw)
	out, err := cmd.CombinedOutput()
	if err != nil || string(out) != want {
		t.Fatalf("formatting the single dependency: %v\n%s\nwant:\n%s", err, out, want)
	}
}
