package tui

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/config"
)

type viewState int

const (
	viewConnections viewState = iota
	viewConnecting
	viewSelect
	viewChat
	viewSessions
	viewConfig
	viewAskConfig
	viewCrons
	viewModelPicker
	viewRoutines
	viewRooms
)

// BackendFactory builds an unconnected backend.Backend for a stored
// connection. The TUI owns Connect (so it can route auth errors into
// modal recovery flows). Embedders pass a factory whose
// implementation chooses the right concrete backend (OpenClaw,
// OpenAI-compat, ...) based on Connection.Type.
type BackendFactory func(*config.Connection) (backend.Backend, error)

// AppOptions configures an AppModel. Embedders that drive the program
// from a platform-native input surface set HideInputArea; see
// app.RunOptions for the full rationale.
type AppOptions struct {
	HideInputArea   bool
	HideActionHints bool
	DisableExitKeys bool

	// OnExit, if non-nil, is invoked when the user requests a quit
	// (/quit, the Quit action, q on a navigation screen, ctrl+c) and
	// makes the host responsible for tearing the program down. It exists
	// for embedders mounted inside a host whose own surface outlives the
	// TUI loop: there, tea.Quit would stop rendering but leave the host
	// view showing a frozen frame, so instead the program asks the host
	// to terminate (and let its teardown path call Program.Quit). When
	// set it takes precedence over DisableExitKeys. The CLI leaves it nil
	// and relies on tea.Quit. See app.RunOptions for the full rationale.
	OnExit func()

	// BrightCursor pins the chat textarea cursor's on-frame to ANSI 15
	// (bright white) instead of Bubbles' default ANSI 7. See
	// app.RunOptions for the full rationale; this is the unexported
	// plumbing.
	BrightCursor bool

	// Store, when non-nil, enables managed mode: the TUI owns the
	// connection lifecycle, runs the connections picker as the entry
	// view (or auto-picks via the same decision tree the resolver
	// uses), and surfaces the /connections command. Mutually
	// exclusive with passing a pre-connected backend to NewApp.
	Store *config.Connections

	// Initial is the connection the TUI will attempt first when in
	// managed mode. A nil Initial drops the user into the picker.
	Initial *config.Connection

	// InitialAgent / InitialSession / InitialMessage are the
	// pre-resolution overrides used by `lucinate chat`. See
	// app.RunOptions for the full rationale; this is the unexported
	// plumbing. Each is consumed once at the transition that would
	// otherwise have prompted the user, and the AppModel clears them
	// on auth-cancel / connect-failure / `/connections` so a different
	// connection's picker doesn't inherit the original intent.
	InitialAgent   string
	InitialSession string
	InitialMessage string

	// BackendFactory is required in managed mode; it constructs an
	// unconnected backend for a chosen connection.
	BackendFactory BackendFactory

	// OnBackendChanged is invoked after a successful connect — the
	// app-layer driver uses this to rewire the events pump and
	// supervisor onto the new backend. Nil in legacy mode.
	OnBackendChanged func(backend.Backend)

	// OnConnectionsChanged is invoked after any CRUD operation
	// (add/edit/delete/MarkUsed) so embedders can persist the store.
	// Nil in legacy mode.
	OnConnectionsChanged func(config.Connections)

	// OnInputFocusChanged, if non-nil, is invoked whenever the active
	// view's preferred input mode changes. See app.RunOptions for the
	// full rationale; this is the unexported plumbing.
	OnInputFocusChanged func(wantsInput bool)

	// OnActionsChanged, if non-nil, is invoked whenever the active
	// view's set of exposed Actions changes. See app.RunOptions for
	// the full rationale; this is the unexported plumbing.
	OnActionsChanged func(actions []Action)

	// OnFocusedFieldChanged, if non-nil, is invoked whenever the
	// active view's focused text-input changes (Tab/Shift-Tab inside a
	// form, or entry into a new view that lands focus on a different
	// field). The string is the new field's current value at the
	// moment of transition, so embedders driving an external input
	// surface (a native-platform host's text field, say) can hydrate
	// it to match. See app.RunOptions for the full rationale.
	OnFocusedFieldChanged func(value string)
}

// AppModel is the root bubbletea model.
type AppModel struct {
	state            viewState
	connectionsModel connectionsModel
	connectingModel  connectingModel
	selectModel      selectModel
	chatModel        chatModel
	sessionsModel    sessionsModel
	configModel      configModel
	askConfigModel   askConfigModel
	cronsModel       cronsModel
	modelPicker      modelPickerModel
	routinesModel    routinesModel
	roomsModel       roomsModel
	backend          backend.Backend
	activeConn       *config.Connection // the connection backend belongs to; rendered in status bars
	store            *config.Connections
	backendFactory   BackendFactory
	onBackendChanged func(backend.Backend)
	onConnsChanged   func(config.Connections)
	prefs            config.Preferences
	width            int
	height           int
	hideInput        bool
	hideActionHints  bool
	disableExitKeys  bool
	onExit           func()
	brightCursor     bool
	managed          bool

	// configReturn records the view that opened the settings screen so
	// Esc / Back returns there rather than always to chat. The settings
	// screen is reachable from chat (/settings), the connections list,
	// and the agent list, none of which share a fixed parent.
	configReturn viewState

	// mouseCapture toggles SGR mouse tracking. On by default: the wheel
	// scrolls the chat history (and is never translated to arrow keys, so
	// Up/Down stay reserved for input recall), and click-drag runs the
	// in-app transcript selection with copy-on-release (selection.go) —
	// which restores the copy capability that issue #14 previously required
	// native selection for. /mouse off opts out, handing click-drag back to
	// the terminal's native selection at the cost of wheel scrolling. Owned
	// here because the View() that emits the mode lives on AppModel.
	mouseCapture bool

	// cronsReturnChat preserves the chat the user was viewing when they
	// opened the cron browser. Opening a run transcript rebuilds chatModel
	// in place (see cronTranscriptMsg), so without this the esc-from-crons
	// path would strand the user on the transcript instead of the screen
	// they came from. Captured the first time a transcript replaces the
	// live chat and restored when leaving the cron browser.
	cronsReturnChat  chatModel
	cronsReturnValid bool

	// cronsReturn records the view that opened the cron browser so Esc /
	// Back returns there rather than always to chat. Crons is reachable
	// from chat (/crons) and from the agent picker ("view crons"), which
	// don't share a fixed parent. Mirrors configReturn.
	cronsReturn viewState

	// chatOrigin records the view the live chat was opened from, so Esc
	// with nothing in flight steps back there instead of always to the
	// agent picker. Set whenever a chat model is created; defaults to
	// viewSelect so an unset origin degrades to the picker, never to the
	// viewState zero value (viewConnections).
	chatOrigin viewState

	onInputFocusChanged func(bool)
	lastWantsInput      bool
	inputFocusReported  bool

	onActionsChanged func([]Action)
	lastActions      []Action
	actionsReported  bool

	onFocusedFieldChanged func(string)
	lastFocusedFieldKey   string
	focusedFieldReported  bool

	// Update-check state. Populated when the daily startup check
	// finds a release the user hasn't yet seen.
	updateAvailable bool
	updateLatest    string
	updateURL       string

	// One-shot overrides supplied by `lucinate chat`. Consumed at
	// the first transition that would otherwise have prompted the
	// user, and cleared on auth-cancel / unrecoverable connect
	// failure / `/connections` so they don't follow the user across
	// connection scopes.
	initialAgent   string
	initialSession string
	initialMessage string
}

