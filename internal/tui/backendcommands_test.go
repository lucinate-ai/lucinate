package tui

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/a3tai/openclaw-go/protocol"
	"github.com/charmbracelet/x/ansi"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/client"
	"github.com/lucinate-ai/lucinate/internal/config"
)

// commandBackend is a fakeBackend with slash commands of its own.
type commandBackend struct {
	*fakeBackend
	commands []backend.Command
	listErr  error
	lists    int

	// ran records each forwarded line; reply answers it, defaulting to
	// the run-id shape a gateway that streams events returns.
	ran    []string
	runIDs []string
	reply  *backend.CommandResult
	runErr error

	sent []string
}

func (b *commandBackend) Commands(context.Context, string, string) ([]backend.Command, error) {
	b.lists++
	return b.commands, b.listErr
}

func (b *commandBackend) RunCommand(_ context.Context, _, line, id string) (*backend.CommandResult, error) {
	b.ran = append(b.ran, line)
	b.runIDs = append(b.runIDs, id)
	if b.runErr != nil {
		return nil, b.runErr
	}
	if b.reply != nil {
		return b.reply, nil
	}
	return &backend.CommandResult{RunID: id}, nil
}

func (b *commandBackend) ChatSend(_ context.Context, _ string, params backend.ChatSendParams) (*protocol.ChatSendResult, error) {
	b.sent = append(b.sent, params.Message)
	return &protocol.ChatSendResult{RunID: "turn-run"}, nil
}

func newCommandBackend() *commandBackend {
	return &commandBackend{
		fakeBackend: newFakeBackend(),
		commands: []backend.Command{
			{Name: "/policy", Description: "Current-chat approvals,\nScratch and access level"},
			{Name: "/permission", Aliases: []string{"/perm"}, Description: "Session permission mode"},
			{Name: "/reset", Description: "Gateway reset"},
			{Name: "/review", Description: "Gateway review"},
		},
	}
}

func newCommandChatModel(t *testing.T, b backend.Backend, initialMessage string) chatModel {
	t.Helper()
	m := newChatModel(b, "main", "agent-1", "Agent", "model", config.Preferences{}, false, "test", initialMessage, false)
	m.setSize(100, 40)
	m.historyLoading = false
	if cb, ok := b.(*commandBackend); ok {
		m.backendCommands = cb.commands
	}
	return m
}

// runCmds executes a command tree and returns the messages the chat model
// would receive from it, leaving out the spinner's own ticks.
func runCmds(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		var out []tea.Msg
		for _, c := range msg {
			out = append(out, runCmds(c)...)
		}
		return out
	case nil, spinnerTickMsg:
		return nil
	default:
		return []tea.Msg{msg}
	}
}

// pump feeds the command-related results of cmd back into the model.
func pump(m chatModel, cmd tea.Cmd) chatModel {
	for _, msg := range runCmds(cmd) {
		switch msg.(type) {
		case backendCommandsMsg, backendCommandResultMsg, chatSentMsg:
			var next tea.Cmd
			m, next = m.Update(msg)
			m = pump(m, next)
		}
	}
	return m
}

func submitLine(m chatModel, text string) (chatModel, tea.Cmd) {
	m.textarea.SetValue(text)
	return m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
}

func deliver(m chatModel, ev protocol.Event) (chatModel, tea.Cmd) {
	return m.Update(GatewayEventMsg(ev))
}

func finalMessage(text string) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{"role": "assistant", "content": []map[string]string{{"type": "text", "text": text}}})
	return raw
}

func transcript(m chatModel) string {
	var b strings.Builder
	for _, msg := range m.messages {
		b.WriteString(msg.role + ": " + msg.content + msg.errMsg)
		if msg.streaming {
			b.WriteString(" (pending)")
		}
		b.WriteString("\n")
	}
	return b.String()
}

func assertTranscript(t *testing.T, m chatModel, want string) {
	t.Helper()
	if got := transcript(m); got != want {
		t.Errorf("transcript:\n%s\nwant:\n%s", got, want)
	}
}

