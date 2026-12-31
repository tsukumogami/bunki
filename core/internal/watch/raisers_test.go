package watch

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/store"
)

// wantRaiser checks what the store says of a raiser's wait: "none" without an
// entry, or else its status, or which of koto's answers it is, as waiting numbers
// them.
func (c *needing) wantRaiser(when, top, name, want string) {
	c.t.Helper()
	got := "none"
	if v, ok := c.store.Get(store.RaiserKey(top, name)); ok {
		doc := v.(store.Raiser).Wait
		got = doc.Status
		if doc.Wait != nil {
			got = doc.Wait.RecordedAt
		}
	}
	if got != want {
		c.t.Errorf("%s, %s in the tree of %s has the wait answer %q, want %q", when, name, top, got, want)
	}
}

// wantByName checks how many reads there were by a koto name.
func (c *needing) wantByName(when, name string, want int) {
	c.t.Helper()
	if n := c.reads(waitRead, name); n != want {
		c.t.Errorf("%s, %s was read %d times by name, want %d", when, name, n, want)
	}
}

func logOf(name string) string { return name + "/koto-" + name + ".state.jsonl" }

// Each sign that a raiser's wait may have changed has it read once. Nothing else
// does.
func TestRaiserSigns(t *testing.T) {
	const onB = `{"kind":"session","sessions":["anchor-s-b"],"met":false}`
	mine, others := need("report-check", 1, "one", 0), need("another-check", 1, "other", 0)
	for _, row := range []struct {
		name  string
		items string
		sign  func(c *needing)
		want  int
	}{
		{"nothing", "", func(*needing) {}, 0},
		{"its koto log moves", "", func(c *needing) { c.file(logOf("report-check"), "another") }, 1},
		{"another's koto log moves", "", func(c *needing) { c.file(logOf("another-check"), "another") }, 0},
		{"its need changes", "", func(c *needing) { c.tell("s-a", asks(need("report-check", 1, "two", 0), others)) }, 1},
		{"it has another need", "", func(c *needing) { c.tell("s-a", asks(mine, need("report-check", 2, "two", 0), others)) }, 1},
		{"two of its needs come", "", func(c *needing) {
			c.tell("s-a", asks(mine, need("report-check", 2, "two", 0), need("report-check", 3, "three", 0), others))
		}, 1},
		{"its need is older", "", func(c *needing) { c.tell("s-a", asks(need("report-check", 1, "one", time.Hour), others)) }, 0},
		{"another's need changes", "", func(c *needing) { c.tell("s-a", asks(mine, need("another-check", 1, "two", 0))) }, 0},
		{"the needs can't be read", "", func(c *needing) { c.tell("s-a", "") }, 0},
		{"a session it names stops", onB, func(c *needing) { c.says(2, "s-b", questionRecord) }, 1},
		{"a session it names ends", onB, func(c *needing) {
			c.niwa.set(func() { c.niwa.result = listed("/ws:a") })
			c.List(context.Background())
			c.settleHeld()
		}, 1},
		{"a session it doesn't name stops", "", func(c *needing) { c.says(2, "s-b", questionRecord) }, 0},
		{"a time in it comes", "at", func(*needing) {}, 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := newNeeding(t, "/ws:a", "/ws:b")
			c.tell("s-a", asks(mine, others))
			c.file(logOf("report-check"), "one")
			c.file(logOf("another-check"), "one")
			switch row.items {
			case "":
				c.koto.wait["report-check"] = waiting("report-check")
			case "at":
				at := c.now().Add(time.Minute + 15*time.Second)
				c.koto.wait["report-check"] = waiting("report-check", `{"kind":"time","at":"`+at.Format(time.RFC3339)+`","met":false}`)
			default:
				c.koto.wait["report-check"] = waiting("report-check", row.items)
			}
			c.working("/ws", "s-a", "s-b")
			c.goes(10 * time.Second)
			c.wantByName("at first", "report-check", 1)
			c.wantRaiser("at first", "d-a", "report-check", "1")
			row.sign(c)
			c.goes(20 * time.Second)
			c.wantByName("after the sign", "report-check", 1+row.want)
			c.wantRaiser("after the sign", "d-a", "report-check", fmt.Sprint(1+row.want))
		})
	}
}

