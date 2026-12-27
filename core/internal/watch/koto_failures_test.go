package watch

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

var kindNames = [kinds]string{waitRead: "wait", modeRead: "mode"}

// passes has d go by in steps of gap, with a look at the files in each. A step
// of up to 5 seconds isn't a clock that was set.
func (c *stopping) passes(d, gap time.Duration) {
	c.t.Helper()
	c.goesBy(d, gap, lookEvery)
}

// unseen is passes with no look at any file, for a long time in which none
// changes: the looks are most of what a test's time goes to.
func (c *stopping) unseen(d, gap time.Duration) {
	c.t.Helper()
	c.goesBy(d, gap, 1)
}

func (c *stopping) goesBy(d, gap time.Duration, ticks int) {
	c.t.Helper()
	for ; d > 0; d -= gap {
		c.Loop.mu.Lock()
		c.ticks = ticks
		c.Loop.mu.Unlock()
		c.tick()
		c.settle()
		c.jump(gap)
	}
}

// fails has koto give no answer about these sessions to one kind of read.
func (c *stopping) fails(kind int, sessions ...string) {
	c.koto.set(func() {
		for _, s := range sessions {
			[kinds]map[string]func(int) string{c.koto.wait, c.koto.mode}[kind][s] = func(int) string { return `{"v":1}` }
		}
	})
}

// broken sets whether koto answers nobody. Either way it has no trouble with
// one session alone any more.
func (c *stopping) broken(is bool) {
	c.koto.set(func() {
		c.koto.broken = is
		clear(c.koto.wait)
		clear(c.koto.mode)
	})
}

// signs has something happen that asks for a read of session s, whose status
// record is pid's.
func (c *stopping) signs(kind, pid int, s string) {
	c.t.Helper()
	at := c.now().UnixNano()
	if kind == waitRead {
		c.says(pid, s, idleRecord+fmt.Sprintf(`,"updatedAt":%d`, at))
	} else {
		c.file("anchor-"+s+"/ctx/koto/anchor/mode", fmt.Sprint(at))
	}
}

func (c *stopping) reads(kind int, s string) int {
	w, m := c.koto.counts(s)
	return [kinds]int{w, m}[kind]
}

// unread names the answers no window could show now.
func (c *stopping) unread() (out []string) {
	for id, e := range c.entries() {
		if e.WaitAnswer == nil || e.WaitAnswer.Status != pagedata.WaitOK {
			out = append(out, id+"'s wait")
		}
		if e.ModeAnswer == nil || e.ModeAnswer.Status != pagedata.ModeInteractive {
			out = append(out, id+"'s mode")
		}
	}
	slices.Sort(out)
	return out
}

// wantBack checks that a's read is failed, has koto answer for good, and checks
// that within 5 minutes every read is good.
func (c *stopping) wantBack(kind int) {
	c.t.Helper()
	if out := c.unread(); !slices.Contains(out, "d-a's "+kindNames[kind]) {
		c.t.Fatalf("with koto broken, only %q can't be read", out)
	}
	c.broken(false)
	c.passes(5*time.Minute+5*time.Second, 5*time.Second)
	if out := c.unread(); len(out) > 0 {
		c.t.Errorf("5 minutes after koto came back, %q can't be read", out)
	}
}

// Once koto answers again for good, every read that failed is good within 5
// minutes, whatever was read before, during and after the trouble. A read of
// a's fails, and b is read in the other kind.
func TestKotoComesBack(t *testing.T) {
	for kind, name := range kindNames {
		other := 1 - kind
		for _, before := range []string{"good", "failed", "never asked"} {
			for _, sign := range []string{"no sign", "a sign before", "a sign during"} {
				for _, brief := range []bool{false, true} {
					for _, first := range []bool{false, true} {
						t.Run(fmt.Sprintf("a's %s, b's %s %s, %s, back for a moment %v, b read first %v", name, kindNames[other], before, sign, brief, first), func(t *testing.T) {
							c := newStopping(t, "/ws:a", "/ws:b")
							c.fails(kind, "s-a")
							c.says(1, "s-a", idleRecord)
							c.says(2, "s-b", idleRecord)
							switch before {
							case "failed":
								c.fails(other, "s-b")
							case "never asked":
								c.says(2, "s-b", busyRecord)
							}
							c.shows("/ws")
							c.passes(3*time.Minute, 5*time.Second)
							if sign == "a sign before" {
								c.signs(kind, 1, "s-a")
							}
							c.passes(20*time.Second, 5*time.Second)
							c.broken(true)
							c.passes(20*time.Second, 5*time.Second)
							if sign == "a sign during" {
								c.signs(kind, 1, "s-a")
							}
							c.passes(3*time.Minute, 5*time.Second)
							if brief {
								// koto answers for b, but still not for a.
								c.broken(false)
								c.fails(kind, "s-a")
								if before != "never asked" {
									c.signs(other, 2, "s-b")
								}
								c.passes(10*time.Second, 5*time.Second)
								c.broken(true)
								c.passes(3*time.Minute, 5*time.Second)
							}
							if first {
								// Found by the first look with koto back.
								if before == "never asked" {
									c.says(2, "s-b", idleRecord)
								} else {
									c.signs(other, 2, "s-b")
								}
							} else if before == "never asked" {
								c.says(2, "s-b", idleRecord)
								c.passes(5*time.Second, 5*time.Second)
							}
							c.wantBack(kind)
						})
					}
				}
			}
		}
	}
}

