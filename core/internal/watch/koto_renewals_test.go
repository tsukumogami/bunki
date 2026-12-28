package watch

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/niwarun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// renewing is a stopping whose sessions share one harness session, s-a, that
// bunki holds a lease on.
type renewing struct {
	*stopping
	leasing *leasing
	entries []string
}

// newRenewing lists s-a in one or two of niwa's entries. With failing set, koto
// gives no answer about its mode.
func newRenewing(t *testing.T, twice, failing bool) *renewing {
	t.Helper()
	c := &renewing{entries: []string{"d-a"}}
	if twice {
		c.stopping = newStopping(t, "/ws:a", "/ws:b")
		c.niwa.set(func() { c.niwa.result.Sessions[1].SessionID = "s-a" })
		c.entries = append(c.entries, "d-b")
	} else {
		c.stopping = newStopping(t, "/ws:a")
	}
	c.leasing = &leasing{c: c.stopping}
	if failing {
		c.fails(modeRead, "s-a")
	} else {
		c.answers()
	}
	c.file(modeOfA, "{}")
	c.jump(time.Minute)
	c.shows("/ws")
	return c
}

// answers has koto answer about the mode from now on.
func (c *renewing) answers() {
	c.koto.set(func() { c.koto.mode["s-a"] = func(int) string { return c.leasing.answer() } })
}

// renew takes or renews the lease.
func (c *renewing) renew() {
	c.t.Helper()
	id, err := niwarun.NewSessionID("s-a")
	if err != nil {
		c.t.Fatal(err)
	}
	_, _ = c.Leases(c.leasing).Lease(context.Background(), id, kotorun.HolderFor("/ws"))
}

// byHand has a person set the mode to auto, in a file written at at.
func (c *renewing) byHand(at time.Time) {
	c.t.Helper()
	c.koto.set(func() { c.leasing.hand = true })
	file(c.t, filepath.Join(c.dir, modeOfA), c.leasing.answer(), at)
}

// want checks the mode every entry shows.
func (c *renewing) want(when, status string) {
	c.t.Helper()
	for _, id := range c.entries {
		got := "none"
		if a := c.entry(id).ModeAnswer; a != nil {
			got = a.Status
		}
		if got != status {
			c.t.Errorf("%s, %s shows the mode %q, want %q", when, id, got, status)
		}
	}
}

// While a mode can't be read, the renewals of bunki's own lease leave its tries
// as they are: 5, 10, 30 and 60 seconds, and then 5 minutes. That holds when the
// lease is older than the stop, and when a slow koto gives them no answer. Then
// the Loop knows of no later end, so the tries start over as the lease ends.
func TestRenewalsLeaveAFailedReadAlone(t *testing.T) {
	for _, silent := range []bool{false, true} {
		for _, before := range []bool{false, true} {
			t.Run(fmt.Sprintf("no answer to renewals %v, leased before the stop %v", silent, before), func(t *testing.T) {
				c := newRenewing(t, false, true)
				if before {
					c.says(1, "s-a", busyRecord)
					c.step(5*time.Second, false)
					c.renew()
					c.step(5*time.Second, false)
					c.says(1, "s-a", idleRecord)
				} else {
					c.says(1, "s-a", idleRecord)
					c.step(3*time.Minute, false)
					c.renew() // The first take is a sign.
				}
				c.leasing.silent = silent
				start, last, n := c.now(), c.now(), c.reads(modeRead, "s-a")
				var gaps []string
				for renewed := start; c.now().Sub(start) < 13*time.Minute; {
					if c.now().Sub(renewed) >= 40*time.Second {
						renewed = c.now()
						c.renew()
					}
					at := c.now()
					c.step(Tick, false)
					if now := c.reads(modeRead, "s-a"); now != n {
						gaps = append(gaps, at.Sub(last).String())
						last, n = at, now
					}
				}
				want := "5s 10s 30s 1m0s 5m0s 5m0s"
				if silent {
					// The end that koto gave last passes, which starts them over once.
					want = "5s 10s 30s 1m0s 14.75s 5s 10s 30s 1m0s 5m0s"
					if before {
						want = "5s 10s 30s 1m0s 6.5s 5s 10s 30s 1m0s 5m0s"
					}
				}
				if _, rest, _ := strings.Cut(strings.Join(gaps, " "), " "); rest != want {
					t.Errorf("with a renewal every 40 seconds it was read again after %s, want %s", rest, want)
				}
			})
		}
	}
}

