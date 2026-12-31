package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
	"charm.land/lipgloss/v2"
	"github.com/a3tai/openclaw-go/protocol"
	"github.com/charmbracelet/x/ansi"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/client"
	"github.com/lucinate-ai/lucinate/internal/config"
	"github.com/lucinate-ai/lucinate/internal/routines"
)

// textareaCursorByteOffset converts the textarea's (Line, Column) cursor
// position — which is rune-indexed within a row — to a byte offset against
// Value(). Returns 0 when the textarea is empty.
func textareaCursorByteOffset(ta *textarea.Model) int {
	value := ta.Value()
	if value == "" {
		return 0
	}
	row := ta.Line()
	col := ta.Column()
	// Walk to the start of the target row.
	offset := 0
	for r := 0; r < row; r++ {
		nl := strings.IndexByte(value[offset:], '\n')
		if nl < 0 {
			return len(value)
		}
		offset += nl + 1
	}
	// Advance col runes into the row.
	rest := value[offset:]
	if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
		rest = rest[:nl]
	}
	for i := 0; i < col; i++ {
		_, size := utf8.DecodeRuneInString(rest)
		if size == 0 {
			break
		}
		rest = rest[size:]
		offset += size
	}
	return offset
}

// setTextareaToValueWithCursor replaces the textarea contents with newValue
// and positions the cursor at byte offset cursorByte.
func setTextareaToValueWithCursor(ta *textarea.Model, newValue string, cursorByte int) {
	ta.Reset()
	ta.SetValue(newValue)
	if cursorByte > len(newValue) {
		cursorByte = len(newValue)
	}
	targetRow := strings.Count(newValue[:cursorByte], "\n")
	lineStart := 0
	if idx := strings.LastIndexByte(newValue[:cursorByte], '\n'); idx >= 0 {
		lineStart = idx + 1
	}
	targetCol := utf8.RuneCountInString(newValue[lineStart:cursorByte])
	for ta.Line() > targetRow {
		ta.CursorUp()
	}
	ta.SetCursorColumn(targetCol)
}

// connectionBadge returns a short status string for the chat header when the
// gateway connection is not in the steady-state Connected condition. Returns
// empty when connected so the header stays clean.
func connectionBadge(s ConnStateMsg) string {
	switch s.Status {
	case client.StatusDisconnected:
		return headerBadgeWarnStyle.Render("⚠ disconnected")
	case client.StatusReconnecting:
		if s.Attempt > 1 {
			return headerBadgeWarnStyle.Render(fmt.Sprintf("⟳ reconnecting (attempt %d)", s.Attempt))
		}
		return headerBadgeWarnStyle.Render("⟳ reconnecting")
	case client.StatusAuthFailed:
		return headerBadgeErrStyle.Render("✖ auth failed — restart")
	default:
		return ""
	}
}

// applyConnState updates the chat view in response to a connection-state
// transition: stores the new state, and on Connected→non-Connected
// transitions during a streaming reply, clears the stale streaming
// placeholder so the input is usable again.
func (m *chatModel) applyConnState(next ConnStateMsg) tea.Cmd {
	prev := m.connState
	m.connState = next

	switch next.Status {
	case client.StatusDisconnected:
		// Only emit the system note on a real Connected→Disconnected edge,
		// not on an initial state push at startup.
		if prev.Status == client.StatusConnected {
			// Drop the stale spinner placeholder if a turn was in flight.
			// The gateway will not deliver any further deltas after a restart;
			// holding the placeholder forever would lock the input.
			m.removeThinkingPlaceholder()
			m.sending = false
			m.runID = ""
			m.appendMessage(chatMessage{
				role:    "system",
				content: "Lost gateway connection — attempting to reconnect…",
			})
			m.updateViewport()
		}
	case client.StatusConnected:
		if prev.Status == client.StatusDisconnected || prev.Status == client.StatusReconnecting {
			m.appendMessage(chatMessage{
				role:    "system",
				content: "Reconnected to gateway.",
			})
			m.updateViewport()
		}
	case client.StatusAuthFailed:
		errLine := "Reconnect failed: gateway rejected the device token. Quit (Ctrl+C) and restart to re-authenticate."
		if next.Err != nil {
			errLine = fmt.Sprintf("Reconnect failed (%v). Quit (Ctrl+C) and restart to re-authenticate.", next.Err)
		}
		m.appendMessage(chatMessage{role: "system", errMsg: errLine})
		m.updateViewport()
	}
	if next.Status == client.StatusConnected {
		// Approvals and questions may have come or gone while the connection
		// was down.
		return tea.Batch(m.loadApprovals(), m.loadQuestions())
	}
	return nil
}

const inputHeight = 3

// spinnerFrames cycles the streaming-response placeholder through a braille
// spinner. Each frame is a single display cell so line wrapping is unaffected.
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

const spinnerInterval = 120 * time.Millisecond

// chatModel is the chat view.
type chatModel struct {
	viewport           viewport.Model
	textarea           textarea.Model
	messages           []chatMessage
	sel                selectionState // in-app mouse drag selection over the transcript; see selection.go
	selLines           []string       // rendered content lines (styled, unpadded, pre-highlight); rebuilt by updateViewport; the hit-test and copy source for the selection
	viewportTopPad     int            // blank rows updateViewport prepends to bottom-anchor short content; hit-testing subtracts it
	backend            backend.Backend
	connName           string // active connection name, rendered in the header bar
	sessionKey         string
	agentID            string
	agentName          string
	sending            bool
	runID              string          // active run ID for cancellation
	finalisedRuns      finalisedRunSet // bounded LRU of run IDs we have already finalised; chat events still bearing one of these IDs are stale duplicates emitted by the gateway after final and must not corrupt the next run's placeholder
	gen                uint64          // generation counter stamped onto every newly-appended chatMessage; bumped after each turn finalises so the just-finalised turn can be replaced by a server-canonical refresh while the next turn's live state survives the merge
	pendingMessages    []string
	historyBrowseIndex int    // bash-style up-arrow recall position; -1 when not browsing, 0 = most recent user message, N = N user messages back
	historyBrowseValue string // textarea contents last placed by history navigation; lets repeated up/down keep walking until the user edits
	width              int
	height             int
	renderer           *glamour.TermRenderer
	stats              *sessionStats
	statsRequested     bool // /stats is waiting for a loadStats result to report (success or a real failure)
	modelID            string
	promptTokens       int // input + cache read + cache write for the latest turn (a per-session snapshot, not cumulative); 0 until first sessions.list refresh
	contextWindow      int // model context capacity for the active session; 0 when unknown
	skills             []agentSkill
	agentNames         []string // populated asynchronously by loadAgentNames; powers /agent <TAB> completion
	routineNames       []string // populated by loadRoutineNames; powers /routine <TAB> completion
	cronNames          []string // populated by loadCronNames (OpenClaw only); powers /cron <TAB> completion
	completion         completionMenuState
	baseViewportHeight int // viewport height with the completion menu hidden; setSize updates it, applyLayout subtracts the menu's footprint when visible
	spinnerFrame       int
	spinnerTicking     bool
	prefs              config.Preferences
	pendingConfirm     *pendingConfirmation
	pendingNavConfirm  *pendingNavConfirm
	notifications      []notification // ephemeral status rows rendered above the input; cleared when the user submits an input
	historyLimit       int
	historyLoading     bool   // true while the initial history fetch is in flight; gates the placeholder in updateViewport
	thinkingLevel      string // current thinking level; "" means not set / using gateway default
	connState          ConnStateMsg
	hideInput          bool   // when true, the textarea + help line are not rendered; the textarea model still receives input bytes
	transcript         bool   // true when the model is rendering a cron run-log transcript: read-only, esc returns to the cron detail view that opened it
	backLabel          string // names the view esc returns to in the navigation-confirm prompt; empty means the agent picker ("Switching agents")
	terminalFocused    bool   // tracks tea.FocusMsg/BlurMsg so the completion bell only rings when the user is looking elsewhere
	updateLatest       string // populated by AppModel when the startup check finds a newer release; rendered as a header badge
	activeRoutine      *activeRoutine
	recorder           *transcriptRecorder // non-nil while /record on is active; closed and cleared on /record off, session switch, or quit
	activeTools        []toolActivity      // tools invoked during the current turn, in call order; rendered in the ephemeral strip above the input and cleared at the start of the next turn
	ask                *pendingAsk         // a gateway approval/clarify question waiting for an answer; rendered above the input
	askQueue           []*pendingAsk       // further questions, shown after ask; see askqueue.go
	otherAsks          []*pendingAsk       // approvals and questions of other sessions: announced, not answerable here
	resolving          map[string]bool     // approval and question IDs with a resolve call in flight
	closedApprovals    finalisedRunSet     // approval IDs that have ended, so late events cannot revive them
	closedQuestions    finalisedRunSet     // the same for question IDs
}

// pendingAsk is one approval/clarify question the gateway is blocked on.
// answer holds the free-text clarify buffer — deliberately separate from
// the composer so nothing typed here can land in the user's draft.
type pendingAsk struct {
	sessionKey  string
	requestID   string
	token       string // opaque; echoed back to the backend in the answer
	kind        string // "approval" | "clarify"
	question    string
	choices     []string
	command     string
	description string
	cwd         string
	answer      string
	approval    *backend.Approval // set for a gateway exec or plugin approval
	form        *questionForm     // set for a set of questions answered together
	deadline    time.Time         // when the approval expires; zero if unknown
	holdUntil   time.Time         // answer keys are swallowed until then
}

// offersAlways reports whether an approval payload advertises an
// "allow always" option. Absent choices means only once/deny are offered.
func (a *pendingAsk) offersAlways() bool {
	for _, c := range a.choices {
		if strings.Contains(strings.ToLower(c), "always") {
			return true
		}
	}
	return false
}

