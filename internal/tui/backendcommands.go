package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/a3tai/openclaw-go/protocol"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

// Slash commands the backend provides: listing them, forwarding the ones
// the user types, and settling each reply however it arrives.

const (
	// backendCommandTimeout bounds a command whose reply comes back in the
	// RPC itself; some, such as a context compression, take minutes.
	backendCommandTimeout = 10 * time.Minute
	// backendCommandListTimeout bounds reading the catalogue, which input
	// can be waiting on.
	backendCommandListTimeout = 30 * time.Second
)

// eventChatSideResult carries the answer to a side question, which the
// gateway keeps out of the run's final chat event.
const eventChatSideResult = "chat.side_result"

// pendingBackendCommand is a forwarded command still awaiting its reply.
type pendingBackendCommand struct {
	line string
	// id matches the RPC result to this command.
	id string
	// runID matches chat events. It is set before the command is sent,
	// because the terminal event can be processed before the
	// acknowledgement.
	runID string
	// streamed is set once the run produced a delta, after which the turn
	// finalises like any other.
	streamed bool
	cancel   context.CancelFunc
}

// backendCommandsMsg delivers a catalogue listing. line is the input
// waiting on it, or "" for a background load.
type backendCommandsMsg struct {
	sessionKey string
	line       string
	commands   []backend.Command
	err        error
}

// backendCommandResultMsg delivers what RunCommand returned.
type backendCommandResultMsg struct {
	id     string
	result *backend.CommandResult
	err    error
}

// commandToken is the lower-cased first word of a command line.
func commandToken(line string) string {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ""
	}
	return strings.ToLower(fields[0])
}

// ownsSlashToken reports whether a built-in or local skill claims token,
// which keeps the backend's command of the same name out of reach.
func (m *chatModel) ownsSlashToken(token string) bool {
	token = strings.ToLower(token)
	if slices.Contains(slashCommands, token) {
		return true
	}
	return slices.ContainsFunc(m.skills, func(s agentSkill) bool {
		return strings.EqualFold("/"+s.Name, token)
	})
}

// hasBackendCommand reports whether token names, or aliases, a command the
// backend advertises.
func (m *chatModel) hasBackendCommand(token string) bool {
	if m.ownsSlashToken(token) {
		return false
	}
	matches := func(name string) bool { return strings.EqualFold(name, token) }
	return slices.ContainsFunc(m.backendCommands, func(c backend.Command) bool {
		return matches(c.Name) || slices.ContainsFunc(c.Aliases, matches)
	})
}

// listedBackendCommands returns the advertised commands whose names no
// built-in or local skill claims.
func (m *chatModel) listedBackendCommands() []backend.Command {
	var out []backend.Command
	seen := map[string]bool{}
	for _, c := range m.backendCommands {
		name := strings.ToLower(c.Name)
		if seen[name] || m.ownsSlashToken(name) {
			continue
		}
		seen[name] = true
		out = append(out, c)
	}
	return out
}

// matchingBackendCommands returns the completion candidates for prefix.
func (m *chatModel) matchingBackendCommands(prefix string) []string {
	lower := strings.ToLower(prefix)
	var out []string
	for _, c := range m.listedBackendCommands() {
		if name := strings.ToLower(c.Name); strings.HasPrefix(name, lower) {
			out = append(out, name)
		}
	}
	return out
}

// backendCommandHelp is the /help section listing the backend's commands.
func (m *chatModel) backendCommandHelp() string {
	commands := m.listedBackendCommands()
	if len(commands) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\nBackend commands:")
	for _, c := range commands {
		b.WriteString("\n" + c.Name)
		if description := strings.Join(strings.Fields(c.Description), " "); description != "" {
			b.WriteString(" — " + description)
		}
	}
	return b.String()
}

// loadBackendCommands reads the catalogue. It is a nil cmd on backends
// without commands of their own.
func (m chatModel) loadBackendCommands(line string) tea.Cmd {
	b, ok := m.backend.(backend.CommandBackend)
	if !ok {
		return nil
	}
	agentID, sessionKey := m.agentID, m.sessionKey
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), backendCommandListTimeout)
		defer cancel()
		commands, err := b.Commands(ctx, agentID, sessionKey)
		return backendCommandsMsg{sessionKey: sessionKey, line: line, commands: commands, err: err}
	}
}

