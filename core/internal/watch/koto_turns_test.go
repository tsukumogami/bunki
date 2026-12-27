package watch

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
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
		c.Loop.startReads(now)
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
