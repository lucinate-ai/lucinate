package tui

import (
	"github.com/a3tai/openclaw-go/protocol"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/client"
	"github.com/lucinate-ai/lucinate/internal/config"
)

// chatMessage represents a single message in the conversation.
type chatMessage struct {
	role          string // "user", "assistant", "system", or "separator"
	content       string
	raw           string // original markdown source when rendered is true; used to re-render on resize
	thinking      string // reasoning/intermediate thought content from the model
	streaming     bool
	awaitingDelta bool   // true for the pre-response spinner placeholder, before any delta arrives
	runID         string // run a streaming assistant reply belongs to
	missedEvents  bool   // events were lost since the reply was last updated; see applyDelta
	pending       bool   // system-row in-progress marker; the renderer appends a spinner glyph until cleared
	confirmPrompt bool   // system-row holding a y/n confirmation question; removed once the user answers
	errMsg        string
	rendered      bool  // true if content has been glamour-rendered (contains ANSI codes)
	timestampMs   int64 // unix millis; only used by "separator" rows to label resume time

	// gen is the chatModel.gen counter at the moment this row was
	// appended. It partitions the message list into a "history-side"
	// portion (rows whose gen ≤ the refresh boundary, replaced from
	// server canonical state) and a "live tail" (rows whose gen >
	// boundary, preserved across the merge). Rows imported from server
	// history (via fetchHistory) leave this as the zero value, which
	// reads as "older than any live turn" — i.e. always replaceable.
	gen uint64
}

// toolActivity is one tool invocation tracked in the live tool-activity
// strip rendered above the input while a turn is in flight. Tool calls are
// kept off the message list — unlike the earlier inline tool cards — so
// they no longer split the streaming assistant row. That split was what
// made cumulative deltas (which carry the whole turn's text so far) render
// from the top again after every tool call, duplicating everything before
// it. On turn completion the strip collapses into a single summary line.
type toolActivity struct {
	name     string
	callID   string
	argsLine string // single-line summary of the tool arguments
	state    string // "running", "success", "error"
	errText  string // human-readable detail when state == "error"
}

// sessionStats holds token usage stats for display.
type sessionStats struct {
	inputTokens       int
	outputTokens      int
	cacheRead         int
	cacheWrite        int
	totalCost         float64
	inputCost         float64
	outputCost        float64
	cacheReadCost     float64
	cacheWriteCost    float64
	totalMessages     int
	userMessages      int
	assistantMessages int
}

// historyLoadedMsg is returned when chat history is fetched.
type historyLoadedMsg struct {
	messages []chatMessage
	err      error
}

// historyRefreshMsg merges server-canonical history into the message
// list after a response completes. boundary is the chatModel.gen value
// captured at the moment the refresh was issued; the merge keeps every
// existing row with gen > boundary (the live tail — placeholder for the
// next turn, in-flight tool cards, system rows the user is actively
// looking at) and replaces everything ≤ boundary with the fetched
// server history. The two halves are then concatenated, server first.
type historyRefreshMsg struct {
	messages []chatMessage
	boundary uint64
	err      error
}

// chatSentMsg is returned after a message is sent.
type chatSentMsg struct {
	runID string
	err   error
}

// chatAbortMsg is returned after a cancel request is sent.
type chatAbortMsg struct {
	err error
}

// statsLoadedMsg is returned when session usage stats are fetched.
type statsLoadedMsg struct {
	stats *sessionStats
	err   error
}

// GatewayEventMsg wraps a gateway event for the bubbletea loop.
// Exported so main.go can send events via p.Send().
type GatewayEventMsg protocol.Event

// goBackMsg signals the AppModel to return to agent selection.
type goBackMsg struct{}

// goBackFromChatMsg signals the AppModel to return from chat to the view
// the chat was opened from (the agent picker, the sessions browser, or the
// crons list), rather than always to the picker like goBackMsg.
type goBackFromChatMsg struct{}

