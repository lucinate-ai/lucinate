package tui

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/a3tai/openclaw-go/protocol"
)

type liveFakeBackend struct {
	*fakeBackend
	subscribes   int
	subscribeErr error
}

func (f *liveFakeBackend) SubscribeSessionEvents(context.Context) error {
	f.subscribes++
	return f.subscribeErr
}

// newLiveChatModel returns an idle chat on a backend that reports session
// events, with history answering the given role/text pairs.
func newLiveChatModel(history ...[2]string) (*chatModel, *liveFakeBackend) {
	f := &liveFakeBackend{fakeBackend: newFakeBackend()}
	f.chatHistoryHook = func(context.Context, string, int) (json.RawMessage, error) {
		rows := make([]map[string]any, 0, len(history))
		for _, h := range history {
			rows = append(rows, map[string]any{"role": h[0], "content": h[1]})
		}
		return json.Marshal(map[string]any{"messages": rows})
	}
	m := newTestChatModel()
	m.backend = f
	m.sessionKey = "main"
	m.agentID = "a1"
	m.modelID = "prov/one"
	return m, f
}

func liveTestEvent(t *testing.T, name protocol.EventName, payload map[string]any) protocol.Event {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return protocol.Event{EventName: name, Payload: raw}
}

// settleLiveSync runs a scheduled sync through to the merged transcript.
func settleLiveSync(t *testing.T, m *chatModel, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a live sync to be scheduled")
	}
	fetch := m.handleLiveMsg(cmd())
	if fetch == nil {
		t.Fatal("expected a history read")
	}
	m.handleLiveMsg(fetch())
}

func liveTranscript(m *chatModel) string {
	rows := make([]string, 0, len(m.messages))
	for _, msg := range m.messages {
		rows = append(rows, msg.role+":"+msg.content+msg.errMsg)
	}
	return strings.Join(rows, "|")
}

func assertLiveTranscript(t *testing.T, m *chatModel, want string) {
	t.Helper()
	if got := liveTranscript(m); got != want {
		t.Errorf("transcript\n got %q\nwant %q", got, want)
	}
}

func TestLiveMessageEventAppendsAndKeepsLocalRows(t *testing.T) {
	m, _ := newLiveChatModel([2]string{"user", "hi"}, [2]string{"assistant", "hello"}, [2]string{"user", "from cron"})
	m.messages = []chatMessage{
		{role: "system", content: "skills loaded"},
		{role: "user", content: "hi"},
		{role: "assistant", content: "hello"},
		{role: "system", content: "help text"},
	}

	settleLiveSync(t, m, m.handleEvent(liveTestEvent(t, eventSessionMessage, map[string]any{"sessionKey": "agent:a1:main"})))

	assertLiveTranscript(t, m, "system:skills loaded|user:hi|assistant:hello|system:help text|user:from cron")
}

func TestLiveMergeMovesLocalRowsPastDroppedOnes(t *testing.T) {
	m, _ := newLiveChatModel([2]string{"user", "hi"}, [2]string{"assistant", "hello"})
	m.messages = []chatMessage{
		{role: "user", content: "hi"},
		{role: "assistant", content: "hello"},
		{role: "user", content: "never stored"},
		{role: "assistant", errMsg: "send failed"},
	}

	settleLiveSync(t, m, m.scheduleLiveSync())

	assertLiveTranscript(t, m, "user:hi|assistant:hello|assistant:send failed")
}

func TestLiveMergeReportsReset(t *testing.T) {
	m, _ := newLiveChatModel()
	m.messages = []chatMessage{{role: "user", content: "hi"}, {role: "assistant", content: "hello"}}

	settleLiveSync(t, m, m.handleEvent(liveTestEvent(t, eventSessionsChanged, map[string]any{"sessionKey": "main", "reason": "reset"})))

	assertLiveTranscript(t, m, "system:Session was reset.")
}