func TestBackendCommand_ForwardedVerbatimAndSettledByDeltaLessFinal(t *testing.T) {
	b := newCommandBackend()
	m := newCommandChatModel(t, b, "")

	m, cmd := submitLine(m, "/Policy s /Some/Dir With Space")
	if !m.sending {
		t.Fatal("expected the command to be pending")
	}
	m = pump(m, cmd)
	if len(b.ran) != 1 || b.ran[0] != "/Policy s /Some/Dir With Space" {
		t.Fatalf("forwarded %q", b.ran)
	}

	m, _ = deliver(m, makeChatEvent("final", b.runIDs[0], 1, finalMessage("Scratch active.\nUse /policy n.")))

	assertTranscript(t, m, "user: /Policy s /Some/Dir With Space\nassistant: Scratch active.\nUse /policy n.\n")
	if m.sending || m.command != nil || m.runID != "" {
		t.Errorf("command did not settle: sending=%v command=%v runID=%q", m.sending, m.command, m.runID)
	}
	if m.hasStreamingMessage() {
		t.Error("spinner would keep running")
	}
}

func TestBackendCommand_EventBeforeAcknowledgement(t *testing.T) {
	b := newCommandBackend()
	m := newCommandChatModel(t, b, "")
	m, cmd := submitLine(m, "/policy")

	m, _ = deliver(m, makeChatEvent("final", m.command.runID, 1, finalMessage("Policy: block.")))
	m = pump(m, cmd) // the late acknowledgement

	assertTranscript(t, m, "user: /policy\nassistant: Policy: block.\n")
	if m.sending || m.runID != "" {
		t.Errorf("late acknowledgement reopened the turn: sending=%v runID=%q", m.sending, m.runID)
	}
}

func TestBackendCommand_FinalWithoutMessage(t *testing.T) {
	b := newCommandBackend()
	m := newCommandChatModel(t, b, "")
	m, cmd := submitLine(m, "/policy")
	m = pump(m, cmd)

	m, _ = deliver(m, makeChatEvent("final", b.runIDs[0], 1, nil))

	assertTranscript(t, m, "user: /policy\nsystem: (no reply)\n")
	if m.sending {
		t.Error("still sending")
	}
}

func TestBackendCommand_OtherRunsFinalIgnored(t *testing.T) {
	b := newCommandBackend()
	m := newCommandChatModel(t, b, "")
	m, cmd := submitLine(m, "/policy")
	m = pump(m, cmd)

	m, _ = deliver(m, makeChatEvent("final", "someone-else", 1, nil))

	if !m.sending || m.command == nil {
		t.Error("another run's final must not settle the command")
	}
}

func TestBackendCommand_StreamedRunFinalisesAsATurn(t *testing.T) {
	b := newCommandBackend()
	m := newCommandChatModel(t, b, "")
	m, cmd := submitLine(m, "/policy")
	m = pump(m, cmd)

	m, _ = deliver(m, makeChatEvent("delta", b.runIDs[0], 1, json.RawMessage(`"Working"`)))
	m, refresh := deliver(m, makeChatEvent("final", b.runIDs[0], 2, finalMessage("Working")))

	assertTranscript(t, m, "user: /policy\nassistant: Working\n")
	if m.command != nil {
		t.Error("command left pending")
	}
	refreshed := slices.ContainsFunc(runCmds(refresh), func(msg tea.Msg) bool {
		_, ok := msg.(historyRefreshMsg)
		return ok
	})
	if !refreshed {
		t.Error("a streamed command turn must refresh history like any turn")
	}
}

func TestBackendCommand_DeltaLessReplyDoesNotRefreshHistory(t *testing.T) {
	b := newCommandBackend()
	m := newCommandChatModel(t, b, "")
	m, cmd := submitLine(m, "/policy")
	m = pump(m, cmd)

	_, after := deliver(m, makeChatEvent("final", b.runIDs[0], 1, finalMessage("private code")))

	for _, msg := range runCmds(after) {
		if _, ok := msg.(historyRefreshMsg); ok {
			t.Error("history refresh would replace the live reply")
		}
	}
}

func TestBackendCommand_ErrorAndAbortEvents(t *testing.T) {
	for name, tt := range map[string]struct {
		event func(runID string) protocol.Event
		want  string
	}{
		"error":   {func(id string) protocol.Event { return makeChatEventWithError("error", id, "boom") }, "system: boom\n"},
		"aborted": {func(id string) protocol.Event { return makeChatEvent("aborted", id, 1, nil) }, "system: [aborted]\n"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newCommandBackend()
			m := newCommandChatModel(t, b, "")
			m, cmd := submitLine(m, "/policy")
			m = pump(m, cmd)

			m, _ = deliver(m, tt.event(b.runIDs[0]))

			assertTranscript(t, m, "user: /policy\n"+tt.want)
			if m.sending {
				t.Error("still sending")
			}
		})
	}
}

