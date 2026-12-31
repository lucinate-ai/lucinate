package client

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/a3tai/openclaw-go/protocol"
)

// Capabilities the gateway requires, on top of operator.approvals, before
// it sends a connection approval events. The pinned SDK names neither.
const (
	capExecApprovals   = "exec-approvals"
	capPluginApprovals = "plugin-approvals"
)

// EnableApprovals advertises the approval capabilities on every later
// (re)connect. Only a caller with someone to answer should set it: the
// gateway keeps a run waiting on a connection that advertises them.
func (c *Client) EnableApprovals() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.approvals = true
}

func (c *Client) caps() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.approvals {
		return []string{protocol.ClientCapToolEvents, capExecApprovals, capPluginApprovals}
	}
	return []string{protocol.ClientCapToolEvents}
}

// canReviewApprovals is false only when the granted scope set is known and
// includes neither approvals nor admin.
func canReviewApprovals(scopes []string) bool {
	return len(scopes) == 0 ||
		slices.Contains(scopes, string(protocol.ScopeOperatorApprovals)) ||
		slices.Contains(scopes, string(protocol.ScopeOperatorAdmin))
}

// ApprovalList returns the raw pending records of one approval family
// ("exec" or "plugin"), leaving out this client's own ExecRequest calls
// that are still waiting for their ExecResolve.
func (c *Client) ApprovalList(ctx context.Context, family string) ([]json.RawMessage, error) {
	if !canReviewApprovals(c.grantedScopes()) {
		return nil, nil
	}
	payload, err := c.call(ctx, family+".approval.list", struct{}{})
	if err != nil {
		return nil, err
	}
	var records []json.RawMessage
	if err := json.Unmarshal(payload, &records); err != nil {
		return nil, fmt.Errorf("%s.approval.list: %w", family, err)
	}
	return c.withoutOwnExec(records), nil
}

// ApprovalResolve records a decision on a pending approval.
func (c *Client) ApprovalResolve(ctx context.Context, family, id, decision string) error {
	_, err := c.call(ctx, family+".approval.resolve", map[string]string{"id": id, "decision": decision})
	return err
}

// call sends an RPC the pinned SDK has no typed method for.
func (c *Client) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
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
		if resp.Error != nil {
			return nil, fmt.Errorf("%s: %s: %s", method, resp.Error.Code, resp.Error.Message)
		}
		return nil, fmt.Errorf("%s: request failed", method)
	}
	return resp.Payload, nil
}

// IsApprovalGone reports the gateway refusals that mean an approval is no
// longer pending.
func IsApprovalGone(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "unknown or expired approval id") ||
		strings.Contains(msg, "approval already resolved") ||
		strings.Contains(msg, "approval expired or not found")
}

// newExecApprovalID picks the ID of an ExecRequest up front, so the
// request is recognisable in a list fetched before the reply arrives.
func newExecApprovalID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "lucinate-" + hex.EncodeToString(b)
}

func (c *Client) trackOwnExec(id string, pending bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !pending {
		delete(c.ownExec, id)
		return
	}
	if c.ownExec == nil {
		c.ownExec = map[string]bool{}
	}
	c.ownExec[id] = true
}

func (c *Client) withoutOwnExec(records []json.RawMessage) []json.RawMessage {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return slices.DeleteFunc(records, func(raw json.RawMessage) bool {
		var probe struct {
			ID string `json:"id"`
		}
		return json.Unmarshal(raw, &probe) == nil && c.ownExec[probe.ID]
	})
}
