package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

// permissionModeDefault is the argument that removes the session's override.
const permissionModeDefault = "default"

var permissionArgs = append(slices.Clone(backend.PermissionModes), permissionModeDefault)

type permissionModeLoadedMsg struct {
	sessionKey string
	mode       string
	report     bool // the user asked, so answer in the transcript
	err        error
}

type permissionModeChangedMsg struct {
	sessionKey string
	mode       string
	err        error
}

// loadPermissionMode refreshes the header's permission mode. It returns nil on
// connections without permission modes.
func (m chatModel) loadPermissionMode() tea.Cmd {
	return m.readPermissionMode(false)
}

func (m chatModel) readPermissionMode(report bool) tea.Cmd {
	perms, ok := m.backend.(backend.PermissionModeBackend)
	if !ok || m.sessionKey == "" {
		return nil
	}
	sessionKey := m.sessionKey
	return func() tea.Msg {
		mode, err := perms.SessionPermissionMode(context.Background(), sessionKey)
		return permissionModeLoadedMsg{sessionKey: sessionKey, mode: mode, report: report, err: err}
	}
}

// handlePermissionsCommand handles `/permissions` and `/permissions <mode>`.
func (m *chatModel) handlePermissionsCommand(text string) (bool, tea.Cmd) {
	perms, ok := m.backend.(backend.PermissionModeBackend)
	if !ok {
		m.appendMessage(chatMessage{role: "system", errMsg: "/permissions is not available on this connection"})
		m.updateViewport()
		return true, nil
	}
	fields := strings.Fields(strings.ToLower(text))
	if len(fields) == 1 {
		return true, m.readPermissionMode(true)
	}
	arg := strings.Join(fields[1:], " ")
	if !slices.Contains(permissionArgs, arg) {
		m.appendMessage(chatMessage{
			role:   "system",
			errMsg: fmt.Sprintf("unknown permission mode %q — valid modes: %s", arg, strings.Join(permissionArgs, ", ")),
		})
		m.updateViewport()
		return true, nil
	}

	mode := arg
	if mode == permissionModeDefault {
		mode = ""
	}
	sessionKey := m.sessionKey
	patch := func() tea.Msg {
		err := perms.SessionPatchPermissionMode(context.Background(), sessionKey, mode)
		return permissionModeChangedMsg{sessionKey: sessionKey, mode: mode, err: err}
	}
	if mode != "full" {
		return true, patch
	}
	m.pendingConfirm = &pendingConfirmation{
		prompt: "Give this session full access? File tools become unrestricted and commands run without review. (y/n)",
		action: func() tea.Cmd { return patch },
	}
	m.appendMessage(chatMessage{role: "system", content: m.pendingConfirm.prompt, confirmPrompt: true})
	m.updateViewport()
	return true, nil
}

// handlePermissionMsg applies the outcome of a permission mode read or change.
// Results for a session that is no longer current are dropped.
func (m chatModel) handlePermissionMsg(msg tea.Msg) (chatModel, tea.Cmd) {
	switch msg := msg.(type) {
	case permissionModeLoadedMsg:
		if msg.sessionKey != m.sessionKey {
			return m, nil
		}
		if msg.err == nil {
			m.permissionMode = msg.mode
		}
		if !msg.report {
			return m, nil
		}
		if msg.err != nil {
			m.appendMessage(chatMessage{role: "system", errMsg: msg.err.Error()})
		} else {
			m.appendMessage(chatMessage{
				role: "system",
				content: fmt.Sprintf("Permission mode: %s\nAvailable modes: %s",
					permissionModeLabel(msg.mode), strings.Join(permissionArgs, ", ")),
			})
		}
	case permissionModeChangedMsg:
		if msg.sessionKey != m.sessionKey {
			return m, nil
		}
		if msg.err != nil {
			m.appendMessage(chatMessage{role: "system", errMsg: msg.err.Error()})
		} else {
			m.permissionMode = msg.mode
			m.appendMessage(chatMessage{
				role:    "system",
				content: "Permission mode set to " + permissionModeLabel(msg.mode),
			})
		}
	}
	m.updateViewport()
	return m, nil
}

func permissionModeLabel(mode string) string {
	if mode == "" {
		return permissionModeDefault
	}
	return mode
}

// findPermissionsArgAt detects whether the cursor sits at the end of the
// argument of `/permissions <mode>` on the current line.
func findPermissionsArgAt(value string, byteOffset int) (start int, prefix string, ok bool) {
	if byteOffset < 0 || byteOffset > len(value) {
		return 0, "", false
	}
	if byteOffset < len(value) && value[byteOffset] != '\n' {
		return 0, "", false
	}
	lineStart := strings.LastIndexByte(value[:byteOffset], '\n') + 1
	const cmd = "/permissions "
	if byteOffset-lineStart < len(cmd) || !strings.EqualFold(value[lineStart:lineStart+len(cmd)], cmd) {
		return 0, "", false
	}
	start = lineStart + len(cmd)
	return start, value[start:byteOffset], true
}

func (m *chatModel) matchingPermissionArgs(prefix string) []string {
	if _, ok := m.backend.(backend.PermissionModeBackend); !ok {
		return nil
	}
	lower := strings.ToLower(prefix)
	var out []string
	for _, arg := range permissionArgs {
		if strings.HasPrefix(arg, lower) {
			out = append(out, arg)
		}
	}
	return out
}

// permissionsArgHint returns the completion hint for `/permissions <mode>`.
func (m *chatModel) permissionsArgHint(value string, cursorByte int) (token, suffix string) {
	_, prefix, ok := findPermissionsArgAt(value, cursorByte)
	if !ok {
		return "", ""
	}
	matches := m.matchingPermissionArgs(prefix)
	if len(matches) == 0 || strings.EqualFold(matches[0], prefix) {
		return "", ""
	}
	return prefix, matches[0][len(prefix):]
}
