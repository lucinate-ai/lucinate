package tui

import (
	"testing"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
)

// escBrowser returns an app showing a loaded session browser, and a send
// function that applies a message and then whatever its command emits.
func escBrowser(t *testing.T, origin viewState) (*AppModel, func(tea.Msg)) {
	t.Helper()
	browser := newSessionsModel(newFakeBackend(), "main", "main", "", "main", false, nil, false)
	browser.setSize(80, 30)
	app := &AppModel{state: viewSessions, chatOrigin: origin, sessionsModel: browser, width: 80, height: 30}
	send := func(msg tea.Msg) {
		t.Helper()
		updated, cmd := app.Update(msg)
		*app = updated.(AppModel)
		if cmd == nil {
			return
		}
		if back, ok := cmd().(goBackFromSessionsMsg); ok {
			updated, _ = app.Update(back)
			*app = updated.(AppModel)
		}
	}
	send(sessionsLoadedMsg{sessions: []sessionItem{
		{key: "first", title: "First chat", group: "Today"},
		{key: "second", title: "Second chat", group: "Today"},
	}})
	return app, send
}

var escKey = tea.KeyPressMsg{Code: tea.KeyEscape}

func TestSessionBrowserEsc_ReturnsToOpeningChat(t *testing.T) {
	app, send := escBrowser(t, viewSelect)
	send(escKey)
	if app.state != viewChat {
		t.Fatalf("state = %v, want viewChat", app.state)
	}
}

// A chat opened from the browser must not be returned to, or Esc
// alternates between the two for ever.
func TestSessionBrowserEsc_AfterSelectionGoesToPicker(t *testing.T) {
	app, send := escBrowser(t, viewSessions)
	send(escKey)
	if app.state != viewSelect {
		t.Fatalf("state = %v, want viewSelect", app.state)
	}
}

func TestSessionBrowserEsc_ClearsTypedFilterFirst(t *testing.T) {
	app, send := escBrowser(t, viewSelect)
	send(tea.KeyPressMsg{Code: '/', Text: "/"})
	if !app.sessionsModel.filtering() {
		t.Fatal("filter input not focused")
	}
	send(escKey)
	if app.state != viewSessions || app.sessionsModel.list.FilterState() != list.Unfiltered {
		t.Fatalf("state = %v, filter = %v", app.state, app.sessionsModel.list.FilterState())
	}
}

func TestSessionBrowserEsc_ClearsAppliedFilterFirst(t *testing.T) {
	app, send := escBrowser(t, viewSelect)
	app.sessionsModel.list.SetFilterText("Second")

	send(escKey)
	if app.state != viewSessions || app.sessionsModel.list.FilterState() != list.Unfiltered {
		t.Fatalf("state = %v, filter = %v", app.state, app.sessionsModel.list.FilterState())
	}
	if _, ok := app.sessionsModel.list.SelectedItem().(sessionItem); !ok {
		t.Errorf("selection left on %T", app.sessionsModel.list.SelectedItem())
	}
	send(escKey)
	if app.state != viewChat {
		t.Fatalf("state after second esc = %v, want viewChat", app.state)
	}
}
