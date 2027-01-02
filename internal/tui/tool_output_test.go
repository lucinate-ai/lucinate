package tui

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/a3tai/openclaw-go/protocol"
	"github.com/charmbracelet/x/ansi"
)

func toolOutputUpdateEvent(callID, text string) protocol.Event {
	payload, _ := json.Marshal(protocol.AgentEvent{
		RunID:  "run1",
		Stream: "tool",
		Data: map[string]any{
			"phase":         "update",
			"name":          "exec",
			"toolCallId":    callID,
			"partialResult": toolOutputResult(text),
		},
	})
	return protocol.Event{EventName: protocol.EventAgent, Payload: payload}
}

func toolOutputResult(text string) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
	})
	return raw
}

func toolOutputTestModel() *chatModel {
	m := newTestChatModel()
	m.viewport.SetWidth(m.width)
	m.viewport.SetHeight(m.height)
	return m
}

func toolOutputScreen(m *chatModel) string {
	return ansi.Strip(strings.Join(m.selLines, "\n"))
}

func pressToolOutputKey(t *testing.T, m *chatModel) {
	t.Helper()
	next, _ := m.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModAlt})
	*m = next
}

func TestToolOutput_ToggleShowsAndHides(t *testing.T) {
	m := toolOutputTestModel()
	m.handleEvent(makeAgentToolEvent("start", "exec", "tc-1", json.RawMessage(`{"command":"ls"}`), nil, false))
	m.handleEvent(makeAgentToolEvent("result", "exec", "tc-1", nil, toolOutputResult("alpha\nbravo"), false))
	m.updateViewport()
	if strings.Contains(toolOutputScreen(m), "bravo") {
		t.Fatal("output visible while collapsed")
	}

	pressToolOutputKey(t, m)
	got := toolOutputScreen(m)
	for _, want := range []string{"tool output", "✓ exec", "alpha", "bravo"} {
		if !strings.Contains(got, want) {
			t.Errorf("expanded view lacks %q:\n%s", want, got)
		}
	}
	if len(m.messages) != 0 {
		t.Errorf("expanding added %d message rows", len(m.messages))
	}

	pressToolOutputKey(t, m)
	if strings.Contains(toolOutputScreen(m), "bravo") {
		t.Error("output still visible after collapsing")
	}
}

func TestToolOutput_PartialThenFinal(t *testing.T) {
	m := toolOutputTestModel()
	m.toolsExpanded = true
	m.handleEvent(makeAgentToolEvent("start", "exec", "tc-1", nil, nil, false))
	m.handleEvent(toolOutputUpdateEvent("tc-1", "step one"))
	if got := toolOutputScreen(m); !strings.Contains(got, "step one") {
		t.Fatalf("partial output not shown:\n%s", got)
	}

	m.handleEvent(makeAgentToolEvent("result", "exec", "tc-1", nil, toolOutputResult("all done"), false))
	m.handleEvent(toolOutputUpdateEvent("tc-1", "late partial"))
	got := toolOutputScreen(m)
	if !strings.Contains(got, "all done") || strings.Contains(got, "step one") || strings.Contains(got, "late partial") {
		t.Errorf("final result should replace partials and stick:\n%s", got)
	}
}

