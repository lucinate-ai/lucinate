package tui

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/lucinate-ai/lucinate/internal/config"
	"github.com/lucinate-ai/lucinate/internal/routines"
)

// newContextUsageTestModel builds a chatModel wired to fakeBackend with
// a session/agent key set, so the context-usage cmd has somewhere to
// look up. The fake's SessionsList behaviour is staged per-test via
// sessionsListHook.
func newContextUsageTestModel() (*chatModel, *fakeBackend) {
	fb := newFakeBackend()
	vp := viewport.New()
	m := &chatModel{
		viewport:   vp,
		backend:    fb,
		sessionKey: "agent:scout:main",
		agentID:    "scout",
		agentName:  "scout",
		width:      120,
		height:     40,
	}
	return m, fb
}

// A bracketed paste must land in the composer whole: the newlines are
// content, not submits, and the text must not be dropped.
func TestChatModel_PasteInsertsWholeTextWithoutSending(t *testing.T) {
	m := newChatModel(newFakeBackend(), "session-key", "agent-id", "test", "",
		config.DefaultPreferences(), false, "", "", false)
	m.setSize(120, 40)

	m, _ = m.Update(tea.PasteMsg{Content: "linia1\nlinia2\nlinia3"})
	if got := m.textarea.Value(); got != "linia1\nlinia2\nlinia3" {
		t.Fatalf("textarea = %q, want the pasted text whole", got)
	}
	if m.sending {
		t.Fatal("a paste must not submit the message")
	}
}

func TestLoadContextUsage_ReadsFromMatchingSessionEntry(t *testing.T) {
	m, fb := newContextUsageTestModel()
	fb.sessionsListHook = func(ctx context.Context, agentID string) (json.RawMessage, error) {
		return json.RawMessage(`{
			"sessions": [
				{"key": "agent:other:main", "totalTokens": 99999, "contextTokens": 200000},
				{"key": "agent:scout:main", "totalTokens": 65000, "contextTokens": 1000000}
			]
		}`), nil
	}

	msg, ok := m.loadContextUsage()().(contextUsageLoadedMsg)
	if !ok {
		t.Fatalf("expected contextUsageLoadedMsg, got %T", msg)
	}
	if msg.sessionKey != "agent:scout:main" {
		t.Errorf("sessionKey: got %q, want %q", msg.sessionKey, "agent:scout:main")
	}
	if msg.promptTokens != 65000 {
		t.Errorf("promptTokens: got %d, want 65000", msg.promptTokens)
	}
	if msg.contextWindow != 1000000 {
		t.Errorf("contextWindow: got %d, want 1000000", msg.contextWindow)
	}
}

func TestLoadContextUsage_FallsBackToDefaultsContextTokens(t *testing.T) {
	m, fb := newContextUsageTestModel()
	fb.sessionsListHook = func(ctx context.Context, agentID string) (json.RawMessage, error) {
		return json.RawMessage(`{
			"sessions": [
				{"key": "agent:scout:main", "totalTokens": 12345}
			],
			"defaults": {"contextTokens": 500000}
		}`), nil
	}

	msg := m.loadContextUsage()().(contextUsageLoadedMsg)
	if msg.promptTokens != 12345 {
		t.Errorf("promptTokens: got %d, want 12345", msg.promptTokens)
	}
	if msg.contextWindow != 500000 {
		t.Errorf("contextWindow should fall back to defaults.contextTokens: got %d, want 500000", msg.contextWindow)
	}
}

