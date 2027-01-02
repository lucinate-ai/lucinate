package tui

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/a3tai/openclaw-go/protocol"
	"github.com/charmbracelet/x/ansi"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/client"
)

type approvalCall struct {
	kind     backend.ApprovalKind
	id       string
	decision string
}

// approvalBackend adds approvals, and Hermes-style asks, to the fake.
type approvalBackend struct {
	*askRecordingBackend
	enabled  bool
	pending  map[backend.ApprovalKind][]backend.Approval
	resolved []approvalCall
	err      error
}

func newApprovalBackend() *approvalBackend {
	return &approvalBackend{
		askRecordingBackend: &askRecordingBackend{fakeBackend: newFakeBackend()},
		pending:             map[backend.ApprovalKind][]backend.Approval{},
	}
}

func (b *approvalBackend) EnableApprovals() { b.enabled = true }

func (b *approvalBackend) ApprovalsList(_ context.Context, kind backend.ApprovalKind) ([]backend.Approval, error) {
	return b.pending[kind], nil
}

func (b *approvalBackend) ApprovalResolve(_ context.Context, kind backend.ApprovalKind, id, decision string) error {
	b.resolved = append(b.resolved, approvalCall{kind, id, decision})
	return b.err
}

func approvalEvent(name string, payload map[string]any) GatewayEventMsg {
	raw, _ := json.Marshal(payload)
	return GatewayEventMsg(protocol.Event{EventName: protocol.EventName(name), Payload: raw})
}

// execRequest builds an exec.approval.requested event; request overrides
// the default fields.
func execRequest(id string, request map[string]any) GatewayEventMsg {
	req := map[string]any{"command": "run " + id, "sessionKey": "live1", "cwd": "/tmp/project"}
	for k, v := range request {
		req[k] = v
	}
	now := time.Now().UnixMilli()
	return approvalEvent("exec.approval.requested", map[string]any{
		"id": id, "request": req, "createdAtMs": now, "expiresAtMs": now + 60_000,
	})
}

func resolvedEvent(family, id, decision string) GatewayEventMsg {
	return approvalEvent(family+".approval.resolved", map[string]any{
		"id": id, "decision": decision, "request": map[string]any{"sessionKey": "live1"},
	})
}

func send(m chatModel, msgs ...tea.Msg) chatModel {
	for _, msg := range msgs {
		m, _ = m.Update(msg)
	}
	return m
}

// answer lets the key hold-off lapse, presses key and returns the command.
func answer(m chatModel, key rune) (chatModel, tea.Cmd) {
	if m.ask != nil {
		m.ask.holdUntil = time.Time{}
	}
	if key == tea.KeyEsc {
		return pressKey(m, key, "")
	}
	return pressKey(m, key, string(key))
}

func panelText(m chatModel) string { return ansi.Strip(m.renderAskPanel()) }

func transcriptText(m chatModel) string {
	var b strings.Builder
	for _, msg := range m.messages {
		b.WriteString(msg.content + msg.errMsg + "\n")
	}
	return b.String()
}

func shownID(m chatModel) string {
	if m.ask == nil || m.ask.approval == nil {
		return ""
	}
	return m.ask.approval.ID
}

func TestApproval_ExecShownAndResolved(t *testing.T) {
	b := newApprovalBackend()
	m := send(newAskTestModel(t, b), execRequest("e1", map[string]any{
		"warningText": "writes outside the workspace", "allowedDecisions": []string{"allow-once", "deny"},
	}))

	panel := panelText(m)
	for _, want := range []string{"librarian asks to run run e1 in /tmp/project", "writes outside the workspace", "y allow once", "n/esc deny"} {
		if !strings.Contains(panel, want) {
			t.Errorf("panel missing %q:\n%s", want, panel)
		}
	}
	if strings.Contains(panel, "allow always") {
		t.Errorf("panel offers a decision that was not allowed:\n%s", panel)
	}

	m, cmd := answer(m, 'y')
	if cmd == nil || m.ask != nil {
		t.Fatalf("cmd=%v ask=%+v", cmd, m.ask)
	}
	m = send(m, cmd())
	if want := []approvalCall{{backend.ApprovalExec, "e1", "allow-once"}}; !slices.Equal(b.resolved, want) {
		t.Fatalf("resolved = %+v", b.resolved)
	}
	if !strings.Contains(transcriptText(m), "answered: allow once — run e1") {
		t.Errorf("transcript = %q", transcriptText(m))
	}
}