func TestToolOutput_FailureShowsWholeBodySanitised(t *testing.T) {
	m := toolOutputTestModel()
	m.toolsExpanded = true
	m.handleEvent(makeAgentToolEvent("start", "exec\x1b]0;pwn\x07", "tc-1", nil, nil, false))
	m.handleEvent(makeAgentToolEvent("result", "exec", "tc-1", nil,
		toolOutputResult("\x1b[31mboom\x1b[0m\nsecond\x1b[2J line"), true))

	got := toolOutputScreen(m)
	for _, want := range []string{"✖ exec", "boom", "second line"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
	tool := m.activeTools[0]
	if strings.ContainsRune(tool.name+tool.errText+tool.output, '\x1b') {
		t.Errorf("escape sequence retained: %+v", tool)
	}
}

func TestSanitiseToolText(t *testing.T) {
	tests := map[string]string{
		"\x1b[1;32mok\x1b[0m":                    "ok",
		"\x1b]52;c;aGk=\x07copied":               "copied",
		"10%\r50%\r100%\ndone\r\n":               "100%\ndone\n",
		"a\tb\x00\x08\u009b\u202ec":              "a    bc",
		"bad \xff byte":                          "bad \uFFFD byte",
		"zażółć 日本":                              "zażółć 日本",
		"\x1b]8;;http://x\x1b\\link\x1b]8;;\x07": "link",
	}
	for in, want := range tests {
		if got := sanitiseToolText(in); got != want {
			t.Errorf("sanitiseToolText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestToolResultText_Shapes(t *testing.T) {
	tests := []struct{ raw, want string }{
		{`null`, ""},
		{`"plain"`, "plain"},
		{`{"content":[{"type":"text","text":"a\n"},{"type":"image","mimeType":"image/png","bytes":4000}]}`, "a\n[image/png 4kb]"},
		{`{"content":[],"details":{"ok":true}}`, "{\n  \"ok\": true\n}"},
		{`{"rows":2}`, "{\n  \"rows\": 2\n}"},
	}
	for _, tt := range tests {
		if got := toolResultText(json.RawMessage(tt.raw)); got != tt.want {
			t.Errorf("toolResultText(%s) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func TestBoundToolOutput(t *testing.T) {
	var lines []string
	for i := 1; i <= 500; i++ {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	got := strings.Split(boundToolOutput(strings.Join(lines, "\n")), "\n")
	if len(got) != toolOutputMaxLines+1 || got[0] != "line 1" || got[len(got)-1] != "line 500" || got[100] != "… 300 lines omitted …" {
		t.Errorf("line bound: %d lines, %q / %q / %q", len(got), got[0], got[100], got[len(got)-1])
	}

	huge := "start" + strings.Repeat("x", 1<<20) + "end"
	bounded := boundToolOutput(huge)
	if len(bounded) > toolOutputMaxBytes+100 || !strings.HasPrefix(bounded, "start") ||
		!strings.HasSuffix(bounded, "end") || !strings.Contains(bounded, "bytes omitted") {
		t.Errorf("byte bound: %d bytes", len(bounded))
	}
}

func TestToolOutput_OnlyNewestCallsRetained(t *testing.T) {
	m := toolOutputTestModel()
	for i := 0; i < toolOutputMaxCalls+2; i++ {
		id := fmt.Sprintf("tc-%d", i)
		m.handleEvent(makeAgentToolEvent("start", "exec", id, nil, nil, false))
		m.handleEvent(makeAgentToolEvent("result", "exec", id, nil, toolOutputResult("out "+id), false))
	}
	if m.activeTools[0].output != "" || m.activeTools[1].output != "" || m.activeTools[2].output == "" {
		t.Errorf("retention: %q %q %q", m.activeTools[0].output, m.activeTools[1].output, m.activeTools[2].output)
	}
	m.toolsExpanded = true
	if got := m.renderToolOutputSection(76); !strings.Contains(got, "(output not retained)") {
		t.Errorf("released calls should say so:\n%s", got)
	}
}

func TestToolOutput_WrapsToNarrowView(t *testing.T) {
	m := toolOutputTestModel()
	m.toolsExpanded = true
	m.handleEvent(makeAgentToolEvent("start", "exec", "tc-1", nil, nil, false))
	m.handleEvent(makeAgentToolEvent("result", "exec", "tc-1", nil,
		toolOutputResult(strings.Repeat("wide ", 40)+"\n│"+strings.Repeat("─", 90)), false))
	for _, width := range []int{1, 7, 20} {
		for _, line := range strings.Split(m.renderToolOutputSection(width), "\n") {
			if w := ansi.StringWidth(line); w > width {
				t.Errorf("width %d: line is %d wide: %q", width, w, line)
			}
		}
	}
}

func TestToolOutput_ToggleWithoutToolsAnnouncesOnce(t *testing.T) {
	m := toolOutputTestModel()
	pressToolOutputKey(t, m)
	pressToolOutputKey(t, m)
	if len(m.notifications) != 1 || m.notifications[0].text != "tool output collapsed" {
		t.Errorf("notifications = %+v", m.notifications)
	}
}
