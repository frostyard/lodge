package lodge

// LockForTest takes the setup's lock, as a running change does.
func (c *Client) LockForTest() (unlock func(), err error) { return c.lock() }