// A session it names that starts again is a sign too, though no session is
// stopped by then.
func TestRaiserReadAsTheSessionItWaitsForStarts(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/ws:b")
	c.tell("s-a", asks(need("report-check", 1, "one", 0)))
	c.koto.wait["report-check"] = waiting("report-check", `{"kind":"session","sessions":["anchor-s-b"],"met":false}`)
	c.says(1, "s-a", busyRecord)
	c.says(2, "s-b", questionRecord)
	c.jump(time.Minute)
	c.shows("/ws")
	c.goes(10 * time.Second)
	c.wantByName("at first", "report-check", 1)
	c.says(2, "s-b", busyRecord)
	c.goes(10 * time.Second)
	c.wantByName("with b at work again", "report-check", 2)
}

// Who raised a need is read by name unless the page wouldn't: a listed session
// that can't be running isn't, nor one stopped in the same tree whose own wait is
// of the koto session that raised the need.
func TestRaisersByTodaysRule(t *testing.T) {
	const raiser = "anchor-s-b"
	broken := func(int) string { return "?" }
	for _, row := range []struct {
		name   string
		record string // the raiser's, none without one
		own    func(int) string
		gone   bool
		apart  bool   // the raiser is in no tree with the need's
		mark   string // what it has to be marked, if that's what the row is about
		want   int
	}{
		{name: "working", record: busyRecord, want: 1},
		{name: "stopped, with a wait of that koto session", record: questionRecord, own: waiting(raiser)},
		{name: "stopped, with a wait of another", record: questionRecord, own: waiting("report-check"), want: 1},
		{name: "stopped, with a wait of none", record: questionRecord, want: 1},
		{name: "stopped, with a wait that can't be read", record: questionRecord, own: broken, want: 1},
		{name: "stopped in another tree, with a wait of that koto session", record: questionRecord, own: waiting(raiser), apart: true, want: 1},
		{name: "not running", mark: pagedata.MarkNotRunning},
		{name: "unknown", record: `"status":"something new"`, mark: pagedata.MarkUnknown},
		{name: "gone", gone: true, mark: pagedata.MarkGone},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := newNeeding(t, "/ws:a", "/ws:b")
			if row.apart {
				c.niwa.links["/ws"] = nil
			}
			if row.own != nil {
				c.koto.wait["s-b"] = row.own
			}
			res := listed("/ws:a", "/ws:b")
			for i := range res.Sessions {
				res.Sessions[i].Exists = "yes"
			}
			if row.gone {
				res.Sessions[1].Exists = "no"
			}
			c.niwa.set(func() { c.niwa.result = res })
			c.tell("s-a", asks(need(raiser, 1, "one", 0)))
			c.says(1, "s-a", busyRecord)
			if row.record != "" {
				c.says(2, "s-b", row.record)
			}
			c.jump(time.Minute)
			c.shows("/ws")
			c.goes(4 * time.Second)
			if mark := c.entry("d-b").Mark; row.mark != "" && mark != row.mark {
				t.Errorf("the raiser is marked %s, want %s", mark, row.mark)
			}
			c.wantByName("in the end", raiser, row.want)
			c.wantRaiser("in the end", "d-a", raiser, map[int]string{0: "none", 1: pagedata.WaitOK}[row.want])
		})
	}

	t.Run("a stop whose own wait hasn't answered", func(t *testing.T) {
		c := newNeeding(t, "/ws:a", "/ws:b")
		c.tell("s-a", asks(need(raiser, 1, "one", 0)))
		c.says(1, "s-a", busyRecord)
		c.says(2, "s-b", questionRecord)
		c.jump(time.Minute)
		release := c.koto.hold(waitRead)
		c.shows("/ws")
		c.stepWith("koto", 3*time.Second)
		c.wantNeeds("with b's wait out", "d-a", "ok: one")
		c.wantByName("with b's wait out", raiser, 0)
		release()
		c.goes(3 * time.Second)
		c.wantByName("once it answered of no koto session", raiser, 1)
	})
}

