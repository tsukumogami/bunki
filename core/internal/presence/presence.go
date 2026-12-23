// Package presence holds a koto lease on the session of the task the owner
// has open while the page says the owner is there, and releases it when the
// page says the owner left. The page's word reaches the Table through
// POST /api/presence; a one-second loop (Run) takes and releases the leases
// through kotorun, so no route ever waits on koto.
//
// One entry is kept per holder, the label a workspace's leases are held
// under (kotorun.HolderFor), so the table never holds more than one entry
// per workspace niwa lists. A take holds the lease for 120 seconds on
// koto's clock. The loop renews it every Renew while the page says present
// and spoke within Cutoff; away, or a page that went quiet, only stops the
// renewals, so the lease lapses on koto's clock no later than Lapse after
// the last take started.
//
// When the loop's context ends, no take starts again, and every lease the
// table holds or has queued for release is released at once, inside
// ShutdownBound, so bunki-core still exits within its quit limit.
package presence

import (
	"context"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// Tick is how often the loop looks at the table.
const Tick = time.Second

// Renew is how long after a take started the loop takes the lease again
// while the owner stays. It is well under the lease's 120 seconds, so one
// late renewal doesn't let the lease lapse.
const Renew = 40 * time.Second

// Cutoff is how old the page's last word may get before the loop stops
// renewing. The page says present every 10 seconds while present, so one
// lost beat stays inside it, and a page that hangs or dies stops renewal
// within Cutoff of its last word.
const Cutoff = 30 * time.Second

// Lapse is how long after a take started its lease is surely gone: koto
// writes the lease within kotorun.Timeout of the start and holds it for 120
// seconds from the write.
const Lapse = 120*time.Second + kotorun.Timeout

// ShutdownBound is how long Run waits, once its context ends, for the
// takes and releases in flight and the releases it starts then. A koto run
// still going at the bound is killed, which takes at most niwarun.KillWait
// more, so the two together fit inside bunki-core's quit limit
// (api.ShutdownLimit, 3 seconds).
const ShutdownBound = 2 * time.Second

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
	// Tasks reads a task list at most twice the page's refresh old, false
	// when none could be read; the loop finds the open task's session id
	// there.
	Tasks func(ctx context.Context) ([]tasks.Task, bool)
	// Now is the clock the renewals and cutoffs are measured on; nil is
	// time.Now.
	Now func() time.Time

	mu      sync.Mutex
	entries map[string]*entry
	// closing is set once Run's context ends: no take starts from then on,
	// and each entry's leases are released as soon as nothing runs for it.
	closing bool
	// runs counts the takes and releases in flight.
	runs sync.WaitGroup
}

// entry is one holder's state.
type entry struct {
	holder kotorun.Holder
	// workspace is the root the page named, as niwa lists it; the loop
	// finds the task's session under it.
	workspace string
	// task is the task the page named last; "" for none.
	task  string
	state string
	// lastWord is when the page last spoke for the holder.
	lastWord time.Time

	// leased is the session the holder's lease is on, zero when none is
	// held for task. outcome is the last take's outcome for task, "" before
	// any.
	leased  niwarun.SessionID
	outcome string
	// started is when the last take that answered held or failed started;
	// the next renewal, or the retry of a failed take, is Renew after it.
	// heldStarted is when the last take that answered held started, which
	// is what the lease's lapse on koto's clock is measured from.
	started     time.Time
	heldStarted time.Time
	// returned is set when the page says present again after away, left or
	// a silence past Cutoff: the next tick takes without waiting for Renew,
	// so a return renews within a second.
	returned bool

	// taking and releasing are set while a take, or a release, runs for
	// the holder: at most one of each at a time.
	taking    bool
	releasing bool
	// releasingID is the session the release in flight is for, zero when
	// none runs.
	releasingID niwarun.SessionID
	// releases are the sessions waiting for their lease to be released.
	releases []niwarun.SessionID
}

// unqueue drops id from the releases waiting, so a take that holds id
// again isn't undone by a release queued before it.
func (e *entry) unqueue(id niwarun.SessionID) {
	kept := e.releases[:0]
	for _, r := range e.releases {
		if r != id {
			kept = append(kept, r)
		}
	}
	e.releases = kept
}

// New returns a table that takes leases through k and finds sessions
// through ts.
func New(k Koto, ts func(ctx context.Context) ([]tasks.Task, bool)) *Table {
	return &Table{Koto: k, Tasks: ts}
}

func (t *Table) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

