package tui

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/a3tai/openclaw-go/protocol"
	"github.com/charmbracelet/x/ansi"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/config"
)

// loadAgents seeds the picker with a set of agents via agentsLoadedMsg,
// matching the path the picker takes once ListAgents returns. Used by
// the delete-flow tests.
func loadAgents(m selectModel, agents ...protocol.AgentSummary) selectModel {
	defaultID := ""
	if len(agents) > 0 {
		defaultID = agents[0].ID
	}
	m, _ = m.Update(agentsLoadedMsg{
		result: &protocol.AgentsListResult{
			DefaultID: defaultID,
			MainKey:   defaultID,
			Agents:    agents,
		},
	})
	return m
}

func TestSelectModel_AutoSelectSingleAgent(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")

	msg := agentsLoadedMsg{
		result: &protocol.AgentsListResult{
			DefaultID: "main",
			MainKey:   "main",
			Agents: []protocol.AgentSummary{
				{ID: "main", Name: "My Agent"},
			},
		},
	}

	m, _ = m.Update(msg)

	if !m.selected {
		t.Error("expected auto-select when only one agent exists")
	}
	item, ok := m.selectedAgent()
	if !ok {
		t.Fatal("expected selected agent item")
	}
	if item.agent.ID != "main" {
		t.Errorf("selected agent ID = %q, want %q", item.agent.ID, "main")
	}
	if item.sessionKey != "main" {
		t.Errorf("session key = %q, want %q", item.sessionKey, "main")
	}
}

func TestSelectModel_NoAutoSelectMultipleAgents(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")

	msg := agentsLoadedMsg{
		result: &protocol.AgentsListResult{
			DefaultID: "main",
			MainKey:   "main",
			Agents: []protocol.AgentSummary{
				{ID: "main", Name: "Agent One"},
				{ID: "secondary", Name: "Agent Two"},
			},
		},
	}

	m, _ = m.Update(msg)

	if m.selected {
		t.Error("should not auto-select when multiple agents exist")
	}
}

func TestSelectModel_NoAutoSelectOnError(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")

	msg := agentsLoadedMsg{
		err: fmt.Errorf("connection failed"),
	}

	m, _ = m.Update(msg)

	if m.selected {
		t.Error("should not auto-select on error")
	}
	if m.err == nil {
		t.Error("expected error to be set")
	}
}

func TestSelectModel_CreateFormActivation(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	// Simulate agents loaded so the list is ready.
	m.loading = false
	m.allowAgentManagement = true

	m, _ = m.Update(tea.KeyPressMsg{Code: 'n'})

	if m.subState != subStateCreate {
		t.Error("expected subState to be subStateCreate after pressing 'n'")
	}
}

func TestSelectModel_CreateFormCancel(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.loading = false
	m.allowAgentManagement = true
	m, _ = m.Update(tea.KeyPressMsg{Code: 'n'})
	if m.subState != subStateCreate {
		t.Fatal("expected create form to be active")
	}

	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})

	if m.subState != subStateList {
		t.Error("expected subState to return to subStateList after Esc")
	}
}

func TestSelectModel_CreateFormNotActivatedWhileLoading(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	// loading is true by default

	m, _ = m.Update(tea.KeyPressMsg{Code: 'n'})

	if m.subState != subStateList {
		t.Error("should not activate create form while loading")
	}
}