// The orders of events that left a read failed for ever under rules that took
// another read's good answer to say that koto was back.
func TestKotoComesBackInAnyOrder(t *testing.T) {
	for _, row := range []struct {
		name string
		run  func(c *stopping)
	}{
		{"a good read just before koto broke", func(c *stopping) {
			c.fails(waitRead, "s-a")
			c.signs(waitRead, 1, "s-a")
			c.step(2*time.Second, false)
			c.signs(modeRead, 2, "s-b")
			c.step(2*time.Second, false)
			c.broken(true)
			c.signs(waitRead, 2, "s-b")
			c.step(3*time.Minute, false)
		}},
		{"a sign while koto is broken, after trouble of its own", func(c *stopping) {
			c.fails(waitRead, "s-a")
			c.signs(waitRead, 1, "s-a")
			c.step(2*time.Minute, false)
			c.signs(waitRead, 2, "s-b")
			c.step(time.Minute, false)
			c.broken(true)
			c.signs(waitRead, 1, "s-a")
			c.step(2*time.Minute, false)
		}},
		{"back for a moment only", func(c *stopping) {
			c.broken(true)
			c.signs(waitRead, 1, "s-a")
			c.step(2*time.Minute, false)
			c.broken(false)
			c.fails(waitRead, "s-a")
			c.signs(waitRead, 2, "s-b")
			c.step(4*time.Second, false)
			c.broken(true)
			c.signs(waitRead, 2, "s-b")
			c.step(2*time.Minute, false)
		}},
		{"a good read begun before the break ends in it", func(c *stopping) {
			c.fails(waitRead, "s-a")
			c.signs(waitRead, 1, "s-a")
			c.step(43*time.Second, false)
			release := c.koto.hold(modeRead)
			c.signs(modeRead, 2, "s-b")
			c.stepWith("koto", time.Second)
			c.broken(true)
			c.stepWith("koto", 3*time.Second)
			if n := c.reads(modeRead, "s-b"); n != 2 {
				c.t.Fatalf("b's mode was read %d times, want the second under way", n)
			}
			release()
			c.settle()
			c.step(2*time.Minute, false)
		}},
		{"a try still under way as koto comes back", func(c *stopping) {
			c.broken(true)
			c.signs(waitRead, 1, "s-a")
			c.step(40*time.Second, false)
			n := c.reads(waitRead, "s-a")
			release := c.koto.hold(waitRead)
			c.stepWith("koto", 7*time.Second)
			if c.reads(waitRead, "s-a") != n+1 {
				c.t.Fatal("no try is under way")
			}
			c.broken(false)
			c.signs(modeRead, 2, "s-b")
			c.stepWith("koto", 2*time.Second)
			release()
			c.settle()
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := newStopping(t, "/ws:a", "/ws:b")
			c.says(1, "s-a", idleRecord)
			c.says(2, "s-b", idleRecord)
			c.shows("/ws")
			c.step(5*time.Second, false)
			row.run(c)
			c.wantBack(waitRead)
		})
	}
}

