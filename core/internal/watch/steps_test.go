package watch

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/steps"
	"github.com/tsukumogami/bunki/core/internal/store"
)

// stepped is a stopping whose Loop also reads workflow steps. Each session has a
// folder of its own, named after it. The lock of koto guards the fields.
type stepped struct {
	*stopping

	// at is the state koto gives each folder's workflow. A folder without one
	// has none running, and one at "?" can't be read.
	at map[string]string

	// missing are the folders that aren't there, busy says that no slot is
	// free, and folders and reads hold up looks at a folder and koto.
	missing        map[string]bool
	busy           bool
	folders, reads *gate

	// began is when koto was asked about each folder.
	began map[string][]time.Time
}

func newStepped(t *testing.T, sessions ...string) *stepped {
	t.Helper()
	return readsSteps(newStopping(t, sessions...), sessions...)
}

// readsSteps has the Loop of s, over these sessions, also read workflow steps.
func readsSteps(s *stopping, sessions ...string) *stepped {
	c := &stepped{stopping: s, at: map[string]string{}, missing: map[string]bool{}, began: map[string][]time.Time{}}
	res := listed(sessions...)
	for i := range res.Sessions {
		res.Sessions[i].InstancePath = filepath.Join("/folders", res.Sessions[i].SessionName)
	}
	c.niwa.set(func() { c.niwa.result = res })
	k := c.Loop.koto.Koto
	k.Steps = c.steps
	c.SetKoto(k)
	c.Loop.koto.folder = c.folder
	return c
}

func (c *stepped) folder(path string) (kotorun.Dir, steps.Answer, bool) {
	var g *gate
	var missing bool
	c.koto.set(func() { g, missing = c.folders, c.missing[path] })
	c.koto.pass(g)
	if missing {
		return kotorun.Dir{}, steps.Answer{Status: pagedata.StepsNone}, false
	}
	dir, err := kotorun.NewDir(path)
	if err != nil {
		c.t.Error(err)
	}
	return dir, steps.Answer{}, true
}

func (c *stepped) steps(_ context.Context, dir kotorun.Dir, told func(Read[steps.Answer])) bool {
	var g *gate
	var busy bool
	answer := steps.Answer{Status: pagedata.StepsNone}
	c.koto.set(func() {
		if busy = c.busy; busy {
			return
		}
		g = c.reads
		c.began[dir.Arg()] = append(c.began[dir.Arg()], c.now())
		switch state := c.at[dir.Arg()]; state {
		case "":
		case "?":
			answer.Status = pagedata.StepsUnreadable
		default:
			answer = steps.Answer{Status: pagedata.StepsRunning, Runs: []pagedata.StepRun{{ID: "run", State: state}}}
		}
	})
	if busy {
		return false
	}
	go func() {
		c.koto.pass(g)
		told(Read[steps.Answer]{Number: 1, Answer: answer})
	}()
	return true
}

func (c *stepped) is(folder, state string) { c.koto.set(func() { c.at["/folders/"+folder] = state }) }

func (c *stepped) times(folder string) (began []time.Time) {
	c.koto.set(func() { began = slices.Clone(c.began["/folders/"+folder]) })
	return began
}

// wantSteps checks what the store says of a session's steps: "none yet" without
// an entry, or else its status, or the state its run is at.
func (c *stepped) wantSteps(when, id, want string) {
	c.t.Helper()
	got := "none yet"
	if v, ok := c.store.Get(store.StepsKey(id)); ok {
		e := v.(store.Steps)
		got = e.Status
		if len(e.Runs) > 0 {
			got = e.Runs[0].State
		}
	}
	if got != want {
		c.t.Errorf("%s, %s's steps are %q, want %q", when, id, got, want)
	}
}