func TestApproval_OnlyAllowedDecisionsAreSent(t *testing.T) {
	for _, tc := range []struct {
		name    string
		allowed []string
		key     rune
		want    string // "" means nothing is sent
	}{
		{"always allowed", []string{"allow-once", "allow-always", "deny"}, 'a', "allow-always"},
		{"always not allowed", []string{"allow-once", "deny"}, 'a', ""},
		{"once not allowed", []string{"allow-always", "deny"}, 'y', ""},
		{"deny", []string{"allow-once", "deny"}, 'n', "deny"},
		{"esc denies", []string{"allow-once", "deny"}, tea.KeyEsc, "deny"},
		{"deny never becomes consent", []string{"allow-once"}, 'n', ""},
		{"esc never becomes consent", []string{"allow-once"}, tea.KeyEsc, ""},
		{"nothing allowed", []string{}, 'y', ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newApprovalBackend()
			m := send(newAskTestModel(t, b), execRequest("e1", map[string]any{"allowedDecisions": tc.allowed}))
			m, cmd := answer(m, tc.key)
			if tc.want == "" {
				if len(b.resolved) != 0 || shownID(m) != "e1" {
					t.Fatalf("resolved=%+v shown=%q", b.resolved, shownID(m))
				}
				return
			}
			if cmd == nil {
				t.Fatal("no resolve command")
			}
			cmd()
			if len(b.resolved) != 1 || b.resolved[0].decision != tc.want {
				t.Fatalf("resolved = %+v, want %q", b.resolved, tc.want)
			}
		})
	}
}

func TestApproval_Plugin(t *testing.T) {
	b := newApprovalBackend()
	now := time.Now().UnixMilli()
	m := send(newAskTestModel(t, b), approvalEvent("plugin.approval.requested", map[string]any{
		"id": "plugin:1", "createdAtMs": now, "expiresAtMs": now + 60_000,
		"request": map[string]any{
			"title": "Send an email", "description": "To the whole team", "toolName": "mail.send",
			"pluginId": "mailer", "severity": "critical", "sessionKey": "agent:librarian:live1",
		},
	}))

	panel := panelText(m)
	for _, want := range []string{"Send an email", "To the whole team", "Tool: mail.send · Plugin: mailer · Severity: critical", "a allow always"} {
		if !strings.Contains(panel, want) {
			t.Errorf("panel missing %q:\n%s", want, panel)
		}
	}
	_, cmd := answer(m, 'n')
	cmd()
	if want := []approvalCall{{backend.ApprovalPlugin, "plugin:1", "deny"}}; !slices.Equal(b.resolved, want) {
		t.Fatalf("resolved = %+v", b.resolved)
	}
}

func TestApproval_QueueAndDoublePress(t *testing.T) {
	b := newApprovalBackend()
	m := send(newAskTestModel(t, b), execRequest("e1", nil), execRequest("e2", nil), execRequest("e1", nil))
	if shownID(m) != "e1" || len(m.askQueue) != 1 {
		t.Fatalf("shown=%q queued=%d", shownID(m), len(m.askQueue))
	}
	if !strings.Contains(panelText(m), "1 more waiting") {
		t.Errorf("panel = %q", panelText(m))
	}

	m, cmd := answer(m, 'y')
	cmd()
	if shownID(m) != "e2" {
		t.Fatalf("shown = %q, want the queued approval", shownID(m))
	}
	// The same keystroke again must not reach the approval just promoted.
	m, cmd = pressKey(m, 'y', "y")
	if cmd != nil || shownID(m) != "e2" || m.textarea.Value() != "" {
		t.Fatalf("held key: cmd=%v shown=%q draft=%q", cmd, shownID(m), m.textarea.Value())
	}
	_, cmd = answer(m, 'y')
	cmd()
	if len(b.resolved) != 2 || b.resolved[1].id != "e2" {
		t.Fatalf("resolved = %+v", b.resolved)
	}
}

func TestApproval_KeysHeldWhenItFirstAppears(t *testing.T) {
	b := newApprovalBackend()
	m := send(newAskTestModel(t, b), execRequest("e1", nil))
	m, cmd := pressKey(m, 'y', "y")
	if cmd != nil || shownID(m) != "e1" {
		t.Fatalf("cmd=%v shown=%q", cmd, shownID(m))
	}
}

