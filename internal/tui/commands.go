package tui

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/a3tai/openclaw-go/protocol"
	tea "charm.land/bubbletea/v2"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/config"
	"github.com/lucinate-ai/lucinate/internal/routines"
)

// pendingConfirmation holds a deferred action awaiting user confirmation.
//
// runningStatus, when non-empty, is appended as a pending system row
// after the user confirms — the renderer animates a spinner glyph next
// to it so the user sees that something is in flight (used by /compact
// and /reset, whose actions can take seconds against slower backends).
// The handler that consumes the action's result is responsible for
// flipping the pending flag off and replacing the placeholder content
// with the final outcome message.
type pendingConfirmation struct {
	prompt        string
	runningStatus string
	action        func() tea.Cmd
}

// pendingNavConfirm queues a y/n prompt that gates a navigation command.
// Queued by gateNavigation when a slash command would leave the current
// chat and lose work the user can't get back — an active routine (any
// nav that strands or replaces the chat model cancels it) and/or queued
// messages (navs that replace the chat model wholesale drop the send
// queue). On y, endRoutine runs synchronously (closing the log), the
// queue is cleared, and `nav` fires; on anything else, the prompt is
// dismissed and nothing is lost.
type pendingNavConfirm struct {
	prompt string
	nav    tea.Cmd
}

// slashCommands is the list of available slash commands for autocomplete.
// Ordering breaks ties only for the inline ghost-hint and the legacy
// completeSlashCommand callers — "/agents" appears before "/agent" so the
// hint surfaces the picker first, "/model" before "/models" likewise.
// Tab now extends to the longest common prefix and the completion menu
// shows every candidate, so the curated order no longer rules Tab.
var slashCommands = []string{"/agents", "/agent", "/cancel", "/clear", "/commands", "/compact", "/config", "/connections", "/crons", "/cron", "/exit", "/export", "/help", "/header", "/model", "/models", "/mouse", "/quit", "/record", "/reset", "/routines", "/routine", "/rooms", "/sessions", "/settings", "/skills", "/stats", "/status", "/think"}

// thinkingLevels is the ordered list of valid thinking levels.
var thinkingLevels = []string{"off", "minimal", "low", "medium", "high"}

// helpBody is the static body of the /help and /commands output. Kept as a
// raw string literal (one command per line) so the list stays readable and
// easy to amend; the /skills hint is appended at render time when skills
// are loaded.
const helpBody = `/quit, /exit — quit lucinate
/agents — return to agent picker
/agent <name> — switch agent directly
/cancel — cancel the current response (also: Esc)
/clear — clear chat display
/compact — compact session context
/settings — open settings (also: /config)
/connections — switch gateway connection
/crons — list and manage cron jobs (use /crons all for global)
/cron <job name> — run a named cron job now (asks to confirm)
/export — write the current session's canonical history to a transcript file (/export routine opens the routine form prefilled with the user prompts)
/header — show current chat header colour
/header <hex> — set chat header background to a hex colour (e.g. #112233 or #F0C)
/header reset — restore the default header colour
/model — open model picker (filter as you type)
/model <name> — switch model directly
/models — alias for /model
/mouse on|off — mouse capture (on, the default: wheel scrolls history, drag selects & copies; off: native terminal selection)
/record on|off — toggle live transcript capture for this session (bare /record shows state)
/reset — delete session and start fresh
/routines — manage saved routines
/routine <name> — start a named routine
/rooms — browse and open Hermes rooms
/sessions — browse and restore previous sessions
/stats — show session statistics
/status — show backend, endpoint, auth, versions, and local session stats
/skills — list available agent skills
/think — show current thinking level
/think <level> — set thinking level (off/minimal/low/medium/high)
/help — show this help

!<command> — run command locally
!!<command> — run command on gateway host`

// findSlashTokenAt locates the slash-prefixed token whose end coincides with
// the cursor at byteOffset in value. Returns ok=false when the cursor is not
// at the end of a slash token (e.g. mid-token, or no slash preceding the
// cursor without an intervening word boundary).
func findSlashTokenAt(value string, byteOffset int) (start int, prefix string, ok bool) {
	if byteOffset < 0 || byteOffset > len(value) {
		return 0, "", false
	}
	// Cursor must be at a token boundary: next byte must be EOF or whitespace.
	if byteOffset < len(value) && !isSpaceByte(value[byteOffset]) {
		return 0, "", false
	}
	// Walk backward over slash-token chars.
	i := byteOffset
	for i > 0 && isSlashTokenByte(value[i-1]) {
		i--
	}
	// We need a '/' immediately before the run of token chars.
	if i == 0 || value[i-1] != '/' {
		return 0, "", false
	}
	slashIdx := i - 1
	// The slash itself must be at BOF or preceded by whitespace.
	if slashIdx > 0 && !isSpaceByte(value[slashIdx-1]) {
		return 0, "", false
	}
	return slashIdx, value[slashIdx:byteOffset], true
}

// completeSlashCommand returns the first matching slash command for the given
// prefix, or "" if no match. Includes skill names as slash commands.
func (m *chatModel) completeSlashCommand(prefix string) string {
	lower := strings.ToLower(prefix)
	if lower == "/" {
		return "/commands"
	}
	for _, cmd := range slashCommands {
		if strings.HasPrefix(cmd, lower) {
			return cmd
		}
	}
	for _, s := range m.skills {
		cmd := "/" + strings.ToLower(s.Name)
		if strings.HasPrefix(cmd, lower) {
			return cmd
		}
	}
	return ""
}

// findAgentArgAt detects whether the cursor sits at the end of the argument
// of `/agent <name>` on the current line. Returns the byte offset where the
// argument starts and what the user has typed so far. Empty prefix is valid
// (cursor immediately after `/agent ` triggers a completion to the first
// known agent).
func findAgentArgAt(value string, byteOffset int) (start int, prefix string, ok bool) {
	if byteOffset < 0 || byteOffset > len(value) {
		return 0, "", false
	}
	// Cursor must be at end-of-line or end-of-value. Agent names may
	// contain spaces, so the whole tail of the line is the arg token.
	if byteOffset < len(value) && value[byteOffset] != '\n' {
		return 0, "", false
	}
	lineStart := byteOffset
	for lineStart > 0 && value[lineStart-1] != '\n' {
		lineStart--
	}
	const cmd = "/agent "
	if byteOffset-lineStart < len(cmd) {
		return 0, "", false
	}
	if !strings.EqualFold(value[lineStart:lineStart+len(cmd)], cmd) {
		return 0, "", false
	}
	argStart := lineStart + len(cmd)
	return argStart, value[argStart:byteOffset], true
}