// The steps of the sessions windows have open, and of no others, are read as the
// page reads them: at once, and then 5 seconds after the last read began, once for
// two windows. After the last window left nothing more is read, and the entry goes
// 30 seconds later.
func TestStepsNoMoreOftenThanThePage(t *testing.T) {
	c := newStepped(t, "/ws:a", "/ws:b")
	c.is("a", "building")
	c.shows("/ws")
	c.step(time.Minute, false)
	c.wantSteps("with none open", "d-a", "none yet")
	c.shows("/ws", "d-a", "d-a")
	c.step(Tick, false)
	c.wantSteps("as it opens", "d-a", "building")
	c.step(time.Minute, false)
	began := c.times("a")
	if len(began) < 12 || len(c.times("b")) != 0 {
		t.Errorf("a minute had %d reads of the open session, want 12 or 13, and %d of the other, want none", len(began), len(c.times("b")))
	}
	for i := 1; i < len(began); i++ {
		if gap := began[i].Sub(began[i-1]); gap < 5*time.Second {
			t.Errorf("a read began %s after the last, want 5s or more", gap)
		}
	}
	c.shows("/ws")
	c.step(29*time.Second, false)
	c.wantSteps("29 seconds after it was closed", "d-a", "building")
	c.step(2*time.Second, false)
	c.wantSteps("31 seconds after it was closed", "d-a", "none yet")
	if n := len(c.times("a")) - len(began); n != 0 {
		t.Errorf("%d reads after it was closed", n)
	}
}

// Steps that can't be read say so until the next cycle, which isn't sooner for
// it. No other entry changes, neither then nor as they're read again.
func TestFailedStepsSayUntilNextCycle(t *testing.T) {
	c := newStepped(t, "/ws:a", "/ws:b")
	c.is("a", "building")
	c.is("b", "testing")
	c.says(1, "s-a", busyRecord)
	c.says(2, "s-b", busyRecord)
	c.shows("/ws", "d-a", "d-b")
	c.step(10*time.Second, false)
	r := c.store.Reader(store.Interest{Windows: []store.Window{{Workspace: "/ws"}, {Open: "d-a"}, {Open: "d-b"}}})
	change(t, r)
	turns := func(state, want string) {
		t.Helper()
		c.is("a", state)
		before := len(c.times("a"))
		for range 40 {
			c.step(Tick, false)
			if len(c.times("a")) > before {
				break
			}
		}
		c.wantSteps("after the next read", "d-a", want)
		if keys := change(t, r); !slices.Equal(keys, []store.Key{store.StepsKey("d-a")}) {
			t.Errorf("the entries %q changed, want a's steps alone", keys)
		}
	}
	turns("?", pagedata.StepsUnreadable)
	turns("testing", "testing")
	turns("", pagedata.StepsNone)
	began := c.times("a")
	for i := 1; i < len(began); i++ {
		if gap := began[i].Sub(began[i-1]); gap < 5*time.Second {
			t.Errorf("a read began %s after the last, want 5s or more", gap)
		}
	}
}

// A folder that hangs, and a koto that does, make one session's steps unreadable
// after 10 seconds. No second read is sent until the first is back, whose answer
// then counts. Another session's steps, and a stop's wait, go on meanwhile.
func TestHangingStepsHoldUpNothing(t *testing.T) {
	for _, what := range []string{"folder", "koto"} {
		t.Run(what, func(t *testing.T) {
			c := newStepped(t, "/ws:a", "/ws:b")
			c.is("a", "building")
			c.is("b", "testing")
			g := &gate{open: make(chan struct{})}
			set := func(g *gate) {
				c.koto.set(func() {
					if what == "folder" {
						c.folders = g
					} else {
						c.reads = g
					}
				})
			}
			set(g)
			c.shows("/ws", "d-a")
			c.stepWith("koto", 9*time.Second)
			c.wantSteps("after 9 seconds", "d-a", "none yet")
			set(nil)
			c.shows("/ws", "d-a", "d-b")
			c.says(1, "s-b", questionRecord)
			c.stepWith("koto", 2*time.Second)
			c.wantSteps("after 11 seconds", "d-a", pagedata.StepsUnreadable)
			c.wantSteps("after 11 seconds", "d-b", "testing")
			if a := c.entry("d-b").WaitAnswer; a == nil || a.Status != pagedata.WaitOK {
				t.Errorf("b's wait answer is %+v, want koto's", a)
			}
			c.stepWith("koto", time.Minute)
			c.koto.set(func() {
				if c.koto.held != 1 {
					t.Errorf("%d reads hang, want 1", c.koto.held)
				}
			})
			c.koto.let(g)
			c.until("the read to be back", func() bool {
				c.Loop.mu.Lock()
				defer c.Loop.mu.Unlock()
				return c.Loop.koto.out == 0
			})
			c.wantSteps("once it's back", "d-a", "building")
		})
	}
}