// NewApp creates the root application model.
//
// In legacy mode the caller passes a pre-connected backend and
// leaves opts.Store nil. In managed mode the caller passes a nil
// backend and supplies opts.Store + opts.BackendFactory; the TUI
// handles connect/auth/switch internally.
func NewApp(b backend.Backend, opts AppOptions) AppModel {
	managed := opts.Store != nil

	m := AppModel{
		backend:               b,
		prefs:                 config.LoadPreferences(),
		mouseCapture:          true,
		hideInput:             opts.HideInputArea,
		hideActionHints:       opts.HideActionHints,
		disableExitKeys:       opts.DisableExitKeys,
		onExit:                opts.OnExit,
		brightCursor:          opts.BrightCursor,
		chatOrigin:            viewSelect,
		store:                 opts.Store,
		backendFactory:        opts.BackendFactory,
		onBackendChanged:      opts.OnBackendChanged,
		onConnsChanged:        opts.OnConnectionsChanged,
		managed:               managed,
		onInputFocusChanged:   opts.OnInputFocusChanged,
		onActionsChanged:      opts.OnActionsChanged,
		onFocusedFieldChanged: opts.OnFocusedFieldChanged,
		initialAgent:          opts.InitialAgent,
		initialSession:        opts.InitialSession,
		initialMessage:        opts.InitialMessage,
	}

	switch {
	case !managed:
		// Legacy: jump straight into the agent picker. No active
		// connection — embedders manage that elsewhere.
		m.state = viewSelect
		m.selectModel = newSelectModel(b, opts.HideActionHints, managed, nil, opts.DisableExitKeys, "")
	case opts.Initial != nil:
		// Managed with an initial pick: try to connect first, surface
		// errors / auth modals from there.
		m.state = viewConnecting
		m.connectingModel = newConnectingModel(opts.Initial, opts.HideActionHints)
	default:
		// Managed without an initial pick: open the connections picker.
		m.state = viewConnections
		m.connectionsModel = newConnectionsModel(opts.Store, opts.HideActionHints, opts.DisableExitKeys)
	}

	return m
}

func (m AppModel) Init() tea.Cmd {
	var cmd tea.Cmd
	switch m.state {
	case viewSelect:
		cmd = m.selectModel.Init()
	case viewConnecting:
		cmd = m.startConnect(m.connectingModel.connection)
	case viewConnections:
		cmd = m.connectionsModel.Init()
	}
	if upd := updateCheckCmd(m.prefs); upd != nil {
		cmd = tea.Batch(cmd, upd)
	}
	return cmd
}

func (m AppModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	prevState := m.state
	next, cmd := m.update(msg)
	if next.state != prevState {
		// Re-entering the agent picker from another screen (config,
		// connections, chat) reuses the existing selectModel, so clear
		// any active fuzzy filter — the list should reopen showing every
		// agent, not a stale narrowed view from before we left.
		if next.state == viewSelect {
			next.selectModel.resetFilter()
		}
		// View transitions in an embedded terminal can leave stale cells
		// from the previous view when an on-screen keyboard
		// simultaneously toggles and resizes the embedder's grid
		// mid-transition. Bubble Tea's incremental renderer assumes
		// the host terminal preserves its grid across resizes; some
		// embedded terminals don't after a rapid show/hide/show
		// keyboard sequence (e.g. picker → create-form → picker →
		// chat). Forcing a clear-screen on every viewState transition
		// guarantees the next render starts from a known-empty grid.
		// The CLI hardly notices — terminal emulators repaint a single
		// CSI 2J in microseconds.
		cmd = tea.Batch(cmd, tea.ClearScreen)
	}
	nextModel, cmd := next.maybeNotifyInputFocus(cmd)
	next = nextModel.(AppModel)
	nextModel, cmd = next.maybeNotifyActions(cmd)
	next = nextModel.(AppModel)
	return next.maybeNotifyFocusedField(cmd)
}

// Actions returns the discoverable, view-level commands the active
// view currently exposes. AppModel re-publishes the slice on every
// transition through OnActionsChanged so embedders can rebuild their
// action UI without polling.
func (m AppModel) Actions() []Action {
	return m.withExitAction(m.viewActions())
}

// viewActions returns the active view's own action list, before the
// app-level Quit action is mixed in.
func (m AppModel) viewActions() []Action {
	switch m.state {
	case viewConnections:
		return m.connectionsModel.Actions()
	case viewConnecting:
		return m.connectingModel.Actions()
	case viewSelect:
		return m.selectModel.Actions()
	case viewSessions:
		return m.sessionsModel.Actions()
	case viewConfig:
		return m.configModel.Actions()
	case viewAskConfig:
		return m.askConfigModel.Actions()
	case viewCrons:
		return m.cronsModel.Actions()
	case viewModelPicker:
		return m.modelPicker.Actions()
	case viewRoutines:
		return m.routinesModel.Actions()
	case viewRooms:
		return nil
	}
	return nil
}

