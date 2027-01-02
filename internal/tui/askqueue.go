package tui

import (
	"encoding/json"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/a3tai/openclaw-go/protocol"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

// The chat can be blocked on several questions at once. m.ask is the one on
// screen and m.askQueue holds the rest in arrival order; everything that adds
// or removes a question goes through here so none is replaced or lost.

// askKeyHold is how long answer keys are swallowed after a question appears
// under the user's fingers, so a keystroke meant for something else cannot
// answer it.
const askKeyHold = 500 * time.Millisecond

// isAskTraffic reports the messages that raise, answer or withdraw a
// question.
func isAskTraffic(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case askAnsweredMsg, asksLoadedMsg, approvalsLoadedMsg, approvalResolvedMsg, approvalExpiredMsg,
		questionsLoadedMsg, formSentMsg, formPasteMsg:
		return true
	case GatewayEventMsg:
		ev := protocol.Event(msg)
		if _, ok := backend.DecodeApprovalEvent(ev); ok {
			return true
		}
		if _, ok := backend.DecodeQuestionEvent(ev); ok {
			return true
		}
		if ev.EventName != protocol.EventAgent {
			return false
		}
		var agentEv protocol.AgentEvent
		return json.Unmarshal(ev.Payload, &agentEv) == nil && agentEv.Stream == "ask"
	}
	return false
}

// sameAs reports whether two entries are the same question.
func (a *pendingAsk) sameAs(b *pendingAsk) bool {
	if a.approval != nil || b.approval != nil {
		return a.approval != nil && b.approval != nil && a.approval.ID == b.approval.ID
	}
	if a.form != nil || b.form != nil {
		return a.form != nil && b.form != nil && a.kind == b.kind && a.requestID == b.requestID
	}
	// A restored approval has no token until its open request is seen again.
	return a.requestID == b.requestID && (a.requestID != "" || a.token == b.token)
}

// holdsAsk reports whether p is on screen or waiting.
func (m *chatModel) holdsAsk(p *pendingAsk) bool {
	return m.ask != nil && m.ask.sameAs(p) || slices.ContainsFunc(m.askQueue, p.sameAs)
}

// enqueueAsk shows p, or puts it behind the question already on screen. A
// repeat of a question already held updates it where it is.
func (m *chatModel) enqueueAsk(p *pendingAsk) {
	held := append([]*pendingAsk{}, m.askQueue...)
	if m.ask != nil {
		held = append(held, m.ask)
	}
	for _, have := range held {
		if have.sameAs(p) {
			p.holdUntil = have.holdUntil
			if have.form != nil {
				p.form = have.form // keeps what has been answered so far
			}
			if p.deadline.IsZero() {
				p.deadline = have.deadline
			}
			*have = *p
			return
		}
	}
	if m.ask != nil {
		m.askQueue = append(m.askQueue, p)
		return
	}
	// A gateway approval or question can arrive at any moment; hold its keys.
	if p.approval != nil || p.form != nil {
		p.holdUntil = time.Now().Add(askKeyHold)
	}
	m.ask = p
	m.spillAsk()
}

// showNextAsk promotes the oldest waiting question once the screen is free.
func (m *chatModel) showNextAsk() {
	if m.ask != nil || len(m.askQueue) == 0 {
		return
	}
	m.ask, m.askQueue = m.askQueue[0], m.askQueue[1:]
	m.ask.holdUntil = time.Now().Add(askKeyHold)
	m.spillAsk()
}

// requeueAsk puts p back on screen, ahead of whatever replaced it.
func (m *chatModel) requeueAsk(p *pendingAsk) {
	if m.ask != nil {
		m.askQueue = slices.Insert(m.askQueue, 0, m.ask)
	}
	p.holdUntil = time.Now().Add(askKeyHold)
	m.ask = p
	m.spillAsk()
}

// removeAsks withdraws every matching question without answering it, and
// returns the one that was on screen, if it matched.
func (m *chatModel) removeAsks(match func(*pendingAsk) bool) *pendingAsk {
	m.askQueue = slices.DeleteFunc(m.askQueue, match)
	if m.ask == nil || !match(m.ask) {
		return nil
	}
	shown := m.ask
	m.ask = nil
	m.showNextAsk()
	return shown
}

// insertNote adds a row above the live tail, so that the streaming reply or
// the pending command row stays last, which is where their updates land.
func (m *chatModel) insertNote(msg chatMessage) {
	msg.gen = m.gen
	at := len(m.messages)
	if at > 0 && isLiveRow(m.messages[at-1]) {
		at--
	}
	m.messages = slices.Insert(m.messages, at, msg)
}

func isLiveRow(msg chatMessage) bool {
	return msg.role == "assistant" && msg.streaming || isPendingExecRow(msg)
}

func isPendingExecRow(msg chatMessage) bool {
	return msg.role == "system" && (msg.content == "running..." || msg.content == "running on gateway...")
}

// holdAsk restarts the key hold on the question on screen.
func (m *chatModel) holdAsk() { m.ask.holdUntil = time.Now().Add(askKeyHold) }
