package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/config"
)

// permissionBackend adds permission modes to fakeBackend, which stands in for
// backends without them.
type permissionBackend struct {
	*fakeBackend

	mode     string
	readErr  error
	patchErr error
	patched  []string
}

func (b *permissionBackend) SessionPermissionMode(context.Context, string) (string, error) {
	return b.mode, b.readErr
}

func (b *permissionBackend) SessionPatchPermissionMode(_ context.Context, _, mode string) error {
	b.patched = append(b.patched, mode)
	return b.patchErr
}

func newPermissionModel(b backend.Backend) chatModel {
	m := newChatModel(b, "sess", "main", "main", "", config.DefaultPreferences(), false, "", "", false)
	m.historyLoading = false
	m.setSize(100, 30)
	return m
}

// submit types text into the composer, presses Enter, and feeds any permission
// result back into the model.
func submit(t *testing.T, m chatModel, text string) chatModel {
	t.Helper()
	m.textarea.SetValue(text)
	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	return deliverPermissionMsgs(m, cmd)
}

func deliverPermissionMsgs(m chatModel, cmd tea.Cmd) chatModel {
	if cmd == nil {
		return m
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			m = deliverPermissionMsgs(m, c)
		}
	case permissionModeLoadedMsg, permissionModeChangedMsg:
		m, _ = m.Update(msg)
	}
	return m
}

func lastMessage(m chatModel) chatMessage {
	if len(m.messages) == 0 {
		return chatMessage{}
	}
	return m.messages[len(m.messages)-1]
}

func TestPermissionsShowsCurrentMode(t *testing.T) {
	tests := []struct {
		mode string
		want string
	}{
		{mode: "guarded", want: "Permission mode: guarded\n"},
		{mode: "", want: "Permission mode: default\n"},
	}
	for _, tt := range tests {
		b := &permissionBackend{fakeBackend: newFakeBackend(), mode: tt.mode}
		m := submit(t, newPermissionModel(b), "/permissions")
		got := lastMessage(m).content
		if !strings.HasPrefix(got, tt.want) || !strings.Contains(got, "read-only, guarded, workspace, full, default") {
			t.Errorf("mode %q: message = %q", tt.mode, got)
		}
		if len(b.patched) != 0 {
			t.Errorf("mode %q: showing the mode patched %v", tt.mode, b.patched)
		}
	}
}

func TestPermissionsSetsMode(t *testing.T) {
	tests := []struct {
		input    string
		wantSent string
		wantSaid string
	}{
		{input: "/permissions read-only", wantSent: "read-only", wantSaid: "Permission mode set to read-only"},
		{input: "/permissions Workspace", wantSent: "workspace", wantSaid: "Permission mode set to workspace"},
		{input: "/permissions default", wantSent: "", wantSaid: "Permission mode set to default"},
	}
	for _, tt := range tests {
		b := &permissionBackend{fakeBackend: newFakeBackend()}
		m := newPermissionModel(b)
		m.permissionMode = "guarded"
		m = submit(t, m, tt.input)
		if !slices.Equal(b.patched, []string{tt.wantSent}) {
			t.Errorf("%s: patched %q, want %q", tt.input, b.patched, tt.wantSent)
		}
		if got := lastMessage(m).content; got != tt.wantSaid {
			t.Errorf("%s: message = %q, want %q", tt.input, got, tt.wantSaid)
		}
		if m.permissionMode != tt.wantSent {
			t.Errorf("%s: header mode = %q, want %q", tt.input, m.permissionMode, tt.wantSent)
		}
	}
}

func TestPermissionsRejectsUnknownMode(t *testing.T) {
	b := &permissionBackend{fakeBackend: newFakeBackend()}
	m := submit(t, newPermissionModel(b), "/permissions everything")
	if !strings.Contains(lastMessage(m).errMsg, `unknown permission mode "everything"`) {
		t.Errorf("errMsg = %q", lastMessage(m).errMsg)
	}
	if len(b.patched) != 0 {
		t.Errorf("patched %q, want nothing", b.patched)
	}
}

func TestPermissionsFullNeedsConfirmation(t *testing.T) {
	for answer, want := range map[string][]string{"y": {"full"}, "yes": {"full"}, "n": nil, "full": nil} {
		b := &permissionBackend{fakeBackend: newFakeBackend()}
		m := submit(t, newPermissionModel(b), "/permissions full")
		if len(b.patched) != 0 || !lastMessage(m).confirmPrompt {
			t.Fatalf("%q: expected a prompt before any patch, patched %q", answer, b.patched)
		}
		m = submit(t, m, answer)
		if !slices.Equal(b.patched, want) {
			t.Errorf("%q: patched %q, want %q", answer, b.patched, want)
		}
		if m.pendingConfirm != nil {
			t.Errorf("%q: confirmation still pending", answer)
		}
	}
}

