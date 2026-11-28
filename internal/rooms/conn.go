package rooms

import (
	"context"
	"errors"
	"fmt"
)

// Conn is the request/response channel a Client speaks the hosted-room
// protocol over. A backend whose gateway hosts rooms supplies one through
// backend.RoomsBackend; the Hermes backend adapts its JSON-RPC WebSocket.
//
// Implementations report failures with the errors below, so the room logic
// can tell a dropped connection from a refusal without knowing the
// transport.
type Conn interface {
	Call(ctx context.Context, method string, params, out any) error
	Close() error
	// Done is closed when the connection ends, for whatever reason.
	Done() <-chan struct{}
	// Err reports why the connection died, or nil while it is healthy and
	// after a deliberate Close.
	Err() error
}

// ErrClosed is returned by a call on a connection that was closed
// deliberately. It is not a reason to redial.
var ErrClosed = errors.New("rooms: connection closed")

// ErrUnreachable wraps a refusal to open the connection at all (an auth
// rejection, a gateway restarting). The same endpoint can come back, so it
// is worth a retry.
var ErrUnreachable = errors.New("rooms: gateway unreachable")

// GatewayError is an error the gateway answered with. The connection is
// healthy; retrying the same request cannot help.
type GatewayError struct {
	Code    int
	Message string
}

func (e *GatewayError) Error() string {
	return fmt.Sprintf("gateway: %s (code %d)", e.Message, e.Code)
}
