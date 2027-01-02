package client

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/a3tai/openclaw-go/protocol"
)

type eventOrderRecorder struct {
	mu   sync.Mutex
	seqs []int64 // -1 for an unsequenced event
}

func (r *eventOrderRecorder) record(ev protocol.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	seq := int64(-1)
	if ev.Seq != nil {
		seq = *ev.Seq
	}
	r.seqs = append(r.seqs, seq)
}

func (r *eventOrderRecorder) delivered() []int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.seqs)
}

func pushEventSeqs(o *eventOrderer, seqs ...int64) {
	for _, seq := range seqs {
		o.push(protocol.Event{Seq: &seq})
	}
}

func TestEventOrdererRestoresTransportOrder(t *testing.T) {
	rec := &eventOrderRecorder{}
	o := newEventOrderer(time.Hour, rec.record)

	pushEventSeqs(o, 4, 2, 1)
	o.push(protocol.Event{})
	pushEventSeqs(o, 3, 5)

	if want := []int64{1, 2, -1, 3, 4, 5}; !slices.Equal(rec.delivered(), want) {
		t.Errorf("delivered %v, want %v", rec.delivered(), want)
	}
}

func TestEventOrdererSkipsLostEvents(t *testing.T) {
	rec := &eventOrderRecorder{}
	o := newEventOrderer(10*time.Millisecond, rec.record)

	pushEventSeqs(o, 1, 3, 4, 6)

	want := []int64{1, 3, 4, 6}
	for deadline := time.Now().Add(5 * time.Second); !slices.Equal(rec.delivered(), want); {
		if time.Now().After(deadline) {
			t.Fatalf("delivered %v, want %v", rec.delivered(), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
	// A straggler for a skipped slot is still handed on, never swallowed.
	pushEventSeqs(o, 2, 7)
	if want = append(want, 2, 7); !slices.Equal(rec.delivered(), want) {
		t.Errorf("delivered %v, want %v", rec.delivered(), want)
	}
}
