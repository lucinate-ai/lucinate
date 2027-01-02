package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// Bounds on the tool output held for the expanded view. Results arrive
// uncapped from some backends, so the byte bound is applied before any
// other processing.
const (
	toolOutputMaxBytes = 16 * 1024
	toolOutputMaxLines = 200
	toolOutputMaxCalls = 20
	toolOutputIndent   = "    "
)

// toolResultText flattens a tool result into plain, bounded, sanitised text.
// The gateway shape is {content:[{type,text|mimeType,bytes}], details};
// anything else is shown as JSON.
func toolResultText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return boundToolOutput(s)
	}
	var res struct {
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			MimeType string `json:"mimeType"`
			Bytes    int    `json:"bytes"`
			Data     string `json:"data"`
		} `json:"content"`
		Details json.RawMessage `json:"details"`
	}
	if err := json.Unmarshal(raw, &res); err != nil || res.Content == nil {
		return boundToolOutput(indentJSON(raw))
	}
	var parts []string
	for _, c := range res.Content {
		switch c.Type {
		case "text":
			if c.Text != "" {
				parts = append(parts, strings.TrimRight(c.Text, "\n"))
			}
		case "image":
			size := c.Bytes
			if size == 0 {
				size = len(c.Data) * 3 / 4
			}
			mime := c.MimeType
			if mime == "" {
				mime = "image"
			}
			parts = append(parts, fmt.Sprintf("[%s %dkb]", mime, (size+1023)/1024))
		default:
			parts = append(parts, "["+c.Type+"]")
		}
	}
	if len(parts) == 0 && len(res.Details) > 0 {
		return boundToolOutput(indentJSON(res.Details))
	}
	return boundToolOutput(strings.Join(parts, "\n"))
}

func indentJSON(raw json.RawMessage) string {
	var b bytes.Buffer
	if err := json.Indent(&b, raw, "", "  "); err != nil {
		return string(raw)
	}
	return b.String()
}

// boundToolOutput sanitises s and keeps at most toolOutputMaxBytes and
// toolOutputMaxLines of it, split between the start and the end.
func boundToolOutput(s string) string {
	head, tail, omitted := s, "", 0
	if len(s) > toolOutputMaxBytes {
		half := toolOutputMaxBytes / 2
		head, tail = s[:half], s[len(s)-half:]
		// Prefer whole lines; a single huge line is cut mid-way instead.
		if i := strings.LastIndexByte(head, '\n'); i >= 0 {
			head = head[:i]
		}
		if i := strings.IndexByte(tail, '\n'); i >= 0 {
			tail = tail[i+1:]
		}
		omitted = len(s) - len(head) - len(tail)
	}
	lines := sanitisedLines(head)
	if omitted > 0 {
		lines = append(lines, fmt.Sprintf("… %d bytes omitted …", omitted))
		lines = append(lines, sanitisedLines(tail)...)
	}
	if len(lines) > toolOutputMaxLines {
		half := toolOutputMaxLines / 2
		cut := len(lines) - 2*half
		kept := append([]string{}, lines[:half]...)
		kept = append(kept, fmt.Sprintf("… %d lines omitted …", cut))
		lines = append(kept, lines[len(lines)-half:]...)
	}
	return strings.Join(lines, "\n")
}

func sanitisedLines(s string) []string {
	s = strings.TrimRight(sanitiseToolText(s), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// sanitiseToolText makes untrusted tool text safe to draw: escape sequences
// are removed, a carriage-return overwrite keeps only what ends up visible,
// tabs become spaces, and other control and bidirectional-override
// characters are dropped.
func sanitiseToolText(s string) string {
	s = ansi.Strip(strings.ToValidUTF8(s, "\uFFFD"))
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if strings.ContainsRune(s, '\r') {
		lines := strings.Split(s, "\n")
		for i, line := range lines {
			line = strings.TrimRight(line, "\r")
			lines[i] = line[strings.LastIndexByte(line, '\r')+1:]
		}
		s = strings.Join(lines, "\n")
	}
	s = strings.ReplaceAll(s, "\t", "    ")
	return strings.Map(func(r rune) rune {
		if r != '\n' && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)) {
			return -1
		}
		return r
	}, s)
}

// toggleToolOutput flips the expanded view. With no calls to show there is
// nothing on screen to change, so the new state is announced instead.
func (m *chatModel) toggleToolOutput() {
	m.toolsExpanded = !m.toolsExpanded
	if len(m.activeTools) == 0 {
		// Replace the previous announcement rather than stacking them.
		m.notifications = slices.DeleteFunc(m.notifications, func(n notification) bool {
			return strings.HasPrefix(n.text, "tool output ")
		})
		if m.toolsExpanded {
			m.notify("tool output expanded")
		} else {
			m.notify("tool output collapsed")
		}
	}
	m.updateViewport()
}

// setToolOutput records a call's latest output and releases the output of
// calls that have fallen outside the per-turn bound.
func (m *chatModel) setToolOutput(i int, output string) {
	m.activeTools[i].output = output
	m.activeTools[i].rendered = ""
	for j := 0; j < len(m.activeTools)-toolOutputMaxCalls; j++ {
		m.activeTools[j].output = ""
		m.activeTools[j].rendered = ""
	}
}

// renderToolOutputSection builds the expanded view of the current turn's
// tool calls, shown after the transcript. It returns "" while collapsed.
func (m *chatModel) renderToolOutputSection(width int) string {
	if !m.toolsExpanded || len(m.activeTools) == 0 {
		return ""
	}
	width = max(width, 1)
	var b strings.Builder
	b.WriteString(statusStyle.Render(truncateToWidth("── tool output (alt+o to hide) ──", width)))
	for i := range m.activeTools {
		t := &m.activeTools[i]
		b.WriteString("\n")
		b.WriteString(renderToolLine(*t, m.spinnerFrame, width))
		b.WriteString("\n")
		if t.rendered == "" || t.renderedWidth != width {
			t.rendered = renderToolBody(t, i < len(m.activeTools)-toolOutputMaxCalls, width)
			t.renderedWidth = width
		}
		b.WriteString(t.rendered)
	}
	return b.String()
}

func renderToolBody(t *toolActivity, released bool, width int) string {
	text := t.output
	switch {
	case released:
		text = "(output not retained)"
	case text != "":
	case t.state == "running":
		text = "(no output yet)"
	default:
		text = "(no output)"
	}
	indent := toolOutputIndent
	if width <= 2*len(indent) {
		indent = ""
	}
	lines := strings.Split(ansi.Hardwrap(text, width-len(indent), true), "\n")
	for i, line := range lines {
		lines[i] = statusStyle.Render(indent + line)
	}
	return strings.Join(lines, "\n")
}