// withExitAction appends a Quit action when the host delegates exit to
// us, so an embedder rendering actions as native controls always offers
// a way out. Suppressed on views with a focused text input (where q is
// a literal character and the inline "q: quit" hint would mislead) so
// it tracks the same screens the q shortcut quits on. The CLI leaves
// hostDrivenExit false; its list screens advertise q in their hint line
// (withListQuitHint) instead.
func (m AppModel) withExitAction(actions []Action) []Action {
	if !m.hostDrivenExit() || m.computeWantsInput() {
		return actions
	}
	return append(actions, Action{ID: "quit", Label: "Quit", Key: "q"})
}

// TriggerAction routes an embedder-issued action invocation to the
// active view. Both keystrokes (handled inside each view's KeyPressMsg
// switch) and external triggers (Program.TriggerAction) go through the
// view's TriggerAction so the work lives in one place.
func (m AppModel) TriggerAction(id string) (AppModel, tea.Cmd) {
	// The Quit action is owned by the AppModel, not any single view, so
	// intercept it before delegating — the views don't know about it.
	if id == "quit" {
		return m, m.requestExit()
	}
	switch m.state {
	case viewConnections:
		var cmd tea.Cmd
		m.connectionsModel, cmd = m.connectionsModel.TriggerAction(id)
		return m, cmd
	case viewConnecting:
		var cmd tea.Cmd
		m.connectingModel, cmd = m.connectingModel.TriggerAction(id)
		return m, cmd
	case viewSelect:
		var cmd tea.Cmd
		m.selectModel, cmd = m.selectModel.TriggerAction(id)
		return m, cmd
	case viewSessions:
		var cmd tea.Cmd
		m.sessionsModel, cmd = m.sessionsModel.TriggerAction(id)
		return m, cmd
	case viewConfig:
		var cmd tea.Cmd
		m.configModel, cmd = m.configModel.TriggerAction(id)
		return m, cmd
	case viewAskConfig:
		var cmd tea.Cmd
		m.askConfigModel, cmd = m.askConfigModel.TriggerAction(id)
		return m, cmd
	case viewCrons:
		var cmd tea.Cmd
		m.cronsModel, cmd = m.cronsModel.TriggerAction(id)
		return m, cmd
	case viewModelPicker:
		var cmd tea.Cmd
		m.modelPicker, cmd = m.modelPicker.TriggerAction(id)
		return m, cmd
	case viewRoutines:
		var cmd tea.Cmd
		m.routinesModel, cmd = m.routinesModel.TriggerAction(id)
		return m, cmd
	case viewRooms:
		return m, nil
	}
	return m, nil
}

// maybeNotifyActions invokes OnActionsChanged whenever the computed
// actions slice differs from the last value reported. Mirrors
// maybeNotifyInputFocus: the first call after Init always fires so
// embedders see the startup list, and the callback runs from a tea.Cmd
// so the bubbletea event loop is not blocked by embedder work.
func (m AppModel) maybeNotifyActions(cmd tea.Cmd) (tea.Model, tea.Cmd) {
	if m.onActionsChanged == nil {
		return m, cmd
	}
	actions := m.Actions()
	if m.actionsReported && actionsEqual(actions, m.lastActions) {
		return m, cmd
	}
	// Snapshot the slice so a downstream mutation by the next Update
	// can't be observed retroactively through lastActions.
	snapshot := append([]Action(nil), actions...)
	m.lastActions = snapshot
	m.actionsReported = true
	cb := m.onActionsChanged
	notify := func() tea.Msg {
		cb(snapshot)
		return nil
	}
	if cmd == nil {
		return m, notify
	}
	return m, tea.Batch(cmd, notify)
}

// computeWantsInput reports whether the active view currently has a focused
// text-input widget that expects free-form typing (the chat textarea, the
// new-agent form fields). Embedders use this signal to decide whether to
// surface their on-screen keyboard. List- and viewport-only views (agent
// list, sessions, config, connections list) return false: they only need
// the platform's existing navigation affordances.
func (m AppModel) computeWantsInput() bool {
	switch m.state {
	case viewChat:
		return true
	case viewSelect:
		// subStateCreate focuses the new-agent form inputs; filtering
		// focuses the list's fuzzy-filter query. Either means a typed
		// key (including `q`) is text, not a navigation shortcut.
		return m.selectModel.subState == subStateCreate || m.selectModel.filtering()
	case viewSessions:
		return m.sessionsModel.filtering()
	case viewModelPicker:
		return m.modelPicker.filtering()
	case viewConnections:
		return m.connectionsModel.wantsInput()
	case viewConnecting:
		return m.connectingModel.wantsInput()
	case viewAskConfig:
		return m.askConfigModel.wantsInput()
	case viewRooms:
		// Only the transcript sub-screen has a composer; the browse and
		// invite screens are pure navigation, so q still quits there.
		return m.roomsModel.sub == roomsTranscript
	}
	return false
}

// exitUnavailableNotice is shown when the user asks to quit on a host
// that can't terminate itself. Phrased platform-neutrally: the core
// has no concept of which host it's embedded in.
const exitUnavailableNotice = "Quitting isn't available here — use your device's app switcher to leave."

// requestExit resolves a user quit request into the command appropriate
// for how the program is hosted. A non-nil cmd means the quit is being
// honoured; nil means the host cannot terminate itself and the caller
// should surface a notice instead of silently swallowing the request.
//
//   - onExit set (embedded in a host that owns teardown): hand off to
//     the host and keep rendering until it tears us down. Never tea.Quit
//     here — that would freeze the host view on the last frame.
//   - disableExitKeys without onExit (host whose OS forbids self-exit):
//     no command; the request can't be honoured.
//   - neither (the CLI): tea.Quit returns the user to their shell.
func (m AppModel) requestExit() tea.Cmd {
	if m.onExit != nil {
		cb := m.onExit
		return func() tea.Msg {
			cb()
			return nil
		}
	}
	if m.disableExitKeys {
		return nil
	}
	return tea.Quit
}

// hostDrivenExit reports whether quitting is delegated to the host
// (rather than tea.Quit or suppressed). It gates the affordances that
// only make sense when the host can actually close the program in
// response: the Quit action button and the q-to-quit shortcut on
// navigation screens. The CLI surfaces quit through bubbles' own
// bindings, so it leaves this false.
func (m AppModel) hostDrivenExit() bool {
	return m.onExit != nil
}

