package api

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/watch"
)

// sharedReads runs koto reads that requests share: every request for a key
// made while its read runs waits for the same answer, and nothing is kept
// once it's answered, unless keep is set. The steps route keys its reads by
// instance folder and the needs route by anchor, each with its own
// sharedReads, so the two never hold up each other. The watch loop has its
// needs and steps read here too (ask), so it and the routes run koto once at a
// time for a key. The zero value refuses every read that would start koto, as it
// has no slots.
type sharedReads[A any] struct {
	// slots bounds the reads that start koto at once. Those of the waits and
	// the modes are the watch loop's too (WatchKoto).
	slots chan struct{}
	// failed is the answer every waiter gets when a read panics.
	failed A
	// limit is the longest a read may take.
	limit time.Duration

	// The rest is for the needs reads (newNeedReads) and 0 for the others. A
	// read that takes slow or longer outlives its requests, so its answer is
	// kept: every request gets it for rest after the read ended, and the first
	// one however late, up to keep; no new read of the key starts for a request
	// before that, and an answer given and rested is never given again, so an
	// older answer never follows a newer one.
	// A key that finds every slot taken waits in line, and its read starts by
	// itself once a slot is free, so reads that are always slow can't keep
	// another from ever running. One not asked for within keep leaves the
	// line: its session is gone, or no window shows it.
	slow, rest, keep time.Duration

	// mu guards the reads in flight, the answers kept and the reads waiting in
	// line, each with at most one for a key, and stopping, set once stop has
	// begun ending the reads in flight, after which no new one starts.
	// count is how many reads have started. running counts the reads in flight
	// and what the watch loop is being told, for stop to wait on.
	mu       sync.Mutex
	reads    map[string]*sharedRead[A]
	kept     map[string]*sharedRead[A]
	line     []lined[A]
	stopping bool
	count    int
	running  sync.WaitGroup
}

// sharedRead is one read, in flight or kept. Its answer is set before done
// is closed and never after.
type sharedRead[A any] struct {
	done   chan struct{}
	answer A
	// cancel ends the read; stop calls it.
	cancel context.CancelFunc
	number int
	began  time.Time
	ended  time.Time
	// restUntil is when a kept read's rest ends, and given whether a request
	// has its answer. requested says a request asked for it at all, and asks
	// are the watch loop's. mu guards the four, and ended.
	restUntil time.Time
	given     bool
	requested bool
	asks      []*loopAsk[A]
}

// lined is a read waiting for a slot. asked is when a request last asked for
// it, zero when none did, and asks are the watch loop's.
type lined[A any] struct {
	life  context.Context
	key   string
	read  func(context.Context) A
	asked time.Time
	asks  []*loopAsk[A]
}

// loopAsk is one ask of the watch loop's: what to call with the read.
type loopAsk[A any] struct{ told func(watch.Read[A]) }

func newSharedReads[A any](slots int, failed A) sharedReads[A] {
	return sharedReads[A]{slots: make(chan struct{}, slots), failed: failed, limit: kotorun.Timeout}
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
		sr.given, sr.requested = true, true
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
	if sr := r.kept[key]; sr != nil && (!sr.given || time.Now().Before(sr.restUntil)) {
		sr.given = true
		return sr, true
	}
	l := lined[A]{life: life, key: key, read: read, asked: time.Now()}
	if take(r.slots) {
		return r.start(l, false), true
	}
	if i := r.inLine(key); i >= 0 {
		l.asks = r.line[i].asks
		r.line[i] = l
	} else if r.keep > 0 {
		r.line = append(r.line, l)
	}
	return nil, false
}

// ask has the watch loop told of a read of key: the one in flight, or else one
// kept for a request that hasn't come, when its number is over after, the last
// the loop has, or else a new one that answers with read, now or once a slot is
// free. While a slow read's rest lasts no read starts, and the loop is told of
// that same one again, with how much of the rest is left. An answer the loop is
// told of still counts as one no request has had.
//
// told is called once, holding no lock, and stop waits for it. back takes the
// ask back while its read hasn't started, and says whether it could: then told
// isn't called. back is nil, and told is never called, when the reads are
// stopping, or when every slot is taken and there's no line.
func (r *sharedReads[A]) ask(life context.Context, key string, after int, read func(context.Context) A, told func(watch.Read[A])) (back func() bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopping {
		return nil
	}
	a := &loopAsk[A]{told}
	if sr := r.reads[key]; sr != nil {
		sr.asks = append(sr.asks, a)
		return func() bool { return false }
	}
	if sr := r.kept[key]; sr != nil && (!sr.given && sr.number > after || time.Now().Before(sr.restUntil)) {
		r.running.Add(1)
		ended := sr.told()
		go func() {
			defer r.running.Done()
			told(ended)
		}()
		return func() bool { return false }
	}
	l := lined[A]{life: life, key: key, read: read, asks: []*loopAsk[A]{a}}
	if take(r.slots) {
		r.start(l, false)
		return func() bool { return false }
	}
	if i := r.inLine(key); i >= 0 {
		r.line[i].asks = append(r.line[i].asks, a)
	} else if r.keep > 0 {
		r.line = append(r.line, l)
	} else {
		return nil
	}
	return func() bool { return r.takeBack(key, a) }
}

