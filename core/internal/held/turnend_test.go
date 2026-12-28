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

// The minute counts only while niwa goes on refusing. While the session waits
// on a person nothing is tried, so a busy after that spell starts the minute
// again. A spell as short as the usual delay changes nothing.
func TestASpellWithoutAttemptsStartsTheBusyMinuteAgain(t *testing.T) {
	t.Run("waiting on a person", func(t *testing.T) {
		dl, s, c, r, mark := busyLoop(t)
		run(dl, c, 10*time.Second)
		n := r.count()
		if n == 0 {
			t.Fatal("the message wasn't tried before the wait")
		}
		*mark = pagedata.MarkWaiting
		run(dl, c, BusyTurnEnded+10*time.Second)
		if r.count() != n {
			t.Fatal("a message was tried while the session waited on a person")
		}
		*mark = pagedata.MarkNotRunning
		run(dl, c, 50*time.Second)
		if r.count() == n {
			t.Fatal("the message wasn't tried after the wait")
		}
		if got := s.All()["d1"]; got.State != pagedata.HeldWaiting {
			t.Fatalf("50 seconds of busy after the wait it's %+v, want that the message is still waiting", got)
		}
		run(dl, c, 20*time.Second)
		returned(t, s, "past a minute of busy after the wait", "busy-at-turn-end", busyDetail)
	})
	t.Run("a short wait", func(t *testing.T) {
		dl, s, c, _, mark := busyLoop(t)
		run(dl, c, 40*time.Second)
		*mark = pagedata.MarkWaiting
		run(dl, c, Retry)
		*mark = pagedata.MarkYourTurn
		run(dl, c, 20*time.Second)
		returned(t, s, "past a minute of busy with a short wait in it", "busy-at-turn-end", busyDetail)
	})
}

// The time niwa takes to refuse is no spell without attempts: slow busy
// refusals still hand the message back after their minute.
func TestSlowBusyRefusalsStillReachTheMinute(t *testing.T) {
	dl, s, c, r, _ := busyLoop(t)
	dl.Niwa = slowRetasker{r, c, RefusalGap + 5*time.Second}
	run(dl, c, 50*time.Second)
	waits(t, s, "before a minute of refusals")
	run(dl, c, time.Minute)
	returned(t, s, "past a minute of refusals", "busy-at-turn-end", busyDetail)
}

// A short stop of bunki-core doesn't start the minute again. Over a longer one
// niwa refused nothing, and the minute starts again.
func TestTheBusyMinuteSurvivesARestart(t *testing.T) {
	for _, l := range []struct {
		name    string
		stopped time.Duration
		state   string
	}{
		{"a short stop", Retry, pagedata.HeldReturned},
		{"a long stop", RefusalGap + time.Second, pagedata.HeldWaiting},
	} {
		t.Run(l.name, func(t *testing.T) {
			d, _ := openDir(t)
			c := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
			s := newStore(t, d, c)
			if _, err := s.Hold(task1, "heron"); err != nil {
				t.Fatal(err)
			}
			dl, _, _, _, _ := busyLoop(t)
			dl.Store, dl.now = s, c.now
			run(dl, c, 40*time.Second)
			waits(t, s, "before the stop")

			c.add(l.stopped)
			s = newStore(t, d, c)
			dl.Store = s
			run(dl, c, 30*time.Second)
			if got := s.All()["d1"]; got.State != l.state || got.Text != "heron" {
				t.Fatalf("30 seconds after the stop the message is %+v, want it %s", got, l.state)
			}
		})
	}
}

// A bunki up to v0.14.0 wrote busy_since and no refused_last. Such a message
// isn't handed back on the first busy after the update: its minute starts again
// once, and then ends as usual.
func TestABusyMinuteFromAnOlderFileStartsAgainOnce(t *testing.T) {
	d, _ := openDir(t)
	c := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	s := newStore(t, d, c)
	if _, err := s.Hold(task1, "heron"); err != nil {
		t.Fatal(err)
	}
	dl, _, _, _, _ := busyLoop(t)
	dl.Store, dl.now = s, c.now
	run(dl, c, 40*time.Second)
	k, _ := s.get("d1")
	if k.Held.BusySince == "" || k.Held.RefusedLast == "" {
		t.Fatalf("after 40 seconds of busy the message is %+v, want both times set", k.Held)
	}
	k.Held.RefusedLast = ""
	if err := s.put("d1", k); err != nil {
		t.Fatal(err)
	}

	s = newStore(t, d, c)
	dl.Store = s
	run(dl, c, 50*time.Second)
	waits(t, s, "50 seconds after the update")
	run(dl, c, 30*time.Second)
	returned(t, s, "past a minute after the update", "busy-at-turn-end", busyDetail)
}
