package watch

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/kotorun"
	"github.com/tsukumogami/bunki/core/internal/pagedata"
)

// Four sessions whose logs move every second and a koto that takes its whole 3
// seconds keep every slot. An older session still gets its answer, for a sign and
// for a failed read to try again, and so does the raiser of a need: it waits for
// turnAfter, then for a slot, and then for koto. Without that it would wait for as
// long as the logs move.
func TestAReadGetsItsTurn(t *testing.T) {
	const takes = 3 * time.Second
	const within = turnAfter + takes + takes + time.Second
	for _, row := range []struct {
		name, read string
		start      func(c *needing)
		owed       func(c *needing)
	}{
		{"for a sign", "s-a", func(*needing) {}, func(c *needing) { c.file("run-a/koto-run-a.state.jsonl", "moved") }},
		{"for a failed read", "s-a", func(c *needing) { c.fails(waitRead, "s-a") }, func(*needing) {}},
		{"for a raiser", "report-check", func(c *needing) {
			c.koto.wait["report-check"] = waiting("report-check")
			c.tell("s-top", asks(need("report-check", 1, "one", 0)))
		}, func(c *needing) { c.file(logOf("report-check"), "moved") }},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := newNeeding(t, "/ws:top", "/ws:a", "/ws:b", "/ws:c", "/ws:d", "/ws:e")
			c.says(9, "s-top", busyRecord)
			for i, s := range []string{"a", "b", "c", "d", "e"} {
				c.koto.wait["s-"+s] = waiting("run-" + s)
				c.file("run-"+s+"/koto-run-"+s+".state.jsonl", "at first")
				c.says(i+1, "s-"+s, questionRecord)
				c.jump(time.Minute) // a is the one that stopped longest ago.
			}
			row.start(c)
			c.shows("/ws")
			step, end := c.slowly(waitRead, takes)
			defer end()
			run := func(d time.Duration) {
				t.Helper()
				for i := range int(d / Tick) {
					if i%lookEvery == 0 {
						for _, s := range []string{"b", "c", "d", "e"} {
							c.file("run-"+s+"/koto-run-"+s+".state.jsonl", c.now().String())
						}
					}
					step()
				}
			}
			run(time.Minute)
			if n := len(c.Loop.koto.WaitSlots); n != 4 {
				t.Fatalf("%d slots are taken, want all 4", n)
			}
			n := c.reads(waitRead, row.read)
			if n == 0 {
				t.Fatal("it was never read at all")
			}
			row.owed(c)
			before := c.reads(waitRead, "s-b")
			// A failed read is owed by the clock, five minutes at the most after
			// the last.
			started := c.now()
			for c.reads(waitRead, row.read) == n {
				run(time.Second)
				if w := c.now().Sub(started); w > within && row.name != "for a failed read" || w > retries[len(retries)-1]+within {
					t.Fatalf("it had no read for %v", w)
				}
			}
			if c.reads(waitRead, "s-b") == before {
				t.Error("the busy sessions had no turn meanwhile")
			}
		})
	}
}

// An older session whose log moves every second too has its reads let go of like
// the others'. It gets answers all the same, each within turnAfter, the time until a
// slot is free and that of the three reads that maxThrown allows for one: a read let
// go of doesn't send it to the back again. The same holds from the moment the clock is
// set back while a read runs that's let go of next.
func TestABusySessionGetsItsTurn(t *testing.T) {
	const takes = 3 * time.Second
	const within = turnAfter + takes + (maxThrown+1)*takes + time.Second
	c := newStopping(t, "/ws:a", "/ws:b", "/ws:c", "/ws:d", "/ws:e")
	all := []string{"a", "b", "c", "d", "e"}
	logOf := func(s string) string { return "run-" + s + "/koto-run-" + s + ".state.jsonl" }
	for i, s := range all {
		c.koto.wait["s-"+s] = waiting("run-" + s)
		c.file(logOf(s), "at first")
		c.says(i+1, "s-"+s, questionRecord)
		c.jump(time.Minute)
	}
	c.shows("/ws")
	step, end := c.slowly(waitRead, takes)
	defer end()
	// An answer tells how many reads there were before it, so each is another.
	last, at, answers, back := "", c.now(), 0, false
	for i := range int(3 * time.Minute / Tick) {
		c.Loop.mu.Lock()
		a := c.Loop.koto.stops["d-a"]
		first := a != nil && a.wait.run != nil && a.wait.thrown == 0 // The next sign lets go of it.
		c.Loop.mu.Unlock()
		if !back && i > int(time.Minute/Tick) && first {
			c.jump(-time.Hour)
			at, back = c.now(), true
		}
		if i%lookEvery == 0 {
			for _, s := range all {
				c.file(logOf(s), c.now().String())
			}
		}
		step()
		if a := c.entry("d-a").WaitAnswer; a != nil && a.Wait != nil && a.Wait.RecordedAt != last {
			last, at, answers = a.Wait.RecordedAt, c.now(), answers+1
		}
		if w := c.now().Sub(at); w > within {
			t.Fatalf("after %d answers it had no other for %v, want one within %v", answers, w, within)
		}
	}
	if !back {
		t.Error("the clock was never set back")
	}
}