// While a raiser's stop is held, who reads its wait goes by the entry a window has,
// as the page's rule does, and not by the mark that's coming.
func TestARaiserWhoseStopIsHeld(t *testing.T) {
	const raiser = "anchor-s-b"
	start := func(t *testing.T, own, record string) *needing {
		t.Helper()
		c := newNeeding(t, "/ws:a", "/ws:b")
		c.koto.wait["s-b"], c.koto.wait[raiser] = waiting(own), waiting(raiser)
		c.tell("s-a", asks(need(raiser, 1, "one", 0)))
		c.file(logOf(raiser), "one")
		c.working("/ws", "s-a", "s-b")
		c.says(2, "s-b", record)
		c.goes(10 * time.Second)
		return c
	}
	// until ticks until b's stop shows, with a check at each tick before that.
	until := func(c *needing, before string, check func()) {
		c.t.Helper()
		for range 10 * int(time.Second/Tick) {
			c.goes(Tick)
			switch mark := c.entry("d-b").Mark; mark {
			case before:
				check()
			case pagedata.MarkYourTurn:
				return
			default:
				c.t.Fatalf("while the stop is held, b is marked %q", mark)
			}
		}
		c.t.Fatal("b's stop never showed")
	}

	t.Run("with a turn-end line and a slow koto", func(t *testing.T) {
		c := start(t, raiser, busyRecord)
		c.wantRaiser("at work", "d-a", raiser, "1")
		release := c.koto.hold(waitRead)
		defer release()
		c.writes("s-b", asked("s-b", "p1", "Build it.")+says("s-b", "m1", "Built.")+turnEnd("s-b"))
		c.says(2, "s-b", idleRecord)
		checked := 0
		until(c, pagedata.MarkWorking, func() {
			checked++
			c.wantRaiser("while b says Working", "d-a", raiser, "1")
		})
		if checked < 3 {
			t.Errorf("the stop was held for %d ticks, too few to tell", checked)
		}
		release()
		c.goes(time.Second)
		c.wantRaiser("with b's own wait there", "d-a", raiser, "none")
		c.wantByName("in all", raiser, 1)
	})

	t.Run("with no turn-end line", func(t *testing.T) {
		c := start(t, raiser, busyRecord)
		c.says(2, "s-b", idleRecord)
		c.goes(time.Second)
		c.file(logOf(raiser), "another")
		until(c, pagedata.MarkWorking, func() {
			c.wantRaiser("while b says Working", "d-a", raiser, "1")
			c.wantByName("while b says Working", raiser, 1)
		})
		c.goes(2 * time.Second)
		c.wantRaiser("with b's own wait there", "d-a", raiser, "none")
		c.wantByName("in all", raiser, 1)
	})

	t.Run("with a wait of another koto session", func(t *testing.T) {
		c := start(t, "report-check", busyRecord)
		c.says(2, "s-b", idleRecord)
		c.goes(time.Second)
		c.file(logOf(raiser), "another")
		until(c, pagedata.MarkWorking, func() {})
		c.goes(2 * time.Second)
		c.wantRaiser("once it stopped", "d-a", raiser, "2")
		c.wantByName("in all", raiser, 2)
	})

	// A read owed since the raiser's log moved waits while the stop is held. With no
	// such move there's none, so it's the move that has it read.
	for _, row := range []struct {
		name  string
		moves bool
		want  int
	}{
		{"works again with a read owed", true, 2},
		{"works again with none owed", false, 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := start(t, raiser, busyRecord)
			c.says(2, "s-b", idleRecord)
			c.goes(time.Second)
			if row.moves {
				c.file(logOf(raiser), "another")
			}
			c.goes(time.Second)
			c.wantByName("while the stop is held", raiser, 1)
			c.wantRaiser("while the stop is held", "d-a", raiser, "1")
			c.says(2, "s-b", busyRecord)
			for range 3 * int(time.Second/Tick) {
				c.goes(Tick)
				if mark := c.entry("d-b").Mark; mark != pagedata.MarkWorking {
					t.Fatalf("at work again, b is marked %q", mark)
				}
			}
			c.wantByName("at work again", raiser, row.want)
			c.wantRaiser("at work again", "d-a", raiser, fmt.Sprint(row.want))
		})
	}

	// Once the mark shows without koto's answers, the stop's own wait may still be
	// the raiser's. The read by name runs when that wait turns out to be another's.
	t.Run("with a read owed and a koto slower than the mark waits", func(t *testing.T) {
		c := start(t, "report-check", busyRecord)
		release := c.koto.hold(waitRead)
		defer release()
		c.writes("s-b", asked("s-b", "p1", "Build it.")+says("s-b", "m1", "Built.")+turnEnd("s-b"))
		c.says(2, "s-b", idleRecord)
		c.goes(Tick)
		c.file(logOf(raiser), "another")
		until(c, pagedata.MarkWorking, func() {
			c.wantByName("while b says Working", raiser, 1)
			c.wantRaiser("while b says Working", "d-a", raiser, "1")
		})
		c.goes(time.Second)
		c.wantByName("with the mark alone", raiser, 1)
		c.wantRaiser("with the mark alone", "d-a", raiser, "none")
		release()
		c.goes(time.Second)
		c.wantByName("with b's own wait there", raiser, 2)
		c.wantRaiser("with b's own wait there", "d-a", raiser, "2")
	})

	t.Run("after a question, with no turn-end line", func(t *testing.T) {
		c := start(t, raiser, questionRecord)
		c.wantByName("at the question", raiser, 0)
		c.says(2, "s-b", idleRecord)
		until(c, pagedata.MarkWaiting, func() {
			c.wantByName("while b says Waiting", raiser, 0)
			c.wantRaiser("while b says Waiting", "d-a", raiser, "none")
		})
		c.goes(2 * time.Second)
		c.wantByName("in all", raiser, 0)
	})
}

