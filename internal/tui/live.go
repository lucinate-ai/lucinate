package tui

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/a3tai/openclaw-go/protocol"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

// Live updates: the open session can be changed by other clients, scheduled
// jobs and channels. Their events are only triggers; the transcript is always
// rebuilt from chat.history so it cannot drift from what a reload would show.

const (
	eventSessionMessage  = "session.message"
	eventSessionsChanged = "sessions.changed"

	// liveSyncDelay gathers a burst of events into one history read.
	liveSyncDelay = 250 * time.Millisecond
	// liveBusyRetry is how long a read waits for a turn in flight.
	liveBusyRetry = time.Second
)

// liveSubscribedMsg reports the outcome of subscribing to session events.
type liveSubscribedMsg struct {
	sessionKey string
	err        error
}

// liveSyncMsg is the delayed request to read history. Only the newest seq acts.
type liveSyncMsg struct {
	sessionKey string
	seq        uint64
}

// liveHistoryMsg carries the history read for a liveSyncMsg. gen is the
// chatModel.gen at issue time, so a read overtaken by a turn is discarded.
type liveHistoryMsg struct {
	sessionKey string
	seq        uint64
	gen        uint64
	messages   []chatMessage
	err        error
}

func (m *chatModel) liveBackend() (backend.LiveSessionBackend, bool) {
	if m.transcript || m.sessionKey == "" {
		return nil, false
	}
	live, ok := m.backend.(backend.LiveSessionBackend)
	return live, ok
}

func (m *chatModel) subscribeSessionEvents() tea.Cmd {
	live, ok := m.liveBackend()
	if !ok {
		return nil
	}
	sessionKey := m.sessionKey
	return func() tea.Msg {
		return liveSubscribedMsg{sessionKey: sessionKey, err: live.SubscribeSessionEvents(context.Background())}
	}
}

// scheduleLiveSync arranges a history read, superseding any still pending.
func (m *chatModel) scheduleLiveSync() tea.Cmd {
	if _, ok := m.liveBackend(); !ok {
		return nil
	}
	m.liveSeq++
	return m.liveSyncAfter(liveSyncDelay)
}

func (m *chatModel) liveSyncAfter(delay time.Duration) tea.Cmd {
	msg := liveSyncMsg{sessionKey: m.sessionKey, seq: m.liveSeq}
	return tea.Tick(delay, func(time.Time) tea.Msg { return msg })
}

func (m *chatModel) liveBusy() bool {
	return m.sending || m.historyLoading || m.hasStreamingMessage()
}

func (m *chatModel) handleLiveMsg(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case liveSubscribedMsg:
		if msg.sessionKey != m.sessionKey {
			return nil
		}
		if msg.err != nil {
			slog.Warn("session events unavailable", "err", msg.err)
			m.notify("Live updates are unavailable on this connection.")
			m.updateViewport()
			return nil
		}
		// Anything added before the subscription took effect, including
		// while disconnected, is only in history.
		return m.scheduleLiveSync()

	case liveSyncMsg:
		if msg.sessionKey != m.sessionKey || msg.seq != m.liveSeq {
			return nil
		}
		if m.liveBusy() {
			return m.liveSyncAfter(liveBusyRetry)
		}
		b, renderer, limit, gen := m.backend, m.renderer, m.historyLimit, m.gen
		return func() tea.Msg {
			msgs, err := fetchHistory(b, msg.sessionKey, renderer, limit)
			return liveHistoryMsg{sessionKey: msg.sessionKey, seq: msg.seq, gen: gen, messages: msgs, err: err}
		}

	case liveHistoryMsg:
		if msg.sessionKey != m.sessionKey || msg.seq != m.liveSeq {
			return nil
		}
		if msg.err != nil {
			slog.Debug("live history read failed", "err", msg.err)
			return nil
		}
		if m.liveBusy() || msg.gen != m.gen {
			return m.scheduleLiveSync()
		}
		if !m.mergeLiveHistory(msg.messages) {
			return nil
		}
		m.recordCanonical(msg.messages)
		m.applyLayout()
		m.updateViewport()
		return tea.Batch(m.loadStats(), m.loadContextUsage())
	}
	return nil
}

