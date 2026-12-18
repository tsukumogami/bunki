package presence

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/tasks"
)

const (
	root = "/home/dev/ws"
	task = "task-1"
	sid  = "7f3c2a10-4b5d-4e6f-8a9b-0c1d2e3f4a5b"
)

var holder = kotorun.HolderFor(root).Arg()

// fakeKoto records each run as "lease <id> <holder>" or "release <id>
// <holder>" and answers a lease with answer, or blocks it until gate is
// closed when gate is set.
type fakeKoto struct {
	mu     sync.Mutex
	calls  []string
	answer kotorun.Result
	err    error
	gate   chan struct{}
}

func (k *fakeKoto) Lease(ctx context.Context, id niwarun.SessionID, h kotorun.Holder) (kotorun.Result, error) {
	k.mu.Lock()
	k.calls = append(k.calls, "lease "+id.Arg()+" "+h.Arg())
	gate, answer, err := k.gate, k.answer, k.err
	k.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return kotorun.Result{}, ctx.Err()
		}
	}
	return answer, err
}

func (k *fakeKoto) Release(ctx context.Context, id niwarun.SessionID, h kotorun.Holder) (kotorun.Result, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.calls = append(k.calls, "release "+id.Arg()+" "+h.Arg())
	return kotorun.Result{Stdout: []byte(`{}`)}, nil
}

func (k *fakeKoto) take() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	out := k.calls
	k.calls = nil
	return out
}

func (k *fakeKoto) set(answer kotorun.Result, err error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.answer, k.err = answer, err
}

var (
	held      = kotorun.Result{Stdout: []byte(`{"mode":"interactive"}`)}
	noAnchor  = kotorun.Result{Stdout: []byte(`{"error":{"code":"no_anchor"}}`), ExitCode: 2}
	refused   = kotorun.Result{Stdout: []byte(`{"error":{"code":"in_session"}}`), ExitCode: 2}
	leaseCall = "lease " + sid + " " + holder
	freeCall  = "release " + sid + " " + holder
)

// listing is a task list naming each task id in root with its session id,
// plus the tasks of other workspaces in elsewhere.
type listing struct {
	mu        sync.Mutex
	byID      map[string]string
	elsewhere []tasks.Task
}

func (l *listing) set(id, session string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.byID[id] = session
}

func (l *listing) read(context.Context) ([]tasks.Task, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := slices.Clone(l.elsewhere)
	for id, s := range l.byID {
		out = append(out, tasks.Task{Entry: pagedata.TaskEntry{ID: id, WorkspaceRoot: root}, Session: tasks.Session{SessionID: s, WorkspaceRoot: root}})
	}
	return out, true
}

// harness is a table on a fake koto and listing, ticked by hand.
type harness struct {
	t     *testing.T
	table *Table
	koto  *fakeKoto
	list  *listing
}

func newHarness(t *testing.T) *harness {
	h := &harness{t: t, koto: &fakeKoto{answer: held}, list: &listing{byID: map[string]string{task: sid}}}
	h.table = New(h.koto, h.list.read)
	return h
}

// step runs one tick to its end.
func (h *harness) step() {
	h.table.tick(context.Background())
	h.table.runs.Wait()
}

// expect checks the runs koto made since the last expect, in any order:
// a take and a release run side by side.
func (h *harness) expect(want ...string) {
	h.t.Helper()
	got := h.koto.take()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		h.t.Fatalf("koto ran %q, want %q", got, want)
	}
}

func (h *harness) say(task, state, want string) {
	h.t.Helper()
	if got := h.table.Record(root, task, state); got != want {
		h.t.Fatalf("%s for %q answered %q, want %q", state, task, got, want)
	}
}

func (h *harness) entries() int {
	h.table.mu.Lock()
	defer h.table.mu.Unlock()
	return len(h.table.entries)
}

func TestPresentTakesALeaseAndLeftReleasesIt(t *testing.T) {
	h := newHarness(t)
	h.say(task, Present, kotorun.LeasePending)
	h.step()
	h.expect(leaseCall)
	h.say(task, Present, kotorun.LeaseHeld)
	// A held lease isn't taken again on later ticks.
	h.step()
	h.expect()
	h.say(task, Left, LeaseNone)
	h.step()
	h.expect(freeCall)
	h.step()
	h.expect()
	if n := h.entries(); n != 0 {
		t.Fatalf("%d entries left after left, want none", n)
	}
	h.say(task, Left, LeaseNone)
}

