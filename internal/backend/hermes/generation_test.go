package hermes

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

const testKey = "default::stored"

// generationGateway fakes a gateway that fences session.interrupt by
// execution generation. The returned channel receives each interrupt's
// params.
func generationGateway(t *testing.T, resume map[string]any) (*fakeGateway, *Backend, chan map[string]any) {
	t.Helper()
	g := newFakeGateway(t, "tok")
	interrupts := make(chan map[string]any, 4)
	g.on("session.resume", func(id uint64, _ json.RawMessage) {
		g.respond(id, resume)
	})
	g.on("prompt.submit", func(id uint64, _ json.RawMessage) {
		g.respond(id, map[string]any{"status": "queued"})
	})
	g.on("session.interrupt", func(id uint64, params json.RawMessage) {
		var p map[string]any
		_ = json.Unmarshal(params, &p)
		interrupts <- p
		g.respond(id, map[string]any{})
	})
	b := newTestBackend(t, g, "tok")
	connectBackend(t, b)
	return g, b, interrupts
}

func pushStart(g *fakeGateway, generation int) {
	g.push(map[string]any{"type": "message.start", "session_id": "live", "execution_generation": generation})
}

func pushDelta(g *fakeGateway, generation int) {
	g.push(map[string]any{"type": "message.delta", "session_id": "live", "execution_generation": generation,
		"payload": map[string]any{"text": "x"}})
}

func submit(t *testing.T, b *Backend) {
	t.Helper()
	if _, err := b.ChatSend(context.Background(), testKey, backend.ChatSendParams{Message: "hi"}); err != nil {
		t.Fatal(err)
	}
}

func abort(b *Backend) <-chan error {
	done := make(chan error, 1)
	go func() { done <- b.ChatAbort(context.Background(), testKey, "") }()
	return done
}

func wantInterrupt(t *testing.T, done <-chan error, interrupts <-chan map[string]any, generation any) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("abort: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("abort did not return")
	}
	p := <-interrupts
	if p["session_id"] != "live" || p["execution_generation"] != generation {
		t.Fatalf("interrupt params = %v, want generation %v", p, generation)
	}
}

func TestChatAbort_SendsRunningGeneration(t *testing.T) {
	g, b, interrupts := generationGateway(t, map[string]any{"session_id": "live", "execution_generation": 4})
	submit(t, b)
	pushStart(g, 5)
	pushDelta(g, 5)
	waitChatEvent(t, b, "delta")
	wantInterrupt(t, abort(b), interrupts, float64(5))
}

func TestChatAbort_RunningTurnFoundOnResume(t *testing.T) {
	_, b, interrupts := generationGateway(t, map[string]any{"session_id": "live", "execution_generation": 3, "running": true})
	wantInterrupt(t, abort(b), interrupts, float64(3))
}

// An interrupt naming the previous generation is accepted and does
// nothing, so an early abort has to wait for the new turn.
func TestChatAbort_WaitsForTurnToStart(t *testing.T) {
	g, b, interrupts := generationGateway(t, map[string]any{"session_id": "live", "execution_generation": 1})
	submit(t, b)
	done := abort(b)
	// A late frame of the previous turn must not satisfy the wait.
	pushDelta(g, 1)
	select {
	case p := <-interrupts:
		t.Fatalf("interrupted before the turn started: %v", p)
	case <-time.After(100 * time.Millisecond):
	}
	pushStart(g, 2)
	wantInterrupt(t, done, interrupts, float64(2))
}

func TestChatAbort_TurnNeverStarts(t *testing.T) {
	g, b, _ := generationGateway(t, map[string]any{"session_id": "live", "execution_generation": 0})
	b.claimTimeout = 50 * time.Millisecond
	submit(t, b)
	err := b.ChatAbort(context.Background(), testKey, "")
	if err == nil || !strings.Contains(err.Error(), "not started") {
		t.Fatalf("abort error = %v", err)
	}
	if n := g.countCall("session.interrupt"); n != 0 {
		t.Fatalf("sent %d interrupts", n)
	}
}

func TestChatAbort_GatewayWithoutGenerations(t *testing.T) {
	_, b, interrupts := generationGateway(t, map[string]any{"session_id": "live"})
	submit(t, b)
	wantInterrupt(t, abort(b), interrupts, nil)
}
