package tui

import (
	"encoding/json"
	"log/slog"

	"github.com/a3tai/openclaw-go/protocol"
)

// applyDelta folds one chat delta into the transcript and reports whether it
// changed anything.
//
// A frame with `message` is a full snapshot of the reply: older gateways and the
// other backends send one every time, newer OpenClaw gateways only on the first
// frame a connection receives for a run. Other frames carry `deltaText`, an
// append (or, with `replace`, the whole new text).
func (m *chatModel) applyDelta(chatEv protocol.ChatEvent, payload json.RawMessage) bool {
	var frame struct {
		DeltaText *string `json:"deltaText"`
		Replace   bool    `json:"replace"`
	}
	_ = json.Unmarshal(payload, &frame) // the payload already parsed as a ChatEvent

	live := m.liveReplyIndex(chatEv.RunID)
	var text string
	switch {
	case len(chatEv.Message) > 0 && string(chatEv.Message) != "null":
		text = extractTextFromMessage(chatEv.Message)
		if text == "" && !frame.Replace {
			return false
		}
	case frame.DeltaText == nil:
		return false
	case frame.Replace:
		text = *frame.DeltaText
	default:
		// An append is only meaningful on top of everything before it; on
		// its own it would show the tail of a reply as the whole of it.
		if *frame.DeltaText == "" || live < 0 {
			return false
		}
		base := m.messages[live]
		if base.awaitingDelta || base.runID != chatEv.RunID || base.missedEvents {
			return false
		}
		text = base.content + *frame.DeltaText
	}
	slog.Debug("delta", "text", text)

	if live < 0 {
		if n := len(m.messages); n > 0 && m.messages[n-1].role == "assistant" {
			slog.Debug("delta ignored: already finalised")
			return false
		}
		m.appendMessage(chatMessage{role: "assistant", streaming: true})
		live = len(m.messages) - 1
	} else if live != len(m.messages)-1 {
		// Rows landed after the reply (a reconnect notice, command output).
		// Move it rather than start a second copy: final finishes the last row.
		row := m.messages[live]
		m.messages = append(m.messages[:live], m.messages[live+1:]...)
		m.appendMessage(row)
		live = len(m.messages) - 1
	}
	row := &m.messages[live]
	row.content = text
	row.runID = chatEv.RunID
	row.awaitingDelta = false
	row.missedEvents = false
	return true
}

// liveReplyIndex locates the row a delta for runID belongs to: that run's
// streaming reply wherever it sits, otherwise a streaming reply in last place
// (the placeholder added on send has no run yet). It returns -1 for neither.
func (m *chatModel) liveReplyIndex(runID string) int {
	for i := len(m.messages) - 1; i >= 0; i-- {
		row := m.messages[i]
		if row.role == "assistant" && row.streaming && runID != "" && row.runID == runID {
			return i
		}
	}
	if n := len(m.messages); n > 0 && m.messages[n-1].role == "assistant" && m.messages[n-1].streaming {
		return n - 1
	}
	return -1
}

// trackEventSeq notes the transport sequence of every gateway event, on screen
// or not. A jump means frames were lost (or the connection changed), so replies
// in progress can no longer be appended to until a snapshot arrives.
func (m *chatModel) trackEventSeq(ev protocol.Event) {
	if ev.Seq == nil {
		return
	}
	if m.lastEventSeq != 0 && *ev.Seq != m.lastEventSeq+1 {
		for i := range m.messages {
			if m.messages[i].streaming {
				m.messages[i].missedEvents = true
			}
		}
	}
	m.lastEventSeq = *ev.Seq
}

// observeHiddenEvent keeps a streaming reply current while another view is
// open. Only deltas are applied, as they start no follow-up work whose result
// that view would swallow.
func (m *chatModel) observeHiddenEvent(ev protocol.Event) {
	m.trackEventSeq(ev)
	if ev.EventName != protocol.EventChat {
		return
	}
	if !eventBelongsToSession(extractEventSessionKey(ev.Payload), m.sessionKey, m.agentID) {
		return
	}
	var chatEv protocol.ChatEvent
	if json.Unmarshal(ev.Payload, &chatEv) != nil || chatEv.State != "delta" || m.finalisedRuns.contains(chatEv.RunID) {
		return
	}
	// Only an existing reply is updated; a new one would need its spinner.
	if m.liveReplyIndex(chatEv.RunID) >= 0 && m.applyDelta(chatEv, ev.Payload) {
		m.updateViewport()
	}
}