// Bunki's release of its lease, and a new take after it, are signs while the
// mode can't be read too.
func TestReleaseAndTakeWithAFailedRead(t *testing.T) {
	c := newRenewing(t, false, true)
	c.says(1, "s-a", idleRecord)
	c.step(10*time.Second, false)
	c.renew()
	c.step(3*time.Minute, false)
	id, err := niwarun.NewSessionID("s-a")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name string
		do   func()
	}{
		{"the release", func() {
			_, _ = c.Leases(c.leasing).Release(context.Background(), id, kotorun.HolderFor("/ws"))
		}},
		{"a new take", c.renew},
	} {
		n := c.reads(modeRead, "s-a")
		row.do()
		c.step(2*time.Second, false)
		if more := c.reads(modeRead, "s-a") - n; more != 1 {
			t.Errorf("%s had the mode read %d times, want once", row.name, more)
		}
		c.step(3*time.Minute, false) // The next try is minutes away again.
	}
}

// With two entries for one session, a renewal sets off no read for either.
func TestRenewalsWithTwoEntries(t *testing.T) {
	c := newRenewing(t, true, false)
	c.says(1, "s-a", idleRecord)
	c.step(10*time.Second, false)
	c.renew()
	c.step(40*time.Second, false)
	n := c.reads(modeRead, "s-a")
	for range 15 {
		c.renew()
		c.step(40*time.Second, false)
		c.want("after a renewal", pagedata.ModeInteractive)
	}
	if more := c.reads(modeRead, "s-a") - n; more != 0 {
		t.Errorf("the mode was read %d times in ten minutes of renewals, want none", more)
	}
}

// A change something else makes around a renewal is shown within 5 minutes, by
// every entry of the session, whether its mode could be read until then or not.
func TestAChangeAroundARenewal(t *testing.T) {
	for _, row := range []struct {
		name string
		// change makes the change c.byHand makes, around one renewal.
		change func(c *renewing)
		// sign is whether it's a sign while the read is failing. Else the next
		// try by the clock reads it.
		sign bool
	}{
		{"before koto writes the lease", func(c *renewing) {
			c.byHand(c.now())
			c.renew()
		}, true},
		{"between koto's write and its end", func(c *renewing) {
			c.leasing.then = func() { c.byHand(c.now()) }
			c.renew()
			c.leasing.then = nil
		}, false},
		{"as koto has ended", func(c *renewing) {
			c.leasing.then = func() { c.byHand(c.now().Add(time.Millisecond)) }
			c.renew()
			c.leasing.then = nil
		}, true},
		{"right after the renewal", func(c *renewing) {
			c.renew()
			c.byHand(c.now().Add(time.Millisecond))
		}, true},
	} {
		for _, twice := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, failing, listed twice %v", row.name, twice), func(t *testing.T) {
				c := newRenewing(t, twice, true)
				c.says(1, "s-a", idleRecord)
				c.step(10*time.Second, false)
				c.renew()
				c.step(10*time.Minute, false)
				c.want("with koto failing", pagedata.ModeUnreadable)
				// Far from the next try, so a read now is from a sign.
				for n := c.reads(modeRead, "s-a"); c.reads(modeRead, "s-a") == n; {
					c.step(Tick, false)
				}
				c.step(10*time.Second, false)
				n := c.reads(modeRead, "s-a")
				row.change(c)
				c.step(2*time.Second, false)
				if signed := c.reads(modeRead, "s-a") > n; signed != row.sign {
					t.Errorf("the change was a sign: %v, want %v", signed, row.sign)
				}
				c.answers()
				c.passes(5*time.Minute, 5*time.Second)
				c.want("5 minutes later", pagedata.ModeNotInteractive)
			})
			t.Run(fmt.Sprintf("%s, readable, listed twice %v", row.name, twice), func(t *testing.T) {
				c := newRenewing(t, twice, false)
				c.says(1, "s-a", idleRecord)
				c.step(10*time.Second, false)
				c.renew()
				c.step(40*time.Second, false)
				c.want("with the lease", pagedata.ModeInteractive)
				row.change(c)
				c.step(40*time.Second, false)
				c.renew() // Its answer tells of what the one before couldn't.
				c.step(5*time.Second, false)
				c.want("after one more renewal", pagedata.ModeNotInteractive)
			})
		}
	}
}

