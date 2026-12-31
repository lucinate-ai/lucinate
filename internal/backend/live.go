package backend

import "context"

// LiveSessionBackend is implemented by backends whose server reports changes
// made to sessions by anyone, as "session.message" and "sessions.changed"
// events on the Events channel.
type LiveSessionBackend interface {
	// SubscribeSessionEvents asks for those events on the current
	// connection. It must be called again after a reconnect.
	SubscribeSessionEvents(ctx context.Context) error
}
