package held

import (
	"context"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// lockedDetail is niwa's detail for a concurrency refusal.
const lockedDetail = "niwa retask holds the instance lock"

var (
	busyAnswer      = niwarun.Answer{Outcome: niwarun.Refused, Reason: "busy", Detail: busyDetail}
	lockedAnswer    = niwarun.Answer{Outcome: niwarun.Refused, Reason: "concurrency", Detail: lockedDetail}
	deliveredAnswer = niwarun.Answer{Outcome: niwarun.Delivered}
)

// waits fails the test unless the held message still waits.
func waits(t *testing.T, s *Store, when string) {
	t.Helper()
	if got := s.All()["d1"]; got.State != pagedata.HeldWaiting || got.Text != "heron" {
		t.Fatalf("%s the message is %+v, want it waiting", when, got)
	}
}

// returned fails the test unless the message was handed back with reason and
// detail.
func returned(t *testing.T, s *Store, when, reason, detail string) {
	t.Helper()
	if got := s.All()["d1"]; got.State != pagedata.HeldReturned || got.Reason != reason || got.Detail != detail || got.Text != "heron" {
		t.Fatalf("%s the message is %+v, want it returned with %s and niwa's detail", when, got, reason)
	}
}

// With both answers that pass by themselves, busy and concurrency, a held
// message stays held and is tried again no sooner than the usual delay, and
// once niwa takes it, it's delivered exactly once.
func TestAPassingRefusalKeepsTheMessageUntilItsDelivered(t *testing.T) {
	for _, c := range []struct {
		answer niwarun.Answer
		mark   string
		delay  time.Duration
	}{
		{busyAnswer, pagedata.MarkYourTurn, Settle},
		{busyAnswer, pagedata.MarkWorking, Retry},
		{lockedAnswer, pagedata.MarkYourTurn, Settle},
		{lockedAnswer, pagedata.MarkNotRunning, Settle},
		{lockedAnswer, pagedata.MarkWorking, Retry},
	} {
		t.Run(c.answer.Reason+" "+c.mark, func(t *testing.T) {
			dl, s, clk, r, mark := busyLoop(t)
			r.answer, *mark = c.answer, c.mark
			run(dl, clk, 41*time.Second)
			waits(t, s, "after 41 seconds of refusals")
			tried := r.count()
			// The first try can come at once or after one delay.
			if most := int(41*time.Second/c.delay) + 1; tried < most-1 || tried > most {
				t.Fatalf("%d tries in 41 seconds, want one each %s", tried, c.delay)
			}
			r.answer = deliveredAnswer
			run(dl, clk, 5*time.Minute)
			if got := s.All()["d1"]; got.State != pagedata.HeldDelivered || got.Text != "heron" {
				t.Fatalf("once niwa takes it the message is %+v, want it delivered", got)
			}
			if n := r.count() - tried; n != 1 {
				t.Fatalf("niwa took the message %d times, want once", n)
			}
		})
	}
}

// Concurrency refusals that go on for LockedLimit hand the message back with
// niwa's reason and detail, and not before, whatever the session's mark.
func TestConcurrencyHandsTheMessageBackAtItsLimit(t *testing.T) {
	for _, m := range []string{pagedata.MarkYourTurn, pagedata.MarkWorking} {
		t.Run(m, func(t *testing.T) {
			dl, s, c, r, mark := busyLoop(t)
			r.answer, *mark = lockedAnswer, m
			run(dl, c, LockedLimit)
			waits(t, s, "just before the limit")
			run(dl, c, 2*Retry+time.Second)
			returned(t, s, "past the limit", "concurrency", lockedDetail)
			n := r.count()
			run(dl, c, time.Minute)
			if r.count() != n {
				t.Fatal("a returned message was tried again")
			}
		})
	}
}

// The limit is longer than an interrupt of bunki's own can hold the lock.
func TestTheLockedLimitOutlastsBunkisOwnRetask(t *testing.T) {
	if LockedLimit <= niwarun.RetaskTimeout+niwarun.KillWait {
		t.Fatalf("LockedLimit is %s, and bunki's own retask can run for %s", LockedLimit, niwarun.RetaskTimeout+niwarun.KillWait)
	}
}

// When niwa's answer changes from busy to concurrency or back, the new
// answer's time starts then: neither runs on from the other's start, nor from
// its own before the change.
func TestNeitherClockRunsOnFromTheOther(t *testing.T) {
	t.Run("busy, then concurrency", func(t *testing.T) {
		dl, s, c, r, _ := busyLoop(t)
		run(dl, c, 50*time.Second)
		r.answer = lockedAnswer
		run(dl, c, LockedLimit-10*time.Second)
		waits(t, s, "50 seconds of busy and most of the other limit later")
		run(dl, c, 20*time.Second)
		returned(t, s, "past concurrency's own limit", "concurrency", lockedDetail)
	})
	t.Run("concurrency, then busy", func(t *testing.T) {
		dl, s, c, r, _ := busyLoop(t)
		r.answer = lockedAnswer
		run(dl, c, LockedLimit-10*time.Second)
		r.answer = busyAnswer
		run(dl, c, 50*time.Second)
		waits(t, s, "50 seconds into busy")
		run(dl, c, 20*time.Second)
		returned(t, s, "past busy's own minute", "busy-at-turn-end", busyDetail)
	})
	t.Run("each comes back after the other", func(t *testing.T) {
		dl, s, c, r, _ := busyLoop(t)
		for range 3 {
			r.answer = busyAnswer
			run(dl, c, 50*time.Second)
			r.answer = lockedAnswer
			run(dl, c, LockedLimit-10*time.Second)
		}
		waits(t, s, "after three rounds of each, none up to its limit,")
	})
	t.Run("busy while the turn runs starts concurrency again", func(t *testing.T) {
		dl, s, c, r, mark := busyLoop(t)
		r.answer = lockedAnswer
		run(dl, c, LockedLimit-10*time.Second)
		r.answer, *mark = busyAnswer, pagedata.MarkWorking
		// Long enough for one busy attempt, and too short for RefusalGap to
		// start the time again by itself.
		n := r.count()
		run(dl, c, Retry+time.Second)
		if r.count() == n {
			t.Fatal("niwa never answered busy in between")
		}
		r.answer, *mark = lockedAnswer, pagedata.MarkYourTurn
		run(dl, c, LockedLimit-10*time.Second)
		waits(t, s, "short of a second limit")
	})
}

// While the session waits on a person nothing is tried, so niwa refuses
// nothing: that spell doesn't count, and the lock of a later interrupt gets its
// own time from its first refusal. A spell as short as the usual delay changes
// nothing.
func TestASpellWithoutAttemptsStartsTheConcurrencyTimeAgain(t *testing.T) {
	t.Run("waiting on a person", func(t *testing.T) {
		dl, s, c, r, mark := busyLoop(t)
		r.answer = lockedAnswer
		run(dl, c, 10*time.Second)
		n := r.count()
		if n == 0 {
			t.Fatal("the message wasn't tried before the wait")
		}
		*mark = pagedata.MarkWaiting
		run(dl, c, LockedLimit+time.Minute)
		if r.count() != n {
			t.Fatal("a message was tried while the session waited on a person")
		}
		*mark = pagedata.MarkNotRunning
		run(dl, c, LockedLimit-10*time.Second)
		if r.count() == n {
			t.Fatal("the message wasn't tried after the wait")
		}
		waits(t, s, "short of the limit since the wait ended")
		run(dl, c, 20*time.Second)
		returned(t, s, "past the limit since the wait ended", "concurrency", lockedDetail)
	})
	t.Run("a short wait", func(t *testing.T) {
		dl, s, c, r, mark := busyLoop(t)
		r.answer = lockedAnswer
		run(dl, c, LockedLimit-30*time.Second)
		*mark = pagedata.MarkWaiting
		run(dl, c, RefusalGap/2)
		*mark = pagedata.MarkYourTurn
		run(dl, c, 30*time.Second)
		returned(t, s, "past the limit with a short wait in it", "concurrency", lockedDetail)
	})
}

// slowRetasker answers as its retasker does, once the clock has gone on by took.
type slowRetasker struct {
	*retasker
	c    *clock
	took time.Duration
}

func (r slowRetasker) Retask(ctx context.Context, dir string, target niwarun.Target, prompt niwarun.Prompt) niwarun.Answer {
	r.c.add(r.took)
	return r.retasker.Retask(ctx, dir, target, prompt)
}

// The time niwa takes to refuse is no spell without attempts: refusals that each
// take longer than RefusalGap still hand the message back at the limit.
func TestSlowConcurrencyRefusalsStillReachTheLimit(t *testing.T) {
	dl, s, c, r, _ := busyLoop(t)
	r.answer = lockedAnswer
	dl.Niwa = slowRetasker{r, c, RefusalGap + 5*time.Second}
	run(dl, c, LockedLimit-10*time.Second)
	waits(t, s, "before the limit")
	run(dl, c, time.Minute)
	returned(t, s, "past the limit", "concurrency", lockedDetail)
}

// A restart of bunki-core doesn't start the time again when the stop is short.
// Over a longer one niwa refused nothing, and the time starts again.
func TestTheConcurrencyLimitSurvivesARestart(t *testing.T) {
	d, _ := openDir(t)
	c := &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	s := newStore(t, d, c)
	if _, err := s.Hold(task1, "heron"); err != nil {
		t.Fatal(err)
	}
	r := &retasker{answer: lockedAnswer}
	loop := func(s *Store) *Deliverer {
		dl, _, _, _, _ := busyLoop(t)
		dl.Store, dl.Niwa, dl.now = s, r, c.now
		return dl
	}
	run(loop(s), c, LockedLimit-20*time.Second)
	waits(t, s, "before the restart")

	s = newStore(t, d, c)
	waits(t, s, "after the restart")
	run(loop(s), c, 40*time.Second)
	returned(t, s, "40 seconds after the restart", "concurrency", lockedDetail)

	if _, err := s.Hold(task1, "heron"); err != nil {
		t.Fatal(err)
	}
	run(loop(s), c, LockedLimit-20*time.Second)
	c.add(RefusalGap + time.Second)
	s = newStore(t, d, c)
	run(loop(s), c, 40*time.Second)
	waits(t, s, "40 seconds after a long stop")
}

// While niwa refuses it with concurrency, a message is still added to and
// still taken back, and what's taken back isn't sent.
func TestAMessageWaitingOnALockIsAddedToAndTakenBack(t *testing.T) {
	dl, s, c, r, _ := busyLoop(t)
	r.answer = lockedAnswer
	run(dl, c, 20*time.Second)
	if _, err := s.Hold(task1, "egret"); err != nil {
		t.Fatal(err)
	}
	if got := s.All()["d1"]; got.State != pagedata.HeldWaiting || got.Text != "heron\n\negret" {
		t.Fatalf("with a second message held it's %+v, want both waiting", got)
	}
	text, err := s.Withdraw("d1")
	if err != nil || text != "heron\n\negret" {
		t.Fatalf("taking it back = %q %v, want both texts", text, err)
	}
	n := r.count()
	r.answer = deliveredAnswer
	run(dl, c, time.Minute)
	if r.count() != n {
		t.Fatal("a message that was taken back was sent")
	}
}

// An answer that comes late changes nothing once the message it's for is no
// longer the one being sent.
func TestALateConcurrencyAnswerPutsNothingBack(t *testing.T) {
	dl, s, _, r, _ := busyLoop(t)
	r.answer, r.release = lockedAnswer, make(chan struct{})
	dl.tick(context.Background())
	if got := s.All()["d1"]; got.State != pagedata.HeldSending {
		t.Fatalf("the message is %+v, want it being sent", got)
	}
	// The attempt is finished some other way before niwa's answer is in.
	if err := s.finish("d1", deliveredAnswer); err != nil {
		t.Fatal(err)
	}
	close(r.release)
	dl.wg.Wait()
	if got := s.All()["d1"]; got.State != pagedata.HeldDelivered || got.LockedSince != "" {
		t.Fatalf("after the late answer the message is %+v, want it delivered still", got)
	}
}
