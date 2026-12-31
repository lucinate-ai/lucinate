package tui

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/a3tai/openclaw-go/protocol"
	"github.com/charmbracelet/x/ansi"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/config"
)

type attachFakeBackend struct {
	*fakeBackend
	sends   []backend.ChatSendParams
	sendErr error
	history string
}

func (b *attachFakeBackend) AttachmentLimit(_, mimeType string) int64 {
	if strings.HasPrefix(mimeType, "image/") {
		return 16
	}
	return 64
}

func (b *attachFakeBackend) AttachmentTotalLimit() int64 { return 100 }

func (b *attachFakeBackend) ChatSend(_ context.Context, _ string, params backend.ChatSendParams) (*protocol.ChatSendResult, error) {
	b.sends = append(b.sends, params)
	return &protocol.ChatSendResult{RunID: "run-1"}, b.sendErr
}

func (b *attachFakeBackend) ChatHistory(context.Context, string, int) (json.RawMessage, error) {
	return json.RawMessage(b.history), nil
}

func newAttachChatModel(b backend.Backend) chatModel {
	m := newChatModel(b, "session", "agent", "test", "", config.Preferences{}, false, "", "", false)
	m.setSize(100, 40)
	m.historyLoading = false
	return m
}

func enterAttachLine(m chatModel, line string) (chatModel, tea.Cmd) {
	m.textarea.SetValue(line)
	return m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
}

// runAttachCmd executes cmd and any batch inside it, returning the send result.
func runAttachCmd(cmd tea.Cmd) *chatSentMsg {
	if cmd == nil {
		return nil
	}
	switch msg := cmd().(type) {
	case chatSentMsg:
		return &msg
	case tea.BatchMsg:
		for _, c := range msg {
			if sent := runAttachCmd(c); sent != nil {
				return sent
			}
		}
	}
	return nil
}

func writeAttachFile(t *testing.T, dir, name string, data string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func lastAttachError(m chatModel) string {
	if len(m.messages) == 0 {
		return ""
	}
	return m.messages[len(m.messages)-1].errMsg
}

func stagedAttachNames(m chatModel) string {
	return strings.Join(attachmentNames(m.attachments), ",")
}

func TestAttach_StagesAndRemovesFiles(t *testing.T) {
	dir := t.TempDir()
	m := newAttachChatModel(&attachFakeBackend{fakeBackend: newFakeBackend()})
	m, _ = enterAttachLine(m, "/attach "+writeAttachFile(t, dir, "My Notes.txt", "hello"))
	m, _ = enterAttachLine(m, "/attach '"+writeAttachFile(t, dir, "b.log", "world")+"'")

	if got := stagedAttachNames(m); got != "My Notes.txt,b.log" {
		t.Fatalf("staged = %q (%s)", got, lastAttachError(m))
	}
	if view := ansi.Strip(m.View()); !strings.Contains(view, "[1] My Notes.txt (5 B)") || !strings.Contains(view, "[2] b.log") {
		t.Errorf("staged files not listed above the composer:\n%s", view)
	}

	m, _ = enterAttachLine(m, "/detach 1")
	if got := stagedAttachNames(m); got != "b.log" {
		t.Fatalf("after /detach 1: %q", got)
	}
	m, _ = enterAttachLine(m, "/detach 4")
	if !strings.Contains(lastAttachError(m), "usage: /detach") {
		t.Errorf("error = %q", lastAttachError(m))
	}
	m, _ = enterAttachLine(m, "/detach")
	if len(m.attachments) != 0 || strings.Contains(ansi.Strip(m.View()), "attached to next message") {
		t.Error("bare /detach should remove every staged file")
	}
}

func TestAttach_RefusesUnsuitableFiles(t *testing.T) {
	dir := t.TempDir()
	cases := []struct{ name, path, want string }{
		{"missing", filepath.Join(dir, "nope"), "no such file"},
		{"directory", dir, "not a regular file"},
		{"device", os.DevNull, "not a regular file"},
		{"empty", writeAttachFile(t, dir, "empty", ""), "file is empty"},
		{"oversized", writeAttachFile(t, dir, "big.txt", strings.Repeat("x", 65)), "too large"},
		{"oversized image", writeAttachFile(t, dir, "big.png", strings.Repeat("x", 17)), "too large"},
		{"image by content", writeAttachFile(t, dir, "noext", "\x89PNG\r\n\x1a\n123456789"), "too large"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newAttachChatModel(&attachFakeBackend{fakeBackend: newFakeBackend()})
			m, _ = enterAttachLine(m, "/attach "+tc.path)
			if len(m.attachments) != 0 || !strings.Contains(lastAttachError(m), tc.want) {
				t.Fatalf("staged=%q error=%q, want %q", stagedAttachNames(m), lastAttachError(m), tc.want)
			}
		})
	}
}

