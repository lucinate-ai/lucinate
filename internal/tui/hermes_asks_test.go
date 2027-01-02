package tui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/a3tai/openclaw-go/protocol"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

const hermesTestSecret = "hunter2-zq"

func hermesSecretData(kind, id string) map[string]any {
	return map[string]any{
		"sessionKey": "live1", "requestId": id, "token": id, "kind": kind,
		"questions": []backend.Question{{ID: "value", Header: "sudo password", Text: "Enter it.", Secret: true}},
	}
}

func typeHermesText(m chatModel, text string) chatModel {
	for _, r := range text {
		m, _ = pressKey(m, r, string(r))
	}
	return m
}

func runHermesCmd(m chatModel, cmd tea.Cmd) chatModel {
	if cmd != nil {
		m, _ = m.Update(cmd())
	}
	return m
}

// everythingShown is every place a value could be kept on screen or on disk.
func everythingShown(m chatModel, logs *bytes.Buffer) string {
	var b strings.Builder
	b.WriteString(m.renderAskPanel())
	b.WriteString(m.textarea.Value())
	for _, msg := range m.messages {
		b.WriteString(msg.content + msg.errMsg)
	}
	b.WriteString(logs.String())
	return b.String()
}

func TestHermesSecret_MaskedAndKeptNowhere(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	fb := &askRecordingBackend{fakeBackend: newFakeBackend()}
	fb.err = errors.New("write failed near " + hermesTestSecret)
	m := feedAsk(t, newAskTestModel(t, fb), hermesSecretData("sudo", "rpc-1"))

	// Keys typed as the field appears are swallowed, not taken as the secret.
	m = typeHermesText(m, "abc")
	if m.ask.form.input.Value() != "" || m.textarea.Value() != "" {
		t.Fatalf("held keys reached field %q or composer %q", m.ask.form.input.Value(), m.textarea.Value())
	}
	m.ask.holdUntil = time.Time{}
	m = typeHermesText(m, hermesTestSecret)
	if panel := m.renderAskPanel(); strings.Contains(panel, hermesTestSecret) || !strings.Contains(panel, "input is hidden") {
		t.Fatalf("panel = %q", panel)
	}
	m, cmd := pressKey(m, tea.KeyEnter, "")
	m = runHermesCmd(m, cmd)

	if len(fb.responses) != 1 || fb.responses[0].Answers["value"][0] != hermesTestSecret || fb.responses[0].Kind != "sudo" {
		t.Fatalf("responses = %+v", fb.responses)
	}
	if all := everythingShown(m, &logs); strings.Contains(all, hermesTestSecret) {
		t.Fatalf("secret kept:\n%s", all)
	}
	// The failed send asks again with an empty field.
	if m.ask == nil || m.ask.form.input.Value() != "" {
		t.Fatalf("ask = %+v", m.ask)
	}

	fb.err = nil
	m.ask.holdUntil = time.Time{}
	m, cmd = pressKey(m, tea.KeyEsc, "")
	m = runHermesCmd(m, cmd)
	if m.ask != nil || len(fb.responses) != 2 || fb.responses[1].Answers != nil {
		t.Fatalf("skip: ask=%+v responses=%+v", m.ask, fb.responses)
	}
}

func TestHermesSecret_DraftKeepsTheKeyboard(t *testing.T) {
	fb := &askRecordingBackend{fakeBackend: newFakeBackend()}
	m := newAskTestModel(t, fb)
	m.textarea.SetValue("draft")
	m = feedAsk(t, m, hermesSecretData("secret", "rpc-1"))
	m.ask.holdUntil = time.Time{}

	m = typeHermesText(m, "x")
	m, _ = pressKey(m, tea.KeyEnter, "")

	if m.ask == nil || m.ask.form.input.Value() != "" || len(fb.responses) != 0 {
		t.Fatalf("draft typing reached the secret: %+v %+v", m.ask, fb.responses)
	}
}

func TestHermesAsks_QueueAndWithdraw(t *testing.T) {
	fb := &askRecordingBackend{fakeBackend: newFakeBackend()}
	m := feedAsk(t, newAskTestModel(t, fb), clarifyData([]string{"a", "b"}))
	m = feedAsk(t, m, hermesSecretData("sudo", "rpc-s"))
	m = feedAsk(t, m, approvalData(false))
	if m.ask.kind != "clarify" || len(m.askQueue) != 2 {
		t.Fatalf("ask=%+v queued=%d", m.ask, len(m.askQueue))
	}

	m = feedAsk(t, m, map[string]any{"sessionKey": "live1", "requestId": "req2", "kind": "cancel"})
	if m.ask.requestID != "rpc-s" || len(m.askQueue) != 1 || len(fb.responses) != 0 {
		t.Fatalf("ask=%+v queued=%d", m.ask, len(m.askQueue))
	}
	if line := lastSystemLine(m); !strings.Contains(line, "no longer waiting") {
		t.Fatalf("note = %q", line)
	}
	if time.Until(m.ask.holdUntil) <= 0 {
		t.Fatal("promoted ask is not held")
	}
}

type restoringAskBackend struct {
	*askRecordingBackend
	pending []map[string]any
	asked   []string
}

func (r *restoringAskBackend) PendingAsks(_ context.Context, sessionKey string) ([]protocol.Event, error) {
	r.asked = append(r.asked, sessionKey)
	var events []protocol.Event
	for _, data := range r.pending {
		events = append(events, hermesAskEvent(data))
	}
	return events, nil
}

func TestHermesAsks_RestoredAfterHistoryAndReconnect(t *testing.T) {
	rb := &restoringAskBackend{
		askRecordingBackend: &askRecordingBackend{fakeBackend: newFakeBackend()},
		pending:             []map[string]any{approvalData(false)},
	}
	m := newAskTestModel(t, rb)
	m, cmd := m.Update(historyLoadedMsg{})
	m = runHermesCmd(m, cmd)
	if m.ask == nil || m.ask.requestID != "req1" || len(rb.asked) != 1 || rb.asked[0] != "live1" {
		t.Fatalf("ask=%+v asked=%v", m.ask, rb.asked)
	}
	m, cmd = pressKey(m, 'y', "y")
	if cmd != nil || m.ask == nil {
		t.Fatal("a restored approval took a key during the hold")
	}

	// A reconnect lists it again, now without a token, beside a new one.
	restored := approvalData(false)
	restored["token"] = ""
	rb.pending = []map[string]any{restored, hermesSecretData("sudo", "rpc-s")}
	m = runHermesCmd(m, m.loadAsks())
	if m.ask.requestID != "req1" || len(m.askQueue) != 1 {
		t.Fatalf("ask=%+v queued=%d", m.ask, len(m.askQueue))
	}
}

func hermesAskEvent(data map[string]any) protocol.Event {
	payload, _ := json.Marshal(protocol.AgentEvent{Stream: "ask", Data: data})
	return protocol.Event{EventName: protocol.EventAgent, Payload: payload}
}