// What a sign asks for goes first and what a window newly shows next, each with
// the newest stop first, and failed reads go last, in the order they fell due.
// Whatever has waited for turnAfter goes before all that, the longest wait first.
func TestOrderOfReads(t *testing.T) {
	c := newStopping(t, "/ws:a", "/ws:b", "/ws:c", "/ws:d", "/ws:e", "/ws:f", "/ws:g", "/ws:h")
	for i, s := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		c.says(i+1, "s-"+s, questionRecord)
		c.jump(time.Minute)
	}
	c.shows("/ws")
	c.step(5*time.Second, false)
	c.Loop.mu.Lock()
	defer c.Loop.mu.Unlock()
	now := c.now()
	wait := func(id string) *reading { return &c.Loop.koto.stops[id].wait }
	order := func() (out []string) {
		all := map[*reading]string{}
		for id := range c.Loop.koto.stops {
			all[wait(id)] = id
		}
		for _, r := range c.owedStops(now) {
			out = append(out, all[r.reading])
		}
		return out
	}
	if got := order(); len(got) != 0 {
		t.Fatalf("%q are owed a read with nothing to read", got)
	}
	for _, id := range []string{"d-a", "d-b"} {
		wait(id).sign()
	}
	for _, id := range []string{"d-c", "d-d"} {
		wait(id).due = true
	}
	wait("d-e").next = now.Add(-2 * time.Second)
	wait("d-f").next = now.Add(-time.Second)
	wait("d-g").next = now.Add(-3 * time.Second)
	wait("d-h").next = now.Add(time.Second) // Not due yet.
	want := []string{"d-b", "d-a", "d-d", "d-c", "d-g", "d-e", "d-f"}
	if got := order(); !slices.Equal(got, want) {
		t.Errorf("the reads go in the order %q, want %q", got, want)
	}

	// Two have waited long. All slots but one are taken, so one read starts.
	now = now.Add(turnAfter / 2)
	wait("d-e").since = now.Add(-turnAfter)
	wait("d-c").since = now.Add(-turnAfter - time.Second)
	for range cap(c.Loop.koto.WaitSlots) - 1 {
		c.Loop.koto.WaitSlots <- struct{}{}
	}
	for _, id := range []string{"d-c", "d-e", "d-b"} {
		// Until every read has had its try, koto doesn't answer: a slot that came
		// free meanwhile would rightly go to the next.
		answer := c.koto.hold(waitRead)
		c.startReads(now)
		answer()
		if wait(id).run == nil || !wait(id).since.IsZero() {
			t.Fatalf("%s has no read under way, or still waits", id)
		}
		for other := range c.Loop.koto.stops {
			if other != id && wait(other).run != nil {
				t.Errorf("%s is read before its turn", other)
			}
		}
		// Free its slot for the next. Its answer counts for nothing.
		wait(id).drop()
		c.Loop.mu.Unlock()
		c.until("the read to end", func() bool {
			c.Loop.mu.Lock()
			defer c.Loop.mu.Unlock()
			return c.Loop.koto.out == 0
		})
		c.Loop.mu.Lock()
	}
}