// completeAgentName returns the first known agent name whose lowercased
// form starts with prefix, preserving the original casing.
func (m *chatModel) completeAgentName(prefix string) string {
	lower := strings.ToLower(prefix)
	for _, n := range m.agentNames {
		if strings.HasPrefix(strings.ToLower(n), lower) {
			return n
		}
	}
	return ""
}

// agentNameHint returns the completion hint for the argument of
// `/agent <name>` at the given cursor offset. Empty token/suffix when no
// hint applies (wrong context, agents not yet loaded, or no match).
func (m *chatModel) agentNameHint(value string, cursorByte int) (token, suffix string) {
	_, prefix, ok := findAgentArgAt(value, cursorByte)
	if !ok {
		return "", ""
	}
	match := m.completeAgentName(prefix)
	if match == "" || strings.EqualFold(match, prefix) {
		return "", ""
	}
	return prefix, match[len(prefix):]
}

// slashCommandHint returns the completion hint for the slash token at the
// given cursor byte offset. token is what the user has typed so far
// (including the leading '/'), suffix is the remainder that Tab would insert.
// Both are empty when no hint applies.
func (m *chatModel) slashCommandHint(value string, cursorByte int) (token, suffix string) {
	start, prefix, ok := findSlashTokenAt(value, cursorByte)
	if !ok {
		return "", ""
	}
	match := m.completeSlashCommand(prefix)
	if match == "" && strings.TrimSpace(value[:start]) == "" {
		if backendMatches := m.matchingBackendCommands(prefix); len(backendMatches) > 0 {
			match = backendMatches[0]
		}
	}
	if match == "" || match == strings.ToLower(prefix) {
		return "", ""
	}
	return prefix, match[len(prefix):]
}