// offersSession reports whether an approval payload advertises an
// "allow for the session" option.
func (a *pendingAsk) offersSession() bool {
	for _, c := range a.choices {
		if strings.Contains(strings.ToLower(c), "session") {
			return true
		}
	}
	return false
}

// choiceFor maps the panel's intent (once/always/deny) onto one of the
// gateway's offered choice strings. The gateway forces a deny when the
// answer is not one of its choices, so an unknown intent falls back to the
// first non-deny choice (a consent), and ultimately to deny.
func (a *pendingAsk) choiceFor(intent string) string {
	if len(a.choices) == 0 {
		// Older payloads carry no choices; keep the legacy literals.
		switch intent {
		case "once":
			return "allow-once"
		case "always":
			return "allow-always"
		case "session":
			return "allow-session"
		default:
			return "deny"
		}
	}
	var wanted []string
	switch intent {
	case "once":
		wanted = []string{"once", "allow-once", "approve"}
	case "always":
		wanted = []string{"always", "allow-always"}
	case "session":
		wanted = []string{"session", "allow-session"}
	default:
		wanted = []string{"deny"}
	}
	for _, w := range wanted {
		for _, c := range a.choices {
			if strings.EqualFold(c, w) {
				return c
			}
		}
	}
	if intent == "deny" {
		// Deny must never fall through to a consent.
		return "deny"
	}
	for _, c := range a.choices {
		if !strings.EqualFold(c, "deny") {
			return c
		}
	}
	return "deny"
}

// askAnsweredMsg carries the outcome of the respond RPC so a failure is
// visible in the transcript instead of vanishing.
type askAnsweredMsg struct {
	err error
}

func spinnerTickCmd() tea.Cmd {
	return tea.Tick(spinnerInterval, func(time.Time) tea.Msg {
		return spinnerTickMsg{}
	})
}

// hasStreamingMessage reports whether any assistant message is still streaming,
// a tool is in the running state, or a system row is in the pending state
// (the spinner placeholder used by /compact and /reset while their actions
// are in flight). The spinner tick keeps firing as long as any of these is
// true so the streaming cursor, the tool-strip glyph, and the system-row
// pending glyph all animate.
func (m *chatModel) hasStreamingMessage() bool {
	if m.anyToolRunning() {
		return true
	}
	for i := range m.messages {
		if m.messages[i].streaming {
			return true
		}
		if m.messages[i].role == "system" && m.messages[i].pending {
			return true
		}
	}
	return false
}

// anyToolRunning reports whether any tool in the current turn's activity
// strip is still executing. Drives both the spinner tick and the strip's
// expanded-vs-summary rendering choice.
func (m *chatModel) anyToolRunning() bool {
	for i := range m.activeTools {
		if m.activeTools[i].state == "running" {
			return true
		}
	}
	return false
}

// resetToolActivity clears the live tool strip and reflows the viewport to
// reclaim its rows. Called from every turn-start path (interactive send,
// queued drain, routine auto-advance) so the previous turn's summary line
// does not bleed into the next turn, and from the error/aborted paths so a
// tool left mid-run doesn't strand a spinning glyph.
func (m *chatModel) resetToolActivity() {
	if m.activeTools == nil {
		return
	}
	m.activeTools = nil
	m.applyLayout()
}

// appendMessage stamps the current gen counter onto msg and appends it
// to m.messages. Returns a pointer into the slice so callers that need
// to mutate the just-appended row (e.g. delta-streaming) can do so
// without a second slice walk; callers that don't may safely ignore
// the return.
//
// All "live" appends — user turns, streaming placeholders, tool cards,
// system rows, error rows — must go through this helper rather than
// raw append, so the merge in historyRefreshMsg can correctly
// distinguish "history-side" rows (replaced by server canonical state)
// from the "live tail" (preserved across the merge).
func (m *chatModel) appendMessage(msg chatMessage) *chatMessage {
	msg.gen = m.gen
	m.messages = append(m.messages, msg)
	return &m.messages[len(m.messages)-1]
}

// userMessageAt returns the content of the user-role message at the given
// reverse-chronological index — 0 is the most recent submission, 1 is the
// one before it, and so on. ok is false when index exceeds the number of
// user messages on record. Powers the bash-style up/down recall in the
// chat input.
func (m *chatModel) userMessageAt(index int) (string, bool) {
	if index < 0 {
		return "", false
	}
	seen := 0
	for i := len(m.messages) - 1; i >= 0; i-- {
		if m.messages[i].role != "user" {
			continue
		}
		if seen == index {
			return m.messages[i].content, true
		}
		seen++
	}
	return "", false
}

// recallUserMessageAt loads the user message at the given reverse-chronological
// index into the textarea and remembers the browse position so a follow-up
// up/down press can keep walking. Returns true when a message was loaded.
func (m *chatModel) recallUserMessageAt(index int) bool {
	val, ok := m.userMessageAt(index)
	if !ok {
		return false
	}
	setTextareaToValueWithCursor(&m.textarea, val, len(val))
	m.historyBrowseIndex = index
	m.historyBrowseValue = m.textarea.Value()
	return true
}

// inHistoryBrowse reports whether the textarea still holds the exact value
// the last history recall placed in it. As soon as the user edits the recalled
// text, browsing ends and up/down revert to ordinary cursor movement.
func (m *chatModel) inHistoryBrowse() bool {
	return m.historyBrowseIndex >= 0 && m.textarea.Value() == m.historyBrowseValue
}

// exitHistoryBrowse forgets the current browse position. Called whenever the
// textarea is consumed (submit, slash-command, queued, cancelled) so the next
// up press starts a fresh walk from the most recent message.
func (m *chatModel) exitHistoryBrowse() {
	m.historyBrowseIndex = -1
	m.historyBrowseValue = ""
}

// bumpGen captures the current generation and advances the counter.
// Called from the chat-event final/error/aborted paths after a turn
// has been successfully finalised, so the just-finalised turn (and
// everything before it) is on the "history-side" of the next
// refresh's boundary, while subsequent appends — drained queue,
// auto-advanced routine step, recovery system rows — fall on the
// "live tail" side and survive the merge.
//
// Returns the captured (pre-increment) value so callers can pass it
// straight into refreshHistoryAt.
func (m *chatModel) bumpGen() uint64 {
	boundary := m.gen
	m.gen++
	return boundary
}

// mergeHistoryRefresh replaces the history-side of m.messages with
// server-canonical history while preserving the live tail (rows whose
// gen exceeds the boundary captured at refresh-issue time). Concretely:
// fetched server messages come first, every existing row with
// gen > boundary is appended afterwards in original order.
//
// Used by the historyRefreshMsg handler. Pulled into a helper because
// the merge logic is non-trivial enough to warrant a unit test that
// doesn't have to thread through the full bubbletea Update path.
func (m *chatModel) mergeHistoryRefresh(server []chatMessage, boundary uint64) {
	// Walk once, partitioning. Pre-size the live slice from a count
	// pass to avoid repeated growth — long live tails (e.g. an active
	// routine with a tool card mid-execution) would otherwise reallocate.
	liveCount := 0
	for i := range m.messages {
		if m.messages[i].gen > boundary {
			liveCount++
		}
	}
	merged := make([]chatMessage, 0, len(server)+liveCount)
	merged = append(merged, server...)
	for i := range m.messages {
		if m.messages[i].gen > boundary {
			merged = append(merged, m.messages[i])
		}
	}
	m.messages = merged
}

// removeThinkingPlaceholder removes the streaming assistant placeholder added
// when a message is sent, before any gateway delta has arrived.
func (m *chatModel) removeThinkingPlaceholder() {
	if len(m.messages) > 0 {
		last := &m.messages[len(m.messages)-1]
		if last.role == "assistant" && last.streaming && last.awaitingDelta {
			m.messages = m.messages[:len(m.messages)-1]
		}
	}
}

// replacePendingSystem swaps the most recent pending system row for
// replacement, preserving its position in the transcript so the
// spinner placeholder turns into its outcome line in place. If no
// pending row is found (the prompt was cancelled, or some prior
// handler already cleared it), the replacement is appended instead so
// the user still sees the result.
//
// In-place swaps inherit the existing row's gen so the merge boundary
// stays consistent; the fall-through append goes through appendMessage
// for the same reason.
func (m *chatModel) replacePendingSystem(replacement chatMessage) {
	for i := len(m.messages) - 1; i >= 0; i-- {
		if m.messages[i].role == "system" && m.messages[i].pending {
			replacement.gen = m.messages[i].gen
			m.messages[i] = replacement
			return
		}
	}
	m.appendMessage(replacement)
}

// removeConfirmPrompt drops the confirmation-prompt system row (the one
// carrying the "(y/n)" question) once the user has answered, so the
// question doesn't linger in the transcript after the pending action is
// confirmed or cancelled. No-op if no such row is present.
func (m *chatModel) removeConfirmPrompt() {
	for i := len(m.messages) - 1; i >= 0; i-- {
		if m.messages[i].confirmPrompt {
			m.messages = append(m.messages[:i], m.messages[i+1:]...)
			return
		}
	}
}

// recordCanonical forwards a canonical-history slice to the active
// recorder, if one is attached. No-op when /record is off. Errors
// from the underlying file write are surfaced as a one-shot system
// note and the recorder is closed — repeated failures on the same
// file would just spam the chat view.
func (m *chatModel) recordCanonical(msgs []chatMessage) {
	if m.recorder == nil || len(msgs) == 0 {
		return
	}
	if err := m.recorder.writeNew(msgs); err != nil {
		path := m.recorder.path
		_ = m.recorder.close()
		m.recorder = nil
		m.appendMessage(chatMessage{
			role:   "system",
			errMsg: fmt.Sprintf("Recording stopped: write to %s failed: %v", path, err),
		})
	}
}

