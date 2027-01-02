package hermes

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/a3tai/openclaw-go/protocol"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

// askDataOf decodes an ask event's data.
func askDataOf(t *testing.T, ev protocol.Event) (data struct {
	SessionKey string             `json:"sessionKey"`
	RequestID  string             `json:"requestId"`
	Token      string             `json:"token"`
	Kind       string             `json:"kind"`
	Choices    []string           `json:"choices"`
	Questions  []backend.Question `json:"questions"`
}) {
	t.Helper()
	var ae protocol.AgentEvent
	if err := json.Unmarshal(ev.Payload, &ae); err != nil || ae.Stream != "ask" {
		t.Fatalf("not an ask event: %s", ev.Payload)
	}
	raw, _ := json.Marshal(ae.Data)
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("decode ask data: %v", err)
	}
	return data
}

// askResult waits for the response to request id and decodes its result.
func askResult(t *testing.T, g *fakeGateway, id any) map[string]any {
	t.Helper()
	res := g.waitResponse(id)
	var out map[string]any
	if err := json.Unmarshal(res.Result, &out); err != nil {
		t.Fatalf("decode response %s: %v", res.Result, err)
	}
	return out
}

func answerAskOf(b *Backend, id, token string, answers map[string][]string) error {
	return b.RespondAsk(context.Background(), backend.AskResponse{RequestID: id, Token: token, Answers: answers})
}

func TestHermesClarify_EveryQuestionAnswered(t *testing.T) {
	g := newFakeGateway(t, "tok")
	b := newTestBackend(t, g, "tok")
	connectBackend(t, b)
	params := map[string]any{
		"session_id": "live1",
		"questions": []map[string]any{
			{"qid": "q0", "question": "Which file?", "choices": []string{"a.go", "b.go"}},
			{"qid": "q1", "question": "Which envs?", "choices": []string{"dev", "prod"}, "multi_select": true},
			{"qid": "q2", "question": "Anything else?"},
			{"qid": "q3", "question": "Already locked"},
		},
		"answers": map[string]any{"q3": "done"},
	}

	g.request("srq-1", "clarify", params)
	data := askDataOf(t, nextAskEvent(t, b))
	if len(data.Questions) != 3 {
		t.Fatalf("questions = %+v, want the locked one left out", data.Questions)
	}
	if q := data.Questions[1]; !q.MultiSelect || !q.Custom || len(q.Options) != 2 {
		t.Fatalf("multi-select question = %+v", q)
	}
	if q := data.Questions[2]; q.Custom || q.MultiSelect || len(q.Options) != 0 {
		t.Fatalf("free-text question = %+v", q)
	}
	if err := answerAskOf(b, data.RequestID, data.Token, map[string][]string{
		"q0": {"b.go"}, "q1": {"dev", "prod"}, "q2": {"no"},
	}); err != nil {
		t.Fatalf("RespondAsk: %v", err)
	}
	out := askResult(t, g, "srq-1")
	answers, _ := out["answers"].(map[string]any)
	if out["outcome"] != "submitted" || len(answers) != 3 || answers["q0"] != "b.go" ||
		answers["q1"] != `["dev","prod"]` || answers["q2"] != "no" {
		t.Fatalf("response = %+v", out)
	}

	g.request("srq-2", "clarify", params)
	data = askDataOf(t, nextAskEvent(t, b))
	if err := answerAskOf(b, data.RequestID, data.Token, nil); err != nil {
		t.Fatalf("skip: %v", err)
	}
	out = askResult(t, g, "srq-2")
	answers, _ = out["answers"].(map[string]any)
	if out["outcome"] != "cancelled" || len(answers) != 3 || answers["q0"] != nil {
		t.Fatalf("skip response = %+v", out)
	}
}