// A need that two trees list has its raiser read once, for the tree that owns it.
func TestRaiserReadForTheOwningTreeAlone(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/ws:b", "/ws:c")
	c.niwa.links["/ws"] = []string{"s-c", "s-b"}
	shared := need("anchor-s-c", 1, "one", 0)
	c.tell("s-a", asks(shared))
	c.tell("s-b", asks(shared))
	c.working("/ws", "s-a", "s-b", "s-c")
	c.goes(10 * time.Second)
	c.wantNeeds("at first", "d-a", "ok: one")
	c.wantNeeds("at first", "d-b", "ok: one")
	c.wantByName("in all", "anchor-s-c", 1)
	c.wantRaiser("in the tree c is in", "d-b", "anchor-s-c", pagedata.WaitOK)
	c.wantRaiser("in the other", "d-a", "anchor-s-c", "none")
}

// A raiser's entry goes with its last need, and the answer of a read that ran by
// then counts for nothing, for one that raises another need later too.
func TestRaiserGoesWithItsNeed(t *testing.T) {
	c := newNeeding(t, "/ws:a")
	c.tell("s-a", asks(need("report-check", 1, "one", 0)))
	c.koto.wait["report-check"] = waiting("report-check")
	c.working("/ws", "s-a")
	c.goes(10 * time.Second)
	c.wantRaiser("at first", "d-a", "report-check", "1")
	gone := func() {
		c.tell("s-a", noNeeds)
		for range 40 {
			c.goes(Tick)
			e, _ := c.needsOf("d-a")
			_, there := c.store.Get(store.RaiserKey("d-a", "report-check"))
			if len(e.Needs) == 0 && there {
				t.Fatal("the need went before its raiser's entry")
			}
			if len(e.Needs) == 0 {
				return
			}
		}
		t.Fatal("the need never went")
	}
	gone()

	older := c.koto.hold(waitRead)
	c.tell("s-a", asks(need("report-check", 2, "two", 0)))
	c.goes(7 * time.Second)
	c.wantByName("with the need back", "report-check", 2)
	gone()
	c.koto.set(func() { c.koto.gates[waitRead] = nil })
	c.tell("s-a", asks(need("report-check", 3, "three", 0)))
	c.goes(7 * time.Second)
	c.wantRaiser("with the need back again", "d-a", "report-check", "3")
	older()
	c.goes(3 * time.Second)
	c.wantRaiser("once the older read ended", "d-a", "report-check", "3")
}