// A file koto writes while a session's first read runs, before the Loop has ever
// looked at that file, has the session read once more. One that's older hasn't.
func TestFirstLookAtAFile(t *testing.T) {
	for _, row := range []struct {
		name, path   string
		wait         bool // it's the wait that names the file, or else the mode
		waits, modes int
	}{
		{"the log a wait names", logOfA, true, 2, 0},
		{"the mode", modeOfA, false, 1, 2},
	} {
		for _, late := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, written during the read %v", row.name, late), func(t *testing.T) {
				c := newStopping(t, "/ws:a")
				kind := modeRead
				if row.wait {
					c.koto.wait["s-a"] = waiting("report-check")
					kind = waitRead
				}
				if !late {
					c.file(row.path, "before")
					c.jump(time.Minute)
				}
				c.shows("/ws")
				c.says(1, "s-a", idleRecord)
				for c.reads(kind, "s-a") == 0 {
					c.step(Tick, false)
				}
				c.Loop.mu.Lock()
				for _, s := range c.Loop.koto.stops {
					if kind == modeRead && s.filed || s.log != nil {
						t.Error("the file was looked at before it was written")
					}
				}
				c.Loop.mu.Unlock()
				if late {
					c.file(row.path, "during")
				}
				c.step(10*time.Second, false)
				waits, modes := row.waits, row.modes
				if !late {
					waits, modes = min(waits, 1), min(modes, 1)
				}
				c.wantReads("10 seconds later", waits, modes)
			})
		}
	}
}

// panics is a koto whose first read of each kind panics.
type panics struct {
	*fakeKoto
	left [kinds]int
}

func (k *panics) first(kind int) {
	panicking := false
	k.set(func() {
		panicking = k.left[kind] > 0
		k.left[kind]--
	})
	if panicking {
		panic("a read that panics")
	}
}

func (k *panics) WaitByHarness(ctx context.Context, h kotorun.HarnessID) (kotorun.Result, error) {
	k.first(waitRead)
	return k.fakeKoto.WaitByHarness(ctx, h)
}

func (k *panics) Mode(ctx context.Context, h kotorun.HarnessID) (kotorun.Result, error) {
	k.first(modeRead)
	return k.fakeKoto.Mode(ctx, h)
}

// A panic in a read of koto's is a failed read: it says so, gives its slot back
// and is tried again.
func TestAPanicInARead(t *testing.T) {
	for kind, name := range kindNames {
		t.Run(name, func(t *testing.T) {
			c := newStopping(t, "/ws:a")
			if kind == waitRead {
				c.koto.wait["s-a"] = waiting("report-check")
			}
			k := &panics{fakeKoto: c.koto}
			k.left[kind] = 1
			waitSlots, modeSlots := make(chan struct{}, 4), make(chan struct{}, 2)
			c.SetKoto(Koto{Home: filepath.Dir(filepath.Dir(c.dir)), Waits: k, Modes: k, WaitSlots: waitSlots, ModeSlots: modeSlots})
			c.says(1, "s-a", idleRecord)
			c.shows("/ws")
			panicked := func() (is bool) {
				k.set(func() { is = k.left[kind] == 0 })
				return is
			}
			for start := c.now(); !panicked() && c.now().Sub(start) < 10*time.Second; {
				c.step(Tick, false)
			}
			c.step(4*time.Second, false) // The stop is held for 3. A failed read is tried again after 5.
			want := []func(when, want string){c.wantWait, c.wantMode}[kind]
			want("after the panic", pagedata.WaitUnreadable)
			if n := len(waitSlots) + len(modeSlots); n != 0 {
				t.Errorf("%d slots are held with nothing running", n)
			}
			c.step(10*time.Second, false)
			want("once it was tried again", []string{"1", pagedata.ModeInteractive}[kind])
		})
	}
}

// The newest of koto's folders for a session can go away while it stays stopped.
// The mode is read again, and from then on a change to the one that's newest now
// is seen.
func TestADeletedAnchor(t *testing.T) {
	const second, third = "anchor-s-a-s2/ctx/koto/anchor/mode", "anchor-s-a-s3/ctx/koto/anchor/mode"
	c := newStopping(t, "/ws:a")
	for _, path := range []string{modeOfA, second, third} {
		c.file(path, "one")
	}
	c.says(1, "s-a", idleRecord)
	c.jump(time.Minute)
	c.shows("/ws")
	c.step(10*time.Second, false)
	c.wantReads("at first", 1, 1)
	remove(t, filepath.Join(c.dir, "anchor-s-a-s2"))
	c.step(5*time.Second, false)
	c.wantReads("with the second gone and the third there", 1, 1)
	c.file(third, "another")
	c.step(5*time.Second, false)
	c.wantReads("after a move of the third's", 1, 2)
	remove(t, filepath.Join(c.dir, "anchor-s-a-s3"))
	c.step(5*time.Second, false)
	c.wantReads("with the third gone too", 1, 3)
	c.file(modeOfA, "another")
	c.step(5*time.Second, false)
	c.wantReads("after a move of the first's", 1, 4)
}