// requestExitMsg asks the AppModel to honour a user quit request
// (/quit, /exit, the Quit action). Views emit it instead of tea.Quit
// so the AppModel can apply the host-appropriate exit policy in one
// place: terminate via the host callback, fall back to tea.Quit, or —
// on a host whose OS forbids self-termination — surface a notice
// rather than tearing down the TUI loop behind a still-mounted view.
type requestExitMsg struct{}

// modelSwitchedMsg is returned after switching models.
type modelSwitchedMsg struct {
	modelID string
	err     error
}

// contextUsageLoadedMsg carries a per-session context-usage snapshot
// (numerator + denominator for the header's "N/W (P%)" display),
// sourced from the entry in sessions.list that matches the active
// session key. Both fields are 0 when the entry can't be found or
// the gateway didn't advertise the values.
type contextUsageLoadedMsg struct {
	sessionKey    string
	promptTokens  int // input + cache read + cache write for the latest turn (no output)
	contextWindow int
}

// showModelPickerMsg signals the AppModel to switch to the model picker.
type showModelPickerMsg struct {
	sessionKey     string
	currentModelID string
}

// goBackFromModelPickerMsg signals the AppModel to return to the chat view.
type goBackFromModelPickerMsg struct{}

// modelsLoadedMsg is returned when the model list is fetched for the picker.
type modelsLoadedMsg struct {
	models []protocol.ModelChoice
	err    error
}

// execSubmittedMsg signals the exec request was submitted (output comes via events).
type execSubmittedMsg struct {
	err error
}

// localExecFinishedMsg carries the result of a locally executed command.
type localExecFinishedMsg struct {
	output   string
	exitCode int
	err      error
}

// agentCreatedMsg is returned when an agent is created via the API.
type agentCreatedMsg struct {
	name string
	err  error
}

// sessionCreatedMsg is returned when a session is created for a non-default agent.
type sessionCreatedMsg struct {
	sessionKey string
	agentID    string
	agentName  string
	modelID    string
	err        error
}

// agentSwitchFailedMsg signals that `/agent <name>` could not resolve or
// switch to an agent. Rendered inline in the chat view rather than bouncing
// the user back to the picker, so a typo doesn't lose chat context.
type agentSwitchFailedMsg struct {
	err error
}

// chatAgentNamesLoadedMsg delivers agent display names to the chat model
// for `/agent <TAB>` completion. Empty names slice on backend error is
// acceptable — completion silently degrades.
type chatAgentNamesLoadedMsg struct {
	names []string
}

// chatRoutineNamesLoadedMsg delivers routine names to the chat model for
// `/routine <TAB>` completion.
type chatRoutineNamesLoadedMsg struct {
	names []string
}

// chatCronNamesLoadedMsg delivers cron job names to the chat model for
// `/cron <TAB>` completion. Unlike routines (local files), these come from
// a CronsList round-trip, so the slice is a startup snapshot.
type chatCronNamesLoadedMsg struct {
	names []string
}

// startRoutineMsg requests the chat model to begin a routine. Issued
// from the routine-cancel-and-replace path: when the user confirms a
// `/routine X` while another routine is running, the gate first
// cancels the active routine and then dispatches this msg, which
// invokes startRoutine on a now-idle controller.
type startRoutineMsg struct {
	name string
}

// showRoutinesMsg signals the AppModel to switch to the routines manager.
//
// prefillSteps, when non-empty, opens the manager directly into the
// new-routine form with one step per element, name + mode + log left
// blank for the user to fill in. Used by `/export routine` so the
// session's user prompts become a saveable routine without leaving
// the TUI.
type showRoutinesMsg struct {
	prefillSteps []string
}

// goBackFromRoutinesMsg signals the AppModel to return to the chat view
// from the routines manager.
type goBackFromRoutinesMsg struct{}

// routinesChangedMsg is dispatched after CRUD inside the routines manager
// so the chat model can re-scan routine names for autocompletion.
type routinesChangedMsg struct{}

// skillsDiscoveredMsg is returned when skill discovery completes.
type skillsDiscoveredMsg struct {
	skills []agentSkill
}

// showSessionsMsg signals the AppModel to switch to the session browser.
type showSessionsMsg struct {
	agentID   string
	agentName string
	modelID   string
	mainKey   string
}