// handleSlashCommand processes local slash commands. Returns (true, cmd) if
// the input was handled as a command, or (false, nil) if it should be sent
// to the gateway.
func (m *chatModel) handleSlashCommand(text string) (handled bool, cmd tea.Cmd) {
	command := strings.ToLower(strings.TrimSpace(text))
	switch command {
	case "/quit", "/exit":
		// Defer the exit policy to the AppModel: it knows whether to
		// tea.Quit, hand off to an exit-capable host, or report that
		// self-termination isn't possible. See requestExitMsg.
		return true, func() tea.Msg { return requestExitMsg{} }
	case "/agents":
		return true, m.gateNavigation("Switching agents", true, func() tea.Msg { return goBackMsg{} })
	// Bare /model opens the picker; /models is the plural alias kept for
	// muscle memory. Both build the same message, so there is one way for
	// the picker to be constructed. `/model <name>` is not matched here —
	// the switch tests the whole token, so it falls through to the
	// argument-bearing prefix check below.
	case "/model", "/models":
		sessionKey := m.sessionKey
		currentModelID := m.modelID
		return true, func() tea.Msg {
			return showModelPickerMsg{
				sessionKey:     sessionKey,
				currentModelID: currentModelID,
			}
		}
	case "/cancel":
		return true, m.cancelTurn()
	case "/clear":
		m.messages = nil
		m.updateViewport()
		return true, nil
	case "/compact":
		compact, ok := m.backend.(backend.CompactBackend)
		if !ok {
			m.appendMessage(chatMessage{
				role:   "system",
				errMsg: "/compact is not available on this connection",
			})
			m.updateViewport()
			return true, nil
		}
		sessionKey := m.sessionKey
		m.pendingConfirm = &pendingConfirmation{
			prompt:        "Compact session context? This summarises older messages to reduce token usage. (y/n)",
			runningStatus: "Compacting session...",
			action: func() tea.Cmd {
				return func() tea.Msg {
					err := compact.SessionCompact(context.Background(), sessionKey)
					return sessionCompactedMsg{err: err}
				}
			},
		}
		m.appendMessage(chatMessage{
			role:          "system",
			content:       m.pendingConfirm.prompt,
			confirmPrompt: true,
		})
		m.updateViewport()
		return true, nil
	case "/reset":
		b := m.backend
		sessionKey := m.sessionKey
		agentID := m.agentID
		m.pendingConfirm = &pendingConfirmation{
			prompt:        "Clear this session? This permanently deletes all messages and starts fresh. (y/n)",
			runningStatus: "Clearing session...",
			action: func() tea.Cmd {
				return func() tea.Msg {
					if err := b.SessionDelete(context.Background(), sessionKey); err != nil {
						return sessionClearedMsg{err: err}
					}
					// Create a new session to replace the deleted one.
					newKey, err := b.CreateSession(context.Background(), agentID, "")
					if err != nil {
						return sessionClearedMsg{err: err}
					}
					return sessionClearedMsg{err: nil, newSessionKey: newKey}
				}
			},
		}
		m.appendMessage(chatMessage{
			role:          "system",
			content:       m.pendingConfirm.prompt,
			confirmPrompt: true,
		})
		m.updateViewport()
		return true, nil
	case "/settings", "/config":
		// /settings is the primary command; /config is kept as a
		// backward-compatible alias.
		return true, func() tea.Msg { return showConfigMsg{} }
	case "/connections":
		return true, m.gateNavigation("Switching connections", true, func() tea.Msg { return showConnectionsMsg{} })
	case "/crons", "/crons all":
		if _, ok := m.backend.(backend.CronBackend); !ok {
			m.appendMessage(chatMessage{
				role:   "system",
				errMsg: "/crons is not available on this connection",
			})
			m.updateViewport()
			return true, nil
		}
		filterAgentID := m.agentID
		filterLabel := m.agentName
		if command == "/crons all" {
			filterAgentID = ""
			filterLabel = "all agents"
		}
		return true, m.gateNavigation("Opening crons", false, func() tea.Msg {
			return showCronsMsg{filterAgentID: filterAgentID, filterLabel: filterLabel}
		})
	case "/rooms":
		// Rooms are a gateway-level surface, offered only by a backend
		// that implements backend.RoomsBackend; say so on any other
		// connection rather than failing to dial.
		if _, ok := m.backend.(backend.RoomsBackend); !ok {
			m.appendMessage(chatMessage{
				role:   "system",
				errMsg: "/rooms is not available on this connection — rooms need a Hermes gateway",
			})
			m.updateViewport()
			return true, nil
		}
		return true, m.gateNavigation("Opening rooms", false, func() tea.Msg { return showRoomsMsg{} })
	case "/sessions":
		agentID := m.agentID
		agentName := m.agentName
		modelID := m.modelID
		sessionKey := m.sessionKey
		return true, m.gateNavigation("Opening sessions", false, func() tea.Msg {
			return showSessionsMsg{
				agentID:   agentID,
				agentName: agentName,
				modelID:   modelID,
				mainKey:   sessionKey,
			}
		})
	case "/help", "/commands":
		helpText := helpBody
		if len(m.skills) > 0 {
			helpText += fmt.Sprintf("\n\n%d agent skill(s) available — type /skills to list", len(m.skills))
		}
		helpText += m.backendCommandHelp()
		m.appendMessage(chatMessage{
			role:    "system",
			content: helpText,
		})
		m.updateViewport()
		return true, nil
	case "/stats":
		// /stats is served from UsageBackend. A backend without it says
		// so once instead of printing "loading" forever.
		if _, ok := m.backend.(backend.UsageBackend); !ok {
			m.appendMessage(chatMessage{
				role:   "system",
				errMsg: "/stats is not available on this connection",
			})
			m.updateViewport()
			return true, nil
		}
		if m.stats == nil {
			m.statsRequested = true
			m.appendMessage(chatMessage{role: "system", content: "Loading session stats…"})
			m.updateViewport()
			return true, m.loadStats()
		}
		m.appendMessage(chatMessage{role: "system", content: m.formatStatsTable()})
		m.updateViewport()
		return true, nil
	case "/status":
		status, ok := m.backend.(backend.StatusBackend)
		if !ok {
			m.appendMessage(chatMessage{
				role:   "system",
				errMsg: "/status is not available on this connection",
			})
			m.updateViewport()
			return true, nil
		}
		agentID := m.agentID
		sessionKey := m.sessionKey
		connName := m.connName
		return true, func() tea.Msg {
			bs, err := status.Status(context.Background(), agentID, sessionKey)
			return backendStatusMsg{status: bs, connName: connName, err: err}
		}

	case "/skills":
		if len(m.skills) == 0 {
			m.appendMessage(chatMessage{role: "system", content: "No agent skills found.\nPlace skills in <cwd>/.agents/skills/<name>/SKILL.md or ~/.agents/skills/<name>/SKILL.md"})
		} else {
			var lines []string
			for _, s := range m.skills {
				lines = append(lines, fmt.Sprintf("  /%s — %s", s.Name, s.Description))
			}
			m.appendMessage(chatMessage{
				role:    "system",
				content: "Available skills:\n" + strings.Join(lines, "\n"),
			})
		}
		m.updateViewport()
		return true, nil
	}

	// /agent with optional name argument.
	if command == "/agent" || strings.HasPrefix(command, "/agent ") {
		return m.handleAgentCommand(text)
	}

	// /routine <name> activates a routine; bare /routine is an error.
	if command == "/routine" || strings.HasPrefix(command, "/routine ") {
		return m.handleRoutineCommand(text)
	}

	// /routines opens the routines management view. While an active
	// routine is running, opening the manager would strand the in-flight
	// gateway events (routinesModel.Update doesn't consume them) so the
	// nav is gated.
	if command == "/routines" {
		return true, m.gateNavigation("Opening the routines manager", false, func() tea.Msg { return showRoutinesMsg{} })
	}

	// /model <name> switches directly. Bare /model is not tested here —
	// the switch above already matched it and opened the picker.
	if strings.HasPrefix(command, "/model ") {
		return m.handleModelCommand(text)
	}

	// /think with optional level argument.
	if command == "/think" || strings.HasPrefix(command, "/think ") {
		return m.handleThinkCommand(text)
	}

	// /record toggles transcript capture for the current session. Bare
	// /record reports state; /record on|off flips it.
	if command == "/record" || strings.HasPrefix(command, "/record ") {
		return m.handleRecordCommand(text)
	}

	// /header sets the chat header background colour. Bare /header
	// reports state; /header <hex> sets it; /header reset clears it.
	if command == "/header" || strings.HasPrefix(command, "/header ") {
		return m.handleHeaderCommand(text)
	}

	// /mouse toggles terminal mouse capture. Bare /mouse reports state;
	// /mouse on|off|toggle changes it.
	if command == "/mouse" || strings.HasPrefix(command, "/mouse ") {
		return m.handleMouseCommand(text)
	}

	// /export dumps the current canonical history to a transcript file
	// (or to a routine, with `/export routine`).
	if command == "/export" || strings.HasPrefix(command, "/export ") {
		return m.handleExportCommand(text)
	}

	// /cron <name> resolves a named gateway cron job and runs it after a
	// y/n confirmation. Bare /cron is an error; /crons (plural) is handled
	// by the switch above, so a "/cron " prefix never swallows it.
	if command == "/cron" || strings.HasPrefix(command, "/cron ") {
		return m.handleCronCommand(text)
	}

	// Slash-prefixed input that isn't a built-in: if the first token names a
	// known skill, delegate to the regular send path so expandSkillReferences
	// wraps it in a <local-agent-skill> envelope. Otherwise forward it when
	// the backend provides it, and emit an unknown-command error when not.
	if strings.HasPrefix(command, "/") {
		firstToken := command
		if idx := strings.IndexByte(command, ' '); idx >= 0 {
			firstToken = command[:idx]
		}
		name := strings.TrimPrefix(firstToken, "/")
		for _, s := range m.skills {
			if strings.EqualFold(s.Name, name) {
				return false, nil
			}
		}

		// A built-in typed with arguments it does not take stays local.
		token := commandToken(command)
		if _, ok := m.backend.(backend.CommandBackend); ok && !m.ownsSlashToken(token) {
			if m.hasBackendCommand(token) {
				return true, m.submitBackendCommand(text)
			}
			// The catalogue may still be loading or be out of date, so
			// read it again before calling the command unknown.
			return true, m.loadBackendCommands(text)
		}

		m.appendMessage(chatMessage{
			role:   "system",
			errMsg: fmt.Sprintf("unknown command: %s (try /help)", firstToken),
		})
		m.updateViewport()
		return true, nil
	}

	return false, nil
}

