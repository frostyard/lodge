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

func offerBashAdditions(cmd *cobra.Command, c *sdk.Client) error {
	ctx := cmd.Context()
	offer, err := c.BashAdditions(ctx)
	if err != nil {
		return failure(err, nil)
	}
	if offer == nil {
		return finish(cmd, c, nil, fmt.Errorf("%w: no Bash additions to offer", sdk.ErrNoChange), nil)
	}
	if clix.DryRun {
		res, err := c.AddBashAdditions(ctx, offer)
		return finish(cmd, c, res, err, func(*sdk.Result) string { return "Would add Bash files and startup lines." })
	}
	in, out := cmd.InOrStdin(), cmd.ErrOrStderr()
	if clix.JSONOutput || clix.Silent || !terminal(in) || !terminal(out) {
		return finish(cmd, c, nil, fmt.Errorf("%w: Bash additions need an interactive terminal", sdk.ErrNoChange), nil)
	}
	if _, err := fmt.Fprintf(out, "Lodge can create Bash files and append these lines to the end of ~/.bashrc:\n%s\nAdd these files and lines? [y/N] ", offer.Text()); err != nil {
		return failure(err, nil)
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return failure(err, nil)
	}
	if answer := strings.ToLower(strings.TrimSpace(line)); err == nil && (answer == "y" || answer == "yes") {
		res, err := c.AddBashAdditions(ctx, offer)
		return finish(cmd, c, res, err, func(*sdk.Result) string {
			return "Added Bash files and startup lines. Open a new Bash shell to load your additions."
		})
	}
	return finish(cmd, c, &sdk.Result{}, nil, func(*sdk.Result) string { return "Left your files unchanged." })
}
