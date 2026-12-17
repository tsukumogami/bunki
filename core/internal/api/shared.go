package api

import (
	"context"
	"sync"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
)

// sharedReads runs koto reads that requests share: every request for a key
// made while its read runs waits for the same answer, and nothing is kept
// once it's answered. The steps route keys its reads by instance folder and
// the needs route by anchor, each with its own sharedReads, so the two
// never hold up each other. The zero value refuses every read that would
// start koto, as it has no slots.
type sharedReads[A any] struct {
	// slots bounds the reads that start koto at once.
	slots chan struct{}
	// failed is the answer every waiter gets when a read panics.
	failed A

	// mu guards reads, the read in flight for each key, and stopping, set
	// once stop has begun ending them, after which no new one starts.
	// running counts the reads in flight, for stop to wait on.
	mu       sync.Mutex
	reads    map[string]*sharedRead[A]
	stopping bool
	running  sync.WaitGroup
}

// sharedRead is one read in flight. Its answer is set before done is
// closed and never after.
type sharedRead[A any] struct {
	done   chan struct{}
	answer A
	// cancel ends the read; stop calls it.
	cancel context.CancelFunc
}

func newSharedReads[A any](slots int, failed A) sharedReads[A] {
	return sharedReads[A]{slots: make(chan struct{}, slots), failed: failed}
}

// get returns the read of key in flight, calling joined when it's set, or
// starts one that answers with read when there's none and a slot is free;
// false means every slot is taken or the reads are stopping. The read runs
// apart from the request that starts it, under life (the server's own
// context, or none), so a starter whose client goes away doesn't end it for
// the others, and life ending cancels it, as does stop, which kills koto's
// process group. It's bounded by kotorun.Timeout. Once it's done its slot
// is released and it's cleared before done is closed, so a request
// arriving after that starts a new read: no answer outlives its read.
func (r *sharedReads[A]) get(life context.Context, key string, joined func(), read func(context.Context) A) (*sharedRead[A], bool) {
	r.mu.Lock()
	if sr := r.reads[key]; sr != nil {
		r.mu.Unlock()
		if joined != nil {
			joined()
		}
		return sr, true
	}
	if r.stopping || !take(r.slots) {
		r.mu.Unlock()
		return nil, false
	}
	r.running.Add(1)
	ctx := context.Background()
	if life != nil {
		ctx = life
	}
	ctx, cancel := context.WithTimeout(ctx, kotorun.Timeout)
	sr := &sharedRead[A]{done: make(chan struct{}), cancel: cancel}
	if r.reads == nil {
		r.reads = map[string]*sharedRead[A]{}
	}
	r.reads[key] = sr
	r.mu.Unlock()

	go func() {
		defer cancel()
		defer func() {
			// A panic here would stop the server, as net/http recovers
			// only a handler's; every waiter gets the failed answer
			// instead.
			if recover() != nil {
				sr.answer = r.failed
			}
			r.mu.Lock()
			delete(r.reads, key)
			release(r.slots)
			r.mu.Unlock()
			close(sr.done)
			r.running.Done()
		}()
		sr.answer = read(ctx)
	}()
	return sr, true
}

// stop refuses new reads, cancels those in flight and waits for them to
// end. kotorun bounds that wait: a cancel kills the read's koto process
// group, kotorun stops waiting for it shortly after, and no read outlives
// kotorun.Timeout in any case. It cancels them itself rather than count on
// the server's context having ended, which it hasn't when the server
// failed. Without the wait a waiter's request, cancelled as the server
// stops, would return at once and bunki-core could exit with koto still
// being killed.
func (r *sharedReads[A]) stop() {
	r.mu.Lock()
	r.stopping = true
	for _, sr := range r.reads {
		sr.cancel()
	}
	r.mu.Unlock()
	r.running.Wait()
}
