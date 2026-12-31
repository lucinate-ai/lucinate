package backend

import "context"

// CommandBackend is implemented by backends that run slash commands of
// their own, built in or registered by plugins. The TUI forwards the
// ones it does not handle itself.
type CommandBackend interface {
	// Commands lists what the backend advertises for a session.
	Commands(ctx context.Context, agentID, sessionKey string) ([]Command, error)

	// RunCommand runs one command line, exactly as the user typed it.
	// idempotencyKey becomes the run id of a reply that arrives as chat
	// events.
	RunCommand(ctx context.Context, sessionKey, line, idempotencyKey string) (*CommandResult, error)
}

// Command is one advertised slash command.
type Command struct {
	// Name is the command token including its leading slash.
	Name string
	// Aliases are further tokens that run the same command.
	Aliases     []string
	Description string
}

// CommandResult says how a command's reply reaches the client. When RunID
// is set the reply arrives as chat events for that run and the other
// fields are empty; otherwise the result is the whole reply.
type CommandResult struct {
	RunID string
	// Notice is a side note shown ahead of the reply.
	Notice string
	// Output is the reply text.
	Output string
	// Prompt is a message to submit as a normal turn.
	Prompt string
	// Prefill is text to put in the composer for the user to edit.
	Prefill string
}