func TestLoadContextUsage_NoMatchingEntryReturnsZeros(t *testing.T) {
	m, fb := newContextUsageTestModel()
	fb.sessionsListHook = func(ctx context.Context, agentID string) (json.RawMessage, error) {
		return json.RawMessage(`{
			"sessions": [
				{"key": "agent:other:main", "totalTokens": 100, "contextTokens": 200}
			]
		}`), nil
	}

	msg := m.loadContextUsage()().(contextUsageLoadedMsg)
	if msg.promptTokens != 0 || msg.contextWindow != 0 {
		t.Errorf("expected zeros for unmatched session, got prompt=%d window=%d", msg.promptTokens, msg.contextWindow)
	}
	if msg.sessionKey != "agent:scout:main" {
		t.Errorf("sessionKey echoed back so handler can drop stale results: got %q", msg.sessionKey)
	}
}

func TestLoadContextUsage_EmptySessionKeyShortCircuits(t *testing.T) {
	m, fb := newContextUsageTestModel()
	m.sessionKey = ""
	called := false
	fb.sessionsListHook = func(ctx context.Context, agentID string) (json.RawMessage, error) {
		called = true
		return json.RawMessage(`{}`), nil
	}

	msg := m.loadContextUsage()().(contextUsageLoadedMsg)
	if called {
		t.Error("SessionsList must not be called when sessionKey is empty")
	}
	if msg.promptTokens != 0 || msg.contextWindow != 0 {
		t.Errorf("expected zeros, got prompt=%d window=%d", msg.promptTokens, msg.contextWindow)
	}
}

func TestLoadContextUsage_RPCErrorIsSwallowed(t *testing.T) {
	m, fb := newContextUsageTestModel()
	fb.sessionsListHook = func(ctx context.Context, agentID string) (json.RawMessage, error) {
		return nil, errors.New("gateway down")
	}

	// The header should never error out the chat view because the
	// percentage couldn't be loaded — the cmd must still emit a
	// well-formed (zero-valued) message.
	msg := m.loadContextUsage()().(contextUsageLoadedMsg)
	if msg.promptTokens != 0 || msg.contextWindow != 0 {
		t.Errorf("expected zeros on RPC error, got prompt=%d window=%d", msg.promptTokens, msg.contextWindow)
	}
}

func TestContextUsageLoadedMsg_IgnoresStaleSession(t *testing.T) {
	m, _ := newContextUsageTestModel()
	m.sessionKey = "agent:scout:main"
	m.promptTokens = 1
	m.contextWindow = 2

	updated, _ := m.Update(contextUsageLoadedMsg{
		sessionKey:    "agent:other:main",
		promptTokens:  9999,
		contextWindow: 8888,
	})

	if updated.promptTokens != 1 || updated.contextWindow != 2 {
		t.Errorf("stale snapshot should not overwrite live state, got prompt=%d window=%d",
			updated.promptTokens, updated.contextWindow)
	}
}

func TestContextUsageLoadedMsg_AppliesMatchingSession(t *testing.T) {
	m, _ := newContextUsageTestModel()

	updated, _ := m.Update(contextUsageLoadedMsg{
		sessionKey:    "agent:scout:main",
		promptTokens:  4242,
		contextWindow: 100000,
	})

	if updated.promptTokens != 4242 {
		t.Errorf("promptTokens: got %d, want 4242", updated.promptTokens)
	}
	if updated.contextWindow != 100000 {
		t.Errorf("contextWindow: got %d, want 100000", updated.contextWindow)
	}
}

func TestModelSwitchedMsg_TriggersContextUsageRefresh(t *testing.T) {
	m, fb := newContextUsageTestModel()
	called := false
	fb.sessionsListHook = func(ctx context.Context, agentID string) (json.RawMessage, error) {
		called = true
		return json.RawMessage(`{"sessions":[]}`), nil
	}

	_, cmd := m.Update(modelSwitchedMsg{modelID: "deepseek/deepseek-v4-flash"})
	if cmd == nil {
		t.Fatal("expected a refresh cmd after model switch")
	}
	// Drain the returned message — the cmd should hit SessionsList
	// because a new model can change the session's contextTokens.
	cmd()
	if !called {
		t.Error("model switch must refresh context usage via SessionsList")
	}
}