// tries has d go by and returns the times between a's reads of one kind, the
// first from now.
func (c *stopping) tries(kind int, d time.Duration) string {
	c.t.Helper()
	var gaps []string
	last, n := c.now(), c.reads(kind, "s-a")
	for end := last.Add(d); c.now().Before(end); {
		at := c.now()
		c.step(Tick, false)
		if now := c.reads(kind, "s-a"); now != n {
			gaps = append(gaps, at.Sub(last).String())
			last, n = at, now
		}
	}
	return strings.Join(gaps, " ")
}

// A read that fails says so at once and is tried again after 5, 10, 30 and 60
// seconds and then every 5 minutes. A sign starts that over, and a success ends
// it.
func TestFailedReads(t *testing.T) {
	for kind, name := range kindNames {
		t.Run(name, func(t *testing.T) {
			c := newStopping(t, "/ws:a")
			want := func(when, status string) {
				t.Helper()
				if kind == waitRead {
					c.wantWait(when, status)
				} else {
					c.wantMode(when, status)
					c.wantWait(when, pagedata.WaitOK)
				}
			}
			unreadable := [kinds]string{pagedata.WaitUnreadable, pagedata.ModeUnreadable}[kind]
			c.fails(kind, "s-a")
			c.says(1, "s-a", idleRecord)
			c.step(5*time.Second, false)
			c.shows("/ws")
			c.step(2*Tick, false)
			want("at the first failure", unreadable)
			// The mode is read a tick after the wait.
			from := map[int]string{waitRead: "4.5s", modeRead: "4.75s"}[kind]
			if got := c.tries(kind, 12*time.Minute); got != from+" 10s 30s 1m0s 5m0s 5m0s" {
				t.Errorf("it was tried again after %s", got)
			}
			c.signs(kind, 1, "s-a")
			c.step(time.Second, false)
			c.passes(time.Second, time.Second)
			n := c.reads(kind, "s-a")
			if _, rest, _ := strings.Cut(c.tries(kind, 3*time.Minute), " "); rest != "10s 30s 1m0s" {
				t.Errorf("after a sign it was tried again after 5s and then %s", rest)
			}
			if now := c.reads(kind, "s-a"); now != n+4 {
				t.Errorf("in 3 minutes after a sign it was tried again %d times, want 4", now-n)
			}
			want("still failing", unreadable)
			c.broken(false)
			c.passes(5*time.Minute, 5*time.Second)
			want("once it can be read", [kinds]string{pagedata.WaitOK, pagedata.ModeInteractive}[kind])
			if got := c.tries(kind, 10*time.Minute); got != "" {
				t.Errorf("once good, it was read again after %s", got)
			}
		})
	}
}

// A sign during a read that has to stand has another follow it, and that one's
// failure counts as the first.
func TestSignDuringAReadThatFails(t *testing.T) {
	c := newStopping(t, "/ws:a")
	c.fails(waitRead, "s-a")
	c.says(1, "s-a", idleRecord)
	c.step(5*time.Second, false)
	release := c.koto.hold(waitRead)
	c.shows("/ws")
	for range maxThrown + 1 {
		c.stepWith("koto", time.Second)
		c.signs(waitRead, 1, "s-a")
	}
	c.stepWith("koto", time.Second)
	if n := c.reads(waitRead, "s-a"); n != maxThrown+1 {
		t.Fatalf("%d reads began, want %d", n, maxThrown+1)
	}
	release()
	c.settle()
	if got := c.tries(waitRead, 2*time.Minute); got != "0s 5s 10s 30s 1m0s" {
		t.Errorf("it was read after %s, want at once and then after 5s, 10s, 30s and 1m", got)
	}
}

// thirty lists thirty stopped sessions koto can't answer about, in one kind of
// read, beside a, which it can.
func thirty(t *testing.T, kind int, more ...string) (c *stopping, bad []string) {
	t.Helper()
	return unanswered(t, kind, 30, more...)
}

func unanswered(t *testing.T, kind, many int, more ...string) (c *stopping, bad []string) {
	t.Helper()
	all := append([]string{"/ws:a"}, more...)
	for i := range many {
		all = append(all, fmt.Sprintf("/ws:n%02d", i))
		bad = append(bad, fmt.Sprintf("s-n%02d", i))
	}
	c = newStopping(t, all...)
	c.says(1, "s-a", idleRecord)
	for i, s := range bad {
		c.says(100+i, s, idleRecord)
	}
	c.fails(kind, bad...)
	return c, bad
}