func TestNoAnchorIsPendingAndTriedEachTick(t *testing.T) {
	h := newHarness(t)
	h.koto.set(noAnchor, nil)
	h.say(task, Present, kotorun.LeasePending)
	h.step()
	h.expect(leaseCall)
	h.say(task, Present, kotorun.LeasePending)
	h.step()
	h.expect(leaseCall)
	h.koto.set(held, nil)
	h.step()
	h.expect(leaseCall)
	h.say(task, Present, kotorun.LeaseHeld)
}

func TestAFailedTakeIsFailedAndNotRunAgain(t *testing.T) {
	for name, set := range map[string]func(k *fakeKoto){
		"a refusal":         func(k *fakeKoto) { k.set(refused, nil) },
		"unreadable output": func(k *fakeKoto) { k.set(kotorun.Result{Stdout: []byte("ok")}, nil) },
		"koto missing":      func(k *fakeKoto) { k.set(kotorun.Result{}, kotorun.ErrNotFound) },
		"a time-out":        func(k *fakeKoto) { k.set(kotorun.Result{}, errors.New("koto didn't finish within 3s")) },
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			set(h.koto)
			h.say(task, Present, kotorun.LeasePending)
			h.step()
			h.expect(leaseCall)
			h.say(task, Present, kotorun.LeaseFailed)
			h.step()
			h.expect()
			h.say(task, Present, kotorun.LeaseFailed)
		})
	}
}

func TestAwayKeepsTheLeaseAndItsTask(t *testing.T) {
	h := newHarness(t)
	h.say(task, Present, kotorun.LeasePending)
	h.step()
	h.expect(leaseCall)
	h.say(task, Away, kotorun.LeaseHeld)
	// An away word with no task keeps the task and its lease.
	h.say("", Away, kotorun.LeaseHeld)
	h.step()
	h.expect()
	// Coming back renews on the next tick, so the lease away let run down
	// is topped up within a second.
	h.say(task, Present, kotorun.LeaseHeld)
	h.step()
	h.expect(leaseCall)
}

func TestAwayWithNothingHeldTakesNothing(t *testing.T) {
	h := newHarness(t)
	h.say(task, Away, LeaseNone)
	h.step()
	h.expect()
	h.say(task, Present, kotorun.LeasePending)
	h.step()
	h.expect(leaseCall)
}

func TestAPresentForAnotherTaskReleasesTheOldLease(t *testing.T) {
	h := newHarness(t)
	const other, otherSID = "task-2", "9a8b7c6d-0000-4000-8000-000000000002"
	h.list.set(other, otherSID)
	h.say(task, Present, kotorun.LeasePending)
	h.step()
	h.expect(leaseCall)
	h.say(other, Present, kotorun.LeasePending)
	// The old lease goes first; the new take waits for it.
	h.step()
	h.expect(freeCall)
	h.step()
	h.expect("lease " + otherSID + " " + holder)
	h.say(other, Present, kotorun.LeaseHeld)
}

func TestLeftThenPresentReleasesBeforeTakingAgain(t *testing.T) {
	h := newHarness(t)
	h.say(task, Present, kotorun.LeasePending)
	h.step()
	h.expect(leaseCall)
	h.say(task, Left, LeaseNone)
	h.say(task, Present, kotorun.LeasePending)
	h.step()
	h.expect(freeCall)
	h.step()
	h.expect(leaseCall)
	h.say(task, Present, kotorun.LeaseHeld)
}

func TestASessionUnderAnotherWorkspaceIsNotTaken(t *testing.T) {
	h := newHarness(t)
	h.list.set(task, "")
	h.list.mu.Lock()
	h.list.elsewhere = append(h.list.elsewhere, tasks.Task{
		Entry:   pagedata.TaskEntry{ID: task, WorkspaceRoot: "/home/dev/other"},
		Session: tasks.Session{SessionID: sid, WorkspaceRoot: "/home/dev/other"},
	})
	h.list.mu.Unlock()
	h.say(task, Present, kotorun.LeasePending)
	h.step()
	h.expect()
	h.say(task, Present, kotorun.LeasePending)
}

func TestATaskWithNoSessionYetStaysPendingWithoutKoto(t *testing.T) {
	h := newHarness(t)
	h.list.set(task, "")
	h.say(task, Present, kotorun.LeasePending)
	h.step()
	h.expect()
	h.say(task, Present, kotorun.LeasePending)
	h.list.set(task, sid)
	h.step()
	h.expect(leaseCall)
}