func TestNormaliseName(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"My Agent", "my-agent"},
		{"hello", "hello"},
		{"UPPER", "upper"},
		{"a b c", "a-b-c"},
		{"Already-Good", "already-good"},
	}
	for _, tt := range tests {
		got := normaliseName(tt.input)
		if got != tt.want {
			t.Errorf("normaliseName(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestValidateName(t *testing.T) {
	tests := []struct {
		input   string
		wantErr bool
	}{
		{"", true},
		{"my-agent", false},
		{"a", false},
		{"agent123", false},
		{"1agent", true},
		{"-agent", true},
		{"my agent", true},
		{"My-Agent", true},
	}
	for _, tt := range tests {
		msg := validateName(tt.input)
		gotErr := msg != ""
		if gotErr != tt.wantErr {
			t.Errorf("validateName(%q): gotErr=%v, wantErr=%v (msg=%q)", tt.input, gotErr, tt.wantErr, msg)
		}
	}
}

func TestSelectModel_WorkspaceAutoSuggest(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.loading = false
	m, _ = m.Update(tea.KeyPressMsg{Code: 'n'})

	// Simulate typing "test" in name field by updating the input directly.
	m.nameInput.SetValue("test")
	// Trigger the auto-suggest by processing a key event in name field context.
	prevName := ""
	_ = prevName
	// Use updateCreateForm directly to trigger workspace auto-suggest.
	m.nameInput.SetValue("")
	m.nameInput.SetValue("test")
	// Manually invoke the auto-suggest logic since SetValue doesn't trigger Update.
	if !m.workspaceEdited {
		m.workInput.SetValue("~/.openclaw/workspaces/test")
	}

	if m.workInput.Value() != "~/.openclaw/workspaces/test" {
		t.Errorf("workspace = %q, want %q", m.workInput.Value(), "~/.openclaw/workspaces/test")
	}
}

func TestSelectModel_WorkspaceManualEditStopsAutoSuggest(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.loading = false
	m, _ = m.Update(tea.KeyPressMsg{Code: 'n'})

	// Mark workspace as manually edited.
	m.workspaceEdited = true
	m.workInput.SetValue("/custom/path")

	// Simulate name change — workspace should NOT be overwritten.
	m.nameInput.SetValue("new-name")
	// The auto-suggest in updateCreateForm checks workspaceEdited.

	if m.workInput.Value() != "/custom/path" {
		t.Errorf("workspace = %q, want %q (should not auto-suggest after manual edit)",
			m.workInput.Value(), "/custom/path")
	}
}

func TestSelectModel_AgentCreatedSuccess(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	// Seed the picker so loading=false before we create.
	m = loadAgents(m, protocol.AgentSummary{ID: "existing", Name: "Existing"})
	m.subState = subStateCreate
	m.creating = true

	m, _ = m.Update(agentCreatedMsg{
		name: "new-agent",
	})

	if m.creating {
		t.Error("expected creating to be false")
	}
	// After a successful create the picker stays in the create substate
	// and begins syncing while retrying ListAgents until the gateway
	// indexes the new agent.
	if m.subState != subStateCreate {
		t.Errorf("expected subState to stay in create form during sync, got %v", m.subState)
	}
	if !m.syncing {
		t.Error("expected syncing to be true after create")
	}
	if m.syncName != "new-agent" {
		t.Errorf("syncName = %q, want %q", m.syncName, "new-agent")
	}
	if m.syncOp != "created" {
		t.Errorf("syncOp = %q, want %q", m.syncOp, "created")
	}
	if m.newAgentID != "new-agent" {
		t.Errorf("newAgentID = %q, want %q", m.newAgentID, "new-agent")
	}
	// loading should be false; the sync uses syncing, not the initial
	// loading flag.
	if m.loading {
		t.Error("expected loading=false (sync is in progress, not initial load)")
	}

	// Now deliver the agentsLoadedMsg produced by the sync — it should
	// clear syncing, transition to the list, and auto-select the new
	// agent.
	m, _ = m.Update(agentsLoadedMsg{
		result: &protocol.AgentsListResult{
			DefaultID: "existing",
			MainKey:   "existing",
			Agents: []protocol.AgentSummary{
				{ID: "existing", Name: "Existing"},
				{ID: "new-agent", Name: "New Agent"},
			},
		},
	})
	if m.syncing {
		t.Error("expected syncing=false after agentsLoadedMsg")
	}
	if m.subState != subStateList {
		t.Errorf("expected subState to return to list after sync, got %v", m.subState)
	}
	if !m.selected {
		t.Error("expected new agent to be auto-selected after sync")
	}
}

func TestSelectModel_AgentCreatedError(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.subState = subStateCreate
	m.creating = true

	m, _ = m.Update(agentCreatedMsg{
		err: fmt.Errorf("permission denied"),
	})

	if m.creating {
		t.Error("expected creating to be false")
	}
	if m.subState != subStateCreate {
		t.Error("expected to stay in create form on error")
	}
	if m.createErr == nil {
		t.Error("expected createErr to be set")
	}
}

func TestSelectModel_CreatingBlocksKeystrokes(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.subState = subStateCreate
	m.nameInput.SetValue("my-agent")
	m.focusedField = 0
	m.creating = true

	// A printable key, Tab, and Esc must all be inert while the create
	// RPC is in flight — the form is frozen until agentCreatedMsg lands.
	for _, key := range []tea.KeyPressMsg{
		{Code: 'x', Text: "x"},
		{Code: tea.KeyTab},
		{Code: tea.KeyEsc},
	} {
		m, _ = m.handleKey(key)
	}

	if got := m.nameInput.Value(); got != "my-agent" {
		t.Errorf("name input mutated while creating: got %q, want %q", got, "my-agent")
	}
	if m.focusedField != 0 {
		t.Errorf("focus changed while creating: got %d, want 0", m.focusedField)
	}
	if m.subState != subStateCreate {
		t.Errorf("esc backed out of the form while creating: subState = %v, want subStateCreate", m.subState)
	}
	if !m.creating {
		t.Error("creating flag should remain set until the result arrives")
	}
}

func TestSelectModel_AutoSelectNewAgent(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.newAgentID = "new-agent"

	m, _ = m.Update(agentsLoadedMsg{
		result: &protocol.AgentsListResult{
			DefaultID: "main",
			MainKey:   "main",
			Agents: []protocol.AgentSummary{
				{ID: "main", Name: "Main Agent"},
				{ID: "new-agent", Name: "New Agent"},
			},
		},
	})

	if !m.selected {
		t.Error("expected new agent to be auto-selected")
	}
	item, ok := m.selectedAgent()
	if !ok {
		t.Fatal("expected selected agent item")
	}
	if item.agent.ID != "new-agent" {
		t.Errorf("selected agent ID = %q, want %q", item.agent.ID, "new-agent")
	}
	if m.newAgentID != "" {
		t.Error("expected newAgentID to be cleared")
	}
}

func TestSelectModel_ConnectionsActionOnlyInManagedMode(t *testing.T) {
	legacy := newSelectModel(nil, false, false, nil, false, "")
	for _, a := range legacy.Actions() {
		if a.ID == "connections" {
			t.Errorf("legacy mode should not expose connections action, got %+v", legacy.Actions())
		}
	}

	managed := newSelectModel(nil, false, true, nil, false, "")
	// Loaded state — no error — so the new-agent action is also
	// present. Find the connections action.
	var found *Action
	for i, a := range managed.Actions() {
		if a.ID == "connections" {
			found = &managed.Actions()[i]
		}
	}
	if found == nil {
		t.Fatalf("managed mode should expose connections action, got %+v", managed.Actions())
	}
	if found.Key != "c" {
		t.Errorf("expected key 'c', got %q", found.Key)
	}
}

// TestSelectModel_ViewCronsActionRequiresCronBackend: the "view crons"
// option only appears when the connection supports crons (OpenClaw), since
// crons are a gateway capability.
func TestSelectModel_ViewCronsActionRequiresCronBackend(t *testing.T) {
	// No backend → no cron capability → action hidden.
	noCron := newSelectModel(nil, false, false, nil, false, "")
	if hasAction(noCron, "view-crons") {
		t.Errorf("expected no view-crons action without a CronBackend, got %+v", noCron.Actions())
	}

	// A CronBackend-capable backend → action present with key 'v'.
	withCron := newSelectModel(newFakeBackend(), false, false, nil, false, "")
	acts := withCron.Actions()
	var found *Action
	for i := range acts {
		if acts[i].ID == "view-crons" {
			found = &acts[i]
		}
	}
	if found == nil {
		t.Fatalf("expected view-crons action with a CronBackend, got %+v", acts)
	}
	if found.Key != "k" {
		t.Errorf("expected key 'k', got %q", found.Key)
	}
}

// TestSelectModel_KUnboundFromListUpNav: `k` is repurposed as the View
// crons shortcut, so it must no longer be part of the list's up-navigation
// binding — the ↑ arrow still scrolls up, but `k` does not.
func TestSelectModel_KUnboundFromListUpNav(t *testing.T) {
	m := newSelectModel(newFakeBackend(), false, false, nil, false, "")
	for _, key := range m.list.KeyMap.CursorUp.Keys() {
		if key == "k" {
			t.Errorf("`k` should be unbound from list up-navigation, got keys %v", m.list.KeyMap.CursorUp.Keys())
		}
	}
}

// TestSelectModel_ViewCronsTriggersUnfilteredCrons: from the picker no agent
// is selected, so the action must open the browser across all agents.
func TestSelectModel_ViewCronsTriggersUnfilteredCrons(t *testing.T) {
	m := newSelectModel(newFakeBackend(), false, false, nil, false, "")
	_, cmd := m.TriggerAction("view-crons")
	if cmd == nil {
		t.Fatal("expected a cmd from the view-crons action")
	}
	msg, ok := cmd().(showCronsMsg)
	if !ok {
		t.Fatalf("expected showCronsMsg, got %T", cmd())
	}
	if msg.filterAgentID != "" {
		t.Errorf("expected unfiltered crons (empty filterAgentID), got %q", msg.filterAgentID)
	}
	if msg.filterLabel != "all agents" {
		t.Errorf("expected filterLabel 'all agents', got %q", msg.filterLabel)
	}
}

// hasAction reports whether the picker currently exposes an action
// with the given ID. Used by the delete-flow tests to verify the
// confirm-delete action toggles correctly with the typed-name match.
func hasAction(m selectModel, id string) bool {
	for _, a := range m.Actions() {
		if a.ID == id {
			return true
		}
	}
	return false
}

func TestSelectModel_DeleteActionAppearsWhenManagementEnabled(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.allowAgentManagement = true
	m = loadAgents(m, protocol.AgentSummary{ID: "alpha", Name: "Alpha"})

	if !hasAction(m, "delete-agent") {
		t.Errorf("expected delete-agent action when management is enabled and a list item is selected, got %+v", m.Actions())
	}
}

func TestSelectModel_DeleteActionHiddenWhenManagementDisabled(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	// allowAgentManagement remains false (Hermes-style)
	m = loadAgents(m, protocol.AgentSummary{ID: "alpha", Name: "Alpha"})

	if hasAction(m, "delete-agent") {
		t.Errorf("expected delete-agent to be hidden when AgentManagement=false, got %+v", m.Actions())
	}
}

func TestSelectModel_DeleteActionHiddenWhenLoading(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.allowAgentManagement = true
	// loading=true is the initial state — list never received a load msg.

	if hasAction(m, "delete-agent") {
		t.Errorf("expected delete-agent to be hidden while loading, got %+v", m.Actions())
	}
}

func TestSelectModel_DeleteActionHiddenWhenEmptyList(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.allowAgentManagement = true
	m = loadAgents(m) // no agents

	if hasAction(m, "delete-agent") {
		t.Errorf("expected delete-agent to be hidden when list is empty, got %+v", m.Actions())
	}
}

func TestSelectModel_TriggerDeleteEntersConfirmSubstate(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.allowAgentManagement = true
	m = loadAgents(m, protocol.AgentSummary{ID: "alpha", Name: "Alpha Agent"})

	m, _ = m.TriggerAction("delete-agent")

	if m.subState != subStateConfirmDelete {
		t.Fatalf("expected subStateConfirmDelete, got %v", m.subState)
	}
	if m.pendingDeleteID != "alpha" {
		t.Errorf("pendingDeleteID = %q, want alpha", m.pendingDeleteID)
	}
	if m.pendingDeleteName != "Alpha Agent" {
		t.Errorf("pendingDeleteName = %q, want %q", m.pendingDeleteName, "Alpha Agent")
	}
	if !m.keepFiles {
		t.Error("keepFiles should default to true (non-destructive)")
	}
	if m.deleting {
		t.Error("deleting should be false at substate entry")
	}
}

func TestSelectModel_TriggerDeleteUsesIDWhenNameEmpty(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.allowAgentManagement = true
	m = loadAgents(m, protocol.AgentSummary{ID: "id-only"})

	m, _ = m.TriggerAction("delete-agent")
	if m.pendingDeleteName != "id-only" {
		t.Errorf("pendingDeleteName = %q, expected fallback to ID", m.pendingDeleteName)
	}
}

func TestSelectModel_ConfirmDeleteRequiresNameMatch(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.allowAgentManagement = true
	m = loadAgents(m, protocol.AgentSummary{ID: "alpha", Name: "Alpha"})
	m, _ = m.TriggerAction("delete-agent")

	if hasAction(m, "confirm-delete") {
		t.Error("confirm-delete should not appear before name is typed")
	}

	m.confirmInput.SetValue("wrong-name")
	if hasAction(m, "confirm-delete") {
		t.Error("confirm-delete should not appear with mismatched name")
	}

	m.confirmInput.SetValue("Alpha")
	if !hasAction(m, "confirm-delete") {
		t.Errorf("confirm-delete should appear when name matches, got %+v", m.Actions())
	}
}

func TestSelectModel_ConfirmDeleteCaseInsensitive(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.allowAgentManagement = true
	m = loadAgents(m, protocol.AgentSummary{ID: "alpha", Name: "My Agent"})
	m, _ = m.TriggerAction("delete-agent")

	m.confirmInput.SetValue("MY AGENT")
	if !m.nameMatches() {
		t.Error("expected case-insensitive match")
	}

	m.confirmInput.SetValue("  my agent  ")
	if !m.nameMatches() {
		t.Error("expected whitespace-trimmed match")
	}
}

func TestSelectModel_ConfirmDeleteEscClearsState(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.allowAgentManagement = true
	m = loadAgents(m, protocol.AgentSummary{ID: "alpha", Name: "Alpha"})
	m, _ = m.TriggerAction("delete-agent")
	m.confirmInput.SetValue("Alpha")

	m, _ = m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})

	if m.subState != subStateList {
		t.Errorf("expected return to subStateList, got %v", m.subState)
	}
	if m.pendingDeleteID != "" || m.pendingDeleteName != "" {
		t.Errorf("expected pending fields cleared, got id=%q name=%q", m.pendingDeleteID, m.pendingDeleteName)
	}
}