// handleAgentCommand handles `/agent` and `/agent <name>`. With no argument
// it returns to the agent picker (same as `/agents`). With a name it resolves
// the agent and creates a session, mirroring the picker selection path.
func (m *chatModel) handleAgentCommand(text string) (bool, tea.Cmd) {
	parts := strings.SplitN(strings.TrimSpace(text), " ", 2)
	if len(parts) == 1 || strings.TrimSpace(parts[1]) == "" {
		return true, m.gateNavigation("Switching agents", true, func() tea.Msg { return goBackMsg{} })
	}

	query := strings.ToLower(strings.TrimSpace(parts[1]))
	b := m.backend
	switchCmd := func() tea.Msg {
		ctx := context.Background()
		result, err := b.ListAgents(ctx)
		if err != nil {
			return agentSwitchFailedMsg{err: err}
		}
		var match *protocol.AgentSummary
		for i, a := range result.Agents {
			lowerName := strings.ToLower(a.Name)
			lowerID := strings.ToLower(a.ID)
			if lowerName == query || lowerID == query {
				match = &result.Agents[i]
				break
			}
			if match == nil && (strings.Contains(lowerName, query) || strings.Contains(lowerID, query)) {
				match = &result.Agents[i]
			}
		}
		if match == nil {
			return agentSwitchFailedMsg{err: fmt.Errorf("no agent matching %q", query)}
		}
		name := match.Name
		if name == "" {
			name = match.ID
		}
		modelID := ""
		if match.Model != nil {
			modelID = match.Model.Primary
		}
		// Land on the messaging conversation (e.g. a Telegram DM) the
		// user talks to this agent on; fall back to "main" when there
		// is none.
		createKey := "main"
		if msgKey := backend.PickMessagingSessionKey(ctx, b, match.ID); msgKey != "" {
			createKey = msgKey
		}
		key, err := b.CreateSession(ctx, match.ID, createKey)
		return sessionCreatedMsg{
			sessionKey: key,
			agentID:    match.ID,
			agentName:  name,
			modelID:    modelID,
			err:        err,
		}
	}
	return true, m.gateNavigation("Switching agents", true, switchCmd)
}

// handleCronCommand handles `/cron <name>`. Bare `/cron` is an error —
// `/crons` opens the browser. Because resolving a name to a job ID needs a
// CronsList round-trip, the work happens off the update loop: the returned
// command lists jobs, matches the query, and dispatches a cronResolveMsg
// that chatModel.Update turns into a confirmation prompt (or an error).
func (m *chatModel) handleCronCommand(text string) (bool, tea.Cmd) {
	cron, ok := m.backend.(backend.CronBackend)
	if !ok {
		m.appendMessage(chatMessage{
			role:   "system",
			errMsg: "/cron is not available on this connection",
		})
		m.updateViewport()
		return true, nil
	}
	parts := strings.SplitN(strings.TrimSpace(text), " ", 2)
	if len(parts) == 1 || strings.TrimSpace(parts[1]) == "" {
		m.appendMessage(chatMessage{
			role:   "system",
			errMsg: "/cron requires a job name — use /crons to browse jobs",
		})
		m.updateViewport()
		return true, nil
	}
	query := strings.TrimSpace(parts[1])
	return true, func() tea.Msg {
		result, err := cron.CronsList(context.Background(), protocol.CronListParams{
			Enabled: "all",
			SortBy:  "name",
			SortDir: "asc",
		})
		if err != nil {
			return cronResolveMsg{query: query, err: err}
		}
		return cronResolveMsg{query: query, matches: matchCronJobs(result.Jobs, query)}
	}
}

// matchCronJobs resolves a user-typed query to cron jobs, tiered so a more
// specific tier wins outright and only an empty tier falls through. It
// returns every job in the winning tier: cron job Names are not unique, so
// the caller must handle multiple matches (ambiguity), while an exact ID
// always yields at most one (IDs are unique).
//
//	tier 1: exact, case-insensitive Name match
//	tier 2: exact, case-insensitive ID match
//	tier 3: substring match on Name or ID
func matchCronJobs(jobs []protocol.CronJob, query string) []protocol.CronJob {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	var byName, byID, bySubstr []protocol.CronJob
	for _, j := range jobs {
		name := strings.ToLower(j.Name)
		id := strings.ToLower(j.ID)
		switch {
		case name == q:
			byName = append(byName, j)
		case id == q:
			byID = append(byID, j)
		case strings.Contains(name, q) || strings.Contains(id, q):
			bySubstr = append(bySubstr, j)
		}
	}
	switch {
	case len(byName) > 0:
		return byName
	case len(byID) > 0:
		return byID
	default:
		return bySubstr
	}
}

// handleModelCommand handles `/model <name>` — the direct switch. Bare
// `/model` (and its `/models` alias) never reaches here: handleSlashCommand
// matches the whole token in its switch and opens the picker, so only the
// argument-bearing prefix check routes here.
func (m *chatModel) handleModelCommand(text string) (bool, tea.Cmd) {
	parts := strings.SplitN(strings.TrimSpace(text), " ", 2)
	query := ""
	if len(parts) > 1 {
		query = strings.ToLower(strings.TrimSpace(parts[1]))
	}
	// Defensive: an empty query would substring-match the first model in
	// the list rather than nothing, so send it to the picker instead. Not
	// reachable today — the switch catches every whitespace-only form.
	if query == "" {
		sessionKey := m.sessionKey
		currentModelID := m.modelID
		return true, func() tea.Msg {
			return showModelPickerMsg{
				sessionKey:     sessionKey,
				currentModelID: currentModelID,
			}
		}
	}
	b := m.backend
	sessionKey := m.sessionKey
	return true, func() tea.Msg {
		result, err := b.ModelsList(context.Background())
		if err != nil {
			return modelSwitchedMsg{err: err}
		}
		var match *protocol.ModelChoice
		for i, mc := range result.Models {
			lower := strings.ToLower(mc.ID)
			if lower == query || strings.ToLower(mc.Name) == query {
				match = &result.Models[i]
				break
			}
			if strings.Contains(lower, query) || strings.Contains(strings.ToLower(mc.Name), query) {
				match = &result.Models[i]
			}
		}
		if match == nil {
			return modelSwitchedMsg{err: fmt.Errorf("no model matching %q", query)}
		}
		// Patch with the qualified "<provider>/<id>" reference the
		// gateway expects — match.ID alone is provider-local and gets
		// rejected as "model not allowed" (see qualifiedModelRef).
		modelRef := qualifiedModelRef(*match)
		if err := b.SessionPatchModel(context.Background(), sessionKey, modelRef); err != nil {
			return modelSwitchedMsg{err: err}
		}
		return modelSwitchedMsg{modelID: modelRef}
	}
}

