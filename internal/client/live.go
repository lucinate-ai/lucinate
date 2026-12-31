package client

import (
	"context"
	"fmt"
)

// SessionsSubscribe asks the gateway to send this connection session.message
// and sessions.changed events. The subscription ends with the connection.
func (c *Client) SessionsSubscribe(ctx context.Context) error {
	gw, ctx, cancel, err := c.rpc(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if _, err := gw.SessionsSubscribe(ctx); err != nil {
		return fmt.Errorf("sessions subscribe: %w", err)
	}
	return nil
}
