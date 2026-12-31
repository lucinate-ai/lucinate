package client

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/a3tai/openclaw-go/protocol"
)

// SessionPermissionMode returns the session's permission mode override, or ""
// when it has none. sessions.describe is not wrapped by the pinned SDK.
func (c *Client) SessionPermissionMode(ctx context.Context, sessionKey string) (string, error) {
	payload, err := c.sendSessionRPC(ctx, "sessions.describe", map[string]any{"key": sessionKey})
	if err != nil {
		return "", err
	}
	var result struct {
		Session *struct {
			PermissionMode string `json:"permissionMode"`
		} `json:"session"`
	}
	if err := json.Unmarshal(payload, &result); err != nil {
		return "", fmt.Errorf("sessions.describe: %w", err)
	}
	if result.Session == nil {
		return "", nil
	}
	return result.Session.PermissionMode, nil
}

// SessionPatchPermissionMode sets the session's permission mode; "" removes
// the override. protocol.SessionsPatchParams has no field for it, and the
// gateway clears on an explicit null.
func (c *Client) SessionPatchPermissionMode(ctx context.Context, sessionKey, mode string) error {
	params := map[string]any{"key": sessionKey, "permissionMode": nil}
	if mode != "" {
		params["permissionMode"] = mode
	}
	_, err := c.sendSessionRPC(ctx, string(protocol.MethodSessionsPatch), params)
	return adminScopeHint(err)
}

func (c *Client) sendSessionRPC(ctx context.Context, method string, params any) (json.RawMessage, error) {
	gw, ctx, cancel, err := c.rpc(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	resp, err := gw.Send(ctx, method, params)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	if !resp.OK {
		if resp.Error == nil {
			return nil, fmt.Errorf("%s: request refused", method)
		}
		return nil, fmt.Errorf("%s: %s: %s", method, resp.Error.Code, resp.Error.Message)
	}
	return resp.Payload, nil
}