func TestHermesSudoAndSecret_MaskedQuestionAndValue(t *testing.T) {
	g := newFakeGateway(t, "tok")
	b := newTestBackend(t, g, "tok")
	connectBackend(t, b)

	for _, tc := range []struct {
		id, method, note string
		params           map[string]any
		answers          map[string][]string
		want             string
	}{
		{"srq-1", "sudo", "Command: sudo true", map[string]any{"command": "sudo true"}, map[string][]string{"value": {" pw "}}, " pw "},
		{"srq-2", "secret", "Hermes stores the value as API_KEY.", map[string]any{"env_var": "API_KEY", "prompt": "Key?"}, map[string][]string{"value": {"k"}}, "k"},
		{"srq-3", "sudo", "", map[string]any{}, nil, ""},
	} {
		tc.params["session_id"] = "live1"
		g.request(tc.id, tc.method, tc.params)
		data := askDataOf(t, nextAskEvent(t, b))
		if data.Kind != tc.method || len(data.Questions) != 1 || !data.Questions[0].Secret || data.Questions[0].Note != tc.note {
			t.Fatalf("%s ask = %+v", tc.id, data)
		}
		g.assertNoResponse(t, tc.id, 50*time.Millisecond)
		if err := answerAskOf(b, data.RequestID, data.Token, tc.answers); err != nil {
			t.Fatalf("RespondAsk: %v", err)
		}
		if out := askResult(t, g, tc.id); out["value"] != tc.want {
			t.Fatalf("%s value = %q", tc.id, out["value"])
		}
	}
}

func TestHermesAsk_CancelByRequestID(t *testing.T) {
	g := newFakeGateway(t, "tok")
	b := newTestBackend(t, g, "tok")
	connectBackend(t, b)

	g.request("srq-1", "sudo", map[string]any{"session_id": "live1"})
	data := askDataOf(t, nextAskEvent(t, b))
	g.push(map[string]any{"type": "request.cancel", "session_id": "live1",
		"payload": map[string]any{"id": "srq-1", "method": "sudo", "reason": "timeout"}})
	cancel := askDataOf(t, nextAskEvent(t, b))
	if cancel.Kind != "cancel" || cancel.RequestID != data.RequestID {
		t.Fatalf("cancel = %+v, raised %+v", cancel, data)
	}
	if err := answerAskOf(b, data.RequestID, data.Token, map[string][]string{"value": {"pw"}}); !errors.Is(err, backend.ErrQuestionGone) {
		t.Fatalf("late answer = %v", err)
	}
	g.assertNoResponse(t, "srq-1", 50*time.Millisecond)
}

func TestHermesAsk_FailedSendStaysPending(t *testing.T) {
	g := newFakeGateway(t, "tok")
	b := newTestBackend(t, g, "tok")
	connectBackend(t, b)

	g.request("srq-1", "sudo", map[string]any{"session_id": "live1"})
	data := askDataOf(t, nextAskEvent(t, b))
	b.mu.Lock()
	cli := b.cli
	b.cli = nil
	b.mu.Unlock()
	answers := map[string][]string{"value": {"pw"}}
	if err := answerAskOf(b, data.RequestID, data.Token, answers); err == nil {
		t.Fatal("send without a connection succeeded")
	}
	b.mu.Lock()
	b.cli = cli
	b.mu.Unlock()
	if err := answerAskOf(b, data.RequestID, data.Token, answers); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if out := askResult(t, g, "srq-1"); out["value"] != "pw" {
		t.Fatalf("response = %+v", out)
	}
}