func TestOneTakeAtATimeAndALeaveDuringItReleases(t *testing.T) {
	h := newHarness(t)
	h.koto.gate = make(chan struct{})
	h.say(task, Present, kotorun.LeasePending)
	for range 4 {
		h.table.tick(context.Background())
	}
	// Wait for the one take to be running.
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		h.koto.mu.Lock()
		n := len(h.koto.calls)
		h.koto.mu.Unlock()
		if n > 0 || time.Now().After(deadline) {
			break
		}
	}
	h.say(task, Left, LeaseNone)
	close(h.koto.gate)
	h.table.runs.Wait()
	h.expect(leaseCall)
	h.step()
	h.expect(freeCall)
}

func TestRunStopsWithItsContextAndTakesNothingAfter(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.table.Run(ctx)
	}()
	h.table.Record(root, task, Present)
	deadline := time.Now().Add(3 * time.Second)
	for h.table.Record(root, task, Present) != kotorun.LeaseHeld {
		if time.Now().After(deadline) {
			t.Fatal("no lease was held within 3 seconds")
		}
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	<-done
	// The lease held when the loop stopped is released at shutdown.
	h.expect(leaseCall, freeCall)
	h.table.Record(root, "task-2", Present)
	h.table.tick(ctx)
	h.table.runs.Wait()
	h.expect()
}

// epoch is second 0 of the fake clock.
var epoch = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

// clock is a fake clock the table reads through Table.Now.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

// to sets the clock s seconds past epoch.
func (c *clock) to(s int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = epoch.Add(time.Duration(s) * time.Second)
}

// newClocked is a harness whose table reads a fake clock set to epoch, and
// counts the listing reads in reads.
func newClocked(t *testing.T) (*harness, *clock, *readCount) {
	h := newHarness(t)
	c := &clock{at: epoch}
	h.table.Now = c.now
	n := &readCount{}
	h.table.Tasks = func(ctx context.Context) ([]tasks.Task, bool) {
		n.mu.Lock()
		n.n++
		n.mu.Unlock()
		return h.list.read(ctx)
	}
	return h, c, n
}

type readCount struct {
	mu sync.Mutex
	n  int
}

func (r *readCount) get() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.n
}

// walk sets the clock to each whole second from `from` to `to`, calls at
// for it when at isn't nil, and runs one tick to its end. It returns koto's
// runs as "<second> <run>", in order.
func (h *harness) walk(c *clock, from, to int, at func(s int)) []string {
	var out []string
	for s := from; s <= to; s++ {
		c.to(s)
		if at != nil {
			at(s)
		}
		h.step()
		got := h.koto.take()
		slices.Sort(got)
		for _, run := range got {
			out = append(out, fmt.Sprintf("%d %s", s, run))
		}
	}
	return out
}

// beat says present for task every 10 seconds from 0 up to and including
// last.
func (h *harness) beat(last int) func(s int) {
	return func(s int) {
		if s%10 == 0 && s <= last {
			h.table.Record(root, task, Present)
		}
	}
}

// at is the "<second> <run>" walk reports for run at second s.
func at(s int, run string) string {
	return strconv.Itoa(s) + " " + run
}