func TestHistoryRefreshMsg_TriggersContextUsageRefresh(t *testing.T) {
	m, fb := newContextUsageTestModel()
	called := false
	fb.sessionsListHook = func(ctx context.Context, agentID string) (json.RawMessage, error) {
		called = true
		return json.RawMessage(`{"sessions":[]}`), nil
	}

	_, cmd := m.Update(historyRefreshMsg{messages: []chatMessage{{role: "assistant", content: "ok"}}})
	if cmd == nil {
		t.Fatal("expected a batch cmd that refreshes context usage")
	}
	// historyRefreshMsg fires after every completed turn; both
	// loadStats and loadContextUsage are batched. Run the batch and
	// fish out the SessionsList call.
	drainBatch(t, cmd)
	if !called {
		t.Error("history refresh must re-pull the context-usage snapshot so the % keeps up per turn")
	}
}

// drainBatch executes every leaf cmd produced by tea.Batch so test
// hooks get hit even when the batch wraps multiple commands.
func drainBatch(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		return
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, sub := range batch {
			drainBatch(t, sub)
		}
	}
}

// TestChatModel_PreloadedPendingMessage_DrainsOnHistoryLoaded verifies
// the `lucinate chat <message>` auto-submit path: a chatModel
// constructed with an initialMessage queues it so the first
// historyLoadedMsg drains it through drainQueue, surfacing the user
// turn and a streaming assistant placeholder in the visible message
// list. The pre-history-load delay matches what a human typing would
// see (history scrollback first, then their message).
// The real terminal cursor must land inside the composer, so pin the
// computed offset to the view View() actually renders: if the layout gains
// a region and cursorOffset() is not updated, this fails instead of parking
// the cursor on the wrong row.
func TestChatModel_CursorOffsetMatchesView(t *testing.T) {
	m := newChatModel(newFakeBackend(), "session-key", "agent-id", "test", "",
		config.DefaultPreferences(), false, "conn", "", false)
	m.setSize(80, 24)

	lines := strings.Split(ansi.Strip(m.View()), "\n")
	top := -1
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "╭") {
			top = i // the input box's top border
		}
	}
	if top < 0 {
		t.Fatalf("no input box in the view:\n%s", m.View())
	}

	x, y, ok := m.cursorOffset()
	if !ok {
		t.Fatal("cursorOffset reported no cursor for a focused, visible input")
	}
	if y != top+1 {
		t.Fatalf("cursor row = %d, want %d (first row inside the input box, whose top border is row %d)", y, top+1, top)
	}
	if x != 2 {
		t.Fatalf("cursor col = %d, want 2 (left border + horizontal padding)", x)
	}

	cur := m.Cursor()
	if cur == nil {
		t.Fatal("Cursor() = nil for a focused, visible input")
	}
	if cur.Position.Y != top+1 || cur.Position.X != 2 {
		t.Fatalf("Cursor() = (%d,%d), want (2,%d)", cur.Position.X, cur.Position.Y, top+1)
	}
}

// The virtual cursor is what produced two blinking cursors: the app drew a
// block while the terminal painted its own caret. Keep it off.
func TestChatModel_UsesTheRealCursorNotTheVirtualOne(t *testing.T) {
	m := newChatModel(newFakeBackend(), "session-key", "agent-id", "test", "",
		config.DefaultPreferences(), false, "", "", false)
	if m.textarea.VirtualCursor() {
		t.Fatal("textarea still uses its virtual cursor — the app would draw a second cursor")
	}
	if m.Cursor() == nil {
		t.Fatal("no real cursor to place; the composer would be cursorless")
	}

	// A hidden input has no cursor to place.
	hidden := newChatModel(newFakeBackend(), "session-key", "agent-id", "test", "",
		config.DefaultPreferences(), true, "", "", false)
	if hidden.Cursor() != nil {
		t.Fatal("a hidden input should report no cursor")
	}
}