// sessionSelectedMsg is returned when the user picks a session to
// restore. Most senders (the session browser) leave agentID empty and
// the AppModel falls back to the session view's known agentID;
// crossviews like the cron browser populate it explicitly so the chat
// model is constructed with the right agent context.
type sessionSelectedMsg struct {
	sessionKey string
	agentID    string
	agentName  string
	modelID    string
}

// cronTranscriptMsg opens a read-only transcript view for a cron job
// reconstructed from the run log. Distinct from sessionSelectedMsg
// because cron-isolated runs don't persist a queryable chat session —
// the run-log payload + summary/error is the source of truth.
type cronTranscriptMsg struct {
	job       protocol.CronJob
	runs      []protocol.CronRunLogEntry
	agentName string
}

// goBackFromSessionsMsg signals the AppModel to return to the chat view.
type goBackFromSessionsMsg struct{}

// sessionsLoadedMsg is returned when the session list is fetched.
type sessionsLoadedMsg struct {
	sessions []sessionItem
	err      error
}

// newSessionCreatedMsg is returned when a new session is created from the browser.
type newSessionCreatedMsg struct {
	sessionKey string
	agentName  string
	modelID    string
	err        error
}

// showConfigMsg signals the AppModel to switch to the config view.
type showConfigMsg struct{}

// mouseModeMsg asks the AppModel to change (or report) terminal mouse
// capture. The CLI leaves capture off by default so click-drag runs the
// terminal's native text selection; turning it on enables mouse-wheel
// scrolling of the chat history at the cost of native selection. action is
// one of "on", "off", "toggle", or "status" (report only, no change).
type mouseModeMsg struct {
	action string
}

// goBackFromConfigMsg signals the AppModel to return from the config
// view to whichever view opened it (chat, the connections list, or the
// agent list).
type goBackFromConfigMsg struct{}

// showAskConfigMsg signals the AppModel to open the ask-command-defaults
// sub-screen from the config view.
type showAskConfigMsg struct{}

// askConfigClosedMsg carries the saved preferences when the
// ask-config sub-screen closes, and signals the AppModel to return to
// the config view.
type askConfigClosedMsg struct {
	prefs config.Preferences
}

// prefsUpdatedMsg carries updated preferences after a config toggle.
type prefsUpdatedMsg struct {
	prefs config.Preferences
}

// backendStatusMsg is returned after collecting the cross-backend
// /status payload. connName is the active connection's display name
// captured at dispatch time so the renderer doesn't have to reach
// back into the chat model.
type backendStatusMsg struct {
	status   *backend.BackendStatus
	connName string
	err      error
}

// thinkingChangedMsg is returned after changing the thinking level.
type thinkingChangedMsg struct {
	level string
	err   error
}

// sessionCompactedMsg is returned after compacting a session.
type sessionCompactedMsg struct{ err error }

// sessionClearedMsg is returned after clearing (deleting) a session.
type sessionClearedMsg struct {
	err           error
	newSessionKey string
}

// spinnerTickMsg advances the streaming-response placeholder animation.
type spinnerTickMsg struct{}

// connectAttemptMsg requests AppModel to begin a connect attempt for
// the given connection. Used both at startup (Initial connection) and
// when the user picks a connection from the picker.
type connectAttemptMsg struct {
	connection *config.Connection
}

// connectResultMsg carries the outcome of a Connect call. On success
// the new client is published to the app-layer driver via
// onClientChanged and the TUI advances to the agent picker. On
// recoverable auth errors AppModel transitions to an auth-modal
// sub-state. On other errors it returns to the connections picker
// with an error banner.
type connectResultMsg struct {
	connection *config.Connection
	backend    backend.Backend
	authNeed   authRecovery
	err        error
}

// authRecovery describes which auth-modal flow a connect error wants.
// "none" means no recovery offered (a generic error).
type authRecovery int

const (
	authRecoveryNone authRecovery = iota
	authRecoveryTokenMismatch
	authRecoveryTokenMissing
	authRecoveryAPIKey
	authRecoveryNotPaired
)