// maybeNotifyInputFocus invokes the OnInputFocusChanged callback whenever
// the computed input-focus state differs from the last value reported. The
// first call after Init always fires so embedders see the startup state
// without having to assume a default. The callback runs from a tea.Cmd so
// the bubbletea event loop is not blocked by embedder work.
func (m AppModel) maybeNotifyInputFocus(cmd tea.Cmd) (tea.Model, tea.Cmd) {
	if m.onInputFocusChanged == nil {
		return m, cmd
	}
	wants := m.computeWantsInput()
	if m.inputFocusReported && wants == m.lastWantsInput {
		return m, cmd
	}
	m.lastWantsInput = wants
	m.inputFocusReported = true
	cb := m.onInputFocusChanged
	notify := func() tea.Msg {
		cb(wants)
		return nil
	}
	if cmd == nil {
		return m, notify
	}
	return m, tea.Batch(cmd, notify)
}

// computeFocusedField returns a pair (identityKey, currentValue) for
// the active view's focused text input. The identityKey changes only
// when the FIELD changes (not when its value mutates from a user
// keystroke), so dedup against it fires the callback on transitions
// without spamming on every typed character. The currentValue is read
// at notification time so embedders see the field's pre-fill in Edit
// mode and the empty initial state on Add.
func (m AppModel) computeFocusedField() (key, value string) {
	switch m.state {
	case viewConnections:
		return m.connectionsModel.focusedFieldIdentity()
	}
	// Other views (chat, agent picker, sessions, config, connecting)
	// either have no field-level focus or only ever expose one input;
	// embedders that need single-input hydration can still observe
	// OnInputFocusChanged for view-level transitions.
	return "", ""
}

// maybeNotifyFocusedField invokes OnFocusedFieldChanged when the
// focused-field identity changes. Mirrors maybeNotifyInputFocus /
// maybeNotifyActions: the first post-Init call always fires so the
// embedder sees the starting state, and the callback runs from a
// tea.Cmd to keep the event loop responsive.
func (m AppModel) maybeNotifyFocusedField(cmd tea.Cmd) (tea.Model, tea.Cmd) {
	if m.onFocusedFieldChanged == nil {
		return m, cmd
	}
	key, value := m.computeFocusedField()
	if m.focusedFieldReported && key == m.lastFocusedFieldKey {
		return m, cmd
	}
	m.lastFocusedFieldKey = key
	m.focusedFieldReported = true
	cb := m.onFocusedFieldChanged
	notify := func() tea.Msg {
		cb(value)
		return nil
	}
	if cmd == nil {
		return m, notify
	}
	return m, tea.Batch(cmd, notify)
}