func expectRuns(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("koto ran\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// lastTakeAt is the second of the last lease take in runs, -1 for none.
func lastTakeAt(runs []string) int {
	last := -1
	for _, r := range runs {
		s, run, _ := strings.Cut(r, " ")
		if strings.HasPrefix(run, "lease ") {
			last, _ = strconv.Atoi(s)
		}
	}
	return last
}

// waitRuns waits until koto has been called n times since the last take.
func (h *harness) waitRuns(n int) {
	h.t.Helper()
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		h.koto.mu.Lock()
		got := len(h.koto.calls)
		h.koto.mu.Unlock()
		if got >= n {
			return
		}
		if time.Now().After(deadline) {
			h.t.Fatalf("koto was called %d times within 2s, want %d", got, n)
		}
	}
}

func TestRenewEvery40SecondsWhilePresent(t *testing.T) {
	h, c, _ := newClocked(t)
	runs := h.walk(c, 0, 125, h.beat(125))
	expectRuns(t, runs, at(0, leaseCall), at(40, leaseCall), at(80, leaseCall), at(120, leaseCall))
	h.say(task, Present, kotorun.LeaseHeld)
}

func TestRenewClockStartsAtTheFirstHeldTakeAfterPending(t *testing.T) {
	h, c, _ := newClocked(t)
	h.koto.set(noAnchor, nil)
	runs := h.walk(c, 0, 90, func(s int) {
		h.beat(90)(s)
		if s == 3 {
			h.koto.set(held, nil)
		}
	})
	expectRuns(t, runs, at(0, leaseCall), at(1, leaseCall), at(2, leaseCall), at(3, leaseCall), at(43, leaseCall), at(83, leaseCall))
}

func TestLapseAfterAwayAndAReturnRenewsOnTheNextTick(t *testing.T) {
	h, c, _ := newClocked(t)
	// The away comes 5 s before the 80-second renewal, and the page keeps
	// saying away every 10 s after it, so the 30-second cutoff never applies:
	// away alone is what stops the renewal.
	const change = 75
	runs := h.walk(c, 0, 200, func(s int) {
		h.beat(70)(s)
		if s >= change && (s-change)%10 == 0 {
			h.table.Record(root, task, Away)
		}
	})
	// No take at or after the change: the 80-second renewal never runs.
	expectRuns(t, runs, at(0, leaseCall), at(40, leaseCall))
	if gone := lastTakeAt(runs) + int(Lapse/time.Second); gone > change+123 {
		t.Fatalf("the lease is gone by %d s, want by %d s", gone, change+123)
	}
	// Coming back takes on the next tick, within a second.
	runs = h.walk(c, 201, 202, func(s int) {
		if s == 201 {
			h.table.Record(root, task, Present)
		}
	})
	expectRuns(t, runs, at(201, leaseCall))
}

func TestCutoffStopsRenewalThirtySecondsAfterTheLastWord(t *testing.T) {
	for _, c := range []struct {
		name     string
		lastBeat int
		want     []string
	}{
		// The renewal at 40 s finds the last word 30 s old: none runs.
		{"last word at 10 s", 10, []string{at(0, leaseCall)}},
		// The last word is 20 s old at 40 s, so that renewal runs; the one
		// at 80 s is past the cutoff.
		{"last word at 20 s", 20, []string{at(0, leaseCall), at(40, leaseCall)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, clk, _ := newClocked(t)
			runs := h.walk(clk, 0, 199, h.beat(c.lastBeat))
			expectRuns(t, runs, c.want...)
			if last := lastTakeAt(runs); last > c.lastBeat+30 {
				t.Fatalf("a take started at %d s, after last word + 30 s", last)
			}
			// A present after the cutoff takes on the next tick.
			runs = h.walk(clk, 200, 201, func(s int) {
				if s == 200 {
					h.table.Record(root, task, Present)
				}
			})
			expectRuns(t, runs, at(200, leaseCall))
		})
	}
}

func TestATakeRunningAtAwayOrTheCutoffFinishesAndIsNotRenewed(t *testing.T) {
	for name, c := range map[string]struct {
		cut func(h *harness, c *clock)
		// after is what the page says once the take finished.
		after func(h *harness) func(s int)
	}{
		"away": {
			cut: func(h *harness, c *clock) { h.table.Record(root, task, Away) },
			// The page goes on saying away, so the cutoff never applies.
			after: func(h *harness) func(s int) {
				return func(s int) {
					if s%10 == 0 {
						h.table.Record(root, task, Away)
					}
				}
			},
		},
		"cutoff": {
			cut: func(h *harness, c *clock) {
				// The page goes quiet past the cutoff while the take runs;
				// ticks in between start nothing beside it.
				for s := 1; s <= 35; s++ {
					c.to(s)
					h.table.tick(context.Background())
				}
			},
			after: func(*harness) func(int) { return nil },
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, clk, _ := newClocked(t)
			h.koto.gate = make(chan struct{})
			h.say(task, Present, kotorun.LeasePending)
			h.table.tick(context.Background())
			h.waitRuns(1)
			c.cut(h, clk)
			close(h.koto.gate)
			h.table.runs.Wait()
			h.expect(leaseCall)
			if !h.table.Holds(root, task) {
				t.Fatal("the take that finished after the change wasn't recorded as held")
			}
			runs := h.walk(clk, 36, 130, c.after(h))
			expectRuns(t, runs)
		})
	}
}

func TestAFailedRenewalIsTriedAgainAtTheNextRenewal(t *testing.T) {
	h, c, _ := newClocked(t)
	runs := h.walk(c, 0, 85, func(s int) {
		h.beat(85)(s)
		switch s {
		case 40:
			h.koto.set(refused, nil)
		case 50:
			if got := h.table.Record(root, task, Present); got != kotorun.LeaseFailed {
				t.Fatalf("after a failed renewal present answered %q, want failed", got)
			}
		case 80:
			h.koto.set(held, nil)
		}
	})
	expectRuns(t, runs, at(0, leaseCall), at(40, leaseCall), at(80, leaseCall))
	h.say(task, Present, kotorun.LeaseHeld)
}