func TestPermissionsShowsRefusalAndKeepsMode(t *testing.T) {
	refusal := errors.New("sessions.patch: FORBIDDEN: missing scope: operator.admin")
	b := &permissionBackend{fakeBackend: newFakeBackend(), patchErr: refusal}
	m := newPermissionModel(b)
	m.permissionMode = "guarded"
	m = submit(t, submit(t, m, "/permissions full"), "y")
	if got := lastMessage(m).errMsg; got != refusal.Error() {
		t.Errorf("errMsg = %q, want %q", got, refusal)
	}
	if m.permissionMode != "guarded" {
		t.Errorf("header mode = %q, want guarded", m.permissionMode)
	}
}

func TestPermissionsUnavailableWithoutCapability(t *testing.T) {
	for _, input := range []string{"/permissions", "/permissions full"} {
		m := submit(t, newPermissionModel(newFakeBackend()), input)
		if got := lastMessage(m).errMsg; got != "/permissions is not available on this connection" {
			t.Errorf("%s: errMsg = %q", input, got)
		}
		if m.pendingConfirm != nil {
			t.Errorf("%s: unexpected confirmation", input)
		}
		if m.loadPermissionMode() != nil {
			t.Errorf("%s: expected no mode load", input)
		}
	}
}

func TestPermissionsMatchesOnlyItsOwnName(t *testing.T) {
	for _, input := range []string{"/permission", "/permission list", "/permissionsx"} {
		b := &permissionBackend{fakeBackend: newFakeBackend()}
		m := submit(t, newPermissionModel(b), input)
		if got := lastMessage(m).errMsg; !strings.HasPrefix(got, "unknown command: ") {
			t.Errorf("%s: errMsg = %q, want unknown command", input, got)
		}
	}
}

func TestPermissionModeLoadUpdatesHeader(t *testing.T) {
	b := &permissionBackend{fakeBackend: newFakeBackend(), mode: "full"}
	m := newPermissionModel(b)

	m = deliverPermissionMsgs(m, m.loadPermissionMode())
	if header := ansi.Strip(m.headerView()); !strings.Contains(header, "perm:full") {
		t.Errorf("header = %q, want perm:full", header)
	}
	if len(m.messages) != 0 {
		t.Errorf("a background load added messages: %+v", m.messages)
	}

	b.readErr = errors.New("boom")
	m = deliverPermissionMsgs(m, m.loadPermissionMode())
	if m.permissionMode != "full" {
		t.Errorf("failed load changed the mode to %q", m.permissionMode)
	}

	m, _ = m.Update(permissionModeLoadedMsg{sessionKey: "other", mode: "read-only"})
	if m.permissionMode != "full" {
		t.Errorf("stale load changed the mode to %q", m.permissionMode)
	}

	m, _ = m.Update(permissionModeLoadedMsg{sessionKey: "sess"})
	if header := ansi.Strip(m.headerView()); strings.Contains(header, "perm:") {
		t.Errorf("header = %q, want no permission segment", header)
	}
}

func TestPermissionModeReloadsAfterReset(t *testing.T) {
	b := &permissionBackend{fakeBackend: newFakeBackend(), mode: "guarded"}
	m := newPermissionModel(b)
	m.permissionMode = "full"
	m, cmd := m.Update(sessionClearedMsg{newSessionKey: "next"})
	if m.permissionMode != "" {
		t.Errorf("mode = %q carried over to the new session", m.permissionMode)
	}
	m = deliverPermissionMsgs(m, cmd)
	if m.permissionMode != "guarded" {
		t.Errorf("mode = %q, want guarded", m.permissionMode)
	}
}

func TestPermissionsTabCompletion(t *testing.T) {
	tests := []struct {
		name string
		b    backend.Backend
		want string
	}{
		{name: "supported", b: &permissionBackend{fakeBackend: newFakeBackend()}, want: "/permissions workspace"},
		{name: "unsupported", b: newFakeBackend(), want: "/permissions w"},
	}
	for _, tt := range tests {
		m := newPermissionModel(tt.b)
		setTextareaToValueWithCursor(&m.textarea, "/permissions w", len("/permissions w"))
		m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
		if got := m.textarea.Value(); got != tt.want {
			t.Errorf("%s: value = %q, want %q", tt.name, got, tt.want)
		}
	}
}