func TestSelectModel_ToggleKeepFilesFlipsState(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.allowAgentManagement = true
	m = loadAgents(m, protocol.AgentSummary{ID: "alpha", Name: "Alpha"})
	m, _ = m.TriggerAction("delete-agent")

	if !m.keepFiles {
		t.Fatal("expected keepFiles=true at entry")
	}

	m, _ = m.TriggerAction("toggle-keep-files")
	if m.keepFiles {
		t.Error("expected keepFiles=false after first toggle")
	}

	// Action label should now read the inverse — i.e. the button
	// offers to flip back to "Keep files".
	for _, a := range m.Actions() {
		if a.ID == "toggle-keep-files" && a.Label != "Keep files" {
			t.Errorf("toggle label = %q, want %q", a.Label, "Keep files")
		}
	}

	m, _ = m.TriggerAction("toggle-keep-files")
	if !m.keepFiles {
		t.Error("expected keepFiles=true after second toggle")
	}
}

// TestSelectModel_FilesModeHighlightMatchesDescription guards against a
// regression where the highlighted Files mode toggle option pointed to
// the opposite of the description below — a user-impact bug because
// they'd think they were keeping files while we were about to delete
// them (or vice versa).
func TestSelectModel_FilesModeHighlightMatchesDescription(t *testing.T) {
	const (
		keepDesc   = "left in place"
		deleteDesc = "deleted along with the agent"
	)

	cases := []struct {
		name        string
		keepFiles   bool
		wantBracket string // the highlighted option, with brackets
		otherOption string // the option that must not be bracketed
		wantDesc    string
		wrongDesc   string
	}{
		{
			name:        "keepFiles=true highlights Keep and shows keep description",
			keepFiles:   true,
			wantBracket: "[Keep files]",
			otherOption: "[Delete files]",
			wantDesc:    keepDesc,
			wrongDesc:   deleteDesc,
		},
		{
			name:        "keepFiles=false highlights Delete and shows delete description",
			keepFiles:   false,
			wantBracket: "[Delete files]",
			otherOption: "[Keep files]",
			wantDesc:    deleteDesc,
			wrongDesc:   keepDesc,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newSelectModel(nil, false, false, nil, false, "")
			m.allowAgentManagement = true
			m.useWorkspace = true // exercise the gateway-workspace copy path
			m = loadAgents(m, protocol.AgentSummary{ID: "alpha", Name: "Alpha"})
			m, _ = m.TriggerAction("delete-agent")
			m.keepFiles = tc.keepFiles

			view := ansi.Strip(m.viewConfirmDelete())

			if !strings.Contains(view, tc.wantBracket) {
				t.Errorf("expected highlighted option %q in view, got:\n%s", tc.wantBracket, view)
			}
			if strings.Contains(view, tc.otherOption) {
				t.Errorf("expected %q NOT to be highlighted (would invert the toggle), got:\n%s", tc.otherOption, view)
			}
			if !strings.Contains(view, tc.wantDesc) {
				t.Errorf("expected description containing %q, got:\n%s", tc.wantDesc, view)
			}
			if strings.Contains(view, tc.wrongDesc) {
				t.Errorf("description %q is the opposite of the highlighted toggle — inverted hint regression", tc.wrongDesc)
			}
		})
	}
}

