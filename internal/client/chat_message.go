package client

import (
	"context"
	"encoding/json"
	"fmt"
)

// ChatMessageGet retrieves one whole transcript entry, for messages that
// chat.history capped. The pinned SDK has no typed call for it.
func (c *Client) ChatMessageGet(ctx context.Context, sessionKey, sessionID, messageID string) (json.RawMessage, error) {
	gw, ctx, cancel, err := c.rpc(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	// The gateway rejects unknown and empty params.
	params := map[string]any{
		"sessionKey": sessionKey,
		"messageId":  messageID,
	}
	if sessionID != "" {
		params["sessionId"] = sessionID
	}
	resp, err := gw.Send(ctx, "chat.message.get", params)
	if err != nil {
		return nil, fmt.Errorf("chat message get: %w", err)
	}
	if !resp.OK {
		if resp.Error != nil {
			return nil, fmt.Errorf("chat message get: %s: %s", resp.Error.Code, resp.Error.Message)
		}
		return nil, fmt.Errorf("chat message get: request failed")
	}
	return resp.Payload, nil
}
