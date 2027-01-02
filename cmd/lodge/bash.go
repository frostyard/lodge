package lodge

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/frostyard/clix"
	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"

	sdk "github.com/frostyard/lodge/lodge"
)

func terminal(stream any) bool {
	f, ok := stream.(*os.File)
	if !ok {
		return false
	}
	_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	return err == nil
}

func offerBashAdditions(cmd *cobra.Command, c *sdk.Client, reconsider bool) error {
	in, out := cmd.InOrStdin(), cmd.ErrOrStderr()
	if clix.DryRun || clix.JSONOutput || clix.Silent || !terminal(in) || !terminal(out) {
		return nil
	}
	state, err := c.BashAdditions()
	offer := state.Offer
	if err != nil || offer == nil || (offer.Declined && !reconsider) {
		return err
	}
	if _, err := fmt.Fprintf(out, "Lodge can append these lines to the end of ~/.bashrc:\n%s\nAdd these lines? [y/N] ", offer.Text()); err != nil {
		return err
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		if _, err := c.AnswerBashAdditions(offer, true); err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, "Added to ~/.bashrc. Open a new Bash shell to load your additions.")
		return err
	case "", "n", "no":
		if _, err := c.AnswerBashAdditions(offer, false); err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, "Left ~/.bashrc unchanged. To see the lines again, run lodge apply --bash-additions.")
		return err
	default:
		_, err = fmt.Fprintln(out, "Left ~/.bashrc unchanged. Answer yes or no next time.")
		return err
	}
}