// What failures cost in runs of koto, beside each failed read's first: four in
// the first minutes and then 12 an hour, and nothing for any other session.
func TestWhatFailuresCost(t *testing.T) {
	total := func(c *stopping) (n int) {
		c.koto.set(func() {
			for _, reads := range []map[string]int{c.koto.waits, c.koto.modes} {
				for _, r := range reads {
					n += r
				}
			}
		})
		return n
	}
	for kind, name := range kindNames {
		t.Run("one "+name, func(t *testing.T) {
			c := newStopping(t, "/ws:a", "/ws:b", "/ws:c")
			for i, s := range []string{"s-a", "s-b", "s-c"} {
				c.says(i+1, s, idleRecord)
			}
			c.fails(kind, "s-a")
			c.step(5*time.Second, false)
			c.shows("/ws")
			c.step(2*time.Second, false)
			first := total(c)
			c.step(118*time.Second, false)
			start := total(c)
			c.passes(10*time.Minute, time.Second)
			idle := total(c)
			c.unseen(50*time.Minute, time.Second)
			if a, b, d := start-first, idle-start, total(c)-start; a != 4 || b != 2 || d != 12 {
				t.Errorf("%d tries in the first 2 minutes, %d in ten idle ones and %d in an hour, want 4, 2 and 12", a, b, d)
			}
		})
	}
	for _, signed := range []bool{false, true} {
		t.Run(fmt.Sprintf("thirty waits, a sign each second for one %v", signed), func(t *testing.T) {
			c, bad := thirty(t, waitRead)
			c.shows("/ws")
			c.step(3*time.Minute, false)
			for _, s := range bad {
				if n := c.reads(waitRead, s); n != 5 {
					t.Errorf("%s was read %d times in the first 3 minutes, want once and 4 more", s, n)
				}
			}
			before := map[string]int{}
			for _, s := range bad {
				before[s] = c.reads(waitRead, s)
			}
			for range 3600 {
				if signed {
					c.Loop.mu.Lock()
					c.Loop.koto.stops["d-n00"].wait.sign()
					c.Loop.mu.Unlock()
				}
				c.unseen(time.Second, time.Second)
			}
			for i, s := range bad {
				want := 12
				if signed && i == 0 {
					want = 3600 // One for each sign.
				}
				if n := c.reads(waitRead, s) - before[s]; n != want {
					t.Errorf("%s was read %d times in an hour, want %d", s, n, want)
				}
			}
			c.wantReads("beside the thirty", 1, 1)
		})
	}
}

// slowly returns a step of one tick in which each read of a kind takes koto that
// long, and what lets go of the last of them. After the clock is set back, a read
// under way takes that long from then.
func (c *stopping) slowly(kind int, takes time.Duration) (step, end func()) {
	type held struct {
		since   time.Time
		release func()
	}
	var all []held
	step = func() {
		c.t.Helper()
		for i := range all {
			if all[i].since.After(c.now()) {
				all[i].since = c.now()
			}
		}
		for len(all) > 0 && c.now().Sub(all[0].since) >= takes {
			all[0].release()
			all = all[1:]
		}
		c.until("the reads koto ended to be taken in", func() bool {
			c.Loop.mu.Lock()
			defer c.Loop.mu.Unlock()
			return c.Loop.koto.out == c.kotoHeld()
		})
		all = append(all, held{c.now(), c.koto.hold(kind)})
		c.stepWith("koto", Tick)
	}
	return step, func() {
		for _, h := range all {
			h.release()
		}
		c.settle()
	}
}

// A hundred modes that fail, and take koto's whole 3 seconds each, need longer
// for one turn than the 5 minutes after which the first of them is owed again.
// Each still gets its turn.
func TestVeryManyFailedReadsTakeTurns(t *testing.T) {
	const takes, many = 3 * time.Second, 100
	c, bad := unanswered(t, modeRead, many)
	c.step(5*time.Second, false)
	c.shows("/ws")
	step, end := c.slowly(modeRead, takes)
	defer end()
	began, seen, last := c.now(), map[string]int{}, map[string]time.Time{}
	var longest time.Duration
	for c.now().Sub(began) < 40*time.Minute {
		at := c.now()
		step()
		c.koto.set(func() {
			for _, s := range bad {
				if n := c.koto.modes[s]; n != seen[s] {
					if n > 1 {
						longest = max(longest, at.Sub(last[s]))
					}
					seen[s], last[s] = n, at
				}
			}
		})
	}
	turn := many * (takes + Tick)
	for _, s := range bad {
		longest = max(longest, c.now().Sub(last[s]))
		if seen[s] < 5 {
			t.Errorf("%s was read %d times in 40 minutes, want 5 at least", s, seen[s])
		}
	}
	if longest > turn+2*takes {
		t.Errorf("a read waited %v for its turn, want about the %v that all of them take", longest, turn)
	}
	t.Logf("a hundred failing modes: each was read again within %v", longest)
}

