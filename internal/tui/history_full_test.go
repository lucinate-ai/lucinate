package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

// cappingBackend serves a scripted history and answers chat.message.get from
// a map of whole entries.
type cappingBackend struct {
	*fakeBackend

	mu       sync.Mutex
	whole    map[string]string // message id → whole entry JSON
	reasons  map[string]string // message id → unavailableReason
	err      error
	calls    []string
	inFlight int
	peak     int
	delay    time.Duration
}

func (c *cappingBackend) ChatMessageGet(_ context.Context, sessionKey, sessionID, messageID string) (*backend.ChatMessageResult, error) {
	c.mu.Lock()
	c.calls = append(c.calls, sessionKey+"/"+sessionID+"/"+messageID)
	c.inFlight++
	c.peak = max(c.peak, c.inFlight)
	err, reason, whole := c.err, c.reasons[messageID], c.whole[messageID]
	c.mu.Unlock()
	time.Sleep(c.delay)
	c.mu.Lock()
	c.inFlight--
	c.mu.Unlock()
	switch {
	case err != nil:
		return nil, err
	case reason != "":
		return &backend.ChatMessageResult{UnavailableReason: reason}, nil
	}
	return &backend.ChatMessageResult{OK: true, Message: json.RawMessage(whole)}, nil
}

func newCappingBackend(history ...string) *cappingBackend {
	fb := newFakeBackend()
	fb.chatHistoryHook = func(context.Context, string, int) (json.RawMessage, error) {
		return json.RawMessage(`{"sessionId":"sid","messages":[` + strings.Join(history, ",") + `]}`), nil
	}
	return &cappingBackend{fakeBackend: fb, whole: map[string]string{}, reasons: map[string]string{}}
}

func entry(role, id, text string) string {
	meta := map[string]any{"id": id}
	if strings.HasSuffix(text, gatewayTruncatedMarker) || text == gatewayOversizedMessage {
		meta["truncated"] = true
		meta["reason"] = "display-cap"
	}
	raw, _ := json.Marshal(map[string]any{
		"role":       role,
		"content":    []chatContentBlock{{Type: "text", Text: text}},
		"__openclaw": meta,
	})
	return string(raw)
}

// longMessage returns a whole message and the preview history would carry.
func longMessage(label string) (whole, preview string) {
	whole = label + " starts " + strings.Repeat("and goes on ", 40) + label + " ends"
	return whole, whole[:100] + gatewayTruncatedMarker
}

func fetchAll(t *testing.T, b backend.Backend, cache *fullMessageCache) []chatMessage {
	t.Helper()
	msgs, err := fetchHistory(b, "sess", nil, 50, cache)
	if err != nil {
		t.Fatalf("fetchHistory: %v", err)
	}
	return msgs
}

func contents(msgs []chatMessage) []string {
	var out []string
	for _, m := range msgs {
		out = append(out, m.role+": "+m.content)
	}
	return out
}

func assertContents(t *testing.T, got []chatMessage, want ...string) {
	t.Helper()
	if g := contents(got); fmt.Sprintf("%q", g) != fmt.Sprintf("%q", want) {
		t.Errorf("messages =\n%q\nwant\n%q", g, want)
	}
}

func TestFetchHistory_CappedMessagesFetchedWholeAndCached(t *testing.T) {
	question, questionPreview := longMessage("question")
	answer, answerPreview := longMessage("answer")
	b := newCappingBackend(entry("user", "u1", questionPreview), entry("assistant", "a1", answerPreview))
	// The gateway sends user content as a plain string.
	b.whole["u1"] = fmt.Sprintf(`{"role":"user","content":%q}`, question)
	b.whole["a1"] = entry("assistant", "a1", answer)
	cache := &fullMessageCache{}

	for range 2 {
		assertContents(t, fetchAll(t, b, cache), "user: "+question, "assistant: "+answer)
	}
	if len(b.calls) != 2 {
		t.Errorf("calls = %v, want one per message", b.calls)
	}
	for _, call := range b.calls {
		if !strings.HasPrefix(call, "sess/sid/") {
			t.Errorf("call %q did not carry session key and id", call)
		}
	}
}