// stopRecording closes the active recorder if one is attached. Used
// by /record off and by the chat-model teardown path so a recording
// doesn't outlive its session.
func (m *chatModel) stopRecording() (path string, stopped bool) {
	if m.recorder == nil {
		return "", false
	}
	path = m.recorder.path
	_ = m.recorder.close()
	m.recorder = nil
	return path, true
}

// ensureSpinnerTicking starts the spinner animation if one is not already scheduled.
func (m *chatModel) ensureSpinnerTicking() tea.Cmd {
	if m.spinnerTicking {
		return nil
	}
	m.spinnerTicking = true
	return spinnerTickCmd()
}

func newChatModel(b backend.Backend, sessionKey, agentID, agentName, modelID string, prefs config.Preferences, hideInput bool, connName, initialMessage string, brightCursor bool) chatModel {
	ta := textarea.New()
	ta.Placeholder = "Type a message..."
	ta.Focus()
	ta.CharLimit = 0
	ta.SetHeight(inputHeight)
	ta.ShowLineNumbers = false
	ta.Prompt = ""
	// Draw the terminal's real cursor instead of the textarea's virtual
	// one. With the virtual cursor the app renders a block while the
	// terminal paints its own caret, which reads as two blinking cursors
	// side by side; chatModel.Cursor() positions the real one instead.
	ta.SetVirtualCursor(false)

	// Bubbles' default cursor renders its on-frame as
	// `Style.Reverse(true).Render(char)`. With the library default of
	// `Color("7")` (ANSI 8-colour light grey, no background), the
	// reverse-swap depends entirely on how the terminal maps ANSI
	// index 7: most desktop terminals render it bright enough to
	// produce a visible block, so the desktop CLI leaves brightCursor
	// false and keeps the library palette. Embedders driving the
	// program through a virtual terminal whose palette renders index
	// 7 too dimly (the reverse-swapped block then collapses to
	// near-invisible against the dim placeholder character — the
	// leading "T" of "Type a message..." disappears under the cursor)
	// pass brightCursor true. Pinning to ANSI 15 (bright white)
	// removes the dependency on palette luminance choices: every
	// reasonable terminal renders index 15 as bright white, so the
	// swap puts white in the cell's bg and the terminal's default-bg
	// colour in the fg — a guaranteed-visible block. SetStyles
	// propagates through the textarea's `updateVirtualCursorStyle`
	// so `virtualCursor.Style` picks up the new Foreground.
	if brightCursor {
		taStyles := ta.Styles()
		taStyles.Cursor.Color = lipgloss.Color("15")
		ta.SetStyles(taStyles)
	}

	ta.KeyMap.InsertNewline.SetKeys("alt+enter")
	ta.KeyMap.DeleteWordBackward.SetKeys("alt+backspace", "ctrl+w")
	ta.KeyMap.DeleteWordForward.SetKeys("alt+delete", "alt+d")

	vp := viewport.New()

	renderer, _ := glamour.NewTermRenderer(
		glamour.WithStandardStyle("dark"),
		glamour.WithWordWrap(80), // updated by setSize() when terminal dimensions are known
	)

	// initialMessage seeds pendingMessages so the first historyLoadedMsg
	// drains it through the same queue the textarea uses, matching what
	// a human typing would see (history scrollback, then their message).
	var pending []string
	if initialMessage != "" {
		pending = []string{initialMessage}
	}

	return chatModel{
		viewport:           vp,
		textarea:           ta,
		backend:            b,
		connName:           connName,
		sessionKey:         sessionKey,
		agentID:            agentID,
		agentName:          agentName,
		renderer:           renderer,
		modelID:            modelID,
		prefs:              prefs,
		historyLimit:       prefs.HistoryLimit,
		historyLoading:     true,
		hideInput:          hideInput,
		terminalFocused:    true,
		pendingMessages:    pending,
		historyBrowseIndex: -1,
		// Start at gen=1 so the zero value on chatMessage.gen reads as
		// "older than any live turn" — server-history imports keep that
		// default and are always replaceable on subsequent refreshes.
		gen: 1,
	}
}

func (m chatModel) Init() tea.Cmd {
	return tea.Batch(
		textarea.Blink,
		m.loadHistory(),
		m.loadStats(),
		m.loadContextUsage(),
		func() tea.Msg { return skillsDiscoveredMsg{skills: discoverSkills()} },
		m.loadAgentNames(),
		loadRoutineNames(),
		m.loadCronNames(),
		m.loadApprovals(),
		m.loadQuestions(),
	)
}

// loadCronNames fetches cron job names for `/cron <TAB>` completion. It is a
// no-op (nil cmd, tolerated by tea.Batch) on connections without cron
// support, so non-OpenClaw backends pay nothing. The names are a startup
// snapshot; `/cron <name>` always re-lists to resolve the actual run.
func (m chatModel) loadCronNames() tea.Cmd {
	cron, ok := m.backend.(backend.CronBackend)
	if !ok {
		return nil
	}
	return func() tea.Msg {
		result, err := cron.CronsList(context.Background(), protocol.CronListParams{
			Enabled: "all",
			SortBy:  "name",
			SortDir: "asc",
		})
		if err != nil || result == nil {
			return chatCronNamesLoadedMsg{}
		}
		names := make([]string, 0, len(result.Jobs))
		for _, j := range result.Jobs {
			if n := displayJobName(j); n != "" {
				names = append(names, n)
			}
		}
		return chatCronNamesLoadedMsg{names: names}
	}
}

func (m chatModel) loadAgentNames() tea.Cmd {
	b := m.backend
	return func() tea.Msg {
		result, err := b.ListAgents(context.Background())
		if err != nil || result == nil {
			return chatAgentNamesLoadedMsg{}
		}
		names := make([]string, 0, len(result.Agents))
		for _, a := range result.Agents {
			n := a.Name
			if n == "" {
				n = a.ID
			}
			if n != "" {
				names = append(names, n)
			}
		}
		return chatAgentNamesLoadedMsg{names: names}
	}
}

// loadContextUsage fetches the per-session context-usage snapshot
// (numerator and denominator for the header's "N/W (P%)" display)
// from sessions.list. The gateway emits a totalTokens field per
// session entry that is the prompt-token snapshot for the latest run
// (input + cache read + cache write, intentionally excluding output),
// and a contextTokens field that is the model window for that specific
// session. Reading both from the same entry keeps the percentage scoped
// to *this* session rather than a gateway-wide aggregate.
func (m chatModel) loadContextUsage() tea.Cmd {
	if m.sessionKey == "" {
		return func() tea.Msg { return contextUsageLoadedMsg{} }
	}
	b := m.backend
	sessionKey := m.sessionKey
	agentID := m.agentID
	return func() tea.Msg {
		raw, err := b.SessionsList(context.Background(), agentID)
		if err != nil {
			return contextUsageLoadedMsg{sessionKey: sessionKey}
		}
		var resp struct {
			Sessions []json.RawMessage `json:"sessions"`
			Defaults struct {
				ContextTokens *int `json:"contextTokens"`
			} `json:"defaults"`
		}
		if err := json.Unmarshal(raw, &resp); err != nil {
			return contextUsageLoadedMsg{sessionKey: sessionKey}
		}
		var entry struct {
			Key           string `json:"key"`
			TotalTokens   *int   `json:"totalTokens"`
			ContextTokens *int   `json:"contextTokens"`
		}
		for _, rawEntry := range resp.Sessions {
			var probe struct {
				Key string `json:"key"`
			}
			if err := json.Unmarshal(rawEntry, &probe); err != nil || probe.Key != sessionKey {
				continue
			}
			if err := json.Unmarshal(rawEntry, &entry); err == nil {
				break
			}
		}
		out := contextUsageLoadedMsg{sessionKey: sessionKey}
		if entry.TotalTokens != nil {
			out.promptTokens = *entry.TotalTokens
		}
		switch {
		case entry.ContextTokens != nil:
			out.contextWindow = *entry.ContextTokens
		case resp.Defaults.ContextTokens != nil:
			out.contextWindow = *resp.Defaults.ContextTokens
		}
		return out
	}
}

func (m chatModel) loadStats() tea.Cmd {
	usage, ok := m.backend.(backend.UsageBackend)
	if !ok {
		// Backends without server-side usage stats simply skip the
		// load; the chat view falls back to the placeholder.
		return func() tea.Msg { return statsLoadedMsg{} }
	}
	// The session key must travel with the request: it is the only way
	// the backend can resolve a live handle, and sending "" had the
	// gateway answer "session_id required" on every /stats.
	key := m.sessionKey
	if strings.TrimSpace(key) == "" {
		return func() tea.Msg { return statsLoadedMsg{err: fmt.Errorf("no active session yet")} }
	}
	return func() tea.Msg {
		raw, err := usage.SessionUsage(context.Background(), key)
		if err != nil {
			return statsLoadedMsg{err: err}
		}
		var resp struct {
			Totals struct {
				Input          int     `json:"input"`
				Output         int     `json:"output"`
				CacheRead      int     `json:"cacheRead"`
				CacheWrite     int     `json:"cacheWrite"`
				TotalCost      float64 `json:"totalCost"`
				InputCost      float64 `json:"inputCost"`
				OutputCost     float64 `json:"outputCost"`
				CacheReadCost  float64 `json:"cacheReadCost"`
				CacheWriteCost float64 `json:"cacheWriteCost"`
			} `json:"totals"`
			Aggregates struct {
				Messages struct {
					Total     int `json:"total"`
					User      int `json:"user"`
					Assistant int `json:"assistant"`
				} `json:"messages"`
			} `json:"aggregates"`
		}
		if err := json.Unmarshal(raw, &resp); err != nil {
			return statsLoadedMsg{err: err}
		}
		return statsLoadedMsg{stats: &sessionStats{
			inputTokens:       resp.Totals.Input,
			outputTokens:      resp.Totals.Output,
			cacheRead:         resp.Totals.CacheRead,
			cacheWrite:        resp.Totals.CacheWrite,
			totalCost:         resp.Totals.TotalCost,
			inputCost:         resp.Totals.InputCost,
			outputCost:        resp.Totals.OutputCost,
			cacheReadCost:     resp.Totals.CacheReadCost,
			cacheWriteCost:    resp.Totals.CacheWriteCost,
			totalMessages:     resp.Aggregates.Messages.Total,
			userMessages:      resp.Aggregates.Messages.User,
			assistantMessages: resp.Aggregates.Messages.Assistant,
		}}
	}
}