// Record notes the page's word for the workspace and answers the lease's
// last known outcome at once: held, pending, failed or none. state must be
// Present, Away or Left, and task may be "" only when it isn't Present;
// the caller has checked the workspace and task against niwa's listings.
// Left, or a word naming another task than the last one, queues the
// release of the lease the holder held. An away word with no task keeps
// the task it had.
func (t *Table) Record(workspace, task, state string) string {
	h := kotorun.HolderFor(workspace)
	if h.Arg() == "" {
		return LeaseNone
	}
	now := t.now()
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
	if state == Left || (task != "" && task != e.task) {
		e.dropLease()
		e.task = task
	}
	if state == Present && (e.state != Present || now.Sub(e.lastWord) >= Cutoff) {
		e.returned = true
	}
	e.state = state
	e.lastWord = now
	return e.answer()
}

// Holds reports whether the workspace's holder holds a lease on task now.
// The route lets a left or away for that task through after the task has
// dropped off the listing, so its release still runs.
func (t *Table) Holds(workspace, task string) bool {
	h := kotorun.HolderFor(workspace)
	if h.Arg() == "" || task == "" {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	e := t.entries[h.Arg()]
	return e != nil && e.task == task && e.leased.Arg() != ""
}

// dropLease queues the release of the lease held and forgets the outcome,
// so the next take for a task starts afresh.
func (e *entry) dropLease() {
	if e.leased.Arg() != "" {
		e.releases = append(e.releases, e.leased)
	}
	e.leased = niwarun.SessionID{}
	e.outcome = ""
	e.started = time.Time{}
	e.heldStarted = time.Time{}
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

// Run ticks every Tick until ctx ends, then shuts down: it starts no take,
// releases every lease the table holds or has queued, and returns within
// ShutdownBound and niwarun.KillWait of ctx ending.
//
// The takes and releases run on a context of their own, which ctx ending
// doesn't cancel: a take in flight then is left to answer, so a lease it
// takes is released too. That context is cancelled, killing what still
// runs, only once ShutdownBound has passed.
func (t *Table) Run(ctx context.Context) {
	runs, cut := context.WithCancel(context.WithoutCancel(ctx))
	defer cut()
	tk := time.NewTicker(Tick)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			t.shutdown(runs, cut)
			return
		case <-tk.C:
			// A tick and the end of ctx can be ready together; no take
			// starts once ctx has ended.
			if ctx.Err() == nil {
				t.tick(runs)
			}
		}
	}
}

// shutdown marks the table closing, releases the leases of every entry
// nothing runs for, and waits for those releases and the runs in flight,
// whose ends release their entries' leases in turn. At ShutdownBound it
// cancels runs, which kills the koto runs left, and waits at most
// niwarun.KillWait more for them to return. A release cut off this way
// isn't tried again: its lease lapses on koto's clock.
func (t *Table) shutdown(runs context.Context, cut context.CancelFunc) {
	t.mu.Lock()
	t.closing = true
	for _, e := range t.entries {
		t.releaseAll(runs, e)
	}
	t.mu.Unlock()

	done := make(chan struct{})
	go func() {
		t.runs.Wait()
		close(done)
	}()
	bound := time.NewTimer(ShutdownBound)
	defer bound.Stop()
	select {
	case <-done:
		return
	case <-bound.C:
	}
	cut()
	killed := time.NewTimer(niwarun.KillWait)
	defer killed.Stop()
	select {
	case <-done:
	case <-killed.C:
	}
}

// releaseAll starts, while the table is closing, the release of every
// session e holds a lease on or has queued, all at once, unless a take or
// release runs for e: that run's end calls it again. The caller holds
// t.mu.
//
// Only a take sets e.leased, and a take's end calls releaseAll, so once
// the table is closing a page word that reaches Record finds no lease left
// to queue: either releaseAll already took it, or a run still in flight
// for the entry will take what the word queued when it ends.
func (t *Table) releaseAll(ctx context.Context, e *entry) {
	if !t.closing || e.taking || e.releasing {
		return
	}
	e.dropLease()
	ids := e.releases
	e.releases = nil
	// A renewal that comes back after the page left queues the session
	// the left already queued; it is released once.
	seen := map[niwarun.SessionID]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		t.runs.Add(1)
		go func() {
			defer t.runs.Done()
			_, _ = t.Koto.Release(ctx, id, e.holder)
		}()
	}
}

// tick starts, for each holder, a waiting release when none runs and a
// take when one is due, and drops the entries nothing is left to do for.
// It starts nothing once ctx has ended or the table is closing.
func (t *Table) tick(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closing {
		return
	}
	for key, e := range t.entries {
		if !e.releasing && len(e.releases) > 0 {
			id := e.releases[0]
			e.releases = e.releases[1:]
			e.releasing = true
			e.releasingID = id
			t.runs.Add(1)
			go t.release(ctx, e, id)
		}
		if takeDue(e, now) {
			e.taking = true
			e.returned = false
			t.runs.Add(1)
			go t.take(ctx, e, e.task, now)
		}
		if dropped(e, now) {
			delete(t.entries, key)
		}
	}
}