func TestFetchHistory_UnavailableKeepsMarkedPreview(t *testing.T) {
	whole, preview := longMessage("answer")
	body := strings.TrimSuffix(preview, gatewayTruncatedMarker)
	tests := []struct {
		name      string
		setup     func(*cappingBackend)
		marker    string
		wantCalls int // after two loads
	}{
		{"oversized", func(b *cappingBackend) { b.reasons["a1"] = "oversized" }, truncatedTooLargeMarker, 1},
		{"not found", func(b *cappingBackend) { b.reasons["a1"] = "not_found" }, truncatedUnavailableMarker, 1},
		{"request failed", func(b *cappingBackend) { b.err = errors.New("boom") }, truncatedLoadFailedMarker, 2},
		{"shorter answer", func(b *cappingBackend) { b.whole["a1"] = entry("assistant", "a1", whole[:20]) }, truncatedUnavailableMarker, 1},
		{"no message", func(b *cappingBackend) {}, truncatedUnavailableMarker, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newCappingBackend(entry("assistant", "a1", preview))
			tt.setup(b)
			cache := &fullMessageCache{}
			for range 2 {
				msgs := fetchAll(t, b, cache)
				assertContents(t, msgs, "assistant: "+body+tt.marker)
				if len(msgs) == 1 && !msgs[0].capped {
					t.Error("preview not marked capped")
				}
			}
			if len(b.calls) != tt.wantCalls {
				t.Errorf("calls = %d, want %d", len(b.calls), tt.wantCalls)
			}
		})
	}
}

func TestFetchHistory_UserPreviewStrippedToNothingKeepsMarkedRow(t *testing.T) {
	// The cap cut the envelope's end, so stripping removes everything.
	b := newCappingBackend(entry("user", "u1", internalContextBegin+"\nplumbing"+gatewayTruncatedMarker))
	b.err = errors.New("boom")
	assertContents(t, fetchAll(t, b, nil), "user: "+strings.TrimPrefix(truncatedLoadFailedMarker, "\n"))
}

func TestFetchHistory_OnlyTextCapsAreFetched(t *testing.T) {
	b := newCappingBackend(
		`{"role":"assistant","content":"short","__openclaw":{"id":"a1","truncated":true,"truncatedField":"details"}}`,
		`{"role":"assistant","content":"brief","__openclaw":{"id":"a2","truncated":true,"truncatedField":"activity"}}`,
		`{"role":"assistant","content":"odd","__openclaw":"not an object"}`,
	)
	assertContents(t, fetchAll(t, b, nil), "assistant: short", "assistant: brief", "assistant: odd")
	if len(b.calls) != 0 {
		t.Errorf("calls = %v, want none", b.calls)
	}
}

func TestFetchHistory_BoundsConcurrentFetches(t *testing.T) {
	var history []string
	_, preview := longMessage("answer")
	for i := range 12 {
		history = append(history, entry("assistant", fmt.Sprintf("a%d", i), preview))
	}
	b := newCappingBackend(history...)
	b.delay = 20 * time.Millisecond
	fetchAll(t, b, nil)
	if len(b.calls) != 12 || b.peak != fullMessageConcurrency {
		t.Errorf("calls = %d, peak = %d; want 12 and %d", len(b.calls), b.peak, fullMessageConcurrency)
	}
}

// refresh loads history from b and merges it the way the post-turn refresh
// does, with every row already on screen belonging to finished turns.
func refresh(t *testing.T, m *chatModel, b *cappingBackend) {
	t.Helper()
	m.backend = b
	boundary := m.bumpGen()
	*m, _ = m.Update(m.refreshHistoryAt(boundary)())
}

func screenWith(rows ...chatMessage) *chatModel {
	m := newTestChatModel()
	m.fullMessages = &fullMessageCache{}
	for _, row := range rows {
		m.appendMessage(row)
	}
	return m
}

func TestHistoryRefresh_NeverShortensStreamedReply(t *testing.T) {
	withTempDataDir(t)
	whole, preview := longMessage("answer")
	b := newCappingBackend(entry("user", "u1", "tell me"), entry("assistant", "a1", preview))
	b.err = errors.New("boom")
	m := screenWith(chatMessage{role: "user", content: "tell me"}, chatMessage{role: "assistant", content: whole})
	rec, err := newTranscriptRecorder("sess", "test", "model", "conn", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	m.recorder = rec

	refresh(t, m, b)
	refresh(t, m, b)

	assertContents(t, m.messages, "user: tell me", "assistant: "+whole)
	m.stopRecording()
	body, err := os.ReadFile(rec.path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), whole) || strings.Contains(string(body), "truncated") {
		t.Errorf("recording should hold the streamed reply:\n%s", body)
	}
}