// A session opened by its stored id runs under another live handle; its asks
// must carry the key the TUI knows.
func TestHermesAsk_RestoredOnResume(t *testing.T) {
	g := newFakeGateway(t, "tok")
	g.on("session.resume", func(id uint64, _ json.RawMessage) {
		g.respond(id, map[string]any{
			"session_id": "live9", "stored_session_id": "stored9",
			"open_requests": []map[string]any{
				{"id": "srq-c", "method": "clarify", "params": map[string]any{
					"session_id": "live9", "questions": []map[string]any{{"qid": "q0", "question": "Which?"}}}},
				{"id": "srq-a", "method": "approval", "params": map[string]any{
					"session_id": "live9", "request_id": "ap1", "command": "ls", "choices": []string{"once", "deny"}}},
			},
		})
	})
	g.on("approval.pending", func(id uint64, _ json.RawMessage) {
		g.respond(id, map[string]any{"approvals": []map[string]any{
			{"request_id": "ap1", "command": "ls"},
			{"request_id": "ap2", "command": "rm x", "allow_permanent": false},
		}})
	})
	resolved := 1
	g.on("approval.respond", func(id uint64, _ json.RawMessage) {
		g.respond(id, map[string]any{"resolved": resolved})
	})
	b := newTestBackend(t, g, "tok")
	connectBackend(t, b)
	ctx := context.Background()
	if _, err := b.resolve(ctx, "stored9"); err != nil {
		t.Fatalf("resolve: %v", err)
	}

	pending := func() map[string]string {
		t.Helper()
		events, err := b.PendingAsks(ctx, "stored9")
		if err != nil {
			t.Fatalf("PendingAsks: %v", err)
		}
		out := map[string]string{}
		for _, ev := range events {
			d := askDataOf(t, ev)
			if d.SessionKey != "stored9" {
				t.Fatalf("session key = %q", d.SessionKey)
			}
			out[d.RequestID] = d.Token
		}
		if len(out) != len(events) {
			t.Fatalf("an ask is listed twice: %d events, %v", len(events), out)
		}
		return out
	}
	got := pending()
	if len(got) != 3 || got["rpc-srq-c"] != `"srq-c"` || got["ap1"] != `"srq-a"` || got["ap2"] != "" {
		t.Fatalf("pending = %v", got)
	}

	// The queue-only approval is answered by RPC with the offered choices.
	err := b.RespondAsk(ctx, backend.AskResponse{RequestID: "ap2", Kind: "approval", Choice: "session"})
	if err != nil {
		t.Fatalf("RespondAsk: %v", err)
	}
	var p map[string]any
	_ = json.Unmarshal(g.waitCall("approval.respond").Params, &p)
	if p["session_id"] != "live9" || p["request_id"] != "ap2" || p["choice"] != "session" {
		t.Fatalf("approval.respond params = %v", p)
	}
	// A list answered before the server settled it does not revive it.
	if got := pending(); len(got) != 2 {
		t.Fatalf("pending after answering = %v", got)
	}

	resolved = 0
	b.mu.Lock()
	delete(b.answeredAsks, "ap2")
	b.mu.Unlock()
	pending()
	err = b.RespondAsk(ctx, backend.AskResponse{RequestID: "ap2", Kind: "approval", Choice: "once"})
	if !errors.Is(err, backend.ErrQuestionGone) {
		t.Fatalf("resolved 0 = %v", err)
	}
}

// After a reconnect, what the resume snapshot no longer lists is withdrawn
// and what it still lists stays answerable.
func TestHermesAsk_ReconnectReconciles(t *testing.T) {
	g := newFakeGateway(t, "tok")
	onCreateSession(g)
	b := newTestBackend(t, g, "tok")
	connectBackend(t, b)
	ctx := context.Background()
	key, err := b.CreateSession(ctx, syntheticAgentID, "")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	for _, id := range []string{"srq-kept", "srq-gone"} {
		g.request(id, "sudo", map[string]any{"session_id": key})
		nextAskEvent(t, b)
	}
	g.on("session.resume", func(id uint64, _ json.RawMessage) {
		g.respond(id, map[string]any{"session_id": "live2", "open_requests": []map[string]any{
			{"id": "srq-kept", "method": "sudo", "params": map[string]any{"session_id": "live2"}},
		}})
	})

	b.mu.Lock()
	cli := b.cli
	b.mu.Unlock()
	b.resumeActive(ctx, cli)

	gone := askDataOf(t, nextAskEvent(t, b))
	if gone.Kind != "cancel" || gone.RequestID != "rpc-srq-gone" || gone.SessionKey != key {
		t.Fatalf("withdrawn = %+v", gone)
	}
	events, err := b.PendingAsks(ctx, key)
	if len(events) != 1 {
		t.Fatalf("pending = %d (%v)", len(events), err)
	}
	if d := askDataOf(t, events[0]); d.RequestID != "rpc-srq-kept" || d.SessionKey != key {
		t.Fatalf("pending = %+v", d)
	}
}