func TestChatModel_PreloadedPendingMessage_DrainsOnHistoryLoaded(t *testing.T) {
	fb := newFakeBackend()
	m := newChatModel(fb, "session-key", "agent-id", "test", "", config.DefaultPreferences(), false, "", "hello", false)

	if len(m.pendingMessages) != 1 || m.pendingMessages[0] != "hello" {
		t.Fatalf("constructor should have queued initialMessage; pendingMessages=%v", m.pendingMessages)
	}
	if m.sending {
		t.Fatal("should not be sending until history loads")
	}
	if len(m.messages) != 0 {
		t.Fatalf("messages should be empty pre-history-load; got %d", len(m.messages))
	}

	var cmd tea.Cmd
	m, cmd = m.Update(historyLoadedMsg{messages: nil, err: nil})

	if cmd == nil {
		t.Fatal("expected drainQueue cmd after history load with a queued message")
	}
	if !m.sending {
		t.Error("sending must be true after drain so subsequent enters queue rather than fire")
	}
	if len(m.pendingMessages) != 0 {
		t.Errorf("pendingMessages should be drained; got %v", m.pendingMessages)
	}
	// drainQueue appends the user turn and a streaming assistant
	// placeholder. The exact role sequence is what the visible chat
	// will render.
	if len(m.messages) != 2 {
		t.Fatalf("expected 2 messages (user + streaming assistant), got %d: %+v", len(m.messages), m.messages)
	}
	if m.messages[0].role != "user" || m.messages[0].content != "hello" {
		t.Errorf("messages[0] = %+v, want user/hello", m.messages[0])
	}
	if m.messages[1].role != "assistant" || !m.messages[1].streaming {
		t.Errorf("messages[1] = %+v, want streaming assistant placeholder", m.messages[1])
	}
}

// TestChatModel_HistoryLoadError_ShowsSystemMessage verifies that
// a failed chat.history fetch (e.g. when the gateway can't resolve a
// cron-isolated session key) surfaces the error to the user instead
// of leaving the view silently blank — the original symptom that
// pressing 'T' on a cron details page produced.
func TestChatModel_HistoryLoadError_ShowsSystemMessage(t *testing.T) {
	fb := newFakeBackend()
	m := newChatModel(fb, "session-key", "agent-id", "test", "", config.DefaultPreferences(), false, "", "", false)

	loadErr := errors.New("gateway returned ENOENT")
	m, _ = m.Update(historyLoadedMsg{messages: nil, err: loadErr})

	if m.historyLoading {
		t.Error("historyLoading should be cleared after the load attempt")
	}
	if len(m.messages) != 1 {
		t.Fatalf("expected a system error message; got %d messages", len(m.messages))
	}
	if m.messages[0].role != "system" || m.messages[0].errMsg == "" {
		t.Errorf("expected system message with errMsg set; got %+v", m.messages[0])
	}
}

// TestChatModel_NoInitialMessage_NoDrain verifies the regression
// case: without a preloaded message, a historyLoadedMsg must not
// kick a stray drain (which would surface as a confused user turn
// with no actual content to send).
func TestChatModel_NoInitialMessage_NoDrain(t *testing.T) {
	fb := newFakeBackend()
	m := newChatModel(fb, "session-key", "agent-id", "test", "", config.DefaultPreferences(), false, "", "", false)

	if len(m.pendingMessages) != 0 {
		t.Fatalf("no initialMessage must mean empty pendingMessages; got %v", m.pendingMessages)
	}

	var cmd tea.Cmd
	m, cmd = m.Update(historyLoadedMsg{messages: nil, err: nil})

	if cmd != nil {
		t.Errorf("no drain expected when pendingMessages empty; got cmd=%v", cmd)
	}
	if m.sending {
		t.Error("sending must remain false")
	}
	if len(m.messages) != 0 {
		t.Errorf("messages should remain empty; got %+v", m.messages)
	}
}