// Update applies msg. A question that msg hands the keyboard to, by emptying
// the composer or closing a prompt, holds its keys as a new one does.
func (m chatModel) Update(msg tea.Msg) (chatModel, tea.Cmd) {
	var waiting *pendingAsk
	if m.ask != nil && m.ask.form != nil && !m.formHasKeys() {
		waiting = m.ask
	}
	next, cmd := m.update(msg)
	if waiting != nil && next.ask == waiting && next.formHasKeys() {
		waiting.holdUntil = time.Now().Add(askKeyHold)
	}
	return next, cmd
}

func (m chatModel) update(msg tea.Msg) (chatModel, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case historyLoadedMsg:
		m.historyLoading = false
		switch {
		case msg.err != nil:
			m.appendMessage(chatMessage{
				role:   "system",
				errMsg: fmt.Sprintf("Could not load conversation history: %v", msg.err),
			})
		case len(msg.messages) > 0:
			lastTs := lastTimestampMs(msg.messages)
			// Server-imported rows keep gen=0 (the chatMessage zero
			// value) so any subsequent refresh treats them as
			// history-side and replaces them cleanly.
			hist := append(msg.messages, chatMessage{role: "separator", timestampMs: lastTs})
			m.messages = append(hist, m.messages...)
			m.recordCanonical(msg.messages)
		}
		m.updateViewport()
		// If a caller pre-seeded pendingMessages (e.g. `lucinate chat`
		// passing an auto-submit message), drain it now so the user
		// turn is appended *after* the history scrollback — matching
		// what they'd see typing it themselves.
		if len(m.pendingMessages) > 0 && !m.sending {
			m.sending = true
			return m, m.drainQueue()
		}
		return m, nil

	case agentSwitchFailedMsg:
		m.appendMessage(chatMessage{role: "system", errMsg: msg.err.Error()})
		m.updateViewport()
		return m, nil

	case modelSwitchedMsg:
		if msg.err != nil {
			m.appendMessage(chatMessage{role: "system", errMsg: msg.err.Error()})
		} else {
			m.modelID = msg.modelID
			m.appendMessage(chatMessage{
				role:    "system",
				content: fmt.Sprintf("Switched to %s", msg.modelID),
			})
		}
		m.updateViewport()
		// New model means a new context window — refresh the snapshot
		// so the header doesn't keep showing the previous model's window.
		return m, m.loadContextUsage()

	case contextUsageLoadedMsg:
		// Discard if the active session changed mid-flight (e.g. user
		// navigated away then back) — the snapshot would belong to a
		// different session.
		if msg.sessionKey == m.sessionKey {
			m.promptTokens = msg.promptTokens
			m.contextWindow = msg.contextWindow
		}
		return m, nil

	case backendStatusMsg:
		// A health-fetch error (OpenClaw) still produces a partially
		// populated payload; render that body and append the error
		// note as a separate system message so the user gets both.
		if msg.status != nil {
			m.appendMessage(chatMessage{
				role:    "system",
				content: formatBackendStatus(msg.status, msg.connName),
			})
		}
		if msg.err != nil {
			m.appendMessage(chatMessage{role: "system", errMsg: msg.err.Error()})
		}
		m.updateViewport()
		return m, nil

	case thinkingChangedMsg:
		if msg.err != nil {
			m.appendMessage(chatMessage{role: "system", errMsg: msg.err.Error()})
		} else {
			m.thinkingLevel = msg.level
			display := msg.level
			if display == "" || display == "off" {
				display = "off"
			}
			m.appendMessage(chatMessage{
				role:    "system",
				content: fmt.Sprintf("Thinking level set to %s", display),
			})
		}
		m.updateViewport()
		return m, nil

	case sessionCompactedMsg:
		if msg.err != nil {
			m.replacePendingSystem(chatMessage{role: "system", errMsg: fmt.Sprintf("compact failed: %v", msg.err)})
		} else {
			m.replacePendingSystem(chatMessage{role: "system", content: "Session compacted."})
		}
		m.updateViewport()
		return m, nil

	case sessionClearedMsg:
		if msg.err != nil {
			m.replacePendingSystem(chatMessage{role: "system", errMsg: fmt.Sprintf("clear session failed: %v", msg.err)})
		} else {
			m.sessionKey = msg.newSessionKey
			m.messages = nil
			m.appendMessage(chatMessage{role: "system", content: "Session cleared. Starting fresh."})
		}
		m.updateViewport()
		return m, nil

	case cronResolveMsg:
		switch {
		case msg.err != nil:
			m.appendMessage(chatMessage{role: "system", errMsg: fmt.Sprintf("cron lookup failed: %v", msg.err)})
		case len(msg.matches) == 0:
			m.appendMessage(chatMessage{role: "system", errMsg: fmt.Sprintf("no cron job matching %q — use /crons to browse jobs", msg.query)})
		case len(msg.matches) > 1:
			var b strings.Builder
			fmt.Fprintf(&b, "%d cron jobs match %q — re-run /cron with the exact id:", len(msg.matches), msg.query)
			for _, j := range msg.matches {
				fmt.Fprintf(&b, "\n  %s  (id: %s, %s)", displayJobName(j), j.ID, formatSchedule(j.Schedule))
			}
			m.appendMessage(chatMessage{role: "system", errMsg: b.String()})
		default:
			cron, ok := m.backend.(backend.CronBackend)
			if !ok {
				m.appendMessage(chatMessage{role: "system", errMsg: "/cron is not available on this connection"})
				break
			}
			job := msg.matches[0]
			id := job.ID
			name := displayJobName(job)
			prompt := fmt.Sprintf("Run cron job %q now? (schedule: %s, next run: %s) (y/n)", name, formatSchedule(job.Schedule), formatAbsTime(job.State.NextRunAtMs))
			m.pendingConfirm = &pendingConfirmation{
				prompt:        prompt,
				runningStatus: fmt.Sprintf("Running %s...", name),
				action: func() tea.Cmd {
					return func() tea.Msg {
						err := cron.CronRun(context.Background(), id, true)
						return chatCronRanMsg{jobName: name, err: err}
					}
				},
			}
			m.appendMessage(chatMessage{role: "system", content: prompt, confirmPrompt: true})
		}
		m.updateViewport()
		return m, nil

	case chatCronRanMsg:
		if msg.err != nil {
			m.replacePendingSystem(chatMessage{role: "system", errMsg: fmt.Sprintf("cron run failed: %v", msg.err)})
		} else {
			m.replacePendingSystem(chatMessage{role: "system", content: fmt.Sprintf("Triggered %q.", msg.jobName)})
		}
		m.updateViewport()
		return m, nil

	case statsLoadedMsg:
		if msg.err == nil && msg.stats != nil {
			m.stats = msg.stats
		}
		// A /stats typed by the user must always end in an answer, never in
		// a placeholder: report the table, the error, or (for a backend that
		// answered with nothing) that stats are unavailable here.
		if m.statsRequested {
			m.statsRequested = false
			switch {
			case msg.err != nil:
				m.appendMessage(chatMessage{
					role:   "system",
					errMsg: fmt.Sprintf("Stats unavailable: %v", msg.err),
				})
			case msg.stats == nil:
				m.appendMessage(chatMessage{
					role:   "system",
					errMsg: "/stats is not available on this connection",
				})
			default:
				m.appendMessage(chatMessage{role: "system", content: m.formatStatsTable()})
			}
			m.updateViewport()
		}
		return m, nil

	case chatAgentNamesLoadedMsg:
		m.agentNames = msg.names
		return m, nil

	case chatRoutineNamesLoadedMsg:
		m.routineNames = msg.names
		return m, nil

	case chatCronNamesLoadedMsg:
		m.cronNames = msg.names
		return m, nil

	case startRoutineMsg:
		cmd := m.startRoutine(msg.name)
		m.updateViewport()
		return m, cmd

	case skillsDiscoveredMsg:
		m.skills = msg.skills
		if len(m.skills) > 0 {
			m.appendMessage(chatMessage{
				role:    "system",
				content: fmt.Sprintf("%d agent skill(s) loaded — type /skills to list", len(m.skills)),
			})
			m.updateViewport()
		}
		return m, nil

	case historyRefreshMsg:
		if msg.err == nil && len(msg.messages) > 0 {
			// Merge: replace history-side rows with server-canonical
			// state, preserve the live tail (rows whose gen exceeds
			// the boundary captured at refresh-issue time). This makes
			// it safe to refresh mid-routine, mid-queue-drain, and
			// while a tool card is in flight — scenarios where the old
			// wholesale-replace would have wiped live state.
			m.mergeHistoryRefresh(msg.messages, msg.boundary)
			m.recordCanonical(msg.messages)
			m.spillAsk()
			m.applyLayout()
			m.updateViewport()
		}
		// History refresh fires after each completed turn — pull a
		// fresh prompt-token snapshot so the % keeps up with the
		// session's current context size.
		return m, tea.Batch(m.loadStats(), m.loadContextUsage())

	case askAnsweredMsg:
		if msg.err != nil {
			m.appendMessage(chatMessage{
				role:   "system",
				errMsg: fmt.Sprintf("could not answer the ask: %v", msg.err),
			})
			m.updateViewport()
		}
		return m, nil

	case approvalsLoadedMsg:
		return m, m.applyApprovals(msg)

	case approvalResolvedMsg:
		m.applyApprovalResolved(msg)
		return m, nil

	case approvalExpiredMsg:
		m.expireApproval(msg.id)
		return m, nil

	case questionsLoadedMsg:
		m.applyQuestions(msg)
		return m, nil

	case formSentMsg:
		m.applyFormSent(msg)
		return m, nil

	case formPasteMsg:
		if m.formTyping() && m.ask.form == msg.form {
			msg.form.pasteRead(msg.msg)
			m.applyLayout()
			m.updateViewport()
		}
		return m, nil

	case tea.PasteMsg:
		if m.handleFormPaste(msg.Content) {
			return m, nil
		}

	case tea.KeyPressMsg:
		// What is typed into a question's field may be a secret.
		if m.ask == nil || m.ask.form == nil || !m.ask.form.typing {
			slog.Debug("key", "code", msg.Code, "mod", msg.Mod, "string", msg.String())
		}
		// A pending ask owns its keys first, so 'y' answers the approval
		// instead of becoming the first letter of the next message. It is
		// gated on an empty composer: a typed draft is the user's work and
		// answer keys are swallowed rather than allowed to edit it.
		if handled, cmd := m.handleAskKey(msg); handled {
			return m, cmd
		}
		switch msg.String() {
		case "esc":
			if m.pendingNavConfirm != nil {
				m.pendingNavConfirm = nil
				m.clearNotifications()
				m.notify("Cancelled — routine continues.")
				m.updateViewport()
				return m, nil
			}
			if m.activeRoutine != nil {
				var cmd tea.Cmd
				if m.sending {
					cmd = m.cancelTurn()
				}
				m.endRoutine("cancelled")
				m.updateViewport()
				return m, cmd
			}
			if m.sending {
				return m, m.cancelTurn()
			}
			if m.transcript {
				return m, func() tea.Msg { return goBackFromCronTranscriptMsg{} }
			}
			// Nothing in flight: esc means "back", the same promise every
			// other screen keeps (pickers, forms). It steps back to the
			// view this chat was opened from — picker, sessions browser,
			// or crons list — not always the picker.
			label := m.backLabel
			if label == "" {
				label = "Switching agents"
			}
			return m, m.gateNavigation(label, true, func() tea.Msg { return goBackFromChatMsg{} })
		case "tab":
			if ctx, ok := m.completionAtCursor(); ok {
				m.handleCompletionTab(ctx)
			}
			return m, nil
		case "shift+tab":
			if m.completion.cycling && len(m.completion.cycleCandidates) > 0 {
				if ctx, ok := m.completionAtCursor(); ok {
					value := m.textarea.Value()
					n := len(m.completion.cycleCandidates)
					m.completion.cycleIndex = (m.completion.cycleIndex - 1 + n) % n
					pick := m.completion.cycleCandidates[m.completion.cycleIndex]
					newValue := value[:ctx.start] + pick + value[ctx.cursorByte:]
					setTextareaToValueWithCursor(&m.textarea, newValue, ctx.start+len(pick))
				}
				return m, nil
			}
			if m.activeRoutine != nil {
				m.cycleRoutineMode()
				m.updateViewport()
			}
			return m, nil
		case "up":
			// Recall the most recent queued message into the input for editing
			// or deletion. Only when the input is empty, so multi-line cursor
			// movement is preserved.
			if m.textarea.Value() == "" && len(m.pendingMessages) > 0 {
				last := len(m.pendingMessages) - 1
				text := m.pendingMessages[last]
				m.pendingMessages = m.pendingMessages[:last]
				m.textarea.Reset()
				m.textarea.SetValue(text)
				m.textarea.CursorEnd()
				m.exitHistoryBrowse()
				m.refreshCompletionMenu()
				m.applyLayout()
				m.updateViewport()
				return m, nil
			}
			// Bash-style history recall: walk back through previously submitted
			// user messages when the input is empty (start a fresh walk) or the
			// textarea still holds the last value we placed there (continue
			// walking). When neither applies the keystroke falls through so the
			// textarea can move the cursor within multi-line content.
			if m.textarea.Value() == "" {
				if m.recallUserMessageAt(0) {
					m.refreshCompletionMenu()
					m.updateViewport()
					return m, nil
				}
			} else if m.inHistoryBrowse() {
				if m.recallUserMessageAt(m.historyBrowseIndex + 1) {
					m.refreshCompletionMenu()
					m.updateViewport()
					return m, nil
				}
				// Already at the oldest user message — stay put rather than
				// fall through, otherwise the textarea would move the cursor
				// to the start of the recalled line and the next up press
				// would no longer match historyBrowseValue.
				return m, nil
			}
		case "down":
			// Bash-style history walk forward. Only meaningful while browsing;
			// otherwise the keystroke falls through so the textarea can move
			// the cursor within multi-line content.
			if m.inHistoryBrowse() {
				if m.historyBrowseIndex == 0 {
					m.textarea.Reset()
					m.exitHistoryBrowse()
					m.refreshCompletionMenu()
					m.updateViewport()
					return m, nil
				}
				if m.recallUserMessageAt(m.historyBrowseIndex - 1) {
					m.refreshCompletionMenu()
					m.updateViewport()
					return m, nil
				}
			}
		case "enter":
			text := strings.TrimSpace(m.textarea.Value())
			if text == "" {
				// Empty Enter advances the active routine when manual or paused
				// and idle. Keeps the gesture out of the way of the textarea's
				// regular newline handling (alt+enter), which fires before this
				// branch only when there is content.
				if ar := m.activeRoutine; ar != nil && !m.sending {
					if (ar.mode == routines.ModeManual || ar.paused) && ar.sent < len(ar.routine.Steps) {
						m.clearNotifications()
						return m, m.sendNextRoutineStep()
					}
				}
				return m, nil
			}

			// Any non-empty submission (typed text, y/n on a confirm,
			// slash command, queued message) clears the ephemeral
			// notification rows above the input — the user has just
			// taken a meaningful action and any pending notifications
			// have either been read or no longer apply.
			m.clearNotifications()

			// Resolve a pending navigation-confirm prompt (a routine cancel
			// and/or queued-message discard). Done before the generic
			// pendingConfirm path because the nav gate must end the routine
			// synchronously so the log file is closed before the chatModel
			// is potentially replaced.
			if m.pendingNavConfirm != nil {
				m.textarea.Reset()
				m.refreshCompletionMenu()
				confirm := m.pendingNavConfirm
				hadRoutine := m.activeRoutine != nil
				m.pendingNavConfirm = nil
				// The prompt band is gone now the question is answered;
				// reflow so the viewport reclaims its row.
				m.applyLayout()
				lower := strings.ToLower(text)
				if lower == "y" || lower == "yes" {
					var cmds []tea.Cmd
					// Abort any in-flight turn and clear the send queue so a
					// follow-up startRoutineMsg (the /routine <name> path)
					// finds a clean controller with m.sending == false, and
					// no queued messages are left stranded on the outgoing
					// chat model.
					if m.sending {
						if cmd := m.cancelTurn(); cmd != nil {
							cmds = append(cmds, cmd)
						}
					}
					m.endRoutine("cancelled")
					if confirm.nav != nil {
						cmds = append(cmds, confirm.nav)
					}
					m.updateViewport()
					return m, tea.Batch(cmds...)
				}
				if hadRoutine {
					m.notify("Cancelled — routine continues.")
				} else {
					m.notify("Cancelled — queued messages kept.")
				}
				m.updateViewport()
				return m, nil
			}

			// Resolve a pending confirmation prompt.
			if m.pendingConfirm != nil {
				m.textarea.Reset()
				m.refreshCompletionMenu()
				confirm := m.pendingConfirm
				m.pendingConfirm = nil
				// The question has been answered, so drop its prompt row —
				// otherwise the "(y/n)" line lingers as if still pending.
				m.removeConfirmPrompt()
				lower := strings.ToLower(text)
				if lower == "y" || lower == "yes" {
					m.notify("Confirmed.")
					var spinnerCmd tea.Cmd
					if confirm.runningStatus != "" {
						m.appendMessage(chatMessage{
							role:    "system",
							content: confirm.runningStatus,
							pending: true,
						})
						spinnerCmd = m.ensureSpinnerTicking()
					}
					m.updateViewport()
					return m, tea.Batch(confirm.action(), spinnerCmd)
				}
				m.notify("Cancelled.")
				m.updateViewport()
				return m, nil
			}

			// Slash commands are local — handle immediately even while sending.
			if handled, cmd := m.handleSlashCommand(text); handled {
				m.textarea.Reset()
				m.refreshCompletionMenu()
				return m, cmd
			}

			if m.sending {
				// Queue the message for later delivery.
				m.textarea.Reset()
				m.refreshCompletionMenu()
				m.pendingMessages = append(m.pendingMessages, text)
				m.applyLayout()
				m.updateViewport()
				m.viewport.GotoBottom()
				return m, nil
			}

			m.textarea.Reset()
			m.refreshCompletionMenu()

			if strings.HasPrefix(text, "!!") {
				command := strings.TrimSpace(text[2:])
				if command == "" {
					return m, nil
				}
				m.appendMessage(chatMessage{role: "system", content: fmt.Sprintf("!! %s", command)})
				m.appendMessage(chatMessage{role: "system", content: "running on gateway..."})
				m.sending = true
				m.updateViewport()
				m.viewport.GotoBottom()
				cmds = append(cmds, m.execCommand(command))
				return m, tea.Batch(cmds...)
			}

			if strings.HasPrefix(text, "!") {
				command := strings.TrimSpace(text[1:])
				if command == "" {
					return m, nil
				}
				m.appendMessage(chatMessage{role: "system", content: fmt.Sprintf("$ %s", command)})
				m.appendMessage(chatMessage{role: "system", content: "running..."})
				m.sending = true
				m.updateViewport()
				m.viewport.GotoBottom()
				cmds = append(cmds, localExecCommand(command))
				return m, tea.Batch(cmds...)
			}

			sent := text
			if len(m.skills) > 0 {
				if expanded, ok := expandSkillReferences(text, m.skills); ok {
					sent = expanded
				}
			}
			m.appendMessage(chatMessage{role: "user", content: text})
			m.resetToolActivity()
			m.appendMessage(chatMessage{role: "assistant", streaming: true, awaitingDelta: true})
			m.sending = true
			if ar := m.activeRoutine; ar != nil && ar.logger != nil {
				ar.logger.WriteUser(text)
			}
			m.updateViewport()
			m.viewport.GotoBottom()
			cmds = append(cmds, m.sendMessage(sent), m.ensureSpinnerTicking())
			return m, tea.Batch(cmds...)
		}

	case execSubmittedMsg:
		if msg.err != nil {
			if len(m.messages) > 0 {
				last := &m.messages[len(m.messages)-1]
				if last.role == "system" && (last.content == "running..." || last.content == "running on gateway...") {
					last.content = ""
					last.errMsg = msg.err.Error()
				}
			}
			m.updateViewport()
			cmd := m.drainQueueSkipRefresh()
			return m, cmd
		}
		return m, nil

	case localExecFinishedMsg:
		if len(m.messages) > 0 {
			last := &m.messages[len(m.messages)-1]
			if last.role == "system" && last.content == "running..." {
				if msg.err != nil {
					last.content = ""
					last.errMsg = msg.err.Error()
				} else {
					output := msg.output
					if output == "" {
						output = "(no output)"
					}
					if msg.exitCode != 0 {
						output += fmt.Sprintf("\nexit code: %d", msg.exitCode)
					}
					last.content = output
				}
			}
		}
		m.updateViewport()
		cmd := m.drainQueueSkipRefresh()
		return m, cmd

	case chatSentMsg:
		if msg.err != nil {
			slog.Debug("send error", "err", msg.err)
			m.removeThinkingPlaceholder()
			m.appendMessage(chatMessage{
				role:   "assistant",
				errMsg: msg.err.Error(),
			})
			m.updateViewport()
			cmd := m.drainQueue()
			return m, cmd
		}
		m.runID = msg.runID
		return m, nil

	case chatAbortMsg:
		if msg.err != nil {
			slog.Debug("abort error", "err", msg.err)
		}
		return m, nil

	case GatewayEventMsg:
		ev := protocol.Event(msg)
		cmd := m.handleEvent(ev)
		return m, cmd

	case spinnerTickMsg:
		if !m.hasStreamingMessage() {
			m.spinnerTicking = false
			return m, nil
		}
		m.spinnerFrame = (m.spinnerFrame + 1) % len(spinnerFrames)
		m.updateViewport()
		return m, spinnerTickCmd()

	// In-app mouse selection over the transcript (see selection.go). These
	// return early so the events never reach the textarea or the viewport;
	// wheel events are a distinct message type and keep their existing path
	// through the passToViewport gate below.
	case tea.MouseClickMsg:
		m.handleMouseClick(msg)
		return m, nil

	case tea.MouseMotionMsg:
		m.handleMouseMotion(msg)
		return m, nil

	case tea.MouseReleaseMsg:
		cmd := m.handleMouseRelease(msg)
		return m, cmd
	}

	// Update sub-components.
	var cmd tea.Cmd
	m.textarea, cmd = m.textarea.Update(msg)
	if cmd != nil {
		cmds = append(cmds, cmd)
	}

	// Refresh the slash-command completion menu after the textarea has
	// consumed a keystroke. Tab/Shift+Tab return early above so this only
	// fires for keys that may have changed the input (typing, backspace,
	// arrow keys that move the cursor in/out of a slash token).
	if _, ok := msg.(tea.KeyPressMsg); ok {
		m.refreshCompletionMenu()
	}

	passToViewport := true
	switch msg.(type) {
	case tea.MouseWheelMsg:
		// Allow mouse wheel events through to the viewport.
	case tea.KeyPressMsg:
		km := msg.(tea.KeyPressMsg)
		switch km.Code {
		case tea.KeyPgUp, tea.KeyPgDown:
			// Allow scrolling keys through. Up/Down are reserved for
			// pending-message recall and bash-style history walking;
			// scrolling the conversation viewport with them would compete
			// with that and dump the user out of their history walk.
		default:
			passToViewport = false
		}
	}
	if passToViewport {
		m.viewport, cmd = m.viewport.Update(msg)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}

	return m, tea.Batch(cmds...)
}