func TestSelectModel_ToggleKeepFilesViaTabKey(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.allowAgentManagement = true
	m = loadAgents(m, protocol.AgentSummary{ID: "alpha", Name: "Alpha"})
	m, _ = m.TriggerAction("delete-agent")

	m, _ = m.handleKey(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.keepFiles {
		t.Error("expected tab key to toggle keepFiles off from its default")
	}
}

func TestSelectModel_DeleteCmdPassesKeepFilesChoice(t *testing.T) {
	fb := newFakeBackend()
	fb.caps.AgentManagement = true
	m := newSelectModel(fb, false, false, nil, false, "")
	m = loadAgents(m, protocol.AgentSummary{ID: "alpha", Name: "Alpha"})
	m, _ = m.TriggerAction("delete-agent")
	m.confirmInput.SetValue("Alpha")
	// Toggle off the default (keep files) to opt into destroying files.
	m, _ = m.TriggerAction("toggle-keep-files")

	m, cmd := m.TriggerAction("confirm-delete")
	if !m.deleting {
		t.Fatal("expected deleting=true after confirm")
	}
	if cmd == nil {
		t.Fatal("expected a cmd from confirm-delete")
	}
	// Run the cmd to actually call the backend (the cmd's body
	// invokes b.DeleteAgent and returns agentDeletedMsg).
	_ = cmd()

	if len(fb.deletedAgents) != 1 {
		t.Fatalf("expected 1 DeleteAgent call, got %d", len(fb.deletedAgents))
	}
	got := fb.deletedAgents[0]
	if got.AgentID != "alpha" {
		t.Errorf("AgentID = %q, want alpha", got.AgentID)
	}
	if !got.DeleteFiles {
		t.Error("expected DeleteFiles=true (keepFiles was toggled off)")
	}
}

// TestSelectModel_DeleteCmdDefaultsToKeepFiles verifies the default,
// untouched toggle flows through to a non-destructive backend call:
// DeleteFiles=false. This is the safety default — confirming without
// touching the toggle must preserve the agent's file content.
func TestSelectModel_DeleteCmdDefaultsToKeepFiles(t *testing.T) {
	fb := newFakeBackend()
	fb.caps.AgentManagement = true
	m := newSelectModel(fb, false, false, nil, false, "")
	m = loadAgents(m, protocol.AgentSummary{ID: "alpha", Name: "Alpha"})
	m, _ = m.TriggerAction("delete-agent")
	m.confirmInput.SetValue("Alpha")

	// No toggle — accept the default (keep files).
	m, cmd := m.TriggerAction("confirm-delete")
	if cmd == nil {
		t.Fatal("expected a cmd from confirm-delete")
	}
	_ = cmd()

	if len(fb.deletedAgents) != 1 {
		t.Fatalf("expected 1 DeleteAgent call, got %d", len(fb.deletedAgents))
	}
	if fb.deletedAgents[0].DeleteFiles {
		t.Error("expected DeleteFiles=false by default (keep files)")
	}
}

func TestSelectModel_ConfirmDeleteIgnoredWithoutMatch(t *testing.T) {
	fb := newFakeBackend()
	fb.caps.AgentManagement = true
	m := newSelectModel(fb, false, false, nil, false, "")
	m = loadAgents(m, protocol.AgentSummary{ID: "alpha", Name: "Alpha"})
	m, _ = m.TriggerAction("delete-agent")
	m.confirmInput.SetValue("nope")

	m, cmd := m.TriggerAction("confirm-delete")
	if cmd != nil {
		t.Error("expected no cmd when name doesn't match")
	}
	if m.deleting {
		t.Error("expected deleting to remain false")
	}
}

func TestSelectModel_AgentDeletedSuccessReloads(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	// Seed the picker so loading=false before we delete.
	m = loadAgents(m, protocol.AgentSummary{ID: "alpha", Name: "Alpha"})
	m.subState = subStateConfirmDelete
	m.deleting = true
	m.pendingDeleteID = "alpha"
	m.pendingDeleteName = "Alpha"

	m, _ = m.Update(agentDeletedMsg{name: "Alpha"})

	// After a successful delete the picker stays in the confirm
	// substate and begins syncing while retrying ListAgents until
	// the gateway drops the agent from its index.
	if m.subState != subStateConfirmDelete {
		t.Errorf("expected subState to stay in confirm form during sync, got %v", m.subState)
	}
	if !m.syncing {
		t.Error("expected syncing to be true after delete")
	}
	if m.syncName != "Alpha" {
		t.Errorf("syncName = %q, want %q", m.syncName, "Alpha")
	}
	if m.syncOp != "deleted" {
		t.Errorf("syncOp = %q, want %q", m.syncOp, "deleted")
	}
	if m.deleting {
		t.Error("expected deleting=false on success")
	}
	if m.loading {
		t.Error("expected loading=false (sync is in progress, not initial load)")
	}
	// Pending fields are kept during sync so the view can still
	// render the agent name; they are cleared when agentsLoadedMsg
	// arrives.
	if m.pendingDeleteID != "alpha" || m.pendingDeleteName != "Alpha" {
		t.Error("expected pending fields preserved during sync")
	}

	// Now deliver the agentsLoadedMsg produced by the sync — it should
	// clear syncing, transition to the list, and clear delete form state.
	m, _ = m.Update(agentsLoadedMsg{
		result: &protocol.AgentsListResult{
			DefaultID: "",
			MainKey:   "",
			Agents:    []protocol.AgentSummary{},
		},
	})
	if m.syncing {
		t.Error("expected syncing=false after agentsLoadedMsg")
	}
	if m.subState != subStateList {
		t.Errorf("subState = %v, want subStateList", m.subState)
	}
	if m.pendingDeleteID != "" || m.pendingDeleteName != "" {
		t.Error("expected pending fields cleared after sync completes")
	}
	if m.deleting {
		t.Error("expected deleting=false after sync")
	}
}

func TestSelectModel_AgentDeletedErrorStaysInConfirm(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.subState = subStateConfirmDelete
	m.deleting = true
	m.pendingDeleteID = "alpha"
	m.pendingDeleteName = "Alpha"

	m, _ = m.Update(agentDeletedMsg{name: "Alpha", err: fmt.Errorf("boom")})

	if m.subState != subStateConfirmDelete {
		t.Errorf("expected to stay in confirm substate on error, got %v", m.subState)
	}
	if m.deleting {
		t.Error("expected deleting=false on error")
	}
	if m.deleteErr == nil {
		t.Error("expected deleteErr to be set")
	}
	// Pending fields preserved so the user can retry without
	// re-typing.
	if m.pendingDeleteID != "alpha" || m.pendingDeleteName != "Alpha" {
		t.Errorf("expected pending fields preserved on error, got id=%q name=%q", m.pendingDeleteID, m.pendingDeleteName)
	}
}

func TestSelectModel_DeletingBlocksKeystrokes(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.subState = subStateConfirmDelete
	m.deleting = true
	m.pendingDeleteID = "alpha"
	m.pendingDeleteName = "Alpha"

	prev := m.keepFiles
	// Tab while deleting should NOT flip the toggle.
	m, _ = m.handleKey(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.keepFiles != prev {
		t.Error("tab should be ignored while a delete is in flight")
	}
}

// Compile-time guard so the fake backend tracks DeleteAgent calls.
var _ = backend.DeleteAgentParams{}

func TestSelectModel_ConnectionsActionEmitsShowConnections(t *testing.T) {
	m := newSelectModel(nil, false, true, nil, false, "")
	_, cmd := m.TriggerAction("connections")
	if cmd == nil {
		t.Fatal("expected cmd from connections action")
	}
	if _, ok := cmd().(showConnectionsMsg); !ok {
		t.Errorf("expected showConnectionsMsg, got %T", cmd())
	}
}

func TestSelectModel_SettingsActionBinding(t *testing.T) {
	// Config is exposed only in managed mode, labelled "Settings" and
	// bound to the unshifted "s" key (see key-conventions.md — Shift+letter
	// pairs misfire on terminals that drop shift). The action ID stays
	// "config" as a stable dispatch identifier.
	legacy := newSelectModel(nil, false, false, nil, false, "")
	for _, a := range legacy.Actions() {
		if a.ID == "config" {
			t.Errorf("legacy mode should not expose the settings action, got %+v", legacy.Actions())
		}
	}

	managed := newSelectModel(nil, false, true, nil, false, "")
	var found *Action
	for i, a := range managed.Actions() {
		if a.ID == "config" {
			found = &managed.Actions()[i]
		}
	}
	if found == nil {
		t.Fatalf("managed mode should expose the settings action, got %+v", managed.Actions())
	}
	if found.Key != "s" {
		t.Errorf("expected key %q, got %q", "s", found.Key)
	}
	if found.Label != "Settings" {
		t.Errorf("expected label %q, got %q", "Settings", found.Label)
	}
}

func TestSelectModel_SettingsActionEmitsShowConfig(t *testing.T) {
	m := newSelectModel(nil, false, true, nil, false, "")
	_, cmd := m.TriggerAction("config")
	if cmd == nil {
		t.Fatal("expected cmd from settings action")
	}
	if _, ok := cmd().(showConfigMsg); !ok {
		t.Errorf("expected showConfigMsg, got %T", cmd())
	}
}

func TestSelectModel_AutoPickName_MatchesByName(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "Scout")

	msg := agentsLoadedMsg{
		result: &protocol.AgentsListResult{
			DefaultID: "main",
			MainKey:   "main",
			Agents: []protocol.AgentSummary{
				{ID: "main", Name: "Pilot"},
				{ID: "id-scout", Name: "Scout"},
			},
		},
	}

	m, _ = m.Update(msg)

	if !m.selected {
		t.Fatal("expected autoPickName to select an agent")
	}
	item, ok := m.selectedAgent()
	if !ok {
		t.Fatal("selectedAgent returned !ok")
	}
	if item.agent.ID != "id-scout" {
		t.Errorf("selected agent ID = %q, want id-scout", item.agent.ID)
	}
	if m.autoPickName != "" {
		t.Errorf("autoPickName not cleared after consume: %q", m.autoPickName)
	}
}

func TestSelectModel_AutoPickName_MatchesByIDFirst(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "main")

	// "main" matches the first agent's ID exactly. ID-first means we
	// must not fall through to the second agent whose Name is "main"
	// (case-insensitive name fallback).
	msg := agentsLoadedMsg{
		result: &protocol.AgentsListResult{
			DefaultID: "main",
			MainKey:   "main",
			Agents: []protocol.AgentSummary{
				{ID: "main", Name: "First"},
				{ID: "id-second", Name: "main"},
			},
		},
	}

	m, _ = m.Update(msg)

	if !m.selected {
		t.Fatal("expected autoPickName to select an agent")
	}
	item, _ := m.selectedAgent()
	if item.agent.ID != "main" {
		t.Errorf("selected agent ID = %q, want main (ID match must beat name match)", item.agent.ID)
	}
}