// takeDue reports whether a take should start for e at now: the page says
// present for a task and spoke within Cutoff, no take runs, and either
// nothing was tried yet for the task, koto last answered pending, the page
// just came back, or the last held or failed take started Renew ago. No
// take starts while a release waits or runs: the release may be of the
// same session (left, then present again), and run after the take it
// would drop the lease the page is told is held.
func takeDue(e *entry, now time.Time) bool {
	if e.state != Present || e.task == "" || now.Sub(e.lastWord) >= Cutoff {
		return false
	}
	if e.taking || e.releasing || len(e.releases) > 0 {
		return false
	}
	switch {
	case e.outcome == "", e.outcome == kotorun.LeasePending, e.returned:
		return true
	}
	return now.Sub(e.started) >= Renew
}

// dropped reports whether e can go: nothing runs or waits for it, and
// either the page left or it holds no lease and the page has been quiet
// for Cutoff. A lease whose last take started Lapse ago is gone on koto's
// clock, so it counts as none.
func dropped(e *entry, now time.Time) bool {
	if e.taking || e.releasing || len(e.releases) > 0 {
		return false
	}
	if e.state == Left {
		return true
	}
	holds := e.leased.Arg() != "" && now.Sub(e.heldStarted) < Lapse
	return !holds && now.Sub(e.lastWord) >= Cutoff
}

// take finds task's session and runs koto's lease take on it, then records
// the outcome. The session is looked up on every take, so a renewal finds
// a session id that changed (a resume or a cleared context): the old id's
// lease is released and the new one taken. A take that comes back for a
// task the page has since left is released at once.
func (t *Table) take(ctx context.Context, e *entry, task string, start time.Time) {
	defer t.runs.Done()
	id, found := t.session(ctx, e.workspace, task)
	if !found {
		// The listing doesn't name a session for the task yet; look again
		// on the next tick.
		t.mu.Lock()
		e.taking = false
		if e.task == task {
			e.outcome = kotorun.LeasePending
		}
		t.releaseAll(ctx, e)
		t.mu.Unlock()
		return
	}

	t.mu.Lock()
	if e.task == task && e.leased.Arg() != "" && e.leased != id {
		e.releases = append(e.releases, e.leased)
		e.leased = niwarun.SessionID{}
	}
	t.mu.Unlock()

	outcome := kotorun.LeaseOutcome(t.Koto.Lease(ctx, id, e.holder))

	t.mu.Lock()
	defer t.mu.Unlock()
	e.taking = false
	// While the table is closing, what this take leaves held or queued is
	// released as soon as nothing else runs for the holder.
	defer t.releaseAll(ctx, e)
	if e.task != task || e.state == Left {
		// The page moved on while the take ran: what it took goes.
		if outcome == kotorun.LeaseHeld {
			e.releases = append(e.releases, id)
		}
		return
	}
	if outcome == kotorun.LeaseHeld {
		// The page may have switched away and back while the take ran,
		// queueing a release of this same session. A queued one is
		// dropped. One already running may reach koto after the take, so
		// the take doesn't count: the next tick after that release takes
		// again.
		e.unqueue(id)
		if e.releasing && e.releasingID == id {
			e.outcome = kotorun.LeasePending
			e.returned = true
			return
		}
	}
	e.outcome = outcome
	switch outcome {
	case kotorun.LeaseHeld:
		e.leased = id
		e.started = start
		e.heldStarted = start
	case kotorun.LeaseFailed:
		e.started = start
	}
}

// session finds the session id of task in workspace in the listing,
// matching both as the route checked them, so a task id another workspace
// also uses never leads to that workspace's session.
func (t *Table) session(ctx context.Context, workspace, task string) (niwarun.SessionID, bool) {
	if t.Tasks == nil {
		return niwarun.SessionID{}, false
	}
	found, ok := t.Tasks(ctx)
	if !ok {
		return niwarun.SessionID{}, false
	}
	for _, tk := range found {
		if tk.Entry.ID != task || tk.Entry.WorkspaceRoot != workspace {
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
	_, _ = t.Koto.Release(ctx, id, e.holder)
	t.mu.Lock()
	e.releasing = false
	e.releasingID = niwarun.SessionID{}
	t.releaseAll(ctx, e)
	t.mu.Unlock()
}
