package lodge

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Run the generated lines in Readline even on CI, where neither picker
// is installed. The stand-ins return a selection as their widgets do.
func TestTerminalRunsKeepBashKeysHistoryAtThePrompt(t *testing.T) {
	script, err := realProgram("script")
	if err != nil {
		t.Fatal("script, of util-linux, is not on PATH")
	}
	const picked = "declare MYVAR=hello; mode=production; (exit 7)"
	for _, tool := range []string{"atuin", "fzf"} {
		for _, mode := range []string{"emacs", "vi"} {
			t.Run(tool+"/"+mode, func(t *testing.T) {
				home := t.TempDir()
				write := func(name, text string, mode os.FileMode) {
					t.Helper()
					if err := os.WriteFile(filepath.Join(home, name), []byte(text), mode); err != nil {
						t.Fatal(err)
					}
				}
				c := &Client{home: home, env: []string{
					"HOME=" + home, "PATH=" + home + ":/usr/bin:/bin", "INPUTRC=/dev/null", "LC_ALL=C.UTF-8",
				}}
				words := "\x18h"
				switch tool {
				case "atuin":
					write(tool, `#!/bin/sh
[ "$1 $2" = 'init bash' ] && [ "$ATUIN_NOBIND" = true ] || exit 1
cat <<'INIT'
__atuin_macro_accept_line=accept-line
__atuin_history() {
  history 1 >/dev/null || return 1
  if [[ ${__atuin_macro_chain_keymap-} ]]; then
    READLINE_LINE='`+picked+`'
    READLINE_POINT=${#READLINE_LINE}
    bind -m "$__atuin_macro_chain_keymap" '"'"$__atuin_macro_chain"'": accept-line'
  else
    eval '`+picked+`'
  fi
}
INIT
`, 0o755)
				case "fzf":
					write(tool, `#!/bin/sh
[ "$1" = --bash ] || exit 1
cat <<'INIT'
__fzf_history_delete() { builtin history -d "$(cat "$1")"; }
__fzf_history__() {
  printf '1\n' > "$HOME/delete"
  __fzf_history_delete "$HOME/delete"
  READLINE_LINE='`+picked+`'
  READLINE_POINT=${#READLINE_LINE}
}
INIT
`, 0o755)
					// fzf inserts the selection; Bash's Enter then runs it.
					words += "\r"
				}
				choices := Choices{Tools: []string{tool}, KeepBashKeys: true}
				write("shell", render(choices, mustCatalog(t))[srcShellFile], 0o644)
				write("rc", `. "$HOME/shell"
set -o `+mode+`
alias history='history 20'
builtin history -s 'echo DELETE_ME'
`, 0o644)
				words += `printf 'picked:%s/%s/%s\n' "${MYVAR-}" "${mode-}" "$?"` + "\nalias history\nbuiltin history\nexit\n"
				out := terminalRun(t, c, script, c.abs("rc"), words)
				for _, want := range []string{"\rpicked:hello/production/7\r\n", "\ralias history='history 20'\r\n", picked + "\r\n"} {
					if !bytes.Contains(out, []byte(want)) {
						t.Errorf("missing %q from the terminal:\n%q", want, out)
					}
				}
				if tool == "fzf" && bytes.Contains(out, []byte("echo DELETE_ME")) {
					t.Errorf("the deleted history entry is still in Bash:\n%q", out)
				}
			})
		}
	}
}
