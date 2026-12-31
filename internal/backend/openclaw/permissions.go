package openclaw

import (
	"context"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

var _ backend.PermissionModeBackend = (*Backend)(nil)

func (b *Backend) SessionPermissionMode(ctx context.Context, sessionKey string) (string, error) {
	return b.client.SessionPermissionMode(ctx, sessionKey)
}

func (b *Backend) SessionPatchPermissionMode(ctx context.Context, sessionKey, mode string) error {
	return b.client.SessionPatchPermissionMode(ctx, sessionKey, mode)
}
