//go:build integration

package tui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
	"github.com/a3tai/openclaw-go/protocol"
	"github.com/joho/godotenv"

	openclawBackend "github.com/lucinate-ai/lucinate/internal/backend/openclaw"
	"github.com/lucinate-ai/lucinate/internal/client"
	"github.com/lucinate-ai/lucinate/internal/config"
)

// projectRoot returns the repo root (two levels up from this file).
func projectRoot() string {
	_, thisFile, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(thisFile), "..", "..")
}

// connectTestClient loads the integration env, creates a client, and connects
// to the gateway.
func connectTestClient(t *testing.T) *client.Client {
	t.Helper()
	// Load the integration env file written by the setup scripts. It lives
	// under test/integration/ rather than the repo root so it can never be
	// mistaken for a real .env and silently bound the operator scopes of an
	// interactive `lucinate` launched from the repo directory. go test runs in
	// the package directory, so resolve the path from the repo root.
	envFile := filepath.Join(projectRoot(), "test", "integration", "integration.env")
	if _, err := os.Stat(envFile); err == nil {
		_ = godotenv.Load(envFile)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	c, err := client.New(cfg)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	// A freshly started gateway lazily compiles its protocol validators on the
	// first WS connect, which can exceed the SDK's default 10s handshake
	// deadline. Give the handshake generous headroom so cold-start CI runs do
	// not flake.
	c.SetConnectTimeout(30 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := c.Connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}
	return c
}

// newIntegrationChatModel creates a chatModel wired to a real client and session.
func newIntegrationChatModel(t *testing.T, c *client.Client) *chatModel {
	t.Helper()
	agents, err := c.ListAgents(context.Background())
	if err != nil {
		t.Fatalf("list agents: %v", err)
	}
	if len(agents.Agents) == 0 {
		t.Fatal("no agents available on gateway")
	}
	sessionKey := agents.MainKey
	agentName := agents.Agents[0].Name
	if agentName == "" {
		agentName = agents.Agents[0].ID
	}
	t.Logf("agent=%s session=%s", agentName, sessionKey)

	renderer, _ := glamour.NewTermRenderer(
		glamour.WithStandardStyle("dark"),
		glamour.WithWordWrap(80),
	)
	m := chatModel{
		viewport:   viewport.New(),
		backend:    openclawBackend.New(c),
		sessionKey: sessionKey,
		agentID:    agents.Agents[0].ID,
		agentName:  agentName,
		renderer:   renderer,
		width:      80,
		height:     30,
	}
	return &m
}

// cmdRunner runs tea.Cmds on their own goroutines, as Bubble Tea does, and
// tracks them so the test can wait for every in-flight command before it
// closes the gateway client. A command left running past the test (a history
// refresh, say) would otherwise write to the WebSocket while Close sends the
// close frame, which panics with "concurrent write to websocket connection".
type cmdRunner struct {
	wg      sync.WaitGroup
	results chan tea.Msg
	done    chan struct{}
}

func newCmdRunner() *cmdRunner {
	return &cmdRunner{results: make(chan tea.Msg, 32), done: make(chan struct{})}
}

// exec runs cmd and delivers its result. A tea.BatchMsg is fanned out
// sequentially, to avoid concurrent WebSocket writes within one command.
func (r *cmdRunner) exec(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		msg := cmd()
		if msg == nil {
			return
		}
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, sub := range batch {
				if sub == nil {
					continue
				}
				if subMsg := sub(); subMsg != nil {
					r.deliver(subMsg)
				}
			}
			return
		}
		r.deliver(msg)
	}()
}

// deliver hands a result to the test loop, or drops it once the test has
// stopped reading, so a finished test never leaves a goroutine blocked.
func (r *cmdRunner) deliver(msg tea.Msg) {
	select {
	case r.results <- msg:
	case <-r.done:
	}
}

// stop waits for every in-flight command. Defer it after the client's Close
// so it runs first.
func (r *cmdRunner) stop(t *testing.T, timeout time.Duration) {
	t.Helper()
	close(r.done)
	finished := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(timeout):
		t.Errorf("commands still running %s after the test finished", timeout)
	}
}

