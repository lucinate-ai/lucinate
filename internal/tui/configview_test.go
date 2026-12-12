package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/lucinate-ai/lucinate/internal/config"
)

func newTestConfigModel() configModel {
	prefs := config.DefaultPreferences()
	m := newConfigModel(prefs, false)
	m.setSize(80, 30)
	return m
}

// cursorToKey moves m.cursor to the item with the given key by sending
// KeyDown presses. Tests should not depend on a specific item index —
// the row order changes when new preferences are added.
func cursorToKey(t *testing.T, m configModel, key string) (configModel, int) {
	t.Helper()
	for i, it := range m.items {
		if it.key == key {
			for j := 0; j < i; j++ {
				m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
			}
			return m, i
		}
	}
	t.Fatalf("config item with key %q not found", key)
	return m, -1
}

func TestConfigModel_Init(t *testing.T) {
	m := newTestConfigModel()
	cmd := m.Init()
	if cmd != nil {
		t.Error("expected nil cmd from Init")
	}
}

func TestConfigModel_View_ContainsLabel(t *testing.T) {
	m := newTestConfigModel()
	view := m.View()
	if !strings.Contains(view, "Completion notification") {
		t.Errorf("expected view to contain item label, got: %s", view)
	}
	if !strings.Contains(view, "space: toggle") {
		t.Errorf("expected view to contain help text, got: %s", view)
	}
}

func TestConfigModel_View_CheckedByDefault(t *testing.T) {
	m := newTestConfigModel()
	view := m.View()
	if !strings.Contains(view, "[x]") {
		t.Error("expected checked checkbox by default (CompletionBell defaults to true)")
	}
}

func TestConfigModel_View_UncheckedWhenDisabled(t *testing.T) {
	prefs := config.Preferences{CompletionBell: false}
	m := newConfigModel(prefs, false)
	view := m.View()
	if !strings.Contains(view, "[ ]") {
		t.Error("expected unchecked checkbox when CompletionBell is false")
	}
}

func TestConfigModel_SpaceTogglesOff(t *testing.T) {
	m := newTestConfigModel()
	if !m.items[0].checked {
		t.Fatal("expected checked initially (default is true)")
	}

	m, cmd := m.Update(tea.KeyPressMsg{Code: ' '})
	if m.items[0].checked {
		t.Error("expected unchecked after space")
	}
	if cmd == nil {
		t.Error("expected a cmd to save preferences")
	}
	msg := cmd()
	if pMsg, ok := msg.(prefsUpdatedMsg); !ok {
		t.Errorf("expected prefsUpdatedMsg, got %T", msg)
	} else if pMsg.prefs.CompletionBell {
		t.Error("expected CompletionBell to be false after toggling off")
	}
}

func TestConfigModel_SpaceTogglesOn(t *testing.T) {
	prefs := config.Preferences{CompletionBell: false}
	m := newConfigModel(prefs, false)

	m, cmd := m.Update(tea.KeyPressMsg{Code: ' '})
	if !m.items[0].checked {
		t.Error("expected checked after toggling on")
	}
	if cmd == nil {
		t.Fatal("expected a cmd")
	}
	msg := cmd()
	pMsg := msg.(prefsUpdatedMsg)
	if !pMsg.prefs.CompletionBell {
		t.Error("expected CompletionBell to be true after toggling on")
	}
}

func TestConfigModel_ShowCostEstimateRowToggles(t *testing.T) {
	m := newTestConfigModel()
	if m.prefs.ShowCostEstimate {
		t.Fatal("expected the cost estimate to be off by default")
	}
	m, idx := cursorToKey(t, m, "showCostEstimate")

	m, cmd := m.Update(tea.KeyPressMsg{Code: ' '})
	if !m.items[idx].checked {
		t.Error("expected checked after space")
	}
	if cmd == nil {
		t.Fatal("expected a cmd to save preferences")
	}
	pMsg, ok := cmd().(prefsUpdatedMsg)
	if !ok {
		t.Fatalf("expected prefsUpdatedMsg, got %T", cmd())
	}
	if !pMsg.prefs.ShowCostEstimate {
		t.Error("expected ShowCostEstimate to be true after toggling on")
	}
}

func TestConfigModel_AskDefaultsRowOpensSubScreen(t *testing.T) {
	m := newTestConfigModel()
	m, _ = cursorToKey(t, m, "askDefaults")

	if got := actionIDs(m.Actions()); !equalStrings(got, []string{"open-ask", "back"}) {
		t.Fatalf("actions on ask-defaults row = %v, want [open-ask back]", got)
	}

	// Enter routes through the open-ask action and dispatches the
	// showAskConfigMsg the AppModel turns into a view transition.
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected a cmd from enter on the ask-defaults row")
	}
	if _, ok := cmd().(showAskConfigMsg); !ok {
		t.Fatalf("expected showAskConfigMsg, got %T", cmd())
	}
}

func TestConfigModel_View_ContainsAskDefaultsRow(t *testing.T) {
	m := newTestConfigModel()
	if !strings.Contains(m.View(), "Ask command defaults") {
		t.Errorf("expected view to contain the ask-defaults row, got: %s", m.View())
	}
}