// handleAskKey routes a keystroke to the pending ask. It returns
// handled=true when the key belonged to the ask (and the caller must not
// pass it to the textarea). A non-empty composer wins: every key goes to
// the textarea as normal, so a typed draft is never consumed by an answer.
func (m *chatModel) handleAskKey(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	if m.ask == nil {
		return false, nil
	}
	if m.ask.form != nil {
		return m.handleFormKey(msg)
	}
	if strings.TrimSpace(m.textarea.Value()) != "" {
		return false, nil
	}
	// The reply to a (y/n) confirmation is typed into the composer.
	if m.pendingConfirm != nil || m.pendingNavConfirm != nil {
		return false, nil
	}
	ask := m.ask
	key := msg.String()

	if time.Now().Before(ask.holdUntil) {
		switch key {
		case "y", "a", "s", "n", "esc":
			return true, nil
		}
		if ask.kind == "clarify" {
			return true, nil
		}
	}
	if ask.approval != nil {
		return m.handleApprovalKey(key)
	}

	switch ask.kind {
	case "approval":
		var choice, label string
		switch key {
		case "y":
			choice, label = ask.choiceFor("once"), "allow once"
		case "a":
			if !ask.offersAlways() {
				return false, nil
			}
			choice, label = ask.choiceFor("always"), "allow always"
		case "s":
			if !ask.offersSession() {
				return false, nil
			}
			choice, label = ask.choiceFor("session"), "allow for session"
		case "n", "esc":
			choice, label = ask.choiceFor("deny"), "deny"
		default:
			return false, nil
		}
		return true, m.answerAsk(choice, label)

	case "clarify":
		if len(ask.choices) > 0 {
			if key == "esc" {
				return true, m.answerAsk("", "")
			}
			if len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
				idx := int(key[0] - '1')
				if idx >= len(ask.choices) {
					return false, nil
				}
				choice := ask.choices[idx]
				return true, m.answerAsk(choice, choice)
			}
			return false, nil
		}

		// Free text: the buffer lives on the ask, never in the composer.
		switch key {
		case "esc":
			return true, m.answerAsk("", "")
		case "enter":
			return true, m.answerAsk(ask.answer, ask.answer)
		case "backspace":
			if ask.answer != "" {
				_, size := utf8.DecodeLastRuneInString(ask.answer)
				ask.answer = ask.answer[:len(ask.answer)-size]
				m.updateViewport()
			}
			return true, nil
		}
		if t := msg.Text; t != "" && !strings.HasPrefix(key, "ctrl+") && !strings.HasPrefix(key, "alt+") {
			ask.answer += t
			m.updateViewport()
			return true, nil
		}
		return false, nil
	}
	return false, nil
}

