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

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/client"
	"github.com/lucinate-ai/lucinate/internal/config"
)

// newCommandTestBackend connects a backend to a fake gateway that answers
// every request with respond and records what it was asked.
func newCommandTestBackend(t *testing.T, respond func(method string, params json.RawMessage) any) (*Backend, <-chan protocol.Request) {
	t.Helper()
	requests := make(chan protocol.Request, 8)
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer conn.Close()

		challenge, _ := protocol.MarshalEvent("connect.challenge", protocol.ConnectChallenge{Nonce: "n", Ts: time.Now().UnixMilli()})
		_ = conn.WriteMessage(websocket.TextMessage, challenge)
		for connected := false; ; {
			_, message, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var request protocol.Request
			if err := json.Unmarshal(message, &request); err != nil {
				t.Errorf("decode request: %v", err)
				return
			}
			var payload any
			if !connected {
				connected = true
				payload = protocol.HelloOK{Type: "hello-ok", Protocol: protocol.ProtocolVersion, Policy: protocol.HelloPolicy{TickIntervalMs: 15000}}
			} else {
				requests <- request
				payload = respond(request.Method, request.Params)
			}
			data, _ := protocol.MarshalResponse(request.ID, payload)
			_ = conn.WriteMessage(websocket.TextMessage, data)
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

func TestCommandsListsTextAliases(t *testing.T) {
	b, requests := newCommandTestBackend(t, func(string, json.RawMessage) any {
		return map[string]any{"commands": []map[string]any{
			{"name": "think", "textAliases": []string{"/think", "/t"}, "description": "Set thinking", "source": "native"},
			{"name": "policy", "textAliases": []string{"/policy"}, "description": "Approvals", "source": "plugin"},
			{"name": "bare", "description": "No aliases", "source": "native"},
		}}
	})

	got, err := b.Commands(context.Background(), "main", "agent:main:main")
	if err != nil {
		t.Fatalf("Commands: %v", err)
	}
	want := []backend.Command{
		{Name: "/think", Aliases: []string{"/t"}, Description: "Set thinking"},
		{Name: "/policy", Aliases: []string{}, Description: "Approvals"},
		{Name: "/bare", Aliases: []string{}, Description: "No aliases"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("commands = %#v, want %#v", got, want)
	}

	request := <-requests
	if request.Method != "commands.list" {
		t.Fatalf("method = %q", request.Method)
	}
	var params map[string]any
	_ = json.Unmarshal(request.Params, &params)
	if params["agentId"] != "main" || params["scope"] != "text" {
		t.Errorf("params = %v", params)
	}
}

func TestRunCommandSendsLineVerbatim(t *testing.T) {
	b, requests := newCommandTestBackend(t, func(string, json.RawMessage) any {
		return map[string]any{"runId": "run-1", "status": "started"}
	})
	skills := []backend.SkillCatalogEntry{{Name: "review", Description: "Code review"}}

	got, err := b.RunCommand(context.Background(), "agent:main:main", "/Policy s /Some/Dir", "run-1")
	if err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	if got.RunID != "run-1" || got.Output != "" {
		t.Errorf("result = %#v", got)
	}

	request := <-requests
	var params protocol.ChatSendParams
	_ = json.Unmarshal(request.Params, &params)
	if request.Method != "chat.send" || params.Message != "/Policy s /Some/Dir" || params.IdempotencyKey != "run-1" {
		t.Errorf("request = %s %s", request.Method, request.Params)
	}
	if catalog := b.takePendingCatalog("agent:main:main", skills); catalog == "" {
		t.Error("a command must leave the skill catalogue for the first message")
	}
}

func TestRunCommandStopAnsweredInAcknowledgement(t *testing.T) {
	b, _ := newCommandTestBackend(t, func(string, json.RawMessage) any {
		return map[string]any{"ok": true, "aborted": false, "runIds": []string{}}
	})
	got, err := b.RunCommand(context.Background(), "main", "/stop", "run-1")
	if err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	if got.RunID != "" || got.Output == "" {
		t.Errorf("expected an inline reply, got %#v", got)
	}
}