// execCommand submits a command for remote execution on the gateway host.
func (m *chatModel) execCommand(command string) tea.Cmd {
	execB, ok := m.backend.(backend.ExecBackend)
	if !ok {
		return func() tea.Msg {
			return execSubmittedMsg{err: fmt.Errorf("remote command execution is not available on this connection")}
		}
	}
	sessionKey := m.sessionKey
	return func() tea.Msg {
		ctx := context.Background()

		// Two-phase request: gateway returns immediately with status "accepted".
		result, err := execB.ExecRequest(ctx, command, sessionKey)
		if err != nil {
			return execSubmittedMsg{err: err}
		}

		decision := ""
		if result.Decision != nil {
			decision = *result.Decision
		}
		slog.Debug("exec request", "id", result.ID, "status", result.Status, "decision", decision)

		if decision == "deny" {
			return execSubmittedMsg{err: fmt.Errorf("command execution denied by gateway")}
		}

		// Auto-approve: the user explicitly typed the command.
		// The gateway may have already resolved the approval via its own exec policy,
		// so ignore "unknown or expired" errors.
		if decision == "" {
			_, err = execB.ExecResolve(ctx, result.ID, "allow-once")
			if err != nil {
				// If the approval was already resolved, that's fine — just wait for exec.finished.
				if !strings.Contains(err.Error(), "unknown or expired") {
					return execSubmittedMsg{err: fmt.Errorf("approval failed: %w", err)}
				}
				slog.Debug("exec approval already resolved", "id", result.ID)
			} else {
				slog.Debug("exec auto-approved", "id", result.ID)
			}
		}

		// Output arrives via exec.finished event through the event pump.
		return execSubmittedMsg{}
	}
}

// localExecCommand runs a command locally on the user's machine.
func localExecCommand(command string) tea.Cmd {
	return func() tea.Msg {
		cmd := exec.Command("sh", "-c", command)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		err := cmd.Run()

		output := stdout.String() + stderr.String()
		output = strings.TrimRight(output, "\n")

		exitCode := 0
		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok {
				exitCode = exitErr.ExitCode()
			} else {
				return localExecFinishedMsg{err: err}
			}
		}
		return localExecFinishedMsg{output: output, exitCode: exitCode}
	}
}

// formatBackendStatus renders a cross-backend status block. The
// header (connection / type / endpoint / auth / model) is always
// printed; the Gateway / History / Thread sub-blocks render only
// when populated, so an HTTP-only backend produces a tight summary
// while OpenClaw fills the same canvas with health, versions,
// agents, and channels.
//
// connName is the active connection's display name from the chat
// model (the backend struct doesn't know it).
func formatBackendStatus(s *backend.BackendStatus, connName string) string {
	var sb strings.Builder

	// Header — common to every backend.
	if connName != "" {
		sb.WriteString(fmt.Sprintf("Connection: %s\n", connName))
	}
	if s.Type != "" {
		sb.WriteString(fmt.Sprintf("Backend:    %s\n", s.Type))
	}
	if s.Endpoint != "" {
		sb.WriteString(fmt.Sprintf("Endpoint:   %s\n", s.Endpoint))
	}
	if s.Auth != "" {
		sb.WriteString(fmt.Sprintf("Auth:       %s\n", s.Auth))
	}
	if s.DefaultModel != "" {
		sb.WriteString(fmt.Sprintf("Model:      %s\n", s.DefaultModel))
	}

	// Gateway block — OpenClaw.
	if g := s.Gateway; g != nil {
		sb.WriteString("\n")
		writeGatewayBlock(&sb, g)
	}

	// Local state — OpenAI agent count + current history.jsonl.
	if s.AgentCount > 0 || s.History != nil {
		sb.WriteString("\n")
		if s.AgentCount > 0 {
			sb.WriteString(fmt.Sprintf("Agents stored: %d\n", s.AgentCount))
		}
		if h := s.History; h != nil {
			if h.MessageCount >= 0 {
				sb.WriteString(fmt.Sprintf("History:    %d messages, %s\n",
					h.MessageCount, formatBytes(h.SizeBytes)))
			} else {
				sb.WriteString(fmt.Sprintf("History:    %s (too large to count)\n", formatBytes(h.SizeBytes)))
			}
		}
	}

	// Server-side conversation thread — Hermes.
	if t := s.Thread; t != nil && t.Active {
		sb.WriteString("\n")
		sb.WriteString(fmt.Sprintf("Thread:     active (%s)\n", shortID(t.LastResponseID)))
	}

	return strings.TrimRight(sb.String(), "\n")
}

