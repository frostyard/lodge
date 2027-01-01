package lodge_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

// snowsLine is the line that Snow Manager adds to ~/.bashrc to load Snow's
// own shell setup (frostyard/chairlift, internal/shellsetup; snosi
// ADR-0064). It is written out here, so that a change to Lodge's copy of
// it fails a test.
const snowsLine = "[ ! -r /usr/share/snow/shell/bash/load.bash ] || . /usr/share/snow/shell/bash/load.bash # Snow shell setup"

// repoBashrc returns the setup repo's copy of ~/.bashrc. chezmoi names the
// copy after the file's permissions, which follow the umask: dot_bashrc,
// or private_dot_bashrc for a file that only its owner can read.
func (h *home) repoBashrc() string {
	h.t.Helper()
	for _, name := range []string{"dot_bashrc", "private_dot_bashrc"} {
		data, err := os.ReadFile(filepath.Join(h.source, name))
		if err == nil {
			return string(data)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			h.t.Fatal(err)
		}
	}
	h.t.Fatal("the setup repo has no copy of ~/.bashrc")
	return ""
}

// TestSetupTakesSnowsLineOutOfBashrc starts a setup on a home whose
// ~/.bashrc loads Snow's shell setup. Snow's snippets set up the same tools
// as Lodge's lines, so with both lines every tool would load twice. The
// new setup keeps the file without Snow's line: on this computer, in the
// repo, and so on the next computer. A line that only looks like Snow's
// stays, and the copy in the backup directory holds the file as it was.
func TestSetupTakesSnowsLineOutOfBashrc(t *testing.T) {
	const (
		mine      = "export EDITOR=vi\n"
		after     = "alias ll='ls -l'\n"
		commented = "# " + snowsLine + "\n"
		indented  = "  " + snowsLine + "\n"
		other     = "[ ! -r /usr/share/snow/shell/zsh/load.zsh ] || . /usr/share/snow/shell/zsh/load.zsh # Snow shell setup\n"
	)
	entry := lodge.Entry(".bashrc")
	for _, tc := range []struct {
		name, before, want string
		// unchanged is true when the setup has nothing to write to the
		// file, so it makes no copy of it.
		unchanged bool
	}{
		{name: "Snow's line between the person's lines", before: mine + snowsLine + "\n" + after, want: entry + mine + after},
		{name: "Snow's line as the last line, without a newline", before: mine + snowsLine, want: entry + mine},
		{name: "Snow's line with spaces after it, twice", before: snowsLine + "  \n" + mine + snowsLine + "\t\n", want: entry + mine},
		{name: "only Snow's line", before: snowsLine + "\n", want: entry},
		{name: "Lodge's entry is there already", before: entry + mine + snowsLine + "\n", want: entry + mine},
		{name: "lines that only look like Snow's", before: mine + commented + indented + other, want: entry + mine + commented + indented + other},
		{name: "Lodge's entry and no line of Snow's", before: entry + mine, want: entry + mine, unchanged: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			h := newHome(t)
			h.write(".bashrc", tc.before)

			// A dry run names the file when the setup would change it, and
			// changes nothing.
			before := h.everything()
			dry, err := h.dry().Setup(ctx, lodge.SetupOptions{Tools: []string{"bat"}})
			if err != nil {
				t.Fatalf("dry run of Setup: %v", err)
			}
			if got := slices.Contains(dry.Would, ".bashrc"); got == tc.unchanged {
				t.Errorf("the dry run lists .bashrc: %v; Would = %q", got, dry.Would)
			}
			if h.everything() != before {
				t.Fatal("the dry run changed something")
			}

			res, err := h.Setup(ctx, lodge.SetupOptions{Tools: []string{"bat"}})
			if err != nil {
				t.Fatalf("Setup: %v", err)
			}
			if got := h.read(".bashrc"); got != tc.want {
				t.Errorf("~/.bashrc is\n%q\nwant\n%q", got, tc.want)
			}
			if got := h.repoBashrc(); got != tc.want {
				t.Errorf("the repo's copy of ~/.bashrc is\n%q\nwant\n%q", got, tc.want)
			}
			var copies []string
			for _, b := range res.Backups {
				if b.Path != ".bashrc" {
					continue
				}
				data, err := os.ReadFile(b.Copy)
				if err != nil {
					t.Fatal(err)
				}
				copies = append(copies, string(data))
			}
			switch {
			case tc.unchanged && len(copies) != 0:
				t.Errorf("Setup copied a ~/.bashrc that it did not change: %q", copies)
			case !tc.unchanged && !slices.Equal(copies, []string{tc.before}):
				t.Errorf("the copies of ~/.bashrc are %q, want the file as it was", copies)
			}
			h.mustBeClean()
		})
	}
}