func (m AppModel) update(msg tea.Msg) (AppModel, tea.Cmd) {
	// Questions and approvals reach the chat whatever view is on screen:
	// the gateway is blocked on them and does not send them again.
	if m.chatModel.backend != nil && isAskTraffic(msg) {
		chat := &m.chatModel
		// A cron transcript borrows chatModel; the live chat is set aside.
		if m.cronsReturnValid && m.chatModel.transcript {
			chat = &m.cronsReturnChat
		}
		var cmd tea.Cmd
		*chat, cmd = chat.Update(msg)
		return m, cmd
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		// Only forward to the active view's model — the others
		// hold zero-value bubbles widgets whose internal state
		// panics on SetSize before they're constructed via the
		// transition path that owns them.
		switch m.state {
		case viewConnections:
			m.connectionsModel.setSize(msg.Width, msg.Height)
		case viewConnecting:
			m.connectingModel.setSize(msg.Width, msg.Height)
		case viewSelect:
			m.selectModel.setSize(msg.Width, msg.Height)
		case viewChat:
			m.chatModel.setSize(msg.Width, msg.Height)
		case viewSessions:
			m.sessionsModel.setSize(msg.Width, msg.Height)
		case viewConfig:
			m.configModel.setSize(msg.Width, msg.Height)
		case viewAskConfig:
			m.askConfigModel.setSize(msg.Width, msg.Height)
		case viewCrons:
			m.cronsModel.setSize(msg.Width, msg.Height)
		case viewModelPicker:
			m.modelPicker.setSize(msg.Width, msg.Height)
		case viewRoutines:
			m.routinesModel.setSize(msg.Width, msg.Height)
		case viewRooms:
			m.roomsModel.setSize(msg.Width, msg.Height)
		}
		return m, nil

	case goBackFromChatMsg:
		// Esc with nothing in flight steps back to where the chat was
		// opened from — picker, sessions browser, or crons list. An unset
		// or unexpected origin falls back to the picker rather than the
		// viewState zero value (viewConnections).
		dest := m.chatOrigin
		switch dest {
		case viewSelect, viewSessions, viewCrons:
		default:
			dest = viewSelect
		}
		m.state = dest
		if m.state == viewSelect {
			// Same picker-rooms refresh as goBackMsg.
			m.selectModel.roomCount = m.roomsModel.liveRoomCount()
		}
		return m, nil

	case goBackMsg:
		m.state = viewSelect
		// The picker's rooms row carries the count the rooms view last
		// loaded; without a load liveRoomCount is -1 and the row shows no
		// number rather than inventing one.
		m.selectModel.roomCount = m.roomsModel.liveRoomCount()
		return m, nil

	case requestExitMsg:
		if cmd := m.requestExit(); cmd != nil {
			return m, cmd
		}
		// The host can't terminate itself (a native platform whose OS
		// forbids quitting). Don't leave the user wondering why /quit
		// did nothing — surface a one-line notice in the chat, the only
		// place a quit command is typed.
		if m.state == viewChat {
			m.chatModel.appendMessage(chatMessage{
				role:    "system",
				content: exitUnavailableNotice,
			})
			m.chatModel.updateViewport()
		}
		return m, nil

	case showConfigMsg:
		// Remember where we came from so Back returns there — config is
		// reachable from chat, the connections list, and the agent list.
		m.configReturn = m.state
		m.configModel = newConfigModel(m.prefs, m.hideActionHints)
		m.configModel.setSize(m.width, m.height)
		m.state = viewConfig
		return m, nil

	case showAskConfigMsg:
		m.askConfigModel = newAskConfigModel(m.prefs, m.hideActionHints)
		m.askConfigModel.setSize(m.width, m.height)
		cmd := m.askConfigModel.focusInitial()
		m.state = viewAskConfig
		return m, cmd

	case askConfigClosedMsg:
		m.prefs = msg.prefs
		m.chatModel.prefs = msg.prefs
		m.state = viewConfig
		return m, nil

	case mouseModeMsg:
		switch msg.action {
		case "on":
			m.mouseCapture = true
		case "off":
			m.mouseCapture = false
		case "toggle":
			m.mouseCapture = !m.mouseCapture
		}
		// Feedback is a chat system row, so route it through the chat model
		// (the /mouse command that raises this msg only fires from the chat
		// view) — except in the rooms view, whose transcript is what the
		// user is actually looking at.
		if m.state == viewRooms {
			m.roomsModel.status = mouseStatusText(m.mouseCapture)
			return m, nil
		}
		m.chatModel.reportMouseMode(m.mouseCapture)
		return m, nil

	case goBackFromConfigMsg:
		m.state = m.configReturn
		return m, nil

	case prefsUpdatedMsg:
		m.prefs = msg.prefs
		m.chatModel.prefs = msg.prefs
		return m, nil

	case updateCheckDoneMsg:
		// Mutate prefs on the main loop so this never races the
		// config view's writer. Newer is set only when there is a
		// genuinely new version the user hasn't already seen.
		m.prefs.LastUpdateCheck = msg.At
		if msg.LatestSeen != "" {
			m.prefs.LatestSeenVersion = msg.LatestSeen
		}
		if msg.Newer {
			m.updateAvailable = true
			m.updateLatest = msg.LatestSeen
			m.updateURL = msg.URL
			m.chatModel.updateLatest = msg.LatestSeen
		}
		prefs := m.prefs
		return m, func() tea.Msg {
			_ = config.SavePreferences(prefs)
			return nil
		}

	case ConnStateMsg:
		return m, m.chatModel.applyConnState(msg)

	case tea.FocusMsg:
		m.chatModel.terminalFocused = true
		return m, nil

	case tea.BlurMsg:
		m.chatModel.terminalFocused = false
		return m, nil

	case showConnectionsMsg:
		if !m.managed {
			return m, nil
		}
		// Tear down the active client so the next pick gets a fresh
		// pump+supervisor. Publishing nil to the driver causes it to
		// close the current client. Run on a goroutine so the
		// blocking send into the driver channel never stalls the
		// bubbletea event loop.
		if m.onBackendChanged != nil && m.backend != nil {
			cb := m.onBackendChanged
			go cb(nil)
		}
		m.backend = nil
		m.activeConn = nil
		// Clear any one-shot `lucinate chat` overrides — agent IDs
		// are not portable across connections, and a reconnect via
		// /connections is exactly the cue that the user has changed
		// their mind about scope.
		m.initialAgent = ""
		m.initialSession = ""
		m.initialMessage = ""
		m.connectionsModel = newConnectionsModel(m.store, m.hideActionHints, m.disableExitKeys)
		m.connectionsModel.setSize(m.width, m.height)
		m.state = viewConnections
		return m, m.connectionsModel.Init()

	case connectionPickedMsg:
		return m.beginConnect(msg.connection)

	case connectAttemptMsg:
		return m.beginConnect(msg.connection)

	case connectResultMsg:
		return m.handleConnectResult(msg)

	case authResolvedMsg:
		if msg.cancelled {
			// User backed out of the auth modal — return to the picker.
			// Clear `lucinate chat` overrides: the user just signalled
			// they don't want this connection, and a different one
			// won't share the same agent / session keys.
			m.initialAgent = ""
			m.initialSession = ""
			m.initialMessage = ""
			m.connectionsModel = newConnectionsModel(m.store, m.hideActionHints, m.disableExitKeys)
			m.connectionsModel.setSize(m.width, m.height)
			m.state = viewConnections
			if msg.backend != nil {
				_ = msg.backend.Close()
			}
			return m, m.connectionsModel.Init()
		}
		// Retry connect with the same backend (token has been
		// stored/cleared as appropriate by the modal). Overrides
		// stay set: a successful retry should still drive the
		// auto-pick the original invocation requested.
		return m, m.retryConnect(msg.connection, msg.backend)

	case connectionsChangedMsg:
		if m.onConnsChanged != nil && m.store != nil {
			cb := m.onConnsChanged
			snapshot := *m.store
			notify := func() tea.Msg {
				cb(snapshot)
				return nil
			}
			return m, notify
		}
		return m, nil

	case showRoutinesMsg:
		m.routinesModel = newRoutinesModel(m.hideActionHints, m.disableExitKeys)
		m.routinesModel.setSize(m.width, m.height)
		m.state = viewRoutines
		if len(msg.prefillSteps) > 0 {
			// Skip the routines list and drop straight into the
			// create form. The list still loads in the background so
			// the user can cancel back to a populated picker.
			m.routinesModel.openCreateFormWithSteps(msg.prefillSteps)
		}
		return m, m.routinesModel.Init()

	case goBackFromRoutinesMsg:
		m.state = viewChat
		return m, nil

	case routinesChangedMsg:
		// Re-scan routine names so the chat's /routine <TAB> completion
		// reflects edits made in the manager.
		return m, loadRoutineNames()

	case chatRoutineNamesLoadedMsg:
		// Forward to the chat model regardless of which view is active —
		// loadRoutineNames is dispatched from the routines manager too,
		// and the chatModel needs to see the result so its autocompletion
		// is current when the user navigates back.
		var cmd tea.Cmd
		m.chatModel, cmd = m.chatModel.Update(msg)
		return m, cmd

	case showCronsMsg:
		cron, ok := m.backend.(backend.CronBackend)
		if !ok {
			// Capability missing — bounce silently. The /crons handler
			// in commands.go renders the user-facing "not available"
			// message before dispatching this msg, so reaching this
			// branch implies a programming error elsewhere.
			return m, nil
		}
		m.cronsModel = newCronsModel(cron, msg.filterAgentID, msg.filterLabel, m.hideActionHints, m.activeConn, m.disableExitKeys)
		m.cronsModel.setSize(m.width, m.height)
		// Fresh excursion: forget any chat preserved by a prior one.
		m.cronsReturnValid = false
		// Remember where we came from so Back returns there — crons opens
		// from chat (/crons) and from the agent picker ("view crons").
		m.cronsReturn = m.state
		m.state = viewCrons
		return m, m.cronsModel.Init()

	case goBackFromCronsMsg:
		// If a transcript replaced the live chat during this excursion,
		// restore the chat the user opened the crons list from so esc
		// lands them back on the screen they came from.
		if m.cronsReturnValid {
			m.chatModel = m.cronsReturnChat
			m.cronsReturnChat = chatModel{}
			m.cronsReturnValid = false
			m.chatModel.setSize(m.width, m.height)
			m.chatModel.updateViewport()
		}
		m.state = m.cronsReturn
		return m, nil

	case showRoomsMsg:
		m.roomsModel.Close()
		var open roomsOpener
		if rb, ok := m.backend.(backend.RoomsBackend); ok {
			open = rb.OpenRooms
		}
		m.roomsModel = newRoomsModel(open, m.activeConn, m.hideActionHints)
		m.roomsModel.setSize(m.width, m.height)
		m.state = viewRooms
		return m, m.roomsModel.Init()

	case goBackFromRoomsMsg:
		m.roomsModel.Close()
		m.state = viewChat
		return m, nil

	case showSessionsMsg:
		m.sessionsModel = newSessionsModel(m.backend, msg.agentID, msg.agentName, msg.modelID, msg.mainKey, m.hideActionHints, m.activeConn, m.disableExitKeys)
		m.sessionsModel.setSize(m.width, m.height)
		m.state = viewSessions
		return m, m.sessionsModel.Init()

	case showModelPickerMsg:
		m.modelPicker = newModelPickerModel(m.backend, msg.sessionKey, msg.currentModelID, m.hideActionHints, m.activeConn, m.disableExitKeys)
		m.modelPicker.setSize(m.width, m.height)
		m.state = viewModelPicker
		return m, m.modelPicker.Init()

	case goBackFromModelPickerMsg:
		m.state = viewChat
		return m, nil

	case sessionSelectedMsg:
		agentID := msg.agentID
		if agentID == "" {
			agentID = m.sessionsModel.agentID
		}
		_, _ = m.chatModel.stopRecording()
		m.chatModel = newChatModel(m.backend, msg.sessionKey, agentID, msg.agentName, msg.modelID, m.prefs, m.hideInput, connectionLabel(m.activeConn), "", m.brightCursor)
		m.chatModel.setSize(m.width, m.height)
		m.chatOrigin = viewSessions
		m.chatModel.backLabel = "Returning to sessions"
		m.state = viewChat
		return m, m.chatModel.Init()

	case cronTranscriptMsg:
		// Cron-isolated runs don't keep a queryable chat session, so
		// rebuild the transcript from the run log instead — that's the
		// same data the run-history previews on the cron-detail page
		// already use.
		_, _ = m.chatModel.stopRecording()
		// Preserve the chat the user came from (only the first time, so a
		// second transcript view doesn't overwrite it with a transcript)
		// so esc out of the crons list can restore it.
		if !m.cronsReturnValid {
			m.cronsReturnChat = m.chatModel
			m.cronsReturnValid = true
		}
		m.chatModel = newChatModel(m.backend, "", msg.job.AgentID, msg.agentName, "", m.prefs, true, connectionLabel(m.activeConn), "", m.brightCursor)
		m.chatOrigin = viewCrons
		m.chatModel.setSize(m.width, m.height)
		m.chatModel.messages = buildCronTranscriptMessages(cronPayloadText(msg.job), msg.runs, m.chatModel.renderer)
		m.chatModel.historyLoading = false
		m.chatModel.transcript = true
		m.chatModel.updateViewport()
		m.state = viewChat
		return m, nil

	case goBackFromCronTranscriptMsg:
		m.state = viewCrons
		return m, nil

	case newSessionCreatedMsg:
		if msg.err != nil {
			m.sessionsModel.err = msg.err
			m.sessionsModel.loading = false
			return m, nil
		}
		_, _ = m.chatModel.stopRecording()
		m.chatModel = newChatModel(m.backend, msg.sessionKey, m.sessionsModel.agentID, msg.agentName, msg.modelID, m.prefs, m.hideInput, connectionLabel(m.activeConn), "", m.brightCursor)
		m.chatModel.setSize(m.width, m.height)
		m.chatOrigin = viewSessions
		m.chatModel.backLabel = "Returning to sessions"
		m.state = viewChat
		return m, m.chatModel.Init()

	case goBackFromSessionsMsg:
		// The chat that opened the browser is gone once a session was
		// selected from it: returning to the current chat would bounce
		// the user between chat and browser. Fall back to the picker,
		// the nearest stable ancestor.
		if m.chatOrigin == viewSessions {
			m.state = viewSelect
		} else {
			m.state = viewChat
		}
		return m, nil

	case sessionCreatedMsg:
		if msg.err != nil {
			m.selectModel.err = msg.err
			// Drop the selection-loading lock so the user can
			// retry / pick a different agent — without this the
			// picker would stay frozen on the loading line.
			m.selectModel.selecting = false
			m.selectModel.selectingName = ""
			m.state = viewSelect
			return m, nil
		}
		// This is the path the `lucinate chat` auto-pick lands on
		// (selectModel sets selected=true → viewSelect block fires
		// CreateSession → sessionCreatedMsg). Consume the one-shot
		// initial message here so the chat view drains it after
		// loading history.
		initialMsg := m.initialMessage
		m.initialMessage = ""
		// Drop the selection-loading lock now the round-trip has
		// landed. selectModel outlives the picker view (it's only
		// reconstructed on connect, not on /agents), so without
		// this the lock would still be set when the user returns
		// via /agents — pinning the picker on "Loading <agent>..."
		// for the agent they just opened.
		m.selectModel.selecting = false
		m.selectModel.selectingName = ""
		_, _ = m.chatModel.stopRecording()
		m.chatModel = newChatModel(m.backend, msg.sessionKey, msg.agentID, msg.agentName, msg.modelID, m.prefs, m.hideInput, connectionLabel(m.activeConn), initialMsg, m.brightCursor)
		m.chatModel.setSize(m.width, m.height)
		m.chatOrigin = viewSelect
		m.state = viewChat
		return m, m.chatModel.Init()

	case TriggerActionMsg:
		return m.TriggerAction(msg.ID)

	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+c":
			// requestExit routes per host: the CLI gets tea.Quit, an
			// exit-capable host gets its OnExit callback, and a host
			// whose OS forbids self-termination gets nil — swallowing
			// the keypress so it can't tear down the TUI loop behind a
			// still-mounted host view.
			return m, m.requestExit()
		case "q":
			// q quits on navigation screens, mirroring the CLI's bubbles
			// list binding — but only on a host that delegates exit to us
			// (the CLI keeps its own binding) and never while a text
			// input has focus, so a literal 'q' still types into the chat
			// composer or a form field. The navigation lists disable
			// filtering, so there's no filter query to type a 'q' into.
			if m.hostDrivenExit() && !m.computeWantsInput() {
				return m, m.requestExit()
			}
		case "esc":
			if m.state == viewConfig {
				m.state = m.configReturn
				return m, nil
			}
			if m.state == viewSessions {
				m.state = viewChat
				return m, nil
			}
			// viewAskConfig intentionally falls through: its model
			// handles Esc so the edits are saved before returning.
		}
	}

	switch m.state {
	case viewConnections:
		var cmd tea.Cmd
		m.connectionsModel, cmd = m.connectionsModel.Update(msg)
		return m, cmd

	case viewConnecting:
		var cmd tea.Cmd
		m.connectingModel, cmd = m.connectingModel.Update(msg)
		return m, cmd

	case viewSelect:
		var cmd tea.Cmd
		m.selectModel, cmd = m.selectModel.Update(msg)
		if m.selectModel.selected {
			m.selectModel.selected = false
			if item, ok := m.selectModel.selectedAgent(); ok {
				name := item.agent.Name
				if name == "" {
					name = item.agent.ID
				}
				modelID := ""
				if item.agent.Model != nil {
					modelID = item.agent.Model.Primary
				}
				// Create/resume a session so the gateway returns
				// the resolved session key for event filtering.
				b := m.backend
				agentID := item.agent.ID
				// Fallback when the agent has no messaging
				// conversation: the connection's default-agent
				// MainKey, otherwise the literal "main".
				fallbackKey := "main"
				if item.sessionKey == m.selectModel.mainKey {
					fallbackKey = item.sessionKey
				}
				// Honour an explicit `lucinate chat --session <key>`
				// override; this beats both the messaging session and
				// the fallback. One-shot: cleared so a later selection
				// on the same picker doesn't keep landing on the
				// original key.
				overrideKey := ""
				if m.initialSession != "" {
					overrideKey = m.initialSession
					m.initialSession = ""
				}
				timeout := m.requestTimeoutFromPrefs()
				return m, func() tea.Msg {
					ctx, cancel := context.WithTimeout(context.Background(), timeout)
					defer cancel()
					createKey := overrideKey
					source := "override"
					if createKey == "" {
						// Prefer the messaging conversation (e.g. a
						// Telegram DM) the user talks to this agent
						// on; fall back when there is none.
						if msgKey := backend.PickMessagingSessionKey(ctx, b, agentID); msgKey != "" {
							createKey = msgKey
							source = "messaging"
						} else {
							createKey = fallbackKey
							source = "fallback"
						}
					}
					key, err := b.CreateSession(ctx, agentID, createKey)
					slog.Debug("open agent: chose session",
						"agent", agentID, "source", source,
						"requestedKey", createKey, "resolvedKey", key, "err", err)
					return sessionCreatedMsg{
						sessionKey: key,
						agentID:    agentID,
						agentName:  name,
						modelID:    modelID,
						err:        err,
					}
				}
			}
		}
		return m, cmd

	case viewChat:
		var cmd tea.Cmd
		m.chatModel, cmd = m.chatModel.Update(msg)
		return m, cmd

	case viewSessions:
		var cmd tea.Cmd
		m.sessionsModel, cmd = m.sessionsModel.Update(msg)
		return m, cmd

	case viewConfig:
		var cmd tea.Cmd
		m.configModel, cmd = m.configModel.Update(msg)
		return m, cmd

	case viewAskConfig:
		var cmd tea.Cmd
		m.askConfigModel, cmd = m.askConfigModel.Update(msg)
		return m, cmd

	case viewCrons:
		var cmd tea.Cmd
		m.cronsModel, cmd = m.cronsModel.Update(msg)
		return m, cmd

	case viewModelPicker:
		var cmd tea.Cmd
		m.modelPicker, cmd = m.modelPicker.Update(msg)
		return m, cmd

	case viewRoutines:
		var cmd tea.Cmd
		m.routinesModel, cmd = m.routinesModel.Update(msg)
		return m, cmd

	case viewRooms:
		var cmd tea.Cmd
		m.roomsModel, cmd = m.roomsModel.Update(msg)
		return m, cmd
	}

	return m, nil
}

