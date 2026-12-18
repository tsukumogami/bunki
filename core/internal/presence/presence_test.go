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

var (
	held      = kotorun.Result{Stdout: []byte(`{"mode":"interactive"}`)}
	noAnchor  = kotorun.Result{Stdout: []byte(`{"error":{"code":"no_anchor"}}`), ExitCode: 2}
	refused   = kotorun.Result{Stdout: []byte(`{"error":{"code":"in_session"}}`), ExitCode: 2}
	leaseCall = "lease " + sid + " " + holder
	freeCall  = "release " + sid + " " + holder
)

// listing is a task list naming each task id with its session id.
type listing struct {
	mu   sync.Mutex
	byID map[string]string
}

func (l *listing) set(id, session string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.byID[id] = session
}

func (l *listing) read(context.Context) ([]tasks.Task, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []tasks.Task
	for id, s := range l.byID {
		out = append(out, tasks.Task{Entry: pagedata.TaskEntry{ID: id, WorkspaceRoot: root}, Session: tasks.Session{SessionID: s, WorkspaceRoot: root}})
	}
	return out, true
}

// harness is a table on a fake clock, koto and listing.
type harness struct {
	t     *testing.T
	table *Table
	koto  *fakeKoto
	list  *listing
	at    time.Time
}

func newHarness(t *testing.T) *harness {
	h := &harness{t: t, koto: &fakeKoto{answer: held}, list: &listing{byID: map[string]string{task: sid}}, at: time.Unix(1_800_000_000, 0)}
	h.table = New(h.koto, h.list.read)
	h.table.now = func() time.Time { return h.at }
	return h
}

// step moves the clock on by d and runs one tick to its end.
func (h *harness) step(d time.Duration) {
	h.at = h.at.Add(d)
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

func TestPresentTakesALeaseAndLeftReleasesIt(t *testing.T) {
	h := newHarness(t)
	h.say(task, Present, kotorun.LeasePending)
	h.step(Tick)
	h.expect(leaseCall)
	h.say(task, Present, kotorun.LeaseHeld)
	h.say(task, Left, LeaseNone)
	h.step(Tick)
	h.expect(freeCall)
	h.step(Tick)
	h.expect()
	h.say(task, Left, LeaseNone)
}

func TestALeaseIsRenewedEvery40SecondsWhileThePageSpeaks(t *testing.T) {
	h := newHarness(t)
	h.say(task, Present, kotorun.LeasePending)
	h.step(Tick)
	h.expect(leaseCall)
	for range 3 {
		// The page speaks every 10 seconds; the take 40 seconds on renews.
		for range 3 {
			h.step(10 * time.Second)
			h.say(task, Present, kotorun.LeaseHeld)
			h.expect()
		}
		h.step(10 * time.Second)
		h.expect(leaseCall)
	}
}

func TestNoAnchorIsPendingAndTriedEachTick(t *testing.T) {
	h := newHarness(t)
	h.koto.answer = noAnchor
	h.say(task, Present, kotorun.LeasePending)
	h.step(Tick)
	h.expect(leaseCall)
	h.say(task, Present, kotorun.LeasePending)
	h.step(Tick)
	h.expect(leaseCall)
	h.koto.answer = held
	h.step(Tick)
	h.expect(leaseCall)
	h.say(task, Present, kotorun.LeaseHeld)
}

func TestAFailedTakeIsFailedAndTriedAtTheNextRenewal(t *testing.T) {
	for name, set := range map[string]func(k *fakeKoto){
		"a refusal":         func(k *fakeKoto) { k.answer = refused },
		"unreadable output": func(k *fakeKoto) { k.answer = kotorun.Result{Stdout: []byte("ok")} },
		"koto missing":      func(k *fakeKoto) { k.err = kotorun.ErrNotFound },
		"a time-out":        func(k *fakeKoto) { k.err = errors.New("koto didn't finish within 3s") },
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			set(h.koto)
			h.say(task, Present, kotorun.LeasePending)
			h.step(Tick)
			h.expect(leaseCall)
			h.say(task, Present, kotorun.LeaseFailed)
			for range 3 {
				h.step(10 * time.Second)
				h.say(task, Present, kotorun.LeaseFailed)
			}
			h.step(Renew - 31*time.Second)
			h.expect()
			h.koto.answer, h.koto.err = held, nil
			h.step(time.Second)
			h.expect(leaseCall)
			h.say(task, Present, kotorun.LeaseHeld)
		})
	}
}

