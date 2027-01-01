package lodge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// ConfigError reports settings in the person's chezmoi configuration that
// Lodge does not work with. Nothing was changed when it is returned.
type ConfigError struct {
	// Problems says what does not fit, one sentence each.
	Problems []string
}

func (e *ConfigError) Error() string {
	return "your chezmoi configuration does not fit Lodge: " + strings.Join(e.Problems, "; ")
}

// checkConfig reads the configuration that a plain `chezmoi` command uses on
// this computer, and returns a *ConfigError for a setting that would make
// that command and Lodge disagree, or that makes chezmoi commit or push by
// itself (ADR-0008). Lodge changes no setting of the person's.
//
// Lodge leaves every other setting alone, so the person's template data,
// editor and diff tool keep working.
func (c *Client) checkConfig(ctx context.Context) error {
	if err := c.requirePrograms(); err != nil {
		return err
	}
	// No --source and no --destination: this asks what chezmoi itself
	// would use.
	out, err := c.run(ctx, c.home, nil, c.chezmoi, "--no-tty", "--no-pager", "--color=false", "dump-config", "--format=json")
	if err != nil {
		// A file in place of ~/.config can prevent even dump-config
		// from running. Report the blocking path as preflight would.
		_, pathErr := c.checkTarget(targetPath{path: c.abs(".config"), dir: true})
		var blocked *PathTypeError
		if errors.As(pathErr, &blocked) {
			return blocked
		}
		return err
	}
	var cfg struct {
		SourceDir string `json:"sourceDir"`
		DestDir   string `json:"destDir"`
		Mode      string `json:"mode"`
		Git       struct {
			AutoAdd    bool `json:"autoadd"`
			AutoCommit bool `json:"autocommit"`
			AutoPush   bool `json:"autopush"`
		} `json:"git"`
	}
	if err := json.Unmarshal([]byte(out), &cfg); err != nil {
		return fmt.Errorf("read chezmoi's configuration: %w", err)
	}
	var problems []string
	if !c.sourceGiven && !samePath(cfg.SourceDir, c.source) {
		problems = append(problems, fmt.Sprintf("chezmoi keeps its repo in %s, and Lodge works in %s", cfg.SourceDir, c.source))
	}
	if !samePath(cfg.DestDir, c.home) {
		problems = append(problems, fmt.Sprintf("chezmoi writes to %s, and Lodge writes to %s", cfg.DestDir, c.home))
	}
	if cfg.Mode != "file" {
		problems = append(problems, fmt.Sprintf("mode is %q, and Lodge needs %q", cfg.Mode, "file"))
	}
	for _, setting := range []struct {
		on   bool
		name string
	}{
		{cfg.Git.AutoAdd, "git.autoAdd"},
		{cfg.Git.AutoCommit, "git.autoCommit"},
		{cfg.Git.AutoPush, "git.autoPush"},
	} {
		if setting.on {
			problems = append(problems, setting.name+" is on, and Lodge makes its own commits and does not push")
		}
	}
	if len(problems) > 0 {
		return &ConfigError{Problems: problems}
	}
	return nil
}

// samePath reports whether a and b name the same directory, also when one
// of them goes through a symbolic link.
func samePath(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}