func TestBackendCommand_InlineReplies(t *testing.T) {
	for name, tt := range map[string]struct {
		result backend.CommandResult
		want   string
	}{
		"output":    {backend.CommandResult{Output: "Permission mode: read-only."}, "system: Permission mode: read-only.\n"},
		"notice":    {backend.CommandResult{Notice: "careful", Output: "done"}, "system: careful\nsystem: done\n"},
		"no output": {backend.CommandResult{}, "system: (no output)\n"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newCommandBackend()
			b.reply = &tt.result
			m := newCommandChatModel(t, b, "")

			m, cmd := submitLine(m, "/perm Status")
			m = pump(m, cmd)

			assertTranscript(t, m, "user: /perm Status\n"+tt.want)
			if m.sending || m.command != nil {
				t.Error("command did not settle")
			}
			if b.ran[0] != "/perm Status" {
				t.Errorf("an alias is forwarded as typed, got %q", b.ran[0])
			}
		})
	}
}

func TestBackendCommand_PromptReplyIsSubmittedAsATurn(t *testing.T) {
	b := newCommandBackend()
	b.reply = &backend.CommandResult{Prompt: "expanded skill body", Notice: "Loading skill"}
	m := newCommandChatModel(t, b, "")

	m, cmd := submitLine(m, "/permission")
	m = pump(m, cmd)

	if len(b.sent) != 1 || b.sent[0] != "expanded skill body" {
		t.Fatalf("sent %q", b.sent)
	}
	assertTranscript(t, m, "user: /permission\nsystem: Loading skill\nassistant:  (pending)\n")
	if !m.sending || m.runID != "turn-run" || m.command != nil {
		t.Errorf("expected an ordinary turn: sending=%v runID=%q command=%v", m.sending, m.runID, m.command)
	}
}

func TestBackendCommand_PrefillReply(t *testing.T) {
	b := newCommandBackend()
	b.reply = &backend.CommandResult{Prefill: "edit this prompt"}
	m := newCommandChatModel(t, b, "")

	m, cmd := submitLine(m, "/permission")
	m = pump(m, cmd)

	if got := m.textarea.Value(); got != "edit this prompt" {
		t.Errorf("composer = %q", got)
	}
	if m.sending || len(b.sent) != 0 {
		t.Error("a prefill must not be submitted")
	}
}

func TestBackendCommand_RunError(t *testing.T) {
	b := newCommandBackend()
	b.runErr = errors.New("unsupported_command")
	m := newCommandChatModel(t, b, "")

	m, cmd := submitLine(m, "/policy")
	m = pump(m, cmd)

	assertTranscript(t, m, "user: /policy\nsystem: /policy failed: unsupported_command\n")
	if m.sending {
		t.Error("still sending")
	}
}

// The gateway delivers a side result and the run's empty final in either
// order.
func TestBackendCommand_SideResult(t *testing.T) {
	for name, finalFirst := range map[string]bool{"before the final": false, "after the final": true} {
		t.Run(name, func(t *testing.T) {
			b := newCommandBackend()
			m := newCommandChatModel(t, b, "")
			m, cmd := submitLine(m, "/policy")
			m = pump(m, cmd)

			payload, _ := json.Marshal(map[string]any{"kind": "btw", "runId": b.runIDs[0], "sessionKey": "main", "text": "Side answer."})
			events := []protocol.Event{
				{EventName: eventChatSideResult, Payload: payload},
				makeChatEvent("final", b.runIDs[0], 2, nil),
			}
			if finalFirst {
				slices.Reverse(events)
			}
			for _, ev := range events {
				m, _ = deliver(m, ev)
			}

			assertTranscript(t, m, "user: /policy\nassistant: Side answer.\n")
			if m.sending {
				t.Error("still sending")
			}
		})
	}
}

