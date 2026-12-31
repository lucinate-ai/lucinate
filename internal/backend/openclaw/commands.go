package openclaw

import (
	"context"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

// Commands lists the agent's text commands, including those registered by
// plugins and skills.
func (b *Backend) Commands(ctx context.Context, agentID, sessionKey string) ([]backend.Command, error) {
	result, err := b.client.CommandsList(ctx, agentID)
	if err != nil {
		return nil, err
	}
	out := make([]backend.Command, 0, len(result.Commands))
	for _, entry := range result.Commands {
		names := entry.TextAliases
		if len(names) == 0 {
			if entry.Name == "" {
				continue
			}
			names = []string{"/" + entry.Name}
		}
		out = append(out, backend.Command{
			Name:        names[0],
			Aliases:     names[1:],
			Description: entry.Description,
		})
	}
	return out, nil
}

// RunCommand sends the line as chat text, which is how the gateway runs
// commands. It bypasses ChatSend because the skill catalogue prefixed to
// a session's first message would stop the text being a command.
func (b *Backend) RunCommand(ctx context.Context, sessionKey, line, idempotencyKey string) (*backend.CommandResult, error) {
	result, err := b.client.ChatSend(ctx, sessionKey, line, idempotencyKey)
	if err != nil {
		return nil, err
	}
	// Only a stop command is answered in the acknowledgement itself,
	// which names the runs it aborted instead of starting one.
	if result.RunID == "" {
		return &backend.CommandResult{Output: "Stop requested."}, nil
	}
	return &backend.CommandResult{RunID: result.RunID}, nil
}

var _ backend.CommandBackend = (*Backend)(nil)