// writeGatewayBlock appends the OpenClaw gateway sub-section to sb.
func writeGatewayBlock(sb *strings.Builder, g *backend.GatewayStatus) {
	if h := g.Health; h != nil {
		status := "OK"
		if !h.OK {
			status = "DEGRADED"
		}
		sb.WriteString(fmt.Sprintf("Gateway:    %s  (check: %dms, heartbeat: %ds)\n",
			status, h.DurationMs, h.HeartbeatSeconds))
	} else {
		sb.WriteString("Gateway:    unreachable\n")
	}

	ver := g.Version
	if ver == "" {
		ver = "unknown"
	}
	sb.WriteString(fmt.Sprintf("Version:    %s\n", ver))

	apiInUse := "unknown"
	if g.APIVersion > 0 {
		apiInUse = fmt.Sprintf("v%d", g.APIVersion)
	}
	sb.WriteString(fmt.Sprintf("API:        %s in use (supported: v%d–v%d)\n",
		apiInUse, g.APIVersionMin, g.APIVersionMax))

	if g.UptimeMs > 0 {
		sb.WriteString(fmt.Sprintf("Uptime:     %s\n", formatDuration(g.UptimeMs)))
	}

	if h := g.Health; h != nil {
		sb.WriteString(fmt.Sprintf("Sessions:   %d active\n", h.Sessions.Count))

		if len(h.Agents) > 0 {
			sb.WriteString("\nAgents:\n")
			for _, a := range h.Agents {
				marker := "  "
				if a.IsDefault {
					marker = "* "
				}
				sb.WriteString(fmt.Sprintf("  %s%-30s  %d session(s)\n", marker, a.Name, a.Sessions.Count))
			}
		}

		if len(h.ChannelOrder) > 0 {
			sb.WriteString("\nChannels:\n")
			for _, key := range h.ChannelOrder {
				label := key
				if l, ok := h.ChannelLabels[key]; ok && l != "" {
					label = l
				}
				ch := h.Channels[key]
				configured := formatBoolPtr(ch.Configured)
				linked := formatBoolPtr(ch.Linked)
				var authAge string
				if ch.AuthAgeMs != nil {
					authAge = fmt.Sprintf(" auth: %s ago", formatDuration(*ch.AuthAgeMs))
				}
				sb.WriteString(fmt.Sprintf("  %-20s configured:%-3s  linked:%-3s%s\n",
					label, configured, linked, authAge))
			}
		}
	}
}

// formatBytes renders a byte count as B / KB / MB at one decimal place
// where useful.
func formatBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}

// shortID truncates a long opaque id (e.g. an OpenAI response id) to a
// stable short prefix suitable for display.
func shortID(id string) string {
	const max = 16
	if len(id) <= max {
		return id
	}
	return id[:max] + "…"
}

// formatBoolPtr returns "yes", "no", or "?" for a *bool.
func formatBoolPtr(b *bool) string {
	if b == nil {
		return "?"
	}
	if *b {
		return "yes"
	}
	return "no"
}

// formatDuration renders a millisecond duration as a human-readable string.
func formatDuration(ms int64) string {
	d := time.Duration(ms) * time.Millisecond
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	return fmt.Sprintf("%dh%dm", h, m)
}

// handleRoutineCommand handles `/routine` and `/routine <name>`. Bare
// `/routine` renders an error pointing at /routines. When a routine is
// already active the call is gated so the user has to confirm cancelling
// the current routine before the new one starts — only one routine
// runs per session.
func (m *chatModel) handleRoutineCommand(text string) (bool, tea.Cmd) {
	parts := strings.SplitN(strings.TrimSpace(text), " ", 2)
	if len(parts) == 1 || strings.TrimSpace(parts[1]) == "" {
		m.appendMessage(chatMessage{
			role:   "system",
			errMsg: "/routine requires a name — use /routines to manage them",
		})
		m.updateViewport()
		return true, nil
	}
	name := strings.TrimSpace(parts[1])
	if m.activeRoutine != nil {
		label := fmt.Sprintf("Starting routine %q", name)
		return true, m.gateNavigation(label, false, func() tea.Msg {
			return startRoutineMsg{name: name}
		})
	}
	cmd := m.startRoutine(name)
	m.updateViewport()
	return true, cmd
}

// findRoutineArgAt detects whether the cursor sits at the end of the
// argument of `/routine <name>` on the current line. Mirrors
// findAgentArgAt: routine names may contain non-space chars only, but we
// allow any tail of the line so completion can refine.
func findRoutineArgAt(value string, byteOffset int) (start int, prefix string, ok bool) {
	if byteOffset < 0 || byteOffset > len(value) {
		return 0, "", false
	}
	if byteOffset < len(value) && value[byteOffset] != '\n' {
		return 0, "", false
	}
	lineStart := byteOffset
	for lineStart > 0 && value[lineStart-1] != '\n' {
		lineStart--
	}
	const cmd = "/routine "
	if byteOffset-lineStart < len(cmd) {
		return 0, "", false
	}
	if !strings.EqualFold(value[lineStart:lineStart+len(cmd)], cmd) {
		return 0, "", false
	}
	argStart := lineStart + len(cmd)
	return argStart, value[argStart:byteOffset], true
}

// completeRoutineName returns the first routine name matching the prefix.
func (m *chatModel) completeRoutineName(prefix string) string {
	lower := strings.ToLower(prefix)
	for _, n := range m.routineNames {
		if strings.HasPrefix(strings.ToLower(n), lower) {
			return n
		}
	}
	return ""
}

// routineNameHint returns the completion hint for `/routine <name>`.
func (m *chatModel) routineNameHint(value string, cursorByte int) (token, suffix string) {
	_, prefix, ok := findRoutineArgAt(value, cursorByte)
	if !ok {
		return "", ""
	}
	match := m.completeRoutineName(prefix)
	if match == "" || strings.EqualFold(match, prefix) {
		return "", ""
	}
	return prefix, match[len(prefix):]
}

// findCronArgAt detects whether the cursor sits at the end of the argument
// of `/cron <name>` on the current line. Mirrors findRoutineArgAt. The
// trailing space in the sentinel keeps `/crons` from matching.
func findCronArgAt(value string, byteOffset int) (start int, prefix string, ok bool) {
	if byteOffset < 0 || byteOffset > len(value) {
		return 0, "", false
	}
	if byteOffset < len(value) && value[byteOffset] != '\n' {
		return 0, "", false
	}
	lineStart := byteOffset
	for lineStart > 0 && value[lineStart-1] != '\n' {
		lineStart--
	}
	const cmd = "/cron "
	if byteOffset-lineStart < len(cmd) {
		return 0, "", false
	}
	if !strings.EqualFold(value[lineStart:lineStart+len(cmd)], cmd) {
		return 0, "", false
	}
	argStart := lineStart + len(cmd)
	return argStart, value[argStart:byteOffset], true
}

