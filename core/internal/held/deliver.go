package held

import (
	"context"
	"sync"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/refusal"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// Delivery timing.
const (
	// Tick is how often the loop looks at the waiting messages.
	Tick = time.Second
	// Settle is the least time between two attempts on one task, and how
	// long after the last attempt a task whose turn has ended is tried.
	Settle = 5 * time.Second
	// Retry is how long after the last attempt a message is tried whatever
	// the task's mark.
	Retry = 10 * time.Second
	// BusyTurnEnded is how long niwa may go on refusing a message as busy
	// while bunki reads the task's turn as ended before the message is
	// handed back. niwa can read a session busy from a stale harness record
	// after its turn has ended, and holding the message then would never
	// end.
	BusyTurnEnded = time.Minute
	// LockedLimit is how long niwa may go on refusing a message with
	// concurrency before it's handed back. The command with the session's
	// lock is likely to be bunki's own retask for a message sent with an
	// interrupt, which waits for the old turn to stop and the new one to
	// start. bunki ends that retask after niwarun.RetaskTimeout, and it was
	// running by the first refusal, so this long after it that retask is over;
	// Retry on top covers the moment bunki waits for a retask it ended. Another
	// interrupt sent right after it can have the lock by then, and a retask
	// somebody runs in a terminal has no such end and can outlast this: the
	// message is then handed back, and can be sent again.
	LockedLimit = niwarun.RetaskTimeout + Retry
	// RefusalGap is the longest time between a refusal that BusyTurnEnded or
	// LockedLimit counts and the next attempt that still counts as niwa going on
	// refusing. A message that may be tried is tried by Retry after its last
	// attempt; twice that means the loop had stopped trying, for a session
	// waiting on a person, a bunki-core that wasn't running or a computer that
	// slept.
	RefusalGap = 2 * Retry
)

// Retasker sends a prompt to a session. niwarun.Runner is the real one.
type Retasker interface {
	Retask(ctx context.Context, dir string, target niwarun.Target, prompt niwarun.Prompt) niwarun.Answer
}

// Deliverer is the loop that delivers held messages.
type Deliverer struct {
	Store *Store
	Niwa  Retasker
	// Tasks is the task list as niwa last reported it, however long ago,
	// false when it never has. Each task's mark is read afresh, through
	// Mark.
	Tasks func(ctx context.Context) ([]tasks.Task, bool)
	// Mark marks one task, through the Marker the task list uses.
	Mark func(t tasks.Task) string
	// Waiting, when set, says whether a task's session is waiting on a
	// person now. It's asked once a message is due, right before it's sent:
	// working out the mark can take a while, and the session may have
	// stopped on a request or a question since.
	Waiting func(t tasks.Task) bool
	// RunsItself, when set, says whether bunki holds a task's process itself.
	// It's asked before anything else: such a message is handed back, and
	// never goes to niwa.
	RunsItself func(id string) bool
	// Refused, when set, is told each refusal niwa gives a delivery, by
	// task id and reason word, so the task list can stop offering to send
	// to a task that can't take messages.
	Refused func(id, reason string)
	// Sent, when set, is told of each delivery niwa took or may have taken
	// (refusal.Unsure), once its answer is recorded, so the sessions are
	// listed again.
	Sent func()
	// Begin, when set, counts an attempt in with bunki-core's other niwa
	// runs, as api.Server.BeginRun does, so that shutdown gives its retask
	// the same grace as a send from the page: it returns the context the
	// retask runs under and the function that counts it out, or false once
	// bunki-core is stopping, when no attempt starts. Without it a retask
	// runs under the loop's context and ends the moment the loop does.
	Begin func() (context.Context, func(), bool)

	now func() time.Time

	mu       sync.Mutex
	inFlight map[string]bool
	wg       sync.WaitGroup
}

// Run ticks every Tick until ctx ends, then waits for the attempts in
// flight. An attempt that's stopped is returned as unreadable, as a crash
// would leave it: with Begin, by bunki-core's shutdown once the grace is
// over, and without it by ctx ending.
func (d *Deliverer) Run(ctx context.Context) {
	t := time.NewTicker(Tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			d.wg.Wait()
			return
		case <-t.C:
			d.tick(ctx)
		}
	}
}

func (d *Deliverer) clock() time.Time {
	if d.now != nil {
		return d.now()
	}
	return time.Now()
}

