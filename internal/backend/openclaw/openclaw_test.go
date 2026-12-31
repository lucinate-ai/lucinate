package openclaw

import (
	"errors"
	"strings"
	"testing"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

// TestTakePendingCatalog_OnlyOnFirstTurn covers the gateway's
// expectation that the System:-prefixed catalog block is delivered
// once per session — the gateway parses it into a server-side system
// block on the first turn and retains it across subsequent turns.
func TestTakePendingCatalog_OnlyOnFirstTurn(t *testing.T) {
	b := New(nil)
	skills := []backend.SkillCatalogEntry{
		{Name: "review", Description: "Code review"},
		{Name: "commit", Description: "Write a commit message"},
	}

	first := b.takePendingCatalog("session-1", skills)
	if first == "" {
		t.Fatal("first call should return the catalog block")
	}
	if !strings.Contains(first, "System: Available agent skills") {
		t.Errorf("first catalog block missing header line:\n%s", first)
	}
	if !strings.Contains(first, "System:   - review:") || !strings.Contains(first, "System:   - commit:") {
		t.Errorf("first catalog block missing skill entries:\n%s", first)
	}

	second := b.takePendingCatalog("session-1", skills)
	if second != "" {
		t.Errorf("second call should return empty string (catalog already sent), got:\n%s", second)
	}

	// A different session is independent.
	other := b.takePendingCatalog("session-2", skills)
	if other == "" {
		t.Error("a fresh session should still receive the catalog")
	}
}

func TestTakePendingCatalog_EmptySkillsNoBlock(t *testing.T) {
	b := New(nil)
	if got := b.takePendingCatalog("s", nil); got != "" {
		t.Errorf("expected empty for nil skills, got %q", got)
	}
	if got := b.takePendingCatalog("s", []backend.SkillCatalogEntry{}); got != "" {
		t.Errorf("expected empty for empty slice, got %q", got)
	}
	// All-blank entries also produce an empty block.
	got := b.takePendingCatalog("s", []backend.SkillCatalogEntry{{Name: ""}})
	if got != "" {
		t.Errorf("expected empty when all skills lack names, got %q", got)
	}
}

func TestClassifyDeleteAgentErrorPendingCleanup(t *testing.T) {
	tests := []struct {
		name    string
		message string
	}{
		{
			name:    "removed from configuration",
			message: `agents delete: agents.delete: UNAVAILABLE: Agent "arden" was removed from configuration, but deletion cleanup is still pending: session-store cleanup failed; /tmp/arden/sessions.sqlite: purge session entries: locked`,
		},
		{
			name:    "no longer configured",
			message: `agents.delete: UNAVAILABLE: Agent "arden" is no longer configured, but deletion cleanup is still pending: session-store cleanup failed`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			original := errors.New(tt.message)
			got := classifyDeleteAgentError(original)
			if !errors.Is(got, backend.ErrAgentDeletionCleanupPending) {
				t.Fatalf("expected pending-cleanup sentinel, got %v", got)
			}
			if !errors.Is(got, original) {
				t.Fatal("expected the original gateway error to remain in the wrap chain")
			}
			if !strings.Contains(got.Error(), tt.message) {
				t.Fatalf("expected original message to be preserved, got %q", got.Error())
			}
		})
	}
}

func TestClassifyDeleteAgentErrorPassesThrough(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "nil", err: nil},
		{name: "unrelated", err: errors.New("boom")},
		{name: "pending without removal", err: errors.New("deletion cleanup is still pending")},
		{name: "removal without pending cleanup", err: errors.New(`Agent "arden" was removed from configuration`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := classifyDeleteAgentError(tt.err); got != tt.err {
				t.Fatalf("expected original error to pass through unchanged, got %v", got)
			}
		})
	}
}