// With no slot free a read stays owed, and is run as soon as there's one. A
// folder that's gone takes none.
func TestStepsWithNoSlot(t *testing.T) {
	c := newStepped(t, "/ws:a", "/ws:b")
	c.is("a", "building")
	c.koto.set(func() { c.busy, c.missing["/folders/b"] = true, true })
	c.shows("d-a", "d-b")
	c.step(3*time.Second, false)
	c.wantSteps("with no slot", "d-a", "none yet")
	c.wantSteps("with no slot", "d-b", pagedata.StepsNone)
	c.koto.set(func() { c.busy = false })
	c.step(2*Tick, false)
	c.wantSteps("with one", "d-a", "building")
}

// A session that moves to another folder has that one read at once, and what the
// old one's read said by then doesn't count.
func TestStepsOfAnotherFolder(t *testing.T) {
	c := newStepped(t, "/ws:a")
	c.is("a", "building")
	c.is("new", "testing")
	c.shows("d-a")
	g := &gate{open: make(chan struct{})}
	c.koto.set(func() { c.reads = g })
	c.stepWith("koto", time.Second)
	res := listed("/ws:a")
	res.Sessions[0].InstancePath = "/folders/new"
	c.niwa.set(func() { c.niwa.result = res })
	c.koto.set(func() { c.reads = nil })
	c.List(context.Background())
	c.stepWith("koto", 2*Tick)
	c.wantSteps("in the new folder", "d-a", "testing")
	c.koto.let(g)
	c.step(Tick, false)
	c.wantSteps("once the old read is back", "d-a", "testing")
}

// A clock that's set back holds up no steps read for longer than a cycle.
func TestStepsWithTheClockSetBack(t *testing.T) {
	c := newStepped(t, "/ws:a")
	c.is("a", "building")
	c.shows("d-a")
	c.step(time.Second, false)
	c.jump(-time.Hour)
	c.is("a", "testing")
	c.step(6*time.Second, false)
	c.wantSteps("6 seconds later", "d-a", "testing")
}

// The entry holds the runs koto gave, histories included.
func TestStepsEntry(t *testing.T) {
	c := newStepped(t, "/ws:a")
	want := steps.Answer{Status: pagedata.StepsRunning, Runs: []pagedata.StepRun{{ID: "run", State: "building", LastActivity: "2026-01-02T03:04:05Z", History: []pagedata.StepEntry{{State: "building", EnteredAt: "2026-01-02T03:04:05Z"}}}}}
	c.Loop.koto.Steps = func(_ context.Context, _ kotorun.Dir, told func(Read[steps.Answer])) bool {
		go told(Read[steps.Answer]{Number: 1, Answer: want})
		return true
	}
	c.shows("d-a")
	c.step(time.Second, false)
	if got, _ := c.store.Get(store.StepsKey("d-a")); !reflect.DeepEqual(got, store.Steps{Status: want.Status, Runs: want.Runs}) {
		t.Errorf("the entry is %+v, want %+v", got, want)
	}
}