func TestAttach_RefusesOverCombinedLimit(t *testing.T) {
	dir := t.TempDir()
	m := newAttachChatModel(&attachFakeBackend{fakeBackend: newFakeBackend()})
	for _, name := range []string{"a", "b"} {
		m, _ = enterAttachLine(m, "/attach "+writeAttachFile(t, dir, name, strings.Repeat("x", 60)))
	}
	if stagedAttachNames(m) != "a" || !strings.Contains(lastAttachError(m), "would exceed") {
		t.Fatalf("staged=%q error=%q", stagedAttachNames(m), lastAttachError(m))
	}
}

func TestAttach_UnavailableWithoutBackendSupport(t *testing.T) {
	m := newAttachChatModel(newFakeBackend())
	for _, line := range []string{"/attach x", "/detach"} {
		m, _ = enterAttachLine(m, line)
		if !strings.Contains(lastAttachError(m), "not available on this connection") {
			t.Errorf("%s: error = %q", line, lastAttachError(m))
		}
	}
}

func TestAttach_FilesGoWithTheNextMessageOnly(t *testing.T) {
	b := &attachFakeBackend{fakeBackend: newFakeBackend()}
	m := newAttachChatModel(b)
	m, _ = enterAttachLine(m, "/attach "+writeAttachFile(t, t.TempDir(), "a.txt", "hello"))

	m, _ = enterAttachLine(m, "!true")
	m.sending = false
	if stagedAttachNames(m) != "a.txt" {
		t.Fatal("a shell command must not take the staged files")
	}

	m, cmd := enterAttachLine(m, "look")
	runAttachCmd(cmd)
	if len(b.sends) != 1 || len(b.sends[0].Attachments) != 1 || string(b.sends[0].Attachments[0].Data) != "hello" {
		t.Fatalf("sends = %+v", b.sends)
	}
	if len(m.attachments) != 0 {
		t.Error("staged files should be cleared once sent")
	}
	m.updateViewport()
	if view := ansi.Strip(m.View()); !strings.Contains(view, "attached: a.txt") {
		t.Errorf("transcript should name the file:\n%s", view)
	}
}

func TestAttach_QueuedMessageKeepsItsFiles(t *testing.T) {
	dir := t.TempDir()
	b := &attachFakeBackend{fakeBackend: newFakeBackend()}
	m := newAttachChatModel(b)
	m.sending, m.runID = true, "busy"

	m, _ = enterAttachLine(m, "/attach "+writeAttachFile(t, dir, "first.txt", "1"))
	m, _ = enterAttachLine(m, "one")
	m, _ = enterAttachLine(m, "no files")
	m, _ = enterAttachLine(m, "/attach "+writeAttachFile(t, dir, "later.txt", "2"))

	if view := ansi.Strip(m.View()); !strings.Contains(view, "attached: first.txt") {
		t.Errorf("queued message should name its file:\n%s", view)
	}
	for range 2 {
		runAttachCmd(m.drainQueue())
	}
	if len(b.sends) != 2 || len(b.sends[0].Attachments) != 1 || b.sends[0].Attachments[0].Name != "first.txt" || len(b.sends[1].Attachments) != 0 {
		t.Fatalf("sends = %+v", b.sends)
	}
	if stagedAttachNames(m) != "later.txt" {
		t.Errorf("staged = %q, want the file attached after queueing", stagedAttachNames(m))
	}
}

