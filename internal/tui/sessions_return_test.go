package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Esc from a chat opened out of the session browser returns to that same
// browser, which must be usable again rather than still loading the choice.
func TestSessionBrowserUsableAfterReturningFromOpenedSession(t *testing.T) {
	browser := newSessionsModel(newFakeBackend(), "main", "main", "", "main", false, nil, false)
	browser.setSize(80, 30)
	app := AppModel{state: viewSessions, sessionsModel: browser, width: 80, height: 30}

	send := func(msg tea.Msg) tea.Cmd {
		t.Helper()
		updated, cmd := app.Update(msg)
		app = updated.(AppModel)
		return cmd
	}
	send(sessionsLoadedMsg{sessions: []sessionItem{
		{key: "first", title: "First chat", group: "Today"},
		{key: "second", title: "Second chat", group: "Today"},
	}})
	app.sessionsModel.list.Select(1)

	open := send(tea.KeyPressMsg{Code: tea.KeyEnter})
	if open == nil {
		t.Fatal("enter did not open the session")
	}
	send(open())
	if app.state != viewChat {
		t.Fatalf("state = %v, want viewChat", app.state)
	}
	send(goBackFromChatMsg{})

	if app.state != viewSessions {
		t.Fatalf("state = %v, want viewSessions", app.state)
	}
	view := app.sessionsModel.View()
	if strings.Contains(view, "Loading") || !strings.Contains(view, "Second chat") {
		t.Errorf("browser not restored:\n%s", view)
	}
	before := app.sessionsModel.list.Index()
	send(tea.KeyPressMsg{Code: tea.KeyDown})
	if app.sessionsModel.list.Index() == before {
		t.Error("browser ignores keys after returning")
	}
}
