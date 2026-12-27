package watch

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// lapsing is a renewing whose koto keeps the leases of several workspaces, each
// for two minutes, and lists one no longer once it has ended. The mode on record
// is auto.
type lapsing struct {
	*renewing
	id    niwarun.SessionID
	until map[string]time.Time
	hand  bool // set once a person set the mode to interactive by hand
	start time.Time

	// Of the next leases and releases: lost is set when koto doesn't get to
	// them, silent when it gives no answer, and then happens after its write and
	// before its end.
	lost, silent bool
	then         func()
}

func newLapsing(t *testing.T, twice bool) *lapsing {
	t.Helper()
	c := &lapsing{renewing: newRenewing(t, twice, false), until: map[string]time.Time{}}
	id, err := niwarun.NewSessionID("s-a")
	if err != nil {
		t.Fatal(err)
	}
	c.id = id
	c.readable()
	c.says(1, "s-a", idleRecord)
	c.step(10*time.Second, false)
	return c
}

// readable has koto answer about the mode from now on.
func (c *lapsing) readable() {
	c.koto.set(func() { c.koto.mode["s-a"] = func(int) string { return c.answer() } })
}

func (c *lapsing) answer() string {
	now := c.now()
	var leases []string
	for holder, until := range c.until {
		if now.Before(until) {
			leases = append(leases, fmt.Sprintf(`{"holder":%q,"kind":"program","expires_at":%q}`, holder, until.Format(time.RFC3339Nano)))
		}
	}
	slices.Sort(leases)
	interactive, because, record := false, "record", `{"mode":"auto"}`
	if c.hand {
		interactive, because, record = true, "hand", `{"mode":"interactive","origin":"hand"}`
	} else if len(leases) > 0 {
		interactive, because = true, "lease"
	}
	return fmt.Sprintf(`{"v":1,"read_at":%q,"interactive":%v,"because":%q,"record":%s,"leases":[%s],"activity":null}`,
		now.Format(time.RFC3339Nano), interactive, because, record, strings.Join(leases, ","))
}

// Lease and Release are koto's.
func (c *lapsing) Lease(_ context.Context, _ niwarun.SessionID, h kotorun.Holder) (kotorun.Result, error) {
	return c.write(func() { c.until[h.Arg()] = c.now().Add(2 * time.Minute) })
}

func (c *lapsing) Release(_ context.Context, _ niwarun.SessionID, h kotorun.Holder) (kotorun.Result, error) {
	return c.write(func() { delete(c.until, h.Arg()) })
}

func (c *lapsing) write(change func()) (kotorun.Result, error) {
	if c.lost {
		return kotorun.Result{}, context.DeadlineExceeded
	}
	var text string
	c.koto.set(func() {
		change()
		text = c.answer()
	})
	c.file(modeOfA, text)
	if c.then != nil {
		c.then()
	}
	if c.silent {
		return kotorun.Result{}, context.DeadlineExceeded
	}
	return kotorun.Result{Stdout: []byte(text)}, nil
}

// takes takes or renews the lease of the workspace root.
func (c *lapsing) takes(root string) {
	_, _ = c.Leases(c).Lease(context.Background(), c.id, kotorun.HolderFor(root))
}

func (c *lapsing) releases(root string) {
	_, _ = c.Leases(c).Release(context.Background(), c.id, kotorun.HolderFor(root))
}

// held takes the lease and has it read, and renews it once. The moments counted
// from there on are since that renewal, in which then may happen.
func (c *lapsing) held(then func()) {
	c.t.Helper()
	c.takes("/ws")
	c.step(40*time.Second, false)
	c.want("with the lease", pagedata.ModeInteractive)
	c.start = c.now()
	c.then = then
	c.takes("/ws")
	c.then = nil
}

// readsUntil goes on to the moment end and says in which second the mode was read
// on the way. It goes a tick at a time at first and up to the fifth minute, and
// then 5 seconds, since every read after that falls on one of those.
func (c *lapsing) readsUntil(end time.Duration) string {
	c.t.Helper()
	var at []string
	begun := c.now()
	for n := c.reads(modeRead, "s-a"); c.now().Sub(c.start) < end; {
		since := c.now().Sub(c.start)
		switch {
		case since < 5*time.Minute || c.now().Sub(begun) < 5*time.Second:
			c.step(Tick, false)
		case since < 15*time.Minute:
			c.passes(5*time.Second, 5*time.Second)
		default:
			c.unseen(5*time.Second, 5*time.Second)
		}
		if m := c.reads(modeRead, "s-a"); m != n {
			at = append(at, fmt.Sprintf("%v x%d", since.Truncate(time.Second), m-n))
			n = m
		}
	}
	return strings.Join(at, ", ")
}

func (c *lapsing) wantReadsAt(when, got, want string) {
	c.t.Helper()
	if got != want {
		c.t.Errorf("%s, the mode was read at %q, want %q", when, got, want)
	}
}