func TestAttach_RecallAndCancelKeepFilesWithTheirMessage(t *testing.T) {
	dir := t.TempDir()
	m := newAttachChatModel(&attachFakeBackend{fakeBackend: newFakeBackend()})
	m.sending, m.runID = true, "busy"
	m, _ = enterAttachLine(m, "/attach "+writeAttachFile(t, dir, "a.txt", "1"))
	m, _ = enterAttachLine(m, "one")

	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.textarea.Value() != "one" || stagedAttachNames(m) != "a.txt" {
		t.Fatalf("recall: input=%q staged=%q", m.textarea.Value(), stagedAttachNames(m))
	}

	m, _ = enterAttachLine(m, "one edited")
	m.cancelTurn()
	if len(m.pendingFiles) != 0 || len(m.attachments) != 0 {
		t.Errorf("cancel should drop queued files with their messages: %v %v", m.pendingFiles, m.attachments)
	}
}

func TestAttach_FailedSendNamesTheFiles(t *testing.T) {
	b := &attachFakeBackend{fakeBackend: newFakeBackend(), sendErr: errors.New("unsupported image")}
	m := newAttachChatModel(b)
	m, _ = enterAttachLine(m, "/attach "+writeAttachFile(t, t.TempDir(), "a.txt", "1"))
	m, cmd := enterAttachLine(m, "look")
	sent := runAttachCmd(cmd)
	if sent == nil {
		t.Fatal("no send result")
	}
	m, _ = m.Update(*sent)
	var errText string
	for _, msg := range m.messages {
		errText += msg.errMsg
	}
	if !strings.Contains(errText, "unsupported image") || !strings.Contains(errText, "Not sent with a.txt") {
		t.Errorf("error = %q", errText)
	}
}

func TestAttach_PathCompletion(t *testing.T) {
	dir := t.TempDir()
	writeAttachFile(t, dir, "Report.pdf", "1")
	writeAttachFile(t, dir, ".hidden", "1")
	if err := os.Mkdir(filepath.Join(dir, "raw data"), 0o700); err != nil {
		t.Fatal(err)
	}
	m := newAttachChatModel(&attachFakeBackend{fakeBackend: newFakeBackend()})
	complete := func(typed string) string {
		m.textarea.SetValue("/attach " + typed)
		m.completion = completionMenuState{}
		m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
		return strings.TrimPrefix(m.textarea.Value(), "/attach ")
	}
	sep := string(filepath.Separator)
	for typed, want := range map[string]string{
		dir + sep + "Rep":   dir + sep + "Report.pdf",
		dir + sep + "rep":   dir + sep + "rep",
		dir + sep + "raw":   dir + sep + "raw data" + sep,
		dir + sep + ".hid":  dir + sep + ".hidden",
		dir + sep + "none/": dir + sep + "none/",
	} {
		if got := complete(typed); got != want {
			t.Errorf("Tab on %q = %q, want %q", typed, got, want)
		}
	}
	if got := m.matchingPaths(dir + sep); len(got) != 2 {
		t.Errorf("hidden files should be left out unless asked for: %v", got)
	}
}

func TestAttach_HistoryKeepsFileNames(t *testing.T) {
	b := &attachFakeBackend{fakeBackend: newFakeBackend(), history: `{"messages":[
		{"role":"user","content":"look","__openclaw":{"media":[{"fileName":"a.png"},{"url":"media://x"},{"fileName":"b.txt"}]}},
		{"role":"assistant","content":"ok"}]}`}
	msgs, err := fetchHistory(b, "session", nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 || strings.Join(msgs[0].attachments, ",") != "a.png,b.txt" || msgs[1].attachments != nil {
		t.Fatalf("msgs = %+v", msgs)
	}
}