// completeCronName returns the first cron job name matching the prefix.
func (m *chatModel) completeCronName(prefix string) string {
	lower := strings.ToLower(prefix)
	for _, n := range m.cronNames {
		if strings.HasPrefix(strings.ToLower(n), lower) {
			return n
		}
	}
	return ""
}

// cronNameHint returns the completion hint for `/cron <name>`.
func (m *chatModel) cronNameHint(value string, cursorByte int) (token, suffix string) {
	_, prefix, ok := findCronArgAt(value, cursorByte)
	if !ok {
		return "", ""
	}
	match := m.completeCronName(prefix)
	if match == "" || strings.EqualFold(match, prefix) {
		return "", ""
	}
	return prefix, match[len(prefix):]
}

// loadRoutineNames returns a tea.Cmd that scans the routines directory and
// dispatches a chatRoutineNamesLoadedMsg with the discovered names.
func loadRoutineNames() tea.Cmd {
	return func() tea.Msg {
		list, err := routines.List()
		if err != nil {
			return chatRoutineNamesLoadedMsg{}
		}
		names := make([]string, 0, len(list))
		for _, r := range list {
			names = append(names, r.Name)
		}
		return chatRoutineNamesLoadedMsg{names: names}
	}
}

// handleThinkCommand handles `/think` and `/think <level>`.
func (m *chatModel) handleThinkCommand(text string) (bool, tea.Cmd) {
	parts := strings.SplitN(strings.TrimSpace(text), " ", 2)
	if len(parts) == 1 {
		// /think with no argument — show current level.
		level := m.thinkingLevel
		if level == "" {
			level = "off (gateway default)"
		}
		m.appendMessage(chatMessage{
			role:    "system",
			content: fmt.Sprintf("Thinking level: %s\nAvailable levels: %s", level, strings.Join(thinkingLevels, ", ")),
		})
		m.updateViewport()
		return true, nil
	}

	level := strings.ToLower(strings.TrimSpace(parts[1]))
	valid := false
	for _, l := range thinkingLevels {
		if l == level {
			valid = true
			break
		}
	}
	if !valid {
		m.appendMessage(chatMessage{
			role:   "system",
			errMsg: fmt.Sprintf("unknown thinking level %q — valid levels: %s", level, strings.Join(thinkingLevels, ", ")),
		})
		m.updateViewport()
		return true, nil
	}

	thinking, ok := m.backend.(backend.ThinkingBackend)
	if !ok {
		m.appendMessage(chatMessage{
			role:   "system",
			errMsg: "/think is not available on this connection",
		})
		m.updateViewport()
		return true, nil
	}
	sessionKey := m.sessionKey
	return true, func() tea.Msg {
		err := thinking.SessionPatchThinking(context.Background(), sessionKey, level)
		return thinkingChangedMsg{level: level, err: err}
	}
}

// handleRecordCommand handles `/record`, `/record on`, `/record off`.
// Bare /record reports current state. /record on opens a transcript
// file under <dataDir>/transcripts and seeds it with whatever
// canonical history is already in m.messages, so the file is
// self-contained even if recording was started mid-session.
func (m *chatModel) handleRecordCommand(text string) (bool, tea.Cmd) {
	parts := strings.SplitN(strings.TrimSpace(text), " ", 2)
	arg := ""
	if len(parts) == 2 {
		arg = strings.ToLower(strings.TrimSpace(parts[1]))
	}
	switch arg {
	case "":
		if m.recorder == nil {
			m.appendMessage(chatMessage{role: "system", content: "Recording is off. Use /record on to start capturing this session."})
		} else {
			m.appendMessage(chatMessage{role: "system", content: fmt.Sprintf("Recording to %s", m.recorder.path)})
		}
		m.updateViewport()
		return true, nil
	case "on":
		if m.recorder != nil {
			m.appendMessage(chatMessage{role: "system", content: fmt.Sprintf("Already recording to %s", m.recorder.path)})
			m.updateViewport()
			return true, nil
		}
		rec, err := newTranscriptRecorder(m.sessionKey, m.agentName, m.modelID, m.connName, time.Now())
		if err != nil {
			m.appendMessage(chatMessage{role: "system", errMsg: fmt.Sprintf("Could not start recording: %v", err)})
			m.updateViewport()
			return true, nil
		}
		m.recorder = rec
		m.recordCanonical(m.messages)
		// recordCanonical clears m.recorder on a write failure; check
		// before reporting success so the user isn't told a recording
		// is active when the seeding write already broke it.
		if m.recorder == nil {
			m.updateViewport()
			return true, nil
		}
		m.appendMessage(chatMessage{role: "system", content: fmt.Sprintf("Recording to %s", m.recorder.path)})
		m.updateViewport()
		return true, nil
	case "off":
		path, stopped := m.stopRecording()
		if !stopped {
			m.appendMessage(chatMessage{role: "system", content: "Recording is already off."})
		} else {
			m.appendMessage(chatMessage{role: "system", content: fmt.Sprintf("Recording stopped. Transcript: %s", path)})
		}
		m.updateViewport()
		return true, nil
	default:
		m.appendMessage(chatMessage{role: "system", errMsg: fmt.Sprintf("unknown /record argument %q — use /record on, /record off, or /record", arg)})
		m.updateViewport()
		return true, nil
	}
}