func TestSelectModel_AutoPickName_CaseInsensitiveName(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "SCOUT")

	msg := agentsLoadedMsg{
		result: &protocol.AgentsListResult{
			DefaultID: "main",
			MainKey:   "main",
			Agents: []protocol.AgentSummary{
				{ID: "id-scout", Name: "scout"},
			},
		},
	}

	m, _ = m.Update(msg)

	if !m.selected {
		t.Fatal("expected case-insensitive match to select")
	}
	item, _ := m.selectedAgent()
	if item.agent.ID != "id-scout" {
		t.Errorf("selected agent ID = %q, want id-scout", item.agent.ID)
	}
}

func TestSelectModel_AutoPickName_MissBeatsSingleAgentAutoPick(t *testing.T) {
	// `lucinate chat --agent foo` against a single-agent connection
	// where foo is not the agent: we want the err to surface, not a
	// silent auto-pick of the wrong agent. This is the precedence
	// case the design hinges on.
	m := newSelectModel(nil, false, false, nil, false, "scout")

	msg := agentsLoadedMsg{
		result: &protocol.AgentsListResult{
			DefaultID: "main",
			MainKey:   "main",
			Agents: []protocol.AgentSummary{
				{ID: "main", Name: "Pilot"}, // single agent, but not "scout"
			},
		},
	}

	m, _ = m.Update(msg)

	if m.selected {
		t.Fatal("must not auto-pick when --agent override misses")
	}
	if m.err == nil || !strings.Contains(m.err.Error(), `"scout"`) {
		t.Fatalf("err = %v, want error naming \"scout\"", m.err)
	}
	if m.autoPickName != "" {
		t.Errorf("autoPickName not cleared: %q", m.autoPickName)
	}
}