// A raiser that can't be read says so at once, is tried again as a stop is, and is
// kept while the needs can't be read.
func TestRaiserFails(t *testing.T) {
	c := newNeeding(t, "/ws:a")
	c.tell("s-a", asks(need("report-check", 1, "one", 0)))
	c.koto.wait["report-check"] = waiting("report-check")
	c.koto.set(func() { c.koto.broken = true })
	c.working("/ws", "s-a")
	c.goes(3 * time.Second)
	c.wantRaiser("with koto broken", "d-a", "report-check", pagedata.WaitUnreadable)
	c.goes(3 * time.Minute)
	c.wantByName("in three minutes", "report-check", 5)
	c.koto.set(func() { c.koto.broken = false })
	c.goes(5 * time.Minute)
	c.wantRaiser("with koto well", "d-a", "report-check", "6")
	c.tell("s-a", "")
	c.goes(20 * time.Second)
	c.wantNeeds("with the needs broken", "d-a", "unreadable, read failed: one")
	c.wantRaiser("with the needs broken", "d-a", "report-check", "6")

	c.koto.hold(waitRead)
	c.file(logOf("report-check"), "moved")
	c.goes(14 * time.Second)
	c.wantRaiser("with a read that hangs", "d-a", "report-check", pagedata.WaitUnreadable)
	c.koto.set(func() { c.koto.gates[waitRead] = nil })
}

// While koto's folder hangs a raiser's wait can't be read, as a stop's can't, and
// the answer it had is back once the folder is.
func TestRaiserWithKotosFolderHanging(t *testing.T) {
	c := newNeeding(t, "/ws:a")
	c.tell("s-a", asks(need("report-check", 1, "one", 0)))
	c.koto.wait["report-check"] = waiting("report-check")
	c.working("/ws", "s-a")
	c.goes(3 * time.Second)
	release := sync.OnceFunc(hangAt(c.clocked, c.dir))
	defer release()
	c.stepWith("koto's folder", 8*time.Second)
	c.wantRaiser("inside 10 seconds", "d-a", "report-check", "1")
	c.stepWith("koto's folder", 5*time.Second)
	c.wantRaiser("after 10 seconds", "d-a", "report-check", pagedata.WaitUnreadable)
	release()
	c.goes(3 * time.Second)
	c.wantRaiser("with the folder back", "d-a", "report-check", "1")
}

