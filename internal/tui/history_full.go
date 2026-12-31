package tui

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

// Markers the gateway writes into a chat.history entry it capped.
const (
	gatewayTruncatedMarker  = "\n...(truncated)..."
	gatewayOversizedMessage = "[chat.history omitted: message too large]"
)

// Markers that replace the gateway's when the whole entry cannot be shown.
const (
	truncatedLoadFailedMarker  = "\n...(truncated; the full message could not be loaded)..."
	truncatedTooLargeMarker    = "\n...(truncated; the full message is too large to show)..."
	truncatedUnavailableMarker = "\n...(truncated; the full message is not available)..."
)

const (
	fullMessageConcurrency = 4
	// fullMessageBudget bounds all the fetches of one history load, so a
	// silent transport cannot hold history back one request timeout at a time.
	fullMessageBudget = 30 * time.Second
)

// historyMeta is the part of an entry's __openclaw envelope that says the
// gateway capped it.
type historyMeta struct {
	ID             string `json:"id"`
	Truncated      bool   `json:"truncated"`
	TruncatedField string `json:"truncatedField"`
}

// textCapped reports whether text that history shows was cut. "details" and
// "activity" mean only tool blocks were.
func (h historyMeta) textCapped() bool {
	return h.Truncated && h.TruncatedField != "details" && h.TruncatedField != "activity"
}

type fullMessageKey struct {
	sessionKey, sessionID, messageID string
}

// fullMessage is a settled answer for one capped entry: either its whole
// content, or the marker explaining why there is none.
type fullMessage struct {
	content []chatContentBlock
	meta    historyMeta
	marker  string
}

// fullMessageCache keeps settled answers for the life of a chat view. It is
// shared by the history commands, which run concurrently. A nil cache is
// valid and remembers nothing.
type fullMessageCache struct {
	mu      sync.Mutex
	entries map[fullMessageKey]fullMessage
}

func (c *fullMessageCache) get(k fullMessageKey) (fullMessage, bool) {
	if c == nil {
		return fullMessage{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.entries[k]
	return v, ok
}

func (c *fullMessageCache) put(k fullMessageKey, v fullMessage) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[fullMessageKey]fullMessage{}
	}
	c.entries[k] = v
}

// resolveCappedMessages replaces the content of every capped user or
// assistant entry with the whole one. An entry that cannot be fetched keeps
// its preview, with the gateway's marker swapped for one giving the reason.
func resolveCappedMessages(b backend.Backend, sessionKey, sessionID string, msgs []historyMessage, cache *fullMessageCache) {
	getter, ok := b.(backend.FullMessageBackend)
	if !ok {
		return
	}
	var capped []int
	for i, hm := range msgs {
		if (hm.Role == "user" || hm.Role == "assistant") && hm.Meta.textCapped() && hm.Meta.ID != "" {
			capped = append(capped, i)
		}
	}
	if len(capped) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), fullMessageBudget)
	defer cancel()
	slots := make(chan struct{}, fullMessageConcurrency)
	var wg sync.WaitGroup
	// Newest first, so the budget is spent on what is on screen.
	for _, i := range slices.Backward(capped) {
		hm := &msgs[i]
		key := fullMessageKey{sessionKey: sessionKey, sessionID: sessionID, messageID: hm.Meta.ID}
		if full, ok := cache.get(key); ok {
			full.apply(hm)
			continue
		}
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			full, settled := fetchFullMessage(ctx, getter, key, *hm)
			if settled {
				cache.put(key, full)
			}
			full.apply(hm)
		}()
	}
	wg.Wait()
}

// fetchFullMessage asks for one entry. settled is false when the request
// itself failed, so that a later refresh tries again.
func fetchFullMessage(ctx context.Context, getter backend.FullMessageBackend, key fullMessageKey, preview historyMessage) (full fullMessage, settled bool) {
	if ctx.Err() != nil {
		return fullMessage{marker: truncatedLoadFailedMarker}, false
	}
	res, err := getter.ChatMessageGet(ctx, key.sessionKey, key.sessionID, key.messageID)
	if err != nil || res == nil {
		slog.Debug("full message fetch failed", "id", key.messageID, "err", err)
		return fullMessage{marker: truncatedLoadFailedMarker}, false
	}
	if !res.OK {
		if res.UnavailableReason == "oversized" {
			return fullMessage{marker: truncatedTooLargeMarker}, true
		}
		return fullMessage{marker: truncatedUnavailableMarker}, true
	}
	var hm historyMessage
	if err := json.Unmarshal(res.Message, &hm); err != nil {
		slog.Debug("full message parse failed", "id", key.messageID, "err", err)
		return fullMessage{marker: truncatedUnavailableMarker}, true
	}
	// Never trade the preview for something that says less.
	if hm.Role != preview.Role || len(hm.text()) < len(previewBody(preview.text())) {
		return fullMessage{marker: truncatedUnavailableMarker}, true
	}
	return fullMessage{content: hm.Content, meta: hm.Meta}, true
}

func (f fullMessage) apply(hm *historyMessage) {
	if f.marker == "" {
		hm.Content = f.content
		hm.Meta = f.meta
		return
	}
	content := slices.Clone(hm.Content)
	for i := range content {
		content[i].Text = strings.ReplaceAll(content[i].Text, gatewayTruncatedMarker, f.marker)
	}
	hm.Content = content
	hm.marker = f.marker
}

func (hm historyMessage) text() string {
	var parts []string
	for _, block := range hm.Content {
		if block.Type == "text" && block.Text != "" {
			parts = append(parts, block.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// previewBody returns the part of a capped text that is really the message:
// everything before the first marker, or nothing for a placeholder.
func previewBody(text string) string {
	if text == gatewayOversizedMessage {
		return ""
	}
	for _, marker := range []string{gatewayTruncatedMarker, truncatedLoadFailedMarker, truncatedTooLargeMarker, truncatedUnavailableMarker} {
		// Envelope stripping trims the text, which can leave the marker
		// without its leading newline.
		if i := strings.Index(text, strings.TrimPrefix(marker, "\n")); i >= 0 {
			text = text[:i]
		}
	}
	return strings.TrimSpace(text)
}

// keepFullText stops a refresh shortening text already on screen: a server row
// that is still a preview takes the longer on-screen row that it starts. It
// reports false, meaning leave the screen as it is, when the screen holds more
// but not as a row that can be taken: a streamed turn that history splits into
// several entries, or a placeholder with no text to pair by.
func (m *chatModel) keepFullText(server []chatMessage, boundary uint64) bool {
	unpaired := m.messages
	for i, row := range slices.Backward(server) {
		if !row.capped {
			continue
		}
		body := previewBody(messageSourceText(row))
		// A placeholder shown unchanged since an earlier load loses nothing.
		if body == "" && slices.ContainsFunc(m.messages, func(old chatMessage) bool {
			return old.role == row.role && old.timestampMs == row.timestampMs && old.content == row.content
		}) {
			continue
		}
		for j, old := range slices.Backward(unpaired) {
			have := messageSourceText(old)
			if old.gen > boundary || old.role != row.role || len(have) <= len(body) || !strings.Contains(have, body) {
				continue
			}
			holdsNext := i+1 < len(server) && server[i+1].role == row.role &&
				strings.Contains(have, previewBody(messageSourceText(server[i+1])))
			if body == "" || holdsNext || !strings.HasPrefix(have, body) {
				return false
			}
			old.gen, old.timestampMs = 0, row.timestampMs
			server[i] = old
			unpaired = unpaired[:j]
			break
		}
	}
	return true
}
