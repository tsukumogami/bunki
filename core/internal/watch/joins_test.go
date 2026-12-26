package watch

import (
	"context"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/needs"
)

// under has niwa say, of pairs of child and parent sessions, that these are the
// ones there are.
func (c *needing) under(pairs ...string) {
	c.t.Helper()
	c.niwa.set(func() { c.niwa.links["/ws"], c.niwa.broken["/ws"] = pairs, false })
	if _, read, ok := c.Lineage(context.Background(), "/ws"); !read || !ok {
		c.t.Error("the lineage can't be read")
	}
}

// The needs a tree takes over keep the time each was raised, and the waits of the
// sessions that raised them go on being read. They're no answer of the tree's own:
// neither that they come nor that a partial answer lacks them has a stopped
// session's wait read again.
func TestNeedsTakenOver(t *testing.T) {
	c, join := newJoining(t, "/ws:c")
	c.tell("s-b", asks(need("report-check", 1, "b's", time.Hour)))
	c.koto.wait["report-check"] = waiting("another-check")
	c.says(1, "s-a", questionRecord)
	c.says(2, "s-b", busyRecord)
	c.jump(time.Minute)
	c.goes(2 * time.Second)
	c.shows("/ws")
	c.goes(6 * time.Second)
	raised := func(when, top string) string {
		t.Helper()
		e, _ := c.needsOf(top)
		if len(e.Needs) != 1 {
			t.Fatalf("%s, %s has %d needs, want 1", when, top, len(e.Needs))
		}
		return e.Needs[0].RaisedAt
	}
	want := raised("before", "d-b")
	waits, named := c.reads(waitRead, "s-a"), c.reads(waitRead, "report-check")
	if waits != 1 || named != 1 {
		t.Fatalf("a's wait was read %d times and the raiser's %d, want once each", waits, named)
	}

	c.tell("s-a", partly())
	c.take("s-a", 2*time.Second)
	join()
	if got := raised("with b under a", "d-a"); got != want {
		t.Errorf("the need taken over was raised at %s, want %s", got, want)
	}
	c.goes(Tick)
	c.wantByName("with b under a", "report-check", 2) // It's another entry, a's.
	c.wantRaiser("with b under a", "d-b", "report-check", "none")
	c.goes(3 * time.Second)
	c.wantNeeds("partly read", "d-a", "ok, unread: b's")
	if got := raised("partly read", "d-a"); got != want {
		t.Errorf("after a partial answer it was raised at %s, want %s", got, want)
	}
	c.file(logOf("report-check"), "moved")
	c.goes(2 * time.Second)
	c.wantByName("after its log moved", "report-check", 3)

	c.tell("s-a", "")
	c.goes(8 * time.Second)
	c.wantNeeds("failed", "d-a", "unreadable, read failed: b's")
	c.file(logOf("report-check"), "moved again")
	c.goes(2 * time.Second)
	c.wantByName("after its log moved again", "report-check", 4)
	if n := c.reads(waitRead, "s-a"); n != waits {
		t.Errorf("a's wait was read %d times more, want none", n-waits)
	}

	c.tell("s-a", asks(need("report-check", 1, "b's", 3*time.Hour)))
	c.goes(10 * time.Second)
	c.wantNeeds("read whole", "d-a", "ok: b's")
	if got := raised("read whole", "d-a"); got != want {
		t.Errorf("after a whole answer it was raised at %s, want %s", got, want)
	}
}

// koto is never run for a top whose id can't be named to it, so no answer would
// ever take away a need such a tree took over. It takes none, and says that it
// can't be read.
func TestATreeThatCantBeReadTakesNothingOver(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/ws:b")
	c.niwa.set(func() { c.niwa.result.Sessions[0].SessionID = "-x" })
	c.tell("s-b", asks(need("report-check", 1, "b's", 0)))
	c.under()
	c.working("/ws", "s-a", "s-b")
	c.goes(6 * time.Second)
	c.wantNeeds("at first", "d-a", "unreadable:")
	c.wantNeeds("at first", "d-b", "ok: b's")
	c.under("s-b", "-x")
	c.wantNeeds("with b under a", "d-a", "unreadable:")
	c.wantNeeds("with b under a", "d-b", "none")
}

// A session that moves from one tree to another, both of which stand, leaves its
// need with the one it was in until that's read again. The other says that it's
// being read until it has been.
func TestASessionMovesBetweenTrees(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/ws:b", "/ws:c")
	moves := need("report-check", 1, "c's", 0)
	c.under("s-c", "s-a")
	c.tell("s-a", asks(moves))
	c.working("/ws", "s-a", "s-b", "s-c")
	c.goes(6 * time.Second)
	c.wantNeeds("at first", "d-a", "ok: c's")
	c.wantNeeds("at first", "d-b", "ok:")
	c.tell("s-a", noNeeds)
	c.tell("s-b", asks(moves))
	c.under("s-c", "s-b")
	c.wantNeeds("as c moves", "d-a", "ok: c's")
	c.wantNeeds("as c moves", "d-b", "reading:")
	c.goes(2 * Tick)
	c.wantNeeds("once it was read", "d-b", "ok: c's")
	c.goes(10 * time.Second)
	c.wantNeeds("later", "d-a", "ok:")
	c.wantNeeds("later", "d-b", "ok: c's")
}