// A person changes the mode after koto wrote bunki's last renewal and before
// koto ended, and goes away: bunki neither renews the lease nor releases it. No
// look can tell of that change, so the mode is read once as the lease ends.
func TestAHiddenChangeShowsAsTheLeaseEnds(t *testing.T) {
	for _, twice := range []bool{false, true} {
		t.Run(fmt.Sprintf("listed twice %v", twice), func(t *testing.T) {
			c := newLapsing(t, twice)
			c.held(func() {
				c.koto.set(func() { c.hand = true })
				c.file(modeOfA, c.answer())
			})
			want := fmt.Sprintf("2m0s x%d", len(c.entries)) // Each entry has its own.
			c.wantReadsAt("until just after the lease ended", c.readsUntil(2*time.Minute+Tick), want)
			c.want("once the lease has ended", pagedata.ModeInteractive)
			c.wantReadsAt("for the rest of the hour", c.readsUntil(time.Hour), "")
			c.want("an hour later", pagedata.ModeInteractive)
		})
	}
}

// The end of a lease says nothing of what the session waits for, so only the mode
// is read then, and never the wait.
func TestALapseLeavesTheWaitAlone(t *testing.T) {
	for _, twice := range []bool{false, true} {
		t.Run(fmt.Sprintf("listed twice %v", twice), func(t *testing.T) {
			c := newLapsing(t, twice)
			c.held(nil)
			waits := c.reads(waitRead, "s-a")
			if waits != len(c.entries) {
				t.Fatalf("before the lease ended the wait was read %d times, want once for each of %d entries", waits, len(c.entries))
			}
			want := fmt.Sprintf("2m0s x%d", len(c.entries)) // Each entry has its own.
			c.wantReadsAt("over the end of the lease", c.readsUntil(5*time.Minute), want)
			if n := c.reads(waitRead, "s-a") - waits; n != 0 {
				t.Errorf("over the end of the lease the wait was read %d times more, want none", n)
			}
		})
	}
}

// Each lease of bunki's that ends with neither a renewal nor a release has the
// mode read once, and no other time. The moments are since the last renewal that
// held made, and the hour after it is counted in full.
func TestOneReadForEachLapse(t *testing.T) {
	for _, row := range []struct {
		name string
		do   func(c *lapsing)
		want string
	}{
		{"the person goes away", func(*lapsing) {}, "2m0s x1"},
		{"and is back just before the end, then goes", func(c *lapsing) {
			c.step(119*time.Second, false)
			c.takes("/ws")
		}, "3m59s x1"},
		{"and is back after the end, then goes", func(c *lapsing) {
			c.wantReadsAt("until the person is back", c.readsUntil(10*time.Minute), "2m0s x1")
			c.takes("/ws") // A first take, which the next look finds.
		}, "10m1s x1, 12m0s x1"},
		{"the lease is released", func(c *lapsing) {
			c.step(10*time.Second, false)
			c.releases("/ws")
		}, "10s x1"},
		{"koto doesn't get to the release", func(c *lapsing) {
			c.step(10*time.Second, false)
			c.lost = true
			c.releases("/ws")
		}, "2m0s x1"},
		{"koto doesn't get to a renewal just before the end", func(c *lapsing) {
			c.step(110*time.Second, false)
			c.lost = true
			c.takes("/ws")
		}, "2m0s x1"},
		{"koto writes a renewal just before the end and gives no answer", func(c *lapsing) {
			c.step(110*time.Second, false)
			c.silent = true
			c.takes("/ws")
			// The look that finds it is a sign, and that read shows the new end.
		}, "1m50s x1, 3m50s x1"},
		{"another workspace holds a lease too and goes on renewing it", func(c *lapsing) {
			c.step(10*time.Second, false)
			c.takes("/other")
			for range 10 {
				c.step(30*time.Second, false)
				c.takes("/other")
			}
			if n := c.reads(modeRead, "s-a"); n != 4 {
				c.t.Errorf("after ten renewals of one lease and the end of the other, the mode was read %d times, want 4", n)
			}
		}, "7m10s x1"},
		{"another workspace's lease ends later", func(c *lapsing) {
			c.step(50*time.Second, false)
			c.takes("/other")
		}, "50s x1, 2m0s x1, 2m50s x1"},
		{"another workspace's lease ends after this one's was released", func(c *lapsing) {
			c.step(50*time.Second, false)
			c.takes("/other")
			c.step(10*time.Second, false)
			c.releases("/ws")
		}, "1m0s x1, 2m50s x1"},
		{"the session stops anew under the lease", func(c *lapsing) {
			c.says(1, "s-a", busyRecord)
			c.step(5*time.Second, false)
			c.takes("/ws")
			c.step(5*time.Second, false)
			c.says(1, "s-a", idleRecord) // It counts as stopped 3 seconds later.
		}, "13s x1, 2m5s x1"},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := newLapsing(t, false)
			c.held(nil)
			row.do(c)
			c.wantReadsAt("from then on", c.readsUntil(time.Hour), row.want)
			c.want("an hour later", pagedata.ModeNotInteractive)
		})
	}
}

