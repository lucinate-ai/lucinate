package openclaw

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

// --- FullMessageBackend ---

func (b *Backend) ChatMessageGet(ctx context.Context, sessionKey, sessionID, messageID string) (*backend.ChatMessageResult, error) {
	raw, err := b.client.ChatMessageGet(ctx, sessionKey, sessionID, messageID)
	if err != nil {
		return nil, err
	}
	var result backend.ChatMessageResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("parse chat message: %w", err)
	}
	return &result, nil
}

var _ backend.FullMessageBackend = (*Backend)(nil)