// answerAsk closes the panel, records what was answered, and sends the
// answer through the backend's optional AskBackend capability.
func (m *chatModel) answerAsk(answer, label string) tea.Cmd {
	ask := m.ask
	m.ask = nil

	b, ok := m.backend.(backend.AskBackend)
	if !ok {
		m.insertNote(chatMessage{
			role:    "system",
			content: "This connection cannot answer the ask; it will be denied when it times out.",
		})
		m.showNextAsk()
		m.applyLayout()
		m.updateViewport()
		return nil
	}

	m.insertNote(chatMessage{role: "system", content: "answered: " + label})
	m.showNextAsk()
	m.applyLayout()
	m.updateViewport()

	resp := backend.AskResponse{
		SessionKey: ask.sessionKey,
		RequestID:  ask.requestID,
		Token:      ask.token,
		Kind:       ask.kind,
	}
	if ask.kind == "approval" {
		resp.Choice = answer
	} else {
		resp.Answer = answer
	}
	return func() tea.Msg {
		return askAnsweredMsg{err: b.RespondAsk(context.Background(), resp)}
	}
}

// renderAskPanel draws the pending ask directly above the composer: the
// question (and command/cwd for an approval), then its choices or the key
// line that answers it.
// askerName names who is asking in the ask panel: the agent the chat is
// with, so the panel reads the same on any backend that can ask.
func (m *chatModel) askerName() string {
	if name := strings.TrimSpace(m.agentName); name != "" {
		return name
	}
	return "The agent"
}

