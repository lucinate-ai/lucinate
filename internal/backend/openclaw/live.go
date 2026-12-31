package openclaw

import (
	"context"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

// SubscribeSessionEvents implements backend.LiveSessionBackend.
func (b *Backend) SubscribeSessionEvents(ctx context.Context) error {
	return b.client.SessionsSubscribe(ctx)
}

var _ backend.LiveSessionBackend = (*Backend)(nil)