// handleBackendCommands stores a listing and, when input was waiting on
// it, forwards that input or reports it unknown.
func (m *chatModel) handleBackendCommands(msg backendCommandsMsg) tea.Cmd {
	if msg.sessionKey != m.sessionKey {
		return nil
	}
	if msg.err != nil {
		slog.Debug("list backend commands failed", "err", msg.err)
	} else {
		m.backendCommands = msg.commands
	}
	if msg.line == "" {
		return nil
	}
	token := commandToken(msg.line)
	if m.hasBackendCommand(token) {
		return m.submitBackendCommand(msg.line)
	}
	errMsg := fmt.Sprintf("unknown command: %s (try /help)", token)
	if msg.err != nil {
		errMsg += fmt.Sprintf("\ncould not list backend commands: %v", msg.err)
	}
	m.appendMessage(chatMessage{role: "system", errMsg: errMsg})
	m.updateViewport()
	return nil
}

// submitBackendCommand forwards line now, or queues it behind the running
// turn.
func (m *chatModel) submitBackendCommand(line string) tea.Cmd {
	if m.sending {
		m.pendingMessages = append(m.pendingMessages, line)
		m.applyLayout()
		m.updateViewport()
		m.viewport.GotoBottom()
		return nil
	}
	return m.startBackendCommand(line)
}

// startBackendCommand shows the typed line with a pending reply and sends
// it to the backend.
func (m *chatModel) startBackendCommand(line string) tea.Cmd {
	b, ok := m.backend.(backend.CommandBackend)
	if !ok {
		return nil
	}
	m.appendMessage(chatMessage{role: "user", content: line})
	m.resetToolActivity()
	m.appendMessage(chatMessage{role: "assistant", streaming: true, awaitingDelta: true})
	m.sending = true
	m.updateViewport()
	m.viewport.GotoBottom()

	id := fmt.Sprintf("lucinate-%d", time.Now().UnixNano())
	ctx, cancel := context.WithTimeout(context.Background(), backendCommandTimeout)
	m.command = &pendingBackendCommand{line: line, id: id, runID: id, cancel: cancel}
	sessionKey := m.sessionKey
	run := func() tea.Msg {
		defer cancel()
		result, err := b.RunCommand(ctx, sessionKey, line, id)
		return backendCommandResultMsg{id: id, result: result, err: err}
	}
	return tea.Batch(run, m.ensureSpinnerTicking())
}

// handleBackendCommandResult applies what RunCommand returned: either the
// run whose events carry the reply, or the reply itself.
func (m *chatModel) handleBackendCommandResult(msg backendCommandResultMsg) tea.Cmd {
	// A command already settled by its events, or cancelled, has nothing
	// left to apply.
	if m.command == nil || m.command.id != msg.id {
		return nil
	}
	if msg.err != nil {
		m.replaceCommandPlaceholder(chatMessage{
			role:   "system",
			errMsg: fmt.Sprintf("%s failed: %v", commandToken(m.command.line), msg.err),
		})
		return m.settleBackendCommand()
	}
	result := msg.result
	if result.RunID != "" {
		m.runID = result.RunID
		m.command.runID = result.RunID
		return nil
	}

	var rows []chatMessage
	if result.Notice != "" {
		rows = append(rows, chatMessage{role: "system", content: result.Notice})
	}
	switch {
	case result.Prompt != "":
		// The command becomes an ordinary turn under the typed line.
		m.command = nil
		m.replaceCommandPlaceholder(append(rows, chatMessage{role: "assistant", streaming: true, awaitingDelta: true})...)
		m.updateViewport()
		return tea.Batch(m.sendMessage(result.Prompt), m.ensureSpinnerTicking())
	case result.Prefill != "":
		if m.textarea.Value() == "" {
			setTextareaToValueWithCursor(&m.textarea, result.Prefill, len(result.Prefill))
		} else {
			rows = append(rows, chatMessage{role: "system", content: result.Prefill})
		}
	case result.Output != "":
		rows = append(rows, chatMessage{role: "system", content: result.Output})
	case result.Notice == "":
		rows = append(rows, chatMessage{role: "system", content: "(no output)"})
	}
	m.replaceCommandPlaceholder(rows...)
	return m.settleBackendCommand()
}

