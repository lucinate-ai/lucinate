package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/a3tai/openclaw-go/protocol"
	"github.com/charmbracelet/x/ansi"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

func pendingCleanupTestError() error {
	return fmt.Errorf("%w: agents delete: agents.delete: UNAVAILABLE: Agent \"alpha\" was removed from configuration, but deletion cleanup is still pending: session-store cleanup failed; /tmp/alpha/sessions.sqlite", backend.ErrAgentDeletionCleanupPending)
}

func newPendingCleanupModel(t *testing.T, fb *fakeBackend, keepFiles bool) selectModel {
	t.Helper()
	fb.caps.AgentManagement = true
	fb.deleteAgentErr = pendingCleanupTestError()
	m := newSelectModel(fb, false, false, nil, false, "")
	m = loadAgents(m, protocol.AgentSummary{ID: "alpha", Name: "Alpha"})
	m, _ = m.TriggerAction("delete-agent")
	m.confirmInput.SetValue("Alpha")
	m.keepFiles = keepFiles

	m, cmd := m.TriggerAction("confirm-delete")
	if cmd == nil {
		t.Fatal("expected the confirmed delete to dispatch a command")
	}
	msg, ok := cmd().(agentDeletedMsg)
	if !ok {
		t.Fatal("expected the delete command to return agentDeletedMsg")
	}
	m, _ = m.Update(msg)
	if !m.deleteCleanupPending {
		t.Fatal("expected the classified response to enter pending-cleanup state")
	}
	return m
}

func TestSelectModel_CleanupPendingReportsOutcome(t *testing.T) {
	fb := newFakeBackend()
	m := newPendingCleanupModel(t, fb, true)

	if m.deleteCleanupRetried {
		t.Error("expected deleteCleanupRetried=false before finish-cleanup")
	}
	if m.deleteErr != nil {
		t.Errorf("expected the raw pending error to be hidden, got %v", m.deleteErr)
	}
	view := ansi.Strip(m.View())
	for _, want := range []string{
		`"Alpha" was deleted`,
		"The gateway could not finish removing its stored conversations.",
		"Cleanup is pending.",
		"enter: finish cleanup",
		"esc: close",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("expected view to contain %q, got:\n%s", want, view)
		}
	}
	for _, unwanted := range []string{
		`Delete "Alpha"?`,
		"session-store cleanup failed",
		"/tmp/alpha",
		"Type the agent name",
		"Files mode:",
	} {
		if strings.Contains(view, unwanted) {
			t.Errorf("expected view not to contain %q, got:\n%s", unwanted, view)
		}
	}

	if !hasAction(m, "finish-cleanup") {
		t.Errorf("expected finish-cleanup action, got %+v", m.Actions())
	}
	if hasAction(m, "confirm-delete") || hasAction(m, "toggle-keep-files") {
		t.Errorf("expected ordinary delete actions to be hidden, got %+v", m.Actions())
	}
	for _, action := range m.Actions() {
		if action.ID == "cancel-delete" && action.Label != "Close" {
			t.Errorf("cancel label = %q, want Close", action.Label)
		}
	}
}