func TestRenewAFailedTakeOnTheNextTickAfterAStateChange(t *testing.T) {
	h, c, _ := newClocked(t)
	h.koto.set(refused, nil)
	runs := h.walk(c, 0, 10, func(s int) {
		switch s {
		case 0:
			h.table.Record(root, task, Present)
		case 5:
			h.table.Record(root, task, Away)
		case 6:
			h.koto.set(held, nil)
			h.table.Record(root, task, Present)
		}
	})
	expectRuns(t, runs, at(0, leaseCall), at(6, leaseCall))
	h.say(task, Present, kotorun.LeaseHeld)
}

func TestAPendingRenewalIsTriedOnTheNextTick(t *testing.T) {
	h, c, _ := newClocked(t)
	runs := h.walk(c, 0, 85, func(s int) {
		h.beat(85)(s)
		switch s {
		case 40:
			h.koto.set(noAnchor, nil)
		case 42:
			h.koto.set(held, nil)
		}
	})
	expectRuns(t, runs, at(0, leaseCall), at(40, leaseCall), at(41, leaseCall), at(42, leaseCall), at(82, leaseCall))
}

func TestASessionIDChangeAtRenewalReleasesTheOldAndTakesTheNew(t *testing.T) {
	h, c, _ := newClocked(t)
	const sid2 = "b4e5f6a7-1111-4222-8333-444455556666"
	runs := h.walk(c, 0, 45, func(s int) {
		h.beat(45)(s)
		if s == 20 {
			h.list.set(task, sid2)
		}
	})
	expectRuns(t, runs, at(0, leaseCall), at(40, "lease "+sid2+" "+holder), at(41, freeCall))
	h.say(task, Present, kotorun.LeaseHeld)
}

func TestTheSessionListingIsReadOnlyAtStartRenewalAndWhilePending(t *testing.T) {
	t.Run("held", func(t *testing.T) {
		h, c, reads := newClocked(t)
		h.walk(c, 0, 85, h.beat(85))
		// Presence starts at 0 s; renewals at 40 and 80 s.
		if n := reads.get(); n != 3 {
			t.Fatalf("the listing was read %d times in 86 ticks of a held lease, want 3", n)
		}
	})
	t.Run("pending", func(t *testing.T) {
		h, c, reads := newClocked(t)
		h.list.set(task, "")
		runs := h.walk(c, 0, 20, func(s int) {
			h.beat(20)(s)
			if s == 5 {
				h.list.set(task, sid)
			}
		})
		expectRuns(t, runs, at(5, leaseCall))
		// Once a tick from 0 to 5 s, then not again before the renewal.
		if n := reads.get(); n != 6 {
			t.Fatalf("the listing was read %d times, want 6", n)
		}
	})
}

// slowRelease is fakeKoto with a release that records its run and then
// waits for gate to close.
type slowRelease struct {
	*fakeKoto
	gate chan struct{}
}

func (k slowRelease) Release(ctx context.Context, id niwarun.SessionID, h kotorun.Holder) (kotorun.Result, error) {
	res, err := k.fakeKoto.Release(ctx, id, h)
	select {
	case <-k.gate:
	case <-ctx.Done():
	}
	return res, err
}

// waitTaken waits until no take runs for the holder.
func (h *harness) waitTaken() {
	h.t.Helper()
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		h.table.mu.Lock()
		e := h.table.entries[holder]
		taking := e != nil && e.taking
		h.table.mu.Unlock()
		if !taking {
			return
		}
		if time.Now().After(deadline) {
			h.t.Fatal("the take didn't finish within 2s")
		}
	}
}

// switchAwayAndBack holds a lease on task, starts a renewal that waits on
// the take gate, and has the page switch to another task and back to task
// while it runs.
func switchAwayAndBack(h *harness, between func()) {
	const other, otherSID = "task-2", "9a8b7c6d-0000-4000-8000-000000000002"
	h.list.set(other, otherSID)
	h.say(task, Present, kotorun.LeasePending)
	h.step()
	h.expect(leaseCall)
	// Away and back makes the next tick renew at once.
	h.say(task, Away, kotorun.LeaseHeld)
	h.koto.gate = make(chan struct{})
	h.say(task, Present, kotorun.LeaseHeld)
	h.table.tick(context.Background())
	h.waitRuns(1)
	h.say(other, Present, kotorun.LeasePending)
	between()
	h.say(task, Present, kotorun.LeasePending)
}

func TestASwitchBackDuringARenewalKeepsTheLease(t *testing.T) {
	h := newHarness(t)
	// No tick between the switch and the return, so the release of task's
	// session is still queued when the renewal comes back held.
	switchAwayAndBack(h, func() {})
	close(h.koto.gate)
	h.waitTaken()
	h.say(task, Present, kotorun.LeaseHeld)
	h.table.runs.Wait()
	h.expect(leaseCall)
	// The queued release was dropped: nothing releases the lease the page
	// is told is held.
	h.step()
	h.step()
	h.expect()
	if !h.table.Holds(root, task) {
		t.Fatal("the table doesn't hold the lease after the switch back")
	}
}