func TestBackendCommand_CancelBeforeReply(t *testing.T) {
	b := newCommandBackend()
	b.reply = &backend.CommandResult{Output: "late"}
	m := newCommandChatModel(t, b, "")
	m, cmd := submitLine(m, "/permission")

	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = pump(m, cmd) // the reply that arrives after Esc

	assertTranscript(t, m, "user: /permission\nsystem: Stopped waiting for /permission — the gateway may still complete it.\n")
	if m.sending || m.command != nil {
		t.Error("still pending")
	}
}

func TestBackendCommand_DisconnectClearsPending(t *testing.T) {
	b := newCommandBackend()
	m := newCommandChatModel(t, b, "")
	m.connState = ConnStateMsg{Status: client.StatusConnected}
	m, _ = submitLine(m, "/permission")

	m.applyConnState(ConnStateMsg{Status: client.StatusDisconnected})

	if m.sending || m.command != nil || m.hasStreamingMessage() {
		t.Errorf("still pending:\n%s", transcript(m))
	}
	if m.applyConnState(ConnStateMsg{Status: client.StatusConnected}) == nil {
		t.Error("expected the catalogue to be re-read after reconnecting")
	}
}

func TestBackendCommand_LocalRowsAfterPlaceholder(t *testing.T) {
	b := newCommandBackend()
	m := newCommandChatModel(t, b, "")
	m, cmd := submitLine(m, "/policy")
	m = pump(m, cmd)
	m, _ = submitLine(m, "/think") // handled locally while the command is pending

	m, _ = deliver(m, makeChatEvent("final", b.runIDs[0], 1, finalMessage("Policy: block.")))

	if m.hasStreamingMessage() || m.sending {
		t.Errorf("placeholder left behind:\n%s", transcript(m))
	}
	if m.messages[1].content != "Policy: block." {
		t.Errorf("reply should replace the placeholder:\n%s", transcript(m))
	}
}

func TestBackendCommand_UnknownRelistsThenReports(t *testing.T) {
	b := newCommandBackend()
	m := newCommandChatModel(t, b, "")

	m, cmd := submitLine(m, "/nope hello")
	m = pump(m, cmd)

	assertTranscript(t, m, "system: unknown command: /nope (try /help)\n")
	if b.lists != 1 || len(b.ran) != 0 || len(b.sent) != 0 || m.sending {
		t.Errorf("lists=%d ran=%v sent=%v sending=%v", b.lists, b.ran, b.sent, m.sending)
	}
}

func TestBackendCommand_UnknownReportsListFailure(t *testing.T) {
	b := newCommandBackend()
	b.listErr = errors.New("missing scope")
	m := newCommandChatModel(t, b, "")

	m, cmd := submitLine(m, "/nope")
	m = pump(m, cmd)

	if got := transcript(m); !strings.Contains(got, "unknown command: /nope") || !strings.Contains(got, "missing scope") {
		t.Errorf("transcript:\n%s", got)
	}
	if !m.hasBackendCommand("/policy") {
		t.Error("a failed re-list must keep the loaded catalogue")
	}
}

func TestBackendCommand_FoundOnRelist(t *testing.T) {
	b := newCommandBackend()
	m := newCommandChatModel(t, b, "")
	m.backendCommands = nil // not loaded yet, or added since

	m, cmd := submitLine(m, "/policy status")
	m = pump(m, cmd)

	if len(b.ran) != 1 || b.ran[0] != "/policy status" {
		t.Errorf("forwarded %q\n%s", b.ran, transcript(m))
	}
}

func TestBackendCommand_PrecedenceOfBuiltInsAndSkills(t *testing.T) {
	b := newCommandBackend()
	m := newCommandChatModel(t, b, "")
	m.skills = []agentSkill{{Name: "review", Body: "Review it."}}

	handled, _ := m.handleSlashCommand("/review the diff")
	if handled {
		t.Error("a local skill takes precedence over a backend command")
	}
	handled, cmd := m.handleSlashCommand("/reset now")
	if !handled || cmd != nil || len(b.ran) != 0 {
		t.Error("a built-in with an unexpected argument must not be forwarded")
	}
	if got := transcript(m); !strings.Contains(got, "unknown command: /reset") {
		t.Errorf("transcript:\n%s", got)
	}
}