// TestChatBackConfirmNamesDestination pins the navigation-confirm
// prompt to the chat's origin: the user must be told where Esc is
// actually sending them before queued messages or a routine are lost.
func TestChatBackConfirmNamesDestination(t *testing.T) {
	t.Run("sessions origin", func(t *testing.T) {
		m := newSlashTabTestModel()
		m.backLabel = "Returning to sessions"
		m.pendingMessages = []string{"follow-up"}
		next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		if next.pendingNavConfirm == nil {
			t.Fatal("expected a navigation confirm while a queued message is at risk")
		}
		if !strings.Contains(next.pendingNavConfirm.prompt, "Returning to sessions") {
			t.Errorf("prompt = %q, want it to name the sessions destination", next.pendingNavConfirm.prompt)
		}
	})
	t.Run("picker default", func(t *testing.T) {
		m := newSlashTabTestModel()
		m.pendingMessages = []string{"follow-up"}
		next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		if next.pendingNavConfirm == nil {
			t.Fatal("expected a navigation confirm while a queued message is at risk")
		}
		if !strings.Contains(next.pendingNavConfirm.prompt, "Switching agents") {
			t.Errorf("prompt = %q, want the picker default", next.pendingNavConfirm.prompt)
		}
	})
	t.Run("idle esc emits the origin-aware back", func(t *testing.T) {
		m := newSlashTabTestModel()
		_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		if cmd == nil {
			t.Fatal("expected esc to arm a navigation")
		}
		if _, ok := cmd().(goBackFromChatMsg); !ok {
			t.Fatalf("expected goBackFromChatMsg, got %T", cmd())
		}
	})
}

func TestChatModel_TranscriptEsc_ReturnsToCronDetail(t *testing.T) {
	fb := newFakeBackend()
	m := newChatModel(fb, "", "agent-id", "agent-id", "", config.DefaultPreferences(), true, "", "", false)
	m.transcript = true

	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if cmd == nil {
		t.Fatal("expected esc on transcript chat to emit a back cmd")
	}
	if _, ok := cmd().(goBackFromCronTranscriptMsg); !ok {
		t.Errorf("expected goBackFromCronTranscriptMsg, got %T", cmd())
	}
}

func TestChatModel_NonTranscriptEsc_DoesNothingWhenIdle(t *testing.T) {
	fb := newFakeBackend()
	m := newChatModel(fb, "session-key", "agent-id", "agent-id", "", config.DefaultPreferences(), false, "", "", false)

	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if cmd != nil {
		// A regular chat must not bubble a back signal on esc — that path
		// is reserved for the transcript-mode model.
		if _, ok := cmd().(goBackFromCronTranscriptMsg); ok {
			t.Errorf("non-transcript esc must not emit goBackFromCronTranscriptMsg")
		}
	}
}

