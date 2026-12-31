package openclaw

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/a3tai/openclaw-go/identity"
	"github.com/a3tai/openclaw-go/protocol"
	"github.com/gorilla/websocket"

	"github.com/lucinate-ai/lucinate/internal/client"
	"github.com/lucinate-ai/lucinate/internal/config"
)

// newRPCTestBackend connects a backend to a fake gateway which answers every
// request after the handshake with reply.
func newRPCTestBackend(t *testing.T, reply func(protocol.Request) ([]byte, error)) (*Backend, <-chan protocol.Request) {
	t.Helper()
	requests := make(chan protocol.Request, 1)
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer conn.Close()

		challenge, _ := protocol.MarshalEvent("connect.challenge", protocol.ConnectChallenge{Nonce: "n", Ts: time.Now().UnixMilli()})
		if err := conn.WriteMessage(websocket.TextMessage, challenge); err != nil {
			t.Errorf("write challenge: %v", err)
			return
		}
		var connect protocol.Request
		if err := conn.ReadJSON(&connect); err != nil {
			t.Errorf("read connect: %v", err)
			return
		}
		hello, _ := protocol.MarshalResponse(connect.ID, protocol.HelloOK{
			Type:     "hello-ok",
			Protocol: protocol.ProtocolVersion,
			Policy:   protocol.HelloPolicy{TickIntervalMs: 15000},
		})
		if err := conn.WriteMessage(websocket.TextMessage, hello); err != nil {
			t.Errorf("write hello: %v", err)
			return
		}

		for {
			var request protocol.Request
			if err := conn.ReadJSON(&request); err != nil {
				return
			}
			requests <- request
			response, err := reply(request)
			if err != nil {
				t.Errorf("build reply: %v", err)
				return
			}
			if err := conn.WriteMessage(websocket.TextMessage, response); err != nil {
				t.Errorf("write reply: %v", err)
				return
			}
		}
	}))
	t.Cleanup(srv.Close)

	store, err := identity.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("identity.NewStore: %v", err)
	}
	if _, err := store.LoadOrGenerate(); err != nil {
		t.Fatalf("LoadOrGenerate: %v", err)
	}
	if err := store.SaveDeviceToken("preset-token"); err != nil {
		t.Fatalf("SaveDeviceToken: %v", err)
	}
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/"
	gatewayClient := client.NewWithIdentityStore(&config.Config{GatewayURL: srv.URL, WSURL: wsURL}, store)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	if err := gatewayClient.Connect(ctx); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { _ = gatewayClient.Close() })
	return New(gatewayClient), requests
}

func TestBackendSessionPermissionMode(t *testing.T) {
	tests := []struct {
		name    string
		session any
		want    string
	}{
		{name: "override set", session: map[string]any{"key": "k", "permissionMode": "guarded"}, want: "guarded"},
		{name: "no override", session: map[string]any{"key": "k"}},
		{name: "no row yet"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, requests := newRPCTestBackend(t, func(r protocol.Request) ([]byte, error) {
				return protocol.MarshalResponse(r.ID, map[string]any{"session": tt.session})
			})
			got, err := b.SessionPermissionMode(context.Background(), "k")
			if err != nil {
				t.Fatalf("SessionPermissionMode: %v", err)
			}
			if got != tt.want {
				t.Errorf("mode = %q, want %q", got, tt.want)
			}
			request := <-requests
			if request.Method != "sessions.describe" {
				t.Errorf("method = %q, want sessions.describe", request.Method)
			}
		})
	}
}

func TestBackendSessionPatchPermissionModeWireShape(t *testing.T) {
	tests := []struct {
		name string
		mode string
		want string
	}{
		{name: "set", mode: "read-only", want: `{"key":"k","permissionMode":"read-only"}`},
		{name: "clear", mode: "", want: `{"key":"k","permissionMode":null}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, requests := newRPCTestBackend(t, func(r protocol.Request) ([]byte, error) {
				return protocol.MarshalResponse(r.ID, map[string]any{"ok": true})
			})
			if err := b.SessionPatchPermissionMode(context.Background(), "k", tt.mode); err != nil {
				t.Fatalf("SessionPatchPermissionMode: %v", err)
			}
			request := <-requests
			if request.Method != string(protocol.MethodSessionsPatch) {
				t.Errorf("method = %q, want %q", request.Method, protocol.MethodSessionsPatch)
			}
			if got := string(request.Params); got != tt.want {
				t.Errorf("params = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestBackendSessionPatchPermissionModeReturnsRefusal(t *testing.T) {
	b, _ := newRPCTestBackend(t, func(r protocol.Request) ([]byte, error) {
		return protocol.MarshalErrorResponse(r.ID, protocol.ErrorPayload{
			Code:    "FORBIDDEN",
			Message: "missing scope: operator.admin",
		})
	})
	err := b.SessionPatchPermissionMode(context.Background(), "k", "full")
	if err == nil {
		t.Fatal("expected the gateway refusal")
	}
	if want := "sessions.patch: FORBIDDEN: missing scope: operator.admin"; !strings.Contains(err.Error(), want) {
		t.Errorf("error = %q, want it to contain %q", err, want)
	}
}
