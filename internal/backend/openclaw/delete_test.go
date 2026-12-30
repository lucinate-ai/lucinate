package openclaw

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/a3tai/openclaw-go/identity"
	"github.com/a3tai/openclaw-go/protocol"
	"github.com/gorilla/websocket"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/client"
	"github.com/lucinate-ai/lucinate/internal/config"
)

func newDeleteTestBackend(t *testing.T, gatewayMessage string) (*Backend, <-chan protocol.AgentsDeleteParams) {
	t.Helper()
	paramsCh := make(chan protocol.AgentsDeleteParams, 1)
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer conn.Close()

		challenge := protocol.ConnectChallenge{Nonce: "n", Ts: time.Now().UnixMilli()}
		challengeData, _ := protocol.MarshalEvent("connect.challenge", challenge)
		if err := conn.WriteMessage(websocket.TextMessage, challengeData); err != nil {
			t.Errorf("write challenge: %v", err)
			return
		}

		_, message, err := conn.ReadMessage()
		if err != nil {
			t.Errorf("read connect: %v", err)
			return
		}
		var request protocol.Request
		if err := json.Unmarshal(message, &request); err != nil {
			t.Errorf("decode connect: %v", err)
			return
		}
		hello := protocol.HelloOK{
			Type:     "hello-ok",
			Protocol: protocol.ProtocolVersion,
			Policy:   protocol.HelloPolicy{TickIntervalMs: 15000},
			Auth: &protocol.HelloAuth{
				Role:   string(protocol.RoleOperator),
				Scopes: []string{string(protocol.ScopeOperatorAdmin)},
			},
		}
		helloData, _ := protocol.MarshalResponse(request.ID, hello)
		if err := conn.WriteMessage(websocket.TextMessage, helloData); err != nil {
			t.Errorf("write hello: %v", err)
			return
		}

		_, message, err = conn.ReadMessage()
		if err != nil {
			t.Errorf("read delete: %v", err)
			return
		}
		if err := json.Unmarshal(message, &request); err != nil {
			t.Errorf("decode delete: %v", err)
			return
		}
		if request.Method != string(protocol.MethodAgentsDelete) {
			t.Errorf("method = %q, want %q", request.Method, protocol.MethodAgentsDelete)
			return
		}
		var params protocol.AgentsDeleteParams
		if err := json.Unmarshal(request.Params, &params); err != nil {
			t.Errorf("decode delete params: %v", err)
			return
		}
		paramsCh <- params
		errorData, _ := protocol.MarshalErrorResponse(request.ID, protocol.ErrorPayload{
			Code:    protocol.ErrorCodeUnavailable,
			Message: gatewayMessage,
		})
		if err := conn.WriteMessage(websocket.TextMessage, errorData); err != nil {
			t.Errorf("write delete error: %v", err)
			return
		}
		_, _, _ = conn.ReadMessage()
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
	return New(gatewayClient), paramsCh
}

func TestBackendDeleteAgentClassifiesGatewayErrorsThroughClient(t *testing.T) {
	tests := []struct {
		name        string
		message     string
		wantPending bool
	}{
		{
			name:        "pending cleanup",
			message:     `Agent "arden" was removed from configuration, but deletion cleanup is still pending: session-store cleanup failed; /tmp/arden/sessions.sqlite: purge session entries: locked`,
			wantPending: true,
		},
		{
			name:        "ordinary refusal",
			message:     `Agent "arden" is still running a turn`,
			wantPending: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, paramsCh := newDeleteTestBackend(t, tt.message)
			err := b.DeleteAgent(context.Background(), backend.DeleteAgentParams{AgentID: "arden", DeleteFiles: true})
			if err == nil {
				t.Fatal("expected the gateway refusal")
			}
			if got := errors.Is(err, backend.ErrAgentDeletionCleanupPending); got != tt.wantPending {
				t.Fatalf("pending classification = %v, want %v (error: %v)", got, tt.wantPending, err)
			}
			if !strings.Contains(err.Error(), tt.message) {
				t.Errorf("expected original gateway message to be preserved, got %q", err.Error())
			}

			select {
			case params := <-paramsCh:
				if params.AgentID != "arden" {
					t.Errorf("AgentID = %q, want arden", params.AgentID)
				}
				if params.DeleteFiles == nil || !*params.DeleteFiles {
					t.Errorf("DeleteFiles = %v, want explicit true", params.DeleteFiles)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for the gateway delete request")
			}
		})
	}
}