func TestApproval_ConfirmPromptKeepsItsKeys(t *testing.T) {
	b := newApprovalBackend()
	m := send(newAskTestModel(t, b), execRequest("e1", nil))
	m.pendingConfirm = &pendingConfirmation{prompt: "Sure? (y/n)"}
	m, _ = answer(m, 'y')
	if m.textarea.Value() != "y" || shownID(m) != "e1" || len(b.resolved) != 0 {
		t.Fatalf("draft=%q shown=%q resolved=%+v", m.textarea.Value(), shownID(m), b.resolved)
	}
}

func TestAsk_HermesAsksQueue(t *testing.T) {
	b := &askRecordingBackend{fakeBackend: newFakeBackend()}
	m := newAskTestModel(t, b)
	m = feedAsk(t, m, approvalData(true))
	m = feedAsk(t, m, clarifyData([]string{"main.go"}))
	third := approvalData(true)
	third["requestId"], third["token"] = "req3", "9"
	m = feedAsk(t, m, third)
	if m.ask.requestID != "req1" || len(m.askQueue) != 2 {
		t.Fatalf("ask=%+v queued=%d", m.ask, len(m.askQueue))
	}

	// Withdrawing a queued ask leaves the one on screen alone.
	m = feedAsk(t, m, map[string]any{"sessionKey": "live1", "requestId": "req3", "kind": "cancel"})
	if m.ask.requestID != "req1" || len(m.askQueue) != 1 {
		t.Fatalf("ask=%+v queued=%d", m.ask, len(m.askQueue))
	}

	m, cmd := answer(m, 'y')
	cmd()
	if m.ask == nil || m.ask.requestID != "req2" {
		t.Fatalf("ask = %+v, want the queued clarify", m.ask)
	}
	m.ask.holdUntil = time.Time{}
	m, cmd = answer(m, '1')
	cmd()
	if m.ask != nil || len(b.responses) != 2 || b.responses[1].Answers["q0"][0] != "main.go" {
		t.Fatalf("ask=%+v responses=%+v", m.ask, b.responses)
	}
}

func TestApproval_EndedElsewhere(t *testing.T) {
	t.Run("resolved", func(t *testing.T) {
		b := newApprovalBackend()
		m := send(newAskTestModel(t, b), execRequest("e1", nil), resolvedEvent("exec", "e1", "deny"))
		if m.ask != nil || len(b.resolved) != 0 {
			t.Fatalf("ask=%+v resolved=%+v", m.ask, b.resolved)
		}
		if !strings.Contains(transcriptText(m), "approval resolved elsewhere (deny): run e1") {
			t.Errorf("transcript = %q", transcriptText(m))
		}
		// A late duplicate of the request must not revive it.
		if m = send(m, execRequest("e1", nil)); m.ask != nil {
			t.Fatal("resolved approval came back")
		}
	})
	t.Run("resolved before requested", func(t *testing.T) {
		m := send(newAskTestModel(t, newApprovalBackend()), resolvedEvent("exec", "e1", "allow-once"), execRequest("e1", nil))
		if m.ask != nil {
			t.Fatalf("ask = %+v", m.ask)
		}
	})
	t.Run("removed promotes the next", func(t *testing.T) {
		m := send(newAskTestModel(t, newApprovalBackend()), execRequest("e1", nil), execRequest("e2", nil),
			approvalEvent("exec.approval.removed", map[string]any{"id": "e1"}))
		if shownID(m) != "e2" || len(m.askQueue) != 0 {
			t.Fatalf("shown=%q queued=%d", shownID(m), len(m.askQueue))
		}
	})
	t.Run("gateway denies at expiry", func(t *testing.T) {
		m := send(newAskTestModel(t, newApprovalBackend()), execRequest("e1", nil))
		m.ask.deadline = time.Now()
		m = send(m, resolvedEvent("exec", "e1", "deny"))
		if m.ask != nil || !strings.Contains(transcriptText(m), "expired before it was answered: run e1") {
			t.Fatalf("ask=%+v transcript=%q", m.ask, transcriptText(m))
		}
	})
	t.Run("expired", func(t *testing.T) {
		m := send(newAskTestModel(t, newApprovalBackend()), execRequest("e1", nil), approvalExpiredMsg{id: "e1"})
		if shownID(m) != "e1" {
			t.Fatal("closed before its expiry")
		}
		m.ask.deadline = time.Now().Add(-time.Second)
		m = send(m, approvalExpiredMsg{id: "e1"})
		if m.ask != nil || !strings.Contains(transcriptText(m), "expired before it was answered: run e1") {
			t.Fatalf("ask=%+v transcript=%q", m.ask, transcriptText(m))
		}
	})
}

