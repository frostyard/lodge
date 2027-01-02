package lodge

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const starterBashDir = ".config/lodge-user/bash"

type starterBashFile struct {
	name, text string
}

// This is the order in which Bash loads the files.
var starterBash = []starterBashFile{
	{"env.bash", `# Set your environment variables and put your own programs on PATH here.
# This file syncs with your setup. Do not put secrets here.
# export PATH="$HOME/.local/bin:$PATH"
`},
	{"functions.bash", `# Define your own Bash functions here.
# This file syncs with your setup. Do not put secrets here.
# mkcd() { mkdir -p -- "$1" && cd -- "$1"; }
`},
	{"aliases.bash", `# Define your own Bash aliases here.
# This file syncs with your setup. Do not put secrets here.
# alias ll='ls -l'
`},
}

func (f starterBashFile) rel() string { return starterBashDir + "/" + f.name }

func (f starterBashFile) sourcePath() string { return "dot_" + strings.TrimPrefix(f.rel(), ".") }

func (f starterBashFile) loader() string {
	path := `"$HOME/` + f.rel() + `"`
	return fmt.Sprintf("  if [ -f %[1]s ] && [ -r %[1]s ]; then . %[1]s; fi\n", path)
}

// starterBashPlan gives setup only unused paths. In particular it does not
// add a loader for a file the person may already source in their startup.
func (c *Client) starterBashPlan() ([]starterBashFile, error) {
	var parent string
	for part := range strings.SplitSeq(starterBashDir, "/") {
		parent = filepath.Join(parent, part)
		info, err := os.Lstat(filepath.Join(c.home, parent))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return starterBash, nil
		case err != nil:
			return nil, err
		case !info.IsDir():
			return nil, nil
		}
	}
	var files []starterBashFile
	for _, file := range starterBash {
		_, err := os.Lstat(c.abs(file.rel()))
		if errors.Is(err, fs.ErrNotExist) {
			files = append(files, file)
		} else if err != nil {
			return nil, err
		}
	}
	return files, nil
}

// seedStarterBash writes only to the staged source. The ordinary personal
// file apply, save, sync and remove paths handle the files from then on.
func (c *Client) seedStarterBash(files []starterBashFile) error {
	for _, f := range files {
		path := filepath.Join(c.source, filepath.FromSlash(f.sourcePath()))
		if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(f.text), 0o666); err != nil {
			return err
		}
	}
	return nil
}
