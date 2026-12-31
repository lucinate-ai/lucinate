package openclaw

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/client"
)

// --- QuestionBackend ---

func (b *Backend) QuestionsList(ctx context.Context) ([]backend.QuestionRequest, error) {
	records, err := b.client.QuestionList(ctx)
	if err != nil {
		return nil, err
	}
	requests := make([]backend.QuestionRequest, 0, len(records))
	for _, raw := range records {
		req, err := backend.DecodeQuestionRequest(raw)
		if err != nil {
			slog.Warn("skipping undecodable question", "err", err)
			continue
		}
		requests = append(requests, req)
	}
	return requests, nil
}

func (b *Backend) QuestionAnswer(ctx context.Context, id string, answers map[string][]string) error {
	return questionError(b.client.QuestionResolve(ctx, id, answers))
}

func (b *Backend) QuestionSkip(ctx context.Context, id string) error {
	return questionError(b.client.QuestionCancel(ctx, id))
}

func questionError(err error) error {
	if client.IsQuestionGone(err) {
		return fmt.Errorf("%w: %w", backend.ErrQuestionGone, err)
	}
	return err
}

var _ backend.QuestionBackend = (*Backend)(nil)
