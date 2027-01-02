package lodge_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/frostyard/lodge/lodge"
)

// TestChezmoiSettingsThatDoNotFitStopLodge puts one setting at a time in
// the person's chezmoi configuration, and requires the tested calls to stop
// with a *ConfigError that names it, and changes nothing (ADR-0008).
func TestChezmoiSettingsThatDoNotFitStopLodge(t *testing.T) {
	ctx := t.Context()
	const config = ".config/chezmoi/chezmoi.toml"
	for name, tc := range map[string]struct{ config, want string }{
		"git.autoAdd":    {"[git]\nautoAdd = true\n", "git.autoAdd is on"},
		"git.autoCommit": {"[git]\nautoCommit = true\n", "git.autoCommit is on"},
		"git.autoPush":   {"[git]\nautoPush = true\n", "git.autoPush is on"},
		"mode":           {"mode = \"symlink\"\n", `mode is "symlink"`},
		"sourceDir":      {"sourceDir = \"/somewhere/else\"\n", "chezmoi keeps its repo in /somewhere/else"},
		"destDir":        {"destDir = \"/somewhere/else\"\n", "chezmoi writes to /somewhere/else"},
	} {
		t.Run(name, func(t *testing.T) {
			h := setUp(t, "bat")
			h.appendTo(".bashrc", "alias gs='git status'\n")
			h.write(config, tc.config)
			before := h.everything()

			calls := map[string]func() error{
				"Status":  func() error { _, err := h.Status(ctx); return err },
				"History": func() error { _, err := h.History(ctx, 0); return err },
				"Setup":   func() error { _, err := h.Setup(ctx, lodge.SetupOptions{ReplaceExisting: true}); return err },
				"Install": func() error { _, err := h.Install(ctx, "node", lodge.InstallOptions{}); return err },
				"Remove":  func() error { _, err := h.Remove(ctx, "bat"); return err },
				"Save":    func() error { _, err := h.Save(ctx); return err },
				"Undo":    func() error { _, err := h.Undo(ctx); return err },
				"Apply":   func() error { _, err := h.Apply(ctx); return err },
				"dry run": func() error { _, err := h.dry().Install(ctx, "node", lodge.InstallOptions{}); return err },
			}
			for call, run := range calls {
				var cfg *lodge.ConfigError
				if err := run(); !errors.As(err, &cfg) || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("%s: %v, want a ConfigError that says %q", call, err, tc.want)
				}
			}
			if after := h.everything(); after != before {
				t.Fatalf("a refused call changed something:\nbefore:\n%s\nafter:\n%s", before, after)
			}
		})
	}

	t.Run("before there is a setup", func(t *testing.T) {
		h := newHome(t)
		h.write(config, "[git]\nautoCommit = true\n")
		before := h.everything()
		var cfg *lodge.ConfigError
		if _, err := h.Setup(ctx, lodge.SetupOptions{}); !errors.As(err, &cfg) {
			t.Fatalf("Setup: %v, want a ConfigError", err)
		}
		if after := h.everything(); after != before {
			t.Fatalf("a refused Setup changed something:\nbefore:\n%s\nafter:\n%s", before, after)
		}
	})

	// chezmoi keeps its repo under XDG_DATA_HOME, and Lodge does not.
	t.Run("a data directory of its own", func(t *testing.T) {
		h := setUp(t)
		var cfg *lodge.ConfigError
		_, err := h.client("XDG_DATA_HOME=/somewhere/else").Status(ctx)
		if !errors.As(err, &cfg) || !strings.Contains(err.Error(), "chezmoi keeps its repo in /somewhere/else/chezmoi") {
			t.Fatalf("Status with XDG_DATA_HOME set: %v, want a ConfigError that names chezmoi's directory", err)
		}
	})

	t.Run("a configuration that chezmoi cannot read", func(t *testing.T) {
		h := setUp(t)
		h.write(config, "not toml [\n")
		if _, err := h.Status(ctx); err == nil || !strings.Contains(err.Error(), "invalid config") {
			t.Fatalf("Status: %v, want chezmoi's own error about the file", err)
		}
	})
}

// TestOtherChezmoiSettingsStayThePersons: Lodge reads a configuration with
// settings it has no opinion on, and leaves the file alone.
func TestOtherChezmoiSettingsStayThePersons(t *testing.T) {
	ctx := t.Context()
	const config = ".config/chezmoi/chezmoi.toml"
	const mine = "[data]\nname = \"Your Name\"\n\n[diff]\npager = \"less\"\n\n[git]\nautoCommit = false\n"
	h := setUp(t)
	h.write(config, mine)
	if _, err := h.Install(ctx, "bat", lodge.InstallOptions{}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if got := h.read(config); got != mine {
		t.Fatalf("Lodge changed the person's chezmoi configuration:\n%s", got)
	}
	h.mustBeClean()
}

// TestASourceTheCallerNamedIsNotCompared: a caller that names the source
// directory gets it, and chezmoi's own default is not held against it.
func TestASourceTheCallerNamedIsNotCompared(t *testing.T) {
	h := newHome(t)
	elsewhere := h.path("setup-repo")
	c := h.clientWith(func(o *lodge.Options) { o.Source = elsewhere })
	if c.Source() != elsewhere || c.Home() != h.dir {
		t.Fatalf("Source = %q, Home = %q, want %q and %q", c.Source(), c.Home(), elsewhere, h.dir)
	}
	if _, err := c.Status(t.Context()); !errors.Is(err, lodge.ErrNoSetup) {
		t.Fatalf("Status: %v, want ErrNoSetup and no complaint about the source directory", err)
	}
}