// Thirty reads that fail together and take koto's whole 3 seconds each take
// turns, and leave slots for the page's routes, for a new stop and for a
// session a person opens.
func TestFailedReadsTakeTurns(t *testing.T) {
	const takes = 3 * time.Second
	for kind, name := range kindNames {
		t.Run(name, func(t *testing.T) {
			c, bad := thirty(t, kind, "/ws:b", "/other:o")
			slots := [kinds]chan struct{}{c.Loop.koto.WaitSlots, c.Loop.koto.ModeSlots}[kind]
			c.says(2, "s-b", busyRecord)
			c.says(3, "s-o", idleRecord)
			c.step(5*time.Second, false)
			c.shows("/ws")
			most := 0
			step, end := c.slowly(kind, takes)
			defer end()
			slow := func() {
				t.Helper()
				step()
				most = max(most, len(slots))
			}
			for start := c.now(); c.now().Sub(start) < 15*time.Minute; {
				slow()
			}
			for _, s := range bad {
				if n := c.reads(kind, s); n < 5 || n > 8 {
					t.Errorf("%s was read %d times in 15 minutes, want 5 to 8", s, n)
				}
			}

			// A machine that slept owes every retry at once.
			round := time.Duration(len(bad)/maxFilling[kind]) * (takes + Tick)
			c.jump(time.Hour)
			woke, before := c.now(), map[string]int{}
			for _, s := range bad {
				before[s] = c.reads(kind, s)
			}
			for slices.ContainsFunc(bad, func(s string) bool { return c.reads(kind, s) == before[s] }) {
				slow()
				if c.now().Sub(woke) > 5*time.Minute {
					t.Fatal("5 minutes after the machine woke, not every read was tried")
				}
			}
			if took := c.now().Sub(woke); took > round {
				t.Errorf("a round of all thirty took %v, want %v at most", took, round)
			} else {
				t.Logf("the last of thirty began %v after they were all owed", took)
			}
			if most != maxFilling[kind] {
				t.Errorf("the retries held %d of %d slots at most, want %d", most, cap(slots), maxFilling[kind])
			}

			soon := func(what, s string, begin func()) {
				t.Helper()
				c.jump(time.Hour)
				slow()
				if len(slots) != maxFilling[kind] {
					t.Fatal("no round of retries is under way")
				}
				if n := c.reads(kind, s); n != 0 {
					t.Fatalf("%s was read %d times before", what, n)
				}
				begin()
				for c.entry("d-"+s[2:]).Mark != pagedata.MarkYourTurn {
					slow() // An idle session is marked once its record has settled.
				}
				start := c.now()
				for c.reads(kind, s) == 0 {
					slow()
					if c.now().Sub(start) > 2*time.Second {
						t.Fatalf("%s had no read in 2 seconds", what)
					}
				}
			}
			soon("a session a person opened", "s-o", func() { c.shows("/ws", "d-o") })
			soon("a new stop", "s-b", func() { c.says(2, "s-b", idleRecord) })

			// Every one of them fails until now, and koto stays as slow.
			c.broken(false)
			start := c.now()
			for len(c.unread()) > 0 {
				slow()
				if c.now().Sub(start) > 10*time.Minute {
					t.Fatalf("10 minutes after koto came back, %q can't be read", c.unread())
				}
			}
			if took := c.now().Sub(start); took > 5*time.Minute+round {
				t.Errorf("koto was back for %v before all thirty were read, want 5 minutes and the %v of a round at most", took, round)
			} else {
				t.Logf("all thirty were read %v after koto came back", took)
			}
		})
	}
}

