// Package presence holds a koto lease on the session of the task the owner
// has open while the page says the owner is there, and drops it when the
// page says the owner left. The page's word reaches the Table through
// POST /api/presence; a one-second loop (Run) takes, renews and releases
// the leases through kotorun, so no route ever waits on koto.
//
// One entry is kept per holder, the label a workspace's leases are held
// under (kotorun.HolderFor), so the table never holds more than one entry
// per workspace niwa lists. A lease is taken for 120 seconds and renewed
// every 40 while the page says present and has spoken in the last 30, so
// once the word stops, the lease lapses on koto's clock within about two
// minutes whatever happened to bunki.
package presence

import (
	"context"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// The loop's timing.
const (
	// Tick is how often the loop looks at the table.
	Tick = time.Second
	// WordLimit is how old the page's last word may be before the loop
	// stops renewing: a page that hung or crashed says nothing more.
	WordLimit = 30 * time.Second
	// Renew is how long after a successful take, or a failed one, the
	// next take runs. A take that koto answered no_anchor runs again on
	// the next tick.
	Renew = 40 * time.Second
	// LeaseFor is how long a take holds the lease, the 120 that
	// kotorun.Lease passes koto.
	LeaseFor = 120 * time.Second
)

// The page's states.
const (
	Present = "present"
	Away    = "away"
	Left    = "left"
)

// LeaseNone is the answer when no lease is wanted: after left, or while
// the owner is away with nothing held.
const LeaseNone = "none"

// Koto takes and releases leases. kotorun.Runner is the real one.
type Koto interface {
	Lease(ctx context.Context, id niwarun.SessionID, h kotorun.Holder) (kotorun.Result, error)
	Release(ctx context.Context, id niwarun.SessionID, h kotorun.Holder) (kotorun.Result, error)
}

// Table is the presence state, one entry per holder, and the loop that
// acts on it.
type Table struct {
	Koto Koto
	// Tasks reads the task list as niwa reports it now, false when it
	// couldn't be read; the loop finds the open task's session id there.
	Tasks func(ctx context.Context) ([]tasks.Task, bool)

	now func() time.Time

	mu      sync.Mutex
	entries map[string]*entry
	// runs counts the takes and releases in flight.
	runs sync.WaitGroup
}

// entry is one holder's state.
type entry struct {
	holder    kotorun.Holder
	workspace string
	// task is the task the page named last; "" for none.
	task  string
	state string
	// word is when the page last spoke.
	word time.Time

	// leased is the session the holder's lease is on, zero when none is
	// held for task.
	leased niwarun.SessionID
	// attempt is when the last take that came back held or failed
	// started; outcome is that take's outcome for task, "" before any.
	attempt time.Time
	outcome string

	// taking and releasing are set while a take, or a release, runs for
	// the holder: at most one of each at a time.
	taking    bool
	releasing bool
	// releases are the sessions waiting for their lease to be released.
	releases []niwarun.SessionID
}

// New returns a table that takes leases through k and finds sessions
// through ts.
func New(k Koto, ts func(ctx context.Context) ([]tasks.Task, bool)) *Table {
	return &Table{Koto: k, Tasks: ts}
}

func (t *Table) clock() time.Time {
	if t.now != nil {
		return t.now()
	}
	return time.Now()
}

// Record notes the page's word for the workspace and answers the lease's
// last known outcome at once: held, pending, failed or none. state must be
// Present, Away or Left, and task may be "" only when it isn't Present;
// the caller has checked the workspace and task against niwa's listings.
// A word naming another task than the last one, or left, queues the
// release of the lease the holder held.
func (t *Table) Record(workspace, task, state string) string {
	h := kotorun.HolderFor(workspace)
	if h.Arg() == "" {
		return LeaseNone
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.entries == nil {
		t.entries = map[string]*entry{}
	}
	e := t.entries[h.Arg()]
	if e == nil {
		e = &entry{holder: h, workspace: workspace}
		t.entries[h.Arg()] = e
	}
	if task != e.task || state == Left {
		e.dropLease()
		e.task = task
	}
	e.state = state
	e.word = t.clock()
	return e.answer()
}

// dropLease queues the release of the lease held and forgets the outcome,
// so the next take for a task starts afresh.
func (e *entry) dropLease() {
	if e.leased.Arg() != "" {
		e.releases = append(e.releases, e.leased)
	}
	e.leased = niwarun.SessionID{}
	e.outcome = ""
	e.attempt = time.Time{}
}

// answer is the lease outcome the page is told.
func (e *entry) answer() string {
	switch {
	case e.state == Left:
		return LeaseNone
	case e.state != Present && e.leased.Arg() == "":
		return LeaseNone
	case e.outcome == "":
		return kotorun.LeasePending
	}
	return e.outcome
}

// Run ticks every Tick until ctx ends, then waits for the takes and
// releases in flight, which ctx ending cuts short. ReleaseAll then drops
// what is still held.
func (t *Table) Run(ctx context.Context) {
	tk := time.NewTicker(Tick)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			t.runs.Wait()
			return
		case <-tk.C:
			t.tick(ctx)
		}
	}
}

