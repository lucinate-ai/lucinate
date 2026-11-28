package hermes

import (
	"context"
	"errors"
	"net/http"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/backend/hermes/rpc"
	"github.com/lucinate-ai/lucinate/internal/rooms"
)

// OpenRooms implements backend.RoomsBackend: it opens a separate gateway
// connection for the rooms surface, using this connection's base URL and
// current gateway token. The caller owns the client and must Close it.
func (b *Backend) OpenRooms(ctx context.Context) (*rooms.Client, error) {
	wsURL, err := b.wsURL()
	if err != nil {
		return nil, err
	}
	return dialRooms(ctx, wsURL)
}

// DialRooms opens a rooms client for a Hermes base URL and gateway token
// without a Backend. It is for callers that only drive rooms (tests, and
// tools that never open a chat session).
func DialRooms(ctx context.Context, baseURL, token string) (*rooms.Client, error) {
	b := &Backend{opts: Options{BaseURL: baseURL}, token: token}
	return b.OpenRooms(ctx)
}

func dialRooms(ctx context.Context, wsURL string) (*rooms.Client, error) {
	cli, err := rpc.Dial(ctx, wsURL, http.Header{})
	if err != nil {
		return nil, roomsError(err)
	}
	return rooms.NewClient(roomsConn{cli: cli}, wsURL), nil
}

// roomsConn adapts the JSON-RPC client to rooms.Conn, translating its
// errors into the transport-neutral ones the room logic understands.
type roomsConn struct{ cli *rpc.Client }

func (c roomsConn) Call(ctx context.Context, method string, params, out any) error {
	return roomsError(c.cli.Call(ctx, method, params, out))
}

func (c roomsConn) Close() error          { return c.cli.Close() }
func (c roomsConn) Done() <-chan struct{} { return c.cli.Done() }
func (c roomsConn) Err() error            { return roomsError(c.cli.Err()) }

func roomsError(err error) error {
	if err == nil {
		return nil
	}
	var rpcErr *rpc.RPCError
	if errors.As(err, &rpcErr) {
		return &rooms.GatewayError{Code: rpcErr.Code, Message: rpcErr.Message}
	}
	var upgrade *rpc.UpgradeError
	if errors.As(err, &upgrade) {
		return errors.Join(rooms.ErrUnreachable, err)
	}
	if errors.Is(err, rpc.ErrClosed) {
		return errors.Join(rooms.ErrClosed, err)
	}
	return err
}

var _ backend.RoomsBackend = (*Backend)(nil)