func TestASwitchBackDuringARenewalAndItsReleaseTakesAgain(t *testing.T) {
	h := newHarness(t)
	release := slowRelease{fakeKoto: h.koto, gate: make(chan struct{})}
	h.table.Koto = release
	// A tick between the switch and the return starts the release of
	// task's session beside the renewal.
	switchAwayAndBack(h, func() {
		h.table.tick(context.Background())
		h.waitRuns(2)
	})
	close(h.koto.gate)
	h.waitTaken()
	// The release may reach koto after the renewal, so the renewal
	// doesn't count as held.
	h.say(task, Present, kotorun.LeasePending)
	h.expect(leaseCall, freeCall)
	close(release.gate)
	h.table.runs.Wait()
	h.step()
	h.expect(leaseCall)
	h.say(task, Present, kotorun.LeaseHeld)
	h.step()
	h.expect()
}

func TestOneTakeAndOneReleaseInFlightPerHolderAcrossASessionChange(t *testing.T) {
	h, c, _ := newClocked(t)
	release := slowRelease{fakeKoto: h.koto, gate: make(chan struct{})}
	h.table.Koto = release
	const sid2 = "b4e5f6a7-1111-4222-8333-444455556666"
	h.walk(c, 0, 0, h.beat(0))
	h.expect()

	// At the renewal the listing names a new session: a slow take of it,
	// and a slow release of the old one beside it.
	h.list.set(task, sid2)
	h.koto.gate = make(chan struct{})
	c.to(40)
	h.table.Record(root, task, Present)
	h.table.tick(context.Background())
	h.waitRuns(1)
	c.to(41)
	h.table.tick(context.Background())
	h.waitRuns(2)
	// The page leaves while both run; the take comes back held and queues
	// its own release, which waits for the first to end.
	h.table.Record(root, task, Left)
	close(h.koto.gate)
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		h.table.mu.Lock()
		e := h.table.entries[holder]
		taking := e != nil && e.taking
		h.table.mu.Unlock()
		if !taking {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the take didn't finish within 2s")
		}
	}
	for s := 42; s <= 46; s++ {
		c.to(s)
		h.table.tick(context.Background())
	}
	h.expect("lease "+sid2+" "+holder, freeCall)
	close(release.gate)
	h.table.runs.Wait()
	h.step()
	h.expect("release " + sid2 + " " + holder)
	h.step()
	if n := h.entries(); n != 0 {
		t.Fatalf("%d entries left after left, want none", n)
	}
}

func TestCutoffDropsAnEntryThatHoldsNoLease(t *testing.T) {
	for name, set := range map[string]func(h *harness){
		"away with nothing held": func(h *harness) { h.table.Record(root, task, Away) },
		"a session not listed yet": func(h *harness) {
			h.list.set(task, "")
			h.table.Record(root, task, Present)
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, c, _ := newClocked(t)
			set(h)
			h.walk(c, 0, 29, nil)
			if n := h.entries(); n != 1 {
				t.Fatalf("%d entries at 29 s, want 1", n)
			}
			h.walk(c, 30, 30, nil)
			if n := h.entries(); n != 0 {
				t.Fatalf("%d entries at 30 s, want none", n)
			}
		})
	}
	t.Run("away with a lease held", func(t *testing.T) {
		h, c, _ := newClocked(t)
		h.walk(c, 0, 10, func(s int) {
			if s == 0 {
				h.table.Record(root, task, Present)
			}
			if s == 10 {
				h.table.Record(root, task, Away)
			}
		})
		// The lease taken at 0 s is gone on koto's clock at 123 s.
		h.walk(c, 11, 122, nil)
		if n := h.entries(); n != 1 {
			t.Fatalf("%d entries while the lease may still hold, want 1", n)
		}
		h.walk(c, 123, 123, nil)
		if n := h.entries(); n != 0 {
			t.Fatalf("%d entries after the lease lapsed, want none", n)
		}
	})
}

func TestHoldsNamesOnlyTheSessionTheLeaseIsOn(t *testing.T) {
	h, c, _ := newClocked(t)
	if h.table.Holds(root, task) {
		t.Fatal("Holds answered true before any word")
	}
	h.walk(c, 0, 0, h.beat(0))
	h.expect()
	if !h.table.Holds(root, task) || h.table.Holds(root, "task-2") || h.table.Holds("/home/dev/other", task) || h.table.Holds(root, "") {
		t.Fatal("Holds didn't name exactly the held task")
	}
	// The task drops off the listing; a left for it still releases.
	h.list.set(task, "")
	h.say(task, Left, LeaseNone)
	if h.table.Holds(root, task) {
		t.Fatal("Holds answered true after left")
	}
	h.step()
	h.expect(freeCall)
}

