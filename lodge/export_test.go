package lodge

import "time"

// SetShellForTest sets the file that Check reads before ~/.bashrc, in
// place of /etc/bash.bashrc ("" for none), and how long it gives a shell.
func (c *Client) SetShellForTest(systemBashrc string, limit time.Duration) {
	c.systemBashrc, c.shellLimit = systemBashrc, limit
}

// LockForTest takes the setup's lock, as a running change does.
func (c *Client) LockForTest() (unlock func(), err error) { return c.lock() }