// A failed read of a session no window shows any more isn't tried, and one
// that's shown again is read afresh.
func TestFailedReadOfAWindowThatLeft(t *testing.T) {
	for kind, name := range kindNames {
		t.Run(name, func(t *testing.T) {
			c := newStopping(t, "/ws:a")
			c.fails(kind, "s-a")
			c.says(1, "s-a", idleRecord)
			c.step(5*time.Second, false)
			c.shows("/ws")
			c.step(20*time.Second, false)
			n := c.reads(kind, "s-a")
			if n != 3 {
				t.Fatalf("it was read %d times in 20 seconds, want 3", n)
			}
			c.shows() // The next try would come 25 seconds from now.
			c.passes(time.Hour, 5*time.Second)
			if now := c.reads(kind, "s-a"); now != n {
				t.Errorf("with no window it was tried %d times", now-n)
			}
			c.shows("/ws")
			if _, rest, _ := strings.Cut(c.tries(kind, 3*time.Minute), " "); rest != "5s 10s 30s 1m0s" {
				t.Errorf("shown again, it was tried again after %s", rest)
			}
		})
	}
}

// A clock set back an hour doesn't put a read's next try off by that hour. The
// session waits on a question, since that mark doesn't go by the clock.
func TestClockSetBackWithAFailedRead(t *testing.T) {
	c := newStopping(t, "/ws:a")
	c.fails(waitRead, "s-a")
	c.says(1, "s-a", questionRecord)
	c.shows("/ws")
	c.passes(3*time.Minute, 5*time.Second)
	c.wantWait("with koto failing", pagedata.WaitUnreadable)
	c.jump(-time.Hour)
	c.broken(false)
	c.passes(5*time.Minute+5*time.Second, 5*time.Second)
	c.wantWait("5 minutes after the clock was set back", pagedata.WaitOK)
}

// A koto found too old is what a session's wait says, also when its own read
// had failed before that.
func TestTooOldAfterAFailure(t *testing.T) {
	c := newStopping(t, "/ws:a", "/ws:b")
	c.fails(waitRead, "s-a")
	c.says(1, "s-a", idleRecord)
	c.says(2, "s-b", busyRecord)
	c.shows("/ws")
	c.step(20*time.Second, false)
	c.wantWait("with its read failed", pagedata.WaitUnreadable)
	c.koto.set(func() { c.koto.tooOld = true })
	c.says(2, "s-b", idleRecord)
	c.step(5*time.Second, false)
	c.wantWait("with koto found too old by another session's read", pagedata.WaitUpdateKoto)
}

// With a koto that's too old, nothing is tried again by the clock, not even a
// mode that failed, until another koto is there.
func TestNoRetriesOfAKotoTooOld(t *testing.T) {
	c := newStopping(t, "/ws:a", "/ws:b")
	bin := t.TempDir()
	c.Loop.koto.Search = []string{bin}
	install := func(text string) {
		file(t, filepath.Join(bin, "koto"), text, c.now())
		if err := os.Chmod(filepath.Join(bin, "koto"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	install("old")
	c.fails(modeRead, "s-a")
	c.says(1, "s-a", idleRecord)
	c.says(2, "s-b", busyRecord)
	c.shows("/ws")
	c.step(5*time.Second, false)
	c.koto.set(func() { c.koto.tooOld = true })
	c.says(2, "s-b", idleRecord)
	c.step(5*time.Second, false)
	waits, modes := c.koto.counts("s-a")
	c.passes(time.Hour, 5*time.Second)
	c.wantReads("an hour with the old koto", waits, modes)
	if n := c.reads(waitRead, "s-b"); n != 1 {
		t.Errorf("the old koto was asked for b's wait %d times, want 1", n)
	}
	c.koto.set(func() { c.koto.tooOld = false })
	c.broken(false)
	install("newer")
	c.passes(15*time.Second, 5*time.Second)
	if out := c.unread(); len(out) > 0 {
		t.Errorf("with a newer koto, %q can't be read", out)
	}

	// That answer ends a row of failures, so those of the next koto start over.
	c.broken(true)
	c.signs(waitRead, 1, "s-a")
	c.passes(3*time.Minute, 5*time.Second)
	c.koto.set(func() { c.koto.tooOld = true })
	c.passes(6*time.Minute, 5*time.Second)
	c.wantWait("with an old koto again", pagedata.WaitUpdateKoto)
	c.koto.set(func() { c.koto.tooOld = false })
	install("the newest")
	if _, rest, _ := strings.Cut(c.tries(waitRead, 2*time.Minute), " "); rest != "5s 10s 30s 1m0s" {
		t.Errorf("with the newest koto it was tried again after %s", rest)
	}
}
