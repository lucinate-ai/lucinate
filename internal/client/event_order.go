package client

import (
	"sync"
	"time"

	"github.com/a3tai/openclaw-go/protocol"
)

// eventOrderWait bounds how long later events are held for a missing
// predecessor. Reordering between dispatch goroutines resolves in
// microseconds, so anything still missing after this was lost.
const eventOrderWait = 250 * time.Millisecond

// eventOrderer releases one connection's events in transport seq order. The
// SDK runs each event callback in its own goroutine, so without it the
// appended fragments of a streaming reply can arrive shuffled.
type eventOrderer struct {
	mu      sync.Mutex
	next    int64
	held    map[int64]protocol.Event
	timer   *time.Timer
	wait    time.Duration
	deliver func(protocol.Event) // must not block
}

func newEventOrderer(wait time.Duration, deliver func(protocol.Event)) *eventOrderer {
	return &eventOrderer{next: 1, held: map[int64]protocol.Event{}, wait: wait, deliver: deliver}
}

func (o *eventOrderer) push(ev protocol.Event) {
	o.mu.Lock()
	defer o.mu.Unlock()
	// Unsequenced events have no place in the order, and a straggler whose
	// slot was already skipped must still be delivered.
	if ev.Seq == nil || *ev.Seq < o.next {
		o.deliver(ev)
		return
	}
	o.held[*ev.Seq] = ev
	o.release()
}

// release delivers the consecutive run starting at next and keeps a timer armed
// for as long as something is still held back. Callers hold mu.
func (o *eventOrderer) release() {
	from := o.next
	for {
		ev, ok := o.held[o.next]
		if !ok {
			break
		}
		delete(o.held, o.next)
		o.deliver(ev)
		o.next++
	}
	if o.timer != nil && (o.next != from || len(o.held) == 0) {
		o.timer.Stop()
		o.timer = nil
	}
	if o.timer == nil && len(o.held) > 0 {
		missing := o.next
		o.timer = time.AfterFunc(o.wait, func() { o.skip(missing) })
	}
}

// skip gives up on the event at missing and resumes from the oldest held one.
func (o *eventOrderer) skip(missing int64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.next != missing || len(o.held) == 0 {
		return
	}
	oldest := int64(0)
	for seq := range o.held {
		if oldest == 0 || seq < oldest {
			oldest = seq
		}
	}
	o.next = oldest
	o.timer = nil
	o.release()
}