// A read of a mode that's known is under way as bunki's lease is renewed, and
// something else changes the mode right after koto wrote the lease. koto's answer
// to the renewal and the read's own are both from before that, so the read is run
// again.
func TestARenewalDuringARead(t *testing.T) {
	c := newRenewing(t, false, false)
	c.says(1, "s-a", idleRecord)
	c.step(10*time.Second, false)
	c.renew()
	c.step(10*time.Second, false)
	c.want("with the lease", pagedata.ModeInteractive)

	release := c.koto.hold(modeRead)
	n := c.reads(modeRead, "s-a")
	c.file(modeOfA, c.leasing.answer())
	c.stepWith("koto", 2*time.Second)
	if got := c.reads(modeRead, "s-a") - n; got != 1 {
		t.Fatalf("%d reads began, want 1", got)
	}
	c.leasing.then = func() { c.byHand(c.now()) }
	c.renew()
	c.leasing.then = nil
	release()
	c.settle()
	c.step(5*time.Second, false)
	c.want("after the change", pagedata.ModeNotInteractive)
}

// A try that began before a change, and ends well after a renewal that counted
// the change as seen, isn't the last word: the mode is read once more.
func TestAChangeWhileAFailedReadIsTried(t *testing.T) {
	for _, twice := range []bool{false, true} {
		t.Run(fmt.Sprintf("listed twice %v", twice), func(t *testing.T) {
			c := newRenewing(t, twice, true)
			c.says(1, "s-a", idleRecord)
			c.step(10*time.Second, false)
			c.renew()
			c.step(10*time.Minute, false)
			c.answers()
			// The next try takes the mode as it is now, with the lease live, and
			// is held up with that.
			release := c.koto.hold(modeRead)
			for renewed := (time.Time{}); c.kotoHeld() == 0; c.stepWith("koto", Tick) {
				if c.now().Sub(renewed) >= 40*time.Second {
					renewed = c.now()
					c.renew()
				}
			}
			c.leasing.then = func() { c.byHand(c.now()) }
			c.renew()
			c.leasing.then = nil
			c.stepWith("koto", time.Second)
			release()
			c.settle()
			c.passes(20*time.Second, 5*time.Second)
			c.want("once that try has ended", pagedata.ModeNotInteractive)
		})
	}
}

// The files the Loop looks at are where koto itself keeps them: in a store koto
// wrote, a change to each has the read run that it's a sign for.
func TestPathsKotoWrote(t *testing.T) {
	const (
		id     = "a1000000-0000-4000-8000-000000000001"
		first  = "anchor-" + id
		second = first + "-s2"
	)
	recorded := filepath.Join("..", "..", "..", "testdata", "koto", "store")
	wait, err := os.ReadFile(filepath.Join(recorded, "answers", "wait-show.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name, touched string
		waits, modes  int
	}{
		{"the wait pointer on the first anchor", first + "/ctx/koto/wait/pointer", 1, 0},
		{"the log of the session koto named", "report-check/koto-report-check.state.jsonl", 1, 0},
		{"the mode on the newest anchor", second + "/ctx/koto/anchor/mode", 0, 1},
		{"the mode on an older anchor", first + "/ctx/koto/anchor/mode", 0, 0},
		{"a new anchor", second, 0, 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := newStopping(t, "/ws:a")
			c.niwa.set(func() { c.niwa.result.Sessions[0].SessionID = id })
			if row.waits > 0 {
				c.koto.wait[id] = func(int) string { return string(wait) }
			}
			if err := os.CopyFS(c.dir, os.DirFS(filepath.Join(recorded, "sessions"))); err != nil {
				t.Fatal(err)
			}
			err := filepath.WalkDir(c.dir, func(path string, _ fs.DirEntry, err error) error {
				if err == nil {
					age(t, path, c.now())
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			touched, aside := filepath.Join(c.dir, row.touched), filepath.Join(t.TempDir(), "aside")
			if row.touched == second {
				if err := os.Rename(touched, aside); err != nil {
					t.Fatal(err)
				}
			}
			c.says(1, id, idleRecord)
			c.jump(time.Minute)
			c.shows("/ws")
			c.step(10*time.Second, false)
			waits, modes := c.koto.counts(id)
			if waits != 1 || modes != 1-row.waits {
				t.Fatalf("at first the wait was read %d times and the mode %d", waits, modes)
			}
			if row.touched == second {
				if err := os.Rename(aside, touched); err != nil {
					t.Fatal(err)
				}
			} else {
				age(t, touched, c.now())
			}
			c.step(5*time.Second, false)
			w, m := c.koto.counts(id)
			if w-waits != row.waits || m-modes != row.modes {
				t.Errorf("the wait was read %d more times and the mode %d, want %d and %d", w-waits, m-modes, row.waits, row.modes)
			}
		})
	}
}