// handleBackendCommandEvent settles a command from the terminal chat event
// of a run that streamed nothing. handled is false for every other event,
// which takes the ordinary turn path.
func (m *chatModel) handleBackendCommandEvent(ev protocol.ChatEvent) (handled bool, cmd tea.Cmd) {
	if m.command == nil || m.command.streamed || ev.RunID != m.command.runID {
		return false, nil
	}
	var reply chatMessage
	switch ev.State {
	case "final":
		text := extractTextFromMessage(ev.Message)
		if text == "" {
			// The run is left open: a side result can follow its final,
			// and should the gateway stream under it after all, that
			// reply is still shown.
			m.replaceCommandPlaceholder(chatMessage{role: "system", content: "(no reply)", emptyRunID: ev.RunID})
			return true, m.settleBackendCommand()
		}
		reply = chatMessage{role: "assistant", content: text}
		m.finalisedRuns.add(ev.RunID)
	case "error":
		errMsg := ev.ErrorMessage
		if errMsg == "" {
			errMsg = "gateway returned an error"
		}
		reply = chatMessage{role: "system", errMsg: errMsg}
		m.finalisedRuns.add(ev.RunID)
	case "aborted":
		reply = chatMessage{role: "system", content: "[aborted]"}
		m.finalisedRuns.add(ev.RunID)
	default:
		return false, nil
	}
	m.replaceCommandPlaceholder(reply)
	return true, m.settleBackendCommand()
}

// handleSideResult shows the answer of a forwarded side question. The
// run's own final event carries no message and can arrive on either side
// of this one.
func (m *chatModel) handleSideResult(ev protocol.Event) tea.Cmd {
	var side struct {
		RunID   string `json:"runId"`
		Text    string `json:"text"`
		IsError bool   `json:"isError"`
	}
	if err := json.Unmarshal(ev.Payload, &side); err != nil {
		slog.Debug("side result parse error", "err", err)
		return nil
	}
	reply := chatMessage{role: "assistant", content: side.Text}
	if side.IsError {
		reply = chatMessage{role: "system", errMsg: side.Text}
	}
	if m.command != nil && side.RunID == m.command.runID {
		m.finalisedRuns.add(side.RunID)
		m.replaceCommandPlaceholder(reply)
		return m.settleBackendCommand()
	}
	for i := len(m.messages) - 1; i >= 0; i-- {
		if side.RunID != "" && m.messages[i].emptyRunID == side.RunID {
			reply.gen = m.messages[i].gen
			m.messages[i] = reply
			m.updateViewport()
			break
		}
	}
	return nil
}

// settleBackendCommand ends the pending command and moves on to whatever
// is queued. History is deliberately not refreshed: a gateway can send
// the requester private text live and keep a redacted copy, which would
// replace the reply before it has been read.
func (m *chatModel) settleBackendCommand() tea.Cmd {
	m.command = nil
	m.runID = ""
	m.bumpGen()
	// A command can change the model or compact the session.
	cmds := []tea.Cmd{m.loadStats(), m.loadContextUsage()}
	if cmd := m.drainQueueSkipRefresh(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	if !m.sending {
		if cmd := m.maybeAdvanceRoutine(); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	m.applyLayout()
	m.updateViewport()
	return tea.Batch(cmds...)
}

// abandonBackendCommand forgets a pending command without waiting for it.
func (m *chatModel) abandonBackendCommand(rows ...chatMessage) {
	if m.command == nil {
		return
	}
	m.command.cancel()
	m.finalisedRuns.add(m.command.runID)
	m.replaceCommandPlaceholder(rows...)
	m.command = nil
}

// replaceCommandPlaceholder swaps the pending reply for rows. It searches
// backwards because commands handled locally may have added rows after it.
func (m *chatModel) replaceCommandPlaceholder(rows ...chatMessage) {
	for i := len(m.messages) - 1; i >= 0; i-- {
		row := m.messages[i]
		if row.role == "assistant" && row.streaming && row.awaitingDelta {
			for j := range rows {
				rows[j].gen = row.gen
			}
			m.messages = slices.Replace(m.messages, i, i+1, rows...)
			return
		}
	}
	for _, row := range rows {
		m.appendMessage(row)
	}
}
