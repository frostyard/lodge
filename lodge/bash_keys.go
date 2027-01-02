package lodge

import (
	"context"
	_ "embed"
	"fmt"
)

// BashKeysLines names the combined shell step for the optional shortcuts.
const BashKeysLines = "bash-keys"

// The two Readline steps behind the Atuin shortcut, not advertised keys.
const (
	atuinDispatch = `\C-x\C-_Lh1`
	atuinAccept   = `\C-x\C-_Lh0`
)

//go:embed files/keep-bash-keys.bash
var keepBashKeysLines string

// A non-PTY Check never prints a prompt. Run only Lodge's one-shot, if
// the startup files did not remove it, not the rest of PROMPT_COMMAND.
const finishBashKeys = `if [[ ${__lodge_keys_prompt-} ]]; then
  for __lodge_pc in "${PROMPT_COMMAND[@]}"; do
    if [[ $__lodge_pc == "$__lodge_keys_prompt" ]] && \builtin declare -F __lodge_keys_finish >/dev/null; then
      __lodge_keys_finish
      break
    fi
  done
fi
`

// KeepBashKeys reads the setup's Bash key choice without starting Bash.
func (c *Client) KeepBashKeys(ctx context.Context) (bool, error) {
	if err := c.checkConfig(ctx); err != nil {
		return false, err
	}
	if err := c.requireSetup(); err != nil {
		return false, err
	}
	cat, err := loadCatalog()
	if err != nil {
		return false, err
	}
	choices, err := c.loadChoices(cat)
	return choices.KeepBashKeys, err
}

// SetKeepBashKeys saves and applies the choice for new Bash sessions.
func (c *Client) SetKeepBashKeys(ctx context.Context, on bool) (*Result, error) {
	return c.changeChoices(ctx, func(choices *Choices, _ catalog, res *Result) (string, error) {
		if choices.KeepBashKeys == on {
			return "", fmt.Errorf("%w: your setup has that Bash key choice already", ErrNoChange)
		}
		choices.KeepBashKeys = on
		res.KeepBashKeys = &on
		res.Subject = "Turn Keep Bash keys off"
		if on {
			res.Subject = "Turn Keep Bash keys on"
		}
		return changeShell, nil
	})
}

// observedBashKeys recognizes only Lodge's optional shortcuts, not another
// source's Ctrl+R or a chord that the person set to something else.
func observedBashKeys(state *shellState) []BoundKey {
	var keys []BoundKey
	for _, seq := range []string{`\C-xh`, `\C-xf`} {
		for _, mapName := range []string{"emacs", "vi-insert"} {
			var tool string
			switch state.keys[mapName+" "+seq] {
			case `macro "` + atuinDispatch + atuinAccept + `"`:
				mapArg, mode := "emacs-standard", "emacs"
				if mapName == "vi-insert" {
					mapArg, mode = "vi-insert", "vim-insert"
				}
				if seq == `\C-xh` && state.keys[mapName+" "+atuinDispatch] == `command "__lodge_atuin_history `+mapArg+" "+mode+`"` {
					tool = "atuin"
				}
			case `command "__lodge_fzf_history"`, `command "__lodge_fzf_files"`:
				tool = "fzf"
			}
			if tool == "" {
				continue
			}
			key := KeyName(seq)
			at := -1
			for i, entry := range keys {
				if entry.Key == key && entry.Tool == tool {
					at = i
					break
				}
			}
			if at == -1 {
				keys = append(keys, BoundKey{Key: key, Tool: tool, Keymaps: []string{mapName}})
			} else {
				keys[at].Keymaps = append(keys[at].Keymaps, mapName)
			}
		}
	}
	return keys
}
