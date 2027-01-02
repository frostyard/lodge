package lodge

import (
	"fmt"

	"github.com/frostyard/clix"
	"github.com/spf13/cobra"

	sdk "github.com/frostyard/lodge/lodge"
)

func newShellCmd() *cobra.Command {
	var keep string
	const flag = "keep-bash-keys"
	cmd := &cobra.Command{
		Use:   "shell",
		Short: "Show or change the Bash key choice of your setup",
		Long: `Show or change Keep Bash keys. The choice takes effect in new Bash sessions.
With it on, Lodge leaves Bash's usual keys alone and does not load fzf completion.
In Bash 5.2 or newer, Ctrl+X h can search history and Ctrl+X f can pick a file.
The keys must be free. Unsetting PROMPT_COMMAND or replacing its array before
Bash's first prompt removes Lodge's shortcuts for that session.`,
		Example: "  lodge shell\n  lodge shell --keep-bash-keys on\n  lodge shell --keep-bash-keys off",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := newClient(cmd)
			if err != nil {
				return failure(err, nil)
			}
			if !cmd.Flags().Changed(flag) {
				on, err := c.KeepBashKeys(cmd.Context())
				if err != nil {
					return failure(err, nil)
				}
				if written, err := clix.OutputJSON(struct {
					KeepBashKeys bool `json:"keep_bash_keys"`
				}{on}); written || err != nil {
					return err
				}
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "Keep Bash keys: %s.\n", onOff(on))
				return err
			}
			on, err := onOrOff(flag, keep)
			if err != nil {
				return failure(err, nil)
			}
			res, err := c.SetKeepBashKeys(cmd.Context(), on)
			return finish(cmd, c, res, err, func(r *sdk.Result) string {
				if r.DryRun {
					return "Keep Bash keys would be " + onOff(on) + "."
				}
				return "Keep Bash keys: " + onOff(on) + ". Open a new Bash to use this choice."
			})
		},
	}
	cmd.Flags().StringVar(&keep, flag, "", `turn Keep Bash keys "on" or "off"`)
	return cmd
}