// shutdownLimit is bunki-core's quit limit, api.ShutdownLimit, copied:
// cmd/bunki-core's TestQuitLimitsNest checks ShutdownBound fits inside the
// real one.
const shutdownLimit = 3 * time.Second

// stop runs the table's loop on a context that has already ended, so it
// goes straight to its shutdown, and returns how long Run took.
func (h *harness) stop() time.Duration {
	h.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	began := time.Now()
	h.table.Run(ctx)
	took := time.Since(began)
	if took >= shutdownLimit {
		h.t.Fatalf("Run returned %s after its context ended, past the %s quit limit", took, shutdownLimit)
	}
	return took
}

// timedRelease is fakeKoto with a release that records its run, then takes
// wait, or until its context ends, to answer; finished counts the releases
// that answered on their own.
type timedRelease struct {
	*fakeKoto
	wait     time.Duration
	mu       *sync.Mutex
	finished *int
}

func (k timedRelease) Release(ctx context.Context, id niwarun.SessionID, h kotorun.Holder) (kotorun.Result, error) {
	res, err := k.fakeKoto.Release(ctx, id, h)
	select {
	case <-time.After(k.wait):
	case <-ctx.Done():
		return kotorun.Result{}, ctx.Err()
	}
	k.mu.Lock()
	*k.finished++
	k.mu.Unlock()
	return res, err
}

func TestShutdownReleasesAHeldLease(t *testing.T) {
	h := newHarness(t)
	h.say(task, Present, kotorun.LeasePending)
	h.step()
	h.expect(leaseCall)
	h.say(task, Present, kotorun.LeaseHeld)
	took := h.stop()
	h.expect(freeCall)
	t.Logf("released the held lease and returned %s after the context ended", took.Round(time.Millisecond))
}

func TestShutdownReleasesEveryWorkspaceAtOnce(t *testing.T) {
	h := newHarness(t)
	const root2 = "/home/dev/ws2"
	const sid2 = "c0ffee00-1111-4222-8333-444455556666"
	holder2 := kotorun.HolderFor(root2).Arg()
	h.list.elsewhere = []tasks.Task{{Entry: pagedata.TaskEntry{ID: task, WorkspaceRoot: root2}, Session: tasks.Session{SessionID: sid2, WorkspaceRoot: root2}}}
	h.table.Record(root, task, Present)
	h.table.Record(root2, task, Present)
	h.step()
	h.expect(leaseCall, "lease "+sid2+" "+holder2)

	var mu sync.Mutex
	finished := 0
	h.table.Koto = timedRelease{fakeKoto: h.koto, wait: time.Second, mu: &mu, finished: &finished}
	took := h.stop()
	h.expect(freeCall, "release "+sid2+" "+holder2)
	mu.Lock()
	defer mu.Unlock()
	if finished != 2 {
		t.Fatalf("%d of the two 1s releases finished before Run returned", finished)
	}
	if took >= 2*time.Second {
		t.Fatalf("two 1s releases took %s at shutdown, want them side by side, under 2s", took)
	}
	t.Logf("two 1s releases finished and Run returned %s after the context ended", took.Round(time.Millisecond))
}

func TestShutdownRunsAQueuedRelease(t *testing.T) {
	for name, word := range map[string]func(h *harness){
		"left":            func(h *harness) { h.say(task, Left, LeaseNone) },
		"another session": func(h *harness) { h.say("task-2", Present, kotorun.LeasePending) },
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.list.set("task-2", "d1d2d3d4-1111-4222-8333-444455556666")
			h.say(task, Present, kotorun.LeasePending)
			h.step()
			h.expect(leaseCall)
			// The word queues the release; no tick runs it before the end.
			word(h)
			h.stop()
			h.expect(freeCall)
		})
	}
}

// running starts the table's loop and returns the cancel that ends it and
// a channel that closes when Run returns.
func (h *harness) running() (context.CancelFunc, chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.table.Run(ctx)
	}()
	h.t.Cleanup(func() {
		cancel()
		<-done
	})
	return cancel, done
}