// handleHeaderCommand handles `/header`, `/header <hex>`, and
// `/header reset`. The colour is stored in preferences and persists
// across runs. A bare `/header` reports the current value.
func (m *chatModel) handleHeaderCommand(text string) (bool, tea.Cmd) {
	parts := strings.SplitN(strings.TrimSpace(text), " ", 2)
	arg := ""
	if len(parts) == 2 {
		arg = strings.TrimSpace(parts[1])
	}
	agentID := m.agentID
	agentLabel := m.agentName
	if agentLabel == "" {
		agentLabel = agentID
	}
	if agentID == "" {
		m.appendMessage(chatMessage{role: "system", errMsg: "/header: no active agent — colour overrides are scoped per agent"})
		m.updateViewport()
		return true, nil
	}
	if arg == "" {
		current := m.prefs.HeaderColorFor(agentID)
		if current == "" {
			m.appendMessage(chatMessage{role: "system", content: fmt.Sprintf("Header colour for %s: default. Use /header <hex> (e.g. /header #4FC3F7) to customise.", agentLabel)})
		} else {
			m.appendMessage(chatMessage{role: "system", content: fmt.Sprintf("Header colour for %s: %s. Use /header reset to restore the default.", agentLabel, current)})
		}
		m.updateViewport()
		return true, nil
	}

	prefs := m.prefs
	newColor := ""
	if !(strings.EqualFold(arg, "reset") || strings.EqualFold(arg, "default") || strings.EqualFold(arg, "off")) {
		hex, err := config.NormalizeHexColor(arg)
		if err != nil {
			m.appendMessage(chatMessage{role: "system", errMsg: fmt.Sprintf("/header: %v — expected a hex colour like #4FC3F7 or #F0C", err)})
			m.updateViewport()
			return true, nil
		}
		newColor = hex
	}
	prefs.SetHeaderColor(agentID, newColor)

	if err := config.SavePreferences(prefs); err != nil {
		m.appendMessage(chatMessage{role: "system", errMsg: fmt.Sprintf("/header: could not save preference: %v", err)})
		m.updateViewport()
		return true, nil
	}
	m.prefs = prefs
	if newColor == "" {
		m.appendMessage(chatMessage{role: "system", content: fmt.Sprintf("Header colour for %s restored to default.", agentLabel)})
	} else {
		m.appendMessage(chatMessage{role: "system", content: fmt.Sprintf("Header colour for %s set to %s.", agentLabel, newColor)})
	}
	m.updateViewport()
	return true, func() tea.Msg { return prefsUpdatedMsg{prefs: prefs} }
}

// handleMouseCommand handles `/mouse`, `/mouse on`, `/mouse off`, and
// `/mouse toggle`. The actual state lives on AppModel (its View emits the
// mode), so the command only validates the argument and raises a
// mouseModeMsg; AppModel applies it and calls reportMouseMode to append
// the system feedback row.
func (m *chatModel) handleMouseCommand(text string) (bool, tea.Cmd) {
	parts := strings.SplitN(strings.TrimSpace(text), " ", 2)
	arg := ""
	if len(parts) == 2 {
		arg = strings.ToLower(strings.TrimSpace(parts[1]))
	}
	action := ""
	switch arg {
	case "":
		action = "status"
	case "on", "off", "toggle":
		action = arg
	default:
		m.appendMessage(chatMessage{role: "system", errMsg: fmt.Sprintf("unknown /mouse argument %q — use /mouse on, /mouse off, /mouse toggle, or /mouse", arg)})
		m.updateViewport()
		return true, nil
	}
	return true, func() tea.Msg { return mouseModeMsg{action: action} }
}

// reportMouseMode appends a system row describing the current mouse-capture
// state and how it trades off against native text selection. Called by
// AppModel after it applies a mouseModeMsg.
func (m *chatModel) reportMouseMode(on bool) {
	var content string
	if on {
		content = "Mouse capture is ON (default) — the wheel scrolls chat history, and click-drag selects text and copies it to the clipboard on release. Use /mouse off for your terminal's native selection."
	} else {
		content = "Mouse capture is OFF — click-drag selects & copies text natively via your terminal. Use /mouse on to restore wheel scrolling and in-app selection."
	}
	m.appendMessage(chatMessage{role: "system", content: content})
	m.updateViewport()
}

// handleExportCommand handles `/export`, `/export all`, `/export routine`.
// `all` (the default) writes the current canonical history to a
// transcript file. `routine` extracts user prompts and opens the
// routine form prepopulated.
func (m *chatModel) handleExportCommand(text string) (bool, tea.Cmd) {
	parts := strings.SplitN(strings.TrimSpace(text), " ", 2)
	arg := "all"
	if len(parts) == 2 {
		if got := strings.ToLower(strings.TrimSpace(parts[1])); got != "" {
			arg = got
		}
	}
	switch arg {
	case "all":
		path, err := exportTranscript(m.messages, m.sessionKey, m.agentName, m.modelID, m.connName, time.Now())
		if err != nil {
			m.appendMessage(chatMessage{role: "system", errMsg: fmt.Sprintf("Export failed: %v", err)})
			m.updateViewport()
			return true, nil
		}
		m.appendMessage(chatMessage{role: "system", content: fmt.Sprintf("Exported transcript: %s", path)})
		m.updateViewport()
		return true, nil
	case "routine":
		if _, ok := m.backend.(backend.CronBackend); !ok {
			// Routines are surfaced through the manager regardless of
			// backend, but the routine machinery and the /routines
			// nav assume an OpenClaw-style backend. The form opens
			// fine without a CronBackend; the gate exists in case a
			// future backend wants to opt out.
			_ = ok
		}
		steps := extractUserPromptsForRoutine(m.messages)
		if len(steps) == 0 {
			m.appendMessage(chatMessage{role: "system", errMsg: "No user prompts in this session yet — nothing to export as a routine."})
			m.updateViewport()
			return true, nil
		}
		return true, m.gateNavigation("Exporting to routine", false, func() tea.Msg {
			return showRoutinesMsg{prefillSteps: steps}
		})
	default:
		m.appendMessage(chatMessage{role: "system", errMsg: fmt.Sprintf("unknown /export argument %q — use /export, /export all, or /export routine", arg)})
		m.updateViewport()
		return true, nil
	}
}

// exportTranscript writes the canonical user/assistant rows in msgs
// to a freshly-created transcript file and returns its path. Any
// non-canonical rows (separators, system, tool, streaming
// placeholders) are filtered out by writeTranscriptEntry's role
// guard, so callers can pass m.messages directly.
func exportTranscript(msgs []chatMessage, sessionKey, agentName, modelID, connName string, now time.Time) (string, error) {
	dir, err := transcriptsDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, transcriptFilename(sessionKey, agentName, "export", now))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err := writeTranscriptHeader(f, sessionKey, agentName, modelID, connName, "export", now); err != nil {
		return "", err
	}
	for _, msg := range msgs {
		if !isRecordableRole(msg.role) {
			continue
		}
		if msg.streaming {
			continue
		}
		text := messageSourceText(msg)
		if strings.TrimSpace(text) == "" {
			continue
		}
		if err := writeTranscriptEntry(f, msg.role, msg.timestampMs, text, msg.thinking); err != nil {
			return "", err
		}
	}
	return path, nil
}