// A session owner behind the dashboard sends prompts as events, lists them on
// resume and takes the answer by RPC.
func TestHermesOwnerPrompts_AnswerRestoreAndSettle(t *testing.T) {
	g := newFakeGateway(t, "tok")
	onCreateSession(g)
	status := "resolved"
	for _, method := range []string{"clarify.respond", "approval.respond"} {
		g.on(method, func(id uint64, _ json.RawMessage) {
			g.respond(id, map[string]any{"status": status})
		})
	}
	b := newTestBackend(t, g, "tok")
	connectBackend(t, b)
	ctx := context.Background()
	key, err := b.CreateSession(ctx, syntheticAgentID, "")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	g.push(map[string]any{"type": "clarify.request", "session_id": key, "payload": map[string]any{
		"prompt_id": "c1", "execution_generation": 3, "question": "Which?", "choices": []string{"a", "b"}, "multi_select": true}})
	data := askDataOf(t, nextAskEvent(t, b))
	if data.Kind != "clarify" || data.RequestID != "c1" || !data.Questions[0].MultiSelect {
		t.Fatalf("ask = %+v", data)
	}
	if err := answerAskOf(b, data.RequestID, data.Token, map[string][]string{"c1": {"a", "b"}}); err != nil {
		t.Fatalf("RespondAsk: %v", err)
	}
	var p map[string]any
	_ = json.Unmarshal(g.waitCall("clarify.respond").Params, &p)
	if p["session_id"] != key || p["prompt_id"] != "c1" || p["execution_generation"] != 3.0 || p["answer"] != `["a","b"]` {
		t.Fatalf("clarify.respond params = %v", p)
	}

	// Rewritten into a server request, then restored as a prompt after a
	// reconnect: one ask, answered by RPC on the new socket.
	g.request("relay-prompt-a1", "approval", map[string]any{"session_id": key, "request_id": "a1", "command": "ls", "choices": []string{"once", "deny"}})
	first := askDataOf(t, nextAskEvent(t, b))
	g.request("relay-prompt-c2", "clarify", map[string]any{"session_id": key, "questions": []map[string]any{{"qid": "c2", "question": "Why?"}}})
	if d := askDataOf(t, nextAskEvent(t, b)); d.RequestID != "c2" {
		t.Fatalf("relayed clarify = %+v", d)
	}
	g.on("session.resume", func(id uint64, _ json.RawMessage) {
		g.respond(id, map[string]any{"session_id": key, "prompts": []map[string]any{
			{"kind": "approval", "prompt_id": "a1", "execution_generation": 3, "command": "ls", "choices": []string{"once", "deny"}},
		}})
	})
	b.mu.Lock()
	cli := b.cli
	b.mu.Unlock()
	b.resumeActive(ctx, cli)
	if gone := askDataOf(t, nextAskEvent(t, b)); gone.Kind != "cancel" || gone.RequestID != "c2" {
		t.Fatalf("withdrawn = %+v", gone)
	}
	status = "already_resolved"
	err = b.RespondAsk(ctx, backend.AskResponse{RequestID: "a1", Token: first.Token, Kind: "approval", Choice: "once"})
	if !errors.Is(err, backend.ErrQuestionGone) {
		t.Fatalf("already resolved = %v", err)
	}
	_ = json.Unmarshal(g.waitCall("approval.respond").Params, &p)
	if p["prompt_id"] != "a1" || p["execution_generation"] != 3.0 || p["choice"] != "once" {
		t.Fatalf("approval.respond params = %v", p)
	}
	g.assertNoResponse(t, "relay-prompt-a1", 50*time.Millisecond)

	g.push(map[string]any{"type": "clarify.request", "session_id": key, "payload": map[string]any{"prompt_id": "c3", "question": "?"}})
	nextAskEvent(t, b)
	g.push(map[string]any{"type": "clarify.settled", "session_id": key, "payload": map[string]any{"prompt_id": "c3"}})
	if d := askDataOf(t, nextAskEvent(t, b)); d.Kind != "cancel" || d.RequestID != "c3" {
		t.Fatalf("settled = %+v", d)
	}
}