func TestLiveEventsThatDoNotSchedule(t *testing.T) {
	cases := map[string]protocol.Event{
		"other session":  liveTestEvent(t, eventSessionMessage, map[string]any{"sessionKey": "agent:a1:other"}),
		"other agent":    liveTestEvent(t, eventSessionMessage, map[string]any{"sessionKey": "agent:a2:main"}),
		"no session key": liveTestEvent(t, eventSessionsChanged, map[string]any{"reason": "groups"}),
		"run active":     liveTestEvent(t, eventSessionsChanged, map[string]any{"sessionKey": "main", "activeRunIds": []string{"r"}}),
	}
	for name, ev := range cases {
		t.Run(name, func(t *testing.T) {
			m, _ := newLiveChatModel()
			if cmd := m.handleEvent(ev); cmd != nil {
				t.Error("expected nothing to be scheduled")
			}
		})
	}
}

func TestLiveEventsIgnoredWithoutLiveBackend(t *testing.T) {
	m := newTestChatModel()
	m.sessionKey = "main"
	if cmd := m.handleEvent(liveTestEvent(t, eventSessionMessage, map[string]any{"sessionKey": "main"})); cmd != nil {
		t.Error("expected nothing to be scheduled")
	}
	if m.isForeignRun("someone-else") {
		t.Error("run filtering must not apply without a live backend")
	}
}

func TestLiveSyncSupersededByNewerEvent(t *testing.T) {
	m, _ := newLiveChatModel([2]string{"user", "hi"})
	first := m.scheduleLiveSync()
	second := m.scheduleLiveSync()

	if cmd := m.handleLiveMsg(first()); cmd != nil {
		t.Error("superseded sync must not read history")
	}
	settleLiveSync(t, m, second)
	assertLiveTranscript(t, m, "user:hi")
}

func TestLiveSyncWaitsForTurnInFlight(t *testing.T) {
	m, _ := newLiveChatModel([2]string{"user", "mine"}, [2]string{"assistant", "partial"})
	m.messages = []chatMessage{{role: "user", content: "mine"}, {role: "assistant", content: "streaming", streaming: true}}
	m.sending = true

	cmd := m.scheduleLiveSync()
	retry := m.handleLiveMsg(cmd())
	if retry == nil {
		t.Fatal("expected a retry")
	}
	if _, ok := retry().(liveSyncMsg); !ok {
		t.Fatal("a busy chat must retry rather than read history")
	}
	assertLiveTranscript(t, m, "user:mine|assistant:streaming")
}

func TestLiveHistoryOvertakenByTurnIsDiscarded(t *testing.T) {
	m, _ := newLiveChatModel([2]string{"user", "old"})
	m.messages = []chatMessage{{role: "user", content: "old"}, {role: "user", content: "new"}}

	fetch := m.handleLiveMsg(m.scheduleLiveSync()())
	result := fetch()
	m.bumpGen()

	if cmd := m.handleLiveMsg(result); cmd == nil {
		t.Error("expected the read to be rescheduled")
	}
	assertLiveTranscript(t, m, "user:old|user:new")
}

func TestLiveHistoryForAnotherSessionIsDiscarded(t *testing.T) {
	m, _ := newLiveChatModel([2]string{"user", "theirs"})
	fetch := m.handleLiveMsg(m.scheduleLiveSync()())
	m.sessionKey = "other"

	m.handleLiveMsg(fetch())

	assertLiveTranscript(t, m, "")
}

func TestLiveForeignRunLeavesStreamingReplyAlone(t *testing.T) {
	m, _ := newLiveChatModel()
	m.sending = true
	m.ownRunID, m.runID = "mine", "mine"
	m.messages = []chatMessage{{role: "user", content: "q"}, {role: "assistant", content: "my reply", streaming: true}}

	for _, state := range []string{"delta", "final", "error", "aborted"} {
		m.handleEvent(liveTestEvent(t, protocol.EventChat, map[string]any{
			"sessionKey": "main", "runId": "theirs", "state": state,
			"message": "their reply", "errorMessage": "their error",
		}))
	}
	m.handleEvent(liveTestEvent(t, protocol.EventAgent, map[string]any{
		"sessionKey": "main", "runId": "theirs", "stream": "tool",
		"data": map[string]any{"phase": "start", "name": "exec", "toolCallId": "t1"},
	}))

	assertLiveTranscript(t, m, "user:q|assistant:my reply")
	if !m.sending || m.runID != "mine" || !m.messages[1].streaming || len(m.activeTools) != 0 {
		t.Errorf("own turn disturbed: sending=%v runID=%q tools=%d", m.sending, m.runID, len(m.activeTools))
	}
}