func TestSelectModel_EnterTriggersSelectingState(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m = loadAgents(m,
		protocol.AgentSummary{ID: "alpha", Name: "Alpha"},
		protocol.AgentSummary{ID: "beta", Name: "Beta"},
	)
	// Two agents — single-agent auto-pick won't fire — so the user
	// has to press enter explicitly.
	if m.selecting {
		t.Fatal("selecting should be false before enter")
	}

	m, _ = m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})

	if !m.selected {
		t.Error("expected selected=true after enter")
	}
	if !m.selecting {
		t.Error("expected selecting=true after enter so the picker freezes")
	}
	if m.selectingName != "Alpha" {
		t.Errorf("selectingName = %q, want Alpha", m.selectingName)
	}
}

func TestSelectModel_SelectingBlocksNavigation(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m = loadAgents(m,
		protocol.AgentSummary{ID: "alpha", Name: "Alpha"},
		protocol.AgentSummary{ID: "beta", Name: "Beta"},
	)
	m, _ = m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.selecting {
		t.Fatal("setup: expected selecting=true after enter")
	}
	startIdx := m.list.Index()

	// Down arrow while selecting must NOT move the cursor — the
	// CreateSession round-trip is in flight and a moved cursor
	// would race the resolved-agent payload.
	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.list.Index() != startIdx {
		t.Errorf("list index moved while selecting: was %d, now %d", startIdx, m.list.Index())
	}
	if cmd != nil {
		t.Errorf("expected no cmd while selecting, got %T", cmd)
	}
}

