package tui

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/a3tai/openclaw-go/protocol"
)

// deltaFrame mirrors the frames an OpenClaw gateway sends: snapshot is the
// `message` text (omitted when empty) and seq the transport sequence.
func deltaFrame(seq int64, deltaText, snapshot string, replace bool) protocol.Event {
	payload := map[string]any{"runId": "run-1", "state": "delta", "deltaText": deltaText}
	if snapshot != "" {
		payload["message"] = map[string]any{
			"role":    "assistant",
			"content": []map[string]string{{"type": "text", "text": snapshot}},
		}
	}
	if replace {
		payload["replace"] = true
	}
	raw, _ := json.Marshal(payload)
	return protocol.Event{EventName: protocol.EventChat, Payload: raw, Seq: &seq}
}

func newDeltaTestModel() *chatModel {
	m := newTestChatModel()
	m.messages = []chatMessage{
		{role: "user", content: "hello"},
		{role: "assistant", streaming: true, awaitingDelta: true},
	}
	return m
}

func assistantContents(messages []chatMessage) []string {
	var out []string
	for _, msg := range messages {
		if msg.role == "assistant" {
			out = append(out, msg.content)
		}
	}
	return out
}

func wantReply(t *testing.T, m *chatModel, want string) {
	t.Helper()
	if got := assistantContents(m.messages); fmt.Sprintf("%q", got) != fmt.Sprintf("%q", []string{want}) {
		t.Errorf("assistant rows = %q, want [%q]", got, want)
	}
}

func TestDeltaAppendsAfterFirstSnapshot(t *testing.T) {
	m := newDeltaTestModel()
	m.handleEvent(deltaFrame(1, "w01", "w01", false))
	m.handleEvent(deltaFrame(2, " w02", "", false))
	m.handleEvent(deltaFrame(3, "\n\nw03", "", false))
	wantReply(t, m, "w01 w02\n\nw03")
}

func TestDeltaCumulativeSnapshotsAreNotAppendedTwice(t *testing.T) {
	m := newDeltaTestModel()
	m.handleEvent(deltaFrame(1, "one", "one", false))
	m.handleEvent(deltaFrame(2, " two", "one two", false))
	wantReply(t, m, "one two")
}

func TestDeltaReplace(t *testing.T) {
	m := newDeltaTestModel()
	m.handleEvent(deltaFrame(1, "one", "one", false))
	m.handleEvent(deltaFrame(2, "three", "", true))
	wantReply(t, m, "three")
	m.handleEvent(deltaFrame(3, "", "", true))
	wantReply(t, m, "")
	m.handleEvent(deltaFrame(4, "four", "", false))
	wantReply(t, m, "four")
}

func TestDeltaWithoutBaseIsNotShown(t *testing.T) {
	m := newDeltaTestModel()
	m.handleEvent(deltaFrame(1, " w02", "", false))
	wantReply(t, m, "")

	empty := newTestChatModel()
	empty.handleEvent(deltaFrame(1, " w02", "", false))
	if len(empty.messages) != 0 {
		t.Errorf("messages = %+v, want none", empty.messages)
	}
}

func TestDeltaStopsAtLostEventUntilSnapshot(t *testing.T) {
	m := newDeltaTestModel()
	m.handleEvent(deltaFrame(1, "one", "one", false))
	m.handleEvent(deltaFrame(3, " three", "", false))
	m.handleEvent(deltaFrame(4, " four", "", false))
	wantReply(t, m, "one")

	m.handleEvent(deltaFrame(5, " five", "one two three four five", false))
	m.handleEvent(deltaFrame(6, " six", "", false))
	wantReply(t, m, "one two three four five six")
}

func TestDeltaSnapshotAfterReconnectMovesReply(t *testing.T) {
	m := newDeltaTestModel()
	m.handleEvent(deltaFrame(7, "one", "one", false))
	m.appendMessage(chatMessage{role: "system", content: "Reconnected to gateway."})

	// A new connection numbers its events from the start again.
	m.handleEvent(deltaFrame(1, " three", "one two three", false))
	m.handleEvent(deltaFrame(2, " four", "", false))

	wantReply(t, m, "one two three four")
	if last := m.messages[len(m.messages)-1]; last.role != "assistant" || !last.streaming {
		t.Errorf("last row = %+v, want the streaming reply", last)
	}
}

func TestDeltaAppliedWhileAnotherViewIsOpen(t *testing.T) {
	chat := newDeltaTestModel()
	chat.handleEvent(deltaFrame(1, "one", "one", false))
	app := AppModel{state: viewConfig, chatModel: *chat}

	seq := int64(2)
	for _, ev := range []protocol.Event{
		{EventName: "tick", Seq: &seq},
		deltaFrame(3, " two", "", false),
	} {
		updated, _ := app.Update(GatewayEventMsg(ev))
		app = updated.(AppModel)
	}
	app.state = viewChat
	updated, _ := app.Update(GatewayEventMsg(deltaFrame(4, " three", "", false)))
	app = updated.(AppModel)

	wantReply(t, &app.chatModel, "one two three")
}
