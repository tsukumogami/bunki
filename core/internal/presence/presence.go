// Package presence holds a koto lease on the session of the task the owner
// has open while the page says the owner is there, and releases it when the
// page says the owner left. The page's word reaches the Table through
// POST /api/presence; a one-second loop (Run) takes and releases the leases
// through kotorun, so no route ever waits on koto.
//
// One entry is kept per holder, the label a workspace's leases are held
// under (kotorun.HolderFor), so the table never holds more than one entry
// per workspace niwa lists. A take holds the lease for 120 seconds on
// koto's clock; nothing renews it yet, so a held lease lapses there two
// minutes after its take unless the page says left first.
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

	mu      sync.Mutex
	entries map[string]*entry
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

	// leased is the session the holder's lease is on, zero when none is
	// held for task. outcome is the last take's outcome for task, "" before
	// any.
	leased  niwarun.SessionID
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
	e.state = state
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
// releases in flight, which ctx ending cuts short.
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
// take when one is due, and drops the entries of workspaces the page left
// once nothing is left to do for them.
func (t *Table) tick(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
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
		if takeDue(e) {
			e.taking = true
			t.runs.Add(1)
			go t.take(ctx, e, e.task)
		}
		if e.state == Left && !e.taking && !e.releasing && len(e.releases) == 0 {
			delete(t.entries, key)
		}
	}
}

// takeDue reports whether a take should start for e now: the page says
// present for a task, no take runs, and nothing was tried yet for the task
// or koto last answered pending. A take that held or failed isn't run
// again. No take starts while a release waits or runs: the release may be
// of the same session (left, then present again), and run after the take
// it would drop the lease the page is told is held.
func takeDue(e *entry) bool {
	if e.state != Present || e.task == "" || e.taking || e.releasing || len(e.releases) > 0 {
		return false
	}
	return e.outcome == "" || e.outcome == kotorun.LeasePending
}

// take finds task's session and runs koto's lease take on it, then records
// the outcome. A take that comes back for a task the page has since left
// is released at once.
func (t *Table) take(ctx context.Context, e *entry, task string) {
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
		t.mu.Unlock()
		return
	}

	outcome := kotorun.LeaseOutcome(t.Koto.Lease(ctx, id, e.holder))

	t.mu.Lock()
	defer t.mu.Unlock()
	e.taking = false
	if e.task != task || e.state == Left {
		// The page moved on while the take ran: what it took goes.
		if outcome == kotorun.LeaseHeld {
			e.releases = append(e.releases, id)
		}
		return
	}
	e.outcome = outcome
	if outcome == kotorun.LeaseHeld {
		e.leased = id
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
	t.mu.Unlock()
}
