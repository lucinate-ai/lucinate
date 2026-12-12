package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/lucinate-ai/lucinate/internal/config"
)

func TestFormatCost(t *testing.T) {
	tests := []struct {
		input float64
		want  string
	}{
		{0.0, "$0.0000"},
		{0.005, "$0.0050"},
		{0.01, "$0.01"},
		{1.50, "$1.50"},
		{24.13, "$24.13"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			got := formatCost(tt.input)
			if got != tt.want {
				t.Errorf("formatCost(%f) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestFormatStatsTable(t *testing.T) {
	m := &chatModel{
		stats: &sessionStats{
			inputTokens:       728,
			outputTokens:      70857,
			cacheRead:         28538316,
			cacheWrite:        3868238,
			totalCost:         24.13,
			inputCost:         0.002,
			outputCost:        1.06,
			cacheReadCost:     8.56,
			cacheWriteCost:    14.51,
			totalMessages:     100,
			userMessages:      45,
			assistantMessages: 55,
		},
	}

	table := m.formatStatsTable()

	for _, label := range []string{"Input", "Output", "Cache read", "Cache write", "Total", "User", "Assistant"} {
		if !strings.Contains(table, label) {
			t.Errorf("table should contain %q", label)
		}
	}
	if !strings.Contains(table, "28.5M") {
		t.Error("table should contain formatted cache read tokens")
	}
	if !strings.Contains(table, "24.13") {
		t.Error("table should contain total cost")
	}
}

func TestFormatTokens(t *testing.T) {
	tests := []struct {
		input int
		want  string
	}{
		{0, "0"},
		{500, "500"},
		{999, "999"},
		{1000, "1.0K"},
		{1500, "1.5K"},
		{32478, "32.5K"},
		{999999, "1000.0K"},
		{1000000, "1.0M"},
		{32478139, "32.5M"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			got := formatTokens(tt.input)
			if got != tt.want {
				t.Errorf("formatTokens(%d) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestWordWrap_ShortText(t *testing.T) {
	got := wordWrap("hello", 80)
	if got != "hello" {
		t.Errorf("got %q, want %q", got, "hello")
	}
}

func TestWordWrap_ZeroWidth(t *testing.T) {
	got := wordWrap("hello world", 0)
	if got != "hello world" {
		t.Errorf("got %q, want %q", got, "hello world")
	}
}

func TestWordWrap_NegativeWidth(t *testing.T) {
	got := wordWrap("hello world", -5)
	if got != "hello world" {
		t.Errorf("got %q, want %q", got, "hello world")
	}
}

func TestWordWrap_WrapsLongLine(t *testing.T) {
	got := wordWrap("the quick brown fox jumps", 15)
	if got == "the quick brown fox jumps" {
		t.Error("expected text to be wrapped")
	}
	if !strings.Contains(got, "\n") {
		t.Error("expected at least one newline")
	}
}

func TestWordWrap_PreservesExistingNewlines(t *testing.T) {
	got := wordWrap("line one\nline two", 80)
	if got != "line one\nline two" {
		t.Errorf("got %q", got)
	}
}

func TestWordWrap_PreservesTableLines(t *testing.T) {
	tableLine := "│ Input  │ 1.2K │ $0.01 │"
	got := wordWrap(tableLine, 10) // width much smaller than line
	if got != tableLine {
		t.Errorf("table line should pass through unchanged, got %q", got)
	}
}

func TestWordWrap_PreservesTableBorders(t *testing.T) {
	border := "┌────────┬────────┬────────┐"
	got := wordWrap(border, 10)
	if got != border {
		t.Errorf("table border should pass through unchanged, got %q", got)
	}
}

func TestWordWrap_MixedTableAndText(t *testing.T) {
	input := "Some header text that is long enough to wrap around\n│ Row │ Data │\nMore text here"
	got := wordWrap(input, 30)
	// Table line should be intact.
	if !strings.Contains(got, "│ Row │ Data │") {
		t.Error("table row should be preserved unchanged")
	}
	// Text should be wrapped.
	lines := strings.Split(got, "\n")
	for _, line := range lines {
		if strings.ContainsRune(line, '│') {
			continue // skip table lines
		}
		if len(line) > 30 {
			t.Errorf("non-table line should be wrapped, got %d chars: %q", len(line), line)
		}
	}
}

func TestWordWrap_HelpBodyKeepsLinesSeparateAndKeepsWords(t *testing.T) {
	const width = 80
	got := wordWrap(helpBody, width)

	// (b) no words dropped or reordered.
	gotWords := strings.Fields(got)
	wantWords := strings.Fields(helpBody)
	if strings.Join(gotWords, "\x00") != strings.Join(wantWords, "\x00") {
		t.Fatalf("word sequence changed:\n got %d words\nwant %d words", len(gotWords), len(wantWords))
	}

	// (a) every original line still starts its own wrapped line: the
	// cumulative word offsets are a subset of the output line boundaries.
	total := len(wantWords)
	orig := map[int]bool{}
	n := 0
	for _, line := range strings.Split(helpBody, "\n") {
		n += len(strings.Fields(line))
		orig[n] = true
	}
	outBounds := map[int]bool{}
	n = 0
	for _, line := range strings.Split(got, "\n") {
		n += len(strings.Fields(line))
		outBounds[n] = true
	}
	for off := range orig {
		if off == 0 || off == total {
			continue
		}
		if !outBounds[off] {
			t.Errorf("original line ending at word %d was merged into the next line", off)
		}
	}

	// Width is respected in display columns.
	for _, line := range strings.Split(got, "\n") {
		if w := displayWidth(line); w > width {
			t.Errorf("wrapped line is %d columns wide, want <= %d: %q", w, width, line)
		}
	}

	// The old bug's exact symptom: the long /export line glued onto /cron.
	if strings.Contains(got, "confirm)/export") {
		t.Error("/cron line was glued together with the /export line")
	}
}

func TestWordWrap_MeasuresDisplayColumnsNotBytes(t *testing.T) {
	// 27 display columns, but ~50 bytes: the byte-based wrapper wrapped it
	// even though it fits.
	line := "żółć żółć — gęślą jaźń żółć"
	if displayWidth(line) > 30 || len(line) <= 30 {
		t.Fatalf("test line is not the intended shape: width=%d bytes=%d", displayWidth(line), len(line))
	}
	if got := wordWrap(line, 30); got != line {
		t.Errorf("wordWrap wrapped a line that fits in display columns:\n%q", got)
	}

	// When it must wrap, every line still fits in display columns and no
	// words are lost.
	const narrow = 20
	got := wordWrap(line, narrow)
	lines := strings.Split(got, "\n")
	if len(lines) < 2 {
		t.Fatalf("expected the line to wrap at %d columns, got %q", narrow, got)
	}
	for _, l := range lines {
		if w := displayWidth(l); w > narrow {
			t.Errorf("line is %d display columns, want <= %d: %q", w, narrow, l)
		}
	}
	if strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(line), " ") {
		t.Errorf("words changed while wrapping: %q", got)
	}
}

func TestWordWrap_HardBreaksAnOverlongToken(t *testing.T) {
	token := "/home/hermes/.lucinate/transcripts/2026/11/04/session-20261103_235014_cf2e19-export.md"
	const width = 40
	got := wordWrap(token, width)
	lines := strings.Split(got, "\n")
	if len(lines) < 3 {
		t.Fatalf("expected the token to span at least 3 lines, got %q", got)
	}
	for _, line := range lines {
		if w := displayWidth(line); w > width {
			t.Errorf("hard-broken line is %d columns, want <= %d: %q", w, width, line)
		}
	}
	// Nothing inserted, nothing lost: dropping the inserted newlines must
	// reproduce the token byte for byte.
	if reassembled := strings.ReplaceAll(got, "\n", ""); reassembled != token {
		t.Errorf("hard break altered the token:\n got %q\nwant %q", reassembled, token)
	}
}

func TestIndentMultiline(t *testing.T) {
	got := indentMultiline("first\nsecond\nthird", "      ")
	want := "first\n      second\n      third"
	if got != want {
		t.Errorf("indentMultiline() = %q, want %q", got, want)
	}
}

func TestIsTableLine(t *testing.T) {
	tests := []struct {
		line string
		want bool
	}{
		{"│ Input │ 1.2K │", true},
		{"───────────────", true},
		{"┌──────┬──────┐", true},
		{"plain text", false},
		{"  /review — Code review", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			if got := isTableLine(tt.line); got != tt.want {
				t.Errorf("isTableLine(%q) = %v, want %v", tt.line, got, tt.want)
			}
		})
	}
}

func TestPrefixWidth_AlignedBetweenUserAndAgent(t *testing.T) {
	tests := []struct {
		agentName string
		wantWidth int
	}{
		{"ai", 5},
		{"main", 6},
		{"claude", 8},
		{"You", 5},
		{"longagent", 11},
	}

	for _, tt := range tests {
		t.Run(tt.agentName, func(t *testing.T) {
			m := &chatModel{agentName: tt.agentName}
			if got := m.prefixWidth(); got != tt.wantWidth {
				t.Errorf("prefixWidth() = %d, want %d", got, tt.wantWidth)
			}
		})
	}
}

func TestPrefixLabel_UsesAlignedTrailingPadding(t *testing.T) {
	m := &chatModel{agentName: "claude"}

	if got := m.prefixLabel("You"); got != "You:    " {
		t.Errorf("prefixLabel(You) = %q, want %q", got, "You:    ")
	}
	if got := m.prefixLabel("claude"); got != "claude: " {
		t.Errorf("prefixLabel(claude) = %q, want %q", got, "claude: ")
	}
}

func TestUpdateViewport_BottomAnchoring(t *testing.T) {
	vp := viewport.New()
	vp.SetWidth(80)
	vp.SetHeight(20)
	m := &chatModel{
		viewport:  vp,
		width:     80,
		agentName: "test",
		messages: []chatMessage{
			{role: "user", content: "hi"},
			{role: "assistant", content: "hello"},
		},
	}

	m.updateViewport()

	if len(m.viewport.View()) == 0 {
		t.Error("viewport content should not be empty")
	}
}

func TestUpdateViewport_HistoryLoadingPlaceholder(t *testing.T) {
	vp := viewport.New()
	vp.SetWidth(80)
	vp.SetHeight(20)
	m := &chatModel{
		viewport:       vp,
		width:          80,
		agentName:      "test",
		historyLoading: true,
	}

	m.updateViewport()

	view := ansi.Strip(m.viewport.View())
	if !strings.Contains(view, "Loading conversation history") {
		t.Errorf("viewport should show loading placeholder while historyLoading is true; got %q", view)
	}

	m.historyLoading = false
	m.updateViewport()

	view = ansi.Strip(m.viewport.View())
	if strings.Contains(view, "Loading conversation history") {
		t.Errorf("placeholder should disappear once historyLoading is cleared; got %q", view)
	}
}

func TestUpdateViewport_EmptyHistoryShowsHint(t *testing.T) {
	vp := viewport.New()
	vp.SetWidth(80)
	vp.SetHeight(20)
	m := &chatModel{
		viewport:       vp,
		width:          80,
		agentName:      "test",
		historyLoading: false,
	}

	m.updateViewport()

	view := ansi.Strip(m.viewport.View())
	if !strings.Contains(view, "No conversation history for this session.") {
		t.Errorf("viewport should show empty-state hint when history finished loading with no messages; got %q", view)
	}
}

func TestUpdateViewport_PlaceholderYieldsToPendingMessage(t *testing.T) {
	vp := viewport.New()
	vp.SetWidth(80)
	vp.SetHeight(20)
	m := &chatModel{
		viewport:        vp,
		width:           80,
		agentName:       "test",
		historyLoading:  true,
		pendingMessages: []string{"queued before history loaded"},
	}

	m.updateViewport()

	// The loading placeholder is suppressed while a message is queued...
	view := ansi.Strip(m.viewport.View())
	if strings.Contains(view, "Loading conversation history") {
		t.Errorf("placeholder should yield to a queued message; got %q", view)
	}
	// ...and the queued message renders in the footer, not the transcript.
	if strings.Contains(view, "queued before history loaded") {
		t.Errorf("queued message should render in the footer, not the viewport; got %q", view)
	}
	footer := ansi.Strip(m.renderPendingMessages())
	if !strings.Contains(footer, "queued before history loaded") {
		t.Errorf("queued message should render in the pending footer; got %q", footer)
	}
}

// The queued-message footer shows each not-yet-sent message; empty queue → "".
func TestRenderPendingMessages(t *testing.T) {
	m := &chatModel{width: 80, agentName: "test"}
	if got := m.renderPendingMessages(); got != "" {
		t.Errorf("empty queue should render nothing, got %q", got)
	}

	m.pendingMessages = []string{"first queued", "second queued"}
	footer := ansi.Strip(m.renderPendingMessages())
	if !strings.Contains(footer, "first queued") || !strings.Contains(footer, "second queued") {
		t.Errorf("footer should list every queued message, got %q", footer)
	}
	// A text marker survives terminals that drop Faint/italic, where a
	// queued message otherwise looks identical to a sent one.
	if !strings.Contains(footer, "You (queued):") {
		t.Errorf("queued prefix should be textual, got %q", footer)
	}
	if h := m.pendingHeight(); h < 2 {
		t.Errorf("two queued messages should reserve at least 2 rows, got %d", h)
	}
}

func TestUpdateViewport_PreservesScrollWhenUserScrolledUp(t *testing.T) {
	vp := viewport.New()
	vp.SetWidth(80)
	vp.SetHeight(5)
	m := &chatModel{
		viewport:  vp,
		width:     80,
		agentName: "main",
	}
	for i := 0; i < 30; i++ {
		m.messages = append(m.messages, chatMessage{role: "user", content: "filler line"})
	}
	m.messages = append(m.messages, chatMessage{role: "assistant", streaming: true, awaitingDelta: true})
	m.updateViewport()

	m.viewport.SetYOffset(0)
	if m.viewport.AtBottom() {
		t.Fatalf("precondition: viewport should not be at bottom after scrolling up")
	}
	scrolledOffset := m.viewport.YOffset()

	last := &m.messages[len(m.messages)-1]
	last.content = "incoming delta text"
	last.awaitingDelta = false
	m.updateViewport()

	if got := m.viewport.YOffset(); got != scrolledOffset {
		t.Errorf("scroll position should be preserved while user is scrolled up: got YOffset=%d, want %d", got, scrolledOffset)
	}
}

func TestUpdate_MouseWheelScrollSurvivesStreamingDeltas(t *testing.T) {
	m := newChatModel(nil, "main", "", "test", "", config.DefaultPreferences(), false, "", "", false)
	m.viewport = viewport.New()
	m.width = 80
	m.height = 30
	m.viewport.SetWidth(80)
	m.viewport.SetHeight(5)
	for i := 0; i < 30; i++ {
		m.messages = append(m.messages, chatMessage{role: "user", content: "filler line"})
	}
	m.messages = append(m.messages, chatMessage{role: "assistant", streaming: true, awaitingDelta: true})
	m.updateViewport()

	if !m.viewport.AtBottom() {
		t.Fatalf("precondition: should start pinned at bottom")
	}

	wheelUp := tea.MouseWheelMsg{Button: tea.MouseWheelUp}
	m, _ = m.Update(wheelUp)
	if m.viewport.AtBottom() {
		t.Fatalf("after MouseWheelUp the viewport should no longer be at bottom; YOffset=%d", m.viewport.YOffset())
	}
	scrolledOffset := m.viewport.YOffset()

	last := &m.messages[len(m.messages)-1]
	for i, deltaText := range []string{"a", "a b", "a b c", "a b c d"} {
		last.content = deltaText
		last.awaitingDelta = false
		m.updateViewport()
		if got := m.viewport.YOffset(); got != scrolledOffset {
			t.Errorf("delta %d (%q): YOffset=%d, want %d (user should remain scrolled up)", i, deltaText, got, scrolledOffset)
		}
	}

	tick := spinnerTickMsg{}
	m.spinnerTicking = true
	m, _ = m.Update(tick)
	if got := m.viewport.YOffset(); got != scrolledOffset {
		t.Errorf("spinner tick reset scroll: YOffset=%d, want %d", got, scrolledOffset)
	}
}

func TestUpdateViewport_FollowsBottomWhenPinned(t *testing.T) {
	vp := viewport.New()
	vp.SetWidth(80)
	vp.SetHeight(5)
	m := &chatModel{
		viewport:  vp,
		width:     80,
		agentName: "main",
	}
	for i := 0; i < 30; i++ {
		m.messages = append(m.messages, chatMessage{role: "user", content: "filler line"})
	}
	m.messages = append(m.messages, chatMessage{role: "assistant", streaming: true, awaitingDelta: true})
	m.updateViewport()

	if !m.viewport.AtBottom() {
		t.Fatalf("precondition: viewport should be at bottom after initial render")
	}

	last := &m.messages[len(m.messages)-1]
	last.content = strings.Repeat("delta line\n", 10)
	last.awaitingDelta = false
	m.updateViewport()

	if !m.viewport.AtBottom() {
		t.Errorf("viewport should follow new content to bottom when user was pinned at bottom")
	}
}

func TestUpdateViewport_IndentsWrappedContentAfterPrefix(t *testing.T) {
	vp := viewport.New()
	vp.SetWidth(80)
	vp.SetHeight(20)
	m := &chatModel{
		viewport:  vp,
		width:     80,
		agentName: "main",
		messages: []chatMessage{
			{role: "user", content: strings.Repeat("alpha ", 20) + "gamma"},
			{role: "assistant", content: "line one\nline two", rendered: true},
		},
	}

	m.updateViewport()
	view := ansi.Strip(m.viewport.View())

	if !strings.Contains(view, "You:  alpha") {
		t.Fatalf("expected first user line with prefix, got %q", view)
	}
	if !strings.Contains(view, "\n      ") {
		t.Fatalf("expected wrapped user continuation to be indented, got %q", view)
	}
	if !strings.Contains(view, "main: line one") {
		t.Fatalf("expected first assistant line with prefix, got %q", view)
	}
	if !strings.Contains(view, "\n      line two") {
		t.Fatalf("expected assistant continuation to be indented, got %q", view)
	}
}

func TestUpdateViewport_NarrowLayoutStacksPrefixAboveBody(t *testing.T) {
	vp := viewport.New()
	vp.SetWidth(20)
	vp.SetHeight(20)
	m := &chatModel{
		viewport:  vp,
		width:     20,
		agentName: "main",
		messages: []chatMessage{
			{role: "user", content: "alpha beta gamma"},
			{role: "assistant", content: "line one\nline two", rendered: true},
		},
	}

	m.updateViewport()
	// Strip ANSI and right-trim each viewport line so we can match logical
	// content without the viewport's per-line trailing-space padding.
	lines := strings.Split(ansi.Strip(m.viewport.View()), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	view := strings.Join(lines, "\n")

	if !strings.Contains(view, "You:\nalpha beta gamma") {
		t.Fatalf("expected stacked user prefix above body, got %q", view)
	}
	if !strings.Contains(view, "main:\nline one\nline two") {
		t.Fatalf("expected stacked assistant prefix above body, got %q", view)
	}
}

func TestStripLeadingSpacesPerLine(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "  hello\n  world", "hello\nworld"},
		{"no_leading", "hello\nworld", "hello\nworld"},
		{"ansi_then_spaces", "\x1b[0m  hello\n\x1b[31m  world\x1b[0m", "\x1b[0mhello\n\x1b[31mworld\x1b[0m"},
		{"interior_spaces_preserved", "  a b\n  c d", "a b\nc d"},
		{"empty_lines", "\n  hi\n", "\nhi\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stripLeadingSpacesPerLine(tt.in); got != tt.want {
				t.Errorf("stripLeadingSpacesPerLine(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestFormatSeparatorLabel(t *testing.T) {
	now := time.Date(2026, 4, 29, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		ts   time.Time
		zero bool // pass ms=0 instead of ts
		want string
	}{
		{"missing", time.Time{}, true, ""},
		{"today", time.Date(2026, 4, 29, 8, 30, 0, 0, time.UTC), false, "08:30"},
		{"yesterday", time.Date(2026, 4, 28, 22, 5, 0, 0, time.UTC), false, "Yesterday 22:05"},
		{"earlier_this_year", time.Date(2026, 1, 12, 14, 0, 0, 0, time.UTC), false, "12 Jan 14:00"},
		{"prior_year", time.Date(2025, 12, 31, 23, 59, 0, 0, time.UTC), false, "31 Dec 2025 23:59"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ms int64
			if !tt.zero {
				ms = tt.ts.UnixMilli()
			}
			got := formatSeparatorLabel(ms, now)
			if got != tt.want {
				t.Errorf("formatSeparatorLabel(%s) = %q, want %q", tt.name, got, tt.want)
			}
		})
	}
}

func TestBuildSeparator(t *testing.T) {
	tests := []struct {
		name  string
		width int
		label string
		want  string
	}{
		{"plain", 10, "", "──────────"},
		{"centred_label", 13, "08:30", "─── 08:30 ───"},
		{"odd_padding", 12, "08:30", "── 08:30 ───"},
		{"label_too_wide", 5, "08:30", "─────"},
		{"zero_width", 0, "08:30", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildSeparator(tt.width, tt.label)
			if got != tt.want {
				t.Errorf("buildSeparator(%d, %q) = %q, want %q", tt.width, tt.label, got, tt.want)
			}
		})
	}
}

func TestLastTimestampMs(t *testing.T) {
	msgs := []chatMessage{
		{role: "user", timestampMs: 100},
		{role: "assistant", timestampMs: 200},
		{role: "user"},
	}
	if got := lastTimestampMs(msgs); got != 200 {
		t.Errorf("lastTimestampMs() = %d, want 200", got)
	}
	if got := lastTimestampMs(nil); got != 0 {
		t.Errorf("lastTimestampMs(nil) = %d, want 0", got)
	}
}

// While the turn is in flight the strip lists each tool; a running one
// animates on the shared spinner frame and shows its argument summary.
func TestRenderToolActivity_ExpandedRunning(t *testing.T) {
	m := &chatModel{
		width:   80,
		sending: true,
		activeTools: []toolActivity{
			{name: "search", callID: "tc1", argsLine: `query="hello"`, state: "running"},
		},
	}
	view := ansi.Strip(m.renderToolActivity())
	if !strings.Contains(view, "search") {
		t.Errorf("strip missing tool name: %q", view)
	}
	if !strings.Contains(view, `query="hello"`) {
		t.Errorf("strip missing args summary: %q", view)
	}
	if !strings.Contains(view, spinnerFrames[0]) {
		t.Errorf("running entry should render the spinner frame, got: %q", view)
	}
}

// A resolved tool shows a static ✓ while the turn is still in flight.
func TestRenderToolActivity_ExpandedSuccess(t *testing.T) {
	m := &chatModel{
		width:   80,
		sending: true,
		activeTools: []toolActivity{
			{name: "search", callID: "tc1", state: "success"},
		},
	}
	view := ansi.Strip(m.renderToolActivity())
	if !strings.Contains(view, "✓") {
		t.Errorf("success entry should render ✓, got: %q", view)
	}
	if !strings.Contains(view, "search") {
		t.Errorf("strip missing tool name: %q", view)
	}
}

// A failed tool renders ✖ and carries its one-line error detail.
func TestRenderToolActivity_ExpandedError(t *testing.T) {
	m := &chatModel{
		width:   80,
		sending: true,
		activeTools: []toolActivity{
			{name: "read", callID: "tc1", state: "error", errText: "file not found"},
		},
	}
	view := ansi.Strip(m.renderToolActivity())
	if !strings.Contains(view, "✖") {
		t.Errorf("error entry should render ✖, got: %q", view)
	}
	if !strings.Contains(view, "file not found") {
		t.Errorf("error entry should include error detail, got: %q", view)
	}
}

// Once the turn is idle and every tool resolved, the strip collapses to a
// single summary line grouping calls by name with counts.
func TestRenderToolActivity_SummaryOnCompletion(t *testing.T) {
	m := &chatModel{
		width:   80,
		sending: false,
		activeTools: []toolActivity{
			{name: "search", callID: "t1", state: "success"},
			{name: "search", callID: "t2", state: "success"},
			{name: "read", callID: "t3", state: "success"},
		},
	}
	view := ansi.Strip(m.renderToolActivity())
	if !strings.Contains(view, "✓ called") {
		t.Errorf("summary should start with '✓ called', got: %q", view)
	}
	if !strings.Contains(view, "search ×2") {
		t.Errorf("summary should group repeated calls, got: %q", view)
	}
	if !strings.Contains(view, "read") {
		t.Errorf("summary should list each distinct tool, got: %q", view)
	}
}

// A failed call in a completed turn flips the summary glyph to ✖ and tallies
// the failure alongside the count.
func TestRenderToolActivity_SummaryWithFailure(t *testing.T) {
	m := &chatModel{
		width:   80,
		sending: false,
		activeTools: []toolActivity{
			{name: "fetch", callID: "t1", state: "success"},
			{name: "fetch", callID: "t2", state: "error", errText: "boom"},
		},
	}
	view := ansi.Strip(m.renderToolActivity())
	if !strings.Contains(view, "✖ called") {
		t.Errorf("summary with a failure should use ✖, got: %q", view)
	}
	if !strings.Contains(view, "fetch ×2 (1 failed)") {
		t.Errorf("summary should tally failures, got: %q", view)
	}
}

// When more tools ran than the strip can show, the oldest fold into a single
// "…N earlier" line so the newest (still running) stay visible.
func TestRenderToolActivity_ExpandedOverflow(t *testing.T) {
	var tools []toolActivity
	for i := 0; i < maxToolStripRows+3; i++ {
		tools = append(tools, toolActivity{name: fmt.Sprintf("t%d", i), state: "success"})
	}
	tools[len(tools)-1].state = "running"
	m := &chatModel{width: 80, sending: true, activeTools: tools}
	view := ansi.Strip(m.renderToolActivity())
	if lines := strings.Count(view, "\n") + 1; lines > maxToolStripRows {
		t.Errorf("strip rendered %d rows, want ≤ %d", lines, maxToolStripRows)
	}
	if !strings.Contains(view, "earlier") {
		t.Errorf("overflow strip should show an '…N earlier' line, got: %q", view)
	}
	if !strings.Contains(view, fmt.Sprintf("t%d", len(tools)-1)) {
		t.Errorf("newest tool should stay visible, got: %q", view)
	}
}

// No tools this turn → no strip.
func TestRenderToolActivity_Empty(t *testing.T) {
	m := &chatModel{width: 80}
	if got := m.renderToolActivity(); got != "" {
		t.Errorf("empty strip should render nothing, got: %q", got)
	}
}

// Info notifications ("copied … to clipboard") pin to the top below the
// header; error notifications drop to the very bottom below the queued
// footer. This pins the full region order end-to-end through View().
func TestView_NotificationPlacement(t *testing.T) {
	m := newChatModel(newFakeBackend(), "s", "a", "agent", "", config.DefaultPreferences(), false, "", "", false)
	m.setSize(80, 24)
	m.historyLoading = false
	m.messages = []chatMessage{{role: "user", content: "TRANSCRIPT_MARKER"}}
	m.pendingMessages = []string{"QUEUED_MARKER"}
	m.notify("COPIED_MARKER")
	m.notifyError("ERROR_MARKER")
	m.updateViewport()

	view := ansi.Strip(m.View())
	idx := map[string]int{
		"info":       strings.Index(view, "COPIED_MARKER"),
		"transcript": strings.Index(view, "TRANSCRIPT_MARKER"),
		"queued":     strings.Index(view, "QUEUED_MARKER"),
		"error":      strings.Index(view, "ERROR_MARKER"),
	}
	for name, i := range idx {
		if i < 0 {
			t.Fatalf("%s marker not found in view:\n%s", name, view)
		}
	}
	// Info pinned above the transcript; error below the transcript and below
	// the queued footer; queued footer between the transcript and the error.
	if idx["info"] >= idx["transcript"] {
		t.Errorf("info notification should render above the transcript (info=%d, transcript=%d)", idx["info"], idx["transcript"])
	}
	if idx["queued"] <= idx["transcript"] || idx["queued"] >= idx["error"] {
		t.Errorf("queued footer should sit between transcript and error (transcript=%d, queued=%d, error=%d)", idx["transcript"], idx["queued"], idx["error"])
	}
	if idx["error"] <= idx["queued"] {
		t.Errorf("error notification should be the bottommost region, below the queued footer (queued=%d, error=%d)", idx["queued"], idx["error"])
	}
}

// The navigation-confirm prompt must render as a band directly above the
// input — the bottommost content region — not as a top-of-screen info
// notification, so the y/n question sits where the user's answer is typed.
func TestView_NavConfirmPlacement(t *testing.T) {
	m := newChatModel(newFakeBackend(), "s", "a", "agent", "", config.DefaultPreferences(), false, "", "", false)
	m.setSize(80, 24)
	m.historyLoading = false
	m.messages = []chatMessage{{role: "user", content: "TRANSCRIPT_MARKER"}}
	m.pendingMessages = []string{"QUEUED_MARKER"}
	m.notify("COPIED_MARKER")
	m.notifyError("ERROR_MARKER")
	m.pendingNavConfirm = &pendingNavConfirm{prompt: "NAVCONFIRM_MARKER"}
	m.updateViewport()
	m.applyLayout()

	view := ansi.Strip(m.View())
	idx := map[string]int{
		"info":       strings.Index(view, "COPIED_MARKER"),
		"transcript": strings.Index(view, "TRANSCRIPT_MARKER"),
		"queued":     strings.Index(view, "QUEUED_MARKER"),
		"error":      strings.Index(view, "ERROR_MARKER"),
		"navconfirm": strings.Index(view, "NAVCONFIRM_MARKER"),
	}
	for name, i := range idx {
		if i < 0 {
			t.Fatalf("%s marker not found in view:\n%s", name, view)
		}
	}
	// The prompt sits below the transcript (not pinned to the top like an
	// info notification) and below the queued footer and error band — it is
	// the last region before the input.
	if idx["navconfirm"] <= idx["transcript"] {
		t.Errorf("nav-confirm prompt should render below the transcript, not at the top (transcript=%d, navconfirm=%d)", idx["transcript"], idx["navconfirm"])
	}
	if idx["navconfirm"] <= idx["queued"] || idx["navconfirm"] <= idx["error"] {
		t.Errorf("nav-confirm prompt should be the bottommost region, below the queued footer and error band (queued=%d, error=%d, navconfirm=%d)", idx["queued"], idx["error"], idx["navconfirm"])
	}
}

func TestNarrowLayout_Threshold(t *testing.T) {
	tests := []struct {
		name       string
		agentName  string
		width      int
		wantNarrow bool
	}{
		{"wide_short_agent", "main", 100, false},
		{"narrow_short_agent", "main", 30, true},
		{"boundary_short_agent_narrow", "main", 69, true},
		{"boundary_short_agent_wide", "main", 70, false},
		{"wide_long_agent", "longagentname", 100, false},
		{"narrow_long_agent", "longagentname", 70, true},
		{"zero_width", "main", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &chatModel{agentName: tt.agentName, width: tt.width}
			if got := m.narrowLayout(); got != tt.wantNarrow {
				t.Errorf("narrowLayout() width=%d agent=%q = %v, want %v",
					tt.width, tt.agentName, got, tt.wantNarrow)
			}
		})
	}
}

// The header's token block used to vanish entirely when it did not fit —
// a byte-based padding check dropped the whole right side. It must degrade
// (full → compact → percentage) and keep the title inside the width.
func TestChatHeader_DegradesTokenBlockInsteadOfDroppingIt(t *testing.T) {
	m := chatModel{
		width:         120,
		agentName:     "scout",
		contextWindow: 200_000,
		promptTokens:  12_000,
		stats:         &sessionStats{totalCost: 0.42},
		prefs:         config.Preferences{ShowCostEstimate: true},
	}

	full := ansi.Strip(m.headerView())
	if !strings.Contains(full, "tokens:") || !strings.Contains(full, "$0.42") {
		t.Fatalf("wide header should show the full token block, got %q", full)
	}

	m.width = 40
	compact := ansi.Strip(m.headerView())
	if strings.Contains(compact, "tokens:") {
		t.Errorf("narrow header should use the compact form, got %q", compact)
	}
	if !strings.Contains(compact, "12k/200k") || !strings.Contains(compact, "$0.42") {
		t.Errorf("compact form lost the numbers, got %q", compact)
	}

	m.width = 30
	pct := ansi.Strip(m.headerView())
	if !strings.Contains(pct, "6%") {
		t.Errorf("narrowest fitting form should keep the percentage, got %q", pct)
	}
	if strings.Contains(pct, "$") {
		t.Errorf("percentage form should not keep the cost, got %q", pct)
	}

	m.width = 20
	tiny := m.headerView()
	for _, line := range strings.Split(tiny, "\n") {
		if w := ansi.StringWidth(line); w > 20 {
			t.Errorf("header line is %d columns at width 20: %q", w, ansi.Strip(line))
		}
	}
	if !strings.Contains(ansi.Strip(tiny), "6%") {
		t.Errorf("token percentage was dropped even though it fits, got %q", ansi.Strip(tiny))
	}
}

// The cost estimate is opt-in: with the preference off (the default) the
// right-hand block keeps the token counts and percentage, but no $ figure
// appears in any of the degrade variants.
func TestChatHeader_CostEstimateHiddenByDefault(t *testing.T) {
	m := chatModel{
		width:         120,
		agentName:     "scout",
		contextWindow: 200_000,
		promptTokens:  12_000,
		stats:         &sessionStats{totalCost: 0.42},
	}

	full := ansi.Strip(m.headerView())
	if !strings.Contains(full, "tokens:") || !strings.Contains(full, "6%") {
		t.Fatalf("header should keep the token block, got %q", full)
	}
	if strings.Contains(full, "$") {
		t.Errorf("cost figure should be hidden by default, got %q", full)
	}

	m.width = 40
	compact := ansi.Strip(m.headerView())
	if strings.Contains(compact, "$") {
		t.Errorf("compact form should not carry the cost, got %q", compact)
	}
	if !strings.Contains(compact, "12k/200k") {
		t.Errorf("compact form lost the numbers, got %q", compact)
	}
}

// The token+cache fallback layout (no context window known yet) hides the
// cost by default and keeps it when the preference is enabled.
func TestChatHeader_FallbackLayoutRespectsCostSetting(t *testing.T) {
	m := chatModel{
		width:     120,
		agentName: "scout",
		stats:     &sessionStats{inputTokens: 1000, outputTokens: 500, cacheRead: 2300, totalCost: 0.42},
	}

	hidden := ansi.Strip(m.headerView())
	if strings.Contains(hidden, "$") {
		t.Errorf("fallback layout should hide the cost by default, got %q", hidden)
	}
	if !strings.Contains(hidden, "cached") {
		t.Errorf("fallback layout should keep the token block, got %q", hidden)
	}

	m.prefs = config.Preferences{ShowCostEstimate: true}
	shown := ansi.Strip(m.headerView())
	if !strings.Contains(shown, "$0.42") {
		t.Errorf("fallback layout should show the cost when enabled, got %q", shown)
	}
}