func (m *chatModel) renderAskPanel() string {
	if m.ask == nil {
		return m.otherSessionsLine()
	}
	var lines []string
	if m.ask.approval != nil {
		lines = m.approvalPanelLines()
	} else if m.ask.form != nil {
		lines = m.ask.form.lines(m.askerName(), m.width, m.askBlockRows(), m.formBlocked())
	} else if m.ask.kind == "approval" {
		var line string
		switch {
		case m.ask.command != "":
			line = m.askerName() + " asks to run " + m.ask.command
			if m.ask.cwd != "" {
				line += " in " + m.ask.cwd
			}
		case m.ask.question != "":
			line = m.askerName() + " asks: " + m.ask.question
		default:
			line = m.askerName() + " asks to run a command"
		}
		lines = append(lines, m.wrapAskLine(line))
		if m.ask.description != "" {
			lines = append(lines, m.wrapAskLine(m.ask.description))
		}
		keys := []string{"y allow once"}
		if m.ask.offersSession() {
			keys = append(keys, "s allow for session")
		}
		if m.ask.offersAlways() {
			keys = append(keys, "a allow always")
		}
		keys = append(keys, "n deny")
		lines = append(lines, helpStyle.Render(strings.Join(keys, " · ")))
	} else {
		question := m.ask.question
		if question == "" {
			question = m.askerName() + " asks a question."
		}
		lines = append(lines, m.wrapAskLine(question))
		if len(m.ask.choices) > 0 {
			var b strings.Builder
			for i, choice := range m.ask.choices {
				if i > 0 {
					b.WriteString("  ")
				}
				fmt.Fprintf(&b, "%d) %s", i+1, choice)
			}
			lines = append(lines, m.wrapAskLine(b.String()))
		} else {
			if m.ask.answer != "" {
				lines = append(lines, "› "+m.ask.answer)
			}
			lines = append(lines, helpStyle.Render("type your answer, enter to send · esc to skip"))
		}
	}
	if n := len(m.askQueue); n > 0 {
		lines = append(lines, helpStyle.Render(fmt.Sprintf("%d more waiting", n)))
	}
	if other := m.otherSessionsLine(); other != "" {
		lines = append(lines, other)
	}
	panel := strings.Join(lines, "\n")
	if m.width > 0 {
		panel = navConfirmStyle.Width(m.width).Render(panel)
	}
	return panel
}

// wrapAskLine wraps one panel line to the chat width.
func (m *chatModel) wrapAskLine(s string) string {
	width := m.width
	if width <= 0 {
		return s
	}
	return wordWrap(s, width)
}

// askPanelHeight reports the rendered row count of the ask panel so
// applyLayout can reserve space for it. 0 when no ask is pending.
func (m *chatModel) askPanelHeight() int {
	s := m.renderAskPanel()
	if s == "" {
		return 0
	}
	return lipgloss.Height(s)
}

func (m *chatModel) sendMessage(text string) tea.Cmd {
	sessionKey := m.sessionKey
	b := m.backend
	skills := m.catalogParams()
	return func() tea.Msg {
		idemKey := fmt.Sprintf("lucinate-%d", time.Now().UnixNano())
		result, err := b.ChatSend(context.Background(), sessionKey, backend.ChatSendParams{
			Message:        text,
			IdempotencyKey: idemKey,
			Skills:         skills,
		})
		if err != nil {
			return chatSentMsg{err: err}
		}
		return chatSentMsg{runID: result.RunID}
	}
}

// cancelTurn aborts the active turn and clears pending messages.
func (m *chatModel) cancelTurn() tea.Cmd {
	if !m.sending || m.runID == "" {
		m.notify("Nothing to cancel.")
		m.updateViewport()
		return nil
	}
	b := m.backend
	sessionKey := m.sessionKey
	runID := m.runID
	m.pendingMessages = nil
	m.runID = ""
	m.sending = false
	// Stop streaming immediately so the spinner stops.
	if len(m.messages) > 0 {
		last := &m.messages[len(m.messages)-1]
		if last.role == "assistant" && last.streaming {
			last.streaming = false
			last.content += "\n[aborted]"
		}
	}
	m.notify("Cancelled.")
	// The queue was just cleared; reflow so the viewport reclaims the
	// footer rows the queued shadows occupied.
	m.applyLayout()
	m.updateViewport()
	return func() tea.Msg {
		err := b.ChatAbort(context.Background(), sessionKey, runID)
		return chatAbortMsg{err: err}
	}
}

// catalogParams converts the chat model's discovered skills into
// the protocol-neutral SkillCatalogEntry slice the backend expects.
// Returns nil when no skills are loaded so backends that no-op on
// empty input avoid an extra allocation per turn.
func (m *chatModel) catalogParams() []backend.SkillCatalogEntry {
	if len(m.skills) == 0 {
		return nil
	}
	out := make([]backend.SkillCatalogEntry, 0, len(m.skills))
	for _, s := range m.skills {
		out = append(out, backend.SkillCatalogEntry{Name: s.Name, Description: s.Description})
	}
	return out
}

// drainQueue sends the next queued message if any are pending.
// It should be called whenever m.sending would be set to false.
// Returns a tea.Cmd if a queued message was sent, nil otherwise.
func (m *chatModel) drainQueue() tea.Cmd {
	return m.drainQueueOpt(true)
}

// drainQueueSkipRefresh drains the queue without refreshing history when
// empty. Use this for command-execution paths where locally-added messages
// (e.g. "$ cmd" and output) would be lost by a server-side history refresh.
func (m *chatModel) drainQueueSkipRefresh() tea.Cmd {
	return m.drainQueueOpt(false)
}

func (m *chatModel) drainQueueOpt(refresh bool) tea.Cmd {
	if len(m.pendingMessages) == 0 {
		m.sending = false
		if refresh {
			// Queue fully drained — refresh history with a boundary
			// of m.gen-1 so the just-finalised turn (and everything
			// older) is replaced by server canonical state, while any
			// rows that arrive between issue and result (typically
			// none on this path, but possible) survive the merge.
			return tea.Batch(m.refreshHistoryAt(m.gen-1), m.loadStats())
		}
		return nil
	}

	text := m.pendingMessages[0]
	m.pendingMessages = m.pendingMessages[1:]
	// The queued-message footer just shrank by one; reflow so the viewport
	// reclaims that row whichever send path we take below.
	m.applyLayout()

	if strings.HasPrefix(text, "!!") {
		command := strings.TrimSpace(text[2:])
		if command == "" {
			m.sending = false
			return nil
		}
		m.appendMessage(chatMessage{role: "system", content: fmt.Sprintf("!! %s", command)})
		m.appendMessage(chatMessage{role: "system", content: "running on gateway..."})
		m.updateViewport()
		return m.execCommand(command)
	}

	if strings.HasPrefix(text, "!") {
		command := strings.TrimSpace(text[1:])
		if command == "" {
			m.sending = false
			return nil
		}
		m.appendMessage(chatMessage{role: "system", content: fmt.Sprintf("$ %s", command)})
		m.appendMessage(chatMessage{role: "system", content: "running..."})
		m.updateViewport()
		return localExecCommand(command)
	}

	sent := text
	if len(m.skills) > 0 {
		if expanded, ok := expandSkillReferences(text, m.skills); ok {
			sent = expanded
		}
	}
	m.appendMessage(chatMessage{role: "user", content: text})
	m.resetToolActivity()
	m.appendMessage(chatMessage{role: "assistant", streaming: true, awaitingDelta: true})
	if ar := m.activeRoutine; ar != nil && ar.logger != nil {
		ar.logger.WriteUser(text)
	}
	m.updateViewport()
	return tea.Batch(m.sendMessage(sent), m.ensureSpinnerTicking())
}

func (m *chatModel) setSize(w, h int) {
	m.width = w
	m.height = h

	// Recreate the glamour renderer with the new wrap width. In narrow mode the
	// body uses the full content width (no inline prefix), so size accordingly.
	contentWidth := w - 4
	wrapWidth := contentWidth - m.prefixWidth()
	if m.narrowLayout() {
		wrapWidth = contentWidth
	}
	if wrapWidth < 20 {
		wrapWidth = 20
	}
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle("dark"),
		glamour.WithWordWrap(wrapWidth),
	)
	if err == nil {
		m.renderer = renderer
		// Re-render any previously glamour-rendered messages so markdown
		// reflows when the terminal is resized.
		for i := range m.messages {
			if m.messages[i].rendered && m.messages[i].raw != "" {
				if out, rerr := m.renderer.Render(m.messages[i].raw); rerr == nil {
					m.messages[i].content = strings.TrimSpace(out)
				}
			}
		}
	}

	headerH := 1
	helpH := 1
	borderH := 2
	vpHeight := h - inputHeight - headerH - helpH - borderH - 2
	if m.hideInput {
		vpHeight = h - headerH - helpH - 2
	}

	m.viewport.SetWidth(w)
	m.baseViewportHeight = vpHeight
	m.applyLayout()

	m.textarea.SetWidth(w - 7)
	m.spillAsk()
	m.updateViewport()
}

// fitHeaderTitle places the token block on the right of the title bar.
// Everything is measured in display columns (not bytes), and the right
// block degrades through the caller's candidates — full, compact,
// percentage — before the title itself is truncated. The token block is
// never dropped while any of its forms fits, which is what happened when
// the header was merely a few columns short.
func fitHeaderTitle(left string, variants []string, width int) string {
	if width <= 0 {
		return left
	}
	for _, right := range variants {
		if right == "" {
			continue
		}
		if pad := width - displayWidth(left) - displayWidth(right); pad > 0 {
			return left + strings.Repeat(" ", pad) + right
		}
	}
	if n := len(variants); n > 0 {
		right := variants[n-1]
		if budget := width - displayWidth(right) - 1; budget > 4 {
			return ansi.Truncate(left, budget, "…") +
				strings.Repeat(" ", width-budget-displayWidth(right)) + right
		}
	}
	return ansi.Truncate(left, width, "…")
}