func TestBackendCommand_NoCapabilityUnchanged(t *testing.T) {
	m := newCommandChatModel(t, newFakeBackend(), "")

	handled, cmd := m.handleSlashCommand("/policy")

	if !handled || cmd != nil {
		t.Fatal("expected an immediate local answer")
	}
	assertTranscript(t, m, "system: unknown command: /policy (try /help)\n")
}

func TestBackendCommand_QueuedBehindATurn(t *testing.T) {
	b := newCommandBackend()
	m := newCommandChatModel(t, b, "")
	m, cmd := submitLine(m, "hello")
	m = pump(m, cmd)
	m, _ = deliver(m, makeChatEvent("delta", "turn-run", 1, json.RawMessage(`"Hi"`)))

	m, _ = submitLine(m, "/Policy status")
	if len(b.ran) != 0 || len(m.pendingMessages) != 1 {
		t.Fatalf("expected the command to queue: ran=%v queued=%v", b.ran, m.pendingMessages)
	}

	m, after := deliver(m, makeChatEvent("final", "turn-run", 2, finalMessage("Hi")))
	m = pump(m, after)

	if len(b.ran) != 1 || b.ran[0] != "/Policy status" || len(b.sent) != 1 {
		t.Errorf("ran=%v sent=%v", b.ran, b.sent)
	}
	m, _ = deliver(m, makeChatEvent("final", b.runIDs[0], 1, finalMessage("Policy: block.")))
	if m.sending {
		t.Error("still sending")
	}
}

func TestBackendCommand_AutoSubmitStaysLiteral(t *testing.T) {
	b := newCommandBackend()
	m := newCommandChatModel(t, b, "/policy")

	m, cmd := m.Update(historyLoadedMsg{})
	m = pump(m, cmd)

	if len(b.ran) != 0 || len(b.sent) != 1 || b.sent[0] != "/policy" {
		t.Errorf("ran=%v sent=%v", b.ran, b.sent)
	}
}

func TestBackendCommand_Help(t *testing.T) {
	b := newCommandBackend()
	m := newCommandChatModel(t, b, "")

	m, _ = submitLine(m, "/help")

	help := m.messages[len(m.messages)-1].content
	if !strings.Contains(help, "Backend commands:\n/policy — Current-chat approvals, Scratch and access level\n/permission — Session permission mode\n/review — Gateway review") {
		t.Errorf("help:\n%s", help)
	}
	if strings.Contains(help, "Gateway reset") {
		t.Error("a command a built-in shadows must not be listed")
	}
}

func TestBackendCommand_Completion(t *testing.T) {
	b := newCommandBackend()
	m := newCommandChatModel(t, b, "")

	m.textarea.SetValue("/pol")
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	if got := m.textarea.Value(); got != "/policy" {
		t.Errorf("completed to %q", got)
	}

	m.textarea.SetValue("run /pol")
	if ctx, ok := m.completionAtCursor(); ok && len(ctx.candidates) != 0 {
		t.Errorf("backend commands offered mid-message: %v", ctx.candidates)
	}
	if _, suffix := m.slashCommandHint("/rev", 4); suffix != "iew" {
		t.Errorf("hint suffix = %q", suffix)
	}
	if _, suffix := m.slashCommandHint("run /rev", 8); suffix != "" {
		t.Errorf("mid-message hint = %q", suffix)
	}
}

func TestBackendCommand_PendingRendersTypedLine(t *testing.T) {
	b := newCommandBackend()
	m := newCommandChatModel(t, b, "")

	m, _ = submitLine(m, "/policy status")

	if view := ansi.Strip(m.View()); !strings.Contains(view, "/policy status") {
		t.Errorf("view:\n%s", view)
	}
}

func TestAppModel_ForwardsCommandResultWhileAnOverlayIsOpen(t *testing.T) {
	b := newCommandBackend()
	b.reply = &backend.CommandResult{Output: "done"}
	chat := newCommandChatModel(t, b, "")
	chat, cmd := submitLine(chat, "/permission")
	app := AppModel{state: viewConfig, chatModel: chat, backend: b}

	for _, msg := range runCmds(cmd) {
		if result, ok := msg.(backendCommandResultMsg); ok {
			next, _ := app.Update(result)
			app = next.(AppModel)
		}
	}

	if app.chatModel.sending || app.chatModel.command != nil {
		t.Error("the chat behind the overlay did not settle")
	}
}