func TestSelectModel_FinishCleanupRepeatsRequestAndReportsStillPending(t *testing.T) {
	fb := newFakeBackend()
	m := newPendingCleanupModel(t, fb, false)
	fb.deleteAgentErr = pendingCleanupTestError()

	m, cmd := m.TriggerAction("finish-cleanup")
	if cmd == nil {
		t.Fatal("expected finish-cleanup to dispatch a command")
	}
	if !m.deleting {
		t.Fatal("expected finish-cleanup to set deleting")
	}
	if m.deleteCleanupRetried {
		t.Error("expected deleteCleanupRetried to remain false until a repeated classified response")
	}
	if got := ansi.Strip(m.viewConfirmDelete()); !strings.Contains(got, "Finishing cleanup...") {
		t.Fatalf("expected in-flight cleanup status, got:\n%s", got)
	}
	if len(m.Actions()) != 0 {
		t.Errorf("expected no actions while cleanup is in flight, got %+v", m.Actions())
	}
	for _, key := range []tea.KeyPressMsg{{Code: tea.KeyEnter}, {Code: tea.KeyEscape}} {
		if _, guardedCmd := m.handleKey(key); guardedCmd != nil {
			t.Errorf("expected key %q to be ignored while cleanup is in flight", key.String())
		}
	}

	msg, ok := cmd().(agentDeletedMsg)
	if !ok {
		t.Fatal("expected finish-cleanup to return agentDeletedMsg")
	}
	m, _ = m.Update(msg)
	if m.deleting || !m.deleteCleanupPending || !m.deleteCleanupRetried {
		t.Fatalf("unexpected state after repeated refusal: deleting=%v pending=%v retried=%v", m.deleting, m.deleteCleanupPending, m.deleteCleanupRetried)
	}
	if len(fb.deletedAgents) != 2 {
		t.Fatalf("expected initial delete and finish-cleanup calls, got %d", len(fb.deletedAgents))
	}
	for i, call := range fb.deletedAgents {
		if call.AgentID != "alpha" || !call.DeleteFiles {
			t.Errorf("call %d = %+v, want agent alpha with DeleteFiles=true", i, call)
		}
	}

	view := ansi.Strip(m.viewConfirmDelete())
	for _, want := range []string{
		"The gateway still has not finished removing its stored conversations.",
		"Cleanup is still pending.",
		"enter: finish cleanup",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("expected repeated view to contain %q, got:\n%s", want, view)
		}
	}
	if strings.Contains(view, "session-store cleanup failed") {
		t.Errorf("expected raw gateway refusal to stay hidden, got:\n%s", view)
	}
	if !hasAction(m, "finish-cleanup") {
		t.Errorf("expected finish-cleanup to remain available, got %+v", m.Actions())
	}
}

func TestSelectModel_FinishCleanupSuccessClearsPendingAfterSync(t *testing.T) {
	fb := newFakeBackend()
	m := newPendingCleanupModel(t, fb, true)
	fb.deleteAgentErr = nil

	m, cmd := m.TriggerAction("finish-cleanup")
	if cmd == nil {
		t.Fatal("expected finish-cleanup to dispatch a command")
	}
	msg := cmd().(agentDeletedMsg)
	if len(fb.deletedAgents) != 2 {
		t.Fatalf("expected initial delete and finish-cleanup calls, got %d", len(fb.deletedAgents))
	}
	if got := fb.deletedAgents[1]; got.AgentID != "alpha" || got.DeleteFiles {
		t.Errorf("finish-cleanup call = %+v, want agent alpha with DeleteFiles=false", got)
	}
	m, _ = m.Update(msg)
	if !m.syncing || !m.deleteCleanupPending {
		t.Fatalf("expected syncing with pending state until the list loads, got syncing=%v pending=%v", m.syncing, m.deleteCleanupPending)
	}
	if got := ansi.Strip(m.viewConfirmDelete()); !strings.Contains(got, "Cleanup finished; refreshing the agent list...") {
		t.Fatalf("expected successful cleanup status, got:\n%s", got)
	}
	if _, guardedCmd := m.TriggerAction("finish-cleanup"); guardedCmd != nil {
		t.Error("expected finish-cleanup action to be disabled during sync")
	}
	for _, key := range []tea.KeyPressMsg{{Code: tea.KeyEnter}, {Code: tea.KeyEscape}} {
		if _, guardedCmd := m.handleKey(key); guardedCmd != nil {
			t.Errorf("expected key %q to be ignored during sync", key.String())
		}
	}
	if len(m.Actions()) != 0 {
		t.Errorf("expected no actions during sync, got %+v", m.Actions())
	}

	m, _ = m.Update(agentsLoadedMsg{result: &protocol.AgentsListResult{Agents: []protocol.AgentSummary{}}})
	if m.syncing || m.deleteCleanupPending || m.deleteCleanupRetried {
		t.Errorf("expected pending state to clear after sync, got syncing=%v pending=%v retried=%v", m.syncing, m.deleteCleanupPending, m.deleteCleanupRetried)
	}
	if m.subState != subStateList || m.pendingDeleteID != "" || m.pendingDeleteName != "" {
		t.Errorf("expected delete form to reset after sync, got subState=%v id=%q name=%q", m.subState, m.pendingDeleteID, m.pendingDeleteName)
	}
}