func TestAwayOrASilentPageStopsRenewing(t *testing.T) {
	for _, away := range []bool{true, false} {
		h := newHarness(t)
		h.say(task, Present, kotorun.LeasePending)
		h.step(Tick)
		h.expect(leaseCall)
		if away {
			h.say(task, Away, kotorun.LeaseHeld)
		}
		// Past every renewal and the lease's own bound, nothing is taken.
		for range 20 {
			h.step(10 * time.Second)
		}
		h.expect()
		// The lease lapsed on koto's clock; the entry is gone.
		h.table.mu.Lock()
		n := len(h.table.entries)
		h.table.mu.Unlock()
		if n != 0 {
			t.Fatalf("away %t: %d entries left, want none", away, n)
		}
		// A return takes again on the next tick.
		h.say(task, Present, kotorun.LeasePending)
		h.step(Tick)
		h.expect(leaseCall)
	}
}

func TestAPresentForAnotherTaskReleasesTheOldLease(t *testing.T) {
	h := newHarness(t)
	const other, otherSID = "task-2", "9a8b7c6d-0000-4000-8000-000000000002"
	h.list.set(other, otherSID)
	h.say(task, Present, kotorun.LeasePending)
	h.step(Tick)
	h.expect(leaseCall)
	h.say(other, Present, kotorun.LeasePending)
	h.step(Tick)
	h.expect(freeCall, "lease "+otherSID+" "+holder)
	h.say(other, Present, kotorun.LeaseHeld)
}

func TestANewSessionIDReleasesTheOldOneAndTakesTheNew(t *testing.T) {
	h := newHarness(t)
	const resumed = "1b2c3d4e-0000-4000-8000-000000000003"
	h.say(task, Present, kotorun.LeasePending)
	h.step(Tick)
	h.expect(leaseCall)
	h.list.set(task, resumed)
	for range 4 {
		h.step(10 * time.Second)
		h.say(task, Present, kotorun.LeaseHeld)
	}
	// The renewal found the new id: the take runs, and the old id's
	// release on the next tick.
	h.expect("lease " + resumed + " " + holder)
	h.step(Tick)
	h.expect(freeCall)
}

func TestATaskWithNoSessionYetStaysPendingWithoutKoto(t *testing.T) {
	h := newHarness(t)
	h.list.set(task, "")
	h.say(task, Present, kotorun.LeasePending)
	h.step(Tick)
	h.expect()
	h.say(task, Present, kotorun.LeasePending)
	h.list.set(task, sid)
	h.step(Tick)
	h.expect(leaseCall)
}

func TestOneTakeAtATimeAndALeaveDuringItReleases(t *testing.T) {
	h := newHarness(t)
	h.koto.gate = make(chan struct{})
	h.say(task, Present, kotorun.LeasePending)
	h.at = h.at.Add(Tick)
	h.table.tick(context.Background())
	for range 3 {
		h.at = h.at.Add(Tick)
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
	h.step(Tick)
	h.expect(freeCall)
}

func TestReleaseAllDropsEveryLeaseHeld(t *testing.T) {
	h := newHarness(t)
	h.say(task, Present, kotorun.LeasePending)
	h.step(Tick)
	h.expect(leaseCall)
	h.table.ReleaseAll(context.Background())
	h.expect(freeCall)
	h.table.ReleaseAll(context.Background())
	h.expect()
}

func TestRunStopsWithItsContextAndTakesNothingAfter(t *testing.T) {
	h := newHarness(t)
	h.table.now = nil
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
	h.table.tick(ctx)
	h.table.runs.Wait()
	h.expect()
	h.table.ReleaseAll(context.Background())
	h.expect(freeCall)
}
