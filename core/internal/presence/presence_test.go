package presence

import (
	"context"
	"errors"
	"slices"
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
	h.say(task, Present, kotorun.LeaseHeld)
	h.step()
	h.expect()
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
	h.expect(leaseCall)
	h.table.Record(root, "task-2", Present)
	h.table.tick(ctx)
	h.table.runs.Wait()
	h.expect()
}
