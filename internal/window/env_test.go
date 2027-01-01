package window

import (
	"slices"
	"testing"
)

// TestEnvironmentPutsHomebrewOnThePath checks the rule of ADR-0020: a
// window that starts from the desktop finds Homebrew and mise as a
// terminal does.
func TestEnvironmentPutsHomebrewOnThePath(t *testing.T) {
	const home = "/home/you"
	on := func(paths ...string) func(string) bool {
		return func(p string) bool { return slices.Contains(paths, p) }
	}
	brew := []string{"/home/linuxbrew/.linuxbrew/bin/brew", "/home/linuxbrew/.linuxbrew/bin", "/home/linuxbrew/.linuxbrew/sbin"}
	for _, tc := range []struct {
		name    string
		environ []string
		exists  func(string) bool
		want    []string
	}{
		{"a desktop session without Homebrew's folder",
			[]string{"LANG=C", "PATH=/usr/bin:/bin"}, on(brew...),
			[]string{"LANG=C", "PATH=/home/linuxbrew/.linuxbrew/bin:/home/linuxbrew/.linuxbrew/sbin:/usr/bin:/bin"}},
		{"a PATH that holds the folders keeps its order",
			[]string{"PATH=/usr/bin:/home/linuxbrew/.linuxbrew/bin:/home/linuxbrew/.linuxbrew/sbin"}, on(brew...),
			[]string{"PATH=/usr/bin:/home/linuxbrew/.linuxbrew/bin:/home/linuxbrew/.linuxbrew/sbin"}},
		{"a folder that is not there is not added",
			[]string{"PATH=/usr/bin"}, on("/home/linuxbrew/.linuxbrew/bin/brew", "/home/linuxbrew/.linuxbrew/bin"),
			[]string{"PATH=/home/linuxbrew/.linuxbrew/bin:/usr/bin"}},
		{"a computer without Homebrew",
			[]string{"PATH=/usr/bin"}, on(),
			[]string{"PATH=/usr/bin"}},
		{"Homebrew's folder without brew in it",
			[]string{"PATH=/usr/bin"}, on("/home/linuxbrew/.linuxbrew/bin", "/home/linuxbrew/.linuxbrew/sbin"),
			[]string{"PATH=/usr/bin"}},
		{"Homebrew in the home directory",
			[]string{"PATH=/usr/bin"}, on(home+"/.linuxbrew/bin/brew", home+"/.linuxbrew/bin"),
			[]string{"PATH=" + home + "/.linuxbrew/bin:/usr/bin"}},
		{"the person's own programs go last",
			[]string{"PATH=/usr/bin"}, on(home + "/.local/bin"),
			[]string{"PATH=/usr/bin:" + home + "/.local/bin"}},
		{"no PATH at all",
			[]string{"LANG=C"}, on(brew...),
			[]string{"LANG=C", "PATH=/home/linuxbrew/.linuxbrew/bin:/home/linuxbrew/.linuxbrew/sbin"}},
		{"the last PATH counts, as for the programs Lodge runs",
			[]string{"PATH=/old", "PATH=/usr/bin"}, on(brew...),
			[]string{"PATH=/old", "PATH=/home/linuxbrew/.linuxbrew/bin:/home/linuxbrew/.linuxbrew/sbin:/usr/bin"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := slices.Clone(tc.environ)
			got := Environment(tc.environ, home, tc.exists)
			if !slices.Equal(got, tc.want) {
				t.Errorf("Environment = %q, want %q", got, tc.want)
			}
			if !slices.Equal(tc.environ, before) {
				t.Errorf("Environment changed its argument: %q", tc.environ)
			}
		})
	}
}
