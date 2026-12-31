package backend

import (
	"context"
	"encoding/json"
)

// FullMessageBackend is implemented by backends whose ChatHistory caps long
// messages for transport and can return a single transcript entry whole.
type FullMessageBackend interface {
	// ChatMessageGet fetches one entry. sessionID is the value ChatHistory
	// reported and may be empty. An entry the server cannot return is not
	// an error: the result carries OK=false and the reason.
	ChatMessageGet(ctx context.Context, sessionKey, sessionID, messageID string) (*ChatMessageResult, error)
}

// ChatMessageResult is the answer to ChatMessageGet.
type ChatMessageResult struct {
	OK bool `json:"ok"`
	// Message is the entry in the same shape as a ChatHistory message.
	Message json.RawMessage `json:"message,omitempty"`
	// UnavailableReason is "not_found", "oversized" or "not_visible" when
	// OK is false.
	UnavailableReason string `json:"unavailableReason,omitempty"`
}