// When a tree splits, the new one says that it's being read, and the old one keeps
// the needs until it's read again.
func TestATreeSplits(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/ws:b")
	parts := need("report-check", 1, "b's", 0)
	c.under("s-b", "s-a")
	c.tell("s-a", asks(parts))
	c.working("/ws", "s-a", "s-b")
	c.goes(6 * time.Second)
	c.wantNeeds("at first", "d-a", "ok: b's")
	c.wantNeeds("at first", "d-b", "none")
	c.tell("s-a", noNeeds)
	c.tell("s-b", asks(parts))
	c.under()
	c.wantNeeds("as b parts", "d-a", "ok: b's")
	c.wantNeeds("as b parts", "d-b", "reading:")
	c.goes(2 * Tick)
	c.wantNeeds("once it was read", "d-b", "ok: b's")
	c.goes(10 * time.Second)
	c.wantNeeds("later", "d-a", "ok:")
	c.wantNeeds("later", "d-b", "ok: b's")
}

// A slow read of a is under way when b joins it, and then the clock is set, by
// more or less than the read takes and by too little to be noticed. That read never
// ends `reading`, b's need is there throughout, and the next read ends it.
func TestTheClockSetAfterAJoin(t *testing.T) {
	for _, by := range []time.Duration{0, -2 * time.Second, -4 * time.Second, -8 * time.Second, -15 * time.Second, -time.Hour, 4 * time.Second, 8 * time.Second, time.Hour} {
		t.Run(by.String(), func(t *testing.T) {
			c, join := newJoining(t)
			c.working("/ws", "s-a", "s-b")
			c.goes(4 * time.Second)
			c.take("s-a", 20*time.Second)
			for before := c.count("s-a"); c.count("s-a") == before; {
				c.goes(Tick)
			}
			c.goes(time.Second)
			c.tell("s-a", asks(need("report-check", 1, "b's", 0)))
			join()
			joined := c.runsOn()
			c.sets(by)
			answered := func() bool {
				for _, run := range c.sofar() {
					if run.session == "s-a" && run.starts.After(joined) && !run.until.After(c.runsOn()) {
						return true
					}
				}
				return false
			}
			for c.runsOn().Sub(joined) < 55*time.Second {
				c.goes(Tick)
				e, _ := c.needsOf("d-a")
				if len(e.Needs) != 1 || e.Needs[0].Text != "b's" {
					t.Fatalf("%s after b joined a has %d needs, want b's", c.runsOn().Sub(joined), len(e.Needs))
				}
				if e.Status == "ok" && !answered() {
					t.Fatalf("%s after b joined a is ok, with no read since that answered", c.runsOn().Sub(joined))
				}
			}
			c.wantNeeds("in the end", "d-a", "ok: b's")
		})
	}
}

// A read the page began before b joined is told to an ask the Loop made only after
// the clock was set back. It's no read from after the join either, though it ends
// at a time later than the one it began at.
func TestThePagesReadFromBeforeAJoin(t *testing.T) {
	c, join := newJoining(t)
	c.working("/ws", "s-a", "s-b")
	c.goes(4 * time.Second)
	c.take("s-a", forever)
	c.Loop.mu.Lock()
	tree := c.Loop.koto.needs.trees["d-a"]
	c.Loop.mu.Unlock()
	began, starts := c.now(), c.runsOn()
	c.jump(time.Second)
	join()
	before := c.asksMade()
	c.sets(-8 * time.Second)
	c.goes(10 * time.Second)
	if c.asksMade() == before || !c.now().After(began) {
		t.Fatal("the Loop hasn't asked since, or the time isn't past the read's begin")
	}
	tell := func(number int, began time.Time, ago time.Duration, tells string) {
		c.Loop.mu.Lock()
		defer c.Loop.mu.Unlock()
		c.Loop.koto.needs.out++
		c.Loop.koto.out++
		c.tookNeeds(tree, Read[needs.Answer]{Number: number, Began: began, Ended: c.now(), Ago: ago, Answer: needs.Run(context.Background(), needsText(tells), tree.anchor)})
	}
	tell(101, began, c.runsOn().Sub(starts), noNeeds)
	c.wantNeeds("with the page's read", "d-a", "reading: b's")
	tell(102, c.now(), 0, noNeeds)
	c.wantNeeds("with one from since", "d-a", "ok:")
}

// The clock is set back with a's ask in line, and the window leaves, which takes the
// ask back. Once the window is back one read is enough.
func TestAnAskTakenBackAfterTheClockWasSet(t *testing.T) {
	c, join := newJoining(t)
	line, backs := false, 0
	c.Loop.koto.Needs = func(ctx context.Context, a kotorun.Anchor, after int, told func(Read[needs.Answer])) func() bool {
		if line {
			return func() bool { backs++; return true }
		}
		return c.ask(ctx, a, after, told)
	}
	held := c.kotoHeld
	c.kotoHeld = func() int {
		if line {
			return c.Loop.koto.out
		}
		return held()
	}
	c.working("/ws", "s-a", "s-b")
	c.goes(6 * time.Second)
	line = true
	c.tell("s-a", asks(need("report-check", 1, "b's", 0)))
	join()
	c.stepWith("koto", 2*time.Second)
	c.sets(-8 * time.Second)
	c.stepWith("koto", time.Second)
	c.wantNeeds("in line", "d-a", "reading: b's")
	c.shows()
	if out := c.Loop.koto.out; backs != 1 || out != 0 {
		t.Fatalf("%d asks were taken back and %d are out, want 1 and none", backs, out)
	}
	line = false
	c.goes(5 * time.Second)
	c.wantNeeds("with no window", "d-a", "reading: b's")
	before := c.count("s-a")
	c.shows("/ws")
	c.goes(2 * time.Second)
	c.wantNeeds("with the window back", "d-a", "ok: b's")
	if n := c.count("s-a") - before; n != 1 {
		t.Errorf("a was read %d times, want once", n)
	}
}
