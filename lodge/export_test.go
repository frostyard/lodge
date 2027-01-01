package lodge

import (
	"context"
	"time"
)

// SetShellForTest sets the file that Check reads before ~/.bashrc, in
// place of /etc/bash.bashrc ("" for none), and how long it gives a shell.
func (c *Client) SetShellForTest(systemBashrc string, limit time.Duration) {
	c.systemBashrc, c.shellLimit = systemBashrc, limit
}

// LockForTest takes the setup's lock, as a running change does.
func (c *Client) LockForTest() (unlock func(), err error) { return c.lock() }

// ApplyAsAnotherReleaseForTest applies the setup repo as it is, without
// writing Lodge's files again first: what a release of Lodge did that
// wrote other lines for the same choices.
func (c *Client) ApplyAsAnotherReleaseForTest(ctx context.Context) error {
	return c.apply(ctx, false, &Result{})
}