// TestQueueOrdering_Integration verifies that queued messages are delivered
// to the gateway in FIFO order. It connects to the real gateway using .env.
//
// Run with:
//
//	go test -tags integration -run TestQueueOrdering ./internal/tui/ -v -count=1
func TestQueueOrdering_Integration(t *testing.T) {
	c := connectTestClient(t)
	defer c.Close()
	// Deferred after Close, so it runs first: no command may still be writing
	// to the socket when the client closes it.
	runner := newCmdRunner()
	defer runner.stop(t, 90*time.Second)
	m := newIntegrationChatModel(t, c)

	// Send the first message — this sets m.sending = true.
	firstMsg := "Reply to every message with ONLY the single word 'ack'. No punctuation, no explanation — just 'ack'."
	m.messages = append(m.messages, chatMessage{role: "user", content: firstMsg})
	m.sending = true
	t.Log(">>> sending initial instruction")

	runner.exec(m.sendMessage(firstMsg))

	// Queue messages while the first is in-flight.
	m.pendingMessages = []string{"1", "2", "3"}
	t.Log(">>> queued: [1, 2, 3]")

	// Event loop — process gateway events and cmd results until the queue is
	// fully drained and no response is pending.
	timeout := time.After(90 * time.Second)
	drainCount := 0
	for {
		if !m.sending && len(m.pendingMessages) == 0 {
			t.Log("--- queue fully drained, sending=false")
			break
		}

		select {
		case ev := <-c.Events():
			logTestEvent(t, ev)
			cmd := m.handleEvent(ev)
			runner.exec(cmd)

		case msg := <-runner.results:
			switch msg := msg.(type) {
			case chatSentMsg:
				if msg.err != nil {
					t.Fatalf("send error: %v", msg.err)
				}
				drainCount++
				t.Logf("    chatSentMsg OK (drain #%d)", drainCount)
			case historyRefreshMsg:
				// Do NOT apply — this replaces m.messages with server history
				// and would destroy the ordering we're verifying.
				t.Log("    historyRefreshMsg (skipped)")
			case statsLoadedMsg:
				// ignore
			default:
				t.Logf("    unhandled msg: %T", msg)
			}

		case <-timeout:
			t.Fatalf("TIMEOUT — sending=%v pending=%d messages=%d",
				m.sending, len(m.pendingMessages), len(m.messages))
		}
	}

	// Print the full conversation.
	t.Log("")
	t.Log("=== Conversation ===")
	var userContents []string
	for _, msg := range m.messages {
		prefix := msg.role
		content := msg.content
		if msg.errMsg != "" {
			content = "[error] " + msg.errMsg
		}
		if len(content) > 120 {
			content = content[:120] + "..."
		}
		t.Logf("  %-10s %s", prefix+":", content)
		if msg.role == "user" {
			userContents = append(userContents, msg.content)
		}
	}

	// Verify FIFO order of user messages.
	expected := []string{firstMsg, "1", "2", "3"}
	if len(userContents) != len(expected) {
		t.Fatalf("expected %d user messages, got %d: %v", len(expected), len(userContents), userContents)
	}
	for i, want := range expected {
		if userContents[i] != want {
			t.Errorf("user message[%d]: got %q, want %q", i, userContents[i], want)
		}
	}
	t.Log("")
	t.Log("PASS: queue ordering verified — messages delivered in FIFO order")
}

// logTestEvent logs a gateway event for observability.
func logTestEvent(t *testing.T, ev protocol.Event) {
	t.Helper()
	switch ev.EventName {
	case protocol.EventChat:
		var chatEv protocol.ChatEvent
		if err := json.Unmarshal(ev.Payload, &chatEv); err == nil {
			content := string(chatEv.Message)
			if len(content) > 80 {
				content = content[:80] + "..."
			}
			t.Logf("  event: chat.%s seq=%d msg=%s", chatEv.State, chatEv.Seq, content)
			return
		}
	case protocol.EventExecFinished:
		t.Log("  event: exec.finished")
		return
	case "exec.approval.resolved":
		t.Log("  event: exec.approval.resolved")
		return
	case protocol.EventExecDenied:
		t.Log("  event: exec.denied")
		return
	}
	name := ev.EventName
	if name == "" {
		name = "(empty)"
	}
	t.Logf("  event: %s", name)
}