// TestChatFooter_EscHintParityWithEscAction guards against the drift this
// fix repairs: the footer used to advertise a static "esc: back" even
// while esc cancelled the turn in flight, so the one key that stops a
// runaway generation was the one key the hint misdescribed. Every state
// below asserts both halves of the contract — what the footer says AND
// what esc actually does — so the hint and the handler cannot separate
// again.
func TestChatFooter_EscHintParityWithEscAction(t *testing.T) {
	tests := []struct {
		name     string
		setup    func(m *chatModel)
		wantHint string
		check    func(t *testing.T, next *chatModel, cmd tea.Cmd)
	}{
		{
			name:     "idle: hint says back and esc goes back",
			setup:    func(m *chatModel) {},
			wantHint: "esc: back",
			check: func(t *testing.T, next *chatModel, cmd tea.Cmd) {
				if cmd == nil {
					t.Fatal("expected esc to arm a navigation")
				}
				if _, ok := cmd().(goBackFromChatMsg); !ok {
					t.Fatalf("expected goBackFromChatMsg, got %T", cmd())
				}
			},
		},
		{
			name: "turn in flight: hint says cancel and esc aborts the run",
			setup: func(m *chatModel) {
				m.sending = true
				m.runID = "run-1"
			},
			wantHint: "esc: cancel",
			check: func(t *testing.T, next *chatModel, cmd tea.Cmd) {
				if cmd == nil {
					t.Fatal("expected esc to abort the run")
				}
				if _, ok := cmd().(chatAbortMsg); !ok {
					t.Fatalf("expected chatAbortMsg, got %T", cmd())
				}
				if next.sending {
					t.Error("expected the turn to be cancelled")
				}
			},
		},
		{
			name: "routine active: hint says cancel and esc ends the routine",
			setup: func(m *chatModel) {
				m.activeRoutine = &activeRoutine{
					routine: routines.Routine{Name: "demo"},
					mode:    routines.ModeAuto,
				}
			},
			wantHint: "esc: cancel",
			check: func(t *testing.T, next *chatModel, cmd tea.Cmd) {
				if next.activeRoutine != nil {
					t.Error("expected esc to end the routine")
				}
				if cmd != nil {
					t.Errorf("expected no navigation while the routine ends, got a %T cmd", cmd)
				}
			},
		},
		{
			name: "nav-confirm pending: hint says cancel and esc dismisses the prompt",
			setup: func(m *chatModel) {
				m.pendingNavConfirm = &pendingNavConfirm{
					prompt: "Switching agents will discard 1 queued message. Continue? (y/n)",
				}
			},
			wantHint: "esc: cancel",
			check: func(t *testing.T, next *chatModel, cmd tea.Cmd) {
				if next.pendingNavConfirm != nil {
					t.Error("expected esc to dismiss the nav-confirm prompt")
				}
				if cmd != nil {
					t.Error("expected no cmd when dismissing the prompt")
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newSlashTabTestModel()
			tt.setup(m)
			if got := ansi.Strip(m.View()); !strings.Contains(got, tt.wantHint) {
				t.Errorf("footer must advertise %q, got:\n%s", tt.wantHint, got)
			}
			next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
			tt.check(t, &next, cmd)
		})
	}
}

// TestNewChatModel_DefaultCursorMatchesBubblesPalette guards the
// default branch of the gate: when the embedder hasn't asked for a
// bright cursor (the desktop CLI case), the textarea is left on
// Bubbles' library default — `lipgloss.Color("7")`, ANSI 8-colour
// light grey — so terminals that render that index brightly enough
// keep their familiar appearance.
func TestNewChatModel_DefaultCursorMatchesBubblesPalette(t *testing.T) {
	m := newChatModel(newFakeBackend(), "agent:scout:main", "scout", "scout", "", config.DefaultPreferences(), false, "home", "", false)
	got := m.textarea.Styles().Cursor.Color
	want := lipgloss.Color("7")
	if got != want {
		t.Errorf("default cursor color = %v, want %v (bubbles default ANSI 7) — desktop CLI must keep the library palette",
			got, want)
	}
}

// TestNewChatModel_BrightCursor_PinsToAnsi15 guards the override
// branch: embedders that pass brightCursor=true (typically because
// their host's ANSI 7 mapping is too dim) get the cursor pinned to
// ANSI 15 (bright white) so the reverse-swapped block is visible
// regardless of palette luminance choices.
func TestNewChatModel_BrightCursor_PinsToAnsi15(t *testing.T) {
	m := newChatModel(newFakeBackend(), "agent:scout:main", "scout", "scout", "", config.DefaultPreferences(), false, "home", "", true)
	got := m.textarea.Styles().Cursor.Color
	want := lipgloss.Color("15")
	if got != want {
		t.Errorf("textarea cursor color = %v, want %v (ANSI bright white). brightCursor=true must pin to a guaranteed-visible block.",
			got, want)
	}
}