func TestShutdownLetsATakeInFlightAnswerAndReleasesIt(t *testing.T) {
	h := newHarness(t)
	h.koto.gate = make(chan struct{})
	h.say(task, Present, kotorun.LeasePending)
	cancel, done := h.running()
	h.waitRuns(1)
	cancel()
	// The take answers after the context ended: shutdown didn't kill it.
	time.Sleep(200 * time.Millisecond)
	ended := time.Now()
	close(h.koto.gate)
	select {
	case <-done:
	case <-time.After(shutdownLimit):
		t.Fatalf("Run still running %s after the take answered", shutdownLimit)
	}
	h.expect(leaseCall, freeCall)
	t.Logf("the take answered held after the context ended and was released; Run returned %s later", time.Since(ended).Round(time.Millisecond))
}

// leftover reports what the table still holds or has queued for root's
// holder, which no run would release once the table is closing.
func (h *harness) leftover() (leased string, queued int) {
	h.table.mu.Lock()
	defer h.table.mu.Unlock()
	e := h.table.entries[holder]
	if e == nil {
		return "", 0
	}
	return e.leased.Arg(), len(e.releases)
}

func TestShutdownReleasesWhatAWordDuringItQueues(t *testing.T) {
	// The words reach the table while a renewal is in flight at the end:
	// the lease they queue is released when that take answers.
	h := newHarness(t)
	h.say(task, Present, kotorun.LeasePending)
	h.step()
	h.expect(leaseCall)
	h.table.mu.Lock()
	h.table.entries[holder].returned = true
	h.table.mu.Unlock()
	h.koto.gate = make(chan struct{})
	cancel, done := h.running()
	h.waitRuns(1)
	cancel()
	time.Sleep(100 * time.Millisecond)
	h.table.Record(root, task, Left)
	h.table.Record(root, "task-2", Present)
	close(h.koto.gate)
	<-done
	h.expect(leaseCall, freeCall)
	if leased, queued := h.leftover(); leased != "" || queued != 0 {
		t.Fatalf("after shutdown the table holds %q with %d releases queued, want nothing", leased, queued)
	}
}

func TestShutdownLeavesNothingForAWordAfterIt(t *testing.T) {
	// The words reach the table after the shutdown released everything and
	// returned: there is no lease left for them to queue.
	h := newHarness(t)
	h.say(task, Present, kotorun.LeasePending)
	h.step()
	h.expect(leaseCall)
	h.stop()
	h.expect(freeCall)
	h.table.Record(root, task, Left)
	h.table.Record(root, "task-2", Present)
	h.table.Record(root, task, Away)
	if leased, queued := h.leftover(); leased != "" || queued != 0 {
		t.Fatalf("a word after shutdown left %q held with %d releases queued, want nothing", leased, queued)
	}
	h.table.tick(context.Background())
	h.table.runs.Wait()
	h.expect()
}

func TestShutdownWaitsNoLongerThanItsBoundForATake(t *testing.T) {
	h := newHarness(t)
	h.koto.gate = make(chan struct{})
	h.say(task, Present, kotorun.LeasePending)
	cancel, done := h.running()
	h.waitRuns(1)
	began := time.Now()
	cancel()
	select {
	case <-done:
	case <-time.After(shutdownLimit):
		t.Fatalf("Run still waiting on a take %s after its context ended", shutdownLimit)
	}
	took := time.Since(began)
	if took < ShutdownBound {
		t.Fatalf("Run returned %s after the context ended, before the take was cut off at %s", took, ShutdownBound)
	}
	// The take was cut off unanswered, so there's nothing to release.
	h.expect(leaseCall)
	t.Logf("a take that never answered was cut off and Run returned %s after the context ended", took.Round(time.Millisecond))
}

func TestShutdownStartsNoTakeAfterTheContextEnds(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// A present recorded before the end that no tick acted on.
	h.say(task, Present, kotorun.LeasePending)
	h.table.Run(ctx)
	h.expect()
	// A present after the end, and ticks after it, start no take either.
	h.table.Record(root, task, Present)
	h.table.Record(root, "task-2", Present)
	h.table.tick(ctx)
	h.table.tick(context.Background())
	h.table.runs.Wait()
	h.expect()
}

func TestShutdownCutsOffAReleaseThatBlocksPastTheBound(t *testing.T) {
	h := newHarness(t)
	h.say(task, Present, kotorun.LeasePending)
	h.step()
	h.expect(leaseCall)
	h.table.Koto = slowRelease{fakeKoto: h.koto, gate: make(chan struct{})}
	took := h.stop()
	if took < ShutdownBound {
		t.Fatalf("Run returned %s after the context ended, before the release was cut off at %s", took, ShutdownBound)
	}
	h.expect(freeCall)
	// The cut-off release isn't tried again.
	h.table.tick(context.Background())
	h.table.runs.Wait()
	h.expect()
	t.Logf("a release that never answered was cut off and Run returned %s after the context ended", took.Round(time.Millisecond))
}