func TestApproval_OtherSessionAnnouncedNotAnswered(t *testing.T) {
	b := newApprovalBackend()
	m := send(newAskTestModel(t, b), execRequest("e1", map[string]any{"sessionKey": "agent:other:cron"}))
	if m.ask != nil {
		t.Fatalf("ask = %+v", m.ask)
	}
	if panel := panelText(m); !strings.Contains(panel, "1 approval waiting in another session") || !strings.Contains(panel, "agent:other:cron") {
		t.Fatalf("panel = %q", panel)
	}
	m, _ = pressKey(m, 'y', "y")
	if len(b.resolved) != 0 || m.textarea.Value() != "y" {
		t.Fatalf("resolved=%+v draft=%q", b.resolved, m.textarea.Value())
	}
	if m = send(m, resolvedEvent("exec", "e1", "deny")); panelText(m) != "" {
		t.Errorf("panel = %q", panelText(m))
	}
}

func TestApproval_NoSessionKeyIsShown(t *testing.T) {
	m := send(newAskTestModel(t, newApprovalBackend()), execRequest("e1", map[string]any{"sessionKey": ""}))
	if shownID(m) != "e1" {
		t.Fatalf("shown = %q", shownID(m))
	}
}

func TestApproval_FailedAnswerIsNotLost(t *testing.T) {
	t.Run("transport error", func(t *testing.T) {
		b := newApprovalBackend()
		b.err = errors.New("gateway not connected")
		m := send(newAskTestModel(t, b), execRequest("e1", nil), execRequest("e2", nil))
		m, cmd := answer(m, 'n')
		m = send(m, cmd())
		if shownID(m) != "e1" || len(m.askQueue) != 1 {
			t.Fatalf("shown=%q queued=%d", shownID(m), len(m.askQueue))
		}
		if !strings.Contains(transcriptText(m), "could not answer the approval: gateway not connected") {
			t.Errorf("transcript = %q", transcriptText(m))
		}
	})
	t.Run("already gone", func(t *testing.T) {
		b := newApprovalBackend()
		b.err = backend.ErrApprovalGone
		m := send(newAskTestModel(t, b), execRequest("e1", nil))
		m, cmd := answer(m, 'n')
		m = send(m, cmd())
		if m.ask != nil || !strings.Contains(transcriptText(m), `"deny" was not applied`) {
			t.Fatalf("ask=%+v transcript=%q", m.ask, transcriptText(m))
		}
	})
}

