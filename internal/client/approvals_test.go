package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/a3tai/openclaw-go/protocol"
	"github.com/gorilla/websocket"

	"github.com/lucinate-ai/lucinate/internal/config"
)

// approvalGateway is a fake gateway that records the caps of each connect
// and every later request, and answers them with reply.
type approvalGateway struct {
	mu       sync.Mutex
	caps     [][]string
	requests []protocol.Request
	reply    func(req protocol.Request) (payload any, errMsg string)
}

func (g *approvalGateway) connect(t *testing.T, enable bool) *Client {
	t.Helper()
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		challenge, _ := protocol.MarshalEvent("connect.challenge", protocol.ConnectChallenge{Nonce: "n", Ts: time.Now().UnixMilli()})
		_ = conn.WriteMessage(websocket.TextMessage, challenge)
		for first := true; ; first = false {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var req protocol.Request
			if json.Unmarshal(msg, &req) != nil {
				return
			}
			var data []byte
			if first {
				var params protocol.ConnectParams
				_ = json.Unmarshal(req.Params, &params)
				g.mu.Lock()
				g.caps = append(g.caps, params.Caps)
				g.mu.Unlock()
				data, _ = protocol.MarshalResponse(req.ID, protocol.HelloOK{
					Type:     "hello-ok",
					Protocol: protocol.ProtocolVersion,
					Policy:   protocol.HelloPolicy{TickIntervalMs: 15000},
				})
			} else {
				g.mu.Lock()
				g.requests = append(g.requests, req)
				g.mu.Unlock()
				payload, errMsg := g.reply(req)
				if errMsg != "" {
					data, _ = protocol.MarshalErrorResponse(req.ID, protocol.ErrorPayload{Code: "INVALID_REQUEST", Message: errMsg})
				} else {
					data, _ = protocol.MarshalResponse(req.ID, payload)
				}
			}
			_ = conn.WriteMessage(websocket.TextMessage, data)
		}
	}))
	t.Cleanup(srv.Close)

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/"
	c := NewWithIdentityStore(&config.Config{GatewayURL: srv.URL, WSURL: wsURL}, newRealStoreInTempDir(t, "tok"))
	if enable {
		c.EnableApprovals()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestApprovalCapsAreOptIn(t *testing.T) {
	g := &approvalGateway{}
	g.connect(t, false)
	g.connect(t, true)

	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.caps) != 2 {
		t.Fatalf("connects = %v", g.caps)
	}
	if !slices.Equal(g.caps[0], []string{"tool-events"}) {
		t.Errorf("default caps = %v", g.caps[0])
	}
	if !slices.Equal(g.caps[1], []string{"tool-events", "exec-approvals", "plugin-approvals"}) {
		t.Errorf("enabled caps = %v", g.caps[1])
	}
}

func TestApprovalListAndResolve(t *testing.T) {
	g := &approvalGateway{reply: func(req protocol.Request) (any, string) {
		if req.Method == "plugin.approval.list" {
			return []map[string]any{{"id": "plugin:1"}}, ""
		}
		if strings.Contains(string(req.Params), "gone") {
			return nil, "unknown or expired approval id"
		}
		return map[string]any{"ok": true}, ""
	}}
	c := g.connect(t, true)
	ctx := context.Background()

	records, err := c.ApprovalList(ctx, "plugin")
	if err != nil || len(records) != 1 {
		t.Fatalf("list = %s, %v", records, err)
	}
	if err := c.ApprovalResolve(ctx, "plugin", "plugin:1", "deny"); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	err = c.ApprovalResolve(ctx, "exec", "gone", "allow-once")
	if !IsApprovalGone(err) {
		t.Fatalf("IsApprovalGone(%v) = false", err)
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	got := g.requests[1]
	var params map[string]string
	_ = json.Unmarshal(got.Params, &params)
	if got.Method != "plugin.approval.resolve" || params["id"] != "plugin:1" || params["decision"] != "deny" {
		t.Errorf("resolve request = %s %s", got.Method, got.Params)
	}
	if g.requests[2].Method != "exec.approval.resolve" {
		t.Errorf("method = %s", g.requests[2].Method)
	}
}

// The list must not offer this client the `!!` request it is about to
// approve itself.
func TestApprovalList_LeavesOutOwnExecInFlight(t *testing.T) {
	var ownID string
	g := &approvalGateway{}
	g.reply = func(req protocol.Request) (any, string) {
		switch req.Method {
		case "exec.approval.request":
			var p protocol.ExecApprovalRequestParams
			_ = json.Unmarshal(req.Params, &p)
			ownID = p.ID
			return map[string]any{"id": p.ID, "status": "accepted"}, ""
		case "exec.approval.list":
			return []map[string]any{{"id": ownID}, {"id": "agent-1"}}, ""
		}
		return map[string]any{"ok": true}, ""
	}
	c := g.connect(t, true)
	ctx := context.Background()

	if _, err := c.ExecRequest(ctx, "ls", "main"); err != nil {
		t.Fatal(err)
	}
	if ownID == "" {
		t.Fatal("request carried no id")
	}
	records, err := c.ApprovalList(ctx, "exec")
	if err != nil || len(records) != 1 || !strings.Contains(string(records[0]), "agent-1") {
		t.Fatalf("list in flight = %s, %v", records, err)
	}

	if _, err := c.ExecResolve(ctx, ownID, "allow-once"); err != nil {
		t.Fatal(err)
	}
	if records, err = c.ApprovalList(ctx, "exec"); err != nil || len(records) != 2 {
		t.Fatalf("list after resolve = %s, %v", records, err)
	}
}

func TestCanReviewApprovals(t *testing.T) {
	for _, tc := range []struct {
		scopes []string
		want   bool
	}{
		{nil, true},
		{[]string{"operator.read", "operator.approvals"}, true},
		{[]string{"operator.admin"}, true},
		{[]string{"operator.read", "operator.write"}, false},
	} {
		if got := canReviewApprovals(tc.scopes); got != tc.want {
			t.Errorf("canReviewApprovals(%v) = %v", tc.scopes, got)
		}
	}
}

func TestIsApprovalGone_OtherErrors(t *testing.T) {
	for _, err := range []error{nil, ErrNotConnected, errors.New("missing scope: operator.approvals")} {
		if IsApprovalGone(err) {
			t.Errorf("IsApprovalGone(%v) = true", err)
		}
	}
}