// connectTimeoutFromPrefs returns the per-attempt deadline for the
// initial connect, sourced from the user's config-screen value with a
// safety floor in case the on-disk prefs are corrupt.
func (m AppModel) connectTimeoutFromPrefs() time.Duration {
	secs := m.prefs.ConnectTimeoutSeconds
	if secs <= 0 {
		secs = config.DefaultConnectTimeoutSeconds
	}
	return time.Duration(secs) * time.Second
}

// requestTimeoutFromPrefs returns the per-RPC deadline used to cap
// in-TUI gateway calls so a silently-stuck request surfaces as an
// error instead of freezing the picker. Derived as 2× the socket
// connect deadline so it stays above the WebSocket handshake floor —
// a request can never legitimately complete faster than its
// connection, so a deadline tighter than the connect timeout would
// race the dial it depends on.
func (m AppModel) requestTimeoutFromPrefs() time.Duration {
	return 2 * m.connectTimeoutFromPrefs()
}

// startConnect kicks off a Connect attempt for the given connection
// without changing view state. The caller (Init) has already set the
// state to viewConnecting.
func (m AppModel) startConnect(conn *config.Connection) tea.Cmd {
	if conn == nil || m.backendFactory == nil {
		return nil
	}
	factory := m.backendFactory
	timeout := m.connectTimeoutFromPrefs()
	return func() tea.Msg {
		b, err := factory(conn)
		if err != nil {
			return connectResultMsg{connection: conn, err: err}
		}
		return runConnect(conn, b, timeout)
	}
}