// headerView renders the chat header bar. It is a method rather than an
// inline block so cursorOffset() can measure the same string View() emits.
func (m chatModel) headerView() string {
	left := " lucinate"
	if m.connName != "" {
		left += " · " + m.connName
	}
	left += fmt.Sprintf(" — %s", m.agentName)
	if m.modelID != "" {
		model := m.modelID
		if i := strings.LastIndex(model, "/"); i >= 0 {
			model = model[i+1:]
		}
		left += " · " + model
	}
	if m.thinkingLevel != "" && m.thinkingLevel != "off" {
		left += " · think:" + m.thinkingLevel
	}
	if badge := connectionBadge(m.connState); badge != "" {
		left += " · " + badge
	}
	headerColor := m.prefs.HeaderColorFor(m.agentID)
	warnBadgeStyle := headerBadgeWarnStyle
	if headerColor != "" {
		warnBadgeStyle = warnBadgeStyle.Background(lipgloss.Color(headerColor))
	}
	if m.updateLatest != "" {
		left += " · " + warnBadgeStyle.Render("↑ "+m.updateLatest)
	}
	right := ""
	var rightVariants []string
	// The cumulative cost figure is opt-in (off by default): the token
	// counts and percentage stay, only the $ segment is conditional.
	// loadStats() still populates m.stats unconditionally, so flipping
	// the setting in /settings shows the figure without a reload.
	showCost := m.prefs.ShowCostEstimate
	cost := 0.0
	if m.stats != nil {
		cost = m.stats.totalCost
	}
	if m.contextWindow > 0 && m.promptTokens > 0 {
		// Per-session prompt-token snapshot from sessions.list — the
		// "live context" size for the latest turn. Capped at 999% so
		// a runaway value never widens the header.
		pct := m.promptTokens * 100 / m.contextWindow
		if pct > 999 {
			pct = 999
		}
		costFull, costCompact := "", ""
		if showCost {
			costFull = fmt.Sprintf("  $%.2f", cost)
			costCompact = fmt.Sprintf(" $%.2f", cost)
		}
		right = fmt.Sprintf("tokens: %s/%s (%d%%)%s ",
			formatTokensShort(m.promptTokens), formatTokensShort(m.contextWindow), pct, costFull)
		rightVariants = append(rightVariants,
			right,
			fmt.Sprintf("%s/%s %d%%%s ",
				formatTokensShort(m.promptTokens), formatTokensShort(m.contextWindow), pct, costCompact),
			fmt.Sprintf("%d%% ", pct),
		)
	} else if m.stats != nil {
		newTokens := m.stats.inputTokens + m.stats.outputTokens
		costFull, costCompact := "", ""
		if showCost {
			costFull = fmt.Sprintf("  $%.2f", cost)
			costCompact = fmt.Sprintf(" $%.2f", cost)
		}
		right = fmt.Sprintf("tokens: %s (%s cached)%s ",
			formatTokens(newTokens), formatTokens(m.stats.cacheRead), costFull)
		rightVariants = append(rightVariants,
			right,
			fmt.Sprintf("%s %s%s ", formatTokens(newTokens), formatTokens(m.stats.cacheRead), costCompact),
			fmt.Sprintf("%s ", formatTokens(newTokens)),
		)
	}
	// Degrade the right block rather than dropping it when the header is
	// narrow: the token block used to vanish entirely the moment it did
	// not fit, which read as "this session has no usage". headerStyle
	// pads one column each side, so the content box is two narrower.
	title := fitHeaderTitle(left, rightVariants, m.width-2)
	hdrStyle := headerStyle
	if headerColor != "" {
		hdrStyle = hdrStyle.Background(lipgloss.Color(headerColor))
	}
	header := hdrStyle.
		Width(m.width).
		Render(title)

	return header
}

// renderedLines counts the terminal rows a rendered region occupies.
func renderedLines(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

// cursorOffset is the column and row of the textarea's content inside the
// chat view, so the real terminal cursor can be placed on it.
//
// The region order mirrors View(). TestChatModel_CursorOffsetMatchesView
// pins the two together, so a layout change that forgets this cannot
// silently park the cursor on the wrong row.
func (m chatModel) cursorOffset() (x, y int, ok bool) {
	if m.hideInput || !m.textarea.Focused() {
		return 0, 0, false
	}
	rows := renderedLines(m.headerView())
	if n := m.renderInfoNotifications(); n != "" {
		rows += renderedLines(n)
	}
	rows += renderedLines(m.viewport.View())
	if menu, _ := m.renderCompletionMenu(); menu != "" {
		rows += renderedLines(menu)
	}
	if m.routineStatusLine() != "" {
		rows++
	}
	if s := m.renderToolActivity(); s != "" {
		rows += renderedLines(s)
	}
	if s := m.renderPendingMessages(); s != "" {
		rows += renderedLines(s)
	}
	if s := m.renderErrorNotifications(); s != "" {
		rows += renderedLines(s)
	}
	if s := m.renderNavConfirm(); s != "" {
		rows += renderedLines(s)
	}
	// The input box: the rounded border adds one row above the content and
	// one column on the left; the style's horizontal padding adds the
	// second column.
	return 2, rows + 1, true
}

// Cursor reports where the terminal's real cursor belongs, or nil when the
// input is hidden or unfocused.
//
// Using the real cursor — instead of the textarea's virtual one — is what
// keeps a single, correctly placed cursor. With the virtual cursor the app
// draws a block AND the terminal paints its own caret, which the user sees
// as two blinking cursors side by side.
func (m chatModel) Cursor() *tea.Cursor {
	cur := m.textarea.Cursor()
	if cur == nil {
		return nil
	}
	ox, oy, ok := m.cursorOffset()
	if !ok {
		return nil
	}
	cur.Position.X += ox
	cur.Position.Y += oy
	return cur
}

func (m chatModel) View() string {
	header := m.headerView()
	borderStyle := inputBorderStyle
	isRemoteExec := strings.HasPrefix(m.textarea.Value(), "!!")
	isLocalExec := !isRemoteExec && strings.HasPrefix(m.textarea.Value(), "!")
	if isRemoteExec {
		borderStyle = execBorderStyle
	} else if isLocalExec {
		borderStyle = localExecBorderStyle
	}

	var menu string
	if !m.hideInput {
		menu, _ = m.renderCompletionMenu()
	}

	var help string
	if isRemoteExec {
		help = helpStyle.Render(execPrefixStyle.Render(" remote command") + " — runs on gateway host")
	} else if isLocalExec {
		help = helpStyle.Render(localExecPrefixStyle.Render(" local command") + " — runs on this machine")
	} else if menu != "" {
		help = helpStyle.Render(fmt.Sprintf(" Tab: extend · Shift+Tab: back · %d matches", len(m.completion.candidates)))
	} else {
		value := m.textarea.Value()
		cursorByte := textareaCursorByteOffset(&m.textarea)
		token, suffix := m.slashCommandHint(value, cursorByte)
		if suffix == "" {
			token, suffix = m.agentNameHint(value, cursorByte)
		}
		if suffix == "" {
			token, suffix = m.routineNameHint(value, cursorByte)
		}
		if suffix == "" {
			token, suffix = m.cronNameHint(value, cursorByte)
		}
		if suffix != "" {
			help = helpStyle.Render(fmt.Sprintf(" %s%s — tab to complete", token, suffix))
		} else if m.hideInput {
			help = helpStyle.Render(" /help: commands")
		} else {
			// The esc hint names what esc does right now, in the same
			// priority order as the key handler: cancel whatever is in
			// flight (a pending confirm, an active routine, a turn in
			// progress), or step back when nothing is. A static "back"
			// told users mid-turn that esc would leave the chat — it
			// would not; it cancels the turn.
			escAction := "back"
			if m.pendingNavConfirm != nil || m.activeRoutine != nil || m.sending {
				escAction = "cancel"
			}
			helpText := fmt.Sprintf(" enter: send | alt+enter: newline | esc: %s | /help: commands", escAction)
			if n := len(m.pendingMessages); n > 0 {
				helpText += fmt.Sprintf(" | %d queued (up: edit last)", n)
			}
			help = helpStyle.Render(helpText)
		}
	}

	routineStatus := ""
	if line := m.routineStatusLine(); line != "" {
		routineStatus = m.routineStatusStyle().Width(m.width).Render(line)
	}
	// Notifications split by kind: informational ones (e.g. "copied … to
	// clipboard") pin to the top just below the header; error ones drop to
	// the very bottom, below the queued-message footer and just above the
	// input, next to where the user will act on them.
	infoNotifications := m.renderInfoNotifications()
	errorNotifications := m.renderErrorNotifications()
	toolStrip := m.renderToolActivity()
	pending := m.renderPendingMessages()
	navConfirm := m.renderNavConfirm()
	askPanel := m.renderAskPanel()

	// The View is assembled top→bottom in this region order:
	//   header
	//   info notifications   (top, below the status bar)
	//   viewport             (the scrollable transcript)
	//   completion menu
	//   routine status
	//   tool-activity strip  (what's running)
	//   queued messages      (what's next)
	//   error notifications  (below the queue)
	//   nav-confirm prompt   (bottommost, directly above the input)
	//   input
	//   help
	if m.hideInput {
		parts := []string{header}
		if infoNotifications != "" {
			parts = append(parts, infoNotifications)
		}
		parts = append(parts, m.viewport.View())
		if routineStatus != "" {
			parts = append(parts, routineStatus)
		}
		if toolStrip != "" {
			parts = append(parts, toolStrip)
		}
		if pending != "" {
			parts = append(parts, pending)
		}
		if errorNotifications != "" {
			parts = append(parts, errorNotifications)
		}
		if navConfirm != "" {
			parts = append(parts, navConfirm)
		}
		if askPanel != "" {
			parts = append(parts, askPanel)
		}
		parts = append(parts, help)
		return lipgloss.JoinVertical(lipgloss.Left, parts...)
	}

	input := borderStyle.
		Width(m.width - 4).
		Render(m.textarea.View())

	parts := []string{header}
	if infoNotifications != "" {
		parts = append(parts, infoNotifications)
	}
	parts = append(parts, m.viewport.View())
	if menu != "" {
		parts = append(parts, menu)
	}
	if routineStatus != "" {
		parts = append(parts, routineStatus)
	}
	if toolStrip != "" {
		parts = append(parts, toolStrip)
	}
	if pending != "" {
		parts = append(parts, pending)
	}
	if errorNotifications != "" {
		parts = append(parts, errorNotifications)
	}
	if navConfirm != "" {
		parts = append(parts, navConfirm)
	}
	if askPanel != "" {
		parts = append(parts, askPanel)
	}
	parts = append(parts, input, help)
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}