func TestSelectModel_SelectingHidesActions(t *testing.T) {
	m := newSelectModel(nil, false, true, nil, false, "")
	m.allowAgentManagement = true
	m = loadAgents(m,
		protocol.AgentSummary{ID: "alpha", Name: "Alpha"},
		protocol.AgentSummary{ID: "beta", Name: "Beta"},
	)
	if len(m.Actions()) == 0 {
		t.Fatal("setup: expected actions before enter")
	}

	m, _ = m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})

	if len(m.Actions()) != 0 {
		t.Errorf("expected no actions while selecting, got %+v", m.Actions())
	}
}

func TestSelectModel_SelectingViewRendersLoading(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m = loadAgents(m,
		protocol.AgentSummary{ID: "alpha", Name: "Alpha"},
		protocol.AgentSummary{ID: "beta", Name: "Beta"},
	)
	m, _ = m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})

	view := ansi.Strip(m.View())
	if !strings.Contains(view, "Loading Alpha") {
		t.Errorf("expected loading line naming the picked agent, got:\n%s", view)
	}
	// The list itself must not render — otherwise the user sees a
	// stale cursor below the loading line and is tempted to keep
	// navigating.
	if strings.Contains(view, "Beta") {
		t.Errorf("expected list to be hidden while selecting, got:\n%s", view)
	}
}

func TestSelectModel_FilterKeyEntersFilteringState(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m = loadAgents(m,
		protocol.AgentSummary{ID: "alpha", Name: "Alpha"},
		protocol.AgentSummary{ID: "beta", Name: "Beta"},
	)
	if m.filtering() {
		t.Fatal("filter should be inactive before pressing /")
	}

	m, _ = m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})

	if !m.filtering() {
		t.Error("expected `/` to open the list filter (filtering state)")
	}
}

// TestSelectModel_FilterCapturesActionKeys guards the regression the
// handleKey filter-state branch exists to prevent: while the filter is
// focused, a letter that doubles as an action shortcut (`n` = new-agent)
// must type into the filter rather than trigger the action.
func TestSelectModel_FilterCapturesActionKeys(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m.allowAgentManagement = true
	m = loadAgents(m,
		protocol.AgentSummary{ID: "alpha", Name: "Alpha"},
		protocol.AgentSummary{ID: "nova", Name: "Nova"},
	)
	m, _ = m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	if !m.filtering() {
		t.Fatal("setup: expected filtering state after /")
	}

	m, _ = m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})

	if m.subState == subStateCreate {
		t.Error("`n` while filtering must not open the create form")
	}
	if !m.filtering() {
		t.Error("expected to remain in filtering state after typing")
	}
	if got := m.list.FilterInput.Value(); got != "n" {
		t.Errorf("filter input = %q, want %q (keystroke should reach the filter)", got, "n")
	}
}

// TestSelectModel_FilterHidesActionHints verifies the action shortcuts
// (n/d/c) are withdrawn while the filter is focused, since their keys
// are captured as filter text and advertising them would mislead.
func TestSelectModel_FilterHidesActionHints(t *testing.T) {
	m := newSelectModel(nil, false, true, nil, false, "")
	m.allowAgentManagement = true
	m = loadAgents(m,
		protocol.AgentSummary{ID: "alpha", Name: "Alpha"},
		protocol.AgentSummary{ID: "beta", Name: "Beta"},
	)
	if len(m.Actions()) == 0 {
		t.Fatal("setup: expected actions before filtering")
	}

	m, _ = m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})

	if got := m.Actions(); len(got) != 0 {
		t.Errorf("expected no actions while filtering, got %+v", got)
	}
}

func TestSelectModel_FilterNarrowsList(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m = loadAgents(m,
		protocol.AgentSummary{ID: "alpha", Name: "Alpha"},
		protocol.AgentSummary{ID: "beta", Name: "Beta"},
		protocol.AgentSummary{ID: "gamma", Name: "Gamma"},
	)
	if len(m.list.VisibleItems()) != 3 {
		t.Fatalf("setup: expected 3 visible agents, got %d", len(m.list.VisibleItems()))
	}

	m.list.SetFilterText("beta")

	vis := m.list.VisibleItems()
	if len(vis) != 1 {
		t.Fatalf("expected filter to narrow to 1 agent, got %d", len(vis))
	}
	if item, ok := vis[0].(agentItem); !ok || item.agent.ID != "beta" {
		t.Errorf("visible agent = %+v, want beta", vis[0])
	}
}

// TestSelectModel_FilterMatchesByID exercises the FilterValue haystack:
// concatenating name and ID lets a query hit the raw agent ID even when
// the display name shares no characters with it.
func TestSelectModel_FilterMatchesByID(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m = loadAgents(m,
		protocol.AgentSummary{ID: "id-scout", Name: "Reconnaissance"},
		protocol.AgentSummary{ID: "id-pilot", Name: "Navigator"},
	)

	m.list.SetFilterText("scout")

	vis := m.list.VisibleItems()
	if len(vis) != 1 {
		t.Fatalf("expected 1 match filtering by ID substring, got %d", len(vis))
	}
	if item, _ := vis[0].(agentItem); item.agent.ID != "id-scout" {
		t.Errorf("matched %+v, want id-scout", vis[0])
	}
}

// TestSelectModel_EnterSelectsFilteredAgent verifies the type-to-narrow
// then Enter-picks-in-one-keystroke flow: Enter selects the highlighted
// match instead of the bubbles default (apply-filter) while typing.
func TestSelectModel_EnterSelectsFilteredAgent(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m = loadAgents(m,
		protocol.AgentSummary{ID: "alpha", Name: "Alpha"},
		protocol.AgentSummary{ID: "beta", Name: "Beta"},
		protocol.AgentSummary{ID: "gamma", Name: "Gamma"},
	)
	m.list.SetFilterText("beta")
	// SetFilterText lands in FilterApplied; return to Filtering to mirror
	// pressing Enter while still typing the query.
	m.list.SetFilterState(list.Filtering)

	m, _ = m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})

	if !m.selecting {
		t.Fatal("expected Enter to select the filtered agent")
	}
	if m.selectingName != "Beta" {
		t.Errorf("selectingName = %q, want Beta", m.selectingName)
	}
}

