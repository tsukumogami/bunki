package api

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
)

// sharedReads runs koto reads that requests share: every request for a key
// made while its read runs waits for the same answer. While koto's change
// signal can be followed, an answer then stands until a change touches it
// (touch); without it nothing is kept once it's answered, unless keep is set.
// The steps route keys its reads by
// instance folder and the needs route by anchor, each with its own
// sharedReads, so the two never hold up each other. The zero value refuses
// every read that would start koto, as it has no slots.
type sharedReads[A any] struct {
	// slots bounds the reads that start koto at once.
	slots chan struct{}
	// failed is the answer every waiter gets when a read panics.
	failed A
	// limit is the longest a read may take.
	limit time.Duration

	// The rest is for the needs reads (newNeedReads) and 0 for the others. A
	// read that takes slow or longer outlives its requests, so its answer is
	// kept: every request gets it for rest after the read ended, and the first
	// one however late, up to keep; no new read of the key starts before that,
	// and an answer given and rested is never given again, so an older answer
	// never follows a newer one.
	// A key that finds every slot taken waits in line, and its read starts by
	// itself once a slot is free, so reads that are always slow can't keep
	// another from ever running. One not asked for within keep leaves the
	// line: its session is gone, or no window shows it.
	slow, rest, keep time.Duration

	// until, when set, is when an answer stops being true with nothing
	// written, zero for never; readable says koto gave one. Without readable
	// every answer counts as one. now is time.Now unless a test sets it.
	// lost, when set, says koto's change signal can't be read any more.
	until    func(A) time.Time
	readable func(A) bool
	lost     func() bool
	now      func() time.Time

	// follows is set while answers stand, standing holds them, and overrun,
	// when set, is called as a read ends that a change came in the middle of:
	// its answer may be from before the change.
	follows  bool
	standing map[string]*sharedRead[A]
	overrun  func()

	// mu guards the reads in flight, the answers kept and the reads waiting in
	// line, each with at most one for a key, and stopping, set once stop has
	// begun ending the reads in flight, after which no new one starts.
	// running counts the reads in flight, for stop to wait on.
	mu       sync.Mutex
	reads    map[string]*sharedRead[A]
	kept     map[string]*sharedRead[A]
	line     []lined[A]
	stopping bool
	running  sync.WaitGroup
}

// sharedRead is one read, in flight or kept. Its answer is set before done
// is closed and never after.
type sharedRead[A any] struct {
	done   chan struct{}
	answer A
	// cancel ends the read; stop calls it.
	cancel context.CancelFunc
	began  time.Time
	// asked is began by the reads' own clock, which stands counts from.
	asked time.Time
	// restUntil is when a kept read's rest ends, and given whether a request
	// has its answer. mu guards both.
	restUntil time.Time
	given     bool
	// touched is set when a change came while the read ran. mu guards it.
	touched bool
}

// lined is a read waiting for a slot, last asked for at asked.
type lined[A any] struct {
	life  context.Context
	key   string
	read  func(context.Context) A
	asked time.Time
}

func newSharedReads[A any](slots int, failed A) sharedReads[A] {
	return sharedReads[A]{slots: make(chan struct{}, slots), failed: failed, limit: kotorun.Timeout}
}

// How long an answer stands with no change touching it: SlowCheck for one koto
// gave, in case a signal was lost, and FailedCheck for one it didn't and for
// every one while no signal can be read.
const (
	SlowCheck   = 15 * time.Minute
	FailedCheck = time.Minute
)

// follow says whether answers stand from now on.
func (r *sharedReads[A]) follow(on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.follows != on {
		r.follows, r.standing = on, map[string]*sharedRead[A]{}
	}
}

// touch lets go of every answer that hit says a change could have changed and
// returns how many. A read under way began before the change and has no answer
// yet, so hit gets nil for it; when it says so, the answer won't stand.
func (r *sharedReads[A]) touch(hit func(key string, answer *A) bool) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, held := range []map[string]*sharedRead[A]{r.standing, r.kept} {
		for key, sr := range held {
			if hit(key, &sr.answer) {
				delete(held, key)
				n++
			}
		}
	}
	for key, sr := range r.reads {
		if hit(key, nil) {
			sr.touched = true
		}
	}
	return n
}

