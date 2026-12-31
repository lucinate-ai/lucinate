package openclaw

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/a3tai/openclaw-go/identity"
	"github.com/a3tai/openclaw-go/protocol"
	"github.com/gorilla/websocket"

	"github.com/lucinate-ai/lucinate/internal/client"
	"github.com/lucinate-ai/lucinate/internal/config"
)

// newScriptedBackend connects a backend to a fake gateway that answers every
// request after the handshake with reply.
func newScriptedBackend(t *testing.T, reply func(protocol.Request) ([]byte, error)) *Backend {
	t.Helper()
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer conn.Close()
		challenge, _ := protocol.MarshalEvent("connect.challenge", protocol.ConnectChallenge{Nonce: "n", Ts: time.Now().UnixMilli()})
		if err := conn.WriteMessage(websocket.TextMessage, challenge); err != nil {
			return
		}
		connected := false
		for {
			_, message, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var request protocol.Request
			if err := json.Unmarshal(message, &request); err != nil {
				t.Errorf("decode request: %v", err)
				return
			}
			var response []byte
			if !connected {
				connected = true
				response, err = protocol.MarshalResponse(request.ID, protocol.HelloOK{
					Type:     "hello-ok",
					Protocol: protocol.ProtocolVersion,
					Policy:   protocol.HelloPolicy{TickIntervalMs: 15000},
				})
			} else {
				response, err = reply(request)
			}
			if err != nil {
				t.Errorf("encode response: %v", err)
				return
			}
			if err := conn.WriteMessage(websocket.TextMessage, response); err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)

	store, err := identity.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("identity.NewStore: %v", err)
	}
	if err := store.SaveDeviceToken("preset-token"); err != nil {
		t.Fatalf("SaveDeviceToken: %v", err)
	}
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/"
	c := client.NewWithIdentityStore(&config.Config{GatewayURL: srv.URL, WSURL: wsURL}, store)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	if err := c.Connect(ctx); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return New(c)
}

func TestBackendChatMessageGet(t *testing.T) {
	var method string
	var params map[string]any
	b := newScriptedBackend(t, func(r protocol.Request) ([]byte, error) {
		method, params = r.Method, nil
		if err := json.Unmarshal(r.Params, &params); err != nil {
			return nil, err
		}
		switch params["messageId"] {
		case "whole":
			return protocol.MarshalResponse(r.ID, json.RawMessage(`{"ok":true,"message":{"role":"assistant","content":"all of it"}}`))
		case "big":
			return protocol.MarshalResponse(r.ID, json.RawMessage(`{"ok":false,"unavailableReason":"oversized"}`))
		}
		return protocol.MarshalErrorResponse(r.ID, protocol.ErrorPayload{Code: "INVALID_REQUEST", Message: "unknown method"})
	})
	ctx := context.Background()

	got, err := b.ChatMessageGet(ctx, "key", "sid", "whole")
	if err != nil {
		t.Fatalf("ChatMessageGet: %v", err)
	}
	if method != "chat.message.get" {
		t.Errorf("method = %q", method)
	}
	if want := map[string]any{"sessionKey": "key", "sessionId": "sid", "messageId": "whole"}; !reflect.DeepEqual(params, want) {
		t.Errorf("params = %v, want %v", params, want)
	}
	if !got.OK || string(got.Message) != `{"role":"assistant","content":"all of it"}` {
		t.Errorf("result = %+v", got)
	}

	got, err = b.ChatMessageGet(ctx, "key", "", "big")
	if err != nil || got.OK || got.UnavailableReason != "oversized" {
		t.Errorf("unavailable: result = %+v, err = %v", got, err)
	}
	// The gateway rejects an empty sessionId, so it must be left out.
	if _, sent := params["sessionId"]; sent {
		t.Errorf("params = %v, want no sessionId", params)
	}

	if _, err := b.ChatMessageGet(ctx, "key", "sid", "nope"); err == nil || !strings.Contains(err.Error(), "unknown method") {
		t.Errorf("rejected request: err = %v", err)
	}
}