// A raiser's read goes after those of stopped sessions, one that only fills in
// what a window newly shows too, when both are owed at once.
func TestRaisersGoAfterStops(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/other:b")
	names := []string{"report-check", "another-check"}
	c.tell("s-a", asks(need(names[0], 1, "one", 0), need(names[1], 1, "two", 0)))
	c.says(1, "s-a", busyRecord)
	c.says(2, "s-b", questionRecord)
	c.jump(time.Minute)
	c.shows("/ws")
	c.goes(5 * time.Second)
	for _, name := range names {
		c.wantByName("at first", name, 1)
		c.file(logOf(name), "moved")
	}
	owed := func() (n int) {
		c.Loop.mu.Lock()
		defer c.Loop.mu.Unlock()
		for _, r := range c.Loop.koto.raisers {
			if r.wait.due {
				n++
			}
		}
		return n
	}
	for range 2 * lookEvery {
		if owed() == 0 {
			c.goes(Tick)
		}
	}
	if n := owed(); n != 2 {
		t.Fatalf("%d raisers are owed a read, want 2", n)
	}
	defer c.koto.hold(waitRead)()
	c.shows("/ws", "/other")
	c.goes(Tick)
	if n := c.reads(waitRead, "s-b"); n != 1 {
		t.Errorf("the stopped session was read %d times, want once", n)
	}
	if n := c.reads(waitRead, names[0]) + c.reads(waitRead, names[1]); n != 3 {
		t.Errorf("the raisers were read %d times, want 3: only one slot was left", n)
	}
}