func TestLiveSteeredSendAdoptsTheRunThatReplies(t *testing.T) {
	m, _ := newLiveChatModel()
	m.sending = true
	m.sendMessage("also this")
	own := m.ownRunID
	m.messages = []chatMessage{{role: "assistant", streaming: true, awaitingDelta: true}}
	chat := func(runID, state, text string) {
		payload := map[string]any{"sessionKey": "main", "runId": runID, "state": state}
		if text != "" {
			payload["message"] = text
		}
		m.handleEvent(liveTestEvent(t, protocol.EventChat, payload))
	}

	chat("theirs", "delta", "before the message joined")
	if m.messages[0].content != "" {
		t.Fatalf("foreign delta wrote into the waiting reply: %q", m.messages[0].content)
	}
	chat(own, "final", "")
	chat("theirs", "delta", "answer to both")
	chat("theirs", "final", "answer to both")

	assertLiveTranscript(t, m, "assistant:answer to both")
	if m.sending {
		t.Error("adopted run's final should end the turn")
	}
}

func TestLiveForeignFinalWhenIdleOnlyResyncs(t *testing.T) {
	m, _ := newLiveChatModel()
	m.messages = []chatMessage{{role: "assistant", content: "done"}}

	cmd := m.handleEvent(liveTestEvent(t, protocol.EventChat, map[string]any{"sessionKey": "main", "runId": "cron", "state": "final"}))

	if cmd == nil {
		t.Error("expected a live sync")
	}
	assertLiveTranscript(t, m, "assistant:done")
}

func TestLiveModelChangeUpdatesHeader(t *testing.T) {
	m, _ := newLiveChatModel()
	change := func(provider, model string) {
		m.handleEvent(liveTestEvent(t, eventSessionsChanged, map[string]any{"sessionKey": "main", "modelProvider": provider, "model": model}))
	}

	change("prov", "one")
	if m.modelID != "prov/one" {
		t.Errorf("unchanged model: got %q", m.modelID)
	}
	change("prov", "two")
	if m.modelID != "prov/two" {
		t.Errorf("got %q, want prov/two", m.modelID)
	}
}

func TestLiveSubscribeOnReconnect(t *testing.T) {
	m, f := newLiveChatModel()
	m.applyConnState(ConnStateMsg{Status: 1})

	cmd := m.applyConnState(ConnStateMsg{Status: 0})
	if cmd == nil {
		t.Fatal("expected a subscribe command")
	}
	msg := cmd()
	if f.subscribes != 1 {
		t.Fatalf("subscribes = %d, want 1", f.subscribes)
	}
	if m.handleLiveMsg(msg) == nil {
		t.Error("expected history to be re-read after subscribing")
	}
}

func TestLiveSubscribeFailureIsReported(t *testing.T) {
	m, f := newLiveChatModel()
	f.subscribeErr = errors.New("unknown method")

	if cmd := m.handleLiveMsg(m.subscribeSessionEvents()()); cmd != nil {
		t.Error("nothing to sync without a subscription")
	}
	if len(m.notifications) == 0 {
		t.Error("expected a notification")
	}
}

func TestLiveUpdatesContinueWhileAnotherViewIsOpen(t *testing.T) {
	chat, _ := newLiveChatModel([2]string{"user", "while away"})
	app := AppModel{state: viewConfig, chatModel: *chat}

	next, cmd := app.update(GatewayEventMsg(liveTestEvent(t, eventSessionMessage, map[string]any{"sessionKey": "main"})))
	if cmd == nil {
		t.Fatal("expected a sync to be scheduled")
	}
	next, cmd = next.update(cmd())
	if cmd == nil {
		t.Fatal("expected a history read")
	}
	next, _ = next.update(cmd())

	assertLiveTranscript(t, &next.chatModel, "user:while away")
}

func TestLiveFailedFirstSendIsNotAReset(t *testing.T) {
	m, _ := newLiveChatModel()
	m.messages = []chatMessage{{role: "user", content: "hi"}, {role: "assistant", errMsg: "send failed"}}

	settleLiveSync(t, m, m.scheduleLiveSync())

	assertLiveTranscript(t, m, "assistant:send failed")
}