func TestSelectModel_FinishCleanupDifferentErrorKeepsPendingOutcome(t *testing.T) {
	fb := newFakeBackend()
	m := newPendingCleanupModel(t, fb, true)
	fb.deleteAgentErr = fmt.Errorf("boom")

	m, cmd := m.TriggerAction("finish-cleanup")
	if cmd == nil {
		t.Fatal("expected finish-cleanup to dispatch a command")
	}
	msg := cmd().(agentDeletedMsg)
	m, _ = m.Update(msg)
	if !m.deleteCleanupPending || m.deleteErr == nil {
		t.Fatalf("expected pending outcome and inline error, got pending=%v err=%v", m.deleteCleanupPending, m.deleteErr)
	}
	if m.deleteCleanupRetried {
		t.Error("expected a different error not to mark a repeated classified response")
	}
	view := ansi.Strip(m.viewConfirmDelete())
	for _, want := range []string{
		`"Alpha" was deleted`,
		"The gateway could not finish removing its stored conversations.",
		"Cleanup is pending.",
		"Error: boom",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("expected view to contain %q, got:\n%s", want, view)
		}
	}
	for _, unwanted := range []string{`Delete "Alpha"?`, "Cleanup is still pending.", "still has not finished"} {
		if strings.Contains(view, unwanted) {
			t.Errorf("expected view not to contain %q, got:\n%s", unwanted, view)
		}
	}
}

func TestSelectModel_PendingCleanupKeyRoutingAndCancel(t *testing.T) {
	fb := newFakeBackend()
	m := newPendingCleanupModel(t, fb, false)

	m, _ = m.TriggerAction("toggle-keep-files")
	if m.keepFiles {
		t.Error("expected files toggle to be disabled while cleanup is pending")
	}
	if _, cmd := m.TriggerAction("confirm-delete"); cmd != nil {
		t.Error("expected ordinary confirm-delete to be disabled while cleanup is pending")
	}
	m, _ = m.handleKey(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.keepFiles {
		t.Error("expected tab to be ignored while cleanup is pending")
	}
	m, _ = m.handleKey(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if got := m.confirmInput.Value(); got != "Alpha" {
		t.Errorf("expected hidden name input to remain unchanged, got %q", got)
	}
	m, _ = m.Update(tea.PasteMsg{Content: " changed"})
	if got := m.confirmInput.Value(); got != "Alpha" {
		t.Errorf("expected paste not to change the hidden name input, got %q", got)
	}

	fb.deleteAgentErr = pendingCleanupTestError()
	m, cmd := m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil || !m.deleting {
		t.Fatal("expected Enter to dispatch finish-cleanup")
	}
	msg := cmd().(agentDeletedMsg)
	m, _ = m.Update(msg)
	m, _ = m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.subState != subStateList || m.deleteCleanupPending || m.deleteCleanupRetried {
		t.Errorf("expected Esc to close and clear pending state, got subState=%v pending=%v retried=%v", m.subState, m.deleteCleanupPending, m.deleteCleanupRetried)
	}
	if m.pendingDeleteID != "" || m.pendingDeleteName != "" {
		t.Errorf("expected pending delete fields to clear, got id=%q name=%q", m.pendingDeleteID, m.pendingDeleteName)
	}
}

func TestSelectModel_LateCleanupResponseAfterCancelDoesNotEnterPending(t *testing.T) {
	fb := newFakeBackend()
	m := newPendingCleanupModel(t, fb, true)
	fb.deleteAgentErr = pendingCleanupTestError()

	m, cmd := m.TriggerAction("finish-cleanup")
	if cmd == nil {
		t.Fatal("expected finish-cleanup to dispatch a command")
	}
	m, _ = m.TriggerAction("cancel-delete")
	msg := cmd().(agentDeletedMsg)
	m, _ = m.Update(msg)
	if m.deleteCleanupPending {
		t.Error("expected a late response after cancel not to recreate hidden pending state")
	}
}
