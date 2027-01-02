package hermes

import (
	"context"
	"fmt"
	"time"
)

const (
	defaultClaimTimeout = 10 * time.Second
	claimPollInterval   = 20 * time.Millisecond
)

// generation tracks a session's execution generations, which the gateway
// requires on session.interrupt. Only one newer than floor identifies
// the latest submitted turn; an interrupt naming an older one is
// accepted and does nothing.
type generation struct {
	seen  int64
	floor int64
}

// seedGeneration records the generation a create or resume reply
// reports. A nil value means the gateway does not number executions.
func (t *Translator) seedGeneration(sessionID string, n *int64, running bool) {
	if n == nil {
		return
	}
	g := t.generations[sessionID]
	g.seen = max(g.seen, *n)
	if !running {
		g.floor = max(g.floor, *n)
	}
	t.generations[sessionID] = g
}

func (t *Translator) observeGeneration(sessionID string, n int64) {
	g := t.generations[sessionID]
	g.seen = max(g.seen, n)
	t.generations[sessionID] = g
}

// expectTurn marks every generation seen so far as predating the turn
// about to be submitted.
func (t *Translator) expectTurn(sessionID string) {
	if g, ok := t.generations[sessionID]; ok {
		g.floor = g.seen
		t.generations[sessionID] = g
	}
}

// interruptParams builds the session.interrupt params, waiting for the
// gateway to start the turn when it has not yet done so.
func (b *Backend) interruptParams(ctx context.Context, sess *session) (map[string]any, error) {
	b.mu.Lock()
	live := sess.live
	g, numbered := b.tr.generations[live]
	b.mu.Unlock()
	params := map[string]any{"session_id": live}
	if !numbered {
		return params, nil
	}

	// Held from entry, so a submission made while waiting does not move
	// the abort on to its turn.
	floor := g.floor
	ctx, cancel := context.WithTimeout(ctx, b.claimTimeout)
	defer cancel()
	tick := time.NewTicker(claimPollInterval)
	defer tick.Stop()
	for g.seen <= floor {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("hermes: turn has not started, cannot abort: %w", ctx.Err())
		case <-tick.C:
		}
		b.mu.Lock()
		g = b.tr.generations[live]
		b.mu.Unlock()
	}
	params["execution_generation"] = g.seen
	return params, nil
}