// loaded runs the commands of a list load and returns their messages.
func loaded(t *testing.T, cmd tea.Cmd) []tea.Msg {
	t.Helper()
	if cmd == nil {
		t.Fatal("no list command")
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok {
		t.Fatalf("cmd returned %T, want a batch", cmd())
	}
	var msgs []tea.Msg
	for _, c := range batch {
		msgs = append(msgs, c())
	}
	return msgs
}

func TestApproval_ListedOnLoadAndReconnect(t *testing.T) {
	b := newApprovalBackend()
	pending := func(id string, created int64) backend.Approval {
		return backend.Approval{
			Kind: backend.ApprovalExec, ID: id, SessionKey: "live1", Command: id,
			Decisions: []string{"allow-once", "deny"}, CreatedAtMs: created,
			ExpiresAtMs: time.Now().Add(time.Minute).UnixMilli(),
		}
	}
	b.pending[backend.ApprovalExec] = []backend.Approval{pending("newer", 2), pending("older", 1)}

	m := newAskTestModel(t, b)
	m = send(m, loaded(t, m.loadApprovals())...)
	if shownID(m) != "older" || len(m.askQueue) != 1 {
		t.Fatalf("shown=%q queued=%d", shownID(m), len(m.askQueue))
	}

	// While the connection was down "older" was resolved and another raised.
	m.applyConnState(ConnStateMsg{Status: client.StatusDisconnected})
	b.pending[backend.ApprovalExec] = []backend.Approval{pending("newer", 2), pending("latest", 3)}
	msgs := loaded(t, m.applyConnState(ConnStateMsg{Status: client.StatusConnected}))
	// One arriving after the list was requested is not in it, and stays.
	m = send(m, execRequest("live", nil))
	m = send(m, msgs...)

	got := []string{shownID(m)}
	for _, p := range m.askQueue {
		got = append(got, p.approval.ID)
	}
	if want := []string{"newer", "live", "latest"}; !slices.Equal(got, want) {
		t.Fatalf("approvals = %v, want %v", got, want)
	}
}

func TestApproval_DenialDoesNotFailPendingExec(t *testing.T) {
	b := newApprovalBackend()
	m := newAskTestModel(t, b)
	m.appendMessage(chatMessage{role: "system", content: "running on gateway..."})
	m.sending = true
	m = send(m, execRequest("e1", nil), execRequest("e2", nil))

	m, cmd := answer(m, 'n')
	m = send(m, cmd(), resolvedEvent("exec", "e1", "deny"), resolvedEvent("exec", "e2", "deny"))

	last := m.messages[len(m.messages)-1]
	if last.content != "running on gateway..." || last.errMsg != "" || !m.sending {
		t.Fatalf("last=%+v sending=%v", last, m.sending)
	}
	// An approval never offered here can only be the `!!` request.
	m = send(m, resolvedEvent("exec", "own", "deny"))
	if last := m.messages[len(m.messages)-1]; last.errMsg != "command execution denied" {
		t.Fatalf("last = %+v", last)
	}
}

func TestApproval_AnswerLeavesStreamingReplyLast(t *testing.T) {
	m := newAskTestModel(t, newApprovalBackend())
	m.appendMessage(chatMessage{role: "assistant", streaming: true, content: "working"})
	m = send(m, execRequest("e1", nil))
	m, _ = answer(m, 'y')
	if last := m.messages[len(m.messages)-1]; last.role != "assistant" || !last.streaming {
		t.Fatalf("last = %+v", last)
	}
}

func TestApproval_LongCommandIsReadableInFull(t *testing.T) {
	command := strings.Repeat("echo step\n", 30) + "rm -rf /tmp/last"
	m := send(newAskTestModel(t, newApprovalBackend()), execRequest("e1", map[string]any{"command": command}))

	panel := panelText(m)
	if !strings.Contains(panel, "lines hidden") || !strings.Contains(panel, "rm -rf /tmp/last") {
		t.Fatalf("panel = %q", panel)
	}
	if got := strings.Count(transcriptText(m), "echo step"); got != 30 {
		t.Fatalf("transcript holds %d of 30 steps", got)
	}
	m.spillAsk()
	if got := strings.Count(transcriptText(m), "Approval request in full"); got != 1 {
		t.Fatalf("written %d times", got)
	}
}

func TestVisibleText(t *testing.T) {
	got := visibleText("ls\x1b[2K\r\u202egpj\tx\ny")
	want := "ls\\u{1b}[2K\\u{d}\\u{202e}gpj    x\ny"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestAppModel_ApprovalReachesChatFromAnotherView(t *testing.T) {
	b := newApprovalBackend()
	app := AppModel{state: viewConfig, chatModel: newAskTestModel(t, b)}
	app, _ = app.update(execRequest("e1", nil))
	if shownID(app.chatModel) != "e1" {
		t.Fatalf("shown = %q", shownID(app.chatModel))
	}

	// A cron transcript borrows chatModel; the live chat is kept aside.
	app = AppModel{state: viewChat, cronsReturnValid: true, cronsReturnChat: newAskTestModel(t, b)}
	app.chatModel = newAskTestModel(t, b)
	app.chatModel.transcript = true
	app, _ = app.update(execRequest("e2", nil))
	if shownID(app.cronsReturnChat) != "e2" || app.chatModel.ask != nil {
		t.Fatalf("return chat=%q transcript=%+v", shownID(app.cronsReturnChat), app.chatModel.ask)
	}
}

func TestRunConnect_EnablesApprovals(t *testing.T) {
	b := newApprovalBackend()
	runConnect(nil, b, time.Second)
	if !b.enabled {
		t.Fatal("approvals not enabled before connect")
	}
}
