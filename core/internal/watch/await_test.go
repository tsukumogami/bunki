package watch

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// awaits starts n lookups by AwaitSession of session, all of which share one
// listing that misses it, and returns what each finds once it ends.
func (c *clocked) awaits(ctx context.Context, n int, session string) <-chan Found {
	c.t.Helper()
	joined := make(chan struct{}, n)
	c.Joined = func() { joined <- struct{}{} }
	release := c.niwa.hold()
	defer release()
	found := make(chan Found, n)
	for range n {
		go func() {
			s, f := c.AwaitSession(ctx, session)
			if f == Listed && s.Session.SessionID != session {
				f = NotListed
			}
			found <- f
		}()
	}
	c.until("the lookups to share a listing", func() bool {
		c.Loop.mu.Lock()
		defer c.Loop.mu.Unlock()
		return c.list.running != nil && len(joined) == n-1
	})
	release()
	c.settle()
	return found
}

// waiting is how many lookups by AwaitSession are under way.
func (c *clocked) waiting() int {
	c.Loop.mu.Lock()
	defer c.Loop.mu.Unlock()
	return len(c.waiters)
}

func (c *clocked) wantLists(when string, want int) {
	c.t.Helper()
	if lists, _ := c.niwa.counts(""); lists != want {
		c.t.Errorf("%s, niwa has listed %d times, want %d", when, lists, want)
	}
}

func (c *clocked) wantFound(n int, found <-chan Found, want Found) {
	c.t.Helper()
	for range n {
		select {
		case f := <-found:
			if f != want {
				c.t.Errorf("a lookup ended with %v, want %v", f, want)
			}
		case <-time.After(patience):
			c.t.Fatalf("a lookup still waits, want it ended with %v", want)
		}
	}
}

// wantNoneLeft is for when each lookup's end has been read.
func (c *clocked) wantNoneLeft() {
	c.t.Helper()
	if left := c.waiting(); left != 0 {
		c.t.Errorf("%d lookups are left behind, want none", left)
	}
}

// Sessions looked up before niwa lists them are found once a change in the
// sessions folder has the Loop list again. However many wait, they run niwa once
// for all of them, and that listing is the Loop's own.
func TestAwaitedSessionIsListedLater(t *testing.T) {
	root := workspace(t)
	c := newClocked(t, listed(root+":a"))
	c.step(3*time.Second, false)
	found := c.awaits(t.Context(), 20, "s-b")
	c.step(3*time.Second, false)
	c.wantLists("with 20 lookups waiting", 2)
	if n := c.waiting(); n != 20 {
		t.Fatalf("%d lookups wait, want 20", n)
	}

	c.niwa.set(func() { c.niwa.result = listed(root+":a", root+":b") })
	file(t, filepath.Join(root, ".niwa", "sessions", "b.json"), "{}", c.now())
	c.step(2*time.Second, false)
	c.wantFound(20, found, Listed)
	c.wantNoneLeft()
	c.wantLists("after the folder changed", 3)
}

// When no change in the folder is noticed, the lookups that wait share one
// listing of their own, soon enough that its answer counts within 30 seconds.
func TestAwaitedSessionWithNoChangeNoticed(t *testing.T) {
	c := newClocked(t, listed("/ws:a"))
	c.step(3*time.Second, false)
	found := c.awaits(t.Context(), 20, "s-b")
	c.niwa.set(func() { c.niwa.result = listed("/ws:a", "/ws:b") })
	c.step(waiterAsks-Tick, false)
	c.wantLists("before the lookups ask for a listing", 2)
	if n := c.waiting(); n != 20 {
		t.Fatalf("%d lookups wait, want 20", n)
	}
	c.step(2*Tick, false)
	c.wantFound(20, found, Listed)
	c.wantNoneLeft()
	c.wantLists("after the lookups asked for one", 3)

	if last := waiterAsks + Tick + signGap + limit; last >= permreq.LookupLimit {
		t.Errorf("with no other listing in its way, one asked for late can end %v after the request, want under %v", last, permreq.LookupLimit)
	}
}

// A lookup a few seconds younger than the oldest shares the listing the oldest
// asks for, and asks for none when its own time comes.
func TestYoungerLookupSharesTheLateListing(t *testing.T) {
	c := newClocked(t, listed("/ws:a"))
	c.step(3*time.Second, false)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	older := c.awaits(ctx, 1, "s-b")
	c.step(3*time.Second, false)
	younger := c.awaits(ctx, 1, "s-c")
	c.wantLists("after both first looks", 3)
	c.step(waiterAsks-3*time.Second+signGap, false)
	c.wantLists("after the older one asked", 4)
	c.step(10*time.Second, false)
	c.wantLists("after the younger one waited as long", 4)
	cancel()
	c.wantFound(1, older, NotListed)
	c.wantFound(1, younger, NotListed)
	c.wantNoneLeft()
}

// A session that's never listed is given up when the lookup's time is over. Over
// 30 seconds the lookups of a group run niwa twice, the first look among them,
// and one that came later once more.
func TestAwaitedSessionNeverListed(t *testing.T) {
	c := newClocked(t, listed("/ws:a"))
	c.step(3*time.Second, false)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	found := c.awaits(ctx, 5, "s-b")
	c.wantLists("after the first look", 2)
	c.step(12*time.Second, false)
	late := c.awaits(ctx, 1, "s-c")
	c.wantLists("after a later lookup's first look", 3)
	c.step(12*time.Second, false)
	c.wantLists("after the first ones asked", 4)
	c.step(6*time.Second, false)
	c.wantLists("after 30 seconds", 5)
	if n := c.waiting(); n != 6 {
		t.Errorf("%d lookups wait, want 6", n)
	}
	cancel()
	c.wantFound(5, found, NotListed)
	c.wantFound(1, late, NotListed)
	c.wantNoneLeft()
	c.step(20*time.Second, false)
	c.wantLists("20 seconds after the last lookup ended", 5)
}

// A session bunki knows is found at once, and a listing that fails or can't read
// a workspace doesn't end the wait: a later one may have the session.
func TestAwaitedSessionPastFailures(t *testing.T) {
	c := newClocked(t, listed("/ws:a"))
	c.step(3*time.Second, false)
	if s, f := c.AwaitSession(t.Context(), "s-a"); f != Listed || s.Entry.ID != "d-a" {
		t.Errorf("a listed session is %v, %q, want listed as d-a", f, s.Entry.ID)
	}
	c.wantLists("after a listed session was looked up", 1)

	c.niwa.set(func() { c.niwa.result = failing("the registry is locked") })
	found := c.awaits(t.Context(), 1, "s-b")
	c.step(2*retryGap, false)
	if n := c.waiting(); n != 1 {
		t.Fatalf("%d lookups wait while listings fail, want 1", n)
	}
	c.niwa.set(func() { c.niwa.result = listed("/ws:a", "/ws:b") })
	c.step(retryGap+Tick, false)
	c.wantFound(1, found, Listed)
	c.wantNoneLeft()
}