func TestHistoryRefresh_LeavesScreenWhenPreviewCannotBeTaken(t *testing.T) {
	whole, preview := longMessage("capped")
	tests := []struct {
		name     string
		replies  []string // history's assistant entries for the one streamed turn
		streamed string
	}{
		{"split turn, last entry capped", []string{"First part.", preview}, "First part.\n\n" + whole},
		{"split turn, first entry capped", []string{preview, "Last part."}, whole + "\n\nLast part."},
		{"placeholder", []string{gatewayOversizedMessage}, whole},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			history := []string{entry("user", "u1", "go")}
			for i, reply := range tt.replies {
				history = append(history, entry("assistant", fmt.Sprintf("a%d", i), reply))
			}
			b := newCappingBackend(history...)
			b.err = errors.New("boom")
			m := screenWith(chatMessage{role: "user", content: "go"}, chatMessage{role: "assistant", content: tt.streamed})

			refresh(t, m, b)

			assertContents(t, m.messages, "user: go", "assistant: "+tt.streamed)
		})
	}
}

func TestHistoryRefresh_PlaceholderAlreadyShownDoesNotBlock(t *testing.T) {
	placeholder := entry("assistant", "a1", gatewayOversizedMessage)
	b := newCappingBackend(placeholder, entry("user", "u2", "next"), entry("assistant", "a2", "Done."))
	b.reasons["a1"] = "oversized"
	m := screenWith(
		chatMessage{role: "assistant", content: gatewayOversizedMessage},
		chatMessage{role: "user", content: "next"},
		chatMessage{role: "assistant", content: "Done, as streamed."},
	)

	refresh(t, m, b)

	assertContents(t, m.messages, "assistant: "+gatewayOversizedMessage, "user: next", "assistant: Done.")
}

func TestHistoryRefresh_PairsRepliesInOrder(t *testing.T) {
	first, preview := longMessage("answer")
	second := first + " with a second ending"
	other, otherPreview := longMessage("elsewhere")
	b := newCappingBackend(
		entry("user", "u1", "one"), entry("assistant", "a1", preview),
		entry("user", "u2", "two"), entry("assistant", "a2", preview),
		entry("user", "u3", "from another client"), entry("assistant", "a3", otherPreview),
	)
	b.err = errors.New("boom")
	m := screenWith(
		chatMessage{role: "user", content: "one"}, chatMessage{role: "assistant", content: first},
		chatMessage{role: "user", content: "two"}, chatMessage{role: "assistant", content: second},
	)

	refresh(t, m, b)

	assertContents(t, m.messages,
		"user: one", "assistant: "+first,
		"user: two", "assistant: "+second,
		"user: from another client",
		"assistant: "+other[:100]+truncatedLoadFailedMarker,
	)
}

func TestExport_AfterRefreshHoldsWholeReply(t *testing.T) {
	withTempDataDir(t)
	whole, preview := longMessage("answer")
	b := newCappingBackend(entry("user", "u1", "tell me"), entry("assistant", "a1", preview))
	b.whole["a1"] = entry("assistant", "a1", whole)
	m := screenWith(chatMessage{role: "user", content: "tell me"}, chatMessage{role: "assistant", content: whole})

	refresh(t, m, b)
	m.handleExportCommand("/export")

	note := m.messages[len(m.messages)-1].content
	body, err := os.ReadFile(strings.TrimPrefix(note, "Exported transcript: "))
	if err != nil {
		t.Fatalf("read export %q: %v", note, err)
	}
	if !strings.Contains(string(body), whole) || strings.Contains(string(body), "truncated") {
		t.Errorf("export should hold the whole reply:\n%s", body)
	}
}

func TestHistoryRefresh_LateOlderRefreshIsIgnored(t *testing.T) {
	m := screenWith()
	newer := []chatMessage{{role: "user", content: "one"}, {role: "user", content: "two"}}
	*m, _ = m.Update(historyRefreshMsg{messages: newer, boundary: 2})
	*m, _ = m.Update(historyRefreshMsg{messages: newer[:1], boundary: 1})
	assertContents(t, m.messages, "user: one", "user: two")
}