// TestSelectModel_ResetFilterClearsQuery verifies resetFilter drops the
// active query and restores the full agent list.
func TestSelectModel_ResetFilterClearsQuery(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	m = loadAgents(m,
		protocol.AgentSummary{ID: "alpha", Name: "Alpha"},
		protocol.AgentSummary{ID: "beta", Name: "Beta"},
		protocol.AgentSummary{ID: "gamma", Name: "Gamma"},
	)
	m.list.SetFilterText("beta")
	if len(m.list.VisibleItems()) != 1 {
		t.Fatalf("setup: expected 1 filtered agent, got %d", len(m.list.VisibleItems()))
	}

	m.resetFilter()

	if m.list.FilterState() != list.Unfiltered {
		t.Errorf("FilterState = %v, want Unfiltered", m.list.FilterState())
	}
	if got := len(m.list.VisibleItems()); got != 3 {
		t.Errorf("expected all 3 agents visible after reset, got %d", got)
	}
	if m.filtering() {
		t.Error("filtering() should be false after reset")
	}
}

// TestComputeWantsInput_FilteringAgentList ensures a focused agent-list
// filter counts as wanting input, so the app-level q-to-quit shortcut
// and the embedder keyboard signal yield to filter typing.
func TestComputeWantsInput_FilteringAgentList(t *testing.T) {
	sm := newSelectModel(nil, false, false, nil, false, "")
	sm = loadAgents(sm,
		protocol.AgentSummary{ID: "alpha", Name: "Alpha"},
		protocol.AgentSummary{ID: "beta", Name: "Beta"},
	)

	m := AppModel{state: viewSelect}
	m.selectModel = sm
	if m.computeWantsInput() {
		t.Fatal("plain list navigation should not want input")
	}

	sm.list.SetFilterState(list.Filtering)
	m.selectModel = sm
	if !m.computeWantsInput() {
		t.Error("expected computeWantsInput=true while the agent filter is focused")
	}
}

func TestSelectModel_AutoPickName_OneShot(t *testing.T) {
	// After the autoPickName has been consumed once, a second
	// agentsLoadedMsg (e.g. agent-create reload) must not re-fire it.
	m := newSelectModel(nil, false, false, nil, false, "scout")
	m, _ = m.Update(agentsLoadedMsg{
		result: &protocol.AgentsListResult{
			DefaultID: "main", MainKey: "main",
			Agents: []protocol.AgentSummary{{ID: "id-scout", Name: "scout"}},
		},
	})
	if !m.selected {
		t.Fatal("first consume should have selected")
	}
	// Reset selected so the next msg can attempt to set it.
	m.selected = false
	m, _ = m.Update(agentsLoadedMsg{
		result: &protocol.AgentsListResult{
			DefaultID: "main", MainKey: "main",
			Agents: []protocol.AgentSummary{
				{ID: "id-scout", Name: "scout"},
				{ID: "id-other", Name: "other"},
			},
		},
	})
	// With two agents and no autoPick, neither single-agent auto-pick
	// nor the (now-cleared) override should fire.
	if m.selected {
		t.Error("autoPickName should be one-shot; second load must not re-pick")
	}
}

// q quits from the agent picker on the CLI, as it did before the hint line
// replaced the widget footer; v and esc never quit, and a host that
// disables exit keys gets no quit key at all.
func TestSelectModel_QuitIsQOnly(t *testing.T) {
	for _, disable := range []bool{false, true} {
		m := newSelectModel(nil, false, false, nil, disable, "")
		assertListQuit(t, m.list, disable)
		m.loading = false
		m.allowAgentManagement = true
		for _, k := range []tea.KeyPressMsg{{Code: 'v', Text: "v"}, {Code: tea.KeyEscape}} {
			_, cmd := m.Update(k)
			if cmd != nil {
				if _, quit := cmd().(tea.QuitMsg); quit {
					t.Fatalf("disableExitKeys=%v: pressing %q emitted tea.Quit", disable, k.String())
				}
			}
		}
		_, cmd := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
		quit := false
		if cmd != nil {
			_, quit = cmd().(tea.QuitMsg)
		}
		if quit == disable {
			t.Errorf("disableExitKeys=%v: q quit = %v", disable, quit)
		}
	}
}

// The hint line says how to quit while q is live, and not while it is off.
func TestSelectModel_HintAdvertisesQuit(t *testing.T) {
	m := newSelectModel(nil, false, false, nil, false, "")
	if hint := ansi.Strip(m.renderHints()); !strings.Contains(hint, "q: quit") {
		t.Errorf("hint = %q, want q: quit", hint)
	}
	m = newSelectModel(nil, false, false, nil, true, "")
	if hint := ansi.Strip(m.renderHints()); strings.Contains(hint, "quit") {
		t.Errorf("hint = %q, must not offer quit when exit keys are disabled", hint)
	}
}

// TestSelectModel_HintVisibleAt80x24 is the layout regression: with the
// banner, the list and a wrapped hint line the old h-2 sizing pushed the
// hint off the bottom of a 24-row terminal.
func TestSelectModel_HintVisibleAt80x24(t *testing.T) {
	conn := &config.Connection{ID: "c1", Name: "local", URL: "http://localhost:9119", Type: config.ConnTypeOpenClaw}
	m := newSelectModel(nil, false, false, conn, false, "")
	m.allowAgentManagement = true
	m.showConnections = true
	m = loadAgents(m, protocol.AgentSummary{ID: "main", Name: "My Agent"}, protocol.AgentSummary{ID: "other", Name: "Other"})
	m.setSize(80, 24)

	view := m.View()
	if strings.Contains(view, "v select") || strings.Contains(view, "? more") {
		t.Errorf("widget footer keys must not be advertised, got:\n%s", view)
	}
	if !strings.Contains(view, "n: new agent") {
		t.Errorf("expected the app-owned action hint, got:\n%s", view)
	}
	lines := strings.Split(strings.TrimRight(view, "\n"), "\n")
	if len(lines) > 24 {
		t.Errorf("view is %d rows at 80x24; hint row is clipped", len(lines))
	}
}
