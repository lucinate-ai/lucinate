package hermes

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lucinate-ai/lucinate/internal/backend/hermes/hermestest"
	"github.com/lucinate-ai/lucinate/internal/backend/hermes/rpc"
	"github.com/lucinate-ai/lucinate/internal/rooms"
)

// OpenRooms dials the rooms surface from the backend's own base URL and
// current token, so the TUI and CLI never handle either.
func TestBackend_OpenRoomsUsesTheConnectionsURLAndToken(t *testing.T) {
	s := hermestest.New(t, hermestest.DefaultOptions())
	b, err := New(Options{ConnectionID: "c1", BaseURL: s.URL(), APIKey: "tok-1"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	c, err := b.OpenRooms(context.Background())
	if err != nil {
		t.Fatalf("OpenRooms: %v", err)
	}
	defer c.Close()
	if !strings.Contains(c.WSURL(), "/api/ws") || !strings.Contains(c.WSURL(), "token=tok-1") {
		t.Errorf("endpoint = %q, want the backend's /api/ws URL with its token", c.WSURL())
	}
	if _, err := c.List(context.Background(), false); err != nil {
		t.Fatalf("List over the opened connection: %v", err)
	}
}

func TestDialRooms_RejectsBadEndpoints(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := DialRooms(ctx, "://not-a-url", "tok"); err == nil {
		t.Error("an unparseable base URL must fail")
	}
	if _, err := DialRooms(ctx, "http://127.0.0.1:1", ""); err == nil {
		t.Error("dialing a dead port must fail")
	}
}

// A refused upgrade is reported as rooms.ErrUnreachable, which the room
// logic retries; the transport's own error stays in the chain.
func TestDialRooms_RefusedUpgradeIsUnreachable(t *testing.T) {
	s := hermestest.New(t, hermestest.DefaultOptions())
	s.SetUpgradeStatus(403)
	_, err := DialRooms(context.Background(), s.URL(), "bad")
	if !errors.Is(err, rooms.ErrUnreachable) {
		t.Fatalf("err = %v, want rooms.ErrUnreachable", err)
	}
	if !rooms.IsDisconnect(err) {
		t.Error("a refused upgrade must read as retryable")
	}
}

func TestRoomsError_MapsTransportErrors(t *testing.T) {
	var gw *rooms.GatewayError
	if err := roomsError(&rpc.RPCError{Code: 4110, Message: "taken"}); !errors.As(err, &gw) || gw.Code != 4110 {
		t.Errorf("RPC error = %v, want a rooms.GatewayError with its code", err)
	}
	if err := roomsError(rpc.ErrClosed); !errors.Is(err, rooms.ErrClosed) || rooms.IsDisconnect(err) {
		t.Errorf("closed = %v, want rooms.ErrClosed and no redial", err)
	}
	if roomsError(nil) != nil {
		t.Error("nil must stay nil")
	}
}