// stands says whether sr's answer still does. The caller holds mu.
func (r *sharedReads[A]) stands(sr *sharedRead[A]) bool {
	now, limit := r.clock(), SlowCheck
	if r.readable != nil && !r.readable(sr.answer) || r.lost != nil && r.lost() {
		limit = FailedCheck
	}
	if now.Sub(sr.asked) >= limit {
		return false
	}
	if r.until != nil {
		if until := r.until(sr.answer); !until.IsZero() && !now.Before(until) {
			return false
		}
	}
	return true
}

func (r *sharedReads[A]) clock() time.Time {
	if r.now != nil {
		return r.now()
	}
	return time.Now()
}

// get returns the read of key in flight, calling joined when it's set, or
// the kept one, or starts one that answers with read when there's neither
// and a slot is free; false means every slot is taken, and with keep set that
// the key now waits in line, or that the reads are stopping. The read runs
// apart from the request that starts it, under life (the server's own
// context, or none), so a starter whose client goes away doesn't end it for
// the others, and life ending cancels it, as does stop, which kills koto's
// process group. It's bounded by limit. Once it's done its slot is released
// and it's cleared before done is closed, so a request arriving after that
// starts a new read unless the answer is kept.
func (r *sharedReads[A]) get(life context.Context, key string, joined func(), read func(context.Context) A) (*sharedRead[A], bool) {
	r.mu.Lock()
	if sr := r.reads[key]; sr != nil {
		sr.given = true
		r.mu.Unlock()
		if joined != nil {
			joined()
		}
		return sr, true
	}
	defer r.mu.Unlock()
	if r.stopping {
		return nil, false
	}
	if sr := r.standing[key]; sr != nil {
		if r.stands(sr) {
			sr.given = true
			return sr, true
		}
		delete(r.standing, key)
	}
	if sr := r.kept[key]; sr != nil && (!sr.given || time.Now().Before(sr.restUntil)) {
		sr.given = true
		return sr, true
	}
	l := lined[A]{life, key, read, time.Now()}
	if take(r.slots) {
		return r.start(l, false), true
	}
	if i := slices.IndexFunc(r.line, func(l lined[A]) bool { return l.key == key }); i >= 0 {
		r.line[i] = l
	} else if r.keep > 0 {
		r.line = append(r.line, l)
	}
	return nil, false
}

// start runs l's read in the slot just taken for it. waited says it waited
// in line, so no request may be waiting for its answer, which is kept then
// however quick the read is. The caller holds mu.
func (r *sharedReads[A]) start(l lined[A], waited bool) *sharedRead[A] {
	life, key, read := l.life, l.key, l.read
	r.running.Add(1)
	ctx := context.Background()
	if life != nil {
		ctx = life
	}
	ctx, cancel := context.WithTimeout(ctx, r.limit)
	sr := &sharedRead[A]{done: make(chan struct{}), cancel: cancel, began: time.Now(), asked: r.clock()}
	if r.reads == nil {
		r.reads = map[string]*sharedRead[A]{}
	}
	r.reads[key] = sr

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
			slow := time.Since(sr.began) >= r.slow
			if slow {
				// The requests that joined it have had a 202, but for one just ending.
				sr.given, sr.restUntil = false, time.Now().Add(r.rest)
			}
			overrun := r.follows && sr.touched
			switch {
			case r.follows && !sr.touched && !r.stopping:
				r.standing[key] = sr
			case r.keep > 0 && (slow || waited):
				r.keepAnswer(key, sr)
			}
			release(r.slots)
			r.line = slices.DeleteFunc(r.line, func(l lined[A]) bool { return time.Since(l.asked) >= r.keep })
			if len(r.line) > 0 && !r.stopping && take(r.slots) {
				next := r.line[0]
				r.line = r.line[1:]
				r.start(next, true)
			}
			close(sr.done)
			r.mu.Unlock()
			if overrun && r.overrun != nil {
				r.overrun()
			}
			r.running.Done()
		}()
		sr.answer = read(ctx)
	}()
	return sr
}

// keepAnswer keeps the answer of key's read, just ended, for keep. The caller
// holds mu.
func (r *sharedReads[A]) keepAnswer(key string, sr *sharedRead[A]) {
	r.kept[key] = sr
	time.AfterFunc(r.keep, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.kept[key] == sr {
			delete(r.kept, key)
		}
	})
}

// stop refuses new reads, cancels those in flight and waits for them to
// end. kotorun bounds that wait: a cancel kills the read's koto process
// group, kotorun stops waiting for it shortly after, and no read outlives
// its limit in any case. It cancels them itself rather than count on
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
