package rooms

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/lucinate-ai/lucinate/internal/backend/hermes/rpc"
)

// DialBaseURL opens a Client over the Hermes JSON-RPC WebSocket for tests in
// this package. Production code opens rooms through backend.RoomsBackend
// (the Hermes adapter lives in internal/backend/hermes); this package cannot
// import that without a cycle, so the tests carry the same small adapter.
func DialBaseURL(ctx context.Context, baseURL, token string) (*Client, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	}
	u.Path = "/api/ws"
	if token != "" {
		q := u.Query()
		q.Set("token", token)
		u.RawQuery = q.Encode()
	}
	return Dial(ctx, u.String())
}

// Dial opens a Client on a WebSocket URL, for tests in this package.
func Dial(ctx context.Context, wsURL string) (*Client, error) {
	cli, err := rpc.Dial(ctx, wsURL, http.Header{})
	if err != nil {
		return nil, testRoomsError(err)
	}
	return NewClient(testConn{cli}, wsURL), nil
}

type testConn struct{ cli *rpc.Client }

func (c testConn) Call(ctx context.Context, method string, params, out any) error {
	return testRoomsError(c.cli.Call(ctx, method, params, out))
}
func (c testConn) Close() error          { return c.cli.Close() }
func (c testConn) Done() <-chan struct{} { return c.cli.Done() }
func (c testConn) Err() error            { return testRoomsError(c.cli.Err()) }

func testRoomsError(err error) error {
	if err == nil {
		return nil
	}
	var rpcErr *rpc.RPCError
	if errors.As(err, &rpcErr) {
		return &GatewayError{Code: rpcErr.Code, Message: rpcErr.Message}
	}
	var upgrade *rpc.UpgradeError
	if errors.As(err, &upgrade) {
		return errors.Join(ErrUnreachable, err)
	}
	if errors.Is(err, rpc.ErrClosed) {
		return errors.Join(ErrClosed, err)
	}
	return err
}