// handleSessionEvent reacts to a session.message or sessions.changed event
// that handleEvent has already matched against the open session.
func (m *chatModel) handleSessionEvent(ev protocol.Event) tea.Cmd {
	var p struct {
		SessionKey    string   `json:"sessionKey"`
		Model         string   `json:"model"`
		ModelProvider string   `json:"modelProvider"`
		ActiveRunIDs  []string `json:"activeRunIds"`
	}
	// Events without a session key invalidate the session list, not this chat.
	if err := json.Unmarshal(ev.Payload, &p); err != nil || p.SessionKey == "" {
		return nil
	}
	if _, ok := m.liveBackend(); !ok {
		return nil
	}
	var usage tea.Cmd
	if ev.EventName == eventSessionsChanged {
		if m.applyRemoteModel(p.ModelProvider, p.Model) {
			// The context window belongs to the model.
			usage = m.loadContextUsage()
		}
		// A running session reports many changes; its new content arrives
		// as session.message, and its end as a change with no active run.
		if len(p.ActiveRunIDs) > 0 {
			return usage
		}
	}
	return tea.Batch(usage, m.scheduleLiveSync())
}

// applyRemoteModel updates the header's model, keeping the current spelling
// when it already names the same model.
func (m *chatModel) applyRemoteModel(provider, model string) bool {
	if model == "" {
		return false
	}
	ref := model
	if provider != "" && !strings.HasPrefix(model, provider+"/") {
		ref = provider + "/" + model
	}
	if m.modelID == ref || m.modelID == model {
		return false
	}
	m.modelID = ref
	return true
}

// isForeignRun reports whether a chat or tool event belongs to a run this
// client did not start. A send folded into a run already in progress ends with
// no reply of its own and clears ownRunID; while its placeholder waits, the
// client adopts the run that carries the reply.
func (m *chatModel) isForeignRun(runID string) bool {
	if _, ok := m.liveBackend(); !ok || runID == "" || runID == m.runID || runID == m.ownRunID {
		return false
	}
	return !m.sending || m.ownRunID != "" || !m.hasStreamingMessage()
}

// isLocalRow reports whether a row exists only in this client, so a history
// read would not bring it back.
func isLocalRow(msg chatMessage) bool {
	switch msg.role {
	case "user":
		return false
	case "assistant":
		return msg.errMsg != ""
	}
	return true
}

func rowText(msg chatMessage) string {
	if msg.raw != "" {
		return strings.TrimSpace(msg.raw)
	}
	return strings.TrimSpace(msg.content)
}

// mergeLiveHistory replaces the conversation rows with server while keeping
// local rows, each after the conversation row it followed. Unlike
// mergeHistoryRefresh it has no turn boundary: the user did not cause this
// refresh, so nothing they are reading may disappear. It reports whether the
// transcript changed.
func (m *chatModel) mergeLiveHistory(server []chatMessage) bool {
	first := slices.IndexFunc(m.messages, func(msg chatMessage) bool { return !isLocalRow(msg) })
	if first < 0 {
		first = len(m.messages)
	}

	// Walk both lists from the end, matching conversation rows in order.
	// after[j] holds the local rows that follow server[j]; rows whose
	// predecessor has gone move back to the nearest one that survives.
	after := make(map[int][]chatMessage)
	var pending []chatMessage
	next := len(server) - 1
	for i := len(m.messages) - 1; i >= first; i-- {
		row := m.messages[i]
		if isLocalRow(row) {
			pending = append(pending, row)
			continue
		}
		for j := next; j >= 0; j-- {
			if server[j].role != row.role || rowText(server[j]) != rowText(row) {
				continue
			}
			slices.Reverse(pending)
			after[j] = append(pending, after[j]...)
			pending = nil
			next = j - 1
			break
		}
	}

	// A stored reply that has gone means a reset; a transcript holding only a
	// failed send was never stored in the first place.
	reset := len(server) == 0 && slices.ContainsFunc(m.messages, func(msg chatMessage) bool {
		return msg.role == "assistant" && msg.errMsg == ""
	})

	merged := slices.Clone(m.messages[:first])
	if !reset {
		slices.Reverse(pending)
		merged = append(merged, pending...)
	}
	for j, msg := range server {
		merged = append(merged, msg)
		merged = append(merged, after[j]...)
	}

	same := slices.EqualFunc(m.messages, merged, func(a, b chatMessage) bool {
		return a.role == b.role && a.errMsg == b.errMsg && a.thinking == b.thinking && rowText(a) == rowText(b)
	})
	if same {
		return false
	}
	m.messages = merged
	if reset {
		m.appendMessage(chatMessage{role: "system", content: "Session was reset."})
	}
	return true
}