func TestConfigModel_EscGoesBack(t *testing.T) {
	m := newTestConfigModel()
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if cmd == nil {
		t.Fatal("expected a cmd from esc")
	}
	msg := cmd()
	if _, ok := msg.(goBackFromConfigMsg); !ok {
		t.Errorf("expected goBackFromConfigMsg, got %T", msg)
	}
}

func TestConfigModel_CursorNavigation(t *testing.T) {
	m := newTestConfigModel()
	last := len(m.items) - 1
	for i := 0; i < last; i++ {
		m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	if m.cursor != last {
		t.Errorf("expected cursor %d after stepping to end, got %d", last, m.cursor)
	}
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.cursor != last {
		t.Errorf("expected cursor %d clamped at end, got %d", last, m.cursor)
	}
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.cursor != last-1 {
		t.Errorf("expected cursor %d, got %d", last-1, m.cursor)
	}
}

func TestConfigModel_View_ContainsHistoryLimit(t *testing.T) {
	m := newTestConfigModel()
	view := m.View()
	if !strings.Contains(view, "History limit") {
		t.Errorf("expected view to contain history limit label, got: %s", view)
	}
	if !strings.Contains(view, "50") {
		t.Errorf("expected view to contain default history limit value, got: %s", view)
	}
}

func TestConfigModel_HistoryLimit_RightIncreases(t *testing.T) {
	m := newTestConfigModel()
	m, idx := cursorToKey(t, m, "historyLimit")
	initial := m.items[idx].value

	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if m.items[idx].value != initial+10 {
		t.Errorf("expected %d after right, got %d", initial+10, m.items[idx].value)
	}
	if cmd == nil {
		t.Error("expected a cmd to save preferences")
	}
	msg := cmd()
	if pMsg, ok := msg.(prefsUpdatedMsg); !ok {
		t.Errorf("expected prefsUpdatedMsg, got %T", msg)
	} else if pMsg.prefs.HistoryLimit != initial+10 {
		t.Errorf("expected HistoryLimit %d, got %d", initial+10, pMsg.prefs.HistoryLimit)
	}
}

func TestConfigModel_HistoryLimit_LeftDecreases(t *testing.T) {
	m := newTestConfigModel()
	m, idx := cursorToKey(t, m, "historyLimit")
	initial := m.items[idx].value

	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.items[idx].value != initial-10 {
		t.Errorf("expected %d after left, got %d", initial-10, m.items[idx].value)
	}
	if cmd == nil {
		t.Error("expected a cmd to save preferences")
	}
}

func TestConfigModel_HistoryLimit_RespectsMin(t *testing.T) {
	prefs := config.Preferences{CompletionBell: true, HistoryLimit: 10}
	m := newConfigModel(prefs, false)
	m, idx := cursorToKey(t, m, "historyLimit")

	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.items[idx].value != 10 {
		t.Errorf("expected value to stay at min 10, got %d", m.items[idx].value)
	}
	if cmd != nil {
		t.Error("expected nil cmd when at minimum")
	}
}

func TestConfigModel_HistoryLimit_RespectsMax(t *testing.T) {
	prefs := config.Preferences{CompletionBell: true, HistoryLimit: 500}
	m := newConfigModel(prefs, false)
	m, idx := cursorToKey(t, m, "historyLimit")

	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if m.items[idx].value != 500 {
		t.Errorf("expected value to stay at max 500, got %d", m.items[idx].value)
	}
	if cmd != nil {
		t.Error("expected nil cmd when at maximum")
	}
}

func TestConfigModel_SpaceNoOpOnIntItem(t *testing.T) {
	m := newTestConfigModel()
	m, idx := cursorToKey(t, m, "historyLimit")

	before := m.items[idx].value
	m, cmd := m.Update(tea.KeyPressMsg{Code: ' '})
	if m.items[idx].value != before {
		t.Error("space should not change int item value")
	}
	if cmd != nil {
		t.Error("expected nil cmd for space on int item")
	}
}

func TestConfigModel_ConnectTimeout_RightIncreases(t *testing.T) {
	m := newTestConfigModel()
	idx := -1
	for i, it := range m.items {
		if it.key == "connectTimeoutSeconds" {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("connectTimeoutSeconds item not present")
	}
	for i := 0; i < idx; i++ {
		m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	initial := m.items[idx].value
	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if m.items[idx].value != initial+m.items[idx].step {
		t.Errorf("expected value %d after right, got %d", initial+m.items[idx].step, m.items[idx].value)
	}
	if cmd == nil {
		t.Fatal("expected a cmd to save preferences")
	}
	pMsg := cmd().(prefsUpdatedMsg)
	if pMsg.prefs.ConnectTimeoutSeconds != initial+m.items[idx].step {
		t.Errorf("expected ConnectTimeoutSeconds %d, got %d", initial+m.items[idx].step, pMsg.prefs.ConnectTimeoutSeconds)
	}
}

func TestConfigModel_SetSize(t *testing.T) {
	m := newTestConfigModel()
	m.setSize(120, 50)
	if m.width != 120 || m.height != 50 {
		t.Errorf("expected 120x50, got %dx%d", m.width, m.height)
	}
}
