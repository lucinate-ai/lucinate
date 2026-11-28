package tui

import (
	"context"

	"github.com/lucinate-ai/lucinate/internal/backend/hermes"
	"github.com/lucinate-ai/lucinate/internal/config"
	"github.com/lucinate-ai/lucinate/internal/rooms"
)

// roomsTestDial is how tests open a rooms connection: the Hermes dialer
// pointed at an in-process gateway. A test may swap it to count dials or to
// refuse some, and must restore it with t.Cleanup.
var roomsTestDial = hermes.DialRooms

// testRoomsOpener stands in for backend.RoomsBackend.OpenRooms: it dials the
// connection's URL with its stored token, as the Hermes backend does.
func testRoomsOpener(conn *config.Connection) roomsOpener {
	if conn == nil {
		return nil
	}
	return func(ctx context.Context) (*rooms.Client, error) {
		return roomsTestDial(ctx, conn.URL, config.GetAPIKey(conn.ID))
	}
}