// takeBack takes the watch loop's ask a out of the line, and with it key's
// place there unless a request or another ask holds that too.
func (r *sharedReads[A]) takeBack(key string, a *loopAsk[A]) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.inLine(key)
	if i < 0 {
		return false
	}
	l := &r.line[i]
	at := slices.Index(l.asks, a)
	if at < 0 {
		return false
	}
	l.asks = slices.Delete(l.asks, at, at+1)
	if len(l.asks) == 0 && !r.awaited(*l) {
		r.line = slices.Delete(r.line, i, i+1)
	}
	return true
}

// inLine is key's place in the line, below 0 when it has none. The caller
// holds mu.
func (r *sharedReads[A]) inLine(key string) int {
	return slices.IndexFunc(r.line, func(l lined[A]) bool { return l.key == key })
}

// awaited says whether a request asked for l within keep.
func (r *sharedReads[A]) awaited(l lined[A]) bool {
	return !l.asked.IsZero() && time.Since(l.asked) < r.keep
}

// told is what the watch loop is told of a read that ended, with how long ago it
// began and what's left of its rest now. The caller holds mu.
func (sr *sharedRead[A]) told() watch.Read[A] {
	return watch.Read[A]{
		Number: sr.number, Began: sr.began, Ended: sr.ended, Answer: sr.answer,
		Ago: time.Since(sr.began), Rest: max(0, time.Until(sr.restUntil)),
	}
}

// start runs l's read in the slot just taken for it. waited says a request had
// it wait in line, so no request may be waiting for its answer, which is kept
// then however quick the read is. The caller holds mu.
func (r *sharedReads[A]) start(l lined[A], waited bool) *sharedRead[A] {
	life, key, read := l.life, l.key, l.read
	r.running.Add(1)
	ctx := context.Background()
	if life != nil {
		ctx = life
	}
	ctx, cancel := context.WithTimeout(ctx, r.limit)
	r.count++
	sr := &sharedRead[A]{done: make(chan struct{}), cancel: cancel, number: r.count, began: time.Now(), requested: !l.asked.IsZero(), asks: l.asks}
	if r.reads == nil {
		r.reads = map[string]*sharedRead[A]{}
	}
	r.reads[key] = sr

	go func() {
		// The watch loop is told last, with no lock held: it takes its own, and
		// it asks for reads while holding that.
		defer r.running.Done()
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
			sr.ended = time.Now()
			// owed says the answer kept from before is one no request has had.
			// It's still there when this read is the watch loop's, and this one
			// takes its place, so no request gets the older of the two after
			// the newer.
			before := r.kept[key]
			owed := before != nil && !before.given
			slow := time.Since(sr.began) >= r.slow
			if slow {
				// The requests that joined it have had a 202, but for one just
				// ending. One that no request asked for is kept for its rest
				// alone.
				sr.given, sr.restUntil = !sr.requested && !owed, time.Now().Add(r.rest)
			}
			if r.keep > 0 && (slow || waited || owed) {
				r.keepAnswer(key, sr)
			}
			release(r.slots)
			r.line = slices.DeleteFunc(r.line, func(l lined[A]) bool { return len(l.asks) == 0 && !r.awaited(l) })
			if len(r.line) > 0 && !r.stopping && take(r.slots) {
				next := r.line[0]
				r.line = r.line[1:]
				r.start(next, r.awaited(next))
			}
			close(sr.done)
			told := sr.told()
			r.mu.Unlock()
			for _, a := range sr.asks {
				a.told(told)
			}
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
// being killed. It waits for the watch loop to have been told, too, and that
// takes the loop's lock, so nothing may call stop while holding it.
func (r *sharedReads[A]) stop() {
	r.mu.Lock()
	r.stopping = true
	for _, sr := range r.reads {
		sr.cancel()
	}
	r.mu.Unlock()
	r.running.Wait()
}
