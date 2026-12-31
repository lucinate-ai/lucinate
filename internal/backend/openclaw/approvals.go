package openclaw

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/client"
)

// --- ApprovalBackend ---

func (b *Backend) EnableApprovals() { b.client.EnableApprovals() }

func (b *Backend) ApprovalsList(ctx context.Context, kind backend.ApprovalKind) ([]backend.Approval, error) {
	records, err := b.client.ApprovalList(ctx, string(kind))
	if err != nil {
		return nil, err
	}
	approvals := make([]backend.Approval, 0, len(records))
	for _, raw := range records {
		a, err := backend.DecodeApproval(kind, raw)
		if err != nil {
			slog.Warn("skipping undecodable approval", "err", err)
			continue
		}
		approvals = append(approvals, a)
	}
	return approvals, nil
}

func (b *Backend) ApprovalResolve(ctx context.Context, kind backend.ApprovalKind, id, decision string) error {
	err := b.client.ApprovalResolve(ctx, string(kind), id, decision)
	if client.IsApprovalGone(err) {
		return fmt.Errorf("%w: %w", backend.ErrApprovalGone, err)
	}
	return err
}

var _ backend.ApprovalBackend = (*Backend)(nil)