// A renewal that koto takes its time over keeps the lease from counting as ended
// while it runs. With no answer to it the mode is read for the end that passed,
// and once more as a look finds the file that koto wrote.
func TestALapseWhileARenewalRuns(t *testing.T) {
	for _, row := range []struct {
		silent bool
		want   string
	}{{false, "3m59s x1"}, {true, "2m2s x1, 2m2s x1, 3m59s x1"}} {
		t.Run(fmt.Sprintf("no answer %v", row.silent), func(t *testing.T) {
			c := newLapsing(t, false)
			c.held(nil)
			c.step(119*time.Second, false)
			wrote, answers, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			c.silent, c.then = row.silent, func() { close(wrote); <-answers }
			go func() { defer close(done); c.takes("/ws") }()
			<-wrote
			c.wantReadsAt("while the renewal ran", c.readsUntil(122*time.Second), "")
			close(answers)
			<-done
			c.wantReadsAt("from then on", c.readsUntil(time.Hour), row.want)
		})
	}
}

// A lease that ends while no window shows the session has the mode read when one
// does again, whether its answers were still kept until then or not.
func TestALapseNoWindowSaw(t *testing.T) {
	for _, back := range []time.Duration{2*time.Minute + 15*time.Second, 10 * time.Minute} {
		t.Run(fmt.Sprintf("shown again after %v", back), func(t *testing.T) {
			c := newLapsing(t, false)
			c.held(func() {
				c.koto.set(func() { c.hand = true })
				c.file(modeOfA, c.answer())
			})
			c.step(110*time.Second, false)
			c.shows()
			c.wantReadsAt("with no window", c.readsUntil(back), "")
			c.shows("/ws")
			if n := c.reads(modeRead, "s-a"); n != 2 {
				t.Fatalf("the mode was read %d times so far, want 2", n)
			}
			c.step(2*time.Second, false)
			c.want("shown again", pagedata.ModeInteractive)
			c.wantReadsAt("from then on", c.readsUntil(time.Hour), "")
			if n := c.reads(modeRead, "s-a"); n != 3 {
				t.Errorf("the mode was read %d times in all, want 3", n)
			}
		})
	}
}

// A lease that ended long ago doesn't have a session that a window newly shows
// go before the others: both reads only fill in, and one of those runs at a time.
func TestAnOldLapseOnlyFillsIn(t *testing.T) {
	c := newStopping(t, "/ws:a", "/ws:b")
	c.says(1, "s-a", idleRecord)
	c.says(2, "s-b", idleRecord)
	c.jump(time.Minute)
	l := &lapsing{renewing: &renewing{stopping: c}, until: map[string]time.Time{}}
	id, err := niwarun.NewSessionID("s-a")
	if err != nil {
		t.Fatal(err)
	}
	l.id = id
	l.takes("/ws")
	c.step(5*time.Minute, false)
	release := c.koto.hold(modeRead)
	c.shows("/ws")
	c.stepWith("koto", 5*time.Second)
	if n := c.kotoHeld(); n != 1 {
		t.Errorf("%d mode reads ran at once, want 1", n)
	}
	release()
	c.settle()
}

// When the read as the lease ends fails, or the mode couldn't be read before
// that, the usual tries follow from there, and the lease asks for no more.
func TestALapseWithAFailedRead(t *testing.T) {
	const tries = "2m0s x1, 2m5s x1, 2m15s x1, 2m45s x1, 3m45s x1, 8m45s x1, 13m45s x1"
	for _, before := range []bool{false, true} {
		t.Run(fmt.Sprintf("failing before that %v", before), func(t *testing.T) {
			c := newLapsing(t, false)
			c.held(nil)
			c.step(5*time.Second, false)
			c.fails(modeRead, "s-a")
			if before {
				c.file(modeOfA, "moved")
				c.step(110*time.Second, false) // The fifth try comes far later.
				c.want("before the end", pagedata.ModeUnreadable)
			}
			c.wantReadsAt("from the end on", c.readsUntil(15*time.Minute), tries)
			c.want("with koto failing", pagedata.ModeUnreadable)
			c.readable()
			c.wantReadsAt("with koto well again", c.readsUntil(time.Hour), "18m45s x1")
			c.want("with koto well again", pagedata.ModeNotInteractive)
		})
	}
}

// koto writes a renewal and gives no answer, while the mode can't be read. The
// read as the lease was to end shows that it ends later, and that end counts.
func TestALaterEndInTheReadOfALapse(t *testing.T) {
	c := newLapsing(t, false)
	c.held(nil)
	c.fails(modeRead, "s-a")
	c.file(modeOfA, "moved")
	c.step(110*time.Second, false)
	c.silent = true
	c.takes("/ws")
	c.readable()
	c.wantReadsAt("from then on", c.readsUntil(time.Hour), "2m0s x1, 3m50s x1")
	c.want("an hour later", pagedata.ModeNotInteractive)
}