// beginConnect transitions to viewConnecting and starts a connect
// attempt. Used both for picker-driven picks and direct
// connectAttemptMsg dispatches.
func (m AppModel) beginConnect(conn *config.Connection) (AppModel, tea.Cmd) {
	if conn == nil {
		return m, nil
	}
	m.connectingModel = newConnectingModel(conn, m.hideActionHints)
	m.connectingModel.setSize(m.width, m.height)
	m.state = viewConnecting
	return m, m.startConnect(conn)
}

// retryConnect reuses an existing backend (whose stored token may
// have been mutated by an auth modal) and re-runs Connect.
func (m AppModel) retryConnect(conn *config.Connection, b backend.Backend) tea.Cmd {
	timeout := m.connectTimeoutFromPrefs()
	return func() tea.Msg {
		return runConnect(conn, b, timeout)
	}
}

// runConnect performs a single Connect attempt and classifies the
// result so handleConnectResult can decide between transitioning to
// viewSelect (success), opening an auth modal (recoverable), or
// returning to the picker (unrecoverable).
func runConnect(conn *config.Connection, b backend.Backend, timeout time.Duration) connectResultMsg {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	// The TUI can put an approval in front of someone; one-shot commands,
	// which share the backend factory, cannot and do not ask for them.
	if ab, ok := b.(backend.ApprovalBackend); ok {
		ab.EnableApprovals()
	}
	if err := b.Connect(ctx); err != nil {
		switch {
		case isNotPairedErr(err):
			return connectResultMsg{connection: conn, backend: b, authNeed: authRecoveryNotPaired, err: err}
		case isTokenMismatchErr(err):
			return connectResultMsg{connection: conn, backend: b, authNeed: authRecoveryTokenMismatch, err: err}
		case isTokenMissingErr(err):
			return connectResultMsg{connection: conn, backend: b, authNeed: authRecoveryTokenMissing, err: err}
		case isAPIKeyErr(err) && conn != nil:
			return connectResultMsg{connection: conn, backend: b, authNeed: authRecoveryAPIKey, err: err}
		default:
			_ = b.Close()
			return connectResultMsg{connection: conn, err: err}
		}
	}
	return connectResultMsg{connection: conn, backend: b}
}

func isTokenMismatchErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "gateway token mismatch")
}

func isTokenMissingErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "gateway token missing")
}

// isNotPairedErr matches the gateway's NOT_PAIRED rejection. The
// openclaw-go SDK formats hello rejections as
// "connect rejected: NOT_PAIRED: pairing required", so the code is
// the most reliable substring to look for.
func isNotPairedErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "NOT_PAIRED")
}

// isAPIKeyErr matches the error string the OpenAI-compat backend emits
// for HTTP 401 / 403 responses. The backend formats the message
// uniformly so the TUI can route it into the API-key auth modal
// without parsing the upstream provider's body.
func isAPIKeyErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "api key required")
}

// handleConnectResult routes a connect outcome: success transitions to
// the agent picker and publishes the new client to the app-layer
// driver; recoverable auth errors open a modal; everything else lands
// the user back on the connections picker with an error banner.
func (m AppModel) handleConnectResult(msg connectResultMsg) (AppModel, tea.Cmd) {
	if msg.err == nil && msg.backend != nil {
		// Success — promote to default and publish the backend.
		if m.store != nil && msg.connection != nil {
			m.store.MarkUsed(msg.connection.ID)
		}
		m.backend = msg.backend
		m.activeConn = msg.connection
		if m.onBackendChanged != nil {
			cb := m.onBackendChanged
			b := msg.backend
			go cb(b) // blocking send; do off the event loop
		}
		// Consume the one-shot --agent override here: the picker will
		// resolve it on its first agentsLoadedMsg. Cleared so a later
		// reconnect (auth retry, /connections, etc.) doesn't re-apply
		// it against an unrelated connection's agent list.
		autoPick := m.initialAgent
		m.initialAgent = ""
		m.selectModel = newSelectModel(msg.backend, m.hideActionHints, m.managed, m.activeConn, m.disableExitKeys, autoPick)
		m.selectModel.setSize(m.width, m.height)
		m.state = viewSelect
		var cmd tea.Cmd = m.selectModel.Init()
		if m.onConnsChanged != nil && m.store != nil {
			cb := m.onConnsChanged
			snapshot := *m.store
			notify := func() tea.Msg {
				cb(snapshot)
				return nil
			}
			cmd = tea.Batch(cmd, notify)
		}
		return m, cmd
	}

	if msg.authNeed != authRecoveryNone && msg.backend != nil {
		m.connectingModel.enterAuthModal(msg.connection, msg.backend, msg.authNeed, msg.err)
		return m, nil
	}

	// Unrecoverable: bounce back to the picker with the error.
	// Clear `lucinate chat` overrides — a different connection
	// from the picker won't share agent / session scope.
	m.initialAgent = ""
	m.initialSession = ""
	m.initialMessage = ""
	m.connectionsModel = newConnectionsModel(m.store, m.hideActionHints, m.disableExitKeys)
	m.connectionsModel.setSize(m.width, m.height)
	if msg.err != nil {
		m.connectionsModel.lastErr = msg.err
	} else {
		m.connectionsModel.lastErr = errors.New("connect failed")
	}
	m.state = viewConnections
	return m, m.connectionsModel.Init()
}

func (m AppModel) View() tea.View {
	var v tea.View
	switch m.state {
	case viewConnections:
		v = tea.NewView(m.connectionsModel.View())
	case viewConnecting:
		v = tea.NewView(m.connectingModel.View())
	case viewSelect:
		v = tea.NewView(m.selectModel.View())
	case viewChat:
		v = tea.NewView(m.chatModel.View())
		// Place the terminal's cursor on the composer. A nil cursor hides
		// it, which is what every other view wants.
		v.Cursor = m.chatModel.Cursor()
	case viewSessions:
		v = tea.NewView(m.sessionsModel.View())
	case viewConfig:
		v = tea.NewView(m.configModel.View())
	case viewAskConfig:
		v = tea.NewView(m.askConfigModel.View())
	case viewCrons:
		v = tea.NewView(m.cronsModel.View())
	case viewModelPicker:
		v = tea.NewView(m.modelPicker.View())
	case viewRoutines:
		v = tea.NewView(m.routinesModel.View())
	case viewRooms:
		v = tea.NewView(m.roomsModel.View())
		// Same reason as the chat composer: without a positioned cursor
		// the terminal draws its own wherever the last write ended, which
		// lands outside the input box.
		v.Cursor = m.roomsModel.Cursor()
	default:
		v = tea.NewView("")
	}
	v.AltScreen = true
	if m.mouseCapture {
		v.MouseMode = tea.MouseModeCellMotion
	}
	v.KeyboardEnhancements.ReportEventTypes = true
	v.ReportFocus = true
	return v
}