// A koto too old to read a wait by name says so in the raiser's entry, and is
// asked again once it's another file. The waits of stopped sessions go on.
func TestRaiserWithAnOldKoto(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/ws:b")
	bin := t.TempDir()
	c.Loop.koto.Search = []string{bin}
	install := func(text string) {
		file(t, filepath.Join(bin, "koto"), text, c.now())
		if err := os.Chmod(filepath.Join(bin, "koto"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	install("old")
	c.koto.set(func() { c.koto.nameless = true })
	c.tell("s-a", asks(need("report-check", 1, "one", 0)))
	c.koto.wait["s-b"] = waiting("another-check")
	c.koto.wait["report-check"] = waiting("report-check")
	c.working("/ws", "s-a", "s-b")
	c.goes(5 * time.Second)
	c.file(logOf("report-check"), "moved")
	c.goes(time.Minute)
	c.wantByName("with the old one", "report-check", 1)
	c.wantRaiser("with the old one", "d-a", "report-check", pagedata.WaitUpdateKoto)
	c.says(2, "s-b", questionRecord)
	c.goes(3 * time.Second)
	if a := c.entry("d-b").WaitAnswer; a == nil || a.Status != pagedata.WaitOK {
		t.Errorf("a stopped session's wait answer is %+v, want koto's", a)
	}
	c.koto.set(func() { c.koto.nameless = false })
	install("newer")
	c.goes(3 * time.Second)
	c.wantByName("with a newer one", "report-check", 2)
	c.wantRaiser("with a newer one", "d-a", "report-check", "2")
}

// However many raisers there are, no more than two of their reads run at a time,
// a sign's among them, so that a session that stops finds a slot. With no window
// none starts.
func TestRaisersLeaveSlotsForStops(t *testing.T) {
	c := newNeeding(t, "/ws:a", "/ws:b")
	var all []string
	for i := range 9 {
		all = append(all, need(fmt.Sprintf("report-check%d", i), 1, "one", 0))
		c.file(logOf(fmt.Sprintf("report-check%d", i)), "one")
	}
	reads := func() (n int) {
		for i := range 9 {
			n += c.reads(waitRead, fmt.Sprintf("report-check%d", i))
		}
		return n
	}
	c.tell("s-a", asks(all...))
	c.working("/ws", "s-a", "s-b")
	c.goes(10 * time.Second)
	if n := reads(); n != 9 {
		t.Fatalf("nine raisers were read %d times", n)
	}
	release := c.koto.hold(waitRead)
	for i := range 9 {
		c.file(logOf(fmt.Sprintf("report-check%d", i)), "another")
	}
	c.goes(3 * time.Second)
	if n := reads(); n != 11 {
		t.Errorf("%d raisers' reads run at once, want 2", n-9)
	}
	c.says(2, "s-b", questionRecord)
	c.goes(2 * time.Second)
	if n := c.reads(waitRead, "s-b"); n != 1 {
		t.Errorf("with the raisers' reads out, the session that stopped was read %d times, want 1", n)
	}
	c.shows()
	release()
	c.goes(20 * time.Second)
	if n := reads(); n != 11 {
		t.Errorf("%d raisers were read with no window", n-11)
	}
	c.wantRaiser("20 seconds after the window left", "d-a", "report-check0", pagedata.WaitOK)
	c.goes(15 * time.Second)
	c.wantRaiser("35 seconds after the window left", "d-a", "report-check0", "none")
}

// A look at the harness's folder that fails leaves the answer of who raised a need
// where it is, and no read of it starts until a look says how the session is. A sign
// in the meantime has it read once then.
func TestAFailedLookKeepsARaiser(t *testing.T) {
	const name = "anchor-s-b"
	for _, row := range []struct {
		name    string
		sign    func(c *needing)
		more    int
		refresh bool
	}{
		{name: "nothing else"},
		{name: "its log moves", sign: func(c *needing) { c.file(logOf(name), "moved") }, more: 1},
		{name: "Refresh, with a read that failed", refresh: true, more: 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := newNeeding(t, "/ws:a", "/ws:b")
			c.tell("s-a", asks(need(name, 1, "one", 0)))
			want := "1"
			c.koto.set(func() { c.koto.wait[name] = waiting("report-check") })
			if row.refresh {
				want = pagedata.WaitUnreadable
				c.fails(waitRead, name)
			}
			c.file(logOf(name), "written")
			c.working("/ws", "s-a", "s-b")
			c.goes(3 * time.Minute)
			c.wantRaiser("at first", "d-a", name, want)
			reads := c.reads(waitRead, name)
			mend := c.failLook()
			c.goes(2 * time.Second)
			c.wantMark("with looks that fail", "d-b", pagedata.MarkUnknown)
			if row.sign != nil {
				row.sign(c)
			}
			if row.refresh {
				c.Refresh("/ws", "")
			}
			for range 10 {
				c.goes(time.Second)
				c.wantRaiser("with looks that fail", "d-a", name, want)
				c.wantByName("with looks that fail", name, reads)
			}
			mend()
			c.goes(4 * time.Second)
			c.wantMark("once a look is good again", "d-b", pagedata.MarkWorking)
			if row.sign != nil {
				want = "2"
			}
			c.wantRaiser("once a look is good again", "d-a", name, want)
			c.wantByName("once a look is good again", name, reads+row.more)
		})
	}

	t.Run("a retry that falls due", func(t *testing.T) {
		c := newNeeding(t, "/ws:a", "/ws:b")
		c.tell("s-a", asks(need(name, 1, "one", 0)))
		c.fails(waitRead, name)
		c.working("/ws", "s-a", "s-b")
		c.goes(2 * time.Second)
		c.wantRaiser("at first", "d-a", name, pagedata.WaitUnreadable)
		mend := c.failLook()
		c.goes(2 * time.Second)
		reads := c.reads(waitRead, name)
		c.goes(time.Minute)
		c.wantByName("with looks that fail", name, reads)
		mend()
		c.goes(2 * time.Second)
		c.wantByName("once a look is good again", name, reads+1)
	})

	t.Run("a read under way", func(t *testing.T) {
		c := newNeeding(t, "/ws:a", "/ws:b")
		c.tell("s-a", asks(need(name, 1, "one", 0)))
		c.koto.set(func() { c.koto.wait[name] = waiting("report-check") })
		c.file(logOf(name), "written")
		release := c.koto.hold(waitRead)
		c.working("/ws", "s-a", "s-b")
		c.stepWith("koto", 3*time.Second)
		c.wantByName("with its read under way", name, 1)
		mend := c.failLook()
		c.stepWith("koto", 2*time.Second)
		c.file(logOf(name), "moved")
		c.stepWith("koto", 2*time.Second)
		release()
		c.goes(3 * time.Second)
		c.wantRaiser("with looks that fail", "d-a", name, "1")
		c.wantByName("with looks that fail", name, 1)
		mend()
		c.goes(3 * time.Second)
		c.wantByName("once a look is good again, after a sign", name, 2)
	})

	t.Run("one that wasn't there", func(t *testing.T) {
		c := newNeeding(t, "/ws:a", "/ws:b")
		c.tell("s-a", asks())
		c.working("/ws", "s-a", "s-b")
		c.goes(2 * time.Second)
		mend := c.failLook()
		c.goes(2 * time.Second)
		c.tell("s-a", asks(need(name, 1, "one", 0)))
		c.goes(20 * time.Second)
		c.wantNeeds("with looks that fail", "d-a", "ok: one")
		c.wantRaiser("with looks that fail", "d-a", name, "none")
		c.wantByName("with looks that fail", name, 0)
		mend()
		c.goes(3 * time.Second)
		c.wantByName("once a look is good again", name, 1)
	})
}

// What a look finds after some that failed counts at once: a raiser that isn't
// running any more loses its entry, and so does one whose need went meanwhile.
func TestARaiserGoesAfterAFailedLook(t *testing.T) {
	const name = "anchor-s-b"
	for _, row := range []struct {
		name string
		goes func(c *needing, mend func())
	}{
		{"not running", func(c *needing, mend func()) {
			if err := os.Remove(filepath.Join(c.HarnessHome, "sessions", "2.json")); err != nil {
				c.t.Fatal(err)
			}
			mend()
		}},
		{"its need went", func(c *needing, _ func()) { c.tell("s-a", asks()) }},
		{"no window for 30 seconds", func(c *needing, _ func()) { c.shows(); c.goes(lingers) }},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := newNeeding(t, "/ws:a", "/ws:b")
			c.tell("s-a", asks(need(name, 1, "one", 0)))
			c.koto.set(func() { c.koto.wait[name] = waiting("report-check") })
			c.working("/ws", "s-a", "s-b")
			c.goes(3 * time.Second)
			mend := c.failLook()
			c.goes(2 * time.Second)
			c.wantRaiser("with looks that fail", "d-a", name, "1")
			row.goes(c, mend)
			c.goes(8 * time.Second)
			c.wantRaiser("in the end", "d-a", name, "none")
			c.wantByName("in the end", name, 1)
		})
	}
}

