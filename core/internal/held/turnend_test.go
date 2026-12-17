package held

import (
	"context"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

// busyDetail is niwa's detail for a busy refusal, as niwa v0.56.0 words it.
const busyDetail = "session s1 is in the middle of a turn; retask hands a worker its next task once it is idle and doesn't queue one."

// busyLoop is a Deliverer whose niwa refuses every retask as busy and whose
// task reads *mark.
func busyLoop(t *testing.T) (*Deliverer, *Store, *clock, *retasker, *string) {
	t.Helper()
	d, _ := openDir(t)
	c := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	s := newStore(t, d, c)
	if _, err := s.Hold(task1, "heron"); err != nil {
		t.Fatal(err)
	}
	listed := []tasks.Task{{Entry: pagedata.TaskEntry{ID: "d1"}, Session: tasks.Session{SessionID: "s1", WorkspaceRoot: ws, Exists: "yes"}}}
	mark := pagedata.MarkYourTurn
	r := &retasker{answer: niwarun.Answer{Outcome: niwarun.Refused, Reason: "busy", Detail: busyDetail}}
	dl := &Deliverer{
		Store: s, Niwa: r, now: c.now,
		Tasks: func(context.Context) ([]tasks.Task, bool) { return listed, true },
		Mark:  func(tasks.Task) string { return mark },
	}
	return dl, s, c, r, &mark
}

// run ticks the loop once a second for d.
func run(dl *Deliverer, c *clock, d time.Duration) {
	for end := c.now().Add(d); c.now().Before(end); c.add(time.Second) {
		dl.tick(context.Background())
		dl.wg.Wait()
	}
}

// A reply at Your turn that niwa keeps refusing as busy comes back to the
// person with the reason and niwa's detail, rather than being held without
// end.
func TestBusyAtTurnEndHandsTheMessageBack(t *testing.T) {
	dl, s, c, r, _ := busyLoop(t)
	run(dl, c, 7*time.Minute)
	got := s.All()["d1"]
	if got.State == pagedata.HeldWaiting {
		t.Fatalf("the reply was still held seven minutes later, after %d busy refusals at Your turn", r.count())
	}
	if got.State != pagedata.HeldReturned || got.Reason != "busy-at-turn-end" || got.Detail != busyDetail || got.Text != "heron" {
		t.Fatalf("held message = %+v, want returned/busy-at-turn-end with niwa's detail and its text", got)
	}
}

// The hand-back comes only once busy refusals at the turn's end have gone on
// for BusyTurnEnded, and not before.
func TestBusyAtTurnEndWaitsItsMinute(t *testing.T) {
	dl, s, c, r, _ := busyLoop(t)
	run(dl, c, 55*time.Second)
	if got := s.All()["d1"]; got.State != pagedata.HeldWaiting {
		t.Fatalf("after 55 seconds of busy refusals: %+v, want still waiting", got)
	}
	if r.count() < 2 {
		t.Fatalf("%d retasks in 55 seconds at Your turn, want several", r.count())
	}
	run(dl, c, 15*time.Second)
	if got := s.All()["d1"]; got.State != pagedata.HeldReturned {
		t.Fatalf("after 70 seconds of busy refusals: %+v, want returned", got)
	}
}

// A busy refusal while bunki reads the session as working is the usual hold:
// it never hands the message back, and it starts the minute again.
func TestBusyWhileWorkingKeepsHolding(t *testing.T) {
	dl, s, c, r, mark := busyLoop(t)
	run(dl, c, 50*time.Second)
	*mark = pagedata.MarkWorking
	run(dl, c, 10*time.Minute)
	if got := s.All()["d1"]; got.State != pagedata.HeldWaiting {
		t.Fatalf("a working session's message after ten minutes of busy: %+v, want waiting", got)
	}
	n := r.count()
	*mark = pagedata.MarkYourTurn
	run(dl, c, 50*time.Second)
	if got := s.All()["d1"]; got.State != pagedata.HeldWaiting {
		t.Fatalf("50 seconds into a new run of busy at Your turn: %+v, want waiting", got)
	}
	if r.count() == n {
		t.Fatal("no retask at Your turn after the session read working")
	}
	run(dl, c, 15*time.Second)
	if got := s.All()["d1"]; got.State != pagedata.HeldReturned || got.Reason != "busy-at-turn-end" {
		t.Fatalf("after a minute of busy at Your turn again: %+v, want returned", got)
	}
}