// tick starts, for each holder, a waiting release when none runs and a
// take when one is due, and drops entries with nothing left to do.
func (t *Table) tick(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	now := t.clock()
	t.mu.Lock()
	defer t.mu.Unlock()
	for key, e := range t.entries {
		if !e.releasing && len(e.releases) > 0 {
			id := e.releases[0]
			e.releases = e.releases[1:]
			e.releasing = true
			t.runs.Add(1)
			go t.release(ctx, e, id)
		}
		if e.leased.Arg() != "" && now.Sub(e.attempt) >= LeaseFor {
			// Not renewed in time, the lease has lapsed on koto's clock.
			e.leased, e.outcome = niwarun.SessionID{}, ""
		}
		if t.takeDue(e, now) {
			e.taking = true
			t.runs.Add(1)
			go t.take(ctx, e, e.task, now)
		}
		if e.leased.Arg() == "" && !e.taking && !e.releasing && len(e.releases) == 0 && now.Sub(e.word) >= WordLimit {
			delete(t.entries, key)
		}
	}
}

// takeDue reports whether a take should start for e now: the page says
// present for a task and spoke under WordLimit ago, no take runs, and
// either nothing was tried yet, koto last answered pending, or Renew has
// passed since the last take that held or failed.
func (t *Table) takeDue(e *entry, now time.Time) bool {
	if e.state != Present || e.task == "" || e.taking || now.Sub(e.word) >= WordLimit {
		return false
	}
	if e.outcome == "" || e.outcome == kotorun.LeasePending {
		return true
	}
	return now.Sub(e.attempt) >= Renew
}

// take finds task's session and runs koto's lease take on it, then records
// the outcome. A session id that changed since the last take has the old
// one's lease released; a take that comes back for a task the page has
// since left is released at once.
func (t *Table) take(ctx context.Context, e *entry, task string, started time.Time) {
	defer t.runs.Done()
	id, found := t.session(ctx, task)
	t.mu.Lock()
	if !found {
		// The listing doesn't name a session for the task yet; look again
		// on the next tick.
		e.taking = false
		if e.task == task {
			e.outcome = kotorun.LeasePending
		}
		t.mu.Unlock()
		return
	}
	if e.task == task && e.leased.Arg() != "" && e.leased != id {
		e.releases = append(e.releases, e.leased)
		e.leased = niwarun.SessionID{}
	}
	t.mu.Unlock()

	outcome := kotorun.LeaseOutcome(t.Koto.Lease(ctx, id, e.holder))

	t.mu.Lock()
	defer t.mu.Unlock()
	e.taking = false
	if ctx.Err() != nil && outcome != kotorun.LeaseHeld {
		// Cut short by shutdown, the take may still have written its
		// lease; ReleaseAll drops it.
		e.releases = append(e.releases, id)
		return
	}
	if e.task != task || e.state == Left {
		// The page moved on while the take ran: what it took goes.
		if outcome == kotorun.LeaseHeld && e.leased != id {
			e.releases = append(e.releases, id)
		}
		return
	}
	e.outcome = outcome
	switch outcome {
	case kotorun.LeaseHeld:
		e.leased = id
		e.attempt = started
	case kotorun.LeaseFailed:
		e.attempt = started
	}
}

// session finds the session id of task in the listing.
func (t *Table) session(ctx context.Context, task string) (niwarun.SessionID, bool) {
	if t.Tasks == nil {
		return niwarun.SessionID{}, false
	}
	found, ok := t.Tasks(ctx)
	if !ok {
		return niwarun.SessionID{}, false
	}
	for _, tk := range found {
		if tk.Entry.ID != task {
			continue
		}
		id, err := niwarun.NewSessionID(tk.Session.SessionID)
		if err != nil {
			return niwarun.SessionID{}, false
		}
		return id, true
	}
	return niwarun.SessionID{}, false
}

// release runs koto's release of the holder's lease on id. A release that
// fails isn't tried again: the lease lapses on koto's clock.
func (t *Table) release(ctx context.Context, e *entry, id niwarun.SessionID) {
	defer t.runs.Done()
	_, err := t.Koto.Release(ctx, id, e.holder)
	t.mu.Lock()
	e.releasing = false
	if err != nil && ctx.Err() != nil {
		// Cut short by shutdown: ReleaseAll tries it again.
		e.releases = append(e.releases, id)
	}
	t.mu.Unlock()
}

// ReleaseAll releases, all at once under ctx, every lease the table holds
// or waits to release, a take or release that shutdown cut short included.
// It returns once they have all ended. Run has returned before it's
// called, so nothing else runs koto for the table meanwhile.
func (t *Table) ReleaseAll(ctx context.Context) {
	type lease struct {
		id niwarun.SessionID
		h  kotorun.Holder
	}
	var all []lease
	t.mu.Lock()
	for _, e := range t.entries {
		for _, id := range append([]niwarun.SessionID{e.leased}, e.releases...) {
			if id.Arg() != "" {
				all = append(all, lease{id, e.holder})
			}
		}
		e.leased, e.releases = niwarun.SessionID{}, nil
	}
	t.mu.Unlock()
	var wg sync.WaitGroup
	for _, l := range all {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = t.Koto.Release(ctx, l.id, l.h)
		}()
	}
	wg.Wait()
}