// Another koto on the search path has a raiser's failed wait tried again at once,
// with no other read failing, and leaves one that was read.
func TestAnotherKotoRetriesARaiser(t *testing.T) {
	c := newNeeding(t, "/ws:a")
	bin := t.TempDir()
	c.Loop.koto.Search = []string{bin}
	install := func(text string) {
		file(t, filepath.Join(bin, "koto"), text, c.now())
		if err := os.Chmod(filepath.Join(bin, "koto"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	install("broken")
	c.tell("s-a", asks(need("broken-check", 1, "one", 0), need("well-check", 2, "two", 0)))
	c.fails(waitRead, "broken-check")
	c.koto.set(func() { c.koto.wait["well-check"] = waiting("well-check") })
	c.working("/ws", "s-a")
	c.goes(3 * time.Minute) // The next try is over 2 minutes away.
	c.wantRaiser("with the broken koto", "d-a", "broken-check", pagedata.WaitUnreadable)
	tried := c.reads(waitRead, "broken-check")
	c.goes(30 * time.Second)
	c.wantByName("between two tries", "broken-check", tried)

	c.koto.set(func() { c.koto.wait["broken-check"] = waiting("broken-check") })
	install("mended")
	c.goes(3 * time.Second)
	c.wantRaiser("with a mended koto", "d-a", "broken-check", fmt.Sprint(tried+1))
	c.wantByName("with a mended koto", "broken-check", tried+1)
	c.wantByName("with a mended koto", "well-check", 1)
}
