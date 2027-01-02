package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/a3tai/openclaw-go/protocol"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

// asksLoadedMsg carries the asks the session is still blocked on.
type asksLoadedMsg struct {
	events []protocol.Event
	err    error
}

// loadAsks lists the session's pending asks, or returns nil when this
// connection cannot.
func (m *chatModel) loadAsks() tea.Cmd {
	rb, ok := m.backend.(backend.AskRestoreBackend)
	if !ok || m.transcript {
		return nil
	}
	sessionKey := m.sessionKey
	return func() tea.Msg {
		events, err := rb.PendingAsks(context.Background(), sessionKey)
		return asksLoadedMsg{events: events, err: err}
	}
}

// applyAsks files restored asks as if they had just arrived. One already held
// is left as it is; one that is new has its answer keys held.
func (m *chatModel) applyAsks(msg asksLoadedMsg) tea.Cmd {
	if msg.err != nil {
		m.notifyError(fmt.Sprintf("could not load pending asks: %v", msg.err))
		m.updateViewport()
	}
	shown := m.ask
	var cmds []tea.Cmd
	for _, ev := range msg.events {
		cmds = append(cmds, m.handleEvent(ev))
	}
	if m.ask != nil && m.ask != shown {
		m.holdAsk()
		m.updateViewport()
	}
	return tea.Batch(cmds...)
}

// askForm is the question form of an ask that is answered with text or
// options, or nil when the connection cannot answer.
func (m *chatModel) askForm(ad askEventData) *questionForm {
	b, ok := m.backend.(backend.AskBackend)
	if !ok {
		return nil
	}
	respond := func(ctx context.Context, answers map[string][]string) error {
		return b.RespondAsk(ctx, backend.AskResponse{
			SessionKey: ad.SessionKey,
			RequestID:  ad.RequestID,
			Token:      ad.Token,
			Kind:       ad.Kind,
			Answers:    answers,
		})
	}
	return newQuestionForm(ad.Questions, respond,
		func(ctx context.Context) error { return respond(ctx, nil) })
}