// authResolvedMsg is sent after the user has resolved an auth-recovery
// modal. The TUI re-runs Connect with whatever state the modal mutated
// (cleared token, reset identity, stored a new pre-shared token).
type authResolvedMsg struct {
	connection *config.Connection
	backend    backend.Backend
	cancelled  bool
}

// showConnectionsMsg signals the AppModel to switch to the connections
// picker (mid-session, via /connections).
type showConnectionsMsg struct{}

// connectionPickedMsg is emitted by the connections picker when the
// user chooses a connection. AppModel turns it into a connectAttemptMsg.
type connectionPickedMsg struct {
	connection *config.Connection
}

// connectionsChangedMsg is emitted by the connections picker after a
// CRUD operation. The TUI uses it to re-render and notify the embedder.
type connectionsChangedMsg struct{}

// ConnStateMsg carries a gateway connection-state transition from the
// reconnect supervisor into the bubbletea event loop. Exported so main.go
// can dispatch it via p.Send().
type ConnStateMsg struct {
	Status  client.ConnStatus
	Attempt int
	Err     error
}

// showCronsMsg signals the AppModel to switch to the cron browser.
// filterAgentID empty means "show jobs across all agents".
type showCronsMsg struct {
	filterAgentID string
	filterLabel   string // "all agents" or the agent's name; rendered in the header
}

// goBackFromCronsMsg signals the AppModel to return from the cron view.
type goBackFromCronsMsg struct{}

// showRoomsMsg signals the AppModel to switch to the rooms view (Hermes
// hosted "Bot Mode" group chats).
type showRoomsMsg struct{}

// goBackFromRoomsMsg signals the AppModel to return from the rooms view
// to the chat it was opened from.
type goBackFromRoomsMsg struct{}

// goBackFromCronTranscriptMsg signals the AppModel to return from the
// read-only cron transcript view (a chat model with transcript=true)
// to the cron detail screen that opened it. The cronsModel's subset/
// selectedID is preserved across the transcript hop, so resuming
// viewCrons drops back into the right detail page.
type goBackFromCronTranscriptMsg struct{}

// cronsLoadedMsg is returned when the cron job list is fetched.
type cronsLoadedMsg struct {
	jobs []protocol.CronJob
	err  error
}

// cronRunsLoadedMsg is returned when run history for a specific job is fetched.
type cronRunsLoadedMsg struct {
	jobID   string
	entries []protocol.CronRunLogEntry
	err     error
}

// cronJobToggledMsg is returned after flipping a job's enabled flag.
type cronJobToggledMsg struct {
	jobID   string
	enabled bool
	err     error
}

// cronJobRanMsg is returned after a manual run-now request completes.
type cronJobRanMsg struct{ err error }

// cronJobSavedMsg is returned after creating or updating a cron job.
type cronJobSavedMsg struct {
	jobID string
	err   error
}

// cronJobRemovedMsg is returned after deleting a cron job.
type cronJobRemovedMsg struct {
	jobID string
	err   error
}

// cronResolveMsg carries the outcome of resolving a `/cron <name>` argument
// against the gateway cron list. matches holds every job the query matched
// (Names are not unique, so zero, one, or many are all possible); err is set
// when the CronsList call itself failed.
type cronResolveMsg struct {
	query   string
	matches []protocol.CronJob
	err     error
}

// chatCronRanMsg is returned after a `/cron <name>` confirmation triggers a
// run. It is deliberately distinct from cronJobRanMsg (which cronsModel
// consumes) so the chat model owns its own result row and can name the job.
type chatCronRanMsg struct {
	jobName string
	err     error
}

// updateCheckDoneMsg carries the outcome of the startup update check.
// It always fires when a check runs (so the AppModel can persist the
// new last-check timestamp on the main loop, never racing the config
// view's writer); Newer is true only when the user should see a badge.
type updateCheckDoneMsg struct {
	At         int64  // unix seconds when the check completed
	LatestSeen string // manifest version, or "" when the check returned nothing
	Newer      bool   // true iff badge should appear (also implies caller hasn't already seen Latest)
	URL        string // release URL when Newer is true
}