// tick tries each waiting message that is due.
func (d *Deliverer) tick(ctx context.Context) {
	var waiting []string
	all := d.Store.All()
	for id, m := range all {
		if m.State == pagedata.HeldWaiting && !d.busy(id) {
			waiting = append(waiting, id)
		}
	}
	if len(waiting) == 0 {
		return
	}
	listed, _ := d.Tasks(ctx)
	now := d.clock()
	for _, id := range waiting {
		m := all[id]
		if d.RunsItself != nil && d.RunsItself(id) {
			d.giveBack(id, m, refusal.OwnSession)
			continue
		}
		t := task(id, m, listed)
		mark := pagedata.MarkUnknown
		if d.Mark != nil {
			mark = d.Mark(t)
		}
		if mark == pagedata.MarkGone {
			d.giveBack(id, m, refusal.SessionGone)
			continue
		}
		if !due(m, mark, now) {
			continue
		}
		if d.Waiting != nil && d.Waiting(t) {
			// Sending now would decline what the session has stopped on.
			// Nothing was tried, so once the wait is over the message goes
			// under the usual rules, with no delay added.
			continue
		}
		d.attempt(ctx, id, m, mark == pagedata.MarkYourTurn || mark == pagedata.MarkNotRunning)
	}
}

// task is the listed task with id, or one made from the held file when the
// task isn't listed: then niwa hasn't said whether it exists.
func task(id string, m Message, listed []tasks.Task) tasks.Task {
	for _, t := range listed {
		if t.Entry.ID == id {
			return t
		}
	}
	return tasks.Task{
		Entry:   pagedata.TaskEntry{ID: id, Name: m.Name, WorkspaceRoot: m.Workspace},
		Session: tasks.Session{SessionID: m.SessionID, WorkspaceRoot: m.Workspace},
	}
}

// giveBack hands task id's waiting message back, as returned with reason,
// through the same path a refusal takes, for a session niwa isn't asked about:
// its Claude Code job is gone, or bunki runs it itself. read is the message as
// this pass read it: one held since then isn't handed back on what the pass
// knew before.
func (d *Deliverer) giveBack(id string, read Message, reason string) {
	if _, ok, err := d.Store.beginAsRead(id, read); err != nil || !ok {
		return
	}
	_ = d.Store.finish(id, niwarun.Answer{Outcome: niwarun.Refused, Reason: reason})
}

// due reports whether a waiting message should be tried now: when its
// task's turn has ended or it isn't running and Settle has passed since the
// last attempt, or when Retry has passed since the last attempt, or since
// it was held if there's been none. A message for a task marked Waiting is
// never due, however long it has waited: delivering it would decline the
// request or question the session is stopped on. Nor is one for a task
// marked gone: tick hands that back instead.
func due(m Message, mark string, now time.Time) bool {
	if mark == pagedata.MarkWaiting || mark == pagedata.MarkGone {
		return false
	}
	last, tried := parse(m.LastAttempt)
	if tried && now.Sub(last) < Settle {
		return false
	}
	if mark == pagedata.MarkYourTurn || mark == pagedata.MarkNotRunning {
		return true
	}
	if !tried {
		if created, ok := parse(m.Created); ok {
			last = created
		} else {
			return true
		}
	}
	return now.Sub(last) >= Retry
}

func parse(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, s)
	return t, err == nil
}

func (d *Deliverer) busy(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.inFlight[id]
}

// attempt marks the message sending and runs one retask for it in the
// background; the task's mutex isn't held while niwa runs. read is the message
// as this pass read it; when another is held by now, or this one has been
// tried since, nothing is sent and the next pass decides. turnEnded says
// the task's mark read its turn as ended when the attempt was made. With
// Begin, the retask runs under the context it gives and is counted out once
// its answer is recorded; when Begin refuses, bunki-core is stopping and
// the message is left waiting, untouched, for the next start.
func (d *Deliverer) attempt(ctx context.Context, id string, read Message, turnEnded bool) {
	done := func() {}
	if d.Begin != nil {
		runCtx, end, ok := d.Begin()
		if !ok {
			return
		}
		ctx, done = runCtx, end
	}
	m, ok, err := d.Store.beginAsRead(id, read)
	if err != nil || !ok {
		done()
		return
	}
	d.mu.Lock()
	if d.inFlight == nil {
		d.inFlight = map[string]bool{}
	}
	d.inFlight[id] = true
	d.mu.Unlock()
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		defer done()
		defer func() {
			d.mu.Lock()
			delete(d.inFlight, id)
			d.mu.Unlock()
		}()
		answer := d.send(ctx, m)
		_ = d.Store.finishAt(id, answer, turnEnded)
		if answer.Outcome == niwarun.Refused && d.Refused != nil {
			d.Refused(id, answer.Reason)
		}
		if (answer.Outcome != niwarun.Refused || refusal.Unsure(answer.Reason)) && d.Sent != nil {
			d.Sent()
		}
	}()
}

// send runs retask for m, or answers unreadable when m's target or text
// isn't one niwa can take.
func (d *Deliverer) send(ctx context.Context, m Message) niwarun.Answer {
	target, err := niwarun.NewTarget(m.Target)
	if err != nil {
		return niwarun.Answer{Outcome: niwarun.Unreadable}
	}
	prompt, err := niwarun.NewPrompt(m.Text)
	if err != nil {
		return niwarun.Answer{Outcome: niwarun.Unreadable}
	}
	return d.Niwa.Retask(ctx, m.Workspace, target, prompt)
}
